package qoder

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/ai/usage"
	"mote/backend/internal/core/persistence"
)

const (
	qoderUsageCacheVersion = 1
	qoderScanMinIntervalMs = 15 * 1000
	qoderArchiveRetMs      = 90 * 24 * 60 * 60 * 1000
	qoderArchiveMaxReqs    = 20000
	qoderMaxJSONLLineBytes = 8 * 1024 * 1024
)

type qoderLocalSource struct {
	Channel string
	DBPath  string
	CLIDir  string
}

type fileEventsEntry struct {
	Stamp  string           `json:"stamp"`
	Events []spi.UsageEvent `json:"events"`
}

// qoderUsageScanner 双源只读增量扫描 Qoder/QoderCN local.db（仅元数据，绝不读正文）与 ~/.qoder/projects JSONL。
type qoderUsageScanner struct {
	mu           sync.Mutex
	cacheDir     string
	loadedDisk   bool
	fileCache    map[string]fileEventsEntry
	archive      []spi.UsageEvent
	lastScanAt   int64
	cachedEvents []spi.UsageEvent
	dirtyDisk    bool
}

func newQoderUsageScanner(cacheDir string) *qoderUsageScanner {
	return &qoderUsageScanner{cacheDir: cacheDir, fileCache: make(map[string]fileEventsEntry)}
}

func (p *Plugin) usageSources() []qoderLocalSource {
	rootFor := func(appName string) string {
		switch runtime.GOOS {
		case "darwin":
			return filepath.Join(p.svc.Host.HomeDir(), "Library", "Application Support", appName)
		case "linux":
			return filepath.Join(p.svc.Host.HomeDir(), ".config", appName)
		default:
			return filepath.Join(p.svc.Host.AppDataDir(), appName)
		}
	}
	return []qoderLocalSource{
		{
			Channel: ChannelGlobal,
			DBPath:  filepath.Join(rootFor("Qoder"), "SharedClientCache", "cache", "db", "local.db"),
			CLIDir:  filepath.Join(p.svc.Host.HomeDir(), ".qoder", "projects"),
		},
		{
			Channel: ChannelCN,
			DBPath:  filepath.Join(rootFor("QoderCN"), "SharedClientCache", "cache", "db", "local.db"),
			CLIDir:  filepath.Join(p.svc.Host.HomeDir(), ".qoder-cn", "projects"),
		},
	}
}

func (s *qoderUsageScanner) loadDiskLocked() {
	if s.loadedDisk || s.cacheDir == "" {
		s.loadedDisk = true
		return
	}
	s.loadedDisk = true
	if raw, err := os.ReadFile(filepath.Join(s.cacheDir, "qoder_events_cache_v1.json")); err == nil {
		var disk struct {
			Version int                        `json:"version"`
			Files   map[string]fileEventsEntry `json:"files"`
		}
		if json.Unmarshal(raw, &disk) == nil && disk.Version == qoderUsageCacheVersion && disk.Files != nil {
			s.fileCache = disk.Files
		}
	}
	if raw, err := os.ReadFile(filepath.Join(s.cacheDir, "qoder_usage_archive_v1.json")); err == nil {
		var archived []spi.UsageEvent
		if json.Unmarshal(raw, &archived) == nil {
			s.archive = archived
		}
	}
}

func (s *qoderUsageScanner) flushDiskLocked() {
	if s.cacheDir == "" || !s.dirtyDisk {
		return
	}
	_ = os.MkdirAll(s.cacheDir, 0o700)
	if b, err := json.Marshal(struct {
		Version int                        `json:"version"`
		Files   map[string]fileEventsEntry `json:"files"`
	}{Version: qoderUsageCacheVersion, Files: s.fileCache}); err == nil {
		_ = persistence.AtomicWriteFile(filepath.Join(s.cacheDir, "qoder_events_cache_v1.json"), b, 0o600)
	}
	if b, err := json.Marshal(s.archive); err == nil {
		_ = persistence.AtomicWriteFile(filepath.Join(s.cacheDir, "qoder_usage_archive_v1.json"), b, 0o600)
	}
	s.dirtyDisk = false
}

