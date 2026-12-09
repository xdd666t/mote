package antigravity

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/oauth"
)

var (
	reGoogleClientID     = regexp.MustCompile(`\d{10,15}-[a-z0-9]{20,40}\.apps\.googleusercontent\.com`)
	reGoogleClientSecret = regexp.MustCompile(`GOCSPX-[A-Za-z0-9_-]{28}`)
)

// --- 本机 OAuth Client 自动发现与密文持久化缓存 ---

func (p *Plugin) installRoots(ctx context.Context) []string {
	var customPaths map[string]string
	if p.svc.Store != nil {
		customPaths = p.svc.Store.GetGlobalSettings(ctx).CustomClientPaths
	}
	home, localApp, isolated := "", "", true
	if p.svc.Host != nil {
		home = p.svc.Host.HomeDir()
		localApp = p.svc.Host.LocalAppDir()
		isolated = p.svc.Host.IsolatedHost()
	}
	return installRootsForOS(runtime.GOOS, home, localApp, isolated, customPaths)
}

func installRootsForOS(goos, home, localApp string, isolated bool, customPaths map[string]string) []string {
	seen := make(map[string]struct{})
	var roots []string
	add := func(dir string) {
		c := filepath.Clean(strings.TrimSpace(dir))
		if c == "" || c == "." {
			return
		}
		k := strings.ToLower(c)
		if _, dup := seen[k]; dup {
			return
		}
		if st, err := os.Stat(c); err == nil && st.IsDir() {
			seen[k] = struct{}{}
			roots = append(roots, c)
		}
	}
	for _, k := range []string{PlatformID, "antigravity_ide"} {
		exe := strings.TrimSpace(customPaths[k])
		if exe == "" {
			continue
		}
		if strings.HasSuffix(strings.ToLower(exe), ".app") {
			add(exe)
			continue
		}
		if st, err := os.Stat(exe); err == nil && st.IsDir() {
			add(exe)
		}
		add(filepath.Dir(exe))
		add(filepath.Dir(filepath.Dir(exe)))
	}
	switch goos {
	case "darwin":
		if !isolated {
			add("/Applications/Antigravity.app")
			add("/Applications/Antigravity IDE.app")
		}
		if strings.TrimSpace(home) != "" {
			add(filepath.Join(home, "Applications", "Antigravity.app"))
			add(filepath.Join(home, "Applications", "Antigravity IDE.app"))
		}
	case "linux":
		if !isolated {
			add("/opt/Antigravity")
			add("/usr/share/antigravity")
			add("/opt/Antigravity IDE")
			add("/usr/share/antigravity-ide")
		}
		if strings.TrimSpace(home) != "" {
			add(filepath.Join(home, ".local", "share", "Antigravity"))
		}
	case "windows":
		if strings.TrimSpace(localApp) != "" {
			add(filepath.Join(localApp, "Programs", "Antigravity"))
			add(filepath.Join(localApp, "Antigravity"))
			add(filepath.Join(localApp, "Programs", "Antigravity IDE"))
		}
		if !isolated {
			if pf := os.Getenv("PROGRAMFILES"); pf != "" {
				add(filepath.Join(pf, "Antigravity"))
			}
		}
	}
	return roots
}

func findOAuthScanBinaries(resDir string) []string {
	subDirs := []string{
		filepath.Join(resDir, "bin"),
		filepath.Join(resDir, "app", "extensions", "antigravity", "bin"),
		filepath.Join(resDir, "app", "bin"),
	}
	var primary, extra []string
	seen := make(map[string]struct{})
	for _, d := range subDirs {
		entries, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			low := strings.ToLower(e.Name())
			if !strings.HasPrefix(low, "language_server") {
				continue
			}
			full := filepath.Join(d, e.Name())
			key := strings.ToLower(filepath.Clean(full))
			if _, dup := seen[key]; dup || !hostenv.FileExistsRegular(full) {
				continue
			}
			seen[key] = struct{}{}
			if low == "language_server" || low == "language_server.exe" {
				primary = append(primary, full)
			} else {
				extra = append(extra, full)
			}
		}
	}
	return append(primary, extra...)
}

