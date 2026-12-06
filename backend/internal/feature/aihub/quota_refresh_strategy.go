package aihub

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"
)

// QuotaRefreshStrategySettings 统一管理远端刷新调度、静默时段、本地消费实时推算口径、调试日志与 Codex 消费驱动触发策略。
type QuotaRefreshStrategySettings struct {
	Mode                     string  `json:"mode"`                     // "hybrid" | "local_first" | "remote_first" | "manual_only" | "custom"
	ForegroundRefreshEnabled bool    `json:"foregroundRefreshEnabled"` // 切回前台自动安全刷新当前活跃号，默认 true
	QuietHoursEnabled        bool    `json:"quietHoursEnabled"`        // 后台远端刷新静默时段（支持跨午夜），默认 false
	QuietHoursStart          string  `json:"quietHoursStart"`          // "HH:MM"，默认 "00:00"
	QuietHoursEnd            string  `json:"quietHoursEnd"`            // "HH:MM"，默认 "07:00"
	ResetDueAutoVerify       bool    `json:"resetDueAutoVerify"`       // 窗口跨过 ResetAt 后自动向远端核验，默认 true
	LocalProjectAntigravity  bool    `json:"localProjectAntigravity"`  // Antigravity 本地实时外推开关，默认 true
	LocalProjectCodex        bool    `json:"localProjectCodex"`        // Codex 本地实时外推开关，默认 true
	LocalPollSeconds         int     `json:"localPollSeconds"`         // 本地消费扫描间隔 10~120s，默认 20
	BudgetSourceMode         string  `json:"budgetSourceMode"`         // "auto" | "ewma_prior" | "prior_only"，默认 "auto"
	FloorClampPct            int     `json:"floorClampPct"`            // 本地推算最低封底百分比 0~10，默认 1
	CrossResetVirtualAnchor  bool    `json:"crossResetVirtualAnchor"`  // 跨过 ResetAt 后从 100% 虚拟满血续算，默认 true
	RemoteGapAntiPollution   bool    `json:"remoteGapAntiPollution"`   // 识别跨端消耗并阻断污染 EWMA 记忆，默认 true
	LowQuotaPreGuardVerify   bool    `json:"lowQuotaPreGuardVerify"`   // 推算跌破 AutoGuard 阈值时提前远端核验，默认 true
	LocalCalcDebugLog        bool            `json:"localCalcDebugLog"`             // 本地消费推算与远端校验调试日志开关（写 JSONL + 日志抽屉），默认 false
	PlatformAutoRefresh      map[string]bool `json:"platformAutoRefresh,omitempty"` // 七平台独立自动刷新开关（未显式设 false 默认启用）
	CodexSmartRefreshEnabled bool            `json:"codexSmartRefreshEnabled"`      // Codex 消费驱动主动刷新开关，默认 false
	CodexDrop5hPct           float64 `json:"codexDrop5hPct"`           // Codex 5h 估算跌幅触发阈值，默认 10
	CodexDropWeeklyPct       float64 `json:"codexDropWeeklyPct"`       // Codex 7d 估算跌幅触发阈值，默认 3
	CodexMinCooldownSeconds  int     `json:"codexMinCooldownSeconds"`  // Codex 消费/预检硬冷却 >=90s，默认 120
	CodexMaxHourlyRefreshes  int     `json:"codexMaxHourlyRefreshes"`  // Codex 每小时上限 4~30，默认 12
}

func defaultQuotaRefreshStrategySettings() QuotaRefreshStrategySettings {
	return QuotaRefreshStrategySettings{
		Mode:                     "hybrid",
		ForegroundRefreshEnabled: true,
		QuietHoursEnabled:        false,
		QuietHoursStart:          "00:00",
		QuietHoursEnd:            "07:00",
		ResetDueAutoVerify:       true,
		LocalProjectAntigravity:  true,
		LocalProjectCodex:        true,
		LocalPollSeconds:         20,
		BudgetSourceMode:         "auto",
		FloorClampPct:            1,
		CrossResetVirtualAnchor:  true,
		RemoteGapAntiPollution:   true,
		LowQuotaPreGuardVerify:   true,
		LocalCalcDebugLog:        false,
		PlatformAutoRefresh:      defaultPlatformAutoRefreshMap(),
		CodexSmartRefreshEnabled: false,
		CodexDrop5hPct:           10,
		CodexDropWeeklyPct:       3,
		CodexMinCooldownSeconds:  120,
		CodexMaxHourlyRefreshes:  12,
	}
}

