package usage

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/core/persistence"

	"mote/backend/internal/feature/aihub/model"
)

const (
	cursorUsageSyncCooldownMs = 180 * 1000
	cursorUsageMaxPages       = 4
	cursorUsagePageSize       = 100
)

// cursorUsageFetcher 三路回退按需同步 Cursor 云端明细（V2 Billing -> Filtered Events -> CSV）并本地归档。
type cursorUsageFetcher struct {
	mu       sync.RWMutex
	path     string
	accounts map[string]cloudUsageAccountCache
}

func newCursorUsageFetcher(cacheDir string) *cursorUsageFetcher {
	p := ""
	if cacheDir != "" {
		p = filepath.Join(cacheDir, "cursor_usage_archive_v1.json")
	}
	f := &cursorUsageFetcher{
		path:     p,
		accounts: make(map[string]cloudUsageAccountCache),
	}
	f.loadFromDisk()
	return f
}

func cursorAccountUsageKey(acc model.StoredCursorAccount) string {
	return normalizePlatformAccountKey(model.NonEmptyOr(acc.Email, model.NonEmptyOr(acc.Name, model.NonEmptyOr(acc.AuthID, acc.ID))))
}

func (f *cursorUsageFetcher) loadFromDisk() {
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

func (f *cursorUsageFetcher) saveLocked() {
	if f.path == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(f.path), 0o700)
	if b, err := json.Marshal(cloudUsageDiskStore{Version: 1, Accounts: f.accounts}); err == nil {
		_ = persistence.AtomicWriteFile(f.path, b, 0o600)
	}
}

