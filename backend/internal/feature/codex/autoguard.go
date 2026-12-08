package codex

import (
	"context"
	"fmt"
	"strings"
	"time"

	"mote/backend/internal/ai/spi"
)

func (p *Plugin) EvaluateAutoGuard(ctx context.Context, accs []spi.StoredAccount, activeID string, nowMs int64) spi.AutoSwitchDecision {
	cfg := p.loadSettings(ctx).AutoSwitch
	if !cfg.AutoSwitchEnabled || len(accs) < 2 {
		return spi.AutoSwitchDecision{}
	}
	var cur *spi.StoredAccount
	for i := range accs {
		if accs[i].ID == activeID {
			cur = &accs[i]
			break
		}
	}
	if cur == nil {
		return spi.AutoSwitchDecision{}
	}
	if decodePayload(*cur).AuthMode == "apikey" {
		return spi.AutoSwitchDecision{}
	}
	qCur := decodeQuota(*cur)
	if qCur == nil {
		return spi.AutoSwitchDecision{}
	}
	hPct, wPct := effectiveCodexAuthoritativePcts(qCur, nowMs)
	reason := ""
	urgent := false
	if qCur.HourlyPresent && cfg.PrimaryThreshold > 0 && hPct <= cfg.PrimaryThreshold {
		reason = fmt.Sprintf("Codex 5h 余量 %d%% ≤ %d%%", hPct, cfg.PrimaryThreshold)
		urgent = hPct <= 0
	} else if qCur.WeeklyPresent && cfg.SecondaryThreshold > 0 && wPct <= cfg.SecondaryThreshold {
		reason = fmt.Sprintf("Codex 7d 余量 %d%% ≤ %d%%", wPct, cfg.SecondaryThreshold)
		urgent = wPct <= 0
	}
	if reason == "" {
		return spi.AutoSwitchDecision{}
	}

	minCand := spi.ClampMinCandidateRemaining(cfg.MinCandidateRemaining)
	cands := make([]spi.AutoGuardCandidate, 0, len(accs)-1)
	for _, a := range accs {
		if a.ID == activeID {
			continue
		}
		proj := p.ProjectAccount(a, nowMs)
		if !proj.EligibleForAuto {
			continue
		}
		if !matchCodexScope(a, cfg) {
			continue
		}
		qa := decodeQuota(a)
		if qa == nil {
			continue
		}
		chP, cwP := effectiveCodexAuthoritativePcts(qa, nowMs)
		if (qa.HourlyPresent && cfg.PrimaryThreshold > 0 && chP <= cfg.PrimaryThreshold) ||
			(qa.WeeklyPresent && cfg.SecondaryThreshold > 0 && cwP <= cfg.SecondaryThreshold) {
			continue
		}
		if minCand > 0 && ((qa.HourlyPresent && chP < minCand) || (qa.WeeklyPresent && cwP < minCand)) {
			continue
		}
		candScore := proj.Score
		switch {
		case qa.HourlyPresent && qa.WeeklyPresent:
			if rec := float64(chP)*0.65 + float64(cwP)*0.35; rec > candScore {
				candScore = rec
			}
		case qa.HourlyPresent:
			if float64(chP) > candScore {
				candScore = float64(chP)
			}
		case qa.WeeklyPresent:
			if float64(cwP) > candScore {
				candScore = float64(cwP)
			}
		}
		var activeResetAt int64
		if qa.HourlyPresent && qa.HourlyResetAt > nowMs {
			activeResetAt = qa.HourlyResetAt
		}
		cands = append(cands, spi.AutoGuardCandidate{
			ID:          a.ID,
			Score:       candScore,
			ResetAtMs:   activeResetAt,
			ExpiresAtMs: proj.ExpiresAtMs,
			Priority:    a.Priority,
			Expiring:    proj.ExpiringSoon,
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
		Reason:               reason,
		Restart:              cfg.RestartOnAutoSwitch,
		Urgent:               urgent && spi.EffectiveUrgentBypass(cfg.UrgentBypassCooldown),
		CooldownSec:          cfg.CooldownSeconds,
		FailQuarantineMin:    cfg.FailQuarantineMinutes,
		AutoResumeEnabled:    cfg.AutoResumeEnabled,
		AutoResumeMode:       spi.NormalizeTaskResumeMode(cfg.AutoResumeMode),
		AutoResumePrompt:     cfg.AutoResumePrompt,
		AutoResumeMaxRelays:  spi.ClampTaskResumeMaxRelays(cfg.AutoResumeMaxRelays),
		AutoResumeIncludeGit: spi.EffectiveTaskResumeIncludeGit(cfg.AutoResumeIncludeGit),
	}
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
