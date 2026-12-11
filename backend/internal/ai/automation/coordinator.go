package automation

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/ai/store"
	"mote/backend/internal/ai/usage"
	"mote/backend/internal/core/platform"
)

// RefreshTarget 描述一次刷新任务的目标平台、账号 ID 与展示名称。
type RefreshTarget struct {
	Platform  string `json:"platform"`
	AccountID string `json:"accountId"`
	Label     string `json:"label,omitempty"`
}

// HostPort 隔离 automation 调度器与外层微内核运行时（完全平台无关，0 个平台专用方法）。
type HostPort interface {
	AllPlugins() []spi.PlatformPlugin
	Plugin(platformID string) (spi.PlatformPlugin, bool)
	RefreshAccount(ctx context.Context, platformID, accountID string, force bool) error
	SwitchAccount(ctx context.Context, platformID, accountID string, opts spi.SwitchOptions) (spi.SwitchResult, error)
	NotifyPlatformChanged(platformID string)
	InvalidateReconcileCache()
	ReconcilePlatform(ctx context.Context, platformID string)
	BroadcastProgress(ev spi.ProgressEvent)
}

// Coordinator 统一编排后台定时刷新、活跃号策略、自动切号守卫、全平台定时签到、定时唤醒与实时配额推算。
type Coordinator struct {
	repo    *store.Repository
	env     *hostenv.Env
	host    HostPort
	Safety  *SwitchSafety
	liveLog *usage.LiveQuotaDebugLogger

	autoGuardMu      sync.Mutex
	autoSwitchLast   map[string]int64
	autoFailUntil    map[string]int64
	autoDepartUntil  map[string]int64
	autoRestartTimes map[string][]int64
	autoStormUntil   map[string]int64

	taskResumeMu     sync.Mutex
	lastTaskResume   map[string]spi.TaskResumeResult
	resumeRelayTrack map[string]resumeRelayCounter

	guardRefreshMu   sync.Mutex
	guardRefreshLast map[string]time.Time

	liveMu         sync.Mutex
	resetTriggered map[string]int64
	preGuardLast   map[string]int64

	watchMu         sync.Mutex
	watcher         *platform.FileWatcher
	watcherActive   map[string]bool
	watchSpecs      map[string][]spi.WatchDirSpec
	lastSignalAt    map[string]int64
	turnActiveUntil map[string]int64

	prewarmMu       sync.Mutex
	prewarmCache    map[string]prewarmEntry
	prewarmInFlight map[string]bool

	turnMu       sync.Mutex
	pendingTurns map[string]*pendingTurnSwitch

	tasks hostenv.TaskRegistry

	bgCtx      context.Context
	bgWG       *sync.WaitGroup
	schedWake  chan struct{}
	activeWake chan struct{}
	guardWake  chan struct{}
	checkinWk  chan struct{}
	wakeupWk   chan struct{}
	liveWk     chan struct{}
	watchWk    chan struct{}
}

func NewCoordinator(repo *store.Repository, env *hostenv.Env, host HostPort, bgCtx context.Context, bgWG *sync.WaitGroup) *Coordinator {
	var liveLog *usage.LiveQuotaDebugLogger
	if env != nil {
		liveLog = usage.NewLiveQuotaDebugLogger(env.AppPaths, env.Log)
	}
	return &Coordinator{
		repo:           repo,
		env:            env,
		host:           host,
		Safety:           NewSwitchSafety(repo, env),
		liveLog:          liveLog,
		autoSwitchLast:   make(map[string]int64),
		autoFailUntil:    make(map[string]int64),
		autoDepartUntil:  make(map[string]int64),
		autoRestartTimes: make(map[string][]int64),
		autoStormUntil:   make(map[string]int64),
		lastTaskResume:   make(map[string]spi.TaskResumeResult),
		resumeRelayTrack: make(map[string]resumeRelayCounter),
		guardRefreshLast: make(map[string]time.Time),
		resetTriggered:   make(map[string]int64),
		preGuardLast:     make(map[string]int64),
		watcherActive:    make(map[string]bool),
		watchSpecs:       make(map[string][]spi.WatchDirSpec),
		lastSignalAt:     make(map[string]int64),
		turnActiveUntil:  make(map[string]int64),
		prewarmCache:     make(map[string]prewarmEntry),
		prewarmInFlight:  make(map[string]bool),
		pendingTurns:     make(map[string]*pendingTurnSwitch),
		bgCtx:            bgCtx,
		bgWG:             bgWG,
		schedWake:        make(chan struct{}, 1),
		activeWake:       make(chan struct{}, 1),
		guardWake:        make(chan struct{}, 1),
		checkinWk:        make(chan struct{}, 1),
		wakeupWk:         make(chan struct{}, 1),
		liveWk:           make(chan struct{}, 1),
		watchWk:          make(chan struct{}, 1),
	}
}

