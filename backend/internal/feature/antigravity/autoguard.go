package antigravity

import (
	"context"
	"fmt"
	"strings"

	"mote/backend/internal/ai/spi"
)

func resolveAGBucketGuardThreshold(b QuotaBucket, cfg AutoSwitchConfig) (threshold int, active bool) {
	gl := strings.ToLower(b.Group + " " + b.Key)
	isClaude := strings.Contains(gl, "claude") || strings.Contains(gl, "3p")
	isGemini := strings.Contains(gl, "gemini") || strings.Contains(gl, "carbon")
	if isClaude && !cfg.ClaudeEnabled {
		return 0, false
	}
	if isGemini && !cfg.GeminiEnabled {
		return 0, false
	}
	threshold = cfg.FiveHourThreshold
	if strings.EqualFold(b.Period, "weekly") && cfg.WeeklyThreshold > 0 {
		threshold = cfg.WeeklyThreshold
	}
	if isClaude && cfg.ClaudeThreshold > 0 {
		threshold = cfg.ClaudeThreshold
	} else if isGemini && cfg.GeminiThreshold > 0 {
		threshold = cfg.GeminiThreshold
	}
	return threshold, threshold > 0
}

func matchAGAuthoritativeLowReason(q *Quota, cfg AutoSwitchConfig, nowMs int64) string {
	reason, _ := matchAGAuthoritativeLowDetail(q, cfg, nowMs)
	return reason
}

func matchAGAuthoritativeLowDetail(q *Quota, cfg AutoSwitchConfig, nowMs int64) (reason string, exhausted bool) {
	effList := computeEffectiveAntigravityBuckets(q, nowMs, true)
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
	reason, urgent := matchAGAuthoritativeLowDetail(decodeQuota(*cur), cfg, nowMs)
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
		if cfg.ScopeMode == "group" && (cfg.CandidateGroupID == "" || a.GroupID != cfg.CandidateGroupID) {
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
				continue
			}
		}
		qa := decodeQuota(a)
		if qa == nil || len(qa.Buckets) == 0 {
			continue
		}
		if matchAGAuthoritativeLowReason(qa, cfg, nowMs) != "" {
			continue
		}
		effBuckets := computeEffectiveAntigravityBuckets(qa, nowMs, true)
		if minCand > 0 {
			belowMin := false
			for _, eb := range effBuckets {
				if _, monitored := resolveAGBucketGuardThreshold(eb.Bucket, cfg); monitored && eb.Percentage < minCand {
					belowMin = true
					break
				}
			}
			if belowMin {
				continue
			}
		}
		var earliest5hReset int64
		for _, eb := range effBuckets {
			if strings.EqualFold(eb.Bucket.Period, "5h") && eb.Bucket.ResetAt > nowMs {
				if earliest5hReset == 0 || eb.Bucket.ResetAt < earliest5hReset {
					earliest5hReset = eb.Bucket.ResetAt
				}
			}
		}
		cands = append(cands, spi.AutoGuardCandidate{
			ID:        a.ID,
			Score:     proj.Score,
			ResetAtMs: earliest5hReset,
			Priority:  a.Priority,
			Expiring:  proj.ExpiringSoon,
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
