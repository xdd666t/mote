package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/ai/automation"
	"mote/backend/internal/ai/spi"
)

func (r *Runtime) resolveClientReconcile(ctx context.Context, plug spi.PlatformPlugin, accs []spi.StoredAccount, activeID string, force bool) (spi.ClientStatus, string) {
	plat := plug.Descriptor().ID
	if !force {
		r.mu.RLock()
		c, ok := r.reconcileCache[plat]
		r.mu.RUnlock()
		if ok && time.Since(c.at) < reconcileCacheTTL {
			return c.status, c.matchedID
		}
	}
	status, matchedID := plug.ReconcileClient(ctx, accs, activeID)
	r.mu.Lock()
	r.reconcileCache[plat] = cachedClientState{status: status, matchedID: matchedID, at: time.Now()}
	r.mu.Unlock()
	if matchedID != "" && matchedID != activeID {
		_ = r.Repo.SetActiveAccountID(ctx, plat, matchedID)
	}
	if matchedID != "" {
		if uc, ok := plug.(spi.UsageCapable); ok {
			for _, a := range accs {
				if a.ID == matchedID {
					scope := plat
					scopeCount := len(accs)
					if a.PartitionKey != "" {
						scope = a.PartitionKey
						scopeCount = 0
						for _, other := range accs {
							if other.PartitionKey == a.PartitionKey {
								scopeCount++
							}
						}
					}
					r.RecordUsageTimeline(scope, uc.UsageAccountKey(a), time.Now().UnixMilli(), scopeCount)
					break
				}
			}
		}
	}
	return status, matchedID
}

func (r *Runtime) ReconcilePlatform(ctx context.Context, platformID string) {
	plug, ok := r.Plugin(platformID)
	if !ok {
		return
	}
	accs, _ := r.Repo.ListAccounts(ctx, plug.Descriptor().ID)
	activeID := r.Repo.GetActiveAccountID(ctx, plug.Descriptor().ID)
	r.resolveClientReconcile(ctx, plug, accs, activeID, true)
}

func (r *Runtime) ReconcileAll(ctx context.Context) spi.OverviewSnapshot {
	r.InvalidateReconcileCache()
	for _, plug := range r.AllPlugins() {
		r.ReconcilePlatform(ctx, plug.Descriptor().ID)
	}
	ov := r.BuildOverview(ctx)
	r.BroadcastOverviewWith(ov)
	return ov
}

// BuildOverview 构建轻量级全平台聚合快照（仅含 AccountProjection，并行刷新客户端对账缓存）。
func (r *Runtime) BuildOverview(ctx context.Context) spi.OverviewSnapshot {
	return r.buildOverviewInternal(ctx, true)
}

// BuildOverviewFast 构建零外部进程探测的轻量聚合快照（供托盘菜单、任务栏监控条等同步热路径使用）。
func (r *Runtime) BuildOverviewFast(ctx context.Context) spi.OverviewSnapshot {
	return r.buildOverviewInternal(ctx, false)
}

