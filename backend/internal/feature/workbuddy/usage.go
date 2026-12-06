package workbuddy

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/ai/usage"
	"mote/backend/internal/core/persistence"
)

var (
	reWBLogTS    = regexp.MustCompile(`(20\d{2}-\d{2}-\d{2}[T ]\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:?\d{2})?)`)
	reWBLogModel = regexp.MustCompile(`(?i)(?:model["'=:\s]+)([a-z0-9._-]+)`)
)

type wbFileCacheEntry struct {
	Stamp  string           `json:"stamp"`
	Events []spi.UsageEvent `json:"events"`
}

type wbUsageScanner struct {
	mu       sync.Mutex
	cacheDir string
	loaded   bool
	files    map[string]wbFileCacheEntry
	lastScan int64
	cached   []spi.UsageEvent
	found    bool
}

func newWBUsageScanner(cacheDir string) *wbUsageScanner {
	return &wbUsageScanner{cacheDir: cacheDir, files: map[string]wbFileCacheEntry{}}
}

func (p *Plugin) UsageCapabilities() spi.UsageCapabilities {
	return spi.UsageCapabilities{
		Platform: PlatformID, Mode: "token_full", SourceKind: "local", SourceLabel: "WorkBuddy 本地 JSONL 与日志",
		HasCacheMetrics: true, HasLatencyMetrics: true, HasErrorEvents: true, HasPricingTable: true, CanManualSync: true,
		DataSourceHint: "增量解析 ~/.workbuddy/projects/**/*.jsonl 与本地 429 限频日志",
	}
}

func (p *Plugin) PricingRates() []spi.PricingRate { return usage.DefaultStandardLLMRates() }

func (p *Plugin) UsageAccountKey(acc spi.StoredAccount) string {
	pl := decodePayload(acc)
	return strings.ToLower(strings.TrimSpace(spi.NonEmptyOr(acc.Identity, spi.NonEmptyOr(pl.Nickname, pl.UID))))
}

func (p *Plugin) ScanOrFetchEvents(ctx context.Context, req spi.UsageScanReq) (spi.UsageScanResult, error) {
	if p.scanner == nil || p.svc.Host == nil {
		return spi.UsageScanResult{SyncStatus: "ok"}, nil
	}
	home, appData := p.svc.Host.HomeDir(), p.svc.Host.AppDataDir()
	jsonlDirs := []string{
		filepath.Join(home, ".workbuddy", "projects"),
		filepath.Join(home, ".workbuddy-ai", "projects"),
		filepath.Join(home, ".codebuddy", "projects"),
	}
	logDirs := []string{
		filepath.Join(home, ".workbuddy", "logs"),
		filepath.Join(home, ".workbuddy-ai", "logs"),
		filepath.Join(appData, "WorkBuddy", "logs"),
	}
	events, found := p.scanner.scan(jsonlDirs, logDirs, req.ForceReparseAll || req.BypassThrottle)
	activeKey := ""
	if p.svc.Store != nil {
		if aid := p.svc.Store.GetActiveAccountID(ctx); aid != "" {
			if a, ok, _ := p.svc.Store.GetAccount(ctx, aid); ok {
				activeKey = p.UsageAccountKey(a)
			}
		}
	}
	for i := range events {
		if events[i].AccountEmail == "" {
			if p.svc.Events != nil {
				events[i].AccountEmail = p.svc.Events.LookupUsageTimeline(PlatformID, events[i].TimestampMs)
			}
			if events[i].AccountEmail == "" {
				events[i].AccountEmail = activeKey
			}
		}
	}
	return spi.UsageScanResult{Events: events, FoundLocal: found, SyncStatus: "ok"}, nil
}

