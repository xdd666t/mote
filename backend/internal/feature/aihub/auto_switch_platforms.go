package aihub

import (
	"context"
	"fmt"
)

type percentGuardCandidate struct {
	ID         string
	Label      string
	GroupID    string
	Remaining  int
	HasQuota   bool
	Eligible   bool
	Partition  string // Trae 同变体隔离 / Qoder 同渠道隔离
}

func (r *Runtime) evalPercentPlatformGuard(
	ctx context.Context,
	platformID, displayName string,
	cfg PercentAutoSwitchConfig,
	activeID string,
	items []percentGuardCandidate,
) {
	if !cfg.AlertEnabled && !cfg.AutoSwitchEnabled {
		return
	}
	var cur *percentGuardCandidate
	for i := range items {
		if items[i].ID == activeID {
			cur = &items[i]
			break
		}
	}
	if cur == nil || !cur.HasQuota || cfg.Threshold <= 0 || cur.Remaining > cfg.Threshold {
		return
	}
	reason := fmt.Sprintf("%s 余量 %d%% ≤ %d%%", displayName, cur.Remaining, cfg.Threshold)

	if cfg.AutoSwitchEnabled && r.canTriggerAutoSwitch(platformID) {
		var best *percentGuardCandidate
		bestScore := cur.Remaining
		for i := range items {
			c := &items[i]
			if c.ID == cur.ID || !c.Eligible || !c.HasQuota {
				continue
			}
			// 严禁跨区/跨变体自动切号
			if cur.Partition != "" && c.Partition != cur.Partition {
				continue
			}
			if !matchAutoSwitchScope(c.ID, c.GroupID, cfg.ScopeMode, cfg.CandidateGroupID, cfg.CandidateAccountIDs) {
				continue
			}
			if c.Remaining <= cfg.Threshold {
				continue
			}
			if c.Remaining > bestScore {
				bestScore = c.Remaining
				best = c
			}
		}
		if best != nil {
			r.markAutoSwitch(platformID)
			restart := cfg.RestartOnAutoSwitch
			_, err := r.SwitchAccountWithOptions(ctx, SwitchAccountOptions{
				Platform:      platformID,
				AccountID:     best.ID,
				RestartClient: &restart,
				Trigger:       "auto",
				AutoReason:    reason,
			})
			if err == nil {
				r.notifyDesktop(DesktopNotification{
					Title:    "Mote 已自动切换 " + displayName + " 账号",
					Body:     fmt.Sprintf("%s，已自动切至 %s（余量 %d%%）", reason, best.Label, best.Remaining),
					Platform: platformID,
				})
				return
			}
		}
	}

	if cfg.AlertEnabled && r.canTriggerAlert(platformID+":"+cur.ID) {
		r.markAlert(platformID + ":" + cur.ID)
		r.notifyDesktop(DesktopNotification{
			Title:    displayName + " 低额预警",
			Body:     fmt.Sprintf("当前账号 %s：%s", cur.Label, reason),
			Platform: platformID,
		})
	}
}

func (r *Runtime) evalNewPlatformGuard(ctx context.Context, platformID string, snap HubSnapshot, activeID string) {
	switch platformID {
	case PlatformTrae:
		items := make([]percentGuardCandidate, 0, len(snap.TraeAccounts))
		for _, a := range snap.TraeAccounts {
			hasQ := a.Quota != nil && a.Quota.HasUsage
			rem := 0
			if hasQ {
				rem = a.Quota.RemainingPercent
			}
			items = append(items, percentGuardCandidate{
				ID: a.ID, Label: nonEmptyOr(a.Nickname, nonEmptyOr(a.Email, a.UserID)),
				GroupID: a.GroupID, Remaining: rem, HasQuota: hasQ,
				Eligible: !a.RequiresReauth && a.HasAccessToken, Partition: normalizeTraeVariant(a.Variant),
			})
		}
		r.evalPercentPlatformGuard(ctx, PlatformTrae, "Trae", snap.Settings.AutoGuard.Trae, activeID, items)
	case PlatformQoder:
		items := make([]percentGuardCandidate, 0, len(snap.QoderAccounts))
		for _, a := range snap.QoderAccounts {
			hasQ := a.Quota != nil && a.Quota.HasUsage
			rem := 0
			if hasQ {
				rem = a.Quota.RemainingPercent
			}
			items = append(items, percentGuardCandidate{
				ID: a.ID, Label: nonEmptyOr(a.DisplayName, nonEmptyOr(a.Email, a.UserID)),
				GroupID: a.GroupID, Remaining: rem, HasQuota: hasQ,
				Eligible: !a.RequiresReauth && a.HasAccessToken, Partition: normalizeQoderChannel(a.Channel),
			})
		}
		r.evalPercentPlatformGuard(ctx, PlatformQoder, "Qoder", snap.Settings.AutoGuard.Qoder, activeID, items)
	case PlatformKiro:
		items := make([]percentGuardCandidate, 0, len(snap.KiroAccounts))
		for _, a := range snap.KiroAccounts {
			hasQ := a.Quota != nil && a.Quota.HasCredits
			rem := 0
			if hasQ {
				rem = a.Quota.RemainingPercent
			}
			items = append(items, percentGuardCandidate{
				ID: a.ID, Label: nonEmptyOr(a.Email, a.UserID),
				GroupID: a.GroupID, Remaining: rem, HasQuota: hasQ,
				Eligible: !a.RequiresReauth && !a.IsBanned && (a.HasAccessToken || a.HasRefreshToken),
			})
		}
		r.evalPercentPlatformGuard(ctx, PlatformKiro, "Kiro", snap.Settings.AutoGuard.Kiro, activeID, items)
	case PlatformCursor:
		items := make([]percentGuardCandidate, 0, len(snap.CursorAccounts))
		for _, a := range snap.CursorAccounts {
			hasQ := a.Quota != nil && a.Quota.HasUsage
			rem := 0
			if hasQ {
				rem = a.Quota.RemainingPercent
			}
			items = append(items, percentGuardCandidate{
				ID: a.ID, Label: nonEmptyOr(a.Email, a.Name),
				GroupID: a.GroupID, Remaining: rem, HasQuota: hasQ,
				Eligible: !a.RequiresReauth && !a.IsBanned && a.HasAccessToken,
			})
		}
		r.evalPercentPlatformGuard(ctx, PlatformCursor, "Cursor", snap.Settings.AutoGuard.Cursor, activeID, items)
	}
}
