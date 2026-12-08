package automation

import (
	"fmt"
	"strings"
	"time"

	"mote/backend/internal/ai/spi"
)

// EvaluatePercentGuard 是全平台通用的自动切号评估纯函数，强制执行 PartitionKey 渠道隔离与选号策略排序。
func EvaluatePercentGuard(cfg spi.PercentAutoSwitchConfig, accs []spi.StoredAccount, projs []spi.AccountProjection, activeID string) spi.AutoSwitchDecision {
	return EvaluatePercentGuardAt(cfg, accs, projs, activeID, time.Now().UnixMilli())
}

// EvaluatePercentGuardAt 允许注入当前时间戳（毫秒），支持候选账号重置到期恢复、异常号故障接管与 FEFO 防浪费排序。
func EvaluatePercentGuardAt(cfg spi.PercentAutoSwitchConfig, accs []spi.StoredAccount, projs []spi.AccountProjection, activeID string, nowMs int64) spi.AutoSwitchDecision {
	return InspectPercentGuardAt(cfg, accs, projs, activeID, nowMs).Decision
}

// InspectPercentGuardAt 返回全平台通用百分比守卫的完整只读评估（决策 + 权威候选顺位 + 跳过原因），供执行器与 UI 视图共用。
func InspectPercentGuardAt(cfg spi.PercentAutoSwitchConfig, accs []spi.StoredAccount, projs []spi.AccountProjection, activeID string, nowMs int64) spi.AutoGuardInspection {
	threshold := cfg.Threshold
	if threshold <= 0 || threshold > 100 {
		threshold = 15
	}
	execMode := spi.NormalizeAutoSwitchExecutionMode(cfg.ExecutionMode, cfg.RestartOnAutoSwitch)
	insp := spi.AutoGuardInspection{
		Enabled:           cfg.AutoSwitchEnabled,
		ExecutionMode:     execMode,
		SelectionStrategy: spi.NormalizeAutoSwitchSelectionStrategy(cfg.SelectionStrategy),
		TriggerHint:       fmt.Sprintf("剩余额度 ≤ %d%%", threshold),
	}
	if len(accs) != len(projs) {
		return insp
	}

	activeIdx := -1
	for i := range accs {
		if accs[i].ID == activeID {
			activeIdx = i
			break
		}
	}

	activePart := ""
	activeAbnormal := false
	brokenReason := ""
	var activeRemainPtr *int
	if activeIdx >= 0 {
		cur := projs[activeIdx]
		activePart = strings.ToLower(strings.TrimSpace(spi.NonEmptyOr(cur.PartitionKey, accs[activeIdx].PartitionKey)))
		activeAbnormal, brokenReason = spi.IsActiveAccountBroken(accs[activeIdx], cur)
		activeRemainPtr = cur.RemainingPct
	}

	minCand := spi.ClampMinCandidateRemaining(cfg.MinCandidateRemaining)
	type candMeta struct {
		cand   spi.AutoGuardCandidate
		proj   spi.AccountProjection
		effPct *int
	}
	cands := make([]spi.AutoGuardCandidate, 0, len(accs))
	metaByID := make(map[string]candMeta, len(accs))

	for i := range accs {
		if i == activeIdx {
			continue
		}
		p := projs[i]
		title := spi.NonEmptyOr(p.Title, accs[i].Identity)
		if !p.CanSwitch || !p.EligibleForAuto || p.Health == "abnormal" {
			insp.Skipped = append(insp.Skipped, spi.AutoSwitchSkippedAccount{
				ID: accs[i].ID, Title: title, Reason: "abnormal",
				Detail: spi.NonEmptyOr(p.StatusWarning, "账号异常或需重新授权"),
			})
			continue
		}
		candPart := strings.ToLower(strings.TrimSpace(spi.NonEmptyOr(p.PartitionKey, accs[i].PartitionKey)))
		if activePart != "" && candPart != activePart {
			insp.Skipped = append(insp.Skipped, spi.AutoSwitchSkippedAccount{
				ID: accs[i].ID, Title: title, Reason: "wrong_partition", Detail: "所属分区与当前账号不一致",
			})
			continue
		}
		if !MatchPercentScope(accs[i], cfg) {
			insp.Skipped = append(insp.Skipped, spi.AutoSwitchSkippedAccount{
				ID: accs[i].ID, Title: title, Reason: "out_of_scope", Detail: "不在当前候选范围设置内",
			})
			continue
		}
		effScore := p.Score
		candResetAt := p.ResetAtMs
		var effPctPtr *int
		if !p.Unlimited {
			var effPct int
			if p.ResetAtMs > 0 && nowMs >= p.ResetAtMs {
				effPct = 100
				if effScore < 100 {
					effScore = 100
				}
				candResetAt = 0
			} else if p.RemainingPct == nil {
				insp.Skipped = append(insp.Skipped, spi.AutoSwitchSkippedAccount{
					ID: accs[i].ID, Title: title, Reason: "low_quota", Detail: "尚未获取有效余额",
				})
				continue
			} else {
				effPct = *p.RemainingPct
			}
			v := effPct
			effPctPtr = &v
			if effPct <= threshold {
				insp.Skipped = append(insp.Skipped, spi.AutoSwitchSkippedAccount{
					ID: accs[i].ID, Title: title, Reason: "low_quota",
					Detail: fmt.Sprintf("余量 %d%% ≤ 触发阈值 %d%%", effPct, threshold),
				})
				continue
			}
			if !activeAbnormal && activeRemainPtr != nil && effPct <= *activeRemainPtr {
				insp.Skipped = append(insp.Skipped, spi.AutoSwitchSkippedAccount{
					ID: accs[i].ID, Title: title, Reason: "low_quota",
					Detail: fmt.Sprintf("余量 %d%% 不高于当前账号 (%d%%)", effPct, *activeRemainPtr),
				})
				continue
			}
			if minCand > 0 && effPct < minCand {
				insp.Skipped = append(insp.Skipped, spi.AutoSwitchSkippedAccount{
					ID: accs[i].ID, Title: title, Reason: "low_quota",
					Detail: fmt.Sprintf("余量 %d%% < 最低起跳 %d%%", effPct, minCand),
				})
				continue
			}
		}
		cand := spi.AutoGuardCandidate{
			ID:          accs[i].ID,
			Score:       effScore,
			ResetAtMs:   candResetAt,
			ExpiresAtMs: p.ExpiresAtMs,
			Priority:    accs[i].Priority,
			Unlimited:   p.Unlimited,
			Expiring:    p.ExpiringSoon,
		}
		cands = append(cands, cand)
		metaByID[accs[i].ID] = candMeta{cand: cand, proj: p, effPct: effPctPtr}
	}

	ranked := spi.RankAutoGuardCandidates(cfg.SelectionStrategy, cands, nowMs)
	insp.RankedCandidates = make([]spi.AutoSwitchCandidateView, 0, len(ranked))
	for idx, cid := range ranked {
		m := metaByID[cid]
		metric := m.proj.PrimaryMetric
		if m.effPct != nil && m.proj.ResetAtMs > 0 && nowMs >= m.proj.ResetAtMs {
			metric = "100%"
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

	if !cfg.AutoSwitchEnabled || activeIdx < 0 || len(ranked) == 0 {
		return insp
	}

	cur := projs[activeIdx]
	reason := ""
	urgent := false
	if activeAbnormal {
		reason = brokenReason
		urgent = true
	} else {
		if cur.Unlimited || cur.RemainingPct == nil {
			return insp
		}
		if cur.ResetAtMs > 0 && nowMs >= cur.ResetAtMs {
			return insp
		}
		if *cur.RemainingPct > threshold {
			return insp
		}
		reason = fmt.Sprintf("剩余额度 %d%% ≤ 阈值 %d%%", *cur.RemainingPct, threshold)
		urgent = *cur.RemainingPct <= 0 && spi.EffectiveUrgentBypass(cfg.UrgentBypassCooldown)
	}

	insp.Decision = spi.AutoSwitchDecision{
		ShouldSwitch:         true,
		CandidateID:          ranked[0],
		CandidateIDs:         ranked,
		Reason:               reason,
		Restart:              execMode != spi.AutoSwitchExecHotSwap,
		ExecutionMode:        execMode,
		Urgent:               urgent,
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