func (s *qoderUsageScanner) Scan(sources []qoderLocalSource, force bool) []spi.UsageEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadDiskLocked()

	nowMs := time.Now().UnixMilli()
	if !force && s.lastScanAt > 0 && nowMs-s.lastScanAt < qoderScanMinIntervalMs && s.cachedEvents != nil {
		return append([]spi.UsageEvent(nil), s.cachedEvents...)
	}

	activePaths := map[string]struct{}{}
	unique := map[string]spi.UsageEvent{}
	changed := false

	for _, src := range sources {
		if src.DBPath != "" && hostenv.FileExistsRegular(src.DBPath) {
			key := strings.ToLower(filepath.ToSlash(src.DBPath))
			activePaths[key] = struct{}{}
			stamp := fileStamp(src.DBPath) + "|" + fileStamp(src.DBPath+"-wal")
			cached, hasCached := s.fileCache[key]
			var evs []spi.UsageEvent
			if force || !hasCached || cached.Stamp != stamp {
				if parsed, ok := readLocalDBEvents(src.DBPath, src.Channel); ok {
					evs = parsed
					s.fileCache[key] = fileEventsEntry{Stamp: stamp, Events: parsed}
					changed = true
				} else if hasCached {
					evs = cached.Events
				}
			} else {
				evs = cached.Events
			}
			for _, ev := range evs {
				unique[ev.ID] = ev
			}
		}

		if src.CLIDir != "" {
			if st, err := os.Stat(src.CLIDir); err == nil && st.IsDir() {
				_ = filepath.WalkDir(src.CLIDir, func(path string, d fs.DirEntry, err error) error {
					if err != nil || d.IsDir() || !strings.HasSuffix(strings.ToLower(d.Name()), ".jsonl") {
						return nil
					}
					key := strings.ToLower(filepath.ToSlash(path))
					activePaths[key] = struct{}{}
					stamp := fileStamp(path)
					cached, hasCached := s.fileCache[key]
					var evs []spi.UsageEvent
					if force || !hasCached || cached.Stamp != stamp {
						if parsed, ok := parseCLIJSONL(path, src.Channel); ok {
							evs = parsed
							s.fileCache[key] = fileEventsEntry{Stamp: stamp, Events: parsed}
							changed = true
						} else if hasCached {
							evs = cached.Events
						}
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
	}

	for k := range s.fileCache {
		if _, ok := activePaths[k]; !ok {
			delete(s.fileCache, k)
			changed = true
		}
	}

	cutoff := nowMs - qoderArchiveRetMs
	for _, ev := range s.archive {
		if ev.TimestampMs >= cutoff {
			if _, dup := unique[ev.ID]; !dup {
				unique[ev.ID] = ev
			}
		}
	}

	all := make([]spi.UsageEvent, 0, len(unique))
	for _, ev := range unique {
		all = append(all, ev)
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].TimestampMs != all[j].TimestampMs {
			return all[i].TimestampMs > all[j].TimestampMs
		}
		return all[i].ID < all[j].ID
	})

	if changed {
		lim := len(all)
		if lim > qoderArchiveMaxReqs {
			lim = qoderArchiveMaxReqs
		}
		s.archive = append([]spi.UsageEvent(nil), all[:lim]...)
		s.dirtyDisk = true
		s.flushDiskLocked()
	}
	s.cachedEvents = all
	s.lastScanAt = nowMs
	return append([]spi.UsageEvent(nil), all...)
}

func fileStamp(path string) string {
	fi, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d:%d", fi.Size(), fi.ModTime().UnixNano())
}

func openReadOnlySQLiteCopy(srcPath string) (*sql.DB, func(), error) {
	tmpDir, err := os.MkdirTemp("", "mote-qoder-ro-*")
	if err != nil {
		return nil, func() {}, err
	}
	cleanup := func() { _ = os.RemoveAll(tmpDir) }
	copyOne := func(src, dst string) error {
		in, err := os.Open(src)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.Create(dst)
		if err != nil {
			return err
		}
		_, cErr := io.Copy(out, in)
		_ = out.Close()
		return cErr
	}
	dstDB := filepath.Join(tmpDir, "local.db")
	if err := copyOne(srcPath, dstDB); err != nil {
		cleanup()
		return nil, func() {}, err
	}
	for _, suf := range []string{"-wal", "-shm"} {
		if hostenv.FileExistsRegular(srcPath + suf) {
			_ = copyOne(srcPath+suf, dstDB+suf)
		}
	}
	db, err := sql.Open("sqlite", fmt.Sprintf("file:%s?mode=ro&_busy_timeout=2000", filepath.ToSlash(dstDB)))
	if err != nil {
		cleanup()
		return nil, func() {}, err
	}
	return db, func() { _ = db.Close(); cleanup() }, nil
}

// readLocalDBEvents 只读探测 chat_message 与 chat_session 元数据列（绝不查询或暴露聊天正文 content）。
func readLocalDBEvents(dbPath, channel string) ([]spi.UsageEvent, bool) {
	db, cleanup, err := openReadOnlySQLiteCopy(dbPath)
	if err != nil {
		return nil, false
	}
	defer cleanup()

	colSet := map[string]bool{}
	rows, err := db.Query("PRAGMA table_info(chat_message)")
	if err != nil {
		return nil, false
	}
	for rows.Next() {
		var cid, notnull, pk int
		var name, ctype string
		var dflt sql.NullString
		if rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk) == nil {
			colSet[strings.ToLower(name)] = true
		}
	}
	_ = rows.Close()
	if !colSet["token_info"] {
		return nil, false
	}

	sessProject := map[string]string{}
	if sRows, sErr := db.Query("SELECT id, title FROM chat_session"); sErr == nil {
		for sRows.Next() {
			var sid, title sql.NullString
			if sRows.Scan(&sid, &title) == nil && sid.String != "" {
				sessProject[sid.String] = strings.TrimSpace(title.String)
			}
		}
		_ = sRows.Close()
	}

	pickCol := func(cands ...string) string {
		for _, c := range cands {
			if colSet[c] || c == "rowid" {
				return c
			}
		}
		return ""
	}
	nullCol := func(c string) string {
		if c == "" {
			return "''"
		}
		return c
	}
	query := fmt.Sprintf(
		"SELECT COALESCE(CAST(%s AS TEXT), ''), %s, %s, %s, token_info FROM chat_message WHERE token_info IS NOT NULL AND token_info != ''",
		pickCol("id", "message_id", "rowid"),
		nullCol(pickCol("session_id", "conversation_id")),
		nullCol(pickCol("gmt_create", "created_at", "timestamp", "create_time")),
		nullCol(pickCol("model_info", "model", "model_name")),
	)
	mRows, err := db.Query(query)
	if err != nil {
		return nil, false
	}
	defer mRows.Close()

	var events []spi.UsageEvent
	step := 0
	for mRows.Next() {
		var idStr string
		var sessNull, modelNull, tokNull sql.NullString
		var tsAny any
		if mRows.Scan(&idStr, &sessNull, &tsAny, &modelNull, &tokNull) != nil {
			continue
		}
		var tokObj map[string]any
		if json.Unmarshal([]byte(strings.TrimSpace(tokNull.String)), &tokObj) != nil || tokObj == nil {
			continue
		}
		inTok, cacheTok, outTok, thinkTok := parseTokenInfo(tokObj)
		if inTok == 0 && cacheTok == 0 && outTok == 0 {
			continue
		}
		tsMs := hostenv.ParseTimestampMs(tsAny)
		if tsMs <= 0 {
			tsMs = time.Now().UnixMilli()
		}
		var hitPct *float64
		if tot := inTok + cacheTok; tot > 0 {
			v := math.Round((float64(cacheTok)/float64(tot)*100)*10) / 10
			hitPct = &v
		}
		step++
		events = append(events, spi.UsageEvent{
			ID: fmt.Sprintf("qoder:%s:%s", channel, spi.NonEmptyOr(idStr, fmt.Sprintf("%d:%d", tsMs, step))),
			ConversationID: sessNull.String, StepIndex: step, ProjectName: sessProject[sessNull.String],
			TimestampMs: tsMs, Model: spi.NonEmptyOr(parseModelInfo(modelNull.String, tokObj), "auto"),
			Kind: channel, Role: "ide", InputTokens: inTok, CacheReadTokens: cacheTok,
			OutputTokens: outTok, ThinkingTokens: thinkTok, CacheHitPercent: hitPct, Status: "success",
		})
	}
	return events, true
}

func parseTokenInfo(m map[string]any) (uncachedIn, cacheRead, outTok, thinkTok int64) {
	firstF := func(keys ...string) float64 {
		for _, k := range keys {
			if f, ok := hostenv.AnyFloat(m[k]); ok && f > 0 {
				return f
			}
		}
		return 0
	}
	p := int64(math.Max(0, firstF("prompt_tokens", "input_tokens", "inputTokens")))
	c := int64(math.Max(0, firstF("cached_tokens", "cache_read_tokens", "cache_read_input_tokens", "cachedTokens")))
	o := int64(math.Max(0, firstF("completion_tokens", "output_tokens", "outputTokens")))
	t := int64(math.Max(0, firstF("reasoning_tokens", "thinking_tokens")))
	_, isOpenAI := m["prompt_tokens"]
	if isOpenAI && c > 0 && c <= p {
		return p - c, c, o, t
	}
	return p, c, o, t
}

func parseModelInfo(raw string, tokObj map[string]any) string {
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, "{") {
		var obj map[string]any
		if json.Unmarshal([]byte(trimmed), &obj) == nil && obj != nil {
			if m := hostenv.FirstString(obj, "model", "model_name", "modelName", "name", "id"); m != "" {
				return m
			}
		}
	} else if trimmed != "" {
		return trimmed
	}
	return hostenv.FirstString(tokObj, "model", "model_name", "modelName")
}

