package automation

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/ai/store"
	"mote/backend/internal/ai/usage"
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

	autoGuardMu    sync.Mutex
	autoSwitchLast map[string]int64

	liveMu         sync.Mutex
	resetTriggered map[string]int64
	preGuardLast   map[string]int64

	bgCtx      context.Context
	bgWG       *sync.WaitGroup
	schedWake  chan struct{}
	activeWake chan struct{}
	checkinWk  chan struct{}
	wakeupWk   chan struct{}
	liveWk     chan struct{}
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
		Safety:         NewSwitchSafety(repo, env),
		liveLog:        liveLog,
		autoSwitchLast: make(map[string]int64),
		resetTriggered: make(map[string]int64),
		preGuardLast:   make(map[string]int64),
		bgCtx:          bgCtx,
		bgWG:           bgWG,
		schedWake:      make(chan struct{}, 1),
		activeWake:     make(chan struct{}, 1),
		checkinWk:      make(chan struct{}, 1),
		wakeupWk:       make(chan struct{}, 1),
		liveWk:         make(chan struct{}, 1),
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
	c.spawn(c.runCheckinLoop)
	c.spawn(c.runWakeupLoop)
	c.spawn(c.runLiveQuotaLoop)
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
	wakeChan(c.checkinWk)
	wakeChan(c.wakeupWk)
	wakeChan(c.liveWk)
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
	return spi.IsPlatformAutoRefreshEnabled(strat, platformID)
}