func normalizeQuotaRefreshStrategySettings(cfg *QuotaRefreshStrategySettings) {
	if cfg == nil {
		return
	}
	if strings.TrimSpace(cfg.Mode) == "" && cfg.LocalPollSeconds == 0 && cfg.CodexMinCooldownSeconds == 0 {
		*cfg = defaultQuotaRefreshStrategySettings()
		return
	}
	m := strings.ToLower(strings.TrimSpace(cfg.Mode))
	switch m {
	case "hybrid", "local_first", "remote_first", "manual_only", "custom":
		cfg.Mode = m
	default:
		cfg.Mode = "hybrid"
	}
	if _, ok := parseHHMMMinutes(cfg.QuietHoursStart); !ok {
		cfg.QuietHoursStart = "00:00"
	}
	if _, ok := parseHHMMMinutes(cfg.QuietHoursEnd); !ok {
		cfg.QuietHoursEnd = "07:00"
	}
	if cfg.LocalPollSeconds <= 0 {
		cfg.LocalPollSeconds = 20
	} else if cfg.LocalPollSeconds < 10 {
		cfg.LocalPollSeconds = 10
	} else if cfg.LocalPollSeconds > 120 {
		cfg.LocalPollSeconds = 120
	}
	bm := strings.ToLower(strings.TrimSpace(cfg.BudgetSourceMode))
	switch bm {
	case "auto", "ewma_prior", "prior_only":
		cfg.BudgetSourceMode = bm
	default:
		cfg.BudgetSourceMode = "auto"
	}
	if cfg.FloorClampPct < 0 {
		cfg.FloorClampPct = 0
	} else if cfg.FloorClampPct > 10 {
		cfg.FloorClampPct = 10
	}
	if cfg.CodexDrop5hPct <= 0 {
		cfg.CodexDrop5hPct = 10
	} else if cfg.CodexDrop5hPct < 2 {
		cfg.CodexDrop5hPct = 2
	} else if cfg.CodexDrop5hPct > 50 {
		cfg.CodexDrop5hPct = 50
	}
	if cfg.CodexDropWeeklyPct <= 0 {
		cfg.CodexDropWeeklyPct = 3
	} else if cfg.CodexDropWeeklyPct < 1 {
		cfg.CodexDropWeeklyPct = 1
	} else if cfg.CodexDropWeeklyPct > 30 {
		cfg.CodexDropWeeklyPct = 30
	}
	if cfg.CodexMinCooldownSeconds <= 0 {
		cfg.CodexMinCooldownSeconds = 120
	} else if cfg.CodexMinCooldownSeconds < 90 {
		cfg.CodexMinCooldownSeconds = 90
	} else if cfg.CodexMinCooldownSeconds > 3600 {
		cfg.CodexMinCooldownSeconds = 3600
	}
	if cfg.CodexMaxHourlyRefreshes <= 0 {
		cfg.CodexMaxHourlyRefreshes = 12
	} else if cfg.CodexMaxHourlyRefreshes < 4 {
		cfg.CodexMaxHourlyRefreshes = 4
	} else if cfg.CodexMaxHourlyRefreshes > 30 {
		cfg.CodexMaxHourlyRefreshes = 30
	}
	cfg.PlatformAutoRefresh = normalizePlatformAutoRefreshMap(cfg.PlatformAutoRefresh)
}

var allAIHubRefreshPlatforms = []string{
	PlatformAntigravity,
	PlatformCodex,
	PlatformWorkBuddy,
	PlatformTrae,
	PlatformQoder,
	PlatformKiro,
	PlatformCursor,
}

