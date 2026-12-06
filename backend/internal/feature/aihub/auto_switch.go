package aihub

import (
	"context"
	"fmt"
	"strings"
	"time"
)

const (
	autoSwitchCooldownSec = 3 * 60
)

// evaluateAutoGuard 在活跃账号刷新后检查自动切号策略（带冷却与防乒乓保护，严格只采信远端权威配额）。
func (r *Runtime) evaluateAutoGuard(ctx context.Context, platformID string) {
	snap := r.snapshotAuthoritative()
	guard := snap.Settings.AutoGuard
	activeID := strings.TrimSpace(snap.ActiveAccountIDs[platformID])
	if activeID == "" {
		return
	}

	switch platformID {
	case PlatformCodex:
		r.evalCodexGuard(ctx, guard.Codex, activeID, snap.CodexAccounts)
	case PlatformAntigravity:
		r.evalAntigravityGuard(ctx, guard.Antigravity, activeID, snap.AntigravityAccounts)
	case PlatformTrae, PlatformQoder, PlatformKiro, PlatformCursor:
		r.evalNewPlatformGuard(ctx, platformID, snap, activeID)
	}
}

func (r *Runtime) evalCodexGuard(ctx context.Context, cfg CodexAutoSwitchConfig, activeID string, list []CodexAccountRecord) {
	if !cfg.AutoSwitchEnabled {
		return
	}
	var cur *CodexAccountRecord
	for i := range list {
		if list[i].ID == activeID {
			cur = &list[i]
			break
		}
	}
	if cur == nil || cur.AuthMode == "apikey" || cur.Quota == nil {
		return
	}
	reason := ""
	hourlyPct := cur.Quota.HourlyPercentage
	if cur.Quota.HourlyLive != nil && cur.Quota.HourlyLive.Projected {
		hourlyPct = cur.Quota.HourlyLive.AnchorPercentage
	}
	weeklyPct := cur.Quota.WeeklyPercentage
	if cur.Quota.WeeklyLive != nil && cur.Quota.WeeklyLive.Projected {
		weeklyPct = cur.Quota.WeeklyLive.AnchorPercentage
	}
	if cur.Quota.HourlyPresent && cfg.PrimaryThreshold > 0 && hourlyPct <= cfg.PrimaryThreshold {
		reason = fmt.Sprintf("Codex 5h 余量 %d%% ≤ %d%%", hourlyPct, cfg.PrimaryThreshold)
	} else if cur.Quota.WeeklyPresent && cfg.SecondaryThreshold > 0 && weeklyPct <= cfg.SecondaryThreshold {
		reason = fmt.Sprintf("Codex 7d 余量 %d%% ≤ %d%%", weeklyPct, cfg.SecondaryThreshold)
	}
	if reason == "" {
		return
	}

	if cfg.AutoSwitchEnabled && r.canTriggerAutoSwitch(PlatformCodex) {
		best := pickBestCodexCandidate(list, cur, cfg)
		if best != nil {
			r.markAutoSwitch(PlatformCodex)
			restart := cfg.RestartOnAutoSwitch
			_, err := r.SwitchAccountWithOptions(ctx, SwitchAccountOptions{
				Platform:      PlatformCodex,
				AccountID:     best.ID,
				RestartClient: &restart,
				Trigger:       "auto",
				AutoReason:    reason,
			})
			if err == nil {
				return
			}
		}
	}
}

func pickBestCodexCandidate(list []CodexAccountRecord, cur *CodexAccountRecord, cfg CodexAutoSwitchConfig) *CodexAccountRecord {
	curScore := codexScore(cur)
	var best *CodexAccountRecord
	bestScore := curScore
	for i := range list {
		c := &list[i]
		if c.ID == cur.ID || c.AuthMode == "apikey" || c.Disabled || c.RequiresReauth || c.DeviceRestricted || c.Quota == nil {
			continue
		}
		if !matchAutoSwitchScope(c.ID, c.GroupID, cfg.ScopeMode, cfg.CandidateGroupID, cfg.CandidateAccountIDs) {
			continue
		}
		if c.Quota.HourlyPresent && cfg.PrimaryThreshold > 0 && c.Quota.HourlyPercentage <= cfg.PrimaryThreshold {
			continue
		}
		if c.Quota.WeeklyPresent && cfg.SecondaryThreshold > 0 && c.Quota.WeeklyPercentage <= cfg.SecondaryThreshold {
			continue
		}
		sc := codexScore(c)
		if sc > bestScore {
			bestScore = sc
			best = c
		}
	}
	return best
}

