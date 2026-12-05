package background

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"mote/backend/internal/core/contract"
	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/persistence"
	"mote/backend/internal/core/platform"
	"mote/backend/internal/feature/settings"
)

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
	reg("host.pickFile", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Title      string `json:"title"`
			DefaultDir string `json:"defaultDir"`
		}](raw)
		if err != nil {
			return nil, err
		}
		files, pickErr := foundation.PickFiles(p.Title, p.DefaultDir, false, nil)
		if pickErr != nil || len(files) == 0 {
			return map[string]any{"path": nil}, nil
		}
		return map[string]any{"path": files[0]}, nil
	})
	reg("host.pickFiles", func(_ context.Context, raw json.RawMessage) (any, error) {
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
		files, pickErr := foundation.PickFiles(p.Title, p.DefaultDir, true, filters)
		if pickErr != nil || files == nil {
			return map[string]any{"paths": []string{}}, nil
		}
		return map[string]any{"paths": files}, nil
	})
	reg("host.pickDirectory", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Title      string `json:"title"`
			DefaultDir string `json:"defaultDir"`
		}](raw)
		if err != nil {
			return nil, err
		}
		dirs, pickErr := foundation.PickDirectories(p.Title, p.DefaultDir, false)
		if pickErr != nil || len(dirs) == 0 {
			return map[string]any{"path": nil}, nil
		}
		return map[string]any{"path": dirs[0]}, nil
	})
	reg("host.saveFileAs", func(_ context.Context, raw json.RawMessage) (any, error) {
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
		dest, err := foundation.SaveFileDialog(p.Title, defPath, nil)
		if err != nil || dest == "" {
			return map[string]any{"savedPath": nil}, nil
		}
		if err = persistence.AtomicWriteFile(dest, data, 0o644); err != nil {
			return nil, err
		}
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
	reg("host.moveToTrash", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ Paths []string `json:"paths"` }](raw)
		if err != nil {
			return nil, err
		}
		if err = platform.MoveToTrash(p.Paths); err != nil {
			return nil, err
		}
		return map[string]any{"trashed": len(p.Paths)}, nil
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
		g.refreshTrayIfTraceAffected(p.Updates)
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
	reg("settings.exportBackup", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ Passphrase string `json:"passphrase"` }](raw)
		if err != nil {
			return nil, err
		}
		backupPath, htmlPath, expErr := g.SettingsRuntime.ExportBackup(p.Passphrase, map[string]any{
			"aihubAccounts": g.AIHubRuntime.ExportBackupAccounts(),
			"mcpServers":    []any{},
		})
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
			RestoreAIHub    bool   `json:"restoreAIHub"`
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
			if _, err = g.SettingsRuntime.Update(ctx, *bundle.Settings); err != nil {
				return nil, err
			}
			restoredSettings = true
		}
		accCnt, mcpCnt := 0, 0
		if p.RestoreAIHub {
			accCnt, mcpCnt, err = g.AIHubRuntime.ImportBackupData(ctx, bundle.AIHubAccounts, bundle.MCPServers)
			if err != nil {
				return nil, err
			}
		}
		return map[string]any{
			"restoredSettings": restoredSettings,
			"restoredAccounts": accCnt,
			"restoredMcps":     mcpCnt,
		}, nil
	})

	reg("jobs.snapshot", func(_ context.Context, _ json.RawMessage) (any, error) {
		return map[string]any{
			"jobs":        g.JobManager.Snapshot(),
			"activeCount": g.JobManager.ActiveCount(),
		}, nil
	})
	reg("jobs.cancel", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ JobID string `json:"jobId"` }](raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"cancelled": g.JobManager.Cancel(p.JobID)}, nil
	})
	reg("jobs.clearCompleted", func(_ context.Context, _ json.RawMessage) (any, error) {
		return map[string]any{"removed": g.JobManager.ClearCompleted()}, nil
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

	reg("engines.snapshot", func(_ context.Context, _ json.RawMessage) (any, error) {
		return g.EngineRuntime.Snapshot(), nil
	})
	reg("engines.rescan", func(_ context.Context, _ json.RawMessage) (any, error) {
		return g.EngineRuntime.Rescan(), nil
	})
	reg("engines.install", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ EngineID string `json:"engineId"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.EngineRuntime.Install(p.EngineID)
	})
	reg("engines.uninstall", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ EngineID string `json:"engineId"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.EngineRuntime.Uninstall(p.EngineID)
	})
	reg("engines.bindCustomPath", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			EngineID   string `json:"engineId"`
			BinaryPath string `json:"binaryPath"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.EngineRuntime.BindCustomPath(ctx, p.EngineID, p.BinaryPath)
	})
	reg("engines.installModel", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ ModelID string `json:"modelId"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.EngineRuntime.InstallModel(p.ModelID)
	})
	reg("engines.uninstallModel", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ ModelID string `json:"modelId"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.EngineRuntime.UninstallModel(p.ModelID)
	})
}
