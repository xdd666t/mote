package geminidesktop

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"mote/backend/internal/core/process"
)

var (
	reGoogleClientID         = regexp.MustCompile(`\d{8,16}-[A-Za-z0-9_-]{6,80}\.apps\.googleusercontent\.com`)
	reReversedGoogleClientID = regexp.MustCompile(`com\.googleusercontent\.apps\.(\d{8,16}-[A-Za-z0-9_-]{6,80})`)
	reGoogleClientSecret     = regexp.MustCompile(`GOCSPX-[A-Za-z0-9_-]{20,40}`)
)

func buildOAuthCandidatePairs(hits []oauthFileHit) (oauthCandidates, bool) {
	if len(hits) == 0 {
		return oauthCandidates{}, false
	}
	var pairs []oauthCandidatePair
	seenPair := make(map[string]bool)
	hasSecretForCID := make(map[string]bool)
	addPair := func(cid, sec, srcPath string, sz, mod int64) {
		if cid == "" {
			return
		}
		k := cid + "\x00" + sec
		if seenPair[k] {
			return
		}
		seenPair[k] = true
		if sec != "" {
			hasSecretForCID[cid] = true
		}
		pairs = append(pairs, oauthCandidatePair{
			ClientID: cid, ClientSecret: sec,
			SourcePath: srcPath, SourceSize: sz, SourceMod: mod,
		})
	}

	var allCIDs []oauthFileHit
	var allSecs []oauthFileHit
	for _, h := range hits {
		// 1. 同文件内同时命中 ClientID 与 ClientSecret 的配对优先
		if len(h.CIDs) > 0 && len(h.Secs) > 0 {
			for _, cid := range h.CIDs {
				for _, sec := range h.Secs {
					addPair(cid, sec, h.Path, h.Size, h.Mod)
				}
			}
		}
		if len(h.CIDs) > 0 {
			allCIDs = append(allCIDs, h)
		}
		if len(h.Secs) > 0 {
			allSecs = append(allSecs, h)
		}
	}
	// 2. 跨文件配对（例如 plist 提供 ClientID + 二进制提供 ClientSecret）
	for _, ch := range allCIDs {
		for _, sh := range allSecs {
			for _, cid := range ch.CIDs {
				for _, sec := range sh.Secs {
					addPair(cid, sec, sh.Path, sh.Size, sh.Mod)
				}
			}
		}
	}
	// 3. 无 secret 兜底（仅对未匹配到任何 secret 的 ClientID 保留 public PKCE 尝试）
	for _, ch := range allCIDs {
		for _, cid := range ch.CIDs {
			if !hasSecretForCID[cid] {
				addPair(cid, "", ch.Path, ch.Size, ch.Mod)
			}
		}
	}
	if len(pairs) == 0 {
		return oauthCandidates{}, false
	}
	return oauthCandidates{Pairs: pairs}, true
}

func shouldSkipAssetScan(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".icns", ".ico", ".svg",
		".ttf", ".otf", ".woff", ".woff2", ".mp3", ".mp4", ".wav", ".m4a",
		".pdf", ".car", ".nib", ".mom", ".omo", ".strings", ".zip", ".gz":
		return true
	default:
		return false
	}
}

func prependUnique(items []string, val string) []string {
	if val == "" {
		return items
	}
	out := []string{val}
	for _, it := range items {
		if it != val {
			out = append(out, it)
		}
	}
	return out
}

func scanFileForOAuth(path string) (cids, secs []string, sz, mod int64) {
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() > 256<<20 {
		return nil, nil, 0, 0
	}
	sz, mod = st.Size(), st.ModTime().Unix()
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, 0, 0
	}
	defer f.Close()

	seenC, seenS := map[string]bool{}, map[string]bool{}
	buf := make([]byte, 1<<20)
	var tail []byte
	r := bufio.NewReaderSize(f, 1<<20)
	for {
		n, rErr := r.Read(buf)
		if n > 0 {
			win := append(append([]byte(nil), tail...), buf[:n]...)
			for _, m := range reGoogleClientID.FindAll(win, 32) {
				if s := string(m); !seenC[s] {
					seenC[s] = true
					cids = append(cids, s)
				}
			}
			for _, m := range reReversedGoogleClientID.FindAllSubmatch(win, 32) {
				if len(m) == 2 && len(m[1]) > 0 {
					s := string(m[1]) + ".apps.googleusercontent.com"
					if !seenC[s] {
						seenC[s] = true
						cids = append(cids, s)
					}
				}
			}
			for _, m := range reGoogleClientSecret.FindAll(win, 32) {
				if s := string(m); !seenS[s] {
					seenS[s] = true
					secs = append(secs, s)
				}
			}
			if len(win) > 512 {
				tail = append(tail[:0], win[len(win)-512:]...)
			} else {
				tail = append(tail[:0], win...)
			}
		}
		if rErr != nil {
			break
		}
	}
	return cids, secs, sz, mod
}

func extractGoogleServiceClientID(plistPath string) string {
	raw, err := os.ReadFile(plistPath)
	if err != nil {
		return ""
	}
	if cid := parseGoogleServicePlistXML(string(raw)); cid != "" {
		return cid
	}
	// Binary plist 回退：经 core/process 受控调用 /usr/libexec/PlistBuddy 读取 CLIENT_ID / GIDClientID / REVERSED_CLIENT_ID
	if runtime.GOOS == "darwin" {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		for _, expr := range []string{"Print :CLIENT_ID", "Print :GIDClientID", "Print :REVERSED_CLIENT_ID"} {
			if res, rErr := process.RunCaptured(ctx, process.CaptureOptions{
				Name:           "plistbuddy-gemini-oauth",
				Executable:     "/usr/libexec/PlistBuddy",
				Args:           []string{"-c", expr, plistPath},
				MaxOutputBytes: 4096,
			}); rErr == nil && res.ExitCode == 0 {
				if cid := normalizeClientIDCandidate(string(res.Stdout)); cid != "" {
					return cid
				}
			}
		}
	}
	return ""
}

func normalizeClientIDCandidate(raw string) string {
	s := strings.TrimSpace(raw)
	if strings.HasSuffix(s, ".apps.googleusercontent.com") {
		return s
	}
	if strings.HasPrefix(s, "com.googleusercontent.apps.") {
		idPart := strings.TrimPrefix(s, "com.googleusercontent.apps.")
		if idPart != "" {
			return idPart + ".apps.googleusercontent.com"
		}
	}
	if m := reGoogleClientID.FindString(s); m != "" {
		return m
	}
	if m := reReversedGoogleClientID.FindStringSubmatch(s); len(m) == 2 && m[1] != "" {
		return m[1] + ".apps.googleusercontent.com"
	}
	return ""
}

func parseGoogleServicePlistXML(text string) string {
	for _, keyTag := range []string{"<key>CLIENT_ID</key>", "<key>GIDClientID</key>", "<key>REVERSED_CLIENT_ID</key>"} {
		if idx := strings.Index(text, keyTag); idx >= 0 {
			rest := text[idx+len(keyTag):]
			start := strings.Index(rest, "<string>")
			end := strings.Index(rest, "</string>")
			if start >= 0 && end > start+8 {
				if cid := normalizeClientIDCandidate(rest[start+8 : end]); cid != "" {
					return cid
				}
			}
		}
	}
	return normalizeClientIDCandidate(text)
}
