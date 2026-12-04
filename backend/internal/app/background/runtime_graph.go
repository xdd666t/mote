package background

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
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
	"mote/backend/internal/feature/engines"
	"mote/backend/internal/feature/settings"
)

// WindowHost 抽象桌面端 WebView 窗口生命周期与原生对话框动作。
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
	StaticFS       fs.FS
	WindowHost     WindowHost
	OnRequestQuit  func()
}

// RuntimeGraph 是 Mote 后端唯一组合根，持有全部核心原语与无头业务运行时。
type RuntimeGraph struct {
	Paths           foundation.AppPaths
	Store           *persistence.Store
	Vault           *persistence.SecretVault
	Logger          *logging.Logger
	HTTPClient      *netutil.Client
	JobManager      *jobs.Manager
	SettingsRuntime *settings.Runtime
	EngineRuntime   *engines.Runtime
	AIHubRuntime    *aihub.Runtime
	RPCServer       *desktopipc.Server
	WindowHost      WindowHost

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
		HTTPClient: httpClient,
		WindowHost: cfg.WindowHost,
	}

	g.RPCServer = desktopipc.NewServer(desktopipc.ServerConfig{
		ListenAddr:   cfg.ListenAddr,
		DataDir:      paths.DataDir,
		SessionToken: cfg.SessionToken,
		RequireToken: cfg.RequireToken,
		StaticFS:     cfg.StaticFS,
		OnWake: func() error {
			return g.ReattachWebWindow()
		},
	})

	broadcast := func(topic string, payload any) {
		g.RPCServer.Broadcast(topic, payload)
	}

	g.JobManager = jobs.NewManager(store, 3, broadcast)
	g.SettingsRuntime = settings.NewRuntime(store, paths, broadcast)
	g.EngineRuntime = engines.NewRuntime(
		paths,
		store,
		httpClient,
		g.JobManager,
		logger,
		func() string { return g.SettingsRuntime.Snapshot().Settings.Behavior.DownloadMirrorPrefix },
		broadcast,
	)
	g.AIHubRuntime = aihub.NewRuntime(
		paths,
		store,
		vault,
		logger,
		g.EngineRuntime.ResolveBinary,
		broadcast,
	)

	g.registerAllRPC()

	if err = g.RPCServer.Start(); err != nil {
		_ = g.Shutdown(context.Background())
		return nil, err
	}

	// 若用户开启了 AI 网关自启，后台启动后立即拉起本地代理
	if g.AIHubRuntime.Snapshot().Config.AutoStart {
		_, _ = g.AIHubRuntime.StartProxy()
	}
	logger.Info("runtime", "Mote 本地无头运行时就绪 (v%s, %s)", foundation.AppVersion(), g.RPCServer.BaseURL())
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
	if g.AIHubRuntime != nil && g.AIHubRuntime.IsProxyRunning() {
		return true
	}
	return false
}

func (g *RuntimeGraph) BuildSmokeSnapshot() map[string]any {
	return map[string]any{
		"version":         foundation.AppVersion(),
		"platformKey":     platform.PlatformKey(),
		"windowAttached":  g.WindowHost != nil && g.WindowHost.IsWindowAttached(),
		"registeredRPCs":  len(g.RPCServer.RegisteredMethods()),
		"enginesTotal":    g.EngineRuntime.Snapshot().TotalCount,
		"enginesReady":    g.EngineRuntime.Snapshot().ReadyCount,
		"aiProxyRunning":  g.AIHubRuntime.IsProxyRunning(),
	}
}

