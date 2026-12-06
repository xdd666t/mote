package aihub

import (
	"context"

	"mote/backend/internal/feature/aihub/automation"
	"mote/backend/internal/feature/aihub/model"
)

type liveQuotaLogRecord = automation.LiveQuotaLogRecord

var projectWindowQuota = automation.ProjectWindowQuota

func (r *Runtime) switchSnapshotsDir() string {
	return r.autoCoord.SwitchSnapshotsDir()
}

func (r *Runtime) refreshAllBackground(ctx context.Context) {
	r.autoCoord.RefreshAllBackground(ctx)
}

func (r *Runtime) refreshActiveAccountsOnly(ctx context.Context) {
	r.autoCoord.RefreshActiveAccountsOnly(ctx)
}

func (r *Runtime) evaluateAntigravitySmartRefreshOnce(ctx context.Context, nowMs int64, forceScan bool) (bool, string) {
	return r.autoCoord.EvaluateAGSmartRefreshNowForTest(ctx, nowMs, forceScan)
}

func (r *Runtime) evaluateCodexLiveMonitorOnce(ctx context.Context, nowMs int64, forceScan bool) (bool, string) {
	return r.autoCoord.EvaluateCodexLiveMonitorNowForTest(ctx, nowMs, forceScan)
}

func (r *Runtime) appendNewPlatformRefreshTargetsLocked(scope string, targets []model.RefreshTarget, bgOnly bool) []model.RefreshTarget {
	return r.autoCoord.AppendNewPlatformRefreshTargetsLocked(scope, targets, bgOnly)
}
