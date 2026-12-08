package automation

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"mote/backend/internal/ai/spi"
)

const (
	autoSwitchCooldownMs  = 30_000
	autoFailQuarantineMs  = 5 * 60 * 1000
	autoSwitchMaxAttempts = 5
	resumeRelayWindowMs   = 30 * 60 * 1000
)

type resumeRelayCounter struct {
	count         int
	windowStartMs int64
}

// LastTaskResume 返回指定平台最近一次切号后任务自动续跑的执行记录（内存态，零 I/O）。
func (c *Coordinator) LastTaskResume(platformID string) *spi.TaskResumeResult {
	if c == nil {
		return nil
	}
	plat := strings.ToLower(strings.TrimSpace(platformID))
	c.taskResumeMu.Lock()
	res, ok := c.lastTaskResume[plat]
	c.taskResumeMu.Unlock()
	if !ok {
		return nil
	}
	cp := res
	return &cp
}

func (c *Coordinator) setLastTaskResume(platformID string, res spi.TaskResumeResult) {
	if c == nil {
		return
	}
	plat := strings.ToLower(strings.TrimSpace(platformID))
	c.taskResumeMu.Lock()
	if c.lastTaskResume == nil {
		c.lastTaskResume = make(map[string]spi.TaskResumeResult)
	}
	c.lastTaskResume[plat] = res
	c.taskResumeMu.Unlock()
}

func (c *Coordinator) consumeResumeRelayBudget(platformID, workspaceDir string, maxRelays int, nowMs int64) (relayIndex int, allowed bool) {
	key := strings.ToLower(strings.TrimSpace(platformID)) + "|" + strings.ToLower(strings.TrimSpace(workspaceDir))
	c.taskResumeMu.Lock()
	defer c.taskResumeMu.Unlock()
	if c.resumeRelayTrack == nil {
		c.resumeRelayTrack = make(map[string]resumeRelayCounter)
	}
	cur := c.resumeRelayTrack[key]
	if cur.windowStartMs == 0 || nowMs-cur.windowStartMs > resumeRelayWindowMs {
		cur = resumeRelayCounter{count: 0, windowStartMs: nowMs}
	}
	if cur.count >= maxRelays {
		return cur.count, false
	}
	cur.count++
	c.resumeRelayTrack[key] = cur
	return cur.count, true
}

// EvaluateAutoGuard 评估指定平台的自动切号守卫：
// 支持平台自定义 AutoGuardCapable，否则走全平台统一的百分比+严格分区隔离+FEFO评估器；
// 支持有序多候选 Failover 与失败候选临时隔离，仅在真正切号成功后写入冷却。
func (c *Coordinator) EvaluateAutoGuard(ctx context.Context, platformID string) {
	if c == nil || c.host == nil || c.repo == nil {
		return
	}
	plat := strings.ToLower(strings.TrimSpace(platformID))
	plug, ok := c.host.Plugin(plat)
	if !ok || plug.Descriptor().AutoSwitchUnsupported {
		return
	}
	accs, err := c.repo.ListAccounts(ctx, plat)
	if err != nil || len(accs) < 2 {
		return
	}
	activeID := c.repo.GetActiveAccountID(ctx, plat)
	if activeID == "" {
		return
	}
	nowMs := time.Now().UnixMilli()

	var dec spi.AutoSwitchDecision
	if custom, ok := plug.(spi.AutoGuardCapable); ok {
		dec = custom.EvaluateAutoGuard(ctx, accs, activeID, nowMs)
	} else {
		var cfg spi.PercentAutoSwitchConfig
		if raw := c.repo.GetPlatformSettings(ctx, plat); len(raw) > 0 {
			var wrapper struct {
				AutoSwitch *spi.PercentAutoSwitchConfig `json:"autoSwitch"`
			}
			if json.Unmarshal(raw, &wrapper) == nil && wrapper.AutoSwitch != nil {
				cfg = *wrapper.AutoSwitch
			}
		}
		if cfg.AutoSwitchEnabled {
			projs := make([]spi.AccountProjection, len(accs))
			for i, a := range accs {
				projs[i] = plug.ProjectAccount(a, nowMs)
			}
			dec = EvaluatePercentGuardAt(cfg, accs, projs, activeID, nowMs)
		}
	}
	if !dec.ShouldSwitch {
		return
	}
	cooldownMs := spi.EffectiveAutoSwitchCooldownMs(dec.CooldownSec)
	if !dec.Urgent && !c.canTriggerAutoSwitch(plat, nowMs, cooldownMs) {
		return
	}

	candidates := collectDecisionCandidates(dec, activeID)
	if len(candidates) == 0 {
		return
	}

	// 若已开启切号后任务自动续跑且平台支持 TaskResumeCapable，在切号写盘/重启前先捕获当前活跃任务现场。
	var capturedTask *spi.TaskResumeContext
	taskResumer, supportsResume := plug.(spi.TaskResumeCapable)
	if dec.AutoResumeEnabled && supportsResume {
		if captured, hasActive := taskResumer.CaptureActiveTaskContext(ctx, nowMs); hasActive && captured != nil {
			capturedTask = captured
		}
	}

	quarantineMs := spi.EffectiveAutoFailQuarantineMs(dec.FailQuarantineMin)
	attempted := 0
	for _, cid := range candidates {
		if attempted >= autoSwitchMaxAttempts {
			break
		}
		if c.isAutoFailQuarantined(plat, cid, nowMs) {
			continue
		}
		attempted++
		restart := dec.Restart
		opts := spi.SwitchOptions{
			Platform:      plat,
			AccountID:     cid,
			Trigger:       "auto",
			AutoReason:    dec.Reason,
			RestartClient: &restart,
		}
		swRes, swErr := c.host.SwitchAccount(ctx, plat, cid, opts)
		if swErr != nil {
			c.markAutoFailQuarantine(plat, cid, nowMs, quarantineMs)
			if c.env != nil && c.env.Log != nil {
				c.env.Log.Warn("ai.autoguard", "自动切号候选失败，尝试下一候选 platform=%s candidate=%s attempt=%d err=%v", plat, cid, attempted, swErr)
			}
			continue
		}
		c.clearAutoFailQuarantine(plat, cid)
		c.markAutoSwitch(plat, nowMs)
		if c.env != nil && c.env.Log != nil {
			c.env.Log.Info("ai.autoguard", "触发自动切号成功 platform=%s candidate=%s attempt=%d reason=%s", plat, cid, attempted, dec.Reason)
		}
		if dec.AutoResumeEnabled && supportsResume {
			c.dispatchPostSwitchTaskResume(plat, taskResumer, capturedTask, dec, cid, swRes.AccountLabel, nowMs)
		}
		return
	}
	if attempted > 0 && c.env != nil && c.env.Log != nil {
		c.env.Log.Warn("ai.autoguard", "自动切号候选池全部尝试失败 platform=%s attempts=%d reason=%s", plat, attempted, dec.Reason)
	}
}

