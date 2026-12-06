package aihub

import (
	"context"
	"encoding/json"

	"mote/backend/internal/core/contract"
)

func (r *Runtime) registerInstanceIsolationRPC(reg contract.RPCRegistrar) {
	bind := reg.Register

	// 代理配置池管理与体检
	bind("aihub.upsertProxyProfile", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[ProxyProfileInput](raw)
		if err != nil {
			return nil, err
		}
		snap, prof, err := r.UpsertProxyProfile(ctx, p)
		return map[string]any{"snapshot": snap, "profile": prof}, err
	})
	bind("aihub.deleteProxyProfile", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			ID string `json:"id"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.DeleteProxyProfile(ctx, p.ID)
	})
	bind("aihub.probeProxyProfile", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			ID string `json:"id"`
		}](raw)
		if err != nil {
			return nil, err
		}
		snap, res, err := r.ProbeProxyProfile(ctx, p.ID)
		return map[string]any{"snapshot": snap, "result": res}, err
	})
	bind("aihub.probeAllProxies", func(ctx context.Context, _ json.RawMessage) (any, error) {
		snap, results, err := r.ProbeAllProxies(ctx)
		return map[string]any{"snapshot": snap, "results": results}, err
	})
	bind("aihub.probeProxyBinding", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform      string             `json:"platform"`
			BindAccountID string             `json:"bindAccountId"`
			Proxy         ProxyBindingConfig `json:"proxy"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.ProbeProxyBinding(ctx, p.Proxy, p.Platform, p.BindAccountID), nil
	})
	bind("aihub.setAccountProxy", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform  string             `json:"platform"`
			AccountID string             `json:"accountId"`
			Proxy     ProxyBindingConfig `json:"proxy"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.SetAccountProxyBinding(ctx, p.Platform, p.AccountID, p.Proxy)
	})
	bind("aihub.setPlatformDefaultProxy", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string             `json:"platform"`
			Proxy    ProxyBindingConfig `json:"proxy"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.SetPlatformDefaultProxy(ctx, p.Platform, p.Proxy)
	})

	// 粘性设备指纹库管理
	bind("aihub.upsertFingerprintProfile", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[FingerprintProfileInput](raw)
		if err != nil {
			return nil, err
		}
		snap, fp, err := r.UpsertFingerprintProfile(ctx, p)
		return map[string]any{"snapshot": snap, "profile": fp}, err
	})
	bind("aihub.generateFingerprintProfile", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Name         string `json:"name"`
			PlatformHint string `json:"platformHint"`
		}](raw)
		if err != nil {
			return nil, err
		}
		snap, fp, err := r.GenerateFingerprintProfile(ctx, p.Name, p.PlatformHint)
		return map[string]any{"snapshot": snap, "profile": fp}, err
	})
	bind("aihub.captureHostFingerprint", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
			Name     string `json:"name"`
		}](raw)
		if err != nil {
			return nil, err
		}
		snap, fp, err := r.CaptureHostFingerprint(ctx, p.Platform, p.Name)
		return map[string]any{"snapshot": snap, "profile": fp}, err
	})
	bind("aihub.deleteFingerprintProfile", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			ID string `json:"id"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.DeleteFingerprintProfile(ctx, p.ID)
	})
	bind("aihub.setAccountFingerprint", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform      string `json:"platform"`
			AccountID     string `json:"accountId"`
			FingerprintID string `json:"fingerprintId"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.SetAccountFingerprintBinding(ctx, p.Platform, p.AccountID, p.FingerprintID)
	})

	// 实例预检、克隆、重置、窗口置前与 Qoder 一键冷启动初始化
	bind("aihub.preflightInstance", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			ID           string `json:"id"`
			ProbeNetwork bool   `json:"probeNetwork"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.PreflightInstance(ctx, p.ID, p.ProbeNetwork)
	})
	bind("aihub.cloneInstance", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			ID      string `json:"id"`
			NewName string `json:"newName"`
		}](raw)
		if err != nil {
			return nil, err
		}
		snap, inst, err := r.CloneInstance(ctx, p.ID, p.NewName)
		return map[string]any{"snapshot": snap, "instance": inst}, err
	})
	bind("aihub.resetInstanceProfile", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			ID                  string `json:"id"`
			PreserveEditorPrefs bool   `json:"preserveEditorPrefs"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.ResetInstanceProfile(ctx, p.ID, p.PreserveEditorPrefs)
	})
	bind("aihub.focusInstanceWindow", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			ID string `json:"id"`
		}](raw)
		if err != nil {
			return nil, err
		}
		focused, err := r.FocusInstanceWindow(p.ID)
		return map[string]any{"focused": focused}, err
	})
	bind("aihub.bootstrapQoderInstance", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			ID string `json:"id"`
		}](raw)
		if err != nil {
			return nil, err
		}
		snap, inst, err := r.BootstrapQoderInstance(ctx, p.ID)
		return map[string]any{"snapshot": snap, "instance": inst}, err
	})
}
