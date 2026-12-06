package automation

import (
	"context"
	"strings"
	"mote/backend/internal/feature/aihub/model"
)

func (c *Coordinator) refreshSingleTarget(ctx context.Context, tk model.RefreshTarget, force, allowCLIFallback bool) error {
	switch tk.Platform {
	case model.PlatformCodex:
		return c.env.RefreshFlight.Do(ctx, tk.Key(), func() error {
			return c.host.RefreshCodexAccountWithMode(ctx, tk.ID, force)
		})
	case model.PlatformAntigravity:
		return c.env.RefreshFlight.Do(ctx, tk.Key(), func() error {
			return c.host.RefreshAntigravityAccountWithMode(ctx, tk.ID, force, allowCLIFallback)
		})
	case model.PlatformWorkBuddy:
		return c.env.RefreshFlight.Do(ctx, tk.Key(), func() error {
			return c.host.RefreshWorkBuddyAccount(ctx, tk.ID)
		})
	default:
		err, _ := c.refreshNewPlatformTarget(ctx, tk.Platform, tk.ID)
		return err
	}
}

func (c *Coordinator) collectRefreshTargetsLocked(scope string, force bool) []model.RefreshTarget {
	planFilter := make(map[string]struct{}, len(c.repo.StateLocked().Settings.CodexRefreshPlanFilter))
	for _, p := range c.repo.StateLocked().Settings.CodexRefreshPlanFilter {
		if trimmed := strings.ToUpper(strings.TrimSpace(p)); trimmed != "" {
			planFilter[trimmed] = struct{}{}
		}
	}
	var targets []model.RefreshTarget
	if scope == "all" || scope == model.PlatformCodex {
		for _, a := range c.repo.StateLocked().CodexAccounts {
			if a.AuthMode == "apikey" {
				continue
			}
			if !force && len(planFilter) > 0 {
				pt := strings.ToUpper(strings.TrimSpace(a.PlanType))
				if _, ok := planFilter[pt]; !ok {
					continue
				}
			}
			targets = append(targets, model.RefreshTarget{model.PlatformCodex, a.ID, model.NonEmptyOr(a.DisplayName, a.Email)})
		}
	}
	if scope == "all" || scope == model.PlatformAntigravity {
		for _, a := range c.repo.StateLocked().AntigravityAccounts {
			if !a.PendingOAuth {
				targets = append(targets, model.RefreshTarget{model.PlatformAntigravity, a.ID, model.NonEmptyOr(a.Email, a.DisplayName)})
			}
		}
	}
	if scope == "all" || scope == model.PlatformWorkBuddy {
		for _, a := range c.repo.StateLocked().WorkBuddyAccounts {
			targets = append(targets, model.RefreshTarget{model.PlatformWorkBuddy, a.ID, model.NonEmptyOr(a.Nickname, a.Email)})
		}
	}
	return c.appendNewPlatformRefreshTargetsLocked(scope, targets, false)
}

func partitionTargetsByVisibleOrder(allTargets []model.RefreshTarget, visibleKeys []string) (visible, hidden []model.RefreshTarget) {
	byKey := make(map[string]model.RefreshTarget, len(allTargets))
	for _, t := range allTargets {
		byKey[t.Key()] = t
	}
	seenVisible := make(map[string]struct{}, len(visibleKeys))
	for _, rawKey := range visibleKeys {
		k := strings.TrimSpace(rawKey)
		if k == "" {
			continue
		}
		if _, dup := seenVisible[k]; dup {
			continue
		}
		if t, ok := byKey[k]; ok {
			seenVisible[k] = struct{}{}
			visible = append(visible, t)
		}
	}
	for _, t := range allTargets {
		if _, ok := seenVisible[t.Key()]; !ok {
			hidden = append(hidden, t)
		}
	}
	return visible, hidden
}