func collectDecisionCandidates(dec spi.AutoSwitchDecision, activeID string) []string {
	raw := dec.CandidateIDs
	if len(raw) == 0 && strings.TrimSpace(dec.CandidateID) != "" {
		raw = []string{dec.CandidateID}
	}
	out := make([]string, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, id := range raw {
		clean := strings.TrimSpace(id)
		if clean == "" || clean == activeID {
			continue
		}
		if _, dup := seen[clean]; dup {
			continue
		}
		seen[clean] = struct{}{}
		out = append(out, clean)
	}
	return out
}

// EvaluatePercentGuard 是全平台通用的自动切号评估纯函数，强制执行 PartitionKey 渠道隔离与选号策略排序。
func EvaluatePercentGuard(cfg spi.PercentAutoSwitchConfig, accs []spi.StoredAccount, projs []spi.AccountProjection, activeID string) spi.AutoSwitchDecision {
	return EvaluatePercentGuardAt(cfg, accs, projs, activeID, time.Now().UnixMilli())
}

// EvaluatePercentGuardAt 允许注入当前时间戳（毫秒），支持候选账号重置到期恢复与 FEFO 防浪费排序。
func EvaluatePercentGuardAt(cfg spi.PercentAutoSwitchConfig, accs []spi.StoredAccount, projs []spi.AccountProjection, activeID string, nowMs int64) spi.AutoSwitchDecision {
	if !cfg.AutoSwitchEnabled || len(accs) != len(projs) || len(accs) < 2 {
		return spi.AutoSwitchDecision{}
	}
	threshold := cfg.Threshold
	if threshold <= 0 || threshold > 100 {
		threshold = 15
	}

	activeIdx := -1
	for i := range accs {
		if accs[i].ID == activeID {
			activeIdx = i
			break
		}
	}
	if activeIdx < 0 {
		return spi.AutoSwitchDecision{}
	}
	cur := projs[activeIdx]
	if cur.Unlimited || cur.RemainingPct == nil {
		return spi.AutoSwitchDecision{}
	}
	// 当前账号配额窗口已本地跨过重置时间且并非异常态时，不因陈旧的重置前快照误切
	if cur.ResetAtMs > 0 && nowMs >= cur.ResetAtMs && cur.Health != "abnormal" {
		return spi.AutoSwitchDecision{}
	}
	if *cur.RemainingPct > threshold {
		return spi.AutoSwitchDecision{}
	}

	activePart := strings.ToLower(strings.TrimSpace(spi.NonEmptyOr(cur.PartitionKey, accs[activeIdx].PartitionKey)))
	minCand := spi.ClampMinCandidateRemaining(cfg.MinCandidateRemaining)
	cands := make([]spi.AutoGuardCandidate, 0, len(accs)-1)
	for i := range accs {
		if i == activeIdx {
			continue
		}
		p := projs[i]
		if !p.CanSwitch || !p.EligibleForAuto || p.Health == "abnormal" {
			continue
		}
		candPart := strings.ToLower(strings.TrimSpace(spi.NonEmptyOr(p.PartitionKey, accs[i].PartitionKey)))
		if activePart != "" && candPart != activePart {
			continue
		}
		if !MatchPercentScope(accs[i], cfg) {
			continue
		}
		effScore := p.Score
		candResetAt := p.ResetAtMs
		if !p.Unlimited {
			var effPct int
			if p.ResetAtMs > 0 && nowMs >= p.ResetAtMs {
				// 候选账号已跨过重置时间，本地视作已满血恢复（旧窗口不再计为倒计时中）
				effPct = 100
				if effScore < 100 {
					effScore = 100
				}
				candResetAt = 0
			} else if p.RemainingPct == nil {
				continue
			} else {
				effPct = *p.RemainingPct
			}
			if effPct <= threshold || effPct <= *cur.RemainingPct || (minCand > 0 && effPct < minCand) {
				continue
			}
		}
		cands = append(cands, spi.AutoGuardCandidate{
			ID:          accs[i].ID,
			Score:       effScore,
			ResetAtMs:   candResetAt,
			ExpiresAtMs: p.ExpiresAtMs,
			Priority:    accs[i].Priority,
			Unlimited:   p.Unlimited,
			Expiring:    p.ExpiringSoon,
		})
	}
	ranked := spi.RankAutoGuardCandidates(cfg.SelectionStrategy, cands, nowMs)
	if len(ranked) == 0 {
		return spi.AutoSwitchDecision{}
	}
	return spi.AutoSwitchDecision{
		ShouldSwitch:         true,
		CandidateID:          ranked[0],
		CandidateIDs:         ranked,
		Reason:               fmt.Sprintf("剩余额度 %d%% ≤ 阈值 %d%%", *cur.RemainingPct, threshold),
		Restart:              cfg.RestartOnAutoSwitch,
		Urgent:               *cur.RemainingPct <= 0 && spi.EffectiveUrgentBypass(cfg.UrgentBypassCooldown),
		CooldownSec:          cfg.CooldownSeconds,
		FailQuarantineMin:    cfg.FailQuarantineMinutes,
		AutoResumeEnabled:    cfg.AutoResumeEnabled,
		AutoResumeMode:       spi.NormalizeTaskResumeMode(cfg.AutoResumeMode),
		AutoResumePrompt:     cfg.AutoResumePrompt,
		AutoResumeMaxRelays:  spi.ClampTaskResumeMaxRelays(cfg.AutoResumeMaxRelays),
		AutoResumeIncludeGit: spi.EffectiveTaskResumeIncludeGit(cfg.AutoResumeIncludeGit),
	}
}

// MatchPercentScope 检查账号是否符合自动切号候选池作用域（all / group / selected）。
func MatchPercentScope(acc spi.StoredAccount, cfg spi.PercentAutoSwitchConfig) bool {
	switch strings.ToLower(strings.TrimSpace(cfg.ScopeMode)) {
	case "group":
		return strings.TrimSpace(cfg.CandidateGroupID) != "" && strings.TrimSpace(acc.GroupID) == strings.TrimSpace(cfg.CandidateGroupID)
	case "selected":
		for _, id := range cfg.CandidateAccountIDs {
			if strings.TrimSpace(id) == acc.ID {
				return true
			}
		}
		return false
	default:
		return true
	}
}

// MatchAccountScope 检查账号是否符合分组与标签筛选条件（供通用与平台自定义守卫复用）。
func MatchAccountScope(groupID string, tags []string, targetGroup string, targetTags []string) bool {
	if tg := strings.TrimSpace(targetGroup); tg != "" && strings.TrimSpace(groupID) != tg {
		return false
	}
	if len(targetTags) == 0 {
		return true
	}
	have := make(map[string]struct{}, len(tags))
	for _, t := range tags {
		have[strings.ToLower(strings.TrimSpace(t))] = struct{}{}
	}
	for _, req := range targetTags {
		if _, ok := have[strings.ToLower(strings.TrimSpace(req))]; ok {
			return true
		}
	}
	return false
}

func (c *Coordinator) canTriggerAutoSwitch(platformID string, nowMs, cooldownMs int64) bool {
	if cooldownMs <= 0 {
		cooldownMs = autoSwitchCooldownMs
	}
	c.autoGuardMu.Lock()
	defer c.autoGuardMu.Unlock()
	last := c.autoSwitchLast[platformID]
	return nowMs-last >= cooldownMs
}

func (c *Coordinator) markAutoSwitch(platformID string, nowMs int64) {
	c.autoGuardMu.Lock()
	c.autoSwitchLast[platformID] = nowMs
	c.autoGuardMu.Unlock()
}

func (c *Coordinator) isAutoFailQuarantined(platformID, accountID string, nowMs int64) bool {
	key := platformID + ":" + accountID
	c.autoGuardMu.Lock()
	defer c.autoGuardMu.Unlock()
	until, ok := c.autoFailUntil[key]
	if !ok {
		return false
	}
	if nowMs >= until {
		delete(c.autoFailUntil, key)
		return false
	}
	return true
}

func (c *Coordinator) markAutoFailQuarantine(platformID, accountID string, nowMs, quarantineMs int64) {
	if quarantineMs <= 0 {
		quarantineMs = autoFailQuarantineMs
	}
	key := platformID + ":" + accountID
	c.autoGuardMu.Lock()
	c.autoFailUntil[key] = nowMs + quarantineMs
	c.autoGuardMu.Unlock()
}

func (c *Coordinator) dispatchPostSwitchTaskResume(
	plat string,
	resumer spi.TaskResumeCapable,
	captured *spi.TaskResumeContext,
	dec spi.AutoSwitchDecision,
	newAccountID, newAccountLabel string,
	nowMs int64,
) {
	if captured == nil {
		c.setLastTaskResume(plat, spi.TaskResumeResult{
			Attempted:    false,
			Succeeded:    true,
			Mode:         "skipped",
			Message:      "切号前未检测到正在进行的未完结任务，无需自动续跑",
			ExecutedAtMs: nowMs,
		})
		c.host.NotifyPlatformChanged(plat)
		return
	}
	maxRelays := spi.ClampTaskResumeMaxRelays(dec.AutoResumeMaxRelays)
	relayIdx, allowed := c.consumeResumeRelayBudget(plat, captured.WorkspaceDir, maxRelays, nowMs)
	if !allowed {
		res := spi.TaskResumeResult{
			Attempted:    true,
			Succeeded:    false,
			Mode:         "circuit_open",
			SessionID:    captured.SessionID,
			WorkspaceDir: captured.WorkspaceDir,
			RelayCount:   relayIdx,
			Message:      fmt.Sprintf("30 分钟内已连续自动续跑 %d/%d 次，触发安全熔断以防止死循环耗尽号池", relayIdx, maxRelays),
			ExecutedAtMs: nowMs,
		}
		c.setLastTaskResume(plat, res)
		if c.env != nil && c.env.Log != nil {
			c.env.Log.Warn("ai.autoguard", "自动续跑触发熔断 platform=%s relays=%d/%d", plat, relayIdx, maxRelays)
		}
		c.host.NotifyPlatformChanged(plat)
		return
	}

	opts := spi.TaskResumeOptions{
		Mode:             spi.NormalizeTaskResumeMode(dec.AutoResumeMode),
		Prompt:           dec.AutoResumePrompt,
		IncludeGitStatus: dec.AutoResumeIncludeGit,
		MaxAutoRelays:    maxRelays,
		RelayIndex:       relayIdx,
		NewAccountID:     newAccountID,
		NewAccountLabel:  newAccountLabel,
	}
	runCtx := c.bgCtx
	if runCtx == nil {
		runCtx = context.Background()
	}
	c.spawn(func() {
		if dec.Restart {
			select {
			case <-runCtx.Done():
				return
			case <-time.After(1200 * time.Millisecond):
			}
		}
		res := resumer.ResumeInterruptedTask(runCtx, captured, opts)
		res.RelayCount = relayIdx
		if res.ExecutedAtMs == 0 {
			res.ExecutedAtMs = time.Now().UnixMilli()
		}
		c.setLastTaskResume(plat, res)
		if c.env != nil && c.env.Log != nil {
			if res.Succeeded {
				c.env.Log.Info("ai.autoguard", "切号后任务自动续跑已触发 platform=%s mode=%s relay=%d/%d msg=%s", plat, res.Mode, relayIdx, maxRelays, res.Message)
			} else {
				c.env.Log.Warn("ai.autoguard", "切号后任务自动续跑失败 platform=%s mode=%s err=%s", plat, res.Mode, res.Error)
			}
		}
		c.host.NotifyPlatformChanged(plat)
	})
}

func (c *Coordinator) clearAutoFailQuarantine(platformID, accountID string) {
	key := platformID + ":" + accountID
	c.autoGuardMu.Lock()
	delete(c.autoFailUntil, key)
	c.autoGuardMu.Unlock()
}