func wakeChan(ch chan struct{}) {
	if ch == nil {
		return
	}
	select {
	case ch <- struct{}{}:
	default:
	}
}

func (c *Coordinator) StartAll() {
	if c == nil || c.bgCtx == nil {
		return
	}
	c.spawn(c.runFullRefreshLoop)
	c.spawn(c.runActiveRefreshLoop)
	c.spawn(c.runAdaptiveGuardLoop)
	c.spawn(c.runCheckinLoop)
	c.spawn(c.runWakeupLoop)
	c.spawn(c.runLiveQuotaLoop)
	c.spawn(c.runLocalActivityWatcherLoop)
}

func (c *Coordinator) spawn(fn func()) {
	if c.bgWG != nil {
		c.bgWG.Add(1)
	}
	go func() {
		if c.bgWG != nil {
			defer c.bgWG.Done()
		}
		fn()
	}()
}

func (c *Coordinator) WakeAll() {
	wakeChan(c.schedWake)
	wakeChan(c.activeWake)
	wakeChan(c.guardWake)
	wakeChan(c.checkinWk)
	wakeChan(c.wakeupWk)
	wakeChan(c.liveWk)
	wakeChan(c.watchWk)
}

func (c *Coordinator) WakeWakeupLoop()  { wakeChan(c.wakeupWk) }
func (c *Coordinator) WakeLiveLoop()    { wakeChan(c.liveWk) }
func (c *Coordinator) WakeCheckinLoop() { wakeChan(c.checkinWk) }

func (c *Coordinator) currentRefreshStrategy(ctx context.Context) spi.QuotaRefreshStrategySettings {
	if c == nil || c.repo == nil {
		return spi.DefaultGlobalAISettings().RefreshStrategy
	}
	gs := c.repo.GetGlobalSettings(ctx)
	return gs.RefreshStrategy
}

func (c *Coordinator) isPlatformAutoRefreshEnabled(ctx context.Context, platformID string) bool {
	strat := c.currentRefreshStrategy(ctx)
	if strat.Mode == "manual_only" {
		return false
	}
	if c.host != nil {
		if plug, ok := c.host.Plugin(platformID); ok {
			return spi.IsPlatformAutoRefreshEnabledForDescriptor(strat, plug.Descriptor())
		}
	}
	return spi.IsPlatformAutoRefreshEnabled(strat, platformID)
}

func (c *Coordinator) runFullRefreshLoop() {
	for {
		strat := c.currentRefreshStrategy(c.bgCtx)
		mins := strat.AutoRefreshMinutes
		wait := 30 * time.Minute
		if mins > 0 {
			wait = time.Duration(mins) * time.Minute
		}
		timer := time.NewTimer(wait)
		select {
		case <-c.bgCtx.Done():
			timer.Stop()
			return
		case <-c.schedWake:
			timer.Stop()
			continue
		case <-timer.C:
		}
		if mins <= 0 || strat.Mode == "manual_only" {
			continue
		}
		c.RefreshAllBackground(c.bgCtx)
	}
}

