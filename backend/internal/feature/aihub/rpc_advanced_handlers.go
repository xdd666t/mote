package aihub

import (
	"context"
	"encoding/json"

	"mote/backend/internal/core/contract"
)

func (r *Runtime) registerAdvancedRPC(reg contract.RPCRegistrar, deps RPCHostDeps) {
	bind := reg.Register

	bind("aihub.listInstances", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"entries": r.ListInstances(p.Platform)}, nil
	})
	bind("aihub.upsertInstance", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[ManagedInstanceInput](raw)
		if err != nil {
			return nil, err
		}
		snap, inst, err := r.UpsertInstance(ctx, p)
		return map[string]any{"snapshot": snap, "instance": inst}, err
	})
	bind("aihub.deleteInstance", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			ID string `json:"id"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.DeleteInstance(ctx, p.ID)
	})
	bind("aihub.startInstance", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			ID string `json:"id"`
		}](raw)
		if err != nil {
			return nil, err
		}
		snap, inst, err := r.StartInstance(ctx, p.ID)
		return map[string]any{"snapshot": snap, "instance": inst}, err
	})
	bind("aihub.stopInstance", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			ID    string `json:"id"`
			Force bool   `json:"force"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.StopInstance(ctx, p.ID, p.Force)
	})
	bind("aihub.stopAllInstances", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
			Force    bool   `json:"force"`
		}](raw)
		if err != nil {
			return nil, err
		}
		snap, stopped, err := r.StopAllInstances(ctx, p.Platform, p.Force)
		return map[string]any{"snapshot": snap, "stopped": stopped}, err
	})

	bind("aihub.upsertWakeupTask", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[WakeupTaskInput](raw)
		if err != nil {
			return nil, err
		}
		snap, task, err := r.UpsertWakeupTask(ctx, p)
		return map[string]any{"snapshot": snap, "task": task}, err
	})
	bind("aihub.deleteWakeupTask", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			ID string `json:"id"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.DeleteWakeupTask(ctx, p.ID)
	})
	bind("aihub.runWakeupTaskNow", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			ID string `json:"id"`
		}](raw)
		if err != nil {
			return nil, err
		}
		snap, entry, err := r.RunWakeupTaskNow(ctx, p.ID)
		return map[string]any{"snapshot": snap, "entry": entry}, err
	})
	bind("aihub.listWakeupHistory", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"entries": r.ListWakeupHistory(p.Platform)}, nil
	})

	bind("aihub.floatingCardStatus", func(_ context.Context, _ json.RawMessage) (any, error) {
		if deps.FloatingCardHost == nil {
			return contract.FloatingCardState{AlwaysOnTop: true, Opacity: 1.0, Supported: false}, nil
		}
		return deps.FloatingCardHost.FloatingCardState(), nil
	})
	bind("aihub.toggleFloatingCard", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Visible *bool `json:"visible"`
		}](raw)
		if err != nil {
			return nil, err
		}
		if deps.FloatingCardHost == nil {
			return contract.FloatingCardState{AlwaysOnTop: true, Opacity: 1.0, Supported: false}, nil
		}
		return deps.FloatingCardHost.ToggleFloatingCard(reg.BaseURL(), p.Visible)
	})
	bind("aihub.setFloatingCardOptions", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			AlwaysOnTop *bool    `json:"alwaysOnTop"`
			Opacity     *float64 `json:"opacity"`
		}](raw)
		if err != nil {
			return nil, err
		}
		if deps.FloatingCardHost == nil {
			return contract.FloatingCardState{AlwaysOnTop: true, Opacity: 1.0, Supported: false}, nil
		}
		return deps.FloatingCardHost.SetFloatingCardOptions(p.AlwaysOnTop, p.Opacity), nil
	})
	bind("aihub.focusMainWindow", func(_ context.Context, _ json.RawMessage) (any, error) {
		if deps.FocusMainWindow != nil {
			if err := deps.FocusMainWindow(); err != nil {
				return map[string]any{"ok": false}, err
			}
		}
		return map[string]any{"ok": true}, nil
	})
}
