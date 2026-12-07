package background

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/contract"
	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/persistence"
	"mote/backend/internal/feature/boundless"
	"mote/backend/internal/feature/freebies"
	"mote/backend/internal/feature/settings"
	"mote/backend/internal/feature/systools"
)

func (g *RuntimeGraph) resolveDialogDefaultDir(explicitDir, traceKey string) string {
	if clean := strings.TrimSpace(explicitDir); clean != "" {
		return clean
	}
	if g.Store == nil || traceKey == "" {
		return ""
	}
	saved := strings.TrimSpace(g.Store.ReadTrace(traceKey))
	if saved == "" {
		return ""
	}
	if info, err := os.Stat(saved); err == nil && info.IsDir() {
		return saved
	}
	return ""
}

func (g *RuntimeGraph) rememberDialogDir(ctx context.Context, traceKey, pickedPath string, isDir bool) {
	if g.Store == nil || traceKey == "" {
		return
	}
	clean := strings.TrimSpace(pickedPath)
	if clean == "" {
		return
	}
	dir := clean
	if !isDir {
		dir = filepath.Dir(clean)
	}
	if dir == "" || dir == "." {
		return
	}
	updates := map[string]string{traceKey: dir}
	if _, err := g.Store.WriteTraceBatch(ctx, updates, time.Now().UnixMilli()); err == nil && g.RPCServer != nil {
		g.RPCServer.Broadcast("trace.updated", map[string]any{"updates": updates})
	}
}