func defaultPlatformAutoRefreshMap() map[string]bool {
	m := make(map[string]bool, len(allAIHubRefreshPlatforms))
	for _, p := range allAIHubRefreshPlatforms {
		m[p] = true
	}
	return m
}

func normalizePlatformAutoRefreshMap(raw map[string]bool) map[string]bool {
	out := defaultPlatformAutoRefreshMap()
	for k, v := range raw {
		norm := strings.ToLower(strings.TrimSpace(k))
		if _, known := out[norm]; known {
			out[norm] = v
		}
	}
	return out
}

func isPlatformAutoRefreshEnabled(cfg QuotaRefreshStrategySettings, platformID string) bool {
	if len(cfg.PlatformAutoRefresh) == 0 {
		return true
	}
	v, ok := cfg.PlatformAutoRefresh[strings.ToLower(strings.TrimSpace(platformID))]
	if !ok {
		return true
	}
	return v
}

func normalizeQuotaRefreshStrategyState(s *persistedHubStateV4) {
	if s == nil {
		return
	}
	if !s.QuotaRefreshStrategyMigrated {
		s.Settings.QuotaRefreshStrategy = defaultQuotaRefreshStrategySettings()
		s.QuotaRefreshStrategyMigrated = true
		return
	}
	normalizeQuotaRefreshStrategySettings(&s.Settings.QuotaRefreshStrategy)
	if s.Settings.QuotaRefreshCustomProfile != nil {
		normalizeQuotaRefreshCustomProfile(s.Settings.QuotaRefreshCustomProfile)
	} else if s.Settings.QuotaRefreshStrategy.Mode == "custom" {
		s.Settings.QuotaRefreshCustomProfile = customProfileFromSettings(s.Settings)
	}
}

func normalizeRefreshIntervals(activeMinutes, autoMinutes *int) {
	if activeMinutes != nil {
		m := *activeMinutes
		if m <= 0 {
			m = 0
		} else if m < 15 {
			m = 15
		} else if m > 60 {
			m = 60
		}
		*activeMinutes = m
	}
	if autoMinutes != nil {
		m := *autoMinutes
		if m <= 0 {
			m = 0
		} else if m < 30 {
			m = 30
		} else if m > 120 {
			m = 120
		}
		*autoMinutes = m
	}
}

func normalizePlanFilterList(raw []string) []string {
	cleaned := make([]string, 0, len(raw))
	for _, item := range raw {
		if t := strings.ToUpper(strings.TrimSpace(item)); t != "" {
			cleaned = append(cleaned, t)
		}
	}
	return cleaned
}

func normalizeQuotaRefreshCustomProfile(p *QuotaRefreshCustomProfile) {
	if p == nil {
		return
	}
	normalizeRefreshIntervals(&p.ActiveRefreshMinutes, &p.AutoRefreshMinutes)
	p.CodexRefreshPlanFilter = normalizePlanFilterList(p.CodexRefreshPlanFilter)
	normalizeAntigravitySmartRefreshSettings(&p.AntigravitySmartRefresh)
	normalizeQuotaRefreshStrategySettings(&p.QuotaRefreshStrategy)
	p.QuotaRefreshStrategy.Mode = "custom"
}

func cloneQuotaRefreshCustomProfile(src *QuotaRefreshCustomProfile) *QuotaRefreshCustomProfile {
	if src == nil {
		return nil
	}
	cp := *src
	if src.CodexRefreshPlanFilter != nil {
		cp.CodexRefreshPlanFilter = append([]string(nil), src.CodexRefreshPlanFilter...)
	}
	cp.QuotaRefreshStrategy.PlatformAutoRefresh = normalizePlatformAutoRefreshMap(src.QuotaRefreshStrategy.PlatformAutoRefresh)
	normalizeQuotaRefreshCustomProfile(&cp)
	return &cp
}

