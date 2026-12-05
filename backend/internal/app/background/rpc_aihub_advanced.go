package background

import (
	"context"
	"encoding/json"

	"mote/backend/internal/app/desktopipc"
	"mote/backend/internal/feature/aihub"
)

// FloatingCardState 描述独立悬浮额度小窗的实时可见性与外观状态。
type FloatingCardState struct {
	Visible     bool    `json:"visible"`
	AlwaysOnTop bool    `json:"alwaysOnTop"`
	Opacity     float64 `json:"opacity"`
	Supported   bool    `json:"supported"`
}

// FloatingCardHost 由 desktophost 实现，避免 app/background 反向依赖 mygo。
type FloatingCardHost interface {
	FloatingCardState() FloatingCardState
	ToggleFloatingCard(baseURL string, visible *bool) (FloatingCardState, error)
	SetFloatingCardOptions(alwaysOnTop *bool, opacity *float64) FloatingCardState
	CloseFloatingCard()
}

func (g *RuntimeGraph) registerAIHubAdvancedRPC() {
	reg := g.RPCServer.Register

	reg("aihub.listInstances", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			Platform string `json:"platform"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"entries": g.AIHubRuntime.ListInstances(p.Platform)}, nil
	})
	reg("aihub.upsertInstance", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[aihub.ManagedInstanceInput](raw)
		if err != nil {
			return nil, err
		}
		snap, inst, err := g.AIHubRuntime.UpsertInstance(ctx, p)
		return map[string]any{"snapshot": snap, "instance": inst}, err
	})
	reg("aihub.deleteInstance", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			ID string `json:"id"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.DeleteInstance(ctx, p.ID)
	})
	reg("aihub.startInstance", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			ID string `json:"id"`
		}](raw)
		if err != nil {
			return nil, err
		}
		snap, inst, err := g.AIHubRuntime.StartInstance(ctx, p.ID)
		return map[string]any{"snapshot": snap, "instance": inst}, err
	})
	reg("aihub.stopInstance", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			ID    string `json:"id"`
			Force bool   `json:"force"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.StopInstance(ctx, p.ID, p.Force)
	})
	reg("aihub.stopAllInstances", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			Platform string `json:"platform"`
			Force    bool   `json:"force"`
		}](raw)
		if err != nil {
			return nil, err
		}
		snap, stopped, err := g.AIHubRuntime.StopAllInstances(ctx, p.Platform, p.Force)
		return map[string]any{"snapshot": snap, "stopped": stopped}, err
	})

	reg("aihub.upsertWakeupTask", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[aihub.WakeupTaskInput](raw)
		if err != nil {
			return nil, err
		}
		snap, task, err := g.AIHubRuntime.UpsertWakeupTask(ctx, p)
		return map[string]any{"snapshot": snap, "task": task}, err
	})
	reg("aihub.deleteWakeupTask", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			ID string `json:"id"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.DeleteWakeupTask(ctx, p.ID)
	})
	reg("aihub.runWakeupTaskNow", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			ID string `json:"id"`
		}](raw)
		if err != nil {
			return nil, err
		}
		snap, entry, err := g.AIHubRuntime.RunWakeupTaskNow(ctx, p.ID)
		return map[string]any{"snapshot": snap, "entry": entry}, err
	})
	reg("aihub.listWakeupHistory", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			Platform string `json:"platform"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"entries": g.AIHubRuntime.ListWakeupHistory(p.Platform)}, nil
	})

	reg("aihub.floatingCardStatus", func(_ context.Context, _ json.RawMessage) (any, error) {
		if g.FloatingCardHost == nil {
			return FloatingCardState{AlwaysOnTop: true, Opacity: 1.0, Supported: false}, nil
		}
		return g.FloatingCardHost.FloatingCardState(), nil
	})
	reg("aihub.toggleFloatingCard", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			Visible *bool `json:"visible"`
		}](raw)
		if err != nil {
			return nil, err
		}
		if g.FloatingCardHost == nil {
			return FloatingCardState{AlwaysOnTop: true, Opacity: 1.0, Supported: false}, nil
		}
		return g.FloatingCardHost.ToggleFloatingCard(g.RPCServer.BaseURL(), p.Visible)
	})
	reg("aihub.setFloatingCardOptions", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			AlwaysOnTop *bool    `json:"alwaysOnTop"`
			Opacity     *float64 `json:"opacity"`
		}](raw)
		if err != nil {
			return nil, err
		}
		if g.FloatingCardHost == nil {
			return FloatingCardState{AlwaysOnTop: true, Opacity: 1.0, Supported: false}, nil
		}
		return g.FloatingCardHost.SetFloatingCardOptions(p.AlwaysOnTop, p.Opacity), nil
	})
	reg("aihub.focusMainWindow", func(_ context.Context, _ json.RawMessage) (any, error) {
		if g.WindowHost != nil {
			if err := g.WindowHost.OpenWindow(g.RPCServer.BaseURL()); err != nil {
				return map[string]any{"ok": false}, err
			}
		}
		return map[string]any{"ok": true}, nil
	})
}
