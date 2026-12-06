package fingerprint

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"

	"mote/backend/internal/core/persistence"
	"mote/backend/internal/feature/aihub/hostenv"
	"mote/backend/internal/feature/aihub/model"
)

// ApplyVSCodeFingerprint 无损合并写入实例隔离目录的 storage.json、machineid、state.vscdb 与 telemetry 开关，
// 严禁修改宿主机系统注册表或任何实例目录外的全局配置。
func ApplyVSCodeFingerprint(profileDir string, fp model.DeviceFingerprintProfile, disableTelemetry bool) error {
	fp = NormalizeProfile(fp)
	globalDir := filepath.Join(profileDir, "User", "globalStorage")
	if err := os.MkdirAll(globalDir, 0o700); err != nil {
		return fmt.Errorf("准备实例 globalStorage 目录失败: %w", err)
	}

	// 1. 原子无损合并 storage.json 5 项标准遥测/设备键
	storagePath := filepath.Join(globalDir, "storage.json")
	doc := map[string]any{}
	if raw, err := os.ReadFile(storagePath); err == nil && len(raw) > 0 {
		_ = json.Unmarshal(raw, &doc)
	}
	if doc == nil {
		doc = map[string]any{}
	}
	doc["telemetry.machineId"] = fp.MachineID
	doc["telemetry.macMachineId"] = fp.MacMachineID
	doc["telemetry.devDeviceId"] = fp.DevDeviceID
	doc["telemetry.sqmId"] = fp.SqmID
	doc["storage.serviceMachineId"] = fp.ServiceMachineID
	encoded, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	if err = persistence.AtomicWriteFile(storagePath, append(encoded, '\n'), 0o600); err != nil {
		return fmt.Errorf("写入实例 storage.json 设备指纹失败: %w", err)
	}

	// 2. 写入独立 machineid 文件（Electron/VS Code 主进程优先读取）
	if err = persistence.AtomicWriteFile(filepath.Join(profileDir, "machineid"), []byte(fp.DevDeviceID), 0o600); err != nil {
		return fmt.Errorf("写入实例 machineid 文件失败: %w", err)
	}

	// 3. 若 state.vscdb 已存在，单事务同步更新 storage.serviceMachineId（不破坏其他键值）
	dbPath := filepath.Join(globalDir, "state.vscdb")
	if hostenv.FileExistsRegular(dbPath) {
		_ = syncStateDBServiceMachineID(dbPath, fp.ServiceMachineID)
	}

	// 4. 隐私遥测收敛（默认关闭遥测以减少非必要环境上报）
	if disableTelemetry {
		_ = PatchVSCodeUserSettings(profileDir, map[string]any{
			"telemetry.telemetryLevel": "off",
		}, nil)
	}
	return nil
}

func syncStateDBServiceMachineID(dbPath, serviceMachineID string) error {
	if strings.TrimSpace(serviceMachineID) == "" {
		return nil
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath)+"?_busy_timeout=3000")
	if err != nil {
		return err
	}
	defer db.Close()
	if _, err = db.Exec(`BEGIN IMMEDIATE`); err != nil {
		return err
	}
	if _, err = db.Exec(`CREATE TABLE IF NOT EXISTS ItemTable (key TEXT UNIQUE ON CONFLICT REPLACE, value BLOB)`); err != nil {
		_, _ = db.Exec(`ROLLBACK`)
		return err
	}
	if _, err = db.Exec(`INSERT OR REPLACE INTO ItemTable (key, value) VALUES (?, ?)`, "storage.serviceMachineId", serviceMachineID); err != nil {
		_, _ = db.Exec(`ROLLBACK`)
		return err
	}
	_, err = db.Exec(`COMMIT`)
	return err
}