func (r *Runtime) buildOverviewInternal(ctx context.Context, reconcileClients bool) spi.OverviewSnapshot {
	nowMs := time.Now().UnixMilli()
	plugins := r.AllPlugins()
	gs := r.Repo.GetGlobalSettings(ctx)
	activeMap := r.Repo.ListActiveAccountIDs(ctx)

	type platData struct {
		desc     spi.PlatformDescriptor
		accs     []spi.StoredAccount
		activeID string
		client   spi.ClientStatus
	}
	items := make([]platData, len(plugins))
	for i, plug := range plugins {
		d := plug.Descriptor()
		accs, _ := r.Repo.ListAccounts(ctx, d.ID)
		items[i] = platData{
			desc:     d,
			accs:     accs,
			activeID: activeMap[d.ID],
		}
	}

	if reconcileClients && len(plugins) > 0 {
		var wg sync.WaitGroup
		wg.Add(len(plugins))
		for i, plug := range plugins {
			go func(idx int, p spi.PlatformPlugin) {
				defer wg.Done()
				client, matchedID := r.resolveClientReconcile(ctx, p, items[idx].accs, items[idx].activeID, false)
				items[idx].client = client
				if matchedID != "" {
					items[idx].activeID = matchedID
				}
			}(i, plug)
		}
		wg.Wait()
	} else {
		r.mu.RLock()
		for i := range items {
			if c, ok := r.reconcileCache[items[i].desc.ID]; ok {
				items[i].client = c.status
				if c.matchedID != "" {
					items[i].activeID = c.matchedID
				}
			} else {
				items[i].client = spi.ClientStatus{
					Platform:    items[i].desc.ID,
					DisplayName: items[i].desc.DisplayName,
				}
			}
		}
		r.mu.RUnlock()
	}

	ov := spi.OverviewSnapshot{
		Revision:         r.Repo.OverviewRevision(),
		Catalog:          make([]spi.PlatformDescriptor, 0, len(plugins)),
		GlobalSettings:   gs,
		Platforms:        make([]spi.OverviewPlatformCard, 0, len(plugins)),
		RecycledCount:    r.Repo.CountRecycled(ctx),
		OAuthSession:     r.OAuth.Snapshot(),
		LiveQuotaLogPath: r.Automation.LiveQuotaLogPath(),
		UpdatedAtMs:      nowMs,
	}

	for i, plug := range plugins {
		it := items[i]
		ov.Catalog = append(ov.Catalog, it.desc)
		if it.client.Detected {
			ov.DetectedClients++
		}
		projs := make([]spi.AccountProjection, len(it.accs))
		var activeEnv *spi.PublicAccountEnvelope
		for j, a := range it.accs {
			proj := plug.ProjectAccount(a, nowMs)
			proj.GroupID = a.GroupID
			proj.Tags = a.Tags
			proj.Notes = a.Notes
			proj.Priority = a.Priority
			proj.LastUsedAt = a.LastUsedAt
			projs[j] = proj
			if it.activeID != "" && a.ID == it.activeID {
				env := spi.PublicAccountEnvelope{
					ID:              a.ID,
					Platform:        a.Platform,
					Identity:        a.Identity,
					DisplayName:     a.DisplayName,
					PartitionKey:    a.PartitionKey,
					GroupID:         a.GroupID,
					Tags:            a.Tags,
					Notes:           a.Notes,
					Priority:        a.Priority,
					Status:          a.Status,
					RequiresReauth:  a.RequiresReauth,
					ReauthReason:    a.ReauthReason,
					QuotaError:      a.QuotaError,
					HasCredentials:  strings.TrimSpace(a.CredentialsSealed) != "",
					Payload:         a.Payload,
					Quota:           a.Quota,
					Projection:      proj,
					CreatedAt:       a.CreatedAt,
					LastUsedAt:      a.LastUsedAt,
					LastSwitchedAt:  a.LastSwitchedAt,
					LastRefreshedAt: a.LastRefreshedAt,
				}
				activeEnv = &env
			}
		}
		sum := plug.ProjectSummary(it.accs, it.activeID, nowMs)
		ov.TotalAccounts += sum.Total
		ov.HealthyAccounts += sum.Healthy
		ov.LowQuotaAccounts += sum.LowQuota
		ov.NeedsReauthAccounts += sum.NeedsReauth

		groups, _ := r.Repo.ListGroups(ctx, it.desc.ID)
		ov.Platforms = append(ov.Platforms, spi.OverviewPlatformCard{
			Descriptor:      it.desc,
			Revision:        r.Repo.PlatformRevision(it.desc.ID),
			ActiveAccountID: it.activeID,
			ActiveEnvelope:  activeEnv,
			Summary:         sum,
			Client:          it.client,
			Accounts:        projs,
			Groups:          groups,
		})
	}
	return ov
}