func parseCLIJSONL(path, channel string) ([]spi.UsageEvent, bool) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	convID := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	projName := filepath.Base(filepath.Dir(path))
	reader := bufio.NewReaderSize(f, 64*1024)
	var events []spi.UsageEvent
	lineNo := 0
	for {
		line, rErr := readBoundedLine(reader, qoderMaxJSONLLineBytes)
		if len(line) > 0 {
			lineNo++
			trimmed := bytes.TrimSpace(line)
			if len(trimmed) > 0 && trimmed[0] == '{' {
				var doc map[string]any
				if json.Unmarshal(trimmed, &doc) == nil && doc != nil {
					if u := extractUsageMap(doc); u != nil {
						inTok, cacheTok, outTok, thinkTok := parseTokenInfo(u)
						if inTok > 0 || cacheTok > 0 || outTok > 0 {
							tsMs := hostenv.ParseTimestampMs(doc["timestamp"])
							if tsMs <= 0 {
								tsMs = hostenv.ParseTimestampMs(doc["gmt_create"])
							}
							if tsMs <= 0 {
								tsMs = time.Now().UnixMilli()
							}
							modelName := spi.NonEmptyOr(hostenv.ExtractNestedString(doc, []string{"message", "model"}, []string{"model"}, []string{"model_name"}), "auto")
							var hitPct *float64
							if tot := inTok + cacheTok; tot > 0 {
								v := math.Round((float64(cacheTok)/float64(tot)*100)*10) / 10
								hitPct = &v
							}
							events = append(events, spi.UsageEvent{
								ID: fmt.Sprintf("qoder-cli:%s:%s:%d", channel, convID, lineNo), ConversationID: convID,
								StepIndex: lineNo, ProjectName: projName, TimestampMs: tsMs, Model: modelName,
								Kind: channel, Role: "cli", InputTokens: inTok, CacheReadTokens: cacheTok,
								OutputTokens: outTok, ThinkingTokens: thinkTok, CacheHitPercent: hitPct, Status: "success",
							})
						}
					}
				}
			}
		}
		if rErr != nil {
			break
		}
	}
	return events, true
}