func customProfileFromSettings(s AIHubSettings) *QuotaRefreshCustomProfile {
	p := &QuotaRefreshCustomProfile{
		ActiveRefreshMinutes:       s.ActiveRefreshMinutes,
		AutoRefreshMinutes:         s.AutoRefreshMinutes,
		CodexRefreshPlanFilter:     append([]string(nil), s.CodexRefreshPlanFilter...),
		AntigravityStrictCLIMode:   s.AntigravityStrictCLIMode,
		AntigravitySmartRefresh:    s.AntigravitySmartRefresh,
		LiveQuotaProjectionEnabled: s.LiveQuotaProjectionEnabled,
		QuotaRefreshStrategy:       s.QuotaRefreshStrategy,
	}
	normalizeQuotaRefreshCustomProfile(p)
	return p
}

func parseHHMMMinutes(raw string) (int, bool) {
	parts := strings.Split(strings.TrimSpace(raw), ":")
	if len(parts) != 2 {
		return 0, false
	}
	h, errH := strconv.Atoi(parts[0])
	m, errM := strconv.Atoi(parts[1])
	if errH != nil || errM != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}

// isTimeInQuietHours 判断给定时刻是否处于用户配置的后台远端刷新静默时段（支持跨午夜如 23:30~07:00）。
func isTimeInQuietHours(cfg QuotaRefreshStrategySettings, now time.Time) bool {
	if !cfg.QuietHoursEnabled {
		return false
	}
	startMin, okS := parseHHMMMinutes(cfg.QuietHoursStart)
	endMin, okE := parseHHMMMinutes(cfg.QuietHoursEnd)
	if !okS || !okE || startMin == endMin {
		return false
	}
	curMin := now.Hour()*60 + now.Minute()
	if startMin < endMin {
		return curMin >= startMin && curMin < endMin
	}
	return curMin >= startMin || curMin < endMin
}

func (r *Runtime) currentRefreshStrategy() QuotaRefreshStrategySettings {
	r.mu.RLock()
	st := r.state.Settings.QuotaRefreshStrategy
	normalizeQuotaRefreshStrategySettings(&st)
	r.mu.RUnlock()
	return st
}

// RecomputeLiveQuotaNow 供前端一键立即重算本地消费推算余量（零网络请求）并立刻推送最新快照与任务栏摘要。
func (r *Runtime) RecomputeLiveQuotaNow() (HubSnapshot, bool, bool) {
	nowMs := time.Now().UnixMilli()
	agChanged, codexChanged := r.RefreshLiveQuotaProjections(nowMs, true)
	if r.liveQuota != nil && r.currentRefreshStrategy().LocalCalcDebugLog {
		r.liveQuota.logDecision(true, "recompute", "all", "", "", fmt.Sprintf("manual_recompute agChanged=%v codexChanged=%v", agChanged, codexChanged), 0, 0, 0, nowMs)
	}
	snap := r.snapshotFast()
	r.broadcastSnapshotWith(snap)
	r.broadcastUsageUpdated()
	r.broadcastUsageUpdatedFor(PlatformCodex)
	return snap, agChanged, codexChanged
}

