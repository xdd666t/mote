package aihub

import (
	"context"
	"time"

	"mote/backend/internal/core/contract"
	"mote/backend/internal/feature/aihub/tray"
)

type TrayBuildOptions = tray.TrayBuildOptions

var (
	BuildTrayContribution            = tray.BuildTrayContribution
	BuildTrayContributionWithOptions = tray.BuildTrayContributionWithOptions
	BuildTaskbarQuotaSnapshotFromHub = tray.BuildTaskbarQuotaSnapshotFromHub
)

var (
	_ contract.TrayContributor           = (*Runtime)(nil)
	_ contract.TraceAwareTrayContributor = (*Runtime)(nil)
)

func (r *Runtime) TrayRefreshTracePrefixes() []string {
	return r.traySvc.TrayRefreshTracePrefixes()
}

func (r *Runtime) TrayContribution() contract.TrayContribution {
	return r.traySvc.TrayContribution()
}

func (r *Runtime) HandleTrayAction(ctx context.Context, actionID string) (bool, error) {
	return r.traySvc.HandleTrayAction(ctx, actionID)
}

func (r *Runtime) BuildTaskbarQuotaSnapshot() contract.TaskbarAIQuotaSnapshot {
	return tray.BuildTaskbarQuotaSnapshotFromHub(r.Snapshot(), time.Now().UnixMilli())
}

// SwitchAccountFromTray 实现 tray.ActionHandler 回调端口。
func (r *Runtime) SwitchAccountFromTray(ctx context.Context, platform, accountID string) error {
	_, err := r.SwitchAccountWithOptions(ctx, SwitchAccountOptions{
		Platform:  platform,
		AccountID: accountID,
		Trigger:   "tray",
	})
	return err
}

// RefreshAllFromTray 实现 tray.ActionHandler 回调端口。
func (r *Runtime) RefreshAllFromTray(ctx context.Context, scope string) error {
	_, err := r.RefreshAll(ctx, scope, false)
	return err
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func clampQuotaInt(v int) int {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}
