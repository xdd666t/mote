package settings

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/persistence"
)

const (
	settingsNamespace = "settings"
	settingsDocKey    = "app_settings"
)

// AppearanceSettings 定义统一外观四件套（单套冷浅灰/冷夜骨架 + 360° WCAG 色轮 + 字号 + rem 缩放）。
type AppearanceSettings struct {
	ThemeMode   string `json:"themeMode"`   // "system" | "light" | "dark"
	AccentColor string `json:"accentColor"` // "#2563EB" 等任意 HEX
	FontSize    int    `json:"fontSize"`    // 14 | 16 | 18
	UIScale     int    `json:"uiScale"`     // 90..125 (通过 rem 缩放，严禁 :root zoom)
}

// BehaviorSettings 定义窗口关闭、开机自启与下载源加速策略。
type BehaviorSettings struct {
	CloseToTray          bool   `json:"closeToTray"`
	OpenAtLogin          bool   `json:"openAtLogin"`
	DownloadMirrorPrefix string `json:"downloadMirrorPrefix"`
}

// AppSettings 是 Mote 全局设置根结构。
type AppSettings struct {
	Appearance AppearanceSettings `json:"appearance"`
	Behavior   BehaviorSettings   `json:"behavior"`
}

// Snapshot 返回给前端的设置与运行路径状态。
type Snapshot struct {
	Settings    AppSettings `json:"settings"`
	DataDir     string      `json:"dataDir"`
	EnginesDir  string      `json:"enginesDir"`
	BackupsDir  string      `json:"backupsDir"`
	AppVersion  string      `json:"appVersion"`
	NativeReady bool        `json:"nativeReady"`
}

func DefaultSettings() AppSettings {
	return AppSettings{
		Appearance: AppearanceSettings{
			ThemeMode:   "system",
			AccentColor: "#2563EB",
			FontSize:    14,
			UIScale:     100,
		},
		Behavior: BehaviorSettings{
			CloseToTray:          true,
			OpenAtLogin:          false,
			DownloadMirrorPrefix: "",
		},
	}
}

type Runtime struct {
	mu          sync.RWMutex
	store       *persistence.Store
	paths       foundation.AppPaths
	current     AppSettings
	onBroadcast func(topic string, payload any)
}

func NewRuntime(store *persistence.Store, paths foundation.AppPaths, onBroadcast func(topic string, payload any)) *Runtime {
	r := &Runtime{
		store:       store,
		paths:       paths,
		current:     DefaultSettings(),
		onBroadcast: onBroadcast,
	}
	r.load()
	return r
}

func (r *Runtime) load() {
	if r.store == nil {
		return
	}
	raw, ok, err := r.store.GetDocument(context.Background(), settingsNamespace, settingsDocKey)
	if err != nil || !ok || strings.TrimSpace(raw) == "" {
		return
	}
	loaded := DefaultSettings()
	if json.Unmarshal([]byte(raw), &loaded) == nil {
		r.current = normalizeSettings(loaded)
	}
}

func normalizeSettings(s AppSettings) AppSettings {
	mode := strings.ToLower(strings.TrimSpace(s.Appearance.ThemeMode))
	if mode != "light" && mode != "dark" && mode != "system" {
		mode = "system"
	}
	s.Appearance.ThemeMode = mode
	accent := strings.TrimSpace(s.Appearance.AccentColor)
	if !strings.HasPrefix(accent, "#") || (len(accent) != 7 && len(accent) != 4) {
		accent = "#2563EB"
	}
	s.Appearance.AccentColor = strings.ToUpper(accent)
	if s.Appearance.FontSize != 14 && s.Appearance.FontSize != 16 && s.Appearance.FontSize != 18 {
		s.Appearance.FontSize = 14
	}
	if s.Appearance.UIScale < 85 || s.Appearance.UIScale > 130 {
		s.Appearance.UIScale = 100
	}
	s.Behavior.DownloadMirrorPrefix = strings.TrimRight(strings.TrimSpace(s.Behavior.DownloadMirrorPrefix), "/")
	return s
}

func (r *Runtime) Snapshot() Snapshot {
	r.mu.RLock()
	cur := r.current
	r.mu.RUnlock()
	return Snapshot{
		Settings:    cur,
		DataDir:     r.paths.DataDir,
		EnginesDir:  r.paths.EnginesDir,
		BackupsDir:  r.paths.BackupsDir,
		AppVersion:  foundation.AppVersion(),
		NativeReady: foundation.IsDesktopNativeReady(),
	}
}

func (r *Runtime) RefreshStartupStatus() Snapshot {
	if foundation.IsDesktopNativeReady() {
		enabled := foundation.OpenAtLogin()
		r.mu.Lock()
		r.current.Behavior.OpenAtLogin = enabled
		r.mu.Unlock()
	}
	return r.Snapshot()
}

