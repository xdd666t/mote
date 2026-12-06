package usage

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/core/persistence"

	"mote/backend/internal/feature/aihub/model"
)

const (
	traeUsageSessionPath    = "/trae/api/v1/pay/query_user_usage_group_by_session"
	traeUsageSyncCooldownMs = 120 * 1000
	traeUsageMaxPages       = 5
	traeUsagePageSize       = 50
)

type cloudUsageAccountCache struct {
	AccountID  string         `json:"accountId"`
	AccountKey string         `json:"accountKey"`
	LastSyncAt int64          `json:"lastSyncAt"`
	SyncStatus string         `json:"syncStatus"` // "ready" | "cloud_unfetched" | "cloud_unavailable"
	SyncHint   string         `json:"syncHint,omitempty"`
	Events     []model.AGUsageEvent `json:"events"`
}

type cloudUsageDiskStore struct {
	Version  int                               `json:"version"`
	Accounts map[string]cloudUsageAccountCache `json:"accounts"`
}

// traeUsageFetcher 按需增量拉取 Trae 云端 query_user_usage_group_by_session 并本地归档 90 天。
type traeUsageFetcher struct {
	mu       sync.RWMutex
	path     string
	accounts map[string]cloudUsageAccountCache
}

func newTraeUsageFetcher(cacheDir string) *traeUsageFetcher {
	p := ""
	if cacheDir != "" {
		p = filepath.Join(cacheDir, "trae_usage_archive_v1.json")
	}
	f := &traeUsageFetcher{
		path:     p,
		accounts: make(map[string]cloudUsageAccountCache),
	}
	f.loadFromDisk()
	return f
}

func traeAccountUsageKey(acc model.StoredTraeAccount) string {
	return normalizePlatformAccountKey(model.NonEmptyOr(acc.Email, model.NonEmptyOr(acc.Nickname, model.NonEmptyOr(acc.UserID, acc.ID))))
}

func (f *traeUsageFetcher) loadFromDisk() {
	if f.path == "" {
		return
	}
	raw, err := readFileLimited(f.path, agMaxSingleCacheBytes)
	if err != nil {
		return
	}
	var disk cloudUsageDiskStore
	if json.Unmarshal(raw, &disk) == nil && disk.Accounts != nil {
		f.accounts = disk.Accounts
	}
}

func (f *traeUsageFetcher) saveLocked() {
	if f.path == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(f.path), 0o700)
	if b, err := json.Marshal(cloudUsageDiskStore{Version: 1, Accounts: f.accounts}); err == nil {
		_ = persistence.AtomicWriteFile(f.path, b, 0o600)
	}
}

func (f *traeUsageFetcher) CachedEvents() []model.AGUsageEvent {
	f.mu.RLock()
	defer f.mu.RUnlock()
	var all []model.AGUsageEvent
	for _, c := range f.accounts {
		all = append(all, c.Events...)
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].TimestampMs != all[j].TimestampMs {
			return all[i].TimestampMs > all[j].TimestampMs
		}
		return all[i].ID < all[j].ID
	})
	return all
}

func (f *traeUsageFetcher) AccountStatus(accountID string) (string, string) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	if c, ok := f.accounts[accountID]; ok {
		if c.SyncStatus != "" {
			return c.SyncStatus, c.SyncHint
		}
		if len(c.Events) > 0 {
			return "ready", ""
		}
	}
	return "cloud_unfetched", "刷新账号或点击手动同步以拉取 Trae 云端会话账单"
}

