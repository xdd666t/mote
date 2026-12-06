package background

import (
	"context"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/app/desktopipc"
	"mote/backend/internal/core/contract"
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
	"mote/backend/internal/feature/systools"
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
	CustomDataRoot        string
	ListenAddr            string
	SessionToken          string
	RequireToken          bool
	StaticFS              fs.FS
	WindowHost            WindowHost
	TaskbarMonitorHost    contract.TaskbarMonitorHost
	TaskbarPopoverHost    contract.TaskbarPopoverHost
	FileUnlockerHost      contract.FileUnlockerWindowHost
	UsageWindowHost       contract.PlatformUsageWindowHost
	DesktopUpdateProvider contract.DesktopUpdateProvider
	OnTrayUpdated         func(contract.TrayContribution)
	OnRequestQuit         func()
}

// RuntimeGraph 是 Mote 后端唯一组合根，持有全部核心原语与五大工坊无头运行时。
type RuntimeGraph struct {
	Paths              foundation.AppPaths
	Store              *persistence.Store
	Vault              *persistence.SecretVault
	Logger             *logging.Logger
	HTTPClient         *netutil.Client
	JobManager         *jobs.Manager
	SettingsRuntime    *settings.Runtime
	UpdaterRuntime     *updater.Runtime
	EngineRuntime      *engines.Runtime
	AIHubRuntime       *aihub.Runtime
	VisionRuntime      *vision.Runtime
	DocRuntime         *doc.Runtime
	MediaRuntime       *media.Runtime
	SysToolsRuntime    *systools.Runtime
	SysGeekRuntime     *sysgeek.Runtime
	WebdavRuntime      *webdav.Runtime
	RPCServer          *desktopipc.Server
	WindowHost         WindowHost
	TaskbarMonitorHost contract.TaskbarMonitorHost
	TaskbarPopoverHost contract.TaskbarPopoverHost
	FileUnlockerHost   contract.FileUnlockerWindowHost
	UsageWindowHost    contract.PlatformUsageWindowHost
	trayContributors   []contract.TrayContributor
	onTrayUpdated      func(contract.TrayContribution)
	onNotify           func(title, body string)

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
		Paths:            paths,
		Store:            store,
		Vault:            vault,
		Logger:           logger,
		HTTPClient:         httpClient,
		WindowHost:         cfg.WindowHost,
		TaskbarMonitorHost: cfg.TaskbarMonitorHost,
		TaskbarPopoverHost: cfg.TaskbarPopoverHost,
		FileUnlockerHost:   cfg.FileUnlockerHost,
		UsageWindowHost:    cfg.UsageWindowHost,
		onTrayUpdated:      cfg.OnTrayUpdated,
	}

	g.RPCServer = desktopipc.NewServer(desktopipc.ServerConfig{
		ListenAddr:   cfg.ListenAddr,
		DataDir:      paths.DataDir,
		StageDir:     filepath.Join(paths.TempDir, "staged"),
		SessionToken: cfg.SessionToken,
		RequireToken: cfg.RequireToken,
		StaticFS:     cfg.StaticFS,
		OnWake:       func() error { return g.ReattachWebWindow() },
		OnWakeAction: func(act contract.WakeAction) error { return g.HandleWakeAction(act) },
	})

	// 自动汇聚注册全部自治业务工坊的 OperationTrace 命名空间与自定义 CORS 头
	for _, fc := range WorkshopFeatureContracts() {
		if fc.Trace != nil {
			if err = store.RegisterTraceNamespace(*fc.Trace); err != nil {
				_ = store.Close()
				return nil, fmt.Errorf("注册工坊 %s OperationTrace 命名空间失败: %w", fc.ID, err)
			}
		}
		if len(fc.CORSHeaders) > 0 {
			g.RPCServer.AllowCORSHeaders(fc.CORSHeaders...)
		}
	}

	broadcast := func(topic string, payload any) {
		g.RPCServer.Broadcast(topic, payload)
		if topic == "aihub.updated" && g.SysToolsRuntime != nil && g.AIHubRuntime != nil {
			g.SysToolsRuntime.NotifyAIQuotaUpdated(g.AIHubRuntime.BuildTaskbarQuotaSnapshot())
		}
		if (topic == "aihub.updated" || topic == "systools.taskbarState") && g.onTrayUpdated != nil {
			g.onTrayUpdated(g.TrayContribution())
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
	g.SysToolsRuntime = systools.NewRuntime(paths, store, logger, broadcast)
	g.trayContributors = []contract.TrayContributor{g.AIHubRuntime, g.SysToolsRuntime}
	g.VisionRuntime = vision.NewRuntime(g.EngineRuntime.ResolveBinary, g.JobManager, logger)
	g.VisionRuntime.SetStore(store)
	g.DocRuntime = doc.NewRuntime(g.EngineRuntime.ResolveBinary, logger)
	g.MediaRuntime = media.NewRuntime(g.EngineRuntime.ResolveBinary, g.EngineRuntime.ResolveModelDir, g.JobManager, logger, paths.TempDir)
	g.SysGeekRuntime = sysgeek.NewRuntime(paths, store, logger)
	g.SysGeekRuntime.SetBinaryResolver(g.EngineRuntime.ResolveBinary)
	g.WebdavRuntime = webdav.NewRuntime(paths, store, vault, logger, g.newWebdavDataPort(), broadcast)

	// 1. 平台核心与同步更新 RPC
	g.registerCoreRPC()
	g.registerUpdaterRPC()
	g.registerWebdavRPC()

	// 2. 五大自治业务工坊各自独立注册 RPC 与受控本地 HTTP 端点
	g.AIHubRuntime.RegisterRPC(g.RPCServer, aihub.RPCHostDeps{
		FocusMainWindow: func() error {
			if g.WindowHost == nil {
				return nil
			}
			return g.WindowHost.OpenWindow(g.RPCServer.BaseURL())
		},
		OnSelectTaskbarPlatform: func(platform string) {
			if g.TaskbarMonitorHost != nil {
				g.TaskbarMonitorHost.SelectPlatform(platform)
			}
		},
		OpenUsageWindow: func(target contract.PlatformUsageWindowTarget) (bool, error) {
			if g.TaskbarPopoverHost != nil {
				g.TaskbarPopoverHost.HidePopover()
			}
			if g.UsageWindowHost == nil {
				return false, nil
			}
			return g.UsageWindowHost.OpenUsageWindow(g.RPCServer.BaseURL(), target)
		},
		CloseUsageWindow: func() {
			if g.UsageWindowHost != nil {
				g.UsageWindowHost.CloseUsageWindow()
			}
		},
		MinimizeUsageWindow: func() {
			if g.UsageWindowHost != nil {
				g.UsageWindowHost.MinimizeUsageWindow()
			}
		},
		MaximizeUsageWindow: func() {
			if g.UsageWindowHost != nil {
				g.UsageWindowHost.MaximizeUsageWindow()
			}
		},
	})
	g.VisionRuntime.RegisterRPC(g.RPCServer)
	g.DocRuntime.RegisterRPC(g.RPCServer)
	g.MediaRuntime.RegisterRPC(g.RPCServer)
	g.SysToolsRuntime.RegisterRPC(g.RPCServer, systools.RPCHostDeps{
		TaskbarHost:  g.TaskbarMonitorHost,
		UnlockerHost: g.FileUnlockerHost,
		AIQuotaProvider: func() contract.TaskbarAIQuotaSnapshot {
			return g.AIHubRuntime.BuildTaskbarQuotaSnapshot()
		},
		BaseURL: g.RPCServer.BaseURL,
		FocusMainWindow: func() error {
			return g.ReattachWebWindow()
		},
		NavigateMainWindow: func(route string, subTab string) error {
			return g.NavigateMainWindow(route, subTab)
		},
		HidePopover: func() {
			if g.TaskbarPopoverHost != nil {
				g.TaskbarPopoverHost.HidePopover()
			}
		},
	})
	if g.TaskbarMonitorHost != nil {
		g.TaskbarMonitorHost.SetQuotaMenuProvider(func() contract.TrayContribution {
			return g.AIHubRuntime.TrayContribution()
		})
		g.TaskbarMonitorHost.SetTrayActionHandler(func(actionID string) {
			notif, _ := g.HandleTrayAction(context.Background(), actionID)
			if notif != nil && notif.Title != "" && g.onNotify != nil {
				g.onNotify(notif.Title, notif.Body)
			}
		})
		g.TaskbarMonitorHost.SetOpenPopoverCallback(func(anchor contract.TaskbarAnchorRect, target contract.TaskbarPopoverTarget) {
			norm := contract.NormalizeTaskbarPopoverTarget(target)
			payload := map[string]string{
				"view": norm.ViewName(),
				"kind": norm.Kind,
			}
			if norm.Platform != "" {
				payload["platform"] = norm.Platform
			}
			g.RPCServer.Broadcast("host.popoverRoute", payload)
			if norm.Kind == "ai" && norm.Platform != "" {
				g.RPCServer.Broadcast("aihub.popoverPlatform", map[string]string{"platform": norm.Platform})
			}
			if g.TaskbarPopoverHost != nil {
				_ = g.TaskbarPopoverHost.TogglePopover(g.RPCServer.BaseURL(), anchor, norm)
			}
		})
	}
	g.SysGeekRuntime.RegisterRPC(g.RPCServer)

	if err = g.RPCServer.Start(); err != nil {
		_ = g.Shutdown(context.Background())
		return nil, err
	}

	logger.Info("runtime", "Mote 本地全能运行时就绪 (v%s, %s)", foundation.AppVersion(), g.RPCServer.BaseURL())
	return g, nil
}

func (g *RuntimeGraph) SetDesktopNotificationHandler(fn func(title, body string)) {
	g.onNotify = fn
	if g.AIHubRuntime == nil {
		return
	}
	if fn == nil {
		g.AIHubRuntime.SetNotificationHandler(nil)
		return
	}
	g.AIHubRuntime.SetNotificationHandler(func(n aihub.DesktopNotification) {
		fn(n.Title, n.Body)
	})
}

// NotifyDesktopNativeReady 在桌面宿主（mygo）完成原生与 DPI 初始化后触发，补启任务栏监控条并同步首批 AI 额度。
func (g *RuntimeGraph) NotifyDesktopNativeReady() {
	if g.SysToolsRuntime != nil {
		g.SysToolsRuntime.OnDesktopNativeReady()
	}
}

func (g *RuntimeGraph) TrayContribution() contract.TrayContribution {
	var merged contract.TrayContribution
	for _, c := range g.trayContributors {
		if c == nil {
			continue
		}
		part := c.TrayContribution()
		merged.TooltipFragments = append(merged.TooltipFragments, part.TooltipFragments...)
		merged.Items = append(merged.Items, part.Items...)
	}
	return merged
}

func (g *RuntimeGraph) refreshTrayIfTraceAffected(updates map[string]string) {
	if len(updates) == 0 {
		return
	}
	for k := range updates {
		if strings.HasPrefix(k, "aihub.tab_filter_") {
			if g.onTrayUpdated != nil {
				g.onTrayUpdated(g.TrayContribution())
			}
			if g.SysToolsRuntime != nil && g.AIHubRuntime != nil {
				g.SysToolsRuntime.NotifyAIQuotaUpdated(g.AIHubRuntime.BuildTaskbarQuotaSnapshot())
			}
			return
		}
	}
}

func (g *RuntimeGraph) HandleTrayAction(ctx context.Context, actionID string) (*contract.DesktopNotification, error) {
	for _, c := range g.trayContributors {
		if c == nil {
			continue
		}
		if handled, notif, err := c.HandleTrayAction(ctx, actionID); handled {
			return notif, err
		}
	}
	return nil, nil
}

func (g *RuntimeGraph) WindowStatus() map[string]any {
	attached := false
	if g.WindowHost != nil {
		attached = g.WindowHost.IsWindowAttached()
	}
	return map[string]any{
		"attached":     attached,
		"nativeReady":  foundation.IsDesktopNativeReady(),
		"appVersion":   foundation.AppVersion(),
		"platformKey":  platform.PlatformKey(),
		"httpBaseUrl":  g.RPCServer.BaseURL(),
		"sessionToken": g.RPCServer.SessionToken(),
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

// NavigateMainWindow 原子持久化目标主路由/子页轨迹、唤起主窗口并广播实时跳转事件（冷启动与热切换均直达）。
func (g *RuntimeGraph) NavigateMainWindow(route string, subTab string) error {
	cleanRoute := strings.TrimSpace(route)
	if cleanRoute == "" {
		cleanRoute = "systools"
	}
	cleanSub := strings.TrimSpace(subTab)

	if g.Store != nil {
		updates := map[string]string{
			"shell.active_route": cleanRoute,
		}
		if cleanRoute == "systools" && cleanSub != "" {
			updates["systools.active_tool"] = cleanSub
		}
		_, _ = g.Store.WriteTraceBatch(context.Background(), updates, time.Now().UnixMilli())
	}

	if err := g.ReattachWebWindow(); err != nil {
		return err
	}

	payload := map[string]string{"route": cleanRoute}
	if cleanSub != "" {
		payload["subTab"] = cleanSub
	}
	g.RPCServer.Broadcast("host.navigateRoute", payload)
	if cleanRoute == "systools" && cleanSub != "" {
		g.RPCServer.Broadcast("systools.navigateTool", map[string]string{"tool": cleanSub})
	}
	return nil
}

// HandleWakeAction 处理单实例本地 IPC 传入的定向动作（如右键解除占用、直达系统工具子模块）。
func (g *RuntimeGraph) HandleWakeAction(act contract.WakeAction) error {
	switch strings.TrimSpace(act.Action) {
	case "unlock":
		if g.SysToolsRuntime != nil {
			return g.SysToolsRuntime.OpenUnlockerWindow(act.TargetPath)
		}
	case "open-systools":
		return g.NavigateMainWindow("systools", act.SubTool)
	}
	return g.ReattachWebWindow()
}

// ExecuteElevatedUnlockerJobFile 供 mote-desktop 无头按需提权子进程直接执行单次受控任务。
func ExecuteElevatedUnlockerJobFile(jobPath string) error {
	return systools.ExecuteElevatedUnlockerJobFile(jobPath)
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
		if g.SysToolsRuntime != nil {
			_ = g.SysToolsRuntime.Shutdown(ctx)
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

func (g *RuntimeGraph) VerifyCatalogAlignment() error {
	if contractErrs := ValidateFeatureContracts(); len(contractErrs) > 0 {
		return fmt.Errorf("工坊契约校验失败: %s", strings.Join(contractErrs, "; "))
	}
	registered := make(map[string]struct{})
	for _, m := range g.RPCServer.RegisteredMethods() {
		registered[m] = struct{}{}
	}
	allSchemas := AllRPCSchemas()
	catalogSet := make(map[string]struct{}, len(allSchemas))
	for _, entry := range allSchemas {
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
