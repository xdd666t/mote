package antigravity

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/process"
)

func isAntigravityPermanentAuthError(err error) bool {
	if err == nil {
		return false
	}
	low := strings.ToLower(err.Error())
	for _, kw := range []string{"invalid_grant", "unauthorized_client", "invalid_client", "access_denied", "revoked", "http 400", "http 401", "http 403"} {
		if strings.Contains(low, kw) {
			return true
		}
	}
	return false
}

func isLoopbackDebugAddress(val string) bool {
	trimmed := strings.TrimSpace(val)
	if strings.EqualFold(trimmed, "localhost") {
		return true
	}
	ipStr := strings.TrimSuffix(strings.TrimPrefix(trimmed, "["), "]")
	ip := net.ParseIP(ipStr)
	return ip != nil && ip.IsLoopback()
}

// extractSafeLoopbackDebugArgs 从命令行解析受信任的回环远程调试参数（#3404）。
// 忽略非回环地址、--remote-debugging-pipe、多端口冲突以及临时 Composer 组合参数。
func extractSafeLoopbackDebugArgs(args []string, isDesktop bool) []string {
	var switches []string
	for _, a := range args {
		if a == "--" {
			break
		}
		switches = append(switches, a)
	}
	if isDesktop {
		for i := 0; i+1 < len(switches); i++ {
			if switches[i] == "--remote-debugging-address=127.0.0.1" && strings.HasPrefix(switches[i+1], "--remote-debugging-port=") {
				return nil
			}
		}
	}
	var portVal, addrVal string
	for i := 0; i < len(switches); i++ {
		raw := switches[i]
		name := strings.TrimLeft(raw, "-/")
		var val string
		hasEq := false
		if eq := strings.IndexByte(name, '='); eq >= 0 {
			val = name[eq+1:]
			name = name[:eq]
			hasEq = true
		}
		switch strings.ToLower(name) {
		case "type", "utility-sub-type", "node-ipc", "crashpad-handler":
			// 仅采信主进程，忽略渲染/辅助子进程
			return nil
		case "remote-debugging-pipe":
			return nil
		case "remote-debugging-port":
			if !hasEq && i+1 < len(switches) {
				i++
				val = switches[i]
			}
			p, err := strconv.Atoi(strings.TrimSpace(val))
			if err != nil || p <= 0 || p > 65535 || portVal != "" {
				return nil
			}
			portVal = strconv.Itoa(p)
		case "remote-debugging-address":
			if !hasEq && i+1 < len(switches) {
				i++
				val = switches[i]
			}
			if !isLoopbackDebugAddress(val) || addrVal != "" {
				return nil
			}
			addrVal = strings.TrimSpace(val)
		}
	}
	if portVal == "" {
		return nil
	}
	out := []string{"--remote-debugging-port=" + portVal}
	if addrVal != "" {
		out = append(out, "--remote-debugging-address="+addrVal)
	}
	return out
}