func (s *wbUsageScanner) scan(jsonlDirs, logDirs []string, force bool) ([]spi.UsageEvent, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.loaded && s.cacheDir != "" {
		s.loaded = true
		if raw, err := os.ReadFile(filepath.Join(s.cacheDir, "wb_usage_cache_v1.json")); err == nil {
			_ = json.Unmarshal(raw, &s.files)
		}
	}
	nowMs := time.Now().UnixMilli()
	if !force && s.lastScan > 0 && nowMs-s.lastScan < 15000 && s.cached != nil {
		return append([]spi.UsageEvent(nil), s.cached...), s.found
	}
	active := map[string]bool{}
	unique := map[string]spi.UsageEvent{}
	changed, found := false, false
	walk := func(dirs []string, isLog bool) {
		for _, dir := range dirs {
			_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return nil
				}
				low := strings.ToLower(d.Name())
				if isLog && !strings.HasSuffix(low, ".log") && !strings.HasSuffix(low, ".txt") {
					return nil
				}
				if !isLog && !strings.HasSuffix(low, ".jsonl") {
					return nil
				}
				if !isLog {
					found = true
				}
				key := strings.ToLower(filepath.ToSlash(path))
				if isLog {
					key = "log:" + key
				}
				active[key] = true
				st, sErr := os.Stat(path)
				if sErr != nil {
					return nil
				}
				stamp := fmt.Sprintf("%d:%d", st.ModTime().UnixMilli(), st.Size())
				cached, ok := s.files[key]
				var evs []spi.UsageEvent
				if force || !ok || cached.Stamp != stamp {
					if isLog {
						evs = parseWBRateLimitLog(path)
					} else {
						evs = parseWBJSONL(path)
					}
					s.files[key] = wbFileCacheEntry{Stamp: stamp, Events: evs}
					changed = true
				} else {
					evs = cached.Events
				}
				for _, ev := range evs {
					unique[ev.ID] = ev
				}
				return nil
			})
		}
	}
	walk(jsonlDirs, false)
	walk(logDirs, true)
	for k := range s.files {
		if !active[k] {
			delete(s.files, k)
			changed = true
		}
	}
	all := make([]spi.UsageEvent, 0, len(unique))
	for _, ev := range unique {
		all = append(all, ev)
	}
	sort.Slice(all, func(i, j int) bool { return all[i].TimestampMs > all[j].TimestampMs })
	if changed && s.cacheDir != "" {
		_ = os.MkdirAll(s.cacheDir, 0o700)
		if b, err := json.Marshal(s.files); err == nil {
			_ = persistence.AtomicWriteFile(filepath.Join(s.cacheDir, "wb_usage_cache_v1.json"), b, 0o600)
		}
	}
	s.cached, s.found, s.lastScan = all, found, nowMs
	return append([]spi.UsageEvent(nil), all...), found
}

func parseWBJSONL(path string) []spi.UsageEvent {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	convID := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	proj := filepath.Base(filepath.Dir(path))
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	var out []spi.UsageEvent
	seen := map[string]bool{}
	lineNo := 0
	for sc.Scan() {
		lineNo++
		trimmed := bytes.TrimSpace(sc.Bytes())
		if len(trimmed) == 0 || trimmed[0] != '{' {
			continue
		}
		var doc map[string]any
		if json.Unmarshal(trimmed, &doc) != nil {
			continue
		}
		u, _ := doc["usage"].(map[string]any)
		if u == nil {
			if msg, ok := doc["message"].(map[string]any); ok {
				u, _ = msg["usage"].(map[string]any)
			}
		}
		if u == nil {
			continue
		}
		inRaw, _ := parseJSONFloat(u, "input_tokens", "prompt_tokens")
		cRead, _ := parseJSONFloat(u, "cache_read_input_tokens", "cached_tokens")
		cCreate, _ := parseJSONFloat(u, "cache_creation_input_tokens")
		outRaw, _ := parseJSONFloat(u, "output_tokens", "completion_tokens")
		inTok, crTok, outTok := max(int64(0), int64(inRaw+cCreate)), max(int64(0), int64(cRead)), max(int64(0), int64(outRaw))
		if inTok == 0 && crTok == 0 && outTok == 0 {
			continue
		}
		msgID := hostenv.FirstString(doc, "requestId", "uuid")
		if msg, ok := doc["message"].(map[string]any); ok {
			msgID = spi.NonEmptyOr(hostenv.FirstString(msg, "id"), msgID)
		}
		if msgID != "" {
			if seen[msgID] {
				continue
			}
			seen[msgID] = true
		}
		tsMs := hostenv.ParseTimestampMs(doc["timestamp"])
		if tsMs <= 0 {
			tsMs = time.Now().UnixMilli()
		}
		modelName := hostenv.FirstString(doc, "model", "modelId")
		if msg, ok := doc["message"].(map[string]any); ok {
			modelName = spi.NonEmptyOr(hostenv.FirstString(msg, "model"), modelName)
		}
		var hitPct *float64
		if tot := inTok + crTok; tot > 0 {
			v := math.Round((float64(crTok)/float64(tot)*100)*10) / 10
			hitPct = &v
		}
		out = append(out, spi.UsageEvent{
			ID: fmt.Sprintf("wb:%s:%s", convID, spi.NonEmptyOr(msgID, strconv.Itoa(lineNo))),
			ConversationID: convID, StepIndex: lineNo, ProjectName: proj, TimestampMs: tsMs,
			Model: spi.NonEmptyOr(modelName, "auto"), InputTokens: inTok, CacheReadTokens: crTok, OutputTokens: outTok,
			CacheHitPercent: hitPct, Status: "success",
		})
	}
	return out
}