func (p *Plugin) resolveOAuthCandidates(ctx context.Context) (oauthCandidates, error) {
	if p.OAuthClientID != "" && p.OAuthClientSecret != "" {
		return oauthCandidates{ClientID: p.OAuthClientID, ClientIDs: []string{p.OAuthClientID}, Secrets: []string{p.OAuthClientSecret}, Verified: true}, nil
	}
	if p.svc.Host != nil && !p.svc.Host.IsolatedHost() {
		if id, sec := strings.TrimSpace(os.Getenv(envOAuthClientID)), strings.TrimSpace(os.Getenv(envOAuthClientSecret)); id != "" && sec != "" {
			return oauthCandidates{ClientID: id, ClientIDs: []string{id}, Secrets: []string{sec}, Verified: true}, nil
		}
	}
	if p.svc.Host != nil {
		var ext struct {
			ClientID     string `json:"client_id"`
			ClientSecret string `json:"client_secret"`
		}
		if oauth.ReadExternalOAuthClientsSection(p.svc.Host.Paths().DataDir, PlatformID, &ext) && ext.ClientID != "" && ext.ClientSecret != "" {
			return oauthCandidates{ClientID: ext.ClientID, ClientIDs: []string{ext.ClientID}, Secrets: []string{ext.ClientSecret}, Verified: true}, nil
		}
	}

	p.oauthDiscoveryMu.Lock()
	defer p.oauthDiscoveryMu.Unlock()
	if p.discoveredID != "" && len(p.discoveredSecrets) > 0 {
		ids := append([]string(nil), p.discoveredIDs...)
		if len(ids) == 0 {
			ids = []string{p.discoveredID}
		}
		return oauthCandidates{ClientID: p.discoveredID, ClientIDs: ids, Secrets: append([]string(nil), p.discoveredSecrets...), Verified: p.discoveredVerified, SourcePath: p.discoveredSrcPath, SourceSize: p.discoveredSrcSize, SourceMod: p.discoveredSrcMod}, nil
	}
	if p.svc.Store != nil {
		if raw, ok, _ := p.svc.Store.GetRawDocument(ctx, discoveryCacheDocKey); ok && raw != "" {
			var doc struct {
				CIDSealed, SecSealed, SrcPath string
				SrcSize, SrcMod               int64
			}
			if json.Unmarshal([]byte(raw), &doc) == nil {
				cid := strings.TrimSpace(p.svc.Host.OpenSecret(doc.CIDSealed))
				sec := strings.TrimSpace(p.svc.Host.OpenSecret(doc.SecSealed))
				if cid != "" && sec != "" && doc.SrcPath != "" {
					if st, err := os.Stat(doc.SrcPath); err == nil && st.Size() == doc.SrcSize && st.ModTime().Unix() == doc.SrcMod {
						p.discoveredID, p.discoveredIDs, p.discoveredSecrets, p.discoveredVerified = cid, []string{cid}, []string{sec}, true
						p.discoveredSrcPath, p.discoveredSrcSize, p.discoveredSrcMod = doc.SrcPath, doc.SrcSize, doc.SrcMod
						return oauthCandidates{ClientID: cid, ClientIDs: []string{cid}, Secrets: []string{sec}, Verified: true, SourcePath: doc.SrcPath, SourceSize: doc.SrcSize, SourceMod: doc.SrcMod}, nil
					}
				}
			}
		}
	}

	var preferredCID, srcPath string
	var fallbackCIDs, secrets []string
	var srcSize, srcMod int64
	addFallbackCIDs := func(cids []string) {
		for _, c := range cids {
			if c == "" {
				continue
			}
			dup := false
			for _, ex := range fallbackCIDs {
				if ex == c {
					dup = true
					break
				}
			}
			if !dup {
				fallbackCIDs = append(fallbackCIDs, c)
			}
		}
	}
	for _, root := range p.installRoots(ctx) {
		for _, res := range []string{filepath.Join(root, "Contents", "Resources"), filepath.Join(root, "resources"), root} {
			if preferredCID == "" {
				if asar := filepath.Join(res, "app.asar"); hostenv.FileExistsRegular(asar) {
					preferredCID = extractClientIDFromAsar(asar)
				}
			}
			if len(secrets) > 0 {
				continue
			}
			for _, lp := range findOAuthScanBinaries(res) {
				cids, secs, sz, mod := scanBinaryForOAuth(lp)
				addFallbackCIDs(cids)
				if len(secs) > 0 {
					secrets, srcPath, srcSize, srcMod = secs, lp, sz, mod
					break
				}
			}
		}
	}
	if len(secrets) == 0 || (preferredCID == "" && len(fallbackCIDs) == 0) {
		var cliBins []string
		if ov := strings.TrimSpace(p.AgyBinaryOverride); ov != "" {
			cliBins = append(cliBins, ov)
		}
		if bin := p.detectAgyCLIBinary(); bin != "" {
			cliBins = append(cliBins, bin)
		}
		if p.svc.Host != nil && strings.TrimSpace(p.svc.Host.HomeDir()) != "" {
			cliBins = append(cliBins, filepath.Join(p.svc.Host.HomeDir(), ".gemini", "bin", "agy"))
		}
		for _, bin := range cliBins {
			if !hostenv.FileExistsRegular(bin) {
				continue
			}
			cids, secs, sz, mod := scanBinaryForOAuth(bin)
			addFallbackCIDs(cids)
			if len(secrets) == 0 && len(secs) > 0 {
				secrets, srcPath, srcSize, srcMod = secs, bin, sz, mod
				break
			}
		}
	}
	var allCIDs []string
	if preferredCID != "" {
		allCIDs = append(allCIDs, preferredCID)
	}
	for _, c := range fallbackCIDs {
		if c != preferredCID {
			allCIDs = append(allCIDs, c)
		}
	}
	if len(allCIDs) == 0 || len(secrets) == 0 {
		return oauthCandidates{}, fmt.Errorf("未自动发现本机 Antigravity 客户端 OAuth 配置，请安装官方客户端或配置 %s", oauth.ExternalOAuthClientsFileName)
	}
	cid := allCIDs[0]
	verified := len(allCIDs) == 1 && len(secrets) == 1
	p.discoveredID, p.discoveredIDs, p.discoveredSecrets, p.discoveredVerified = cid, allCIDs, secrets, verified
	p.discoveredSrcPath, p.discoveredSrcSize, p.discoveredSrcMod = srcPath, srcSize, srcMod
	return oauthCandidates{ClientID: cid, ClientIDs: allCIDs, Secrets: secrets, Verified: verified, SourcePath: srcPath, SourceSize: srcSize, SourceMod: srcMod}, nil
}