// BuildPlatformSnapshot 构建单个 AI 平台工作台的完整强类型数据切片。
func (r *Runtime) BuildPlatformSnapshot(ctx context.Context, platformID string) (spi.PlatformSnapshot, error) {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	plug, ok := r.Plugin(plat)
	if !ok {
		return spi.PlatformSnapshot{}, fmt.Errorf("未注册的 AI 平台: %s", plat)
	}
	nowMs := time.Now().UnixMilli()
	d := plug.Descriptor()
	accs, _ := r.Repo.ListAccounts(ctx, plat)
	activeID := r.Repo.GetActiveAccountID(ctx, plat)
	client, matchedID := r.resolveClientReconcile(ctx, plug, accs, activeID, false)
	if matchedID != "" {
		activeID = matchedID
	}

	envelopes := make([]spi.PublicAccountEnvelope, len(accs))
	for i, a := range accs {
		proj := plug.ProjectAccount(a, nowMs)
		proj.GroupID = a.GroupID
		proj.Tags = a.Tags
		proj.Notes = a.Notes
		proj.Priority = a.Priority
		proj.LastUsedAt = a.LastUsedAt
		envelopes[i] = spi.PublicAccountEnvelope{
			ID:              a.ID,
			Platform:        a.Platform,
			Identity:        a.Identity,
			DisplayName:     a.DisplayName,
			PartitionKey:    a.PartitionKey,
			GroupID:         a.GroupID,
			Tags:            a.Tags,
			Notes:           a.Notes,
			Priority:        a.Priority,
			Status:          a.Status,
			RequiresReauth:  a.RequiresReauth,
			ReauthReason:    a.ReauthReason,
			QuotaError:      a.QuotaError,
			HasCredentials:  strings.TrimSpace(a.CredentialsSealed) != "",
			Payload:         a.Payload,
			Quota:           a.Quota,
			Projection:      proj,
			CreatedAt:       a.CreatedAt,
			LastUsedAt:      a.LastUsedAt,
			LastSwitchedAt:  a.LastSwitchedAt,
			LastRefreshedAt: a.LastRefreshedAt,
		}
	}

	groups, _ := r.Repo.ListGroups(ctx, plat)
	tags, _ := r.Repo.ListTags(ctx, plat)
	insts := r.Instances.List(ctx, plat)
	wakeups, _ := r.Repo.ListWakeupTasks(ctx, plat)
	rawCfg := r.Repo.GetPlatformSettings(ctx, plat)
	if sc, ok := plug.(spi.SettingsCapable); ok {
		if len(rawCfg) == 0 {
			rawCfg = sc.DefaultPlatformSettings()
		} else {
			rawCfg = sc.NormalizePlatformSettings(rawCfg)
		}
	}
	if len(rawCfg) == 0 {
		rawCfg = json.RawMessage(`{}`)
	}

	accProxies := r.Repo.ListProxyBindingsByPrefix(ctx, "account:"+plat+":")
	cleanedProxies := make(map[string]spi.ProxyBindingConfig, len(accProxies))
	prefix := "account:" + plat + ":"
	for k, v := range accProxies {
		cleanedProxies[strings.TrimPrefix(k, prefix)] = v
	}
	var platProxy *spi.ProxyBindingConfig
	if pb, exists := r.Repo.GetProxyBinding(ctx, "platform:"+plat); exists {
		cp := pb
		platProxy = &cp
	}
	accFPs := r.Repo.ListFingerprintBindingsByPlatform(ctx, plat)

	var oauthSnap *spi.OAuthSessionView
	if s := r.OAuth.Snapshot(); s != nil && s.Platform == plat {
		oauthSnap = s
	}

	return spi.PlatformSnapshot{
		Platform:            plat,
		Revision:            r.Repo.PlatformRevision(plat),
		Descriptor:          d,
		ActiveAccountID:     activeID,
		Accounts:            envelopes,
		Summary:             plug.ProjectSummary(accs, activeID, nowMs),
		Client:              client,
		Groups:              groups,
		Tags:                tags,
		Instances:           insts,
		WakeupTasks:         wakeups,
		PlatformSettings:    rawCfg,
		GlobalSettings:      r.Repo.GetGlobalSettings(ctx),
		ProxyProfiles:       r.Proxy.ListProfiles(ctx),
		FingerprintProfiles: r.Fingerprint.ListProfiles(ctx),
		AccountProxies:      cleanedProxies,
		AccountFingerprints: accFPs,
		PlatformProxy:       platProxy,
		OAuthSession:        oauthSnap,
		UpdatedAtMs:         nowMs,
	}, nil
}

func (r *Runtime) BroadcastPlatform(platformID string) {
	if r == nil || r.Env == nil {
		return
	}
	if snap, err := r.BuildPlatformSnapshot(context.Background(), platformID); err == nil {
		r.Env.Broadcast("ai.platform.updated", snap)
	}
}

func (r *Runtime) BroadcastOverview() {
	if r == nil {
		return
	}
	r.BroadcastOverviewWith(r.BuildOverview(context.Background()))
}

func (r *Runtime) BroadcastOverviewWith(ov spi.OverviewSnapshot) {
	if r.Env != nil {
		r.Env.Broadcast("ai.overview.updated", ov)
	}
	r.taskbarMu.RLock()
	obs := r.taskbarObserver
	r.taskbarMu.RUnlock()
	if obs != nil {
		obs(r.buildTaskbarQuotaForOverview(context.Background(), ov))
	}
}

