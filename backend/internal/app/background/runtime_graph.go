package background

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"mote/backend/internal/app/desktopipc"
	"mote/backend/internal/core/foundation"
	netutil "mote/backend/internal/core/http"
	"mote/backend/internal/core/jobs"
	"mote/backend/internal/core/logging"
	"mote/backend/internal/core/persistence"
	"mote/backend/internal/core/platform"
	"mote/backend/internal/feature/aihub"
	"mote/backend/internal/feature/doc"
	"mote/backend/internal/feature/engines"
	"mote/backend/internal/feature/media"
	"mote/backend/internal/feature/settings"
	"mote/backend/internal/feature/sysgeek"
	"mote/backend/internal/feature/updater"
	"mote/backend/internal/feature/vision"
	"mote/backend/internal/feature/webdav"
)

type WindowHost interface {
	OpenWindow(targetURL string) error
	MinimizeWindow() error
	MaximizeWindow() error
	CloseWindow() error
	UnloadWindowToBackground() error
	IsWindowAttached() bool
}

type Config struct {
	CustomDataRoot string
	ListenAddr     string
	SessionToken   string
	RequireToken   bool
	StaticFS              fs.FS
	WindowHost            WindowHost
	FloatingCardHost      FloatingCardHost
	DesktopUpdateProvider updater.DesktopUpdateProvider
	OnAIHubUpdated        func(aihub.HubSnapshot)
	OnRequestQuit         func()
}

// RuntimeGraph 是 Mote 后端唯一组合根，持有全部核心原语与五大工坊无头运行时。
type RuntimeGraph struct {
	Paths           foundation.AppPaths
	Store           *persistence.Store
	Vault           *persistence.SecretVault
	Logger          *logging.Logger
	HTTPClient      *netutil.Client
	JobManager      *jobs.Manager
	SettingsRuntime *settings.Runtime
	UpdaterRuntime  *updater.Runtime
	EngineRuntime   *engines.Runtime
	AIHubRuntime    *aihub.Runtime
	VisionRuntime   *vision.Runtime
	DocRuntime      *doc.Runtime
	MediaRuntime    *media.Runtime
	SysGeekRuntime  *sysgeek.Runtime
	WebdavRuntime   *webdav.Runtime
	RPCServer        *desktopipc.Server
	WindowHost       WindowHost
	FloatingCardHost FloatingCardHost
	onAIHubUpdated   func(aihub.HubSnapshot)

	shutdownOnce sync.Once
}

func NewRuntimeGraph(cfg Config) (*RuntimeGraph, error) {
	paths, err := foundation.ResolveAppPaths(cfg.CustomDataRoot)
	if err != nil {
		return nil, err
	}
	store, err := persistence.OpenStore(paths.DBPath)
	if err != nil {
		return nil, err
	}
	vault, err := persistence.OpenSecretVault(paths.DataDir)
	if err != nil {
		_ = store.Close()
		return nil, err
	}

	logger := logging.NewLogger(1000)
	httpClient := netutil.NewClient(10 * time.Minute)

	g := &RuntimeGraph{
		Paths:      paths,
		Store:      store,
		Vault:      vault,
		Logger:     logger,
		HTTPClient:       httpClient,
		WindowHost:       cfg.WindowHost,
		FloatingCardHost: cfg.FloatingCardHost,
		onAIHubUpdated:   cfg.OnAIHubUpdated,
	}

	g.RPCServer = desktopipc.NewServer(desktopipc.ServerConfig{
		ListenAddr:   cfg.ListenAddr,
		DataDir:      paths.DataDir,
		StageDir:     filepath.Join(paths.TempDir, "staged"),
		SessionToken: cfg.SessionToken,
		RequireToken: cfg.RequireToken,
		StaticFS:     cfg.StaticFS,
		OnWake:       func() error { return g.ReattachWebWindow() },
	})

	broadcast := func(topic string, payload any) {
		g.RPCServer.Broadcast(topic, payload)
		if topic == "aihub.updated" && g.onAIHubUpdated != nil {
			if snap, ok := payload.(aihub.HubSnapshot); ok {
				g.onAIHubUpdated(snap)
			}
		}
	}

	g.JobManager = jobs.NewManager(store, 3, broadcast)
	g.SettingsRuntime = settings.NewRuntime(store, paths, broadcast)
	g.UpdaterRuntime = updater.NewRuntime(foundation.AppVersion(), store, logger, broadcast)
	if cfg.DesktopUpdateProvider != nil {
		g.UpdaterRuntime.SetDesktopUpdateProvider(cfg.DesktopUpdateProvider)
	}
	g.EngineRuntime = engines.NewRuntime(
		paths,
		store,
		httpClient,
		g.JobManager,
		logger,
		func() string { return g.SettingsRuntime.Snapshot().Settings.Behavior.DownloadMirrorPrefix },
		broadcast,
	)
	g.AIHubRuntime = aihub.NewRuntime(paths, store, vault, logger, broadcast)
	g.VisionRuntime = vision.NewRuntime(g.EngineRuntime.ResolveBinary, g.JobManager, logger)
	g.VisionRuntime.SetStore(store)
	g.DocRuntime = doc.NewRuntime(g.EngineRuntime.ResolveBinary, logger)
	g.MediaRuntime = media.NewRuntime(g.EngineRuntime.ResolveBinary, g.EngineRuntime.ResolveModelDir, g.JobManager, logger, paths.TempDir)
	g.SysGeekRuntime = sysgeek.NewRuntime(paths, store, logger)
	g.SysGeekRuntime.SetBinaryResolver(g.EngineRuntime.ResolveBinary)
	g.WebdavRuntime = webdav.NewRuntime(paths, store, vault, logger, g.newWebdavDataPort(), broadcast)

	g.registerCoreRPC()
	g.registerUpdaterRPC()
	g.registerWorkshopRPC()
	g.registerAIHubAdvancedRPC()
	g.registerWebdavRPC()
	g.registerVisionHTTP()

	if err = g.RPCServer.Start(); err != nil {
		_ = g.Shutdown(context.Background())
		return nil, err
	}

	logger.Info("runtime", "Mote 本地全能运行时就绪 (v%s, %s)", foundation.AppVersion(), g.RPCServer.BaseURL())
	return g, nil
}

