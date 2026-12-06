package aihub

import (
	"context"
	"path/filepath"
	"strings"
)

// --- Proxy Facade（薄转发至 aihub/proxy.Service） ---

func (r *Runtime) withAccountProxy(ctx context.Context, platformID, accountID string) context.Context {
	return r.proxySvc.WithAccountProxy(ctx, platformID, accountID)
}

func (r *Runtime) resolveEffectiveProxyForAccount(platformID, accountID string) resolvedProxySpec {
	return r.proxySvc.ResolveEffectiveForAccount(platformID, accountID)
}

func (r *Runtime) ListProxyProfiles() []ProxyProfileView {
	return r.proxySvc.ListProfiles()
}

func (r *Runtime) UpsertProxyProfile(ctx context.Context, in ProxyProfileInput) (HubSnapshot, ProxyProfileView, error) {
	view, err := r.proxySvc.UpsertProfile(ctx, in)
	if err != nil {
		return r.Snapshot(), ProxyProfileView{}, err
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, view, nil
}

func (r *Runtime) DeleteProxyProfile(ctx context.Context, profileID string) (HubSnapshot, error) {
	if err := r.proxySvc.DeleteProfile(ctx, profileID); err != nil {
		return r.Snapshot(), err
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, nil
}

func (r *Runtime) SetAccountProxyBinding(ctx context.Context, platformID, accountID string, in ProxyBindingConfig) (HubSnapshot, error) {
	if err := r.proxySvc.SetAccountBinding(ctx, platformID, accountID, in); err != nil {
		return r.Snapshot(), err
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, nil
}

func (r *Runtime) SetPlatformDefaultProxy(ctx context.Context, platformID string, in ProxyBindingConfig) (HubSnapshot, error) {
	if err := r.proxySvc.SetPlatformDefault(ctx, platformID, in); err != nil {
		return r.Snapshot(), err
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, nil
}

func (r *Runtime) ProbeProxyProfile(ctx context.Context, profileID string) (HubSnapshot, ProxyProbeResult, error) {
	r.proxySvc.ProbeURL = r.proxyProbeURL
	res, err := r.proxySvc.ProbeProfile(ctx, profileID)
	if err != nil {
		return r.Snapshot(), ProxyProbeResult{}, err
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, res, nil
}

func (r *Runtime) ProbeAllProxies(ctx context.Context) (HubSnapshot, map[string]ProxyProbeResult, error) {
	r.proxySvc.ProbeURL = r.proxyProbeURL
	results := r.proxySvc.ProbeAll(ctx)
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, results, nil
}

func (r *Runtime) ProbeProxyBinding(ctx context.Context, cfg ProxyBindingConfig, platformID, bindAccountID string) ProxyProbeResult {
	r.proxySvc.ProbeURL = r.proxyProbeURL
	return r.proxySvc.ProbeBinding(ctx, cfg, platformID, bindAccountID)
}

func (r *Runtime) projectIsolationViewsLocked() (
	[]ProxyProfileView,
	[]DeviceFingerprintProfile,
	map[string]ProxyBindingConfig,
	map[string]string,
	map[string]ProxyBindingConfig,
) {
	return r.repo.ProjectIsolationViewsLocked()
}

// --- Fingerprint Facade（薄转发至 aihub/fingerprint.Service） ---

func (r *Runtime) ListFingerprintProfiles() []DeviceFingerprintProfile {
	return r.fpSvc.ListProfiles()
}

func (r *Runtime) GenerateFingerprintProfile(ctx context.Context, name, platformHint string) (HubSnapshot, DeviceFingerprintProfile, error) {
	fp, err := r.fpSvc.GenerateProfile(ctx, name, platformHint)
	if err != nil {
		return r.Snapshot(), DeviceFingerprintProfile{}, err
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, fp, nil
}

func (r *Runtime) UpsertFingerprintProfile(ctx context.Context, in FingerprintProfileInput) (HubSnapshot, DeviceFingerprintProfile, error) {
	fp, err := r.fpSvc.UpsertProfile(ctx, in)
	if err != nil {
		return r.Snapshot(), DeviceFingerprintProfile{}, err
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, fp, nil
}

func (r *Runtime) CaptureHostFingerprint(ctx context.Context, platformID, name string) (HubSnapshot, DeviceFingerprintProfile, error) {
	fp, err := r.fpSvc.CaptureHostFingerprint(ctx, platformID, name)
	if err != nil {
		return r.Snapshot(), DeviceFingerprintProfile{}, err
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, fp, nil
}

func (r *Runtime) DeleteFingerprintProfile(ctx context.Context, fpID string) (HubSnapshot, error) {
	if err := r.fpSvc.DeleteProfile(ctx, fpID); err != nil {
		return r.Snapshot(), err
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, nil
}

func (r *Runtime) SetAccountFingerprintBinding(ctx context.Context, platformID, accountID, fpID string) (HubSnapshot, error) {
	if err := r.fpSvc.SetAccountBinding(ctx, platformID, accountID, fpID); err != nil {
		return r.Snapshot(), err
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, nil
}

func (r *Runtime) hostPlatformDataRoots(platformID string) []string {
	switch strings.ToLower(strings.TrimSpace(platformID)) {
	case PlatformAntigravity:
		return []string{
			filepath.Join(r.appDataDir, "Antigravity"),
			filepath.Join(r.appDataDir, "Antigravity IDE"),
		}
	case PlatformCursor:
		return []string{r.cursorDataRoot()}
	case PlatformKiro:
		return []string{r.kiroDataRoot()}
	case PlatformWorkBuddy:
		return []string{filepath.Join(r.appDataDir, "WorkBuddy")}
	case PlatformTrae:
		roots := make([]string, 0, len(allTraeVariants))
		for _, v := range allTraeVariants {
			sp := r.traeStoragePathForVariant(v)
			roots = append(roots, filepath.Dir(filepath.Dir(filepath.Dir(sp))))
		}
		return roots
	case PlatformQoder:
		return []string{r.qoderIDEDataRoot(), r.qoderDesktopDir(QoderChannelCN), r.qoderDesktopDir(QoderChannelGlobal)}
	case PlatformCodex:
		return []string{filepath.Join(r.appDataDir, "Codex"), r.codexHomeDir()}
	default:
		return nil
	}
}