func (r *Runtime) Update(ctx context.Context, next AppSettings) (Snapshot, error) {
	normalized := normalizeSettings(next)
	r.mu.RLock()
	prevOpenAtLogin := r.current.Behavior.OpenAtLogin
	r.mu.RUnlock()

	if prevOpenAtLogin != normalized.Behavior.OpenAtLogin && foundation.IsDesktopNativeReady() {
		if err := foundation.SetOpenAtLogin(normalized.Behavior.OpenAtLogin); err != nil {
			return r.Snapshot(), fmt.Errorf("同步系统开机自启状态失败: %w", err)
		}
	}

	raw, err := json.Marshal(normalized)
	if err != nil {
		return r.Snapshot(), err
	}
	if r.store != nil {
		if err = r.store.PutDocument(ctx, settingsNamespace, settingsDocKey, string(raw), time.Now().UnixMilli()); err != nil {
			return r.Snapshot(), err
		}
		_, _ = r.store.WriteTraceBatch(ctx, map[string]string{
			"settings.theme_mode":    normalized.Appearance.ThemeMode,
			"settings.accent_color":  normalized.Appearance.AccentColor,
			"settings.font_size":     fmt.Sprintf("%d", normalized.Appearance.FontSize),
			"settings.ui_scale":      fmt.Sprintf("%d", normalized.Appearance.UIScale),
			"settings.close_to_tray": fmt.Sprintf("%t", normalized.Behavior.CloseToTray),
		}, time.Now().UnixMilli())
	}

	r.mu.Lock()
	r.current = normalized
	r.mu.Unlock()

	snap := r.Snapshot()
	if r.onBroadcast != nil {
		r.onBroadcast("settings.updated", snap)
	}
	return snap, nil
}

// ExportBackup 导出设置与配置快照；若提供 passphrase 则使用 PBKDF2+AES-256-GCM 加密并附带单文件离线 HTML 解密器。
func (r *Runtime) ExportBackup(passphrase string, extraPayload map[string]any) (string, string, error) {
	bundle := map[string]any{
		"format":     "mote-backup-v1",
		"version":    foundation.AppVersion(),
		"exportedAt": time.Now().UTC().Format(time.RFC3339),
		"settings":   r.Snapshot().Settings,
	}
	for k, v := range extraPayload {
		bundle[k] = v
	}
	ts := time.Now().Format("20060102-150405")
	if strings.TrimSpace(passphrase) == "" {
		plainJSON, err := json.MarshalIndent(bundle, "", "  ")
		if err != nil {
			return "", "", err
		}
		outPath := filepath.Join(r.paths.BackupsDir, fmt.Sprintf("mote-backup-%s.json", ts))
		if writeErr := persistence.AtomicWriteFile(outPath, plainJSON, 0o600); writeErr != nil {
			return "", "", writeErr
		}
		return outPath, "", nil
	}

	compactJSON, err := json.Marshal(bundle)
	if err != nil {
		return "", "", err
	}
	compressed, err := persistence.GzipCompress(compactJSON)
	if err != nil {
		return "", "", err
	}
	salt, nonce, ct, iters, encErr := persistence.EncryptWithPassphrase(passphrase, compressed)
	if encErr != nil {
		return "", "", encErr
	}
	envelope := map[string]any{
		"format":      "mote-encrypted-backup-v1",
		"kdf":         "PBKDF2-SHA256",
		"cipher":      "AES-256-GCM",
		"compression": "gzip",
		"iterations":  iters,
		"salt":        salt,
		"nonce":       nonce,
		"ciphertext":  ct,
		"exportedAt":  time.Now().UTC().Format(time.RFC3339),
	}
	encBytes, err := json.Marshal(envelope)
	if err != nil {
		return "", "", err
	}

	encPath := filepath.Join(r.paths.BackupsDir, fmt.Sprintf("mote-backup-%s.mote.enc.json", ts))
	if err = persistence.AtomicWriteFile(encPath, encBytes, 0o600); err != nil {
		return "", "", err
	}
	htmlPath := filepath.Join(r.paths.BackupsDir, fmt.Sprintf("mote-decryptor-%s.html", ts))
	htmlDoc := BuildOfflineDecryptorHTML(string(encBytes))
	if err = persistence.AtomicWriteFile(htmlPath, []byte(htmlDoc), 0o644); err != nil {
		return encPath, "", err
	}
	return encPath, htmlPath, nil
}

// ComputeDirectoryBytes 计算目录真实磁盘占用字节数。
func ComputeDirectoryBytes(root string) int64 {
	var total int64
	_ = filepath.WalkDir(root, func(_ string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, statErr := d.Info(); statErr == nil {
			total += info.Size()
		}
		return nil
	})
	return total
}