func (g *RuntimeGraph) WindowStatus() map[string]any {
	attached := false
	if g.WindowHost != nil {
		attached = g.WindowHost.IsWindowAttached()
	}
	return map[string]any{
		"attached":    attached,
		"nativeReady": foundation.IsDesktopNativeReady(),
		"appVersion":  foundation.AppVersion(),
		"platformKey": platform.PlatformKey(),
		"httpBaseUrl": g.RPCServer.BaseURL(),
	}
}

func (g *RuntimeGraph) ReattachWebWindow() error {
	if g.WindowHost == nil {
		return nil
	}
	if err := g.WindowHost.OpenWindow(g.RPCServer.BaseURL()); err != nil {
		return err
	}
	g.RPCServer.Broadcast("host.windowState", g.WindowStatus())
	g.RPCServer.Broadcast("host.appForeground", map[string]any{"reason": "window_reattach"})
	return nil
}

func (g *RuntimeGraph) UnloadWebToBackground() error {
	if g.WindowHost == nil {
		return nil
	}
	if err := g.WindowHost.UnloadWindowToBackground(); err != nil {
		return err
	}
	g.RPCServer.Broadcast("host.windowState", g.WindowStatus())
	return nil
}

func (g *RuntimeGraph) HasActiveBackgroundWork() bool {
	if g.JobManager != nil && g.JobManager.ActiveCount() > 0 {
		return true
	}
	if g.SysGeekRuntime != nil && g.SysGeekRuntime.LANShareStatus().Running {
		return true
	}
	return false
}

func (g *RuntimeGraph) BuildSmokeSnapshot() map[string]any {
	return map[string]any{
		"version":        foundation.AppVersion(),
		"platformKey":    platform.PlatformKey(),
		"windowAttached": g.WindowHost != nil && g.WindowHost.IsWindowAttached(),
		"registeredRPCs": len(g.RPCServer.RegisteredMethods()),
		"enginesTotal":   g.EngineRuntime.Snapshot().TotalCount,
		"enginesReady":   g.EngineRuntime.Snapshot().ReadyCount,
	}
}

