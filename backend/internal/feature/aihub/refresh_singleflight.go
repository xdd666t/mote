package aihub

import (
	"context"
	"strings"
	"sync"
	"time"
)

type refreshFlightCall struct {
	done chan struct{}
	err  error
}

// accountRefreshFlight 对同一 platform:accountID 的并发刷新做单飞去重，避免双击或定时任务重叠放大上游请求频率。
type accountRefreshFlight struct {
	mu    sync.Mutex
	calls map[string]*refreshFlightCall
}

func newAccountRefreshFlight() *accountRefreshFlight {
	return &accountRefreshFlight{
		calls: make(map[string]*refreshFlightCall),
	}
}

// Do 确保相同 key 同时仅执行一次 fn；后到的调用方等待结果（支持独立 ctx 取消）。
func (f *accountRefreshFlight) Do(ctx context.Context, key string, fn func() error) error {
	if f == nil {
		return fn()
	}
	normKey := strings.ToLower(strings.TrimSpace(key))
	f.mu.Lock()
	if existing, ok := f.calls[normKey]; ok {
		f.mu.Unlock()
		select {
		case <-existing.done:
			return existing.err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	call := &refreshFlightCall{done: make(chan struct{})}
	f.calls[normKey] = call
	f.mu.Unlock()

	defer func() {
		f.mu.Lock()
		delete(f.calls, normKey)
		f.mu.Unlock()
		close(call.done)
	}()

	call.err = fn()
	return call.err
}

// lockForPlatformSwitch 返回平台级全局切号互斥锁（固定加锁序：先平台切号锁，再单账号锁，杜绝同平台并发切号踩踏与死锁）。
func (r *Runtime) lockForPlatformSwitch(platformID string) *sync.Mutex {
	key := "switch:" + strings.ToLower(strings.TrimSpace(platformID))
	val, _ := r.platformSwitchLocks.LoadOrStore(key, &sync.Mutex{})
	return val.(*sync.Mutex)
}

// RefreshActiveOnForeground 在桌面窗口从后台切换回前台可见时，安全刷新当前生效账号（严格走 60s 冷却 + riskGuard 退避 + 单飞去重 + 非侵入模式）。
func (r *Runtime) RefreshActiveOnForeground(ctx context.Context, scope string) (HubSnapshot, int) {
	strat := r.currentRefreshStrategy()
	if !strat.ForegroundRefreshEnabled {
		return r.Snapshot(), 0
	}
	normScope := strings.ToLower(strings.TrimSpace(scope))
	if normScope == "" {
		normScope = "all"
	}
	snap := r.Snapshot()
	active := snap.ActiveAccountIDs
	if len(active) == 0 {
		return snap, 0
	}
	now := time.Now()
	refreshed := 0

	if isPlatformAutoRefreshEnabled(strat, PlatformCodex) && (normScope == "all" || normScope == PlatformCodex) && strings.TrimSpace(active[PlatformCodex]) != "" {
		cid := strings.TrimSpace(active[PlatformCodex])
		if acc, ok := r.findCodexAccount(cid); ok && !shouldSkipCodexBackgroundRefresh(acc) {
			if allowed, _ := r.riskGuard.canForegroundRefreshAccount(PlatformCodex, cid, now); allowed {
				r.riskGuard.markForegroundRefreshAttempt(PlatformCodex, cid, now)
				if err := r.refreshFlight.Do(ctx, PlatformCodex+":"+cid, func() error {
					return r.refreshCodexAccountWithMode(ctx, cid, false)
				}); err == nil {
					refreshed++
					r.evaluateAutoGuard(ctx, PlatformCodex)
				}
			}
		}
	}
	if isPlatformAutoRefreshEnabled(strat, PlatformAntigravity) && (normScope == "all" || normScope == PlatformAntigravity) && strings.TrimSpace(active[PlatformAntigravity]) != "" {
		aid := strings.TrimSpace(active[PlatformAntigravity])
		if acc, ok := r.findAntigravityAccount(aid); ok && !shouldSkipAntigravityBackgroundRefresh(acc) {
			if allowed, _ := r.riskGuard.canForegroundRefreshAccount(PlatformAntigravity, aid, now); allowed {
				r.riskGuard.markForegroundRefreshAttempt(PlatformAntigravity, aid, now)
				if err := r.refreshFlight.Do(ctx, PlatformAntigravity+":"+aid, func() error {
					return r.refreshAntigravityAccountWithMode(ctx, aid, false, false)
				}); err == nil {
					refreshed++
					r.evaluateAutoGuard(ctx, PlatformAntigravity)
				}
			}
		}
	}
	if isPlatformAutoRefreshEnabled(strat, PlatformWorkBuddy) && (normScope == "all" || normScope == PlatformWorkBuddy) && strings.TrimSpace(active[PlatformWorkBuddy]) != "" {
		wid := strings.TrimSpace(active[PlatformWorkBuddy])
		if acc, ok := r.findWorkBuddyAccount(wid); ok && !shouldSkipWorkBuddyBackgroundRefresh(acc) {
			if allowed, _ := r.riskGuard.canForegroundRefreshAccount(PlatformWorkBuddy, wid, now); allowed {
				r.riskGuard.markForegroundRefreshAttempt(PlatformWorkBuddy, wid, now)
				if err := r.refreshFlight.Do(ctx, PlatformWorkBuddy+":"+wid, func() error {
					return r.refreshWorkBuddyAccount(ctx, wid)
				}); err == nil {
					refreshed++
					r.evaluateAutoGuard(ctx, PlatformWorkBuddy)
				}
			}
		}
	}
	refreshed += r.refreshActiveNewPlatforms(ctx, normScope, active, now, true)

	nextSnap := r.Snapshot()
	if refreshed > 0 {
		r.broadcastSnapshotWith(nextSnap)
	}
	return nextSnap, refreshed
}
