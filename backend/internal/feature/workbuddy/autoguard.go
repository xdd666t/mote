package workbuddy

import (
	"context"
	"fmt"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
)

func (p *Plugin) EvaluateAutoGuard(ctx context.Context, accs []spi.StoredAccount, activeID string, nowMs int64) spi.AutoSwitchDecision {
	return p.InspectAutoGuard(ctx, accs, activeID, nowMs).Decision
}

// InspectAutoGuard 输出 WorkBuddy 自动切号的完整权威评估（严格隔离国内版/国际版分区 + 积分阈值 + 异常故障接管）。
func (p *Plugin) InspectAutoGuard(ctx context.Context, accs []spi.StoredAccount, activeID string, nowMs int64) spi.AutoGuardInspection {
	cfg := p.loadSettings(ctx).Alert
	execMode := spi.NormalizeAutoSwitchExecutionMode(cfg.ExecutionMode, cfg.RestartOnAutoSwitch)
	insp := spi.AutoGuardInspection{
		Enabled:           cfg.AutoSwitchEnabled,
		ExecutionMode:     execMode,
		SelectionStrategy: spi.NormalizeAutoSwitchSelectionStrategy(cfg.SelectionStrategy),
		TriggerHint:       fmt.Sprintf("剩余积分 ≤ %s", hostenv.FormatCompactCredits(cfg.CreditLeftThreshold)),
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

	curPart := ""
	var curLeft float64
	hasCurQuota := false
	activeAbnormal := false
	brokenReason := ""
	if cur != nil {
		curPart = decodePayload(*cur).Partition
		if broken, msg := spi.IsActiveAccountBroken(*cur, curProj); broken {
			activeAbnormal = true
			brokenReason = msg
		}
		if q := decodeQuota(*cur); q != nil {
			curLeft = q.TotalLeft
			hasCurQuota = !q.Unlimited
		}
	}

	minCand := spi.ClampMinCandidateRemaining(cfg.MinCandidateRemaining)
	type candMeta struct {
		cand spi.AutoGuardCandidate
		proj spi.AccountProjection
	}
	cands := make([]spi.AutoGuardCandidate, 0, len(accs))
	metaByID := make(map[string]candMeta, len(accs))

	for _, a := range accs {
		if a.ID == activeID {
			continue
		}
		proj := p.ProjectAccount(a, nowMs)
		title := spi.NonEmptyOr(proj.Title, a.Identity)
		if curPart != "" && decodePayload(a).Partition != curPart {
			insp.Skipped = append(insp.Skipped, spi.AutoSwitchSkippedAccount{
				ID: a.ID, Title: title, Reason: "wrong_partition", Detail: "渠道分区与当前活跃账号不同",
			})
			continue
		}
		if !proj.EligibleForAuto {
			insp.Skipped = append(insp.Skipped, spi.AutoSwitchSkippedAccount{
				ID: a.ID, Title: title, Reason: "abnormal",
				Detail: spi.NonEmptyOr(proj.StatusWarning, "账号异常或需重新登录"),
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
			found := false
			for _, id := range cfg.CandidateAccountIDs {
				if id == a.ID {
					found = true
					break
				}
			}
			if !found {
				insp.Skipped = append(insp.Skipped, spi.AutoSwitchSkippedAccount{
					ID: a.ID, Title: title, Reason: "out_of_scope", Detail: "未入选指定账号池",
				})
				continue
			}
		}
		cq := decodeQuota(a)
		if cq == nil {
			insp.Skipped = append(insp.Skipped, spi.AutoSwitchSkippedAccount{
				ID: a.ID, Title: title, Reason: "low_quota", Detail: "尚未拉取积分数据",
			})
			continue
		}
		candLeft := cq.TotalLeft
		if cq.Unlimited {
			candLeft = 1e9
		}
		if candLeft <= cfg.CreditLeftThreshold || (!activeAbnormal && hasCurQuota && candLeft <= curLeft) {
			insp.Skipped = append(insp.Skipped, spi.AutoSwitchSkippedAccount{
				ID: a.ID, Title: title, Reason: "low_quota",
				Detail: fmt.Sprintf("剩余积分 %s 未高于触发阈值", hostenv.FormatCompactCredits(cq.TotalLeft)),
			})
			continue
		}
		if minCand > 0 && !cq.Unlimited && proj.RemainingPct != nil && *proj.RemainingPct < minCand {
			insp.Skipped = append(insp.Skipped, spi.AutoSwitchSkippedAccount{
				ID: a.ID, Title: title, Reason: "low_quota",
				Detail: fmt.Sprintf("剩余占比 %d%% < 最低起跳 %d%%", *proj.RemainingPct, minCand),
			})
			continue
		}
		cand := spi.AutoGuardCandidate{
			ID:          a.ID,
			Score:       candLeft,
			ExpiresAtMs: cq.NextExpiryAt,
			Priority:    a.Priority,
			Unlimited:   cq.Unlimited,
			Expiring:    cq.Expiring24h > 0,
		}
		cands = append(cands, cand)
		metaByID[a.ID] = candMeta{cand: cand, proj: proj}
	}

	ranked := spi.RankAutoGuardCandidates(cfg.SelectionStrategy, cands, nowMs)
	insp.RankedCandidates = make([]spi.AutoSwitchCandidateView, 0, len(ranked))
	for idx, cid := range ranked {
		m := metaByID[cid]
		insp.RankedCandidates = append(insp.RankedCandidates, spi.AutoSwitchCandidateView{
			ID:            cid,
			Title:         spi.NonEmptyOr(m.proj.Title, cid),
			Subtitle:      m.proj.Subtitle,
			PlanLabel:     m.proj.PlanLabel,
			PrimaryMetric: m.proj.PrimaryMetric,
			EffectivePct:  m.proj.RemainingPct,
			ReasonTag:     spi.FormatAutoGuardCandidateReason(cfg.SelectionStrategy, idx, m.cand, m.proj.PrimaryMetric, nowMs),
		})
	}

	if !cfg.AutoSwitchEnabled || cur == nil || len(ranked) == 0 {
		return insp
	}

	reason := ""
	urgent := false
	if activeAbnormal {
		reason = brokenReason
		urgent = true
	} else if q := decodeQuota(*cur); q != nil && !q.Unlimited && q.TotalLeft <= cfg.CreditLeftThreshold {
		reason = fmt.Sprintf("WorkBuddy 剩余积分 %.0f ≤ 阈值 %.0f", q.TotalLeft, cfg.CreditLeftThreshold)
		urgent = q.TotalLeft <= 0 && spi.EffectiveUrgentBypass(cfg.UrgentBypassCooldown)
	}
	if reason == "" {
		return insp
	}

	insp.Decision = spi.AutoSwitchDecision{
		ShouldSwitch:      true,
		CandidateID:       ranked[0],
		CandidateIDs:      ranked,
		Reason:            reason,
		Restart:           execMode != spi.AutoSwitchExecHotSwap,
		ExecutionMode:     execMode,
		Urgent:            urgent,
		ActiveAbnormal:    activeAbnormal,
		CooldownSec:       cfg.CooldownSeconds,
		FailQuarantineMin: cfg.FailQuarantineMinutes,
	}
	return insp
}