// checkAGLowQuotaPreGuardNeeded 检查 Antigravity 活跃号是否远端尚未低额、但本地实时推算已跌破 AutoGuard 阈值，需要提前触发远端核验。
func (r *Runtime) checkAGLowQuotaPreGuardNeeded(acc storedAntigravityAccount, cfg AntigravityAutoSwitchConfig) string {
	if r.liveQuota == nil || (!cfg.AlertEnabled && !cfg.AutoSwitchEnabled) || acc.Quota == nil || len(acc.Quota.Buckets) == 0 {
		return ""
	}
	if matchAGLowReason(acc.Quota, cfg) != "" {
		return ""
	}
	anchorAt := resolveAGQuotaAnchorAtMs(acc)
	for _, b := range acc.Quota.Buckets {
		grp := strings.ToLower(b.Group)
		isClaude := grp == "claude" || grp == "3p"
		isGemini := grp == "gemini" || grp == "carbon"
		if isClaude && !cfg.ClaudeEnabled {
			continue
		}
		if isGemini && !cfg.GeminiEnabled {
			continue
		}
		threshold := cfg.FiveHourThreshold
		if strings.EqualFold(b.Period, "weekly") && cfg.WeeklyThreshold > 0 {
			threshold = cfg.WeeklyThreshold
		}
		if isClaude && cfg.ClaudeThreshold > 0 {
			threshold = cfg.ClaudeThreshold
		} else if isGemini && cfg.GeminiThreshold > 0 {
			threshold = cfg.GeminiThreshold
		}
		if threshold <= 0 {
			continue
		}
		proj, ok := r.liveQuota.getAGWindow(acc.ID, b.Key)
		if !ok || !proj.Meta.Projected || proj.SourceAnchorAtMs != anchorAt {
			continue
		}
		if proj.ProjectedPct <= threshold {
			return fmt.Sprintf("%s 实时推算余量 %d%% <= 预警阈值 %d%%（远端核验）", b.Label, proj.ProjectedPct, threshold)
		}
	}
	return ""
}

// checkCodexLowQuotaPreGuardNeeded 检查 Codex 活跃号是否远端尚未低额、但本地实时推算已跌破 AutoGuard 阈值。
func (r *Runtime) checkCodexLowQuotaPreGuardNeeded(acc storedCodexAccount, cfg CodexAutoSwitchConfig) string {
	if r.liveQuota == nil || (!cfg.AlertEnabled && !cfg.AutoSwitchEnabled) || acc.AuthMode == "apikey" || acc.Quota == nil {
		return ""
	}
	if acc.Quota.HourlyPresent && cfg.PrimaryThreshold > 0 && acc.Quota.HourlyPercentage <= cfg.PrimaryThreshold {
		return ""
	}
	if acc.Quota.WeeklyPresent && cfg.SecondaryThreshold > 0 && acc.Quota.WeeklyPercentage <= cfg.SecondaryThreshold {
		return ""
	}
	anchorAt := resolveCodexQuotaAnchorAtMs(acc)
	if acc.Quota.HourlyPresent && cfg.PrimaryThreshold > 0 {
		if proj, ok := r.liveQuota.getCodexWindow(acc.ID, "codex:5h"); ok && proj.Meta.Projected && proj.SourceAnchorAtMs == anchorAt && proj.ProjectedPct <= cfg.PrimaryThreshold {
			return fmt.Sprintf("Codex 5h 实时推算余量 %d%% <= 预警阈值 %d%%（远端核验）", proj.ProjectedPct, cfg.PrimaryThreshold)
		}
	}
	if acc.Quota.WeeklyPresent && cfg.SecondaryThreshold > 0 {
		if proj, ok := r.liveQuota.getCodexWindow(acc.ID, "codex:weekly"); ok && proj.Meta.Projected && proj.SourceAnchorAtMs == anchorAt && proj.ProjectedPct <= cfg.SecondaryThreshold {
			return fmt.Sprintf("Codex 7d 实时推算余量 %d%% <= 预警阈值 %d%%（远端核验）", proj.ProjectedPct, cfg.SecondaryThreshold)
		}
	}
	return ""
}

