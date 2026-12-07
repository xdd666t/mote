package runtime

import (
	"context"
	"strings"
	"time"
)

// ScheduleSilentUsageRecovery 防抖调度后台静默本地用量扫描与额度校准，避免弹出前景确认窗打扰用户。
func (r *Runtime) ScheduleSilentUsageRecovery(scope string, delay time.Duration) {
	if r == nil || r.Usage == nil {
		return
	}
	sc := strings.ToLower(strings.TrimSpace(scope))
	if sc == "" {
		sc = "all"
	}
	if sc != "all" && r.Usage.IsPlatformBootstrapped(sc) {
		return
	}
	r.bgMu.Lock()
	active := r.bgStarted && !r.bgClosed
	r.bgMu.Unlock()
	if !active {
		return
	}
	if delay <= 0 {
		delay = 100 * time.Millisecond
	}
	r.silentRecoveryMu.Lock()
	if r.silentRecoveryScope == "" || r.silentRecoveryScope == sc {
		r.silentRecoveryScope = sc
	} else {
		r.silentRecoveryScope = "all"
	}
	if r.silentRecoveryTimer != nil {
		r.silentRecoveryTimer.Reset(delay)
		r.silentRecoveryMu.Unlock()
		return
	}
	r.silentRecoveryTimer = time.AfterFunc(delay, func() {
		r.silentRecoveryMu.Lock()
		targetScope := r.silentRecoveryScope
		r.silentRecoveryScope = ""
		r.silentRecoveryTimer = nil
		r.silentRecoveryMu.Unlock()
		r.spawnBg(func(ctx context.Context) {
			if ctx.Err() != nil {
				return
			}
			r.Usage.RunSilentBootstrapIfNeeded(ctx, targetScope)
		})
	})
	r.silentRecoveryMu.Unlock()
}

func (r *Runtime) stopSilentUsageRecoveryTimer() {
	r.silentRecoveryMu.Lock()
	if r.silentRecoveryTimer != nil {
		r.silentRecoveryTimer.Stop()
		r.silentRecoveryTimer = nil
	}
	r.silentRecoveryScope = ""
	r.silentRecoveryMu.Unlock()
}