// RefreshAllWithOrder 按可选的前端可见顺序分段刷新配额：
// 当 visibleKeys != nil 时，先严格按序刷新当前筛选可见项，再按序刷新被筛选隐藏项，并通过双进度轨实时推送进度。
func (c *Coordinator) RefreshAllWithOrder(ctx context.Context, scope string, force bool, visibleKeys *[]string) (model.HubSnapshot, error) {
	scope = strings.ToLower(strings.TrimSpace(scope))
	if scope == "" {
		scope = "all"
	}

	c.repo.RLock()
	targets := c.collectRefreshTargetsLocked(scope, force)
	c.repo.RUnlock()

	if len(targets) == 0 {
		return c.host.Snapshot(), nil
	}

	taskID := "ref_" + model.RandomHex(4)
	var firstErr error
	if visibleKeys != nil {
		visible, hidden := partitionTargetsByVisibleOrder(targets, *visibleKeys)
		firstErr = c.runPhasedOrderedRefreshSync(ctx, "refresh_all", taskID, visible, hidden, force)
	} else {
		firstErr = c.runRefreshTargetsSync(ctx, "refresh_all", taskID, targets, force)
	}
	snap := c.host.Snapshot()
	c.host.BroadcastSnapshotWith(snap)
	return snap, firstErr
}

func (c *Coordinator) runPhasedOrderedRefreshSync(
	ctx context.Context,
	kind, taskID string,
	visibleTargets, hiddenTargets []model.RefreshTarget,
	force bool,
) error {
	total := len(visibleTargets) + len(hiddenTargets)
	if total == 0 {
		return nil
	}

	visibleTrack := model.ProgressTrack{
		Key:    "visible",
		Label:  "当前筛选可见",
		Status: "pending",
		Total:  len(visibleTargets),
	}
	if len(visibleTargets) == 0 {
		visibleTrack.Status = "skipped"
	}
	hiddenTrack := model.ProgressTrack{
		Key:    "hidden",
		Label:  "已筛选隐藏",
		Status: "pending",
		Total:  len(hiddenTargets),
	}
	if len(hiddenTargets) == 0 {
		hiddenTrack.Status = "skipped"
	}

	var firstErr error
	completed, succeeded, failed := 0, 0, 0
	dispatched := 0

	emit := func(status, activeTrack, currentKey, currentLabel string) {
		c.host.BroadcastProgress(model.ProgressEvent{
			TaskID:       taskID,
			Kind:         kind,
			Status:       status,
			Completed:    completed,
			Total:        total,
			Succeeded:    succeeded,
			Failed:       failed,
			CurrentKey:   currentKey,
			CurrentLabel: currentLabel,
			ActiveTrack:  activeTrack,
			Tracks:       []model.ProgressTrack{visibleTrack, hiddenTrack},
		})
	}

	runPhase := func(track *model.ProgressTrack, phaseTargets []model.RefreshTarget, broadcastEvery int) bool {
		if len(phaseTargets) == 0 {
			return true
		}
		track.Status = "running"
		track.CurrentLabel = phaseTargets[0].Label
		emit("running", track.Key, phaseTargets[0].Key(), phaseTargets[0].Label)

		for idx, tk := range phaseTargets {
			if ctx.Err() != nil {
				return false
			}
			if dispatched > 0 && !c.sleepWithJitter(ctx, 250, 600) {
				return false
			}
			dispatched++

			err := c.refreshSingleTarget(ctx, tk, force, kind != "import_refresh")
			if err != nil {
				failed++
				track.Failed++
				if firstErr == nil {
					firstErr = err
				}
			} else {
				succeeded++
				track.Succeeded++
			}
			completed++
			track.Completed++

			if broadcastEvery <= 1 || (idx+1)%broadcastEvery == 0 || idx+1 == len(phaseTargets) {
				c.host.BroadcastLatestSnapshot()
			}
			if idx+1 < len(phaseTargets) {
				next := phaseTargets[idx+1]
				track.CurrentLabel = next.Label
				emit("running", track.Key, next.Key(), next.Label)
			} else {
				track.CurrentLabel = ""
			}
		}
		track.Status = "completed"
		track.CurrentLabel = ""
		return true
	}

	// 先严格按序刷新当前筛选可见项（每完成 1 个即刻刷新前端卡片）
	if !runPhase(&visibleTrack, visibleTargets, 1) {
		emit("failed", "", "", "")
		return firstErr
	}
	// 可见项全部完成后，若有被筛选隐藏项则立即切换第二进度轨继续按序刷新
	if len(hiddenTargets) > 0 {
		if !runPhase(&hiddenTrack, hiddenTargets, 2) {
			emit("failed", "", "", "")
			return firstErr
		}
	}

	emit("completed", "", "", "")
	return firstErr
}