func splitCmdlineArgs(cmdline string) []string {
	var out []string
	var cur strings.Builder
	inQuote := byte(0)
	for i := 0; i < len(cmdline); i++ {
		c := cmdline[i]
		if inQuote != 0 {
			if c == inQuote {
				inQuote = 0
			} else {
				cur.WriteByte(c)
			}
			continue
		}
		if c == '"' || c == '\'' {
			inQuote = c
			continue
		}
		if c == ' ' || c == '\t' {
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
			continue
		}
		cur.WriteByte(c)
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

func (p *Plugin) captureRunningLoopbackDebugArgs(target string) []string {
	if p.svc.Host != nil && p.svc.Host.IsolatedHost() {
		return nil
	}
	t := strings.ToLower(strings.TrimSpace(target))
	isDesktop := t != "ide"
	wantSubstr := "antigravity"
	if t == "ide" {
		wantSubstr = "antigravity ide"
	}
	for _, proc := range process.SnapshotProcesses() {
		lowName := strings.ToLower(strings.TrimSpace(proc.Name))
		if !strings.Contains(lowName, wantSubstr) {
			continue
		}
		if t == "desktop" && strings.Contains(lowName, "ide") {
			continue
		}
		if args := extractSafeLoopbackDebugArgs(splitCmdlineArgs(proc.Cmdline), isDesktop); len(args) > 0 {
			return args
		}
	}
	return nil
}

func extractJWTEmailClaim(idToken string) string {
	parts := strings.Split(strings.TrimSpace(idToken), ".")
	if len(parts) < 2 {
		return ""
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		raw, err = base64.URLEncoding.DecodeString(parts[1])
		if err != nil {
			return ""
		}
	}
	var claims map[string]any
	if json.Unmarshal(raw, &claims) != nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(hostenv.FirstString(claims, "email")))
}

// ReconcileInstanceWriteback 将隔离实例内自动续期产生的最新 OAuth 凭据安全写回账号库。
func (p *Plugin) ReconcileInstanceWriteback(ctx context.Context, profileDir string, acc spi.StoredAccount) bool {
	if p.svc.Store == nil || strings.TrimSpace(profileDir) == "" || strings.TrimSpace(acc.ID) == "" {
		return false
	}
	candidates := []string{
		filepath.Join(profileDir, ".gemini", agFallbackFileName),
		filepath.Join(profileDir, ".gemini", "antigravity-cli", agCLISessionFileName),
	}
	var diskPl systemCredentialPayload
	var diskEmail string
	found := false
	for _, path := range candidates {
		raw, err := os.ReadFile(path)
		if err != nil || len(raw) == 0 {
			continue
		}
		trimmed := strings.TrimSpace(string(raw))
		if strings.HasPrefix(trimmed, "go-keyring-base64:") {
			if dec, dErr := base64.StdEncoding.DecodeString(strings.TrimPrefix(trimmed, "go-keyring-base64:")); dErr == nil {
				trimmed = strings.TrimSpace(string(dec))
			}
		}
		var doc map[string]any
		if json.Unmarshal([]byte(trimmed), &doc) != nil {
			continue
		}
		var cand systemCredentialPayload
		if json.Unmarshal([]byte(trimmed), &cand) != nil || strings.TrimSpace(cand.Token.AccessToken) == "" {
			continue
		}
		diskPl = cand
		diskEmail = strings.ToLower(strings.TrimSpace(spi.NonEmptyOr(
			hostenv.FirstString(doc, "id_token_email"),
			extractJWTEmailClaim(cand.IDToken),
		)))
		found = true
		break
	}
	if !found {
		return false
	}
	// 防跨号误写回：若磁盘存在邮箱标识，必须与绑定账号邮箱一致
	if diskEmail != "" && acc.Identity != "" && !strings.EqualFold(diskEmail, strings.TrimSpace(acc.Identity)) {
		return false
	}
	creds := p.openCredentials(acc)
	pl := decodePayload(acc)
	newAT := strings.TrimSpace(diskPl.Token.AccessToken)
	newRT := strings.TrimSpace(diskPl.Token.RefreshToken)
	newID := strings.TrimSpace(diskPl.IDToken)
	var newExp int64
	if ts, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(diskPl.Token.Expiry)); err == nil {
		newExp = ts.Unix()
	}
	if newAT == creds.AccessToken && (newRT == "" || newRT == creds.RefreshToken) && (newID == "" || newID == creds.IDToken) {
		return false
	}
	if newExp > 0 && pl.TokenExpirySec > 0 && newExp < pl.TokenExpirySec && newRT == creds.RefreshToken {
		return false
	}
	creds.AccessToken = newAT
	if newRT != "" {
		creds.RefreshToken = newRT
	}
	if newID != "" {
		creds.IDToken = newID
	}
	if newExp > 0 {
		pl.TokenExpirySec = newExp
	}
	sealed := p.sealCredentials(creds)
	_, err := p.svc.Store.ApplyAccountMutation(ctx, acc.ID, spi.AccountMutation{
		CredentialsSealed: &sealed,
		Payload:           hostenv.MustMarshalJSON(pl),
	})
	return err == nil
}