func (f *traeUsageFetcher) SyncAccount(ctx context.Context, e *Engine, acc model.StoredTraeAccount, force bool) error {
	nowMs := time.Now().UnixMilli()
	f.mu.RLock()
	prev := f.accounts[acc.ID]
	f.mu.RUnlock()
	if !force && prev.LastSyncAt > 0 && nowMs-prev.LastSyncAt < traeUsageSyncCooldownMs {
		return nil
	}
	accessTok := strings.TrimSpace(e.env.OpenSecret(acc.AccessTokenSealed))
	if accessTok == "" {
		return nil
	}
	authRaw := e.host.UnsealJSONMap(acc.AuthRawSealed)
	loginHost := firstString(authRaw, "host", "loginHost")
	origin := e.host.TraeAPIOriginForAccount(acc, loginHost)
	endpoint := strings.TrimRight(origin, "/") + traeUsageSessionPath
	acctKey := traeAccountUsageKey(acc)

	endSec := nowMs / 1000
	startSec := (nowMs - 30*24*3600*1000) / 1000

	var fetched []model.AGUsageEvent
	var lastErr error
	gotValidResp := false

	// 两套参数形态自动适配不同版本 CN / Global 接口
	bodyBuilders := []func(page int) map[string]any{
		func(page int) map[string]any {
			return map[string]any{
				"start_time": startSec,
				"end_time":   endSec,
				"page_size":  traeUsagePageSize,
				"page_num":   page,
			}
		},
		func(page int) map[string]any {
			return map[string]any{
				"usage_type": []int{7},
				"page":       page,
				"page_size":  traeUsagePageSize,
			}
		},
	}

	for _, buildBody := range bodyBuilders {
		fetched = fetched[:0]
		for page := 1; page <= traeUsageMaxPages; page++ {
			resp, err := e.host.PostTraeJSON(ctx, endpoint, accessTok, "Cloud-IDE-JWT", buildBody(page))
			if err != nil {
				lastErr = err
				break
			}
			gotValidResp = true
			items, total := extractTraeUsageSessionItems(resp)
			if len(items) == 0 {
				break
			}
			for idx, item := range items {
				if ev, ok := parseTraeSessionUsageItem(item, acc, acctKey, page, idx, nowMs); ok {
					fetched = append(fetched, ev)
				}
			}
			if len(items) < traeUsagePageSize || (total > 0 && len(fetched) >= total) {
				break
			}
		}
		if len(fetched) > 0 {
			break
		}
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	existing := f.accounts[acc.ID]
	merged := mergeArchivedCloudEvents(existing.Events, fetched, nowMs-agArchiveRetentionMs)
	status := "ready"
	hint := ""
	if !gotValidResp && lastErr != nil {
		if len(merged) == 0 {
			status = "cloud_unavailable"
		}
		hint = "Trae 云端会话账单同步失败：" + lastErr.Error()
	}
	f.accounts[acc.ID] = cloudUsageAccountCache{
		AccountID:  acc.ID,
		AccountKey: acctKey,
		LastSyncAt: nowMs,
		SyncStatus: status,
		SyncHint:   hint,
		Events:     merged,
	}
	f.saveLocked()
	if !gotValidResp {
		return lastErr
	}
	return nil
}

func extractTraeUsageSessionItems(resp map[string]any) ([]map[string]any, int) {
	if resp == nil {
		return nil, 0
	}
	root := resp
	if d, ok := resp["data"].(map[string]any); ok && d != nil {
		root = d
	} else if d, ok := resp["Result"].(map[string]any); ok && d != nil {
		root = d
	}
	var total int
	if t, ok := anyFloat(root["total"]); ok {
		total = int(t)
	}
	var rawList []any
	for _, key := range []string{"user_usage_group_by_sessions", "usage_list", "sessions", "list", "items"} {
		if arr, ok := root[key].([]any); ok {
			rawList = arr
			break
		}
	}
	out := make([]map[string]any, 0, len(rawList))
	for _, it := range rawList {
		if m, ok := it.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out, total
}

func parseTraeSessionUsageItem(item map[string]any, acc model.StoredTraeAccount, acctKey string, page, idx int, nowMs int64) (model.AGUsageEvent, bool) {
	extra, _ := item["extra_info"].(map[string]any)
	if extra == nil {
		extra = item
	}
	inRaw, _ := anyFloat(extra["input_token"])
	if inRaw == 0 {
		inRaw, _ = anyFloat(extra["input_tokens"])
	}
	cacheRead, _ := anyFloat(extra["cache_read_token"])
	if cacheRead == 0 {
		cacheRead, _ = anyFloat(extra["cache_read_tokens"])
	}
	cacheWrite, _ := anyFloat(extra["cache_write_token"])
	if cacheWrite == 0 {
		cacheWrite, _ = anyFloat(extra["cache_write_tokens"])
	}
	outRaw, _ := anyFloat(extra["output_token"])
	if outRaw == 0 {
		outRaw, _ = anyFloat(extra["output_tokens"])
	}

	inN := maxInt64(0, int64(inRaw))
	cRead := maxInt64(0, int64(cacheRead))
	cWrite := maxInt64(0, int64(cacheWrite))
	outN := maxInt64(0, int64(outRaw))

	// Trae 官方 extra_info.input_token 通常包含 cache_read_token，防双算
	uncachedIn := inN
	if cRead > 0 && cRead <= inN {
		uncachedIn = inN - cRead
	}
	if cWrite > 0 && cRead+cWrite <= inN {
		// cache_write 已经含在 input_token 中，保留 uncachedIn
	} else if cWrite > 0 && cRead > inN {
		uncachedIn = inN + cWrite
	}

	dollarVal, _ := anyFloat(item["dollar_float"])
	moneyVal, _ := anyFloat(item["cost_money_float"])
	if moneyVal == 0 {
		moneyVal, _ = anyFloat(item["cost_money"])
	}
	creditsVal, _ := anyFloat(item["credits_float"])
	if creditsVal == 0 {
		creditsVal, _ = anyFloat(item["amount_float"])
	}
	if uncachedIn == 0 && cRead == 0 && outN == 0 && dollarVal <= 0 && creditsVal <= 0 {
		return model.AGUsageEvent{}, false
	}

	tsMs := parseTraeTimestampMs(item["usage_time"])
	if tsMs <= 0 {
		tsMs = parseTraeTimestampMs(item["create_time"])
	}
	if tsMs <= 0 {
		tsMs = parseTraeTimestampMs(item["timestamp"])
	}
	if tsMs <= 0 {
		tsMs = nowMs
	}
	modelName := model.NonEmptyOr(firstString(item, "model_name", "model"), "auto")
	sessID := firstString(item, "session_id", "id")
	evID := fmt.Sprintf("trae:%s:%s:%d:%s:%d", acc.ID, model.NonEmptyOr(sessID, fmt.Sprintf("p%d_%d", page, idx)), tsMs, modelName, outN)

	totalIn := uncachedIn + cRead
	var hitPct *float64
	if totalIn > 0 {
		v := math.Round((float64(cRead)/float64(totalIn)*100.0)*10) / 10
		hitPct = &v
	}

	var costPtr *float64
	isCN := model.IsTraeCNVariant(acc.Variant)
	if !isCN && dollarVal > 0 {
		v := dollarVal
		costPtr = &v
	} else if !isCN && moneyVal > 0 {
		v := moneyVal
		costPtr = &v
	}

	mode := firstString(item, "mode")
	role := model.NonEmptyOr(mode, "session")
	if creditsVal > 0 {
		role = fmt.Sprintf("%.2f Cr", creditsVal)
	}
	return model.AGUsageEvent{
		ID:              evID,
		ConversationID:  model.NonEmptyOr(sessID, evID),
		StepIndex:       idx + 1,
		TimestampMs:     tsMs,
		Model:           modelName,
		Role:            role,
		Kind:            acc.Variant,
		AccountEmail:    acctKey,
		InputTokens:     uncachedIn,
		CacheReadTokens: cRead,
		OutputTokens:    outN,
		CacheHitPercent: hitPct,
		CostUsd:         costPtr,
		Status:          "success",
	}, true
}

func mergeArchivedCloudEvents(existing, incoming []model.AGUsageEvent, cutoffMs int64) []model.AGUsageEvent {
	unique := make(map[string]model.AGUsageEvent, len(existing)+len(incoming))
	for _, ev := range existing {
		if ev.TimestampMs >= cutoffMs {
			unique[ev.ID] = ev
		}
	}
	for _, ev := range incoming {
		if ev.TimestampMs >= cutoffMs || ev.TimestampMs == 0 {
			unique[ev.ID] = ev
		}
	}
	out := make([]model.AGUsageEvent, 0, len(unique))
	for _, ev := range unique {
		out = append(out, ev)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].TimestampMs != out[j].TimestampMs {
			return out[i].TimestampMs > out[j].TimestampMs
		}
		return out[i].ID < out[j].ID
	})
	if len(out) > agArchiveMaxRequests {
		out = out[:agArchiveMaxRequests]
	}
	return out
}