func (f *cursorUsageFetcher) CachedEvents() []model.AGUsageEvent {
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

func (f *cursorUsageFetcher) AccountStatus(accountID string) (string, string) {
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
	return "cloud_unfetched", "点击同步按钮拉取 Cursor 云端用量明细"
}

func (f *cursorUsageFetcher) SyncAccount(ctx context.Context, e *Engine, acc model.StoredCursorAccount, force bool) error {
	nowMs := time.Now().UnixMilli()
	f.mu.RLock()
	prev := f.accounts[acc.ID]
	f.mu.RUnlock()
	if !force && prev.LastSyncAt > 0 && nowMs-prev.LastSyncAt < cursorUsageSyncCooldownMs {
		return nil
	}
	accessTok := strings.TrimSpace(e.env.OpenSecret(acc.AccessTokenSealed))
	cookie := cursorSessionCookieHeader(accessTok)
	if cookie == "" {
		return nil
	}
	acctKey := cursorAccountUsageKey(acc)
	startMs := nowMs - 30*24*3600*1000
	if acc.Quota != nil && acc.Quota.AllowanceResetAt > nowMs {
		span := int64(30 * 24 * 3600 * 1000)
		if acc.Quota.AllowancePeriod == "weekly" {
			span = agSevenDaysMs
		}
		if cand := acc.Quota.AllowanceResetAt - span; cand < startMs {
			startMs = cand
		}
	}

	var fetched []model.AGUsageEvent
	var errs []string
	succeeded := false

	// 路线 1: Dashboard V2 query-billing-items
	if evs, ok, err := fetchCursorBillingItemsV2(ctx, e, cookie, acc.ID, acctKey, startMs, nowMs); err == nil && ok {
		fetched = evs
		succeeded = true
	} else if err != nil {
		errs = append(errs, "V2:"+err.Error())
	}

	// 路线 2: get-filtered-usage-events
	if !succeeded || len(fetched) == 0 {
		if evs, ok, err := fetchCursorFilteredUsageEvents(ctx, e, cookie, acc.ID, acctKey, startMs, nowMs); err == nil && ok {
			if len(evs) > 0 || !succeeded {
				fetched = evs
				succeeded = true
			}
		} else if err != nil {
			errs = append(errs, "Events:"+err.Error())
		}
	}

	// 路线 3: export-usage-events-csv（tokscale 实测回退通道）
	if !succeeded || len(fetched) == 0 {
		if evs, ok, err := fetchCursorUsageCSV(ctx, e, cookie, acc.ID, acctKey, startMs, nowMs); err == nil && ok {
			if len(evs) > 0 || !succeeded {
				fetched = evs
				succeeded = true
			}
		} else if err != nil {
			errs = append(errs, "CSV:"+err.Error())
		}
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	existing := f.accounts[acc.ID]
	merged := mergeArchivedCloudEvents(existing.Events, fetched, nowMs-agArchiveRetentionMs)
	status := "ready"
	hint := ""
	if !succeeded {
		if len(merged) == 0 {
			status = "cloud_unavailable"
		}
		hint = "Cursor 云端明细暂不可用（已兜底展示官方周期账单）：" + strings.Join(errs, " / ")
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
	if !succeeded && len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

func fetchCursorBillingItemsV2(ctx context.Context, e *Engine, cookie, accID, acctKey string, startMs, endMs int64) ([]model.AGUsageEvent, bool, error) {
	u, err := url.Parse(strings.TrimRight(e.host.CursorWebBase(), "/") + "/api/dashboard/v2/query-billing-items")
	if err != nil {
		return nil, false, err
	}
	q := u.Query()
	q.Set("scope", "user")
	q.Set("startTime", time.UnixMilli(startMs).UTC().Format(time.RFC3339))
	q.Set("endTime", time.UnixMilli(endMs).UTC().Format(time.RFC3339))
	q.Set("pageSize", strconv.Itoa(cursorUsagePageSize))
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("Cookie", cookie)
	req.Header.Set("Accept", "application/json")
	resp, err := e.env.HTTPClient.Do(req)
	if err != nil {
		return nil, false, err
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	_ = resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, false, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if isLikelyHTMLBody(raw) {
		return nil, false, errors.New("CF/HTML")
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil || doc == nil {
		return nil, false, errors.New("invalid JSON")
	}
	items := extractCursorEventObjects(doc)
	if len(items) == 0 {
		// 空对象 {} 时允许回退下一路由
		if len(doc) == 0 {
			return nil, false, nil
		}
		return nil, true, nil
	}
	return parseCursorEventObjects(items, accID, acctKey, endMs), true, nil
}

func fetchCursorFilteredUsageEvents(ctx context.Context, e *Engine, cookie, accID, acctKey string, startMs, endMs int64) ([]model.AGUsageEvent, bool, error) {
	endpoint := strings.TrimRight(e.host.CursorWebBase(), "/") + "/api/dashboard/get-filtered-usage-events"
	var all []model.AGUsageEvent
	for page := 1; page <= cursorUsageMaxPages; page++ {
		body, _ := json.Marshal(map[string]any{
			"startDate": strconv.FormatInt(startMs, 10),
			"endDate":   strconv.FormatInt(endMs, 10),
			"page":      page,
			"pageSize":  cursorUsagePageSize,
		})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
		if err != nil {
			return nil, false, err
		}
		req.Header.Set("Cookie", cookie)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		resp, err := e.env.HTTPClient.Do(req)
		if err != nil {
			return nil, false, err
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		_ = resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, false, fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		if isLikelyHTMLBody(raw) {
			return nil, false, errors.New("CF/HTML")
		}
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil || doc == nil {
			return nil, false, errors.New("invalid JSON")
		}
		items := extractCursorEventObjects(doc)
		if len(items) == 0 {
			if page == 1 && len(doc) == 0 {
				return nil, false, nil
			}
			break
		}
		all = append(all, parseCursorEventObjects(items, accID, acctKey, endMs)...)
		if len(items) < cursorUsagePageSize {
			break
		}
	}
	return all, true, nil
}

func fetchCursorUsageCSV(ctx context.Context, e *Engine, cookie, accID, acctKey string, startMs, endMs int64) ([]model.AGUsageEvent, bool, error) {
	u, err := url.Parse(strings.TrimRight(e.host.CursorWebBase(), "/") + "/api/dashboard/export-usage-events-csv")
	if err != nil {
		return nil, false, err
	}
	q := u.Query()
	q.Set("startDate", strconv.FormatInt(startMs, 10))
	q.Set("endDate", strconv.FormatInt(endMs, 10))
	q.Set("strategy", "tokens")
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("Cookie", cookie)
	req.Header.Set("Accept", "text/csv, text/plain, */*")
	resp, err := e.env.HTTPClient.Do(req)
	if err != nil {
		return nil, false, err
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	_ = resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, false, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if isLikelyHTMLBody(raw) {
		return nil, false, errors.New("CF/HTML")
	}
	evs, ok := parseCursorUsageCSVBytes(raw, accID, acctKey)
	return evs, ok, nil
}

func isLikelyHTMLBody(raw []byte) bool {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return false
	}
	lower := strings.ToLower(string(trimmed[:minInt(len(trimmed), 64)]))
	return strings.HasPrefix(lower, "<!doctype html") || strings.HasPrefix(lower, "<html")
}

func extractCursorEventObjects(doc map[string]any) []map[string]any {
	for _, k := range []string{"usageEventsDisplay", "events", "items", "billingItems", "data"} {
		if arr, ok := doc[k].([]any); ok {
			out := make([]map[string]any, 0, len(arr))
			for _, it := range arr {
				if m, ok := it.(map[string]any); ok {
					out = append(out, m)
				}
			}
			return out
		}
	}
	return nil
}

func parseCursorEventObjects(items []map[string]any, accID, acctKey string, fallbackMs int64) []model.AGUsageEvent {
	out := make([]model.AGUsageEvent, 0, len(items))
	for i, m := range items {
		tsMs := parseTraeTimestampMs(m["timestamp"])
		if tsMs <= 0 {
			tsMs = parseTraeTimestampMs(m["createdAt"])
		}
		if tsMs <= 0 {
			tsMs = fallbackMs
		}
		modelName := model.NonEmptyOr(firstString(m, "model", "modelName", "modelIntent"), "auto")
		kind := firstString(m, "kind", "billingKind")
		tokObj, _ := m["tokenUsage"].(map[string]any)
		if tokObj == nil {
			tokObj, _ = m["tokens"].(map[string]any)
		}
		var inTok, cacheRead, outTok int64
		if tokObj != nil {
			vIn, _ := anyFloat(tokObj["inputTokens"])
			if vIn == 0 {
				vIn, _ = anyFloat(tokObj["input"])
			}
			vCR, _ := anyFloat(tokObj["cacheReadTokens"])
			if vCR == 0 {
				vCR, _ = anyFloat(tokObj["cacheRead"])
			}
			vCW, _ := anyFloat(tokObj["cacheWriteTokens"])
			if vCW == 0 {
				vCW, _ = anyFloat(tokObj["cacheWrite"])
			}
			vOut, _ := anyFloat(tokObj["outputTokens"])
			if vOut == 0 {
				vOut, _ = anyFloat(tokObj["output"])
			}
			inTok = maxInt64(0, int64(vIn)+int64(vCW))
			cacheRead = maxInt64(0, int64(vCR))
			outTok = maxInt64(0, int64(vOut))
		}
		var costPtr *float64
		if cents, ok := anyFloat(m["chargedCents"]); ok && cents > 0 {
			usd := cents / 100.0
			costPtr = &usd
		} else if cents, ok := anyFloat(m["totalCents"]); ok && cents > 0 {
			usd := cents / 100.0
			costPtr = &usd
		} else if tokObj != nil {
			if cents, ok := anyFloat(tokObj["totalCents"]); ok && cents > 0 {
				usd := cents / 100.0
				costPtr = &usd
			}
		}
		if inTok == 0 && cacheRead == 0 && outTok == 0 && costPtr == nil {
			continue
		}
		totalIn := inTok + cacheRead
		var hitPct *float64
		if totalIn > 0 {
			v := math.Round((float64(cacheRead)/float64(totalIn)*100.0)*10) / 10
			hitPct = &v
		}
		evID := fmt.Sprintf("cursor:%s:%d:%s:%d:%d", accID, tsMs, modelName, outTok, i)
		out = append(out, model.AGUsageEvent{
			ID:              evID,
			ConversationID:  "cursor:" + accID,
			StepIndex:       i + 1,
			TimestampMs:     tsMs,
			Model:           modelName,
			Kind:            kind,
			AccountEmail:    acctKey,
			InputTokens:     inTok,
			CacheReadTokens: cacheRead,
			OutputTokens:    outTok,
			CacheHitPercent: hitPct,
			CostUsd:         costPtr,
			Status:          "success",
		})
	}
	return out
}

func parseCursorUsageCSVBytes(raw []byte, accID, acctKey string) ([]model.AGUsageEvent, bool) {
	r := csv.NewReader(bytes.NewReader(raw))
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil || len(rows) == 0 {
		return nil, false
	}
	header := make(map[string]int, len(rows[0]))
	for i, col := range rows[0] {
		header[strings.ToLower(strings.TrimSpace(strings.TrimPrefix(col, "\ufeff")))] = i
	}
	findCol := func(names ...string) int {
		for _, n := range names {
			if idx, ok := header[n]; ok {
				return idx
			}
		}
		return -1
	}
	dateCol := findCol("date", "timestamp")
	kindCol := findCol("kind")
	modelCol := findCol("model")
	inWithCWCol := findCol("input (w/ cache write)", "input with cache write")
	inNoCWCol := findCol("input (w/o cache write)", "input without cache write", "input", "input tokens")
	cacheReadCol := findCol("cache read", "cache read tokens")
	outCol := findCol("output tokens", "output")
	costCol := findCol("cost", "cost (usd)")
	if dateCol < 0 || modelCol < 0 {
		return nil, false
	}

	cell := func(row []string, idx int) string {
		if idx < 0 || idx >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[idx])
	}
	parseIntCell := func(s string) int64 {
		s = strings.ReplaceAll(strings.TrimSpace(s), ",", "")
		if s == "" || s == "-" {
			return 0
		}
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			return maxInt64(0, n)
		}
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return maxInt64(0, int64(f))
		}
		return 0
	}

	var out []model.AGUsageEvent
	for idx, row := range rows[1:] {
		tsMs := parseTraeTimestampMs(cell(row, dateCol))
		if tsMs <= 0 {
			continue
		}
		modelName := model.NonEmptyOr(cell(row, modelCol), "auto")
		inTok := parseIntCell(cell(row, inNoCWCol)) + parseIntCell(cell(row, inWithCWCol))
		cacheRead := parseIntCell(cell(row, cacheReadCol))
		outTok := parseIntCell(cell(row, outCol))
		var costPtr *float64
		costStr := strings.TrimPrefix(strings.TrimSpace(cell(row, costCol)), "$")
		if v, err := strconv.ParseFloat(costStr, 64); err == nil && v > 0 {
			costPtr = &v
		}
		if inTok == 0 && cacheRead == 0 && outTok == 0 && costPtr == nil {
			continue
		}
		totalIn := inTok + cacheRead
		var hitPct *float64
		if totalIn > 0 {
			v := math.Round((float64(cacheRead)/float64(totalIn)*100.0)*10) / 10
			hitPct = &v
		}
		evID := fmt.Sprintf("cursor-csv:%s:%d:%s:%d:%d", accID, tsMs, modelName, outTok, idx)
		out = append(out, model.AGUsageEvent{
			ID:              evID,
			ConversationID:  "cursor:" + accID,
			StepIndex:       idx + 1,
			TimestampMs:     tsMs,
			Model:           modelName,
			Kind:            cell(row, kindCol),
			AccountEmail:    acctKey,
			InputTokens:     inTok,
			CacheReadTokens: cacheRead,
			OutputTokens:    outTok,
			CacheHitPercent: hitPct,
			CostUsd:         costPtr,
			Status:          "success",
		})
	}
	return out, true
}
