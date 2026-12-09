package antigravity

import (
	"context"
	"fmt"
	"strings"

	"mote/backend/internal/ai/spi"
)

const agCandidateHysteresisPct = 5

func agCandidateEffectiveFloor(threshold, minCand int) (floor int, fromMinCand bool) {
	hyst := threshold + agCandidateHysteresisPct
	if threshold >= 95 {
		hyst = threshold + 1
	} else if hyst > 95 {
		hyst = 95
	}
	if minCand >= hyst {
		return minCand, true
	}
	return hyst, false
}

// resolveAGBucketGuardThreshold 按模型族开关与阈值解析该配额桶是否受自动切号守卫监控。
func resolveAGBucketGuardThreshold(b QuotaBucket, cfg AutoSwitchConfig) (threshold int, active bool) {
	gl := strings.ToLower(b.Group + " " + b.Key)
	isClaude := strings.Contains(gl, "claude") || strings.Contains(gl, "3p")
	isGemini := strings.Contains(gl, "gemini") || strings.Contains(gl, "carbon")
	if isClaude {
		if !cfg.ClaudeEnabled {
			return 0, false
		}
		return cfg.ClaudeThreshold, cfg.ClaudeThreshold > 0
	}
	if isGemini {
		if !cfg.GeminiEnabled {
			return 0, false
		}
		return cfg.GeminiThreshold, cfg.GeminiThreshold > 0
	}
	// 非 Claude / Gemini 未知模型桶：任一模型族开关启用时沿用启用的最高灵敏度阈值兜底。
	best := 0
	if cfg.ClaudeEnabled && cfg.ClaudeThreshold > best {
		best = cfg.ClaudeThreshold
	}
	if cfg.GeminiEnabled && cfg.GeminiThreshold > best {
		best = cfg.GeminiThreshold
	}
	return best, best > 0
}

func matchAGAuthoritativeLowReason(q *Quota, cfg AutoSwitchConfig, nowMs int64) string {
	reason, _ := matchAGAuthoritativeLowDetail(q, cfg, nowMs, true)
	return reason
}

func matchAGAuthoritativeLowDetail(q *Quota, cfg AutoSwitchConfig, nowMs int64, authoritativeOnly bool) (reason string, exhausted bool) {
	effList := computeEffectiveAntigravityBuckets(q, nowMs, authoritativeOnly)
	for _, eb := range effList {
		th, ok := resolveAGBucketGuardThreshold(eb.Bucket, cfg)
		if !ok {
			continue
		}
		if eb.Percentage <= th {
			return fmt.Sprintf("%s 余量 %d%% ≤ %d%%", spi.NonEmptyOr(eb.Bucket.Label, eb.Bucket.Key), eb.Percentage, th), eb.Percentage <= 0
		}
	}
	return "", false
}

func formatAGTriggerHint(cfg AutoSwitchConfig) string {
	var parts []string
	if cfg.ClaudeEnabled {
		parts = append(parts, fmt.Sprintf("Claude ≤ %d%%", cfg.ClaudeThreshold))
	}
	if cfg.GeminiEnabled {
		parts = append(parts, fmt.Sprintf("Gemini ≤ %d%%", cfg.GeminiThreshold))
	}
	if len(parts) == 0 {
		return "未勾选监控模型族"
	}
	return strings.Join(parts, " · ")
}

func (p *Plugin) EvaluateAutoGuard(ctx context.Context, accs []spi.StoredAccount, activeID string, nowMs int64) spi.AutoSwitchDecision {
	return p.InspectAutoGuard(ctx, accs, activeID, nowMs).Decision
}