// ApplyVSCodeProxySettings 将实例代理同步至 <profileDir>/User/settings.json，覆盖 VS Code 扩展宿主与内置请求。
func ApplyVSCodeProxySettings(profileDir, proxyURL string, mode string) error {
	switch mode {
	case model.ProxyModeCustom:
		if strings.TrimSpace(proxyURL) == "" {
			return nil
		}
		return PatchVSCodeUserSettings(profileDir, map[string]any{
			"http.proxy":        strings.TrimSpace(proxyURL),
			"http.proxySupport": "override",
		}, nil)
	case model.ProxyModeDirect:
		return PatchVSCodeUserSettings(profileDir, map[string]any{
			"http.proxySupport": "off",
		}, []string{"http.proxy"})
	default:
		// 继承系统代理：仅清理先前由 Mote 注入的 proxy 覆盖键
		return PatchVSCodeUserSettings(profileDir, nil, []string{"http.proxy", "http.proxySupport"})
	}
}

func PatchVSCodeUserSettings(profileDir string, updates map[string]any, deletes []string) error {
	settingsPath := filepath.Join(profileDir, "User", "settings.json")
	if len(updates) == 0 && len(deletes) == 0 {
		return nil
	}
	if len(updates) == 0 && !hostenv.FileExistsRegular(settingsPath) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o700); err != nil {
		return err
	}
	doc := map[string]any{}
	if raw, err := os.ReadFile(settingsPath); err == nil && len(raw) > 0 {
		if uErr := json.Unmarshal(raw, &doc); uErr != nil || doc == nil {
			// 若用户手写了 JSONC 注释导致标准解码失败，绝不破坏原文件
			return nil
		}
	}
	changed := false
	for _, k := range deletes {
		if _, exists := doc[k]; exists {
			delete(doc, k)
			changed = true
		}
	}
	for k, v := range updates {
		if cur, ok := doc[k]; !ok || fmt.Sprint(cur) != fmt.Sprint(v) {
			doc[k] = v
			changed = true
		}
	}
	if !changed && hostenv.FileExistsRegular(settingsPath) {
		return nil
	}
	rawOut, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return persistence.AtomicWriteFile(settingsPath, append(rawOut, '\n'), 0o600)
}

// ApplyCodexInstanceEnvFile 同步更新 $CODEX_HOME/.env 代理变量（解决 Codex Desktop GUI 忽略系统环境变量的问题），
// 完整保留用户在 .env 中手写的其他键。
func ApplyCodexInstanceEnvFile(profileDir, proxyURL, noProxy, mode string) error {
	envPath := filepath.Join(profileDir, ".env")
	proxyKeys := map[string]struct{}{
		"HTTP_PROXY": {}, "HTTPS_PROXY": {}, "ALL_PROXY": {}, "NO_PROXY": {},
		"http_proxy": {}, "https_proxy": {}, "all_proxy": {}, "no_proxy": {},
	}
	var keptLines []string
	if raw, err := os.ReadFile(envPath); err == nil {
		for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
			trimmed := strings.TrimSpace(line)
			if k, _, ok := strings.Cut(trimmed, "="); ok {
				if _, isManaged := proxyKeys[strings.TrimSpace(k)]; isManaged {
					continue
				}
			}
			if trimmed != "" || len(keptLines) > 0 {
				keptLines = append(keptLines, line)
			}
		}
	}
	// 去除末尾多余空行
	for len(keptLines) > 0 && strings.TrimSpace(keptLines[len(keptLines)-1]) == "" {
		keptLines = keptLines[:len(keptLines)-1]
	}
	if mode == model.ProxyModeCustom && strings.TrimSpace(proxyURL) != "" {
		np := model.NonEmptyOr(noProxy, "localhost,127.0.0.1,::1,.local")
		keptLines = append(keptLines,
			"HTTP_PROXY="+proxyURL,
			"HTTPS_PROXY="+proxyURL,
			"ALL_PROXY="+proxyURL,
			"NO_PROXY="+np,
			"http_proxy="+proxyURL,
			"https_proxy="+proxyURL,
			"all_proxy="+proxyURL,
			"no_proxy="+np,
		)
	}
	if len(keptLines) == 0 {
		if hostenv.FileExistsRegular(envPath) {
			_ = os.Remove(envPath)
		}
		return nil
	}
	content := strings.Join(keptLines, "\n") + "\n"
	return persistence.AtomicWriteFile(envPath, []byte(content), 0o600)
}