func (g *RuntimeGraph) registerCoreRPC() {
	reg := g.RPCServer.Register

	reg("host.windowStatus", func(_ context.Context, _ json.RawMessage) (any, error) {
		return g.WindowStatus(), nil
	})
	reg("host.minimizeWindow", func(_ context.Context, _ json.RawMessage) (any, error) {
		if g.WindowHost != nil {
			_ = g.WindowHost.MinimizeWindow()
		}
		return map[string]any{"ok": true}, nil
	})
	reg("host.maximizeWindow", func(_ context.Context, _ json.RawMessage) (any, error) {
		if g.WindowHost != nil {
			_ = g.WindowHost.MaximizeWindow()
		}
		return map[string]any{"ok": true}, nil
	})
	reg("host.closeWindow", func(_ context.Context, _ json.RawMessage) (any, error) {
		if g.WindowHost != nil {
			return map[string]any{"ok": true}, g.WindowHost.CloseWindow()
		}
		return map[string]any{"ok": true}, nil
	})
	reg("host.openPath", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ Path string `json:"path"` }](raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, foundation.OpenPath(p.Path)
	})
	reg("host.showInFolder", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ Path string `json:"path"` }](raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, foundation.ShowItemInFolder(p.Path)
	})
	reg("host.openExternal", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ URL string `json:"url"` }](raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, foundation.OpenExternalURL(p.URL)
	})
	reg("host.pickFile", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Title      string `json:"title"`
			DefaultDir string `json:"defaultDir"`
		}](raw)
		if err != nil {
			return nil, err
		}
		defDir := g.resolveDialogDefaultDir(p.DefaultDir, "shell.last_file_dir")
		files, pickErr := foundation.PickFiles(p.Title, defDir, false, nil)
		if pickErr != nil || len(files) == 0 {
			return map[string]any{"path": nil}, nil
		}
		g.rememberDialogDir(ctx, "shell.last_file_dir", files[0], false)
		return map[string]any{"path": files[0]}, nil
	})
	reg("host.pickFiles", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Title      string   `json:"title"`
			DefaultDir string   `json:"defaultDir"`
			Extensions []string `json:"extensions"`
		}](raw)
		if err != nil {
			return nil, err
		}
		var filters []foundation.FileFilter
		if len(p.Extensions) > 0 {
			filters = []foundation.FileFilter{{Name: "支持的文件", Extensions: p.Extensions}}
		}
		defDir := g.resolveDialogDefaultDir(p.DefaultDir, "shell.last_file_dir")
		files, pickErr := foundation.PickFiles(p.Title, defDir, true, filters)
		if pickErr != nil || files == nil {
			return map[string]any{"paths": []string{}}, nil
		}
		if len(files) > 0 {
			g.rememberDialogDir(ctx, "shell.last_file_dir", files[0], false)
		}
		return map[string]any{"paths": files}, nil
	})
	reg("host.pickDirectory", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Title      string `json:"title"`
			DefaultDir string `json:"defaultDir"`
		}](raw)
		if err != nil {
			return nil, err
		}
		defDir := g.resolveDialogDefaultDir(p.DefaultDir, "shell.last_file_dir")
		dirs, pickErr := foundation.PickDirectories(p.Title, defDir, false)
		if pickErr != nil || len(dirs) == 0 {
			return map[string]any{"path": nil}, nil
		}
		g.rememberDialogDir(ctx, "shell.last_file_dir", dirs[0], true)
		return map[string]any{"path": dirs[0]}, nil
	})
	reg("host.pickSavePath", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Title       string   `json:"title"`
			DefaultName string   `json:"defaultName"`
			Extensions  []string `json:"extensions"`
		}](raw)
		if err != nil {
			return nil, err
		}
		var filters []foundation.FileFilter
		if len(p.Extensions) > 0 {
			filters = []foundation.FileFilter{{Name: "导出文件", Extensions: p.Extensions}}
		}
		defName := p.DefaultName
		if defName != "" && !filepath.IsAbs(defName) && filepath.Dir(defName) == "." {
			if savedDir := g.resolveDialogDefaultDir("", "shell.last_save_dir"); savedDir != "" {
				defName = filepath.Join(savedDir, defName)
			}
		}
		dest, pickErr := foundation.SaveFileDialog(p.Title, defName, filters)
		if pickErr != nil || dest == "" {
			return map[string]any{"path": nil}, nil
		}
		g.rememberDialogDir(ctx, "shell.last_save_dir", dest, false)
		return map[string]any{"path": dest}, nil
	})
	reg("host.saveFileAs", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			SourcePath  string `json:"sourcePath"`
			Title       string `json:"title"`
			DefaultName string `json:"defaultName"`
		}](raw)
		if err != nil {
			return nil, err
		}
		src := filepath.Clean(p.SourcePath)
		data, err := os.ReadFile(src)
		if err != nil {
			return nil, fmt.Errorf("读取源文件失败: %w", err)
		}
		defPath := p.DefaultName
		if defPath == "" {
			defPath = filepath.Base(src)
		}
		if !filepath.IsAbs(defPath) && filepath.Dir(defPath) == "." {
			if savedDir := g.resolveDialogDefaultDir("", "shell.last_save_dir"); savedDir != "" {
				defPath = filepath.Join(savedDir, defPath)
			}
		}
		dest, err := foundation.SaveFileDialog(p.Title, defPath, nil)
		if err != nil || dest == "" {
			return map[string]any{"savedPath": nil}, nil
		}
		if err = persistence.AtomicWriteFile(dest, data, 0o644); err != nil {
			return nil, err
		}
		g.rememberDialogDir(ctx, "shell.last_save_dir", dest, false)
		return map[string]any{"savedPath": dest}, nil
	})
	reg("host.writeClipboard", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ Text string `json:"text"` }](raw)
		if err != nil {
			return nil, err
		}
		_ = foundation.WriteClipboardText(p.Text)
		return map[string]any{"ok": true}, nil
	})
	reg("host.readClipboard", func(_ context.Context, _ json.RawMessage) (any, error) {
		return map[string]any{"text": foundation.ReadClipboardText()}, nil
	})
	reg("host.registerLocalFiles", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ Paths []string `json:"paths"` }](raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"files": g.RPCServer.RegisterLocalFiles(p.Paths)}, nil
	})

	reg("trace.snapshot", func(_ context.Context, _ json.RawMessage) (any, error) {
		return g.Store.TraceSnapshot(), nil
	})
	reg("trace.writeBatch", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Updates map[string]string `json:"updates"`
		}](raw)
		if err != nil {
			return nil, err
		}
		snap, writeErr := g.Store.WriteTraceBatch(ctx, p.Updates, time.Now().UnixMilli())
		if writeErr != nil {
			return nil, writeErr
		}
		g.applyTraceSideEffects(p.Updates)
		if len(p.Updates) > 0 {
			g.RPCServer.Broadcast("trace.updated", map[string]any{"updates": p.Updates})
		}
		return snap, nil
	})

	reg("settings.snapshot", func(_ context.Context, _ json.RawMessage) (any, error) {
		return g.SettingsRuntime.Snapshot(), nil
	})
	reg("settings.update", func(ctx context.Context, raw json.RawMessage) (any, error) {
		next, err := contract.DecodeParams[settings.AppSettings](raw)
		if err != nil {
			return nil, err
		}
		return g.SettingsRuntime.Update(ctx, next)
	})
	reg("settings.exportBackup", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ Passphrase string `json:"passphrase"` }](raw)
		if err != nil {
			return nil, err
		}
		extra := map[string]any{
			"aiBundle": g.AIRuntime.Transfer.ExportSyncBundle(ctx),
		}
		if g.SysToolsRuntime != nil {
			extra["taskbarConfig"] = g.SysToolsRuntime.ExportTaskbarConfig()
			extra["hostsProfiles"] = g.SysToolsRuntime.ExportHostsProfiles()
		}
		if g.BoundlessRuntime != nil {
			extra["boundlessConfig"] = g.BoundlessRuntime.ExportPortableConfig()
		}
		if g.FreebiesRuntime != nil {
			extra["freebies"] = g.FreebiesRuntime.ExportPortableBundle(ctx)
		}
		if g.Store != nil {
			extra["trace"] = g.Store.PortableTraceSnapshot()
		}
		backupPath, htmlPath, expErr := g.SettingsRuntime.ExportBackup(p.Passphrase, extra)
		if expErr != nil {
			return nil, expErr
		}
		return map[string]any{
			"backupPath":        backupPath,
			"decryptorHtmlPath": htmlPath,
		}, nil
	})
	reg("settings.previewBackup", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Path       string `json:"path"`
			Passphrase string `json:"passphrase"`
		}](raw)
		if err != nil {
			return nil, err
		}
		prev, _, err := settings.PreviewBackup(p.Path, p.Passphrase)
		return prev, err
	})
	reg("settings.importBackup", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Path            string `json:"path"`
			Passphrase      string `json:"passphrase"`
			RestoreSettings bool   `json:"restoreSettings"`
			RestoreAI       bool   `json:"restoreAI"`
		}](raw)
		if err != nil {
			return nil, err
		}
		prev, bundle, err := settings.PreviewBackup(p.Path, p.Passphrase)
		if err != nil {
			return nil, err
		}
		if prev.NeedsPassword || bundle == nil {
			return nil, fmt.Errorf("该备份已加密，请先输入解密主密码")
		}
		restoredSettings := false
		if p.RestoreSettings && bundle.Settings != nil {
			if _, err = g.SettingsRuntime.UpdateFromBackup(ctx, *bundle.Settings); err != nil {
				return nil, err
			}
			restoredSettings = true
		}
		if p.RestoreSettings && g.SysToolsRuntime != nil {
			if len(bundle.TaskbarConfig) > 0 && string(bundle.TaskbarConfig) != "null" {
				var tbCfg contract.TaskbarMonitorConfig
				if json.Unmarshal(bundle.TaskbarConfig, &tbCfg) == nil {
					if err = g.SysToolsRuntime.ApplyTaskbarConfig(ctx, tbCfg, "merge"); err != nil {
						return nil, err
					}
				}
			}
			if len(bundle.HostsProfiles) > 0 && string(bundle.HostsProfiles) != "null" {
				var hosts []systools.HostsProfile
				if json.Unmarshal(bundle.HostsProfiles, &hosts) == nil {
					if _, _, _, _, err = g.SysToolsRuntime.ApplyHostsProfiles(ctx, hosts, "merge"); err != nil {
						return nil, err
					}
				}
			}
		}
		if p.RestoreSettings && g.BoundlessRuntime != nil && len(bundle.BoundlessConfig) > 0 && string(bundle.BoundlessConfig) != "null" {
			var bCfg boundless.PortableConfig
			if json.Unmarshal(bundle.BoundlessConfig, &bCfg) == nil {
				if err = g.BoundlessRuntime.ApplyPortableConfig(ctx, bCfg, "merge"); err != nil {
					return nil, err
				}
			}
		}
		if p.RestoreSettings && g.FreebiesRuntime != nil && len(bundle.Freebies) > 0 && string(bundle.Freebies) != "null" {
			var fb freebies.PortableBundle
			if json.Unmarshal(bundle.Freebies, &fb) == nil {
				if err = g.FreebiesRuntime.ApplyPortableBundle(ctx, fb, "merge"); err != nil {
					return nil, err
				}
			}
		}
		if (p.RestoreSettings || p.RestoreAI) && g.Store != nil && len(bundle.Trace) > 0 {
			cleanTrace := make(map[string]string, len(bundle.Trace))
			for k, v := range bundle.Trace {
				cleanKey := strings.TrimSpace(k)
				if cleanKey == "" || g.Store.IsNonPortableTraceKey(cleanKey) {
					continue
				}
				isAIKey := isAITraceNamespaceKey(cleanKey)
				if (isAIKey && !p.RestoreAI) || (!isAIKey && !p.RestoreSettings) {
					continue
				}
				cleanTrace[cleanKey] = v
			}
			if len(cleanTrace) > 0 {
				if _, err = g.Store.WriteTraceBatch(ctx, cleanTrace, time.Now().UnixMilli()); err != nil {
					return nil, err
				}
				g.applyTraceSideEffects(cleanTrace)
				if g.RPCServer != nil {
					g.RPCServer.Broadcast("trace.updated", map[string]any{"updates": cleanTrace})
				}
			}
		}
		accCnt := 0
		if p.RestoreAI && len(bundle.AIBundle) > 0 {
			var aiBundle spi.PortableBundleV2
			if err = json.Unmarshal(bundle.AIBundle, &aiBundle); err != nil {
				return nil, err
			}
			if err = g.AIRuntime.Transfer.ApplySyncBundle(ctx, aiBundle, "merge"); err != nil {
				return nil, err
			}
			accCnt = len(aiBundle.Accounts)
		}
		return map[string]any{
			"restoredSettings": restoredSettings,
			"restoredAccounts": accCnt,
		}, nil
	})

	reg("diagnostics.queryLogs", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Level   string `json:"level"`
			Scope   string `json:"scope"`
			Keyword string `json:"keyword"`
			Limit   int    `json:"limit"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"entries": g.Logger.Query(p.Level, p.Scope, p.Keyword, p.Limit)}, nil
	})
	reg("diagnostics.clearLogs", func(_ context.Context, _ json.RawMessage) (any, error) {
		g.Logger.Clear()
		return map[string]any{"ok": true}, nil
	})
}

func isAITraceNamespaceKey(key string) bool {
	if strings.HasPrefix(key, "ai.") {
		return true
	}
	for _, plug := range defaultAIPlugins() {
		id := strings.ToLower(strings.TrimSpace(plug.Descriptor().ID))
		if id != "" && strings.HasPrefix(key, id+".") {
			return true
		}
	}
	return false
}