func parseWBRateLimitLog(path string) []spi.UsageEvent {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	if len(raw) > 2*1024*1024 {
		raw = raw[len(raw)-2*1024*1024:]
	}
	var out []spi.UsageEvent
	base := filepath.Base(path)
	for i, line := range strings.Split(string(raw), "\n") {
		low := strings.ToLower(line)
		if !strings.Contains(low, "429") && !strings.Contains(low, "rate limit") && !strings.Contains(low, "too many requests") {
			continue
		}
		m := reWBLogTS.FindStringSubmatch(line)
		if len(m) != 2 {
			continue
		}
		tsMs := parseWBDateMs(m[1])
		if tsMs <= 0 {
			continue
		}
		modelName := "workbuddy"
		if mm := reWBLogModel.FindStringSubmatch(line); len(mm) == 2 {
			modelName = mm[1]
		}
		msg := strings.TrimSpace(line)
		if len(msg) > 260 {
			msg = msg[:260] + "..."
		}
		out = append(out, spi.UsageEvent{
			ID: fmt.Sprintf("wb:log:%s:%d:%d", base, tsMs, i+1), ConversationID: "log:" + base,
			StepIndex: i + 1, TimestampMs: tsMs, Model: modelName, Kind: "rate_limit", Status: "error", Error: msg,
		})
	}
	return out
}

func (p *Plugin) BuildAccountUsageSummary(_ context.Context, acc spi.StoredAccount, events []spi.UsageEvent, rates []spi.PricingRate, pricingMode string, nowMs int64) spi.AccountUsageSummary {
	key := p.UsageAccountKey(acc)
	q := decodeQuota(acc)
	sum := spi.AccountUsageSummary{
		AccountID: acc.ID, AccountKey: key, Email: acc.Identity, WindowStatus: "active",
		WindowStartMs: nowMs - 30*24*60*60*1000, MetricMode: "usd_spent_only", SyncStatus: "ok",
	}
	if q != nil {
		sum.Tier = q.PlanBadge
		var used, total float64
		for _, g := range q.Groups {
			used += g.Used
			total += g.Total
		}
		if total > 0 {
			sum.CreditsUsed, sum.CreditsTotal = &used, &total
		}
	}
	var mine []spi.UsageEvent
	for _, ev := range events {
		if strings.EqualFold(ev.AccountEmail, key) && ev.TimestampMs >= sum.WindowStartMs {
			mine = append(mine, ev)
			sum.RequestCount++
			if ev.Status == "error" {
				sum.ErrorCount++
			} else {
				sum.SuccessCount++
			}
			sum.InputTokens += ev.InputTokens
			sum.CacheReadTokens += ev.CacheReadTokens
			sum.OutputTokens += ev.OutputTokens
			sum.TotalTokens += ev.InputTokens + ev.CacheReadTokens + ev.OutputTokens
			if c, ok := usage.EstimateEventCost(ev, rates, pricingMode); ok {
				sum.CostUsd += c
			}
		}
	}
	sum.CacheSavingsUsd = usage.EstimateCacheSavings(mine, rates, pricingMode)
	return sum
}

func (p *Plugin) OnQuotaUpdated(_ context.Context, _ spi.StoredAccount, _ json.RawMessage, _ int64) {}
func (p *Plugin) CreditsLedger(_ context.Context, _ string) []spi.CreditsDeltaEntry                 { return nil }
func (p *Plugin) SmartRefreshTelemetry() *spi.SmartRefreshStatus                                    { return nil }
