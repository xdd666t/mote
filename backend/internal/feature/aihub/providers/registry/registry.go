package registry

import (
	"context"
	"strings"
	"time"

	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
	"mote/backend/internal/feature/aihub/providers/antigravity"
	"mote/backend/internal/feature/aihub/providers/codex"
	"mote/backend/internal/feature/aihub/providers/cursor"
	"mote/backend/internal/feature/aihub/providers/kiro"
	"mote/backend/internal/feature/aihub/providers/qoder"
	"mote/backend/internal/feature/aihub/providers/trae"
	"mote/backend/internal/feature/aihub/providers/workbuddy"
)

// Registry 统一注册并编排全部 7 个自治平台驱动（Codex / Antigravity / WorkBuddy / Trae / Qoder / Kiro / Cursor），
// 成为唯一允许横向聚合全部 providers/<id> 子包的装配点。
type Registry struct {
	Codex       *codex.Driver
	Antigravity *antigravity.Driver
	WorkBuddy   *workbuddy.Driver
	Trae        *trae.Driver
	Qoder       *qoder.Driver
	Kiro        *kiro.Driver
	Cursor      *cursor.Driver

	ordered []providers.PlatformDriver
	byID    map[string]providers.PlatformDriver
}

func New(deps providers.Deps) *Registry {
	reg := &Registry{
		Codex:       codex.NewDriver(deps),
		Antigravity: antigravity.NewDriver(deps),
		WorkBuddy:   workbuddy.NewDriver(deps),
		Trae:        trae.NewDriver(deps),
		Qoder:       qoder.NewDriver(deps),
		Kiro:        kiro.NewDriver(deps),
		Cursor:      cursor.NewDriver(deps),
		byID:        make(map[string]providers.PlatformDriver, 7),
	}
	reg.ordered = []providers.PlatformDriver{
		reg.Codex,
		reg.Antigravity,
		reg.WorkBuddy,
		reg.Trae,
		reg.Qoder,
		reg.Kiro,
		reg.Cursor,
	}
	for _, drv := range reg.ordered {
		reg.byID[drv.ID()] = drv
	}
	return reg
}

func (r *Registry) All() []providers.PlatformDriver {
	return append([]providers.PlatformDriver(nil), r.ordered...)
}

func (r *Registry) For(platformID string) (providers.PlatformDriver, bool) {
	drv, ok := r.byID[strings.ToLower(strings.TrimSpace(platformID))]
	return drv, ok
}

func (r *Registry) CheckinDrivers() []providers.CheckinDriver {
	var out []providers.CheckinDriver
	for _, drv := range r.ordered {
		if cd, ok := drv.(providers.CheckinDriver); ok {
			out = append(out, cd)
		}
	}
	return out
}

func (r *Registry) ClearAllPendingOAuth() {
	r.Codex.ClearPendingOAuth()
	r.Antigravity.ClearPendingOAuth()
	r.Trae.ClearPendingOAuth()
	r.Qoder.ClearPendingOAuth()
	r.Kiro.ClearPendingOAuth()
	r.Cursor.ClearPendingOAuth()
}

// StartAutoCheckinLoop 统一调度全部支持每日签到的平台（WorkBuddy / Trae / Qoder），
// 避免单个平台包反向调用其他平台签到逻辑。
func (r *Registry) StartAutoCheckinLoop(ctx context.Context, wg interface{ Add(int); Done() }, wake <-chan struct{}) {
	if wg != nil {
		wg.Add(1)
	}
	go func() {
		if wg != nil {
			defer wg.Done()
		}
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		runAll := func() {
			r.WorkBuddy.RunDueAutoCheckins()
			r.Trae.RunDueAutoCheckins()
			r.Qoder.RunDueAutoCheckins()
		}
		for {
			select {
			case <-ctx.Done():
				return
			case <-wake:
				runAll()
			case <-ticker.C:
				runAll()
			}
		}
	}()
}

// KnownPlatformIDs 返回当前注册的全部平台 ID 顺序表。
func (r *Registry) KnownPlatformIDs() []string {
	ids := make([]string, 0, len(r.ordered))
	for _, d := range r.ordered {
		ids = append(ids, d.ID())
	}
	return ids
}

func (r *Registry) HasPlatform(id string) bool {
	_, ok := r.For(id)
	return ok
}

func (r *Registry) ReconcileInstanceWriteback(ctx context.Context, inst model.ManagedInstance) bool {
	bindID := strings.TrimSpace(inst.BindAccountID)
	if bindID == "" || strings.TrimSpace(inst.ProfileDir) == "" {
		return false
	}
	switch inst.Platform {
	case model.PlatformCodex:
		return r.Codex.ReconcileInstanceWriteback(ctx, inst.ProfileDir, bindID)
	case model.PlatformAntigravity:
		return r.Antigravity.ReconcileInstanceWriteback(ctx, inst.ProfileDir, bindID)
	case model.PlatformTrae:
		return r.Trae.ReconcileInstanceWriteback(ctx, inst.ProfileDir, bindID)
	case model.PlatformKiro:
		return r.Kiro.ReconcileInstanceWriteback(ctx, inst.ProfileDir, bindID)
	case model.PlatformCursor:
		return r.Cursor.ReconcileInstanceWriteback(ctx, inst.ProfileDir, bindID)
	case model.PlatformWorkBuddy:
		return r.WorkBuddy.ReconcileInstanceWriteback(ctx, inst.ProfileDir, bindID)
	default:
		return false
	}
}

var _ = model.PlatformCodex