// ApplyQoderCLIMachineID 在写入 Qoder CLI 凭据前固定该实例的 machine_id，保证稳定设备标识且 AES 加密回环一致。
func ApplyQoderCLIMachineID(cliDir string, fp model.DeviceFingerprintProfile) error {
	mid := strings.TrimSpace(fp.CLIMachineID)
	if len(mid) < 16 {
		mid = model.RandomUUIDv4()
	}
	if err := os.MkdirAll(cliDir, 0o700); err != nil {
		return err
	}
	return persistence.AtomicWriteFile(filepath.Join(cliDir, "machine_id"), []byte(mid), 0o600)
}

// SyncSafeUserEditorAssets 仅按白名单从宿主主客户端同步非敏感编辑偏好（keybindings/snippets/脱敏 settings），
// 严格禁止复制任何凭据、storage.json、state.vscdb、Local State 或 Cookies。
func (s *Service) SyncSafeUserEditorAssets(isolatedHost bool, platformID, profileDir string) {
	if isolatedHost || s.HostDataRoots == nil {
		return
	}
	var hostRoot string
	for _, cand := range s.HostDataRoots(platformID) {
		if st, err := os.Stat(filepath.Join(cand, "User")); err == nil && st.IsDir() {
			hostRoot = cand
			break
		}
	}
	if hostRoot == "" {
		return
	}
	srcUser := filepath.Join(hostRoot, "User")
	dstUser := filepath.Join(profileDir, "User")
	_ = os.MkdirAll(dstUser, 0o700)

	kbSrc := filepath.Join(srcUser, "keybindings.json")
	kbDst := filepath.Join(dstUser, "keybindings.json")
	if hostenv.FileExistsRegular(kbSrc) && !hostenv.FileExistsRegular(kbDst) {
		_ = hostenv.CopyFileSimple(kbSrc, kbDst)
	}
	snipSrc := filepath.Join(srcUser, "snippets")
	if st, err := os.Stat(snipSrc); err == nil && st.IsDir() {
		_ = hostenv.CopyDirIfMissing(snipSrc, filepath.Join(dstUser, "snippets"))
	}

	setSrc := filepath.Join(srcUser, "settings.json")
	setDst := filepath.Join(dstUser, "settings.json")
	if hostenv.FileExistsRegular(setSrc) && !hostenv.FileExistsRegular(setDst) {
		if raw, err := os.ReadFile(setSrc); err == nil {
			var doc map[string]any
			if json.Unmarshal(raw, &doc) == nil && doc != nil {
				for k := range doc {
					lk := strings.ToLower(k)
					if strings.HasPrefix(lk, "http.proxy") ||
						strings.HasPrefix(lk, "telemetry.") ||
						strings.Contains(lk, "token") ||
						strings.Contains(lk, "apikey") ||
						strings.Contains(lk, "api_key") ||
						strings.Contains(lk, "secret") ||
						strings.Contains(lk, "password") {
						delete(doc, k)
					}
				}
				if out, mErr := json.MarshalIndent(doc, "", "  "); mErr == nil {
					_ = persistence.AtomicWriteFile(setDst, append(out, '\n'), 0o600)
				}
			}
		}
	}
}

// ResolveHostExtensionsDir 解析各 VS Code 系平台的宿主默认扩展目录（用于 shared 只读共享模式）。
func ResolveHostExtensionsDir(homeDir, platformID string) string {
	var candidates []string
	switch platformID {
	case model.PlatformAntigravity:
		candidates = []string{filepath.Join(homeDir, ".antigravity", "extensions")}
	case model.PlatformCursor:
		candidates = []string{filepath.Join(homeDir, ".cursor", "extensions")}
	case model.PlatformTrae:
		candidates = []string{
			filepath.Join(homeDir, ".trae-cn", "extensions"),
			filepath.Join(homeDir, ".trae", "extensions"),
		}
	case model.PlatformKiro:
		candidates = []string{filepath.Join(homeDir, ".kiro", "extensions")}
	case model.PlatformQoder:
		candidates = []string{filepath.Join(homeDir, ".qoder", "extensions")}
	case model.PlatformWorkBuddy:
		candidates = []string{filepath.Join(homeDir, ".workbuddy", "extensions")}
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && st.IsDir() {
			return c
		}
	}
	return ""
}
