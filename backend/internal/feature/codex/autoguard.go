package codex

import (
	"context"
	"fmt"
	"strings"
	"time"

	"mote/backend/internal/ai/spi"
)

const codexCandidateHysteresisPct = 5

func codexCandidateHysteresisFloor(threshold int) int {
	if threshold <= 0 {
		return 0
	}
	if threshold >= 95 {
		return threshold + 1
	}
	f := threshold + codexCandidateHysteresisPct
	if f > 95 {
		return 95
	}
	return f
}

func (p *Plugin) EvaluateAutoGuard(ctx context.Context, accs []spi.StoredAccount, activeID string, nowMs int64) spi.AutoSwitchDecision {
	return p.InspectAutoGuard(ctx, accs, activeID, nowMs).Decision
}

// InspectAutoGuard 输出 Codex 自动切号的完整权威评估（决策 + 候选顺位 + 跳过原因）。
func (p *Plugin) InspectAutoGuard(ctx context.Context, accs []spi.StoredAccount, activeID string, nowMs int64) spi.AutoGuardInspection {
	cfg := p.loadSettings(ctx).AutoSwitch
	execMode := spi.NormalizeAutoSwitchExecutionMode(cfg.ExecutionMode)
	insp := spi.AutoGuardInspection{
		Enabled:           cfg.AutoSwitchEnabled,
		ExecutionMode:     execMode,
		SelectionStrategy: spi.NormalizeAutoSwitchSelectionStrategy(cfg.SelectionStrategy),
		TriggerHint:       fmt.Sprintf("5h ≤ %d%% · 7d ≤ %d%%", cfg.PrimaryThreshold, cfg.SecondaryThreshold),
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
				Detail: spi.NonEmptyOr(proj.StatusWarning, "账号异常、受限或需重新授权"),
			})
			continue
		}
		if !matchCodexScope(a, cfg) {
			insp.Skipped = append(insp.Skipped, spi.AutoSwitchSkippedAccount{
				ID: a.ID, Title: title, Reason: "out_of_scope", Detail: "不在指定候选池范围内",
			})
			continue
		}
		qa := decodeQuota(a)
		if qa == nil {
			insp.Skipped = append(insp.Skipped, spi.AutoSwitchSkippedAccount{
				ID: a.ID, Title: title, Reason: "low_quota", Detail: "尚未拉取配额数据",
			})
			continue
		}
		chP, cwP := effectiveCodexAuthoritativePcts(qa, nowMs)
		if qa.HourlyLive != nil && qa.HourlyLive.Projected && !qa.HourlyLive.AnchorFromReset && qa.HourlyPercentage < chP {
			chP = qa.HourlyPercentage
		}
		if qa.WeeklyLive != nil && qa.WeeklyLive.Projected && !qa.WeeklyLive.AnchorFromReset && qa.WeeklyPercentage < cwP {
			cwP = qa.WeeklyPercentage
		}
		if qa.HourlyPresent && cfg.PrimaryThreshold > 0 && chP <= cfg.PrimaryThreshold {
			insp.Skipped = append(insp.Skipped, spi.AutoSwitchSkippedAccount{
				ID: a.ID, Title: title, Reason: "low_quota",
				Detail: fmt.Sprintf("5h 余量 %d%% ≤ 触发阈值 %d%%", chP, cfg.PrimaryThreshold),
			})
			continue
		}
		if qa.WeeklyPresent && cfg.SecondaryThreshold > 0 && cwP <= cfg.SecondaryThreshold {
			insp.Skipped = append(insp.Skipped, spi.AutoSwitchSkippedAccount{
				ID: a.ID, Title: title, Reason: "low_quota",
				Detail: fmt.Sprintf("7d 余量 %d%% ≤ 触发阈值 %d%%", cwP, cfg.SecondaryThreshold),
			})
			continue
		}
		if minCand > 0 && ((qa.HourlyPresent && chP < minCand) || (qa.WeeklyPresent && cwP < minCand)) {
			insp.Skipped = append(insp.Skipped, spi.AutoSwitchSkippedAccount{
				ID: a.ID, Title: title, Reason: "low_quota",
				Detail: fmt.Sprintf("窗口余量低于最低起跳要求 %d%%", minCand),
			})
			continue
		}
		if hFloor := codexCandidateHysteresisFloor(cfg.PrimaryThreshold); qa.HourlyPresent && hFloor > 0 && chP < hFloor {
			insp.Skipped = append(insp.Skipped, spi.AutoSwitchSkippedAccount{
				ID: a.ID, Title: title, Reason: "low_quota",
				Detail: fmt.Sprintf("5h 余量 %d%% 接近触发阈值 %d%%（需 ≥ %d%% 防抖安全余量）", chP, cfg.PrimaryThreshold, hFloor),
			})
			continue
		}
		if wFloor := codexCandidateHysteresisFloor(cfg.SecondaryThreshold); qa.WeeklyPresent && wFloor > 0 && cwP < wFloor {
			insp.Skipped = append(insp.Skipped, spi.AutoSwitchSkippedAccount{
				ID: a.ID, Title: title, Reason: "low_quota",
				Detail: fmt.Sprintf("7d 余量 %d%% 接近触发阈值 %d%%（需 ≥ %d%% 防抖安全余量）", cwP, cfg.SecondaryThreshold, wFloor),
			})
			continue
		}
		candScore := proj.Score
		var effPct *int
		switch {
		case qa.HourlyPresent && qa.WeeklyPresent:
			if rec := float64(chP)*0.65 + float64(cwP)*0.35; rec > candScore {
				candScore = rec
			}
			v := min(chP, cwP)
			effPct = &v
		case qa.HourlyPresent:
			if float64(chP) > candScore {
				candScore = float64(chP)
			}
			v := chP
			effPct = &v
		case qa.WeeklyPresent:
			if float64(cwP) > candScore {
				candScore = float64(cwP)
			}
			v := cwP
			effPct = &v
		}
		var activeResetAt int64
		if qa.HourlyPresent && qa.HourlyResetAt > nowMs {
			activeResetAt = qa.HourlyResetAt
		}
		cand := spi.AutoGuardCandidate{
			ID:          a.ID,
			Score:       candScore,
			ResetAtMs:   activeResetAt,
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
	if decodePayload(*cur).AuthMode == "apikey" {
		return insp
	}

	reason := ""
	urgent := false
	activeAbnormal := false
	if broken, brokenMsg := spi.IsActiveAccountBroken(*cur, curProj); broken {
		reason = brokenMsg
		urgent = true
		activeAbnormal = true
	} else if qCur := decodeQuota(*cur); qCur != nil {
		hPct, wPct := effectiveCodexAuthoritativePcts(qCur, nowMs)
		if qCur.HourlyPresent && cfg.PrimaryThreshold > 0 && hPct <= cfg.PrimaryThreshold {
			reason = fmt.Sprintf("Codex 5h 余量 %d%% ≤ %d%%", hPct, cfg.PrimaryThreshold)
			urgent = hPct <= 0
		} else if qCur.WeeklyPresent && cfg.SecondaryThreshold > 0 && wPct <= cfg.SecondaryThreshold {
			reason = fmt.Sprintf("Codex 7d 余量 %d%% ≤ %d%%", wPct, cfg.SecondaryThreshold)
			urgent = wPct <= 0
		}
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

func effectiveCodexAuthoritativePcts(q *Quota, nowMs int64) (hPct, wPct int) {
	hPct = codexRemoteAnchorPct(q.HourlyPercentage, q.HourlyRemotePercentage, q.HourlyLive)
	if q.HourlyResetAt > 0 && nowMs >= q.HourlyResetAt && (q.HourlyLive == nil || !q.HourlyLive.AnchorFromReset) {
		hPct = 100
	}
	wPct = codexRemoteAnchorPct(q.WeeklyPercentage, q.WeeklyRemotePercentage, q.WeeklyLive)
	if q.WeeklyResetAt > 0 && nowMs >= q.WeeklyResetAt && (q.WeeklyLive == nil || !q.WeeklyLive.AnchorFromReset) {
		wPct = 100
	}
	return hPct, wPct
}

func parseCodexSubscriptionUntilMs(raw string) int64 {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UnixMilli()
		}
	}
	return 0
}

func matchCodexScope(acc spi.StoredAccount, cfg AutoSwitchConfig) bool {
	switch cfg.ScopeMode {
	case "group":
		return cfg.CandidateGroupID != "" && acc.GroupID == cfg.CandidateGroupID
	case "selected":
		for _, id := range cfg.CandidateAccountIDs {
			if id == acc.ID {
				return true
			}
		}
		return false
	default:
		return true
	}
}