// --- 核心业务编排：刷新、切号、本地导入 ---

func (r *Runtime) RefreshAccount(ctx context.Context, platformID, accountID string, force bool) error {
	_, err := r.refreshAccountInternal(ctx, platformID, accountID, force, false)
	return err
}

// RefreshAccountImmediate 立即刷新单个指定账号并单次构建返回最新平台快照，
// 跳过非强制飞行合并，并将次级用量同步与全平台总览广播异步化以消除手动刷新延迟。
func (r *Runtime) RefreshAccountImmediate(ctx context.Context, platformID, accountID string, force bool) (spi.PlatformSnapshot, error) {
	return r.refreshAccountInternal(ctx, platformID, accountID, force, true)
}

func (r *Runtime) refreshAccountInternal(ctx context.Context, platformID, accountID string, force, returnSnap bool) (spi.PlatformSnapshot, error) {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	plug, ok := r.Plugin(plat)
	if !ok {
		return spi.PlatformSnapshot{}, fmt.Errorf("未注册的 AI 平台: %s", plat)
	}
	key := plat + ":" + accountID
	if force {
		key += ":force"
	}
	var builtSnap spi.PlatformSnapshot
	var hasSnap bool
	err := r.Env.DoSingleFlight(ctx, key, func() error {
		mu := r.Env.LockForAccount(plat, accountID)
		mu.Lock()

		acc, found, err := r.Repo.GetAccount(ctx, plat, accountID)
		if err != nil {
			mu.Unlock()
			return err
		}
		if !found {
			mu.Unlock()
			return errors.New("账号不存在")
		}
		prevQuota := append(json.RawMessage(nil), acc.Quota...)
		prevAnchor := acc.LastRefreshedAt

		proxyCtx := r.Proxy.WithAccountProxy(ctx, plat, acc.ID)
		mut, refErr := plug.RefreshAccount(proxyCtx, acc, force)
		if refErr != nil {
			msg := refErr.Error()
			_, _ = r.Repo.ApplyAccountMutation(ctx, plat, acc.ID, spi.AccountMutation{QuotaError: &msg})
			mu.Unlock()
			if force || returnSnap {
				r.BroadcastPlatform(plat)
				r.spawnBg(func(_ context.Context) { r.BroadcastOverview() })
			} else {
				r.NotifyPlatformChanged(plat)
			}
			return refErr
		}
		updated, saveErr := r.Repo.ApplyAccountMutation(ctx, plat, acc.ID, mut)
		mu.Unlock()
		if saveErr != nil {
			return saveErr
		}
		if force || returnSnap {
			if snap, sErr := r.BuildPlatformSnapshot(ctx, plat); sErr == nil {
				builtSnap = snap
				hasSnap = true
				if r.Env != nil {
					r.Env.Broadcast("ai.platform.updated", snap)
				}
			}
			r.spawnBg(func(bgCtx context.Context) {
				if bgCtx.Err() != nil {
					return
				}
				r.Usage.OnQuotaUpdated(bgCtx, plat, updated, prevQuota, prevAnchor)
				if bgCtx.Err() != nil {
					return
				}
				r.BroadcastOverview()
			})
			return nil
		}
		r.Usage.OnQuotaUpdated(ctx, plat, updated, prevQuota, prevAnchor)
		r.NotifyPlatformChanged(plat)
		return nil
	})
	if err != nil {
		return spi.PlatformSnapshot{}, err
	}
	if !returnSnap {
		return spi.PlatformSnapshot{}, nil
	}
	if hasSnap {
		return builtSnap, nil
	}
	return r.BuildPlatformSnapshot(ctx, plat)
}

func (r *Runtime) TriggerRefreshAll(ctx context.Context, scope string) {
	sc := strings.ToLower(strings.TrimSpace(scope))
	nowMs := time.Now().UnixMilli()
	var targets []automation.RefreshTarget
	for _, plug := range r.AllPlugins() {
		plat := plug.Descriptor().ID
		if sc != "" && sc != "all" && sc != plat {
			continue
		}
		accs, _ := r.Repo.ListAccounts(ctx, plat)
		rf, hasFilter := plug.(spi.RefreshFilterCapable)
		for _, a := range accs {
			proj := plug.ProjectAccount(a, nowMs)
			if !proj.CanRefresh {
				continue
			}
			if hasFilter && !rf.ShouldAutoRefreshAccount(ctx, a, true) {
				continue
			}
			targets = append(targets, automation.RefreshTarget{
				Platform:  plat,
				AccountID: a.ID,
				Label:     spi.NonEmptyOr(proj.Title, spi.NonEmptyOr(a.DisplayName, a.Identity)),
			})
		}
	}
	r.Automation.LaunchAsyncRefreshTargets("refresh_all", targets, true)
}