func (g *RuntimeGraph) Shutdown(ctx context.Context) error {
	var firstErr error
	g.shutdownOnce.Do(func() {
		if g.RPCServer != nil {
			if err := g.RPCServer.Shutdown(ctx); err != nil && firstErr == nil {
				firstErr = err
			}
		}
		if g.AIHubRuntime != nil {
			g.AIHubRuntime.Shutdown(ctx)
		}
		if g.UpdaterRuntime != nil {
			if err := g.UpdaterRuntime.Shutdown(ctx); err != nil && firstErr == nil {
				firstErr = err
			}
		}
		if g.SysGeekRuntime != nil {
			_ = g.SysGeekRuntime.Shutdown(ctx)
		}
		if g.WebdavRuntime != nil {
			_ = g.WebdavRuntime.Shutdown(ctx)
		}
		if g.JobManager != nil {
			if err := g.JobManager.Shutdown(ctx); err != nil && firstErr == nil {
				firstErr = err
			}
		}
		if g.HTTPClient != nil {
			g.HTTPClient.CloseIdleConnections()
		}
		if g.Store != nil {
			if err := g.Store.Close(); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	})
	return firstErr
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
		p, err := desktopipc.DecodeParams[struct{ Path string `json:"path"` }](raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, foundation.OpenPath(p.Path)
	})
	reg("host.showInFolder", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ Path string `json:"path"` }](raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, foundation.ShowItemInFolder(p.Path)
	})
	reg("host.openExternal", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ URL string `json:"url"` }](raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, foundation.OpenExternalURL(p.URL)
	})
	reg("host.pickFile", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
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
		p, err := desktopipc.DecodeParams[struct {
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
		p, err := desktopipc.DecodeParams[struct {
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
		p, err := desktopipc.DecodeParams[struct {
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
		p, err := desktopipc.DecodeParams[struct{ Text string `json:"text"` }](raw)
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
		p, err := desktopipc.DecodeParams[struct{ Paths []string `json:"paths"` }](raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"files": g.RPCServer.RegisterLocalFiles(p.Paths)}, nil
	})
	reg("host.moveToTrash", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ Paths []string `json:"paths"` }](raw)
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
		p, err := desktopipc.DecodeParams[struct {
			Updates map[string]string `json:"updates"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.Store.WriteTraceBatch(ctx, p.Updates, time.Now().UnixMilli())
	})

	reg("settings.snapshot", func(_ context.Context, _ json.RawMessage) (any, error) {
		return g.SettingsRuntime.Snapshot(), nil
	})
	reg("settings.update", func(ctx context.Context, raw json.RawMessage) (any, error) {
		next, err := desktopipc.DecodeParams[settings.AppSettings](raw)
		if err != nil {
			return nil, err
		}
		return g.SettingsRuntime.Update(ctx, next)
	})
	reg("settings.exportBackup", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ Passphrase string `json:"passphrase"` }](raw)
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
		p, err := desktopipc.DecodeParams[struct {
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
		p, err := desktopipc.DecodeParams[struct {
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
		p, err := desktopipc.DecodeParams[struct{ JobID string `json:"jobId"` }](raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"cancelled": g.JobManager.Cancel(p.JobID)}, nil
	})
	reg("jobs.clearCompleted", func(_ context.Context, _ json.RawMessage) (any, error) {
		return map[string]any{"removed": g.JobManager.ClearCompleted()}, nil
	})
	reg("diagnostics.queryLogs", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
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
		p, err := desktopipc.DecodeParams[struct{ EngineID string `json:"engineId"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.EngineRuntime.Install(p.EngineID)
	})
	reg("engines.uninstall", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ EngineID string `json:"engineId"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.EngineRuntime.Uninstall(p.EngineID)
	})
	reg("engines.bindCustomPath", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			EngineID   string `json:"engineId"`
			BinaryPath string `json:"binaryPath"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.EngineRuntime.BindCustomPath(ctx, p.EngineID, p.BinaryPath)
	})
	reg("engines.installModel", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ ModelID string `json:"modelId"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.EngineRuntime.InstallModel(p.ModelID)
	})
	reg("engines.uninstallModel", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ ModelID string `json:"modelId"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.EngineRuntime.UninstallModel(p.ModelID)
	})
}

func (g *RuntimeGraph) VerifyCatalogAlignment() error {
	registered := make(map[string]struct{})
	for _, m := range g.RPCServer.RegisteredMethods() {
		registered[m] = struct{}{}
	}
	catalogSet := make(map[string]struct{}, len(desktopipc.RPCSchemaCatalog))
	for _, entry := range desktopipc.RPCSchemaCatalog {
		catalogSet[entry.Method] = struct{}{}
		if _, ok := registered[entry.Method]; !ok {
			return fmt.Errorf("RPC 目录中声明了 %s，但后台未注册", entry.Method)
		}
	}
	for m := range registered {
		if _, ok := catalogSet[m]; !ok {
			return fmt.Errorf("后台注册了未声明的 RPC 方法: %s", m)
		}
	}
	return nil
}