func codexScore(a *CodexAccountRecord) int {
	if a == nil || a.Quota == nil {
		return -1
	}
	sum, cnt := 0, 0
	if a.Quota.HourlyPresent {
		sum += a.Quota.HourlyPercentage
		cnt++
	}
	if a.Quota.WeeklyPresent {
		sum += a.Quota.WeeklyPercentage
		cnt++
	}
	if cnt == 0 {
		return -1
	}
	return sum / cnt
}

func (r *Runtime) evalAntigravityGuard(ctx context.Context, cfg AntigravityAutoSwitchConfig, activeID string, list []AntigravityAccountRecord) {
	if !cfg.AutoSwitchEnabled {
		return
	}
	var cur *AntigravityAccountRecord
	for i := range list {
		if list[i].ID == activeID {
			cur = &list[i]
			break
		}
	}
	if cur == nil || cur.Quota == nil || len(cur.Quota.Buckets) == 0 {
		return
	}
	reason := matchAGLowReason(cur.Quota, cfg)
	if reason == "" {
		return
	}

	if cfg.AutoSwitchEnabled && r.canTriggerAutoSwitch(PlatformAntigravity) {
		best := pickBestAGCandidate(list, cur, cfg)
		if best != nil {
			r.markAutoSwitch(PlatformAntigravity)
			restart := cfg.RestartOnAutoSwitch
			_, err := r.SwitchAccountWithOptions(ctx, SwitchAccountOptions{
				Platform:      PlatformAntigravity,
				AccountID:     best.ID,
				RestartClient: &restart,
				Trigger:       "auto",
				AutoReason:    reason,
			})
			if err == nil {
				return
			}
		}
	}
}

func matchAGLowReason(q *AntigravityQuota, cfg AntigravityAutoSwitchConfig) string {
	for _, b := range q.Buckets {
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
		pct := b.Percentage
		if b.Live != nil && b.Live.Projected {
			pct = b.Live.AnchorPercentage
		}
		if threshold > 0 && pct <= threshold {
			return fmt.Sprintf("%s 余量 %d%% ≤ %d%%", b.Label, pct, threshold)
		}
	}
	return ""
}

func pickBestAGCandidate(list []AntigravityAccountRecord, cur *AntigravityAccountRecord, cfg AntigravityAutoSwitchConfig) *AntigravityAccountRecord {
	curScore := agScore(cur, cfg)
	var best *AntigravityAccountRecord
	bestScore := curScore
	for i := range list {
		c := &list[i]
		if c.ID == cur.ID || c.Disabled || c.RequiresReauth || c.PendingOAuth || c.Quota == nil || c.Quota.IsForbidden {
			continue
		}
		if !matchAutoSwitchScope(c.ID, c.GroupID, cfg.ScopeMode, cfg.CandidateGroupID, cfg.CandidateAccountIDs) {
			continue
		}
		if matchAGLowReason(c.Quota, cfg) != "" {
			continue
		}
		sc := agScore(c, cfg)
		if sc > bestScore {
			bestScore = sc
			best = c
		}
	}
	return best
}

func agScore(a *AntigravityAccountRecord, cfg AntigravityAutoSwitchConfig) int {
	if a == nil || a.Quota == nil || len(a.Quota.Buckets) == 0 {
		return -1
	}
	sum, cnt := 0, 0
	for _, b := range a.Quota.Buckets {
		grp := strings.ToLower(b.Group)
		if (grp == "claude" || grp == "3p") && !cfg.ClaudeEnabled {
			continue
		}
		if (grp == "gemini" || grp == "carbon") && !cfg.GeminiEnabled {
			continue
		}
		sum += b.Percentage
		cnt++
	}
	if cnt == 0 {
		return -1
	}
	return sum / cnt
}

func matchAutoSwitchScope(accountID, groupID, scopeMode, candGroup string, candIDs []string) bool {
	switch strings.ToLower(strings.TrimSpace(scopeMode)) {
	case "group":
		return candGroup != "" && groupID == candGroup
	case "selected":
		for _, id := range candIDs {
			if id == accountID {
				return true
			}
		}
		return false
	default:
		return true
	}
}

func (r *Runtime) canTriggerAutoSwitch(platformID string) bool {
	r.autoGuardMu.Lock()
	defer r.autoGuardMu.Unlock()
	last := r.autoSwitchLast[platformID]
	return time.Now().Unix()-last >= autoSwitchCooldownSec
}

func (r *Runtime) markAutoSwitch(platformID string) {
	r.autoGuardMu.Lock()
	r.autoSwitchLast[platformID] = time.Now().Unix()
	r.autoGuardMu.Unlock()
}