func (r *Runtime) SwitchAccount(ctx context.Context, platformID, accountID string, opts spi.SwitchOptions) (spi.SwitchResult, error) {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	plug, ok := r.Plugin(plat)
	if !ok {
		return spi.SwitchResult{}, fmt.Errorf("未注册的 AI 平台: %s", plat)
	}
	swMu := r.Env.LockForPlatformSwitch(plat)
	swMu.Lock()
	defer swMu.Unlock()

	acc, found, err := r.Repo.GetAccount(ctx, plat, accountID)
	if err != nil {
		return spi.SwitchResult{}, err
	}
	if !found {
		return spi.SwitchResult{}, errors.New("目标账号不存在")
	}
	opts.Platform = plat
	opts.AccountID = acc.ID
	if opts.Trigger == "" {
		opts.Trigger = "manual"
	}

	res, err := plug.SwitchAccount(ctx, acc, opts)
	if err != nil {
		return spi.SwitchResult{}, err
	}
	_ = r.Repo.SetActiveAccountID(ctx, plat, acc.ID)
	_ = r.Repo.TouchLastSwitched(ctx, plat, acc.ID)
	if r.Automation != nil && r.Automation.Safety != nil {
		label := spi.NonEmptyOr(res.AccountLabel, spi.NonEmptyOr(acc.DisplayName, acc.Identity))
		r.Automation.Safety.RecordHistory(ctx, spi.SwitchHistoryEntry{
			Platform:      plat,
			AccountID:     acc.ID,
			AccountLabel:  label,
			Trigger:       spi.NonEmptyOr(opts.Trigger, "manual"),
			WrittenTarget: res.WrittenTarget,
			SnapshotID:    res.SnapshotID,
			CreatedAt:     time.Now().UnixMilli(),
		})
	}
	if uc, ok := plug.(spi.UsageCapable); ok {
		accs, _ := r.Repo.ListAccounts(ctx, plat)
		scope := plat
		if acc.PartitionKey != "" {
			scope = acc.PartitionKey
		}
		r.RecordUsageTimeline(scope, uc.UsageAccountKey(acc), time.Now().UnixMilli(), len(accs))
	}
	r.InvalidateReconcileCache()
	r.NotifyPlatformChanged(plat)
	return res, nil
}

func (r *Runtime) ImportLocal(ctx context.Context, platformID, target string) ([]spi.StoredAccount, error) {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	plug, ok := r.Plugin(plat)
	if !ok {
		return nil, fmt.Errorf("未注册的 AI 平台: %s", plat)
	}
	cmds, err := plug.ImportLocal(ctx, target)
	if err != nil {
		return nil, err
	}
	out := make([]spi.StoredAccount, 0, len(cmds))
	for _, cmd := range cmds {
		cmd.Platform = plat
		acc, _, uErr := r.Repo.UpsertAccount(ctx, cmd)
		if uErr == nil {
			out = append(out, acc)
		}
	}
	r.InvalidateReconcileCache()
	r.NotifyPlatformChanged(plat)
	return out, nil
}

func (r *Runtime) ImportAllLocal(ctx context.Context) (spi.OverviewSnapshot, int) {
	imported := 0
	for _, plug := range r.AllPlugins() {
		plat := plug.Descriptor().ID
		cmds, err := plug.ImportLocal(ctx, "")
		if err != nil || len(cmds) == 0 {
			continue
		}
		for _, cmd := range cmds {
			cmd.Platform = plat
			if _, _, uErr := r.Repo.UpsertAccount(ctx, cmd); uErr == nil {
				imported++
			}
		}
	}
	r.InvalidateReconcileCache()
	ov := r.BuildOverview(ctx)
	r.BroadcastOverviewWith(ov)
	for _, plug := range r.AllPlugins() {
		r.BroadcastPlatform(plug.Descriptor().ID)
	}
	return ov, imported
}
