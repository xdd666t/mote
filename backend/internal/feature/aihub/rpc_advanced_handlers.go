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

	bind("aihub.focusMainWindow", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
		}](raw)
		if err != nil {
			return nil, err
		}
		if deps.FocusMainWindow != nil {
			if err := deps.FocusMainWindow(p.Platform); err != nil {
				return map[string]any{"ok": false}, err
			}
		}
		return map[string]any{"ok": true}, nil
	})
	bind("aihub.selectTaskbarPlatform", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
		}](raw)
		if err != nil {
			return nil, err
		}
		if deps.OnSelectTaskbarPlatform != nil {
			deps.OnSelectTaskbarPlatform(p.Platform)
		}
		return map[string]any{"ok": true}, nil
	})
	bind("aihub.openUsageWindow", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[contract.PlatformUsageWindowTarget](raw)
		if err != nil {
			return nil, err
		}
		if deps.OpenUsageWindow == nil {
			return map[string]any{"ok": true, "standalone": false}, nil
		}
		standalone, err := deps.OpenUsageWindow(p)
		if err != nil {
			return map[string]any{"ok": false, "standalone": false}, err
		}
		return map[string]any{"ok": true, "standalone": standalone}, nil
	})
	bind("aihub.closeUsageWindow", func(_ context.Context, _ json.RawMessage) (any, error) {
		if deps.CloseUsageWindow != nil {
			deps.CloseUsageWindow()
		}
		return map[string]any{"ok": true}, nil
	})
	bind("aihub.minimizeUsageWindow", func(_ context.Context, _ json.RawMessage) (any, error) {
		if deps.MinimizeUsageWindow != nil {
			deps.MinimizeUsageWindow()
		}
		return map[string]any{"ok": true}, nil
	})
	bind("aihub.maximizeUsageWindow", func(_ context.Context, _ json.RawMessage) (any, error) {
		if deps.MaximizeUsageWindow != nil {
			deps.MaximizeUsageWindow()
		}
		return map[string]any{"ok": true}, nil
	})
	bind("aihub.agyCliStatus", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Force bool `json:"force"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.GetAgyCLIInstallStatus(ctx, p.Force), nil
	})
	bind("aihub.installAgyCli", func(_ context.Context, _ json.RawMessage) (any, error) {
		return r.StartAgyCLIInstall()
	})
	bind("aihub.cancelAgyCliInstall", func(ctx context.Context, _ json.RawMessage) (any, error) {
		return r.CancelAgyCLIInstall(ctx), nil
	})
	bind("aihub.refreshActiveOnForeground", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Scope string `json:"scope"`
		}](raw)
		if err != nil {
			return nil, err
		}
		snap, refreshed := r.RefreshActiveOnForeground(ctx, p.Scope)
		return map[string]any{"snapshot": snap, "refreshed": refreshed}, nil
	})
	bind("aihub.recomputeLiveQuota", func(_ context.Context, _ json.RawMessage) (any, error) {
		snap, agChanged, codexChanged := r.RecomputeLiveQuotaNow()
		return map[string]any{"snapshot": snap, "agChanged": agChanged, "codexChanged": codexChanged}, nil
	})
	bind("aihub.antigravityUsageSummaries", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			ForceScan bool `json:"forceScan"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.GetAntigravityUsageSummaries(p.ForceScan), nil
	})
	bind("aihub.antigravityUsageDashboard", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[AGUsageDashboardQuery](raw)
		if err != nil {
			return nil, err
		}
		return r.GetAntigravityUsageDashboard(p), nil
	})
	bind("aihub.antigravityUsageEvents", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[AGUsageEventsQuery](raw)
		if err != nil {
			return nil, err
		}
		return r.GetAntigravityUsageEvents(p), nil
	})
	bind("aihub.antigravityUsagePricing", func(_ context.Context, _ json.RawMessage) (any, error) {
		return r.GetAntigravityUsagePricing(), nil
	})
	bind("aihub.refreshAntigravityUsagePricing", func(ctx context.Context, _ json.RawMessage) (any, error) {
		return r.RefreshAntigravityUsagePricing(ctx)
	})
	bind("aihub.triggerAntigravityUsageScan", func(_ context.Context, _ json.RawMessage) (any, error) {
		res := r.GetAntigravityUsageSummaries(true)
		r.broadcastUsageUpdated()
		return res, nil
	})
	bind("aihub.platformUsageSummaries", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform  string `json:"platform"`
			ForceScan bool   `json:"forceScan"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.GetPlatformUsageSummaries(p.Platform, p.ForceScan), nil
	})
	bind("aihub.platformUsageDashboard", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[PlatformUsageDashboardQuery](raw)
		if err != nil {
			return nil, err
		}
		return r.GetPlatformUsageDashboard(p), nil
	})
	bind("aihub.platformUsageEvents", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[PlatformUsageEventsQuery](raw)
		if err != nil {
			return nil, err
		}
		return r.GetPlatformUsageEvents(p), nil
	})
	bind("aihub.platformUsagePricing", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.GetPlatformUsagePricing(p.Platform), nil
	})
	bind("aihub.refreshPlatformUsagePricing", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.RefreshPlatformUsagePricing(ctx, p.Platform)
	})
	bind("aihub.triggerPlatformUsageScan", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform  string `json:"platform"`
			AccountID string `json:"accountId"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.TriggerPlatformUsageScan(ctx, p.Platform, p.AccountID), nil
	})
	r.registerInstanceIsolationRPC(reg)
}