func (p *Plugin) lockVerifiedSecret(ctx context.Context, cid, sec, srcPath string, srcSize, srcMod int64) {
	p.oauthDiscoveryMu.Lock()
	p.discoveredID, p.discoveredIDs, p.discoveredSecrets, p.discoveredVerified = cid, []string{cid}, []string{sec}, true
	p.oauthDiscoveryMu.Unlock()
	if p.svc.Store != nil && p.svc.Host != nil && srcPath != "" {
		cidS, _ := p.svc.Host.SealSecret(cid)
		secS, _ := p.svc.Host.SealSecret(sec)
		raw, _ := json.Marshal(map[string]any{"CIDSealed": cidS, "SecSealed": secS, "SrcPath": srcPath, "SrcSize": srcSize, "SrcMod": srcMod})
		_ = p.svc.Store.PutRawDocument(ctx, discoveryCacheDocKey, string(raw))
	}
}

func extractClientIDFromAsar(path string) string {
	st, err := os.Stat(path)
	if err != nil || st.Size() <= 0 || st.Size() > 32<<20 {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	locs := reGoogleClientID.FindAllIndex(data, 64)
	if len(locs) == 0 {
		return ""
	}
	marker := strings.Index(string(data), agAICodeScopeMarker)
	if marker < 0 {
		return string(data[locs[0][0]:locs[0][1]])
	}
	bestIdx, bestDist := 0, 1<<30
	for i, loc := range locs {
		d := marker - loc[1]
		if d < 0 {
			d = -d + 4096
		}
		if d < bestDist {
			bestDist, bestIdx = d, i
		}
	}
	return string(data[locs[bestIdx][0]:locs[bestIdx][1]])
}

func scanBinaryForOAuth(path string) (cids, secs []string, sz, mod int64) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, 0, 0
	}
	defer f.Close()
	if st, sErr := f.Stat(); sErr == nil {
		sz, mod = st.Size(), st.ModTime().Unix()
	}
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
	return
}
