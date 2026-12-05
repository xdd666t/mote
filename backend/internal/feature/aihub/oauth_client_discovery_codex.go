package aihub

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

var reCodexClientID = regexp.MustCompile(`app_[A-Za-z0-9]{24}`)

// extractCodexClientIDFromJWT 从 OpenAI OIDC id_token 的 aud 字段提取签发该令牌的 Codex OAuth client_id。
func extractCodexClientIDFromJWT(idToken string) string {
	claims := decodeJWTPayload(idToken)
	if claims == nil {
		return ""
	}
	switch aud := claims["aud"].(type) {
	case string:
		if strings.HasPrefix(aud, "app_") && len(aud) >= 16 {
			return strings.TrimSpace(aud)
		}
	case []any:
		for _, el := range aud {
			if s, ok := el.(string); ok && strings.HasPrefix(s, "app_") && len(s) >= 16 {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

func (r *Runtime) discoverCodexClientIDFromLocalSources(hintIDToken string) string {
	if cid := extractCodexClientIDFromJWT(hintIDToken); cid != "" {
		return cid
	}
	r.mu.RLock()
	var sealedTokens []string
	for _, a := range r.state.CodexAccounts {
		if a.AuthMode != "apikey" && a.IDTokenSealed != "" {
			sealedTokens = append(sealedTokens, a.IDTokenSealed)
		}
	}
	r.mu.RUnlock()
	for _, st := range sealedTokens {
		if cid := extractCodexClientIDFromJWT(r.openSecret(st)); cid != "" {
			return cid
		}
	}
	if raw, err := r.readCodexLocalAuthRaw(); err == nil {
		var af codexAuthFile
		if json.Unmarshal(raw, &af) == nil && af.Tokens != nil {
			if cid := extractCodexClientIDFromJWT(af.Tokens.IDToken); cid != "" {
				return cid
			}
		}
	}

	r.oauthDiscoveryMu.Lock()
	defer r.oauthDiscoveryMu.Unlock()
	if r.codexDiscoveredID != "" {
		return r.codexDiscoveredID
	}

	var binCandidates []string
	if runtime.GOOS == "windows" && r.appDataDir != "" {
		binCandidates = append(binCandidates,
			filepath.Join(r.appDataDir, "npm", "node_modules", "@openai", "codex", "node_modules", "@openai", "codex-win32-x64", "vendor", "x86_64-pc-windows-msvc", "bin", "codex.exe"),
		)
	}
	for _, bp := range binCandidates {
		if !fileExistsRegular(bp) {
			continue
		}
		if cid := scanCodexClientIDNearAuthURL(bp); cid != "" {
			r.codexDiscoveredID = cid
			return cid
		}
	}
	return ""
}

func scanCodexClientIDNearAuthURL(binPath string) string {
	f, err := os.Open(binPath)
	if err != nil {
		return ""
	}
	defer f.Close()

	buf := make([]byte, oauthScanChunkBytes)
	var tail []byte
	reader := bufio.NewReaderSize(f, oauthScanChunkBytes)
	for {
		n, readErr := reader.Read(buf)
		if n > 0 {
			window := make([]byte, len(tail)+n)
			copy(window, tail)
			copy(window[len(tail):], buf[:n])

			if idx := strings.Index(string(window), "https://auth.openai.com"); idx >= 0 {
				lo := idx - 4096
				if lo < 0 {
					lo = 0
				}
				hi := idx + 4096
				if hi > len(window) {
					hi = len(window)
				}
				for _, m := range reCodexClientID.FindAll(window[lo:hi], 16) {
					s := string(m)
					if isLikelyCodexOAuthClientID(s) {
						return s
					}
				}
			}
			if len(window) > oauthScanOverlapBytes {
				tail = append(tail[:0], window[len(window)-oauthScanOverlapBytes:]...)
			} else {
				tail = append(tail[:0], window...)
			}
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			break
		}
	}
	return ""
}

func isLikelyCodexOAuthClientID(s string) bool {
	if !strings.HasPrefix(s, "app_") || len(s) < 22 || len(s) > 36 {
		return false
	}
	rest := s[4:]
	hasUpper, hasLower, hasDigit := false, false, false
	for i := 0; i < len(rest); i++ {
		c := rest[i]
		switch {
		case c >= 'A' && c <= 'Z':
			hasUpper = true
		case c >= 'a' && c <= 'z':
			hasLower = true
		case c >= '0' && c <= '9':
			hasDigit = true
		default:
			return false
		}
	}
	return hasUpper && hasLower && hasDigit
}