func readBoundedLine(r *bufio.Reader, maxBytes int) ([]byte, error) {
	var buf []byte
	for {
		frag, isPrefix, err := r.ReadLine()
		if len(buf)+len(frag) <= maxBytes {
			buf = append(buf, frag...)
		}
		if !isPrefix || err != nil {
			return buf, err
		}
	}
}

func extractUsageMap(doc map[string]any) map[string]any {
	for _, k := range []string{"usage", "token_info", "turnUsage"} {
		if u, ok := doc[k].(map[string]any); ok {
			return u
		}
	}
	if msg, ok := doc["message"].(map[string]any); ok {
		if u, ok := msg["usage"].(map[string]any); ok {
			return u
		}
	}
	return nil
}

// --- UsageCapable ---

func (p *Plugin) UsageCapabilities() spi.UsageCapabilities {
	return spi.UsageCapabilities{
		Platform: PlatformID, Mode: "token_session", SourceKind: "local_db", SourceLabel: "Qoder 本地会话数据库 + CLI JSONL",
		HasCacheMetrics: true, HasPricingTable: true, CanManualSync: true,
		DataSourceHint: "只读增量解析 Qoder/QoderCN local.db token_info 元数据（不读取正文）与 CLI projects JSONL",
	}
}

func (p *Plugin) PricingRates() []spi.PricingRate { return usage.DefaultStandardLLMRates() }