func (c *Coordinator) runActiveRefreshLoop() {
	for {
		strat := c.currentRefreshStrategy(c.bgCtx)
		mins := strat.ActiveRefreshMinutes
		wait := 15 * time.Minute
		if mins > 0 {
			wait = time.Duration(mins) * time.Minute
		}
		timer := time.NewTimer(wait)
		select {
		case <-c.bgCtx.Done():
			timer.Stop()
			return
		case <-c.activeWake:
			timer.Stop()
			continue
		case <-timer.C:
		}
		if mins <= 0 || strat.Mode == "manual_only" {
			continue
		}
		c.RefreshActiveAccountsOnly(c.bgCtx)
	}
}

func (c *Coordinator) runCheckinLoop() {
	timer := time.NewTimer(25 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-c.bgCtx.Done():
			return
		case <-c.checkinWk:
		case <-timer.C:
		}
		var checkinWG sync.WaitGroup
		for _, plug := range c.host.AllPlugins() {
			if cc, ok := plug.(spi.CheckinCapable); ok {
				checkinWG.Add(1)
				go func(capPlug spi.CheckinCapable) {
					defer checkinWG.Done()
					capPlug.RunDueAutoCheckins(c.bgCtx)
				}(cc)
			}
		}
		checkinWG.Wait()
		timer.Reset(1 * time.Minute)
	}
}

func (c *Coordinator) runWakeupLoop() {
	timer := time.NewTimer(30 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-c.bgCtx.Done():
			return
		case <-c.wakeupWk:
		case <-timer.C:
		}
		c.tickWakeupTasks(c.bgCtx)
		timer.Reset(30 * time.Second)
	}
}

func (c *Coordinator) runLiveQuotaLoop() {
	for {
		strat := c.currentRefreshStrategy(c.bgCtx)
		sec := strat.LocalPollSeconds
		if sec < 10 {
			sec = 20
		}
		timer := time.NewTimer(time.Duration(sec) * time.Second)
		select {
		case <-c.bgCtx.Done():
			timer.Stop()
			return
		case <-c.liveWk:
			timer.Stop()
		case <-timer.C:
		}
		c.tickLiveQuotaPlugins(c.bgCtx)
	}
}

// RefreshActiveAccountsOnly 仅刷新各平台当前激活账号，跨平台并行降低总等待时间，同时保持单账号风控冷却。
func (c *Coordinator) RefreshActiveAccountsOnly(ctx context.Context) {
	strat := c.currentRefreshStrategy(ctx)
	if spi.IsTimeInQuietHours(strat, time.Now()) {
		return
	}
	type activeTarget struct {
		plat     string
		activeID string
	}
	now := time.Now()
	nowMs := now.UnixMilli()
	var targets []activeTarget
	activeCheckCtx := spi.WithAutoRefreshSource(ctx, spi.RefreshSourceActiveOnly)
	for _, plug := range c.host.AllPlugins() {
		plat := plug.Descriptor().ID
		if !c.isPlatformAutoRefreshEnabled(ctx, plat) {
			continue
		}
		activeID := c.repo.GetActiveAccountID(ctx, plat)
		if activeID == "" {
			continue
		}
		acc, found, err := c.repo.GetAccount(ctx, plat, activeID)
		if err != nil || !found || acc.RequiresReauth || acc.Status == "banned" || acc.Status == "disabled" {
			continue
		}
		if !plug.ProjectAccount(acc, nowMs).CanRefresh {
			continue
		}
		if rf, hasFilter := plug.(spi.RefreshFilterCapable); hasFilter && !rf.ShouldAutoRefreshAccount(activeCheckCtx, acc, false) {
			continue
		}
		if c.env != nil && c.env.RiskGuard != nil {
			if ok, _ := c.env.RiskGuard.CanAutoRefreshAccount(plat, activeID, now); !ok {
				continue
			}
			c.env.RiskGuard.MarkAutoRefreshAttempt(plat, activeID, now)
		}
		targets = append(targets, activeTarget{plat: plat, activeID: activeID})
	}
	if len(targets) == 0 {
		return
	}
	refreshCtx := spi.WithQuotaOnlyRefresh(ctx)
	if len(targets) == 1 {
		_ = c.host.RefreshAccount(refreshCtx, targets[0].plat, targets[0].activeID, false)
		c.EvaluateAutoGuard(ctx, targets[0].plat)
		return
	}
	var wg sync.WaitGroup
	wg.Add(len(targets))
	for _, t := range targets {
		go func(item activeTarget) {
			defer wg.Done()
			_ = c.host.RefreshAccount(refreshCtx, item.plat, item.activeID, false)
			c.EvaluateAutoGuard(ctx, item.plat)
		}(t)
	}
	wg.Wait()
}

