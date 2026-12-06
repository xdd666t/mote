package automation

import (
	"context"
	"fmt"
	"mote/backend/internal/feature/aihub/model"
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

func (c *Coordinator) evalPercentPlatformGuard(
	ctx context.Context,
	platformID, displayName string,
	cfg model.PercentAutoSwitchConfig,
	activeID string,
	items []percentGuardCandidate,
) {
	if !cfg.AutoSwitchEnabled {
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

	if cfg.AutoSwitchEnabled && c.canTriggerAutoSwitch(platformID) {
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
			c.markAutoSwitch(platformID)
			restart := cfg.RestartOnAutoSwitch
			_, err := c.host.SwitchAccountWithOptions(ctx, model.SwitchAccountOptions{
				Platform:      platformID,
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

func (c *Coordinator) evalNewPlatformGuard(ctx context.Context, platformID string, snap model.HubSnapshot, activeID string) {
	switch platformID {
	case model.PlatformTrae:
		items := make([]percentGuardCandidate, 0, len(snap.TraeAccounts))
		for _, a := range snap.TraeAccounts {
			hasQ := a.Quota != nil && a.Quota.HasUsage
			rem := 0
			if hasQ {
				rem = a.Quota.RemainingPercent
			}
			items = append(items, percentGuardCandidate{
				ID: a.ID, Label: model.NonEmptyOr(a.Nickname, model.NonEmptyOr(a.Email, a.UserID)),
				GroupID: a.GroupID, Remaining: rem, HasQuota: hasQ,
				Eligible: !a.RequiresReauth && a.HasAccessToken, Partition: model.NormalizeTraeVariant(a.Variant),
			})
		}
		c.evalPercentPlatformGuard(ctx, model.PlatformTrae, "Trae", snap.Settings.AutoGuard.Trae, activeID, items)
	case model.PlatformQoder:
		items := make([]percentGuardCandidate, 0, len(snap.QoderAccounts))
		for _, a := range snap.QoderAccounts {
			hasQ := a.Quota != nil && a.Quota.HasUsage
			rem := 0
			if hasQ {
				rem = a.Quota.RemainingPercent
			}
			items = append(items, percentGuardCandidate{
				ID: a.ID, Label: model.NonEmptyOr(a.DisplayName, model.NonEmptyOr(a.Email, a.UserID)),
				GroupID: a.GroupID, Remaining: rem, HasQuota: hasQ,
				Eligible: !a.RequiresReauth && a.HasAccessToken, Partition: model.NormalizeQoderChannel(a.Channel),
			})
		}
		c.evalPercentPlatformGuard(ctx, model.PlatformQoder, "Qoder", snap.Settings.AutoGuard.Qoder, activeID, items)
	case model.PlatformKiro:
		items := make([]percentGuardCandidate, 0, len(snap.KiroAccounts))
		for _, a := range snap.KiroAccounts {
			hasQ := a.Quota != nil && a.Quota.HasCredits
			rem := 0
			if hasQ {
				rem = a.Quota.RemainingPercent
			}
			items = append(items, percentGuardCandidate{
				ID: a.ID, Label: model.NonEmptyOr(a.Email, a.UserID),
				GroupID: a.GroupID, Remaining: rem, HasQuota: hasQ,
				Eligible: !a.RequiresReauth && !a.IsBanned && (a.HasAccessToken || a.HasRefreshToken),
			})
		}
		c.evalPercentPlatformGuard(ctx, model.PlatformKiro, "Kiro", snap.Settings.AutoGuard.Kiro, activeID, items)
	case model.PlatformCursor:
		items := make([]percentGuardCandidate, 0, len(snap.CursorAccounts))
		for _, a := range snap.CursorAccounts {
			hasQ := a.Quota != nil && a.Quota.HasUsage
			rem := 0
			if hasQ {
				rem = a.Quota.RemainingPercent
			}
			items = append(items, percentGuardCandidate{
				ID: a.ID, Label: model.NonEmptyOr(a.Email, a.Name),
				GroupID: a.GroupID, Remaining: rem, HasQuota: hasQ,
				Eligible: !a.RequiresReauth && !a.IsBanned && a.HasAccessToken,
			})
		}
		c.evalPercentPlatformGuard(ctx, model.PlatformCursor, "Cursor", snap.Settings.AutoGuard.Cursor, activeID, items)
	}
}