func (r *Runtime) resolveCodexLiveBudgets(
	acc storedCodexAccount,
	events []AGUsageEvent,
	rates []AGPricingRate,
	pricingMode string,
	nowMs int64,
	budgetMode string,
) (budget5h, budgetWeekly float64) {
	acctKey := codexAccountUsageKey(acc)
	tier := nonEmptyOr(acc.PlanType, "FREE")
	budget5h = codexPriorBudgetUsd(tier, "5h")
	budgetWeekly = codexPriorBudgetUsd(tier, "weekly")
	if acc.Quota == nil || r.platformUsage == nil {
		return budget5h, budgetWeekly
	}
	resolveOne := func(bucketKey, period string, pct int, resetAt, winMins, defaultWinMs int64, prior float64) float64 {
		winMs := defaultWinMs
		if winMins > 0 {
			winMs = winMins * 60 * 1000
		}
		cycleStart := nowMs - winMs
		if resetAt > nowMs {
			cycleStart = resetAt - winMs
		}
		st := aggregateEventsForAccount(PlatformCodex, events, acctKey, cycleStart, nowMs, rates, pricingMode)
		bud, _, _ := r.platformUsage.calibrator.ResolveBucketBudget(genericQuotaBucketInput{
			HistoryID:         "codex::" + acctKey + "::" + bucketKey,
			BucketKey:         bucketKey,
			PoolKey:           "codex",
			Period:            period,
			RemainingFraction: clampFloat(float64(pct)/100.0, 0, 1),
			ResetTimeMs:       resetAt,
			WindowMs:          winMs,
			PriorBudgetUsd:    prior,
		}, st.costSum, st.totalTok, st.reqCount, st.unpricedCnt, nowMs, budgetMode)
		return bud
	}
	if acc.Quota.HourlyPresent {
		budget5h = resolveOne("codex:5h", "5h", acc.Quota.HourlyPercentage, acc.Quota.HourlyResetAt, acc.Quota.HourlyWindowMinutes, agFiveHoursMs, budget5h)
	}
	if acc.Quota.WeeklyPresent {
		budgetWeekly = resolveOne("codex:weekly", "weekly", acc.Quota.WeeklyPercentage, acc.Quota.WeeklyResetAt, acc.Quota.WeeklyWindowMinutes, agSevenDaysMs, budgetWeekly)
	}
	return budget5h, budgetWeekly
}

// hydrateSmartRefreshDefaults 在首轮消费检测尚未落盘前，用当前活跃号套餐先验/EWMA 补齐阈值与基准预算。
func hydrateSmartRefreshDefaults(st *AGSmartRefreshRuntimeStatus, cfg AntigravitySmartRefreshSettings, tier string, tracker *agQuotaTracker) {
	if st == nil {
		return
	}
	if strings.TrimSpace(tier) != "" {
		st.Tier = normalizeAGSubscriptionTier(tier)
	}
	if st.Threshold5hPct <= 0 || st.ThresholdWeeklyPct <= 0 {
		d5, dw := tierSmartRefreshThresholds(cfg, st.Tier)
		if st.Threshold5hPct <= 0 {
			st.Threshold5hPct = math.Round(d5*100) / 100
		}
		if st.ThresholdWeeklyPct <= 0 {
			st.ThresholdWeeklyPct = math.Round(dw*100) / 100
		}
	}
	if (st.Budget5hUsd <= 0 || st.BudgetWeeklyUsd <= 0) && tracker != nil {
		b5, bw := tracker.BudgetForPool(st.ActiveEmail, st.Tier, nonEmptyOr(st.ActivePool, "gemini"))
		if st.Budget5hUsd <= 0 {
			st.Budget5hUsd = math.Round(b5*100) / 100
		}
		if st.BudgetWeeklyUsd <= 0 {
			st.BudgetWeeklyUsd = math.Round(bw*100) / 100
		}
	}
}

func tierSmartRefreshThresholds(cfg AntigravitySmartRefreshSettings, tier string) (drop5hPct, dropWeeklyPct float64) {
	switch normalizeAGSubscriptionTier(tier) {
	case "ULTRA LITE":
		return cfg.UltraLite5hDropPct, cfg.UltraLiteWeeklyDropPct
	case "ULTRA":
		return cfg.Ultra5hDropPct, cfg.UltraWeeklyDropPct
	case "PRO":
		return cfg.Pro5hDropPct, cfg.ProWeeklyDropPct
	default:
		return cfg.Free5hDropPct, cfg.FreeWeeklyDropPct
	}
}

// codexPreGuardController 统一管理 Codex 消费触发刷新、重置到期核验与 AutoGuard 低额预检的冷却、小时上限与防漂移退避。
type codexPreGuardController struct {
	mu                     sync.Mutex
	lastTriggerAtMs        int64
	hourlyTriggers         []int64
	lastVerifiedAnchorAtMs map[string]int64
	resetTriggeredAt       map[string]int64
	driftMultiplier        map[string]float64
}

