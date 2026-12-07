package freebies

import (
	"context"
	"sort"
	"strings"
)

// ExportPortableBundle 导出羊毛雷达可跨机移植数据（凭据在加密备份/WebDAV 传输信封内明文封装，恢复时自动用目标机 DPAPI 重封）。
func (rt *Runtime) ExportPortableBundle(ctx context.Context) PortableBundle {
	policy := rt.repo.getPolicy(ctx)
	feeds, _ := rt.repo.listFeeds(ctx)
	offers, _ := rt.repo.listOffers(ctx)
	states, _ := rt.repo.listOfferStates(ctx)
	keys, _ := rt.repo.listVaultKeys(ctx)
	proxies, _ := rt.repo.listProxies(ctx)

	var customFeeds []FeedSource
	for _, f := range feeds {
		if !f.BuiltIn {
			f.ETag = ""
			f.LastModified = ""
			f.LastFetchedAt = 0
			f.LastError = ""
			customFeeds = append(customFeeds, f)
		}
	}
	var customOffers []OfferItem
	for _, o := range offers {
		if o.FeedID == "manual" && o.RemovedAt == 0 {
			customOffers = append(customOffers, o)
		}
	}

	pKeys := make([]PortableVaultKey, 0, len(keys))
	for _, k := range keys {
		plainKey, _ := openString(rt.vault, k.KeySealed)
		pKeys = append(pKeys, PortableVaultKey{
			ID:             k.ID,
			Name:           k.Name,
			Provider:       k.Provider,
			APIStyle:       k.APIStyle,
			BaseURL:        k.BaseURL,
			APIKey:         plainKey,
			FreeModels:     k.FreeModels,
			DailyLimitText: k.DailyLimitText,
			ExpiresAt:      k.ExpiresAt,
			ProxyID:        k.ProxyID,
			LinkedOfferID:  k.LinkedOfferID,
			ProbeURL:       k.ProbeURL,
			Notes:          k.Notes,
			UpdatedAt:      k.UpdatedAt,
		})
	}

	pProxies := make([]PortableProxy, 0, len(proxies))
	for _, p := range proxies {
		plainPwd, _ := openString(rt.vault, p.AuthSealed)
		pProxies = append(pProxies, PortableProxy{
			ID:        p.ID,
			Name:      p.Name,
			Scheme:    p.Scheme,
			Host:      p.Host,
			Port:      p.Port,
			Username:  p.Username,
			Password:  plainPwd,
			Enabled:   p.Enabled,
			UpdatedAt: p.UpdatedAt,
		})
	}

	sort.Slice(pKeys, func(i, j int) bool { return pKeys[i].ID < pKeys[j].ID })
	sort.Slice(pProxies, func(i, j int) bool { return pProxies[i].ID < pProxies[j].ID })

	return PortableBundle{
		Policy:       policy,
		CustomFeeds:  customFeeds,
		CustomOffers: customOffers,
		OfferStates:  states,
		VaultKeys:    pKeys,
		Proxies:      pProxies,
	}
}

// DiffPortableBundle 预测合并或完整覆盖模式下的羊毛雷达变更统计。
func (rt *Runtime) DiffPortableBundle(ctx context.Context, incoming PortableBundle, mode string) (added, updated, kept, removed int) {
	isReplace := strings.EqualFold(strings.TrimSpace(mode), "replace")
	local := rt.ExportPortableBundle(ctx)

	diffIDs := func(localMap map[string]int64, inMap map[string]int64) {
		for id, inTS := range inMap {
			locTS, ok := localMap[id]
			if !ok {
				added++
			} else if isReplace || inTS > locTS {
				updated++
			} else {
				kept++
			}
		}
		for id := range localMap {
			if _, ok := inMap[id]; !ok {
				if isReplace {
					removed++
				} else {
					kept++
				}
			}
		}
	}

	lk, ik := make(map[string]int64), make(map[string]int64)
	for _, x := range local.VaultKeys {
		lk[x.ID] = x.UpdatedAt
	}
	for _, x := range incoming.VaultKeys {
		ik[x.ID] = x.UpdatedAt
	}
	diffIDs(lk, ik)

	lp, ip := make(map[string]int64), make(map[string]int64)
	for _, x := range local.Proxies {
		lp[x.ID] = x.UpdatedAt
	}
	for _, x := range incoming.Proxies {
		ip[x.ID] = x.UpdatedAt
	}
	diffIDs(lp, ip)

	return added, updated, kept, removed
}

// ApplyPortableBundle 执行合并或覆盖恢复，并用本机 DPAPI SecretVault 重新密封所有凭据。
func (rt *Runtime) ApplyPortableBundle(ctx context.Context, incoming PortableBundle, mode string) error {
	isReplace := strings.EqualFold(strings.TrimSpace(mode), "replace")

	if _, err := rt.repo.savePolicy(ctx, incoming.Policy); err != nil {
		return err
	}

	if isReplace {
		if existingKeys, err := rt.repo.listVaultKeys(ctx); err == nil {
			for _, k := range existingKeys {
				_ = rt.repo.deleteVaultKey(ctx, k.ID)
			}
		}
		if existingProxies, err := rt.repo.listProxies(ctx); err == nil {
			for _, p := range existingProxies {
				_ = rt.repo.deleteProxy(ctx, p.ID)
			}
		}
	}

	for _, f := range incoming.CustomFeeds {
		f.BuiltIn = false
		_, _ = rt.repo.upsertFeed(ctx, f)
	}
	for _, o := range incoming.CustomOffers {
		_, _ = rt.repo.upsertCustomOffer(ctx, o)
	}
	for _, st := range incoming.OfferStates {
		_ = rt.repo.upsertOfferState(ctx, st)
	}

	for _, p := range incoming.Proxies {
		if !isReplace {
			if cur, ok, _ := rt.repo.getProxy(ctx, p.ID); ok && cur.UpdatedAt > p.UpdatedAt {
				continue
			}
		}
		rec := ProxyRecord{
			ID: p.ID, Name: p.Name, Scheme: p.Scheme, Host: p.Host, Port: p.Port,
			Username: p.Username, Enabled: p.Enabled, UpdatedAt: p.UpdatedAt,
		}
		if p.Password != "" {
			if sealed, err := sealString(rt.vault, p.Password); err == nil {
				rec.AuthSealed = sealed
				rec.HasPassword = true
			}
		}
		_, _ = rt.repo.saveProxy(ctx, rec)
	}

	for _, k := range incoming.VaultKeys {
		if !isReplace {
			if cur, ok, _ := rt.repo.getVaultKey(ctx, k.ID); ok && cur.UpdatedAt > k.UpdatedAt {
				continue
			}
		}
		rec := VaultKeyRecord{
			ID: k.ID, Name: k.Name, Provider: k.Provider, APIStyle: k.APIStyle,
			BaseURL: k.BaseURL, FreeModels: k.FreeModels, DailyLimitText: k.DailyLimitText,
			ExpiresAt: k.ExpiresAt, ProxyID: k.ProxyID, LinkedOfferID: k.LinkedOfferID,
			ProbeURL: k.ProbeURL, Notes: k.Notes, Status: "unknown", UpdatedAt: k.UpdatedAt,
		}
		if k.APIKey != "" {
			if sealed, err := sealString(rt.vault, k.APIKey); err == nil {
				rec.KeySealed = sealed
				rec.KeyMask = maskSecretKey(k.APIKey)
			}
		}
		_, _ = rt.repo.saveVaultKey(ctx, rec)
	}

	rt.notifyUpdated()
	return nil
}
