package aihub

import (
	"context"
	"strings"
)

func (tk refreshTarget) key() string {
	return tk.platform + ":" + tk.id
}

func (r *Runtime) refreshSingleTarget(ctx context.Context, tk refreshTarget, force, allowCLIFallback bool) error {
	switch tk.platform {
	case PlatformCodex:
		return r.refreshFlight.Do(ctx, tk.key(), func() error {
			return r.refreshCodexAccountWithMode(ctx, tk.id, force)
		})
	case PlatformAntigravity:
		return r.refreshFlight.Do(ctx, tk.key(), func() error {
			return r.refreshAntigravityAccountWithMode(ctx, tk.id, force, allowCLIFallback)
		})
	case PlatformWorkBuddy:
		return r.refreshFlight.Do(ctx, tk.key(), func() error {
			return r.refreshWorkBuddyAccount(ctx, tk.id)
		})
	default:
		err, _ := r.refreshNewPlatformTarget(ctx, tk.platform, tk.id)
		return err
	}
}

func (r *Runtime) collectRefreshTargetsLocked(scope string, force bool) []refreshTarget {
	planFilter := make(map[string]struct{}, len(r.state.Settings.CodexRefreshPlanFilter))
	for _, p := range r.state.Settings.CodexRefreshPlanFilter {
		if trimmed := strings.ToUpper(strings.TrimSpace(p)); trimmed != "" {
			planFilter[trimmed] = struct{}{}
		}
	}
	var targets []refreshTarget
	if scope == "all" || scope == PlatformCodex {
		for _, a := range r.state.CodexAccounts {
			if a.AuthMode == "apikey" {
				continue
			}
			if !force && len(planFilter) > 0 {
				pt := strings.ToUpper(strings.TrimSpace(a.PlanType))
				if _, ok := planFilter[pt]; !ok {
					continue
				}
			}
			targets = append(targets, refreshTarget{PlatformCodex, a.ID, nonEmptyOr(a.DisplayName, a.Email)})
		}
	}
	if scope == "all" || scope == PlatformAntigravity {
		for _, a := range r.state.AntigravityAccounts {
			if !a.PendingOAuth {
				targets = append(targets, refreshTarget{PlatformAntigravity, a.ID, nonEmptyOr(a.Email, a.DisplayName)})
			}
		}
	}
	if scope == "all" || scope == PlatformWorkBuddy {
		for _, a := range r.state.WorkBuddyAccounts {
			targets = append(targets, refreshTarget{PlatformWorkBuddy, a.ID, nonEmptyOr(a.Nickname, a.Email)})
		}
	}
	return r.appendNewPlatformRefreshTargetsLocked(scope, targets, false)
}

func partitionTargetsByVisibleOrder(allTargets []refreshTarget, visibleKeys []string) (visible, hidden []refreshTarget) {
	byKey := make(map[string]refreshTarget, len(allTargets))
	for _, t := range allTargets {
		byKey[t.key()] = t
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
		if _, ok := seenVisible[t.key()]; !ok {
			hidden = append(hidden, t)
		}
	}
	return visible, hidden
}

// RefreshAllWithOrder 按可选的前端可见顺序分段刷新配额：
// 当 visibleKeys != nil 时，先严格按序刷新当前筛选可见项，再按序刷新被筛选隐藏项，并通过双进度轨实时推送进度。
func (r *Runtime) RefreshAllWithOrder(ctx context.Context, scope string, force bool, visibleKeys *[]string) (HubSnapshot, error) {
	scope = strings.ToLower(strings.TrimSpace(scope))
	if scope == "" {
		scope = "all"
	}

	r.mu.RLock()
	targets := r.collectRefreshTargetsLocked(scope, force)
	r.mu.RUnlock()

	if len(targets) == 0 {
		return r.Snapshot(), nil
	}

	taskID := "ref_" + randomHex(4)
	var firstErr error
	if visibleKeys != nil {
		visible, hidden := partitionTargetsByVisibleOrder(targets, *visibleKeys)
		firstErr = r.runPhasedOrderedRefreshSync(ctx, "refresh_all", taskID, visible, hidden, force)
	} else {
		firstErr = r.runRefreshTargetsSync(ctx, "refresh_all", taskID, targets, force)
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, firstErr
}

func (r *Runtime) runPhasedOrderedRefreshSync(
	ctx context.Context,
	kind, taskID string,
	visibleTargets, hiddenTargets []refreshTarget,
	force bool,
) error {
	total := len(visibleTargets) + len(hiddenTargets)
	if total == 0 {
		return nil
	}

	visibleTrack := ProgressTrack{
		Key:    "visible",
		Label:  "当前筛选可见",
		Status: "pending",
		Total:  len(visibleTargets),
	}
	if len(visibleTargets) == 0 {
		visibleTrack.Status = "skipped"
	}
	hiddenTrack := ProgressTrack{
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
		r.broadcastProgress(ProgressEvent{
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
			Tracks:       []ProgressTrack{visibleTrack, hiddenTrack},
		})
	}

	runPhase := func(track *ProgressTrack, phaseTargets []refreshTarget, broadcastEvery int) bool {
		if len(phaseTargets) == 0 {
			return true
		}
		track.Status = "running"
		track.CurrentLabel = phaseTargets[0].label
		emit("running", track.Key, phaseTargets[0].key(), phaseTargets[0].label)

		for idx, tk := range phaseTargets {
			if ctx.Err() != nil {
				return false
			}
			if dispatched > 0 && !r.sleepWithJitter(ctx, 250, 600) {
				return false
			}
			dispatched++

			err := r.refreshSingleTarget(ctx, tk, force, kind != "import_refresh")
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
				r.broadcastSnapshot()
			}
			if idx+1 < len(phaseTargets) {
				next := phaseTargets[idx+1]
				track.CurrentLabel = next.label
				emit("running", track.Key, next.key(), next.label)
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