// Shutdown 按逆依赖顺序优雅停机：停入口接流 -> 停 AI 网关 -> 排空后台任务 -> 关连接池 -> 关 SQLite。
func (g *RuntimeGraph) Shutdown(ctx context.Context) error {
	var firstErr error
	g.shutdownOnce.Do(func() {
		if g.RPCServer != nil {
			if err := g.RPCServer.Shutdown(ctx); err != nil && firstErr == nil {
				firstErr = err
			}
		}
		if g.AIHubRuntime != nil {
			if err := g.AIHubRuntime.Shutdown(ctx); err != nil && firstErr == nil {
				firstErr = err
			}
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

func (g *RuntimeGraph) registerAllRPC() {
	reg := g.RPCServer.Register

	// 1. 宿主窗口与系统动作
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
	reg("host.writeClipboard", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ Text string `json:"text"` }](raw)
		if err != nil {
			return nil, err
		}
		_ = foundation.WriteClipboardText(p.Text)
		return map[string]any{"ok": true}, nil
	})

	// 2. 操作轨迹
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

	// 3. 设置与备份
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
		aiSnap := g.AIHubRuntime.Snapshot()
		backupPath, htmlPath, expErr := g.SettingsRuntime.ExportBackup(p.Passphrase, map[string]any{
			"aihubConfig": aiSnap.Config,
			"mcpServers":  aiSnap.MCPServers,
		})
		if expErr != nil {
			return nil, expErr
		}
		return map[string]any{
			"backupPath":        backupPath,
			"decryptorHtmlPath": htmlPath,
		}, nil
	})

	// 4. 任务队列与诊断日志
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

	// 5. 引擎中心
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

	// 6. AI 额度切换与多通道调度中心
	reg("aihub.snapshot", func(_ context.Context, _ json.RawMessage) (any, error) {
		return g.AIHubRuntime.Snapshot(), nil
	})
	reg("aihub.updateConfig", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[aihub.ProxyConfig](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.UpdateConfig(ctx, p)
	})
	reg("aihub.startProxy", func(_ context.Context, _ json.RawMessage) (any, error) {
		return g.AIHubRuntime.StartProxy()
	})
	reg("aihub.stopProxy", func(ctx context.Context, _ json.RawMessage) (any, error) {
		return g.AIHubRuntime.StopProxy(ctx)
	})
	reg("aihub.upsertAccount", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[aihub.AccountUpsertInput](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.UpsertAccount(ctx, p)
	})
	reg("aihub.deleteAccount", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ ID string `json:"id"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.DeleteAccount(ctx, p.ID)
	})
	reg("aihub.reorderAccounts", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			OrderedIDs []string `json:"orderedIds"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.ReorderAccounts(ctx, p.OrderedIDs)
	})
	reg("aihub.resetCooldown", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ ID string `json:"id"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.ResetAccountCooldown(ctx, p.ID)
	})
	reg("aihub.upsertCLIProfile", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[aihub.CLIProfileUpsertInput](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.UpsertCLIProfile(ctx, p)
	})
	reg("aihub.deleteCLIProfile", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ ID string `json:"id"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.DeleteCLIProfile(ctx, p.ID)
	})
	reg("aihub.applyCLIProfile", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			Target           string `json:"target"`
			ProfileID        string `json:"profileId"`
			ConnectMoteProxy bool   `json:"connectMoteProxy"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.ApplyCLIProfile(ctx, p.Target, p.ProfileID, p.ConnectMoteProxy)
	})
	reg("aihub.upsertMCPServer", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[aihub.MCPServerSpec](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.UpsertMCPServer(ctx, p)
	})
	reg("aihub.deleteMCPServer", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ ID string `json:"id"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.DeleteMCPServer(ctx, p.ID)
	})
	reg("aihub.syncMCPToTarget", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ Target string `json:"target"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.SyncMCPToTarget(ctx, p.Target)
	})
	reg("aihub.restoreSnapshot", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ SnapshotID string `json:"snapshotId"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.RestoreSnapshot(ctx, p.SnapshotID)
	})
	reg("aihub.clearRequestLogs", func(_ context.Context, _ json.RawMessage) (any, error) {
		return g.AIHubRuntime.ClearRequestLogs(), nil
	})
}

// VerifyCatalogAlignment 确认所有 RPCSchemaCatalog 方法均已注册且无孤立未声明方法。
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