// RefreshAllBackground 按策略后台顺序温和刷新所有启用自动刷新的平台账号。
func (c *Coordinator) RefreshAllBackground(ctx context.Context) {
	strat := c.currentRefreshStrategy(ctx)
	if strat.Mode == "manual_only" {
		return
	}
	now := time.Now()
	if spi.IsTimeInQuietHours(strat, now) {
		return
	}
	if strat.Mode == "local_first" {
		if strat.ActiveRefreshMinutes > 0 {
			c.RefreshActiveAccountsOnly(ctx)
		}
		return
	}
	nowMs := now.UnixMilli()
	bgCheckCtx := spi.WithAutoRefreshSource(ctx, spi.RefreshSourceBackground)
	var targets []RefreshTarget
	for _, plug := range c.host.AllPlugins() {
		plat := plug.Descriptor().ID
		if !c.isPlatformAutoRefreshEnabled(ctx, plat) {
			continue
		}
		accs, err := c.repo.ListAccounts(ctx, plat)
		if err != nil {
			continue
		}
		rf, hasFilter := plug.(spi.RefreshFilterCapable)
		for _, a := range accs {
			if a.RequiresReauth || a.Status == "banned" || a.Status == "disabled" {
				continue
			}
			proj := plug.ProjectAccount(a, nowMs)
			if !proj.CanRefresh {
				continue
			}
			if hasFilter && !rf.ShouldAutoRefreshAccount(bgCheckCtx, a, false) {
				continue
			}
			if c.env != nil && c.env.RiskGuard != nil {
				if ok, _ := c.env.RiskGuard.CanAutoRefreshAccount(plat, a.ID, now); !ok {
					continue
				}
				c.env.RiskGuard.MarkAutoRefreshAttempt(plat, a.ID, now)
			}
			targets = append(targets, RefreshTarget{
				Platform:  plat,
				AccountID: a.ID,
				Label:     spi.NonEmptyOr(proj.Title, a.Identity),
			})
		}
	}
	c.runRefreshTargetsSync(spi.WithQuotaOnlyRefresh(ctx), "", "background", targets, false, true)
}

// LaunchAsyncRefreshTargets 异步启动一批刷新任务并返回 taskID，同时通过 ai.progress 实时汇报进度。
func (c *Coordinator) LaunchAsyncRefreshTargets(kind string, targets []RefreshTarget, force bool) string {
	taskID := "rf_" + spi.RandomHex(6)
	if len(targets) == 0 {
		c.host.BroadcastProgress(spi.ProgressEvent{
			TaskID:    taskID,
			Kind:      kind,
			Done:      0,
			Completed: 0,
			Total:     0,
			Status:    "completed",
			Message:   "当前无可刷新账号",
		})
		return taskID
	}
	runCtx := c.bgCtx
	if runCtx == nil {
		runCtx = context.Background()
	}
	cp := append([]RefreshTarget(nil), targets...)
	c.spawn(func() {
		runtimeCtx, done := c.registerRefreshTask(runCtx, taskID)
		defer done()
		if kind == "refresh_all" || kind == "batch_refresh" || kind == "background" {
			runtimeCtx = spi.WithQuotaOnlyRefresh(runtimeCtx)
		}
		c.runRefreshTargetsSync(runtimeCtx, taskID, kind, cp, force, false)
	})
	return taskID
}