// InspectAutoGuard 输出 Antigravity 自动切号的完整权威评估（决策 + 候选顺位 + 跳过原因）。
func (p *Plugin) InspectAutoGuard(ctx context.Context, accs []spi.StoredAccount, activeID string, nowMs int64) spi.AutoGuardInspection {
	cfg := p.loadSettings(ctx).AutoSwitch
	execMode := spi.NormalizeAutoSwitchExecutionMode(cfg.ExecutionMode)
	insp := spi.AutoGuardInspection{
		Enabled:           cfg.AutoSwitchEnabled,
		ExecutionMode:     execMode,
		SelectionStrategy: spi.NormalizeAutoSwitchSelectionStrategy(cfg.SelectionStrategy),
		TriggerHint:       formatAGTriggerHint(cfg),
	}

	var cur *spi.StoredAccount
	var curProj spi.AccountProjection
	for i := range accs {
		if accs[i].ID == activeID {
			cur = &accs[i]
			curProj = p.ProjectAccount(accs[i], nowMs)
			break
		}
	}

	minCand := spi.ClampMinCandidateRemaining(cfg.MinCandidateRemaining)
	type candMeta struct {
		cand   spi.AutoGuardCandidate
		proj   spi.AccountProjection
		effPct *int
	}
	cands := make([]spi.AutoGuardCandidate, 0, len(accs))
	metaByID := make(map[string]candMeta, len(accs))

	for _, a := range accs {
		if a.ID == activeID {
			continue
		}
		proj := p.ProjectAccount(a, nowMs)
		title := spi.NonEmptyOr(proj.Title, a.Identity)
		if !proj.EligibleForAuto {
			insp.Skipped = append(insp.Skipped, spi.AutoSwitchSkippedAccount{
				ID: a.ID, Title: title, Reason: "abnormal",
				Detail: spi.NonEmptyOr(proj.StatusWarning, "账号异常或需重新授权"),
			})
			continue
		}
		if cfg.ScopeMode == "group" && (cfg.CandidateGroupID == "" || a.GroupID != cfg.CandidateGroupID) {
			insp.Skipped = append(insp.Skipped, spi.AutoSwitchSkippedAccount{
				ID: a.ID, Title: title, Reason: "out_of_scope", Detail: "不在指定候选分组内",
			})
			continue
		}
		if cfg.ScopeMode == "selected" {
			ok := false
			for _, id := range cfg.CandidateAccountIDs {
				if id == a.ID {
					ok = true
					break
				}
			}
			if !ok {
				insp.Skipped = append(insp.Skipped, spi.AutoSwitchSkippedAccount{
					ID: a.ID, Title: title, Reason: "out_of_scope", Detail: "未入选指定账号池",
				})
				continue
			}
		}
		qa := decodeQuota(a)
		if qa == nil || len(qa.Buckets) == 0 {
			insp.Skipped = append(insp.Skipped, spi.AutoSwitchSkippedAccount{
				ID: a.ID, Title: title, Reason: "low_quota", Detail: "尚未拉取配额数据",
			})
			continue
		}
		if lowWhy := matchAGAuthoritativeLowReason(qa, cfg, nowMs); lowWhy != "" {
			insp.Skipped = append(insp.Skipped, spi.AutoSwitchSkippedAccount{
				ID: a.ID, Title: title, Reason: "low_quota", Detail: lowWhy,
			})
			continue
		}
		effBuckets := computeEffectiveAntigravityBuckets(qa, nowMs, true)
		liveBuckets := computeEffectiveAntigravityBuckets(qa, nowMs, false)
		livePctByKey := make(map[string]int, len(liveBuckets))
		for _, lb := range liveBuckets {
			if lb.Bucket.Live != nil && lb.Bucket.Live.Projected && !lb.Bucket.Live.AnchorFromReset {
				livePctByKey[lb.Bucket.Key] = lb.Percentage
			}
		}
		monitoredMin := -1
		monitoredSum := 0
		monitoredCnt := 0
		var earliest5hReset int64
		skipDetail := ""
		for _, eb := range effBuckets {
			th, monitored := resolveAGBucketGuardThreshold(eb.Bucket, cfg)
			if !monitored {
				continue
			}
			pct := eb.Percentage
			if livePct, hasLive := livePctByKey[eb.Bucket.Key]; hasLive && livePct < pct {
				pct = livePct
			}
			label := spi.NonEmptyOr(eb.Bucket.Label, eb.Bucket.Key)
			if pct <= th {
				skipDetail = fmt.Sprintf("%s 实时余量 %d%% ≤ %d%%", label, pct, th)
				break
			}
			reqFloor, fromMinCand := agCandidateEffectiveFloor(th, minCand)
			if pct < reqFloor {
				if fromMinCand {
					skipDetail = fmt.Sprintf("监控模型余量 %d%% < 最低起跳 %d%%", pct, minCand)
				} else {
					skipDetail = fmt.Sprintf("%s 余量 %d%% 接近触发阈值 %d%%（需 ≥ %d%% 防抖安全余量）", label, pct, th, reqFloor)
				}
				break
			}
			if monitoredMin < 0 || pct < monitoredMin {
				monitoredMin = pct
			}
			monitoredSum += pct
			monitoredCnt++
			if strings.EqualFold(eb.Bucket.Period, "5h") && eb.Bucket.ResetAt > nowMs {
				if earliest5hReset == 0 || eb.Bucket.ResetAt < earliest5hReset {
					earliest5hReset = eb.Bucket.ResetAt
				}
			}
		}
		if skipDetail != "" {
			insp.Skipped = append(insp.Skipped, spi.AutoSwitchSkippedAccount{
				ID: a.ID, Title: title, Reason: "low_quota",
				Detail: skipDetail,
			})
			continue
		}
		score := proj.Score
		var effPct *int
		if monitoredCnt > 0 {
			avg := float64(monitoredSum) / float64(monitoredCnt)
			score = float64(monitoredMin)*0.6 + avg*0.4
			v := monitoredMin
			effPct = &v
		} else if proj.RemainingPct != nil {
			v := *proj.RemainingPct
			effPct = &v
		}
		cand := spi.AutoGuardCandidate{
			ID:          a.ID,
			Score:       score,
			ResetAtMs:   earliest5hReset,
			ExpiresAtMs: proj.ExpiresAtMs,
			Priority:    a.Priority,
			Expiring:    proj.ExpiringSoon,
		}
		cands = append(cands, cand)
		metaByID[a.ID] = candMeta{cand: cand, proj: proj, effPct: effPct}
	}

	ranked := spi.RankAutoGuardCandidates(cfg.SelectionStrategy, cands, nowMs)
	insp.RankedCandidates = make([]spi.AutoSwitchCandidateView, 0, len(ranked))
	for idx, cid := range ranked {
		m := metaByID[cid]
		metric := m.proj.PrimaryMetric
		if m.effPct != nil {
			metric = fmt.Sprintf("%d%%", *m.effPct)
		}
		insp.RankedCandidates = append(insp.RankedCandidates, spi.AutoSwitchCandidateView{
			ID:            cid,
			Title:         spi.NonEmptyOr(m.proj.Title, cid),
			Subtitle:      m.proj.Subtitle,
			PlanLabel:     m.proj.PlanLabel,
			PrimaryMetric: metric,
			EffectivePct:  m.effPct,
			ReasonTag:     spi.FormatAutoGuardCandidateReason(cfg.SelectionStrategy, idx, m.cand, metric, nowMs),
		})
	}

	if !cfg.AutoSwitchEnabled || cur == nil || len(ranked) == 0 {
		return insp
	}

	reason := ""
	urgent := false
	activeAbnormal := false
	if broken, brokenMsg := spi.IsActiveAccountBroken(*cur, curProj); broken {
		reason = brokenMsg
		urgent = true
		activeAbnormal = true
	} else {
		reason, urgent = matchAGAuthoritativeLowDetail(decodeQuota(*cur), cfg, nowMs, true)
	}
	if reason == "" {
		return insp
	}

	insp.Decision = spi.AutoSwitchDecision{
		ShouldSwitch:         true,
		CandidateID:          ranked[0],
		CandidateIDs:         ranked,
		Reason:               reason,
		ExecutionMode:        execMode,
		Urgent:               urgent && (activeAbnormal || spi.EffectiveUrgentBypass(cfg.UrgentBypassCooldown)),
		ActiveAbnormal:       activeAbnormal,
		CooldownSec:          cfg.CooldownSeconds,
		FailQuarantineMin:    cfg.FailQuarantineMinutes,
		AutoResumeEnabled:    spi.EffectiveTaskResumeEnabled(cfg.AutoResumeEnabled),
		AutoResumeMode:       spi.NormalizeTaskResumeMode(cfg.AutoResumeMode),
		AutoResumePrompt:     cfg.AutoResumePrompt,
		AutoResumeMaxRelays:  spi.ClampTaskResumeMaxRelays(cfg.AutoResumeMaxRelays),
		AutoResumeIncludeGit: spi.EffectiveTaskResumeIncludeGit(cfg.AutoResumeIncludeGit),
	}
	return insp
}
