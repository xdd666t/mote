package antigravity

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/persistence"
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
			// 允许 port=0（Chromium/Electron 动态回环调试端口，如 agy-powertools 依赖的 --remote-debugging-port=0）
			p, err := strconv.Atoi(strings.TrimSpace(val))
			if err != nil || p < 0 || p > 65535 || portVal != "" {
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
		if isDesktop && strings.Contains(lowName, "ide") {
			continue
		}
		normCmd := strings.ToLower(strings.ReplaceAll(proc.Cmdline, "/", `\`))
		if strings.Contains(normCmd, `\ai_instances\`) {
			continue
		}
		if args := extractSafeLoopbackDebugArgs(splitCmdlineArgs(proc.Cmdline), isDesktop); len(args) > 0 {
			return args
		}
	}
	return nil
}

const agyPowertoolsDebugArg = "--remote-debugging-port=0"

func hasRemoteDebugPortArg(args []string) bool {
	for _, raw := range args {
		name := strings.ToLower(strings.TrimLeft(strings.TrimSpace(raw), "-/"))
		if name == "remote-debugging-port" || strings.HasPrefix(name, "remote-debugging-port=") {
			return true
		}
	}
	return false
}

// isAgyPowertoolsActive 检测本机用户目录下是否已安装且未禁用 agy-powertools 插件。
func (p *Plugin) isAgyPowertoolsActive() bool {
	if p.svc.Host == nil {
		return false
	}
	home := strings.TrimSpace(p.svc.Host.HomeDir())
	if home == "" {
		return false
	}
	pluginDir := filepath.Join(home, ".gemini", "config", "plugins", "agy-powertools")
	if !hostenv.FileExistsRegular(filepath.Join(pluginDir, "plugin.json")) &&
		!hostenv.FileExistsRegular(filepath.Join(pluginDir, "package.json")) {
		return false
	}
	// 检查 Antigravity 全局插件开关（plugins["agy-powertools"].enabled == false 时视为禁用）
	configPath := filepath.Join(home, ".gemini", "config", "config.json")
	if raw, err := os.ReadFile(configPath); err == nil {
		var cfg struct {
			Plugins map[string]struct {
				Enabled *bool `json:"enabled"`
			} `json:"plugins"`
		}
		if json.Unmarshal(raw, &cfg) == nil {
			if ent, ok := cfg.Plugins["agy-powertools"]; ok && ent.Enabled != nil && !*ent.Enabled {
				return false
			}
		}
	}
	// 检查 agy-powertools 自身设置开关（enabled == false 时插件不启用且会剥离调试参数）
	settingsPath := filepath.Join(home, ".gemini", "antigravity", "plugin_data", "agy-powertools", "settings.json")
	if raw, err := os.ReadFile(settingsPath); err == nil {
		var st struct {
			Enabled *bool `json:"enabled"`
		}
		if json.Unmarshal(raw, &st) == nil && st.Enabled != nil && !*st.Enabled {
			return false
		}
	}
	return true
}

// resolveLaunchDebugArgs 为桌面端启动补齐所需调试参数：保留已捕获参数；若缺失且 agy-powertools 已启用则补全 --remote-debugging-port=0。
func (p *Plugin) resolveLaunchDebugArgs(target string, extraArgs []string) []string {
	t := strings.ToLower(strings.TrimSpace(target))
	if t == "ide" || t == "cli" || hasRemoteDebugPortArg(extraArgs) || !p.isAgyPowertoolsActive() {
		return extraArgs
	}
	out := make([]string, len(extraArgs), len(extraArgs)+1)
	copy(out, extraArgs)
	return append(out, agyPowertoolsDebugArg)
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

// captureForeignForegroundWindow 在后台自动切号重启前记录用户当前聚焦的非 Antigravity 窗口句柄；
// 若用户本身就在 Antigravity 窗口内，返回 0（允许重启后正常回到 Antigravity）。
func (p *Plugin) captureForeignForegroundWindow() uintptr {
	if p.svc.Host != nil && p.svc.Host.IsolatedHost() {
		return 0
	}
	hwnd, pid := process.CaptureForegroundWindow()
	if hwnd == 0 || pid == 0 {
		return 0
	}
	agPIDs := process.FindPIDsByImageNames([]string{"Antigravity.exe", "Antigravity IDE.exe"})
	for _, ap := range agPIDs {
		if ap == pid {
			return 0
		}
	}
	return hwnd
}

// scheduleForeignFocusRestore 在自动切号重启拉起客户端后，分两拍温和归还焦点至用户原工作窗口，避免 Electron 抢占输入焦点。
func scheduleForeignFocusRestore(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	go func() {
		for _, delay := range []time.Duration{350 * time.Millisecond, 900 * time.Millisecond} {
			time.Sleep(delay)
			process.RestoreForegroundWindowIfAlive(hwnd)
		}
	}()
}

// writeSwitchTargetsConcurrent 并发原子写入 Keyring、Desktop 回退文件、CLI 会话与所有 IDE state.vscdb，将写盘阶段压缩至 <15ms。
func (p *Plugin) writeSwitchTargetsConcurrent(
	ctx context.Context,
	identity string,
	pl Payload,
	cfg Settings,
	fbPath, cliDir, cliPath string,
	dbPaths []string,
	credPayload, payloadBytes []byte,
	access, refresh, idTok string,
	expSec int64,
) (writtenTargets []string, warns []string, fatalErr error) {
	var (
		mu sync.Mutex
		wg sync.WaitGroup
	)
	addTarget := func(t string) {
		mu.Lock()
		writtenTargets = append(writtenTargets, t)
		mu.Unlock()
	}
	addWarn := func(w string) {
		mu.Lock()
		warns = append(warns, w)
		mu.Unlock()
	}
	setFatal := func(err error) {
		mu.Lock()
		if fatalErr == nil {
			fatalErr = err
		}
		mu.Unlock()
	}

	wg.Add(2)
	go func() {
		defer wg.Done()
		if err := p.svc.Host.Creds().Write(agCredSpec(), credPayload); err != nil {
			if runtime.GOOS == "windows" {
				setFatal(fmt.Errorf("写入 Antigravity 系统凭据失败: %w", err))
			} else {
				addWarn(fmt.Sprintf("写入 %s 失败（已回退磁盘凭据文件）: %v", hostenv.OSCredentialStoreLabel(), err))
			}
			return
		}
		addTarget("Keyring:" + agCredSpec().DisplayLabel())
	}()
	go func() {
		defer wg.Done()
		if err := persistence.AtomicWriteFile(fbPath, payloadBytes, 0o600); err != nil {
			setFatal(fmt.Errorf("写入 Antigravity 桌面回退凭据失败: %w", err))
			return
		}
		addTarget(fbPath)
	}()

	if cfg.SyncCLI {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if os.MkdirAll(cliDir, 0o700) == nil {
				if persistence.AtomicWriteFile(cliPath, payloadBytes, 0o600) == nil {
					addTarget(cliPath)
				}
			}
		}()
	}
	if cfg.SyncIDE {
		for _, dbPath := range dbPaths {
			targetDB := dbPath
			wg.Add(1)
			go func() {
				defer wg.Done()
				if dbErr := injectStateDB(ctx, targetDB, identity, pl, access, refresh, idTok, expSec); dbErr != nil {
					addWarn(fmt.Sprintf("同步 IDE state.vscdb 失败: %v", dbErr))
				} else {
					addTarget(targetDB)
				}
			}()
		}
	}
	wg.Wait()
	return writtenTargets, warns, fatalErr
}
