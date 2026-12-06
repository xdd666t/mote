package automation

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"time"
	"mote/backend/internal/feature/aihub/usage"
	"mote/backend/internal/feature/aihub/model"
)

func (c *Coordinator) currentRefreshStrategy() model.QuotaRefreshStrategySettings {
	c.repo.RLock()
	st := c.repo.StateLocked().Settings.QuotaRefreshStrategy
	model.NormalizeQuotaRefreshStrategySettings(&st)
	c.repo.RUnlock()
	return st
}

// RecomputeLiveQuotaNow 供前端一键立即重算本地消费推算余量（零网络请求）并立刻推送最新快照与任务栏摘要。
func (c *Coordinator) RecomputeLiveQuotaNow() (model.HubSnapshot, bool, bool) {
	nowMs := time.Now().UnixMilli()
	agChanged, codexChanged := c.RefreshLiveQuotaProjections(nowMs, true)
	if c.liveQuota != nil && c.currentRefreshStrategy().LocalCalcDebugLog {
		c.liveQuota.logDecision(true, "recompute", "all", "", "", fmt.Sprintf("manual_recompute agChanged=%v codexChanged=%v", agChanged, codexChanged), 0, 0, 0, nowMs)
	}
	snap := c.host.SnapshotFast()
	c.host.BroadcastSnapshotWith(snap)
	c.broadcastUsageUpdated()
	c.usage.BroadcastUsageUpdatedFor(model.PlatformCodex)
	return snap, agChanged, codexChanged
}

// checkAGLowQuotaPreGuardNeeded 检查 Antigravity 活跃号是否远端尚未低额、但本地实时推算已跌破 AutoGuard 阈值，需要提前触发远端核验。
func (c *Coordinator) checkAGLowQuotaPreGuardNeeded(acc model.StoredAntigravityAccount, cfg model.AntigravityAutoSwitchConfig) string {
	if c.liveQuota == nil || (!cfg.AlertEnabled && !cfg.AutoSwitchEnabled) || acc.Quota == nil || len(acc.Quota.Buckets) == 0 {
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
		proj, ok := c.liveQuota.getAGWindow(acc.ID, b.Key)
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
func (c *Coordinator) checkCodexLowQuotaPreGuardNeeded(acc model.StoredCodexAccount, cfg model.CodexAutoSwitchConfig) string {
	if c.liveQuota == nil || (!cfg.AlertEnabled && !cfg.AutoSwitchEnabled) || acc.AuthMode == "apikey" || acc.Quota == nil {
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
		if proj, ok := c.liveQuota.getCodexWindow(acc.ID, "codex:5h"); ok && proj.Meta.Projected && proj.SourceAnchorAtMs == anchorAt && proj.ProjectedPct <= cfg.PrimaryThreshold {
			return fmt.Sprintf("Codex 5h 实时推算余量 %d%% <= 预警阈值 %d%%（远端核验）", proj.ProjectedPct, cfg.PrimaryThreshold)
		}
	}
	if acc.Quota.WeeklyPresent && cfg.SecondaryThreshold > 0 {
		if proj, ok := c.liveQuota.getCodexWindow(acc.ID, "codex:weekly"); ok && proj.Meta.Projected && proj.SourceAnchorAtMs == anchorAt && proj.ProjectedPct <= cfg.SecondaryThreshold {
			return fmt.Sprintf("Codex 7d 实时推算余量 %d%% <= 预警阈值 %d%%（远端核验）", proj.ProjectedPct, cfg.SecondaryThreshold)
		}
	}
	return ""
}

func (c *Coordinator) resolveCodexLiveBudgets(
	acc model.StoredCodexAccount,
	events []model.AGUsageEvent,
	rates []model.AGPricingRate,
	pricingMode string,
	nowMs int64,
	budgetMode string,
) (budget5h, budgetWeekly float64) {
	acctKey := usage.CodexAccountUsageKey(acc)
	tier := model.NonEmptyOr(acc.PlanType, "FREE")
	budget5h = usage.CodexPriorBudgetUsd(tier, "5h")
	budgetWeekly = usage.CodexPriorBudgetUsd(tier, "weekly")
	if acc.Quota == nil || c.usage == nil {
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
		st := usage.AggregateEventsForAccount(model.PlatformCodex, events, acctKey, cycleStart, nowMs, rates, pricingMode)
		bud, _, _ := c.usage.Calibrator.ResolveBucketBudget(usage.GenericQuotaBucketInput{
			HistoryID:         "codex::" + acctKey + "::" + bucketKey,
			BucketKey:         bucketKey,
			PoolKey:           "codex",
			Period:            period,
			RemainingFraction: clampFloat(float64(pct)/100.0, 0, 1),
			ResetTimeMs:       resetAt,
			WindowMs:          winMs,
			PriorBudgetUsd:    prior,
		}, st.CostSum(), st.TotalTok(), st.ReqCount(), st.UnpricedCnt(), nowMs, budgetMode)
		return bud
	}
	if acc.Quota.HourlyPresent {
		budget5h = resolveOne("codex:5h", "5h", acc.Quota.HourlyPercentage, acc.Quota.HourlyResetAt, acc.Quota.HourlyWindowMinutes, usage.AGFiveHoursMs, budget5h)
	}
	if acc.Quota.WeeklyPresent {
		budgetWeekly = resolveOne("codex:weekly", "weekly", acc.Quota.WeeklyPercentage, acc.Quota.WeeklyResetAt, acc.Quota.WeeklyWindowMinutes, usage.AGSevenDaysMs, budgetWeekly)
	}
	return budget5h, budgetWeekly
}

// hydrateSmartRefreshDefaults 在首轮消费检测尚未落盘前，用当前活跃号套餐先验/EWMA 补齐阈值与基准预算。
func hydrateSmartRefreshDefaults(st *model.AGSmartRefreshRuntimeStatus, cfg model.AntigravitySmartRefreshSettings, tier string, tracker *usage.AGQuotaTracker) {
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
		b5, bw := tracker.BudgetForPool(st.ActiveEmail, st.Tier, model.NonEmptyOr(st.ActivePool, "gemini"))
		if st.Budget5hUsd <= 0 {
			st.Budget5hUsd = math.Round(b5*100) / 100
		}
		if st.BudgetWeeklyUsd <= 0 {
			st.BudgetWeeklyUsd = math.Round(bw*100) / 100
		}
	}
}

func tierSmartRefreshThresholds(cfg model.AntigravitySmartRefreshSettings, tier string) (drop5hPct, dropWeeklyPct float64) {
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

func (c *codexPreGuardController) recordOutcome(accountID string, prevQuota, nextQuota *model.CodexQuota) {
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

func snapshotBucketFractions(q *model.AntigravityQuota) map[string]float64 {
	m := make(map[string]float64)
	if q == nil {
		return m
	}
	for _, b := range q.Buckets {
		m[b.Key] = usage.AGBucketFraction(b)
	}
	return m
}

func (c *Coordinator) broadcastUsageUpdated() {
	if c.env.OnBroadcast != nil {
		c.env.OnBroadcast("aihub.usageUpdated", map[string]any{"updatedAtMs": time.Now().UnixMilli()})
	}
}

func changedHint(resetDueKey string) bool {
	return resetDueKey != ""
}