func (p *Plugin) UsageAccountKey(acc spi.StoredAccount) string {
	pl := decodePayload(acc)
	return strings.ToLower(strings.TrimSpace(spi.NonEmptyOr(acc.Identity, spi.NonEmptyOr(pl.DisplayName, spi.NonEmptyOr(pl.UserID, acc.ID)))))
}

func (p *Plugin) ScanOrFetchEvents(ctx context.Context, req spi.UsageScanReq) (spi.UsageScanResult, error) {
	if p.scanner == nil {
		return spi.UsageScanResult{SyncStatus: "ok"}, nil
	}
	rawEvents := p.scanner.Scan(p.usageSources(), req.ForceReparseAll || req.BypassThrottle)
	accs, _ := p.svc.Store.ListAccounts(ctx)
	channelFallback := map[string]string{}
	for _, a := range accs {
		ch := decodePayload(a).Channel
		if _, exists := channelFallback[ch]; !exists {
			channelFallback[ch] = p.UsageAccountKey(a)
		}
	}
	for i := range rawEvents {
		ch := spi.NonEmptyOr(rawEvents[i].Kind, ChannelGlobal)
		if attr := p.svc.Events.LookupUsageTimeline(ch, rawEvents[i].TimestampMs); attr != "" {
			rawEvents[i].AccountEmail = attr
		} else if fb := channelFallback[ch]; fb != "" {
			rawEvents[i].AccountEmail = fb
		}
	}
	return spi.UsageScanResult{Events: rawEvents, SyncStatus: "ok"}, nil
}

func (p *Plugin) BuildAccountUsageSummary(_ context.Context, acc spi.StoredAccount, events []spi.UsageEvent, rates []spi.PricingRate, pricingMode string, nowMs int64) spi.AccountUsageSummary {
	key := p.UsageAccountKey(acc)
	q := decodeQuota(acc)
	sum := spi.AccountUsageSummary{
		AccountID: acc.ID, AccountKey: key, Email: acc.Identity, WindowStatus: "active",
		WindowStartMs: nowMs - 30*24*60*60*1000, MetricMode: "credits", SyncStatus: "ready",
	}
	if q != nil {
		sum.Tier = q.PlanTag
		if q.UserQuota.Present && q.UserQuota.Total > 0 {
			u, t := q.UserQuota.Used, q.UserQuota.Total
			sum.CreditsUsed, sum.CreditsTotal = &u, &t
		}
	}
	for _, ev := range events {
		if strings.EqualFold(ev.AccountEmail, key) && ev.TimestampMs >= sum.WindowStartMs {
			sum.RequestCount++
			sum.SuccessCount++
			sum.InputTokens += ev.InputTokens
			sum.CacheReadTokens += ev.CacheReadTokens
			sum.OutputTokens += ev.OutputTokens
			sum.TotalTokens += ev.InputTokens + ev.CacheReadTokens + ev.OutputTokens
			if c, ok := usage.EstimateEventCost(ev, rates, pricingMode); ok {
				sum.CostUsd += c
			}
		}
	}
	return sum
}

func (p *Plugin) OnQuotaUpdated(_ context.Context, _ spi.StoredAccount, _ json.RawMessage, _ int64) {}
func (p *Plugin) CreditsLedger(_ context.Context, _ string) []spi.CreditsDeltaEntry                { return nil }
func (p *Plugin) SmartRefreshTelemetry() *spi.SmartRefreshStatus                                   { return nil }