func (c *Coordinator) runFullRefreshLoop() {
	for {
		strat := c.currentRefreshStrategy(c.bgCtx)
		interval := strat.AutoRefreshInterval()
		wait := 30 * time.Minute
		if interval > 0 {
			wait = interval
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
		if interval <= 0 || strat.Mode == "manual_only" {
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
		for _, plug := range c.host.AllPlugins() {
			if cc, ok := plug.(spi.CheckinCapable); ok {
				cc.RunDueAutoCheckins(c.bgCtx)
			}
		}
		timer.Reset(5 * time.Minute)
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

// RefreshActiveAccountsOnly 仅刷新各平台当前激活账号，降低风控与 API 请求频率。
func (c *Coordinator) RefreshActiveAccountsOnly(ctx context.Context) {
	strat := c.currentRefreshStrategy(ctx)
	if spi.IsTimeInQuietHours(strat, time.Now()) {
		return
	}
	for _, plug := range c.host.AllPlugins() {
		plat := plug.Descriptor().ID
		if !c.isPlatformAutoRefreshEnabled(ctx, plat) {
			continue
		}
		activeID := c.repo.GetActiveAccountID(ctx, plat)
		if activeID == "" {
			continue
		}
		now := time.Now()
		if c.env != nil && c.env.RiskGuard != nil {
			if ok, _ := c.env.RiskGuard.CanAutoRefreshAccount(plat, activeID, now); !ok {
				continue
			}
			c.env.RiskGuard.MarkAutoRefreshAttempt(plat, activeID, now)
		}
		_ = c.host.RefreshAccount(ctx, plat, activeID, false)
		c.EvaluateAutoGuard(ctx, plat)
	}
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
	minInterval := hostenv.MinAutoAccountRefreshInterval
	if configured := strat.AutoRefreshInterval(); configured > 0 && configured < minInterval {
		if configured > time.Second {
			minInterval = configured - time.Second
		} else {
			minInterval = configured
		}
	}
	nowMs := now.UnixMilli()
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
			if hasFilter && !rf.ShouldAutoRefreshAccount(ctx, a, false) {
				continue
			}
			if c.env != nil && c.env.RiskGuard != nil {
				if ok, _ := c.env.RiskGuard.CanAutoRefreshAccountWithMinInterval(plat, a.ID, now, minInterval); !ok {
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
	c.runRefreshTargetsSync(ctx, "", "background", targets, false, true)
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
		c.runRefreshTargetsSync(runCtx, taskID, kind, cp, force, false)
	})
	return taskID
}

func (c *Coordinator) runRefreshTargetsSync(ctx context.Context, taskID, kind string, targets []RefreshTarget, force, gentle bool) {
	total := len(targets)
	if total == 0 {
		return
	}
	touched := make(map[string]bool)
	succeeded, failed := 0, 0
	for i, t := range targets {
		select {
		case <-ctx.Done():
			return
		default:
		}
		curLabel := spi.NonEmptyOr(t.Label, t.AccountID)
		if taskID != "" {
			c.host.BroadcastProgress(spi.ProgressEvent{
				TaskID: taskID, Kind: kind, Platform: t.Platform,
				CurrentKey: t.Key(), CurrentLabel: curLabel, Label: curLabel,
				Done: i, Completed: i, Total: total, Succeeded: succeeded, Failed: failed,
				Message: fmt.Sprintf("%s (%d/%d)", curLabel, i+1, total), Status: "running",
			})
		}
		if err := c.host.RefreshAccount(ctx, t.Platform, t.AccountID, force); err == nil {
			succeeded++
			touched[t.Platform] = true
		} else {
			failed++
		}
		if i+1 < total && c.env != nil && kind != "batch_refresh" {
			minMs, maxMs := 250, 600
			if gentle {
				maxMs = 900
			}
			if !c.env.SleepWithJitter(ctx, minMs, maxMs) {
				return
			}
		}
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

// --- 通用定时唤醒管理 ---

func (c *Coordinator) UpsertWakeupTask(ctx context.Context, in spi.WakeupTaskInput) (spi.WakeupTask, error) {
	plat := strings.ToLower(strings.TrimSpace(in.Platform))
	if plat == "" {
		return spi.WakeupTask{}, errors.New("平台标识不能为空")
	}
	mode := strings.ToLower(strings.TrimSpace(in.Mode))
	if mode != "on_reset" {
		mode = "schedule"
	}
	task := spi.WakeupTask{
		ID:         strings.TrimSpace(in.ID),
		Platform:   plat,
		Name:       strings.TrimSpace(in.Name),
		Enabled:    in.Enabled,
		Mode:       mode,
		Times:      in.Times,
		AccountIDs: in.AccountIDs,
		Model:      strings.TrimSpace(in.Model),
		CreatedAt:  time.Now().UnixMilli(),
	}
	if task.ID == "" {
		task.ID = "wk_" + spi.RandomHex(6)
	}
	if task.Name == "" {
		task.Name = plat + " 定时唤醒"
	}
	if err := c.repo.SaveWakeupTask(ctx, task); err != nil {
		return spi.WakeupTask{}, err
	}
	c.WakeWakeupLoop()
	return task, nil
}

func (c *Coordinator) DeleteWakeupTask(ctx context.Context, id string) error {
	return c.repo.DeleteWakeupTask(ctx, id)
}

func (c *Coordinator) ListWakeupHistory(ctx context.Context, platform string) ([]spi.WakeupHistoryEntry, error) {
	return c.repo.ListWakeupHistory(ctx, platform)
}

func (c *Coordinator) RunWakeupTaskNow(ctx context.Context, id string) (spi.WakeupHistoryEntry, error) {
	tasks, err := c.repo.ListWakeupTasks(ctx, "all")
	if err != nil {
		return spi.WakeupHistoryEntry{}, err
	}
	for _, t := range tasks {
		if t.ID == id {
			return c.executeWakeupTask(ctx, t, "manual"), nil
		}
	}
	return spi.WakeupHistoryEntry{}, errors.New("未找到指定的唤醒任务")
}

func (c *Coordinator) tickWakeupTasks(ctx context.Context) {
	tasks, err := c.repo.ListWakeupTasks(ctx, "all")
	if err != nil || len(tasks) == 0 {
		return
	}
	now := time.Now()
	nowMs := now.UnixMilli()
	hhmm := now.Format("15:04")
	for _, t := range tasks {
		if !t.Enabled {
			continue
		}
		if t.LastRunAt > 0 && nowMs-t.LastRunAt < 2*60*1000 {
			continue
		}
		due := false
		if t.Mode == "on_reset" {
			due = c.hasResetDueAccount(ctx, t, nowMs)
		} else {
			for _, tm := range t.Times {
				if strings.TrimSpace(tm) == hhmm {
					due = true
					break
				}
			}
		}
		if due {
			c.executeWakeupTask(ctx, t, "scheduled")
		}
	}
}

func (c *Coordinator) hasResetDueAccount(ctx context.Context, task spi.WakeupTask, nowMs int64) bool {
	plug, ok := c.host.Plugin(task.Platform)
	if !ok {
		return false
	}
	accs, _ := c.repo.ListAccounts(ctx, task.Platform)
	idSet := make(map[string]bool, len(task.AccountIDs))
	for _, id := range task.AccountIDs {
		idSet[id] = true
	}
	for _, a := range accs {
		if len(idSet) > 0 && !idSet[a.ID] {
			continue
		}
		proj := plug.ProjectAccount(a, nowMs)
		if proj.ResetAtMs > 0 && proj.ResetAtMs <= nowMs && proj.ResetAtMs > task.LastRunAt {
			return true
		}
	}
	return false
}

func (c *Coordinator) executeWakeupTask(ctx context.Context, task spi.WakeupTask, trigger string) spi.WakeupHistoryEntry {
	startMs := time.Now().UnixMilli()
	entry := spi.WakeupHistoryEntry{
		ID:         "wh_" + spi.RandomHex(6),
		TaskID:     task.ID,
		TaskName:   task.Name,
		Platform:   task.Platform,
		Trigger:    trigger,
		ExecutedAt: startMs,
	}
	plug, ok := c.host.Plugin(task.Platform)
	if !ok {
		entry.Summary = "平台未注册"
		entry.DurationMs = time.Now().UnixMilli() - startMs
		_ = c.repo.AppendWakeupHistory(ctx, entry)
		return entry
	}
	wc, ok := plug.(spi.WakeupCapable)
	if !ok {
		entry.Summary = "当前平台不支持唤醒请求"
		entry.DurationMs = time.Now().UnixMilli() - startMs
		_ = c.repo.AppendWakeupHistory(ctx, entry)
		return entry
	}
	accs, _ := c.repo.ListAccounts(ctx, task.Platform)
	idFilter := make(map[string]bool, len(task.AccountIDs))
	for _, id := range task.AccountIDs {
		idFilter[id] = true
	}
	for _, a := range accs {
		if len(idFilter) > 0 && !idFilter[a.ID] {
			continue
		}
		entry.Total++
		if err := wc.WakeupAccount(ctx, a, task.Model); err != nil {
			entry.Failed++
		} else {
			entry.Succeeded++
		}
	}
	nowMs := time.Now().UnixMilli()
	entry.DurationMs = nowMs - startMs
	entry.Summary = fmt.Sprintf("成功 %d / 失败 %d", entry.Succeeded, entry.Failed)
	task.LastRunAt = nowMs
	task.LastStatus = "ok"
	if entry.Failed > 0 && entry.Succeeded == 0 {
		task.LastStatus = "failed"
	}
	task.LastSummary = entry.Summary
	_ = c.repo.SaveWakeupTask(ctx, task)
	_ = c.repo.AppendWakeupHistory(ctx, entry)
	return entry
}