func newCodexPreGuardController() *codexPreGuardController {
	return &codexPreGuardController{
		lastVerifiedAnchorAtMs: make(map[string]int64),
		resetTriggeredAt:       make(map[string]int64),
		driftMultiplier:        make(map[string]float64),
	}
}

func (c *codexPreGuardController) pruneHourlyLocked(nowMs int64) {
	cutoff := nowMs - 3600_000
	kept := c.hourlyTriggers[:0]
	for _, ts := range c.hourlyTriggers {
		if ts > cutoff {
			kept = append(kept, ts)
		}
	}
	c.hourlyTriggers = kept
}

func (c *codexPreGuardController) driftFor(accountID string) float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	m := c.driftMultiplier[accountID]
	if m < 1.0 {
		return 1.0
	}
	return m
}

func (c *codexPreGuardController) resetAlreadyTriggered(key string, resetAt int64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.resetTriggeredAt[key] >= resetAt
}

func (c *codexPreGuardController) canTrigger(accountID string, anchorAtMs, nowMs int64, minCooldownSec, maxHourly int) (bool, string) {
	if minCooldownSec < 90 {
		minCooldownSec = 90
	}
	if maxHourly < 4 {
		maxHourly = 12
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pruneHourlyLocked(nowMs)
	if len(c.hourlyTriggers) >= maxHourly {
		return false, "hourly_cap"
	}
	mult := c.driftMultiplier[accountID]
	if mult < 1.0 {
		mult = 1.0
	}
	coolMs := int64(float64(minCooldownSec*1000) * mult)
	if c.lastTriggerAtMs > 0 && nowMs-c.lastTriggerAtMs < coolMs {
		return false, "cooldown"
	}
	if prevAnchor := c.lastVerifiedAnchorAtMs[accountID]; prevAnchor > 0 && prevAnchor == anchorAtMs && c.lastTriggerAtMs > 0 && nowMs-c.lastTriggerAtMs < coolMs {
		return false, "same_anchor_cooldown"
	}
	return true, ""
}

func (c *codexPreGuardController) markTriggered(accountID string, anchorAtMs, nowMs int64, resetDueKey string) {
	c.mu.Lock()
	c.lastTriggerAtMs = nowMs
	c.lastVerifiedAnchorAtMs[accountID] = anchorAtMs
	c.hourlyTriggers = append(c.hourlyTriggers, nowMs)
	if resetDueKey != "" {
		c.resetTriggeredAt[resetDueKey] = nowMs
	}
	c.mu.Unlock()
}

func (c *codexPreGuardController) recordOutcome(accountID string, prevQuota, nextQuota *CodexQuota) {
	changed := false
	if prevQuota == nil || nextQuota == nil {
		changed = true
	} else if prevQuota.HourlyPercentage != nextQuota.HourlyPercentage || prevQuota.WeeklyPercentage != nextQuota.WeeklyPercentage {
		changed = true
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if changed {
		c.driftMultiplier[accountID] = 1.0
		return
	}
	cur := c.driftMultiplier[accountID]
	switch {
	case cur < 1.5:
		c.driftMultiplier[accountID] = 1.5
	case cur < 2.0:
		c.driftMultiplier[accountID] = 2.0
	default:
		c.driftMultiplier[accountID] = 3.0
	}
}

func snapshotBucketFractions(q *AntigravityQuota) map[string]float64 {
	m := make(map[string]float64)
	if q == nil {
		return m
	}
	for _, b := range q.Buckets {
		m[b.Key] = agBucketFraction(b)
	}
	return m
}

func (r *Runtime) broadcastUsageUpdated() {
	if r.onBroadcast != nil {
		r.onBroadcast("aihub.usageUpdated", map[string]any{"updatedAtMs": time.Now().UnixMilli()})
	}
}

func changedHint(resetDueKey string) bool {
	return resetDueKey != ""
}