func (c *Coordinator) runRefreshTargetsSync(ctx context.Context, taskID, kind string, targets []RefreshTarget, force, gentle bool) {
	total := len(targets)
	if total == 0 {
		return
	}
	var mu sync.Mutex
	touched := make(map[string]bool)
	completed, succeeded, failed := 0, 0, 0
	aborted := false

	emitRunningLocked := func(t RefreshTarget) {
		if taskID == "" {
			return
		}
		curLabel := spi.NonEmptyOr(t.Label, t.AccountID)
		c.host.BroadcastProgress(spi.ProgressEvent{
			TaskID: taskID, Kind: kind, Platform: t.Platform,
			CurrentKey: t.Key(), CurrentLabel: curLabel, Label: curLabel,
			Done: completed, Completed: completed, Total: total, Succeeded: succeeded, Failed: failed,
			Message: fmt.Sprintf("%s (%d/%d)", curLabel, completed, total), Status: "running",
		})
	}

	if kind == "batch_refresh" {
		aborted = c.runBatchRefreshTargets(ctx, targets, force, func(t RefreshTarget, err error) bool {
			mu.Lock()
			if err == nil {
				succeeded++
				touched[t.Platform] = true
			} else {
				failed++
			}
			completed++
			emitRunningLocked(t)
			mu.Unlock()
			return true
		})
	} else {
		// 全平台/后台刷新：不同平台并发执行，同平台内保序并遵循平台防风控抖动间隔。
		platOrder := make([]string, 0, 4)
		byPlat := make(map[string][]RefreshTarget, 4)
		for _, t := range targets {
			p := strings.ToLower(strings.TrimSpace(t.Platform))
			if _, ok := byPlat[p]; !ok {
				platOrder = append(platOrder, p)
			}
			byPlat[p] = append(byPlat[p], t)
		}
		runPlat := func(list []RefreshTarget) {
			platID := ""
			if len(list) > 0 {
				platID = list[0].Platform
			}
			_, minMs, maxMs := c.resolveRefreshPacing(platID, gentle)
			for i, t := range list {
				if ctx.Err() != nil {
					mu.Lock()
					aborted = true
					mu.Unlock()
					return
				}
				if i > 0 && c.env != nil && maxMs > 0 {
					if !c.env.SleepWithJitter(ctx, minMs, maxMs) {
						mu.Lock()
						aborted = true
						mu.Unlock()
						return
					}
				}
				err := c.host.RefreshAccount(ctx, t.Platform, t.AccountID, force)
				if err != nil && ctx.Err() != nil {
					mu.Lock()
					aborted = true
					mu.Unlock()
					return
				}
				mu.Lock()
				if err == nil {
					succeeded++
					touched[t.Platform] = true
				} else {
					failed++
				}
				completed++
				emitRunningLocked(t)
				mu.Unlock()
			}
		}
		if len(platOrder) <= 1 {
			runPlat(targets)
		} else {
			var wg sync.WaitGroup
			wg.Add(len(platOrder))
			for _, p := range platOrder {
				list := byPlat[p]
				go func(items []RefreshTarget) {
					defer wg.Done()
					runPlat(items)
				}(list)
			}
			wg.Wait()
		}
	}

	if aborted {
		c.broadcastRefreshCancelled(taskID, kind, completed, total, succeeded, failed)
		return
	}
	for p := range touched {
		c.EvaluateAutoGuard(ctx, p)
	}
	if taskID != "" {
		c.host.BroadcastProgress(spi.ProgressEvent{
			TaskID: taskID, Kind: kind, Label: "刷新完成",
			Done: total, Completed: total, Total: total, Succeeded: succeeded, Failed: failed,
			Message: fmt.Sprintf("已完成 %d 个账号配额刷新", total), Status: "completed",
		})
	}
}
