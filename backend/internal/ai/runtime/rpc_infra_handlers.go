package runtime

import (
	"context"
	"encoding/json"
	"fmt"

	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/contract"
)

func (r *Runtime) registerInfraRPC(reg contract.RPCRegistrar) {
	// --- 回收站与切号历史 ---
	reg.Register("ai.listRecycled", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.Repo.ListRecycled(ctx, p.Platform)
	})
	reg.Register("ai.restoreRecycled", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			RecycleID string `json:"recycleId"`
		}](raw)
		if err != nil {
			return nil, err
		}
		acc, err := r.Repo.RestoreRecycled(ctx, p.RecycleID)
		if err != nil {
			return nil, err
		}
		r.NotifyPlatformChanged(acc.Platform)
		return r.BuildOverview(ctx), nil
	})
	reg.Register("ai.purgeRecycled", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			RecycleIDs []string `json:"recycleIds"`
		}](raw)
		if err != nil {
			return nil, err
		}
		if err = r.Repo.PurgeRecycled(ctx, p.RecycleIDs); err != nil {
			return nil, err
		}
		r.BroadcastOverview()
		return r.Repo.ListRecycled(ctx, "all")
	})
	reg.Register("ai.emptyRecycleBin", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
		}](raw)
		if err != nil {
			return nil, err
		}
		if err = r.Repo.EmptyRecycleBin(ctx, p.Platform); err != nil {
			return nil, err
		}
		r.BroadcastOverview()
		return map[string]any{"ok": true}, nil
	})
	reg.Register("ai.exportRecycled", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			RecycleIDs []string `json:"recycleIds"`
			Passphrase string   `json:"passphrase"`
		}](raw)
		if err != nil {
			return nil, err
		}
		content, encrypted, err := r.Transfer.ExportRecycled(ctx, p.RecycleIDs, p.Passphrase)
		if err != nil {
			return nil, err
		}
		return map[string]any{"content": content, "encrypted": encrypted}, nil
	})
	reg.Register("ai.listSwitchHistory", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.Automation.Safety.ListHistory(ctx, p.Platform)
	})
	reg.Register("ai.rollbackSwitch", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			SnapshotID string `json:"snapshotId"`
		}](raw)
		if err != nil {
			return nil, err
		}
		plat, err := r.Automation.Safety.RollbackSnapshot(ctx, p.SnapshotID)
		if err != nil {
			return nil, err
		}
		r.InvalidateReconcileCache()
		if plat != "" {
			r.ReconcilePlatform(ctx, plat)
			r.BroadcastPlatform(plat)
		}
		ov := r.BuildOverview(ctx)
		r.BroadcastOverviewWith(ov)
		return ov, nil
	})

	// --- 全局与平台设置 ---
	reg.Register("ai.getGlobalSettings", func(ctx context.Context, _ json.RawMessage) (any, error) {
		return r.Repo.GetGlobalSettings(ctx), nil
	})
	reg.Register("ai.updateGlobalSettings", func(ctx context.Context, raw json.RawMessage) (any, error) {
		gs, err := contract.DecodeParams[spi.GlobalAISettings](raw)
		if err != nil {
			return nil, err
		}
		gs.ScheduledPollingResetV1 = true
		spi.NormalizeGlobalAISettings(&gs)
		gs, err = r.Repo.UpdateGlobalSettings(ctx, func(current *spi.GlobalAISettings) {
			gs.PlatformStrategies = current.PlatformStrategies
			gs.PlatformStrategiesMigratedV1 = current.PlatformStrategiesMigratedV1
			*current = gs
		})
		if err != nil {
			return nil, err
		}
		r.Automation.WakeAll()
		r.BroadcastOverview()
		return gs, nil
	})
	reg.Register("ai.updatePlatformQuotaStrategy", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string                         `json:"platform"`
			Entry    *spi.PlatformQuotaStrategyEntry `json:"entry"`
            PricingMode string `json:"pricingMode"`
		}](raw)
		if err != nil {
			return nil, err
		}
		plugin, ok := r.Plugin(p.Platform)
		if !ok {
			return nil, fmt.Errorf("未知平台 %q", p.Platform)
		}
		desc := plugin.Descriptor()
		if p.Entry == nil && p.PricingMode != "standard" && p.PricingMode != "promo" {
			return nil, fmt.Errorf("缺少有效的平台策略或计价口径")
		}
		gs, err := r.Repo.UpdateGlobalSettings(ctx, func(settings *spi.GlobalAISettings) {
			if settings.PlatformStrategies == nil {
				settings.PlatformStrategies = make(map[string]spi.PlatformQuotaStrategyEntry)
			}
			if p.Entry == nil {
				entry, exists := settings.PlatformStrategies[desc.ID]
				if !exists {
					entry.Strategy, _ = spi.ResolvePlatformQuotaStrategy(*settings, desc)
				}
				entry.PricingMode = p.PricingMode
				settings.PlatformStrategies[desc.ID] = entry
				return
			}
			entry := spi.NormalizePlatformQuotaStrategyEntry(desc.ID, *p.Entry)
			entry.PluginSettings = desc.SanitizeQuotaStrategySettings(entry.PluginSettings)
			entry.CustomPluginSettings = desc.SanitizeQuotaStrategySettings(entry.CustomPluginSettings)
			settings.PlatformStrategies[desc.ID] = entry
		})
		if err != nil {
			return nil, err
		}
		r.Automation.WakeAll()
		r.NotifyPlatformChanged(desc.ID)
		r.BroadcastUsageUpdated(desc.ID)
		return gs, nil
	})
	reg.Register("ai.getPlatformSettings", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
		}](raw)
		if err != nil {
			return nil, err
		}
		cfg := r.Repo.GetPlatformSettings(ctx, p.Platform)
		if plug, ok := r.Plugin(p.Platform); ok {
			if sc, ok := plug.(spi.SettingsCapable); ok {
				if len(cfg) == 0 {
					cfg = sc.DefaultPlatformSettings()
				} else {
					cfg = sc.NormalizePlatformSettings(cfg)
				}
			}
		}
		if len(cfg) == 0 {
			cfg = json.RawMessage(`{}`)
		}
		return cfg, nil
	})
	reg.Register("ai.updatePlatformSettings", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string          `json:"platform"`
			Settings json.RawMessage `json:"settings"`
		}](raw)
		if err != nil {
			return nil, err
		}
		cfg := p.Settings
		if plug, ok := r.Plugin(p.Platform); ok {
			if sc, ok := plug.(spi.SettingsCapable); ok {
				cfg = sc.NormalizePlatformSettings(cfg)
			}
		}
		if err = r.Repo.SavePlatformSettings(ctx, p.Platform, cfg); err != nil {
			return nil, err
		}
		r.Automation.WakeAll()
		// 保存自动切号配置后立即异步评估一次守卫（解决开启开关/调高阈值时当前账号已低额却不立即触发的问题）。
		r.Automation.TriggerImmediateGuardCheck(p.Platform)
		return r.NotifyAndReturnPlatformSnapshot(ctx, p.Platform)
	})

	reg.Register("ai.dryRunAutoSwitch", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.Automation.DryRunAutoSwitch(ctx, p.Platform)
	})

	// --- 定时唤醒 ---
	reg.Register("ai.upsertWakeupTask", func(ctx context.Context, raw json.RawMessage) (any, error) {
		in, err := contract.DecodeParams[spi.WakeupTaskInput](raw)
		if err != nil {
			return nil, err
		}
		task, err := r.Automation.UpsertWakeupTask(ctx, in)
		if err != nil {
			return nil, err
		}
		r.NotifyPlatformChanged(task.Platform)
		return task, nil
	})
	reg.Register("ai.deleteWakeupTask", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
			ID       string `json:"id"`
		}](raw)
		if err != nil {
			return nil, err
		}
		if err = r.Automation.DeleteWakeupTask(ctx, p.ID); err != nil {
			return nil, err
		}
		if p.Platform != "" {
			r.NotifyPlatformChanged(p.Platform)
		}
		return map[string]any{"ok": true}, nil
	})
	reg.Register("ai.runWakeupTaskNow", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			ID string `json:"id"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.Automation.RunWakeupTaskNow(ctx, p.ID)
	})
	reg.Register("ai.listWakeupHistory", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.Automation.ListWakeupHistory(ctx, p.Platform)
	})

	// --- 代理池 ---
	reg.Register("ai.listProxyProfiles", func(ctx context.Context, _ json.RawMessage) (any, error) {
		return r.Proxy.ListProfiles(ctx), nil
	})
	reg.Register("ai.upsertProxyProfile", func(ctx context.Context, raw json.RawMessage) (any, error) {
		in, err := contract.DecodeParams[spi.ProxyProfileInput](raw)
		if err != nil {
			return nil, err
		}
		return r.Proxy.UpsertProfile(ctx, in)
	})
	reg.Register("ai.deleteProxyProfile", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			ID string `json:"id"`
		}](raw)
		if err != nil {
			return nil, err
		}
		if err = r.Proxy.DeleteProfile(ctx, p.ID); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	})
	reg.Register("ai.setAccountProxy", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform  string                 `json:"platform"`
			AccountID string                 `json:"accountId"`
			Binding   spi.ProxyBindingConfig `json:"binding"`
		}](raw)
		if err != nil {
			return nil, err
		}
		if err = r.Proxy.SetAccountBinding(ctx, p.Platform, p.AccountID, p.Binding); err != nil {
			return nil, err
		}
		return r.NotifyAndReturnPlatformSnapshot(ctx, p.Platform)
	})
	reg.Register("ai.setPlatformProxy", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string                 `json:"platform"`
			Binding  spi.ProxyBindingConfig `json:"binding"`
		}](raw)
		if err != nil {
			return nil, err
		}
		if err = r.Proxy.SetPlatformDefault(ctx, p.Platform, p.Binding); err != nil {
			return nil, err
		}
		return r.NotifyAndReturnPlatformSnapshot(ctx, p.Platform)
	})
	reg.Register("ai.probeProxyProfile", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			ID string `json:"id"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.Proxy.ProbeProfile(ctx, p.ID)
	})
	reg.Register("ai.probeAllProxies", func(ctx context.Context, _ json.RawMessage) (any, error) {
		runCtx, done := r.Tasks.Register(ctx, ProbeAllProxiesTaskID)
		defer done()
		return r.Proxy.ProbeAll(runCtx), nil
	})
	reg.Register("ai.probeProxyBinding", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Binding       spi.ProxyBindingConfig `json:"binding"`
			Platform      string                 `json:"platform"`
			BindAccountID string                 `json:"bindAccountId"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.Proxy.ProbeBinding(ctx, p.Binding, p.Platform, p.BindAccountID), nil
	})

	// --- 设备指纹 ---
	reg.Register("ai.listFingerprintProfiles", func(ctx context.Context, _ json.RawMessage) (any, error) {
		return r.Fingerprint.ListProfiles(ctx), nil
	})
	reg.Register("ai.generateFingerprint", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Name         string `json:"name"`
			PlatformHint string `json:"platformHint"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.Fingerprint.GenerateProfile(ctx, p.Name, p.PlatformHint)
	})
	reg.Register("ai.captureHostFingerprint", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
			Name     string `json:"name"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.Fingerprint.CaptureHostFingerprint(ctx, p.Platform, p.Name)
	})
	reg.Register("ai.upsertFingerprint", func(ctx context.Context, raw json.RawMessage) (any, error) {
		in, err := contract.DecodeParams[spi.FingerprintProfileInput](raw)
		if err != nil {
			return nil, err
		}
		return r.Fingerprint.UpsertProfile(ctx, in)
	})
	reg.Register("ai.deleteFingerprint", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			ID string `json:"id"`
		}](raw)
		if err != nil {
			return nil, err
		}
		if err = r.Fingerprint.DeleteProfile(ctx, p.ID); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	})
	reg.Register("ai.setAccountFingerprint", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform  string `json:"platform"`
			AccountID string `json:"accountId"`
			ProfileID string `json:"profileId"`
		}](raw)
		if err != nil {
			return nil, err
		}
		if err = r.Fingerprint.SetAccountBinding(ctx, p.Platform, p.AccountID, p.ProfileID); err != nil {
			return nil, err
		}
		return r.NotifyAndReturnPlatformSnapshot(ctx, p.Platform)
	})
}
