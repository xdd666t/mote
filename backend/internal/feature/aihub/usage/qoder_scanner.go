package usage

import (
	"bufio"
	"bytes"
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

	"mote/backend/internal/core/persistence"

	"mote/backend/internal/feature/aihub/hostenv"
	"mote/backend/internal/feature/aihub/model"
)

const (
	qoderUsageCacheVersion = 1
	qoderScanMinIntervalMs = 15 * 1000
)

type qoderLocalSource struct {
	Channel string // "qoder" | "qoder_cn"
	DBPath  string
	CLIDir  string
}

// qoderUsageScanner 双源只读增量扫描 Qoder/QoderCN local.db（仅元数据，绝不读正文）与 ~/.qoder/projects JSONL。
type qoderUsageScanner struct {
	mu           sync.Mutex
	cacheDir     string
	loadedDisk   bool
	fileCache    map[string]agFileEventsEntry
	archive      []model.AGUsageEvent
	lastScanAt   int64
	lastFlushAt  int64
	cachedEvents []model.AGUsageEvent
	dirtyDisk    bool
}

func newQoderUsageScanner(cacheDir string) *qoderUsageScanner {
	return &qoderUsageScanner{
		cacheDir:  cacheDir,
		fileCache: make(map[string]agFileEventsEntry),
	}
}

func (e *Engine) qoderUsageSources() []qoderLocalSource {
	rootFor := func(appName string) string {
		switch runtime.GOOS {
		case "darwin":
			return filepath.Join(e.env.HomeDir, "Library", "Application Support", appName)
		case "linux":
			return filepath.Join(e.env.HomeDir, ".config", appName)
		default:
			return filepath.Join(e.env.AppDataDir, appName)
		}
	}
	return []qoderLocalSource{
		{
			Channel: model.QoderChannelGlobal,
			DBPath:  filepath.Join(rootFor("Qoder"), "SharedClientCache", "cache", "db", "local.db"),
			CLIDir:  filepath.Join(e.env.HomeDir, ".qoder", "projects"),
		},
		{
			Channel: model.QoderChannelCN,
			DBPath:  filepath.Join(rootFor("QoderCN"), "SharedClientCache", "cache", "db", "local.db"),
			CLIDir:  filepath.Join(e.env.HomeDir, ".qoder-cn", "projects"),
		},
	}
}

func (s *qoderUsageScanner) loadDiskLocked() {
	if s.loadedDisk || s.cacheDir == "" {
		s.loadedDisk = true
		return
	}
	s.loadedDisk = true
	if raw, err := readFileLimited(filepath.Join(s.cacheDir, "qoder_events_cache_v1.json"), agMaxSingleCacheBytes); err == nil {
		var disk agDBEventsCacheDisk
		if json.Unmarshal(raw, &disk) == nil && disk.Version == qoderUsageCacheVersion && disk.Files != nil {
			for k, v := range disk.Files {
				s.fileCache[k] = v
			}
		}
	}
	if raw, err := readFileLimited(filepath.Join(s.cacheDir, "qoder_usage_archive_v1.json"), agMaxSingleCacheBytes); err == nil {
		var archived []model.AGUsageEvent
		if json.Unmarshal(raw, &archived) == nil {
			s.archive = archived
		}
	}
}

func (s *qoderUsageScanner) flushDiskLocked(nowMs int64, force bool) {
	if s.cacheDir == "" || !s.dirtyDisk {
		return
	}
	if !force && nowMs-s.lastFlushAt < agCacheFlushMinMs {
		return
	}
	if err := os.MkdirAll(s.cacheDir, 0o700); err != nil {
		return
	}
	if b, err := json.Marshal(agDBEventsCacheDisk{Version: qoderUsageCacheVersion, Files: s.fileCache}); err == nil {
		_ = persistence.AtomicWriteFile(filepath.Join(s.cacheDir, "qoder_events_cache_v1.json"), b, 0o600)
	}
	if b, err := json.Marshal(s.archive); err == nil {
		_ = persistence.AtomicWriteFile(filepath.Join(s.cacheDir, "qoder_usage_archive_v1.json"), b, 0o600)
	}
	s.dirtyDisk = false
	s.lastFlushAt = nowMs
}

func (s *qoderUsageScanner) Scan(sources []qoderLocalSource, force bool) ([]model.AGUsageEvent, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadDiskLocked()

	nowMs := time.Now().UnixMilli()
	if !force && s.lastScanAt > 0 && nowMs-s.lastScanAt < qoderScanMinIntervalMs && s.cachedEvents != nil {
		out := make([]model.AGUsageEvent, len(s.cachedEvents))
		copy(out, s.cachedEvents)
		return out, false
	}

	activePaths := make(map[string]struct{})
	unique := make(map[string]model.AGUsageEvent)
	changed := false
	reparsed := 0

	for _, src := range sources {
		// 1. 只读 SQLite local.db
		if src.DBPath != "" && hostenv.FileExistsRegular(src.DBPath) {
			cacheKey := strings.ToLower(filepath.ToSlash(src.DBPath))
			activePaths[cacheKey] = struct{}{}
			mainStamp := agFileStamp(src.DBPath)
			walStamp, walOK := agWalFileStamp(src.DBPath + "-wal")
			stamp := ""
			if walOK && mainStamp != "" {
				stamp = mainStamp + "|" + walStamp
			}
			cached, hasCached := s.fileCache[cacheKey]
			needRead := force || !hasCached || stamp == "" || cached.Stamp != stamp
			var evs []model.AGUsageEvent
			if needRead {
				if parsed, ok := readQoderLocalDBEvents(src.DBPath, src.Channel); ok {
					evs = parsed
					if stamp != "" {
						s.fileCache[cacheKey] = agFileEventsEntry{Stamp: stamp, Events: parsed}
					}
					changed = true
					reparsed++
				} else if hasCached {
					evs = cached.Events
				}
			} else {
				evs = cached.Events
			}
			for _, ev := range evs {
				if _, dup := unique[ev.ID]; !dup {
					unique[ev.ID] = ev
				}
			}
		}

		// 2. CLI JSONL
		if src.CLIDir != "" {
			if st, err := os.Stat(src.CLIDir); err == nil && st.IsDir() {
				_ = filepath.WalkDir(src.CLIDir, func(path string, d fs.DirEntry, err error) error {
					if err != nil || d.IsDir() || !strings.HasSuffix(strings.ToLower(d.Name()), ".jsonl") {
						return nil
					}
					cacheKey := strings.ToLower(filepath.ToSlash(path))
					activePaths[cacheKey] = struct{}{}
					stamp := agFileStamp(path)
					cached, hasCached := s.fileCache[cacheKey]
					needRead := force || !hasCached || stamp == "" || cached.Stamp != stamp
					var evs []model.AGUsageEvent
					if needRead {
						if parsed, ok := parseQoderCLIJSONL(path, src.Channel); ok {
							evs = parsed
							if stamp != "" {
								s.fileCache[cacheKey] = agFileEventsEntry{Stamp: stamp, Events: parsed}
							}
							changed = true
							reparsed++
						} else if hasCached {
							evs = cached.Events
						}
					} else {
						evs = cached.Events
					}
					for _, ev := range evs {
						if _, dup := unique[ev.ID]; !dup {
							unique[ev.ID] = ev
						}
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

	cutoff := nowMs - agArchiveRetentionMs
	for _, ev := range s.archive {
		if ev.TimestampMs < cutoff {
			continue
		}
		if _, dup := unique[ev.ID]; !dup {
			unique[ev.ID] = ev
		}
	}

	all := make([]model.AGUsageEvent, 0, len(unique))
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
		nextArchive := make([]model.AGUsageEvent, 0, minInt(len(all), agArchiveMaxRequests))
		for _, ev := range all {
			if ev.TimestampMs >= cutoff {
				nextArchive = append(nextArchive, ev)
				if len(nextArchive) >= agArchiveMaxRequests {
					break
				}
			}
		}
		s.archive = nextArchive
		s.dirtyDisk = true
	}

	s.cachedEvents = all
	s.lastScanAt = nowMs
	if s.dirtyDisk && (force || reparsed >= 4 || s.lastFlushAt == 0 || nowMs-s.lastFlushAt >= agCacheFlushMinMs) {
		s.flushDiskLocked(nowMs, force || reparsed >= 4 || s.lastFlushAt == 0)
	}
	out := make([]model.AGUsageEvent, len(all))
	copy(out, all)
	return out, changed
}

// readQoderLocalDBEvents 只读探测 chat_message 与 chat_session 元数据列（绝不查询或暴露聊天正文 content）。
func readQoderLocalDBEvents(dbPath, channel string) ([]model.AGUsageEvent, bool) {
	db, cleanup, err := openAGReadOnlySQLite(dbPath)
	if err != nil {
		return nil, false
	}
	defer cleanup()

	colSet := make(map[string]bool)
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

	// 读取可选会话标题/项目名映射（绝不碰正文）
	sessProject := make(map[string]string)
	if sRows, sErr := db.Query("SELECT id, title FROM chat_session"); sErr == nil {
		for sRows.Next() {
			var sid, title sql.NullString
			if sRows.Scan(&sid, &title) == nil && sid.String != "" {
				sessProject[sid.String] = strings.TrimSpace(title.String)
			}
		}
		_ = sRows.Close()
	}

	idCol := pickSQLCol(colSet, "id", "message_id", "rowid")
	sessCol := pickSQLCol(colSet, "session_id", "conversation_id")
	tsCol := pickSQLCol(colSet, "gmt_create", "created_at", "timestamp", "create_time")
	modelCol := pickSQLCol(colSet, "model_info", "model", "model_name")

	query := fmt.Sprintf(
		"SELECT COALESCE(CAST(%s AS TEXT), ''), %s, %s, %s, token_info FROM chat_message WHERE token_info IS NOT NULL AND token_info != ''",
		idCol,
		nullableSQLCol(sessCol),
		nullableSQLCol(tsCol),
		nullableSQLCol(modelCol),
	)
	mRows, err := db.Query(query)
	if err != nil {
		return nil, false
	}
	defer mRows.Close()

	var events []model.AGUsageEvent
	step := 0
	for mRows.Next() {
		var idStr string
		var sessNull, modelNull, tokNull sql.NullString
		var tsAny any
		if mRows.Scan(&idStr, &sessNull, &tsAny, &modelNull, &tokNull) != nil {
			continue
		}
		rawTok := strings.TrimSpace(tokNull.String)
		if rawTok == "" {
			continue
		}
		var tokObj map[string]any
		if json.Unmarshal([]byte(rawTok), &tokObj) != nil || tokObj == nil {
			continue
		}
		inTok, cacheTok, outTok, thinkTok := parseQoderTokenInfo(tokObj)
		if inTok == 0 && cacheTok == 0 && outTok == 0 {
			continue
		}
		modelName := parseQoderModelInfo(modelNull.String, tokObj)
		tsMs := parseTraeTimestampMs(tsAny)
		if tsMs <= 0 {
			tsMs = time.Now().UnixMilli()
		}
		totalIn := inTok + cacheTok
		var hitPct *float64
		if totalIn > 0 {
			v := math.Round((float64(cacheTok)/float64(totalIn)*100.0)*10) / 10
			hitPct = &v
		}
		step++
		evID := fmt.Sprintf("qoder:%s:%s", channel, model.NonEmptyOr(idStr, fmt.Sprintf("%d:%d", tsMs, step)))
		events = append(events, model.AGUsageEvent{
			ID:              evID,
			ConversationID:  sessNull.String,
			StepIndex:       step,
			ProjectName:     sessProject[sessNull.String],
			TimestampMs:     tsMs,
			Model:           model.NonEmptyOr(modelName, "auto"),
			Kind:            channel,
			Role:            "ide",
			InputTokens:     inTok,
			CacheReadTokens: cacheTok,
			OutputTokens:    outTok,
			ThinkingTokens:  thinkTok,
			CacheHitPercent: hitPct,
			Status:          "success",
		})
	}
	return events, true
}

func pickSQLCol(cols map[string]bool, candidates ...string) string {
	for _, c := range candidates {
		if cols[c] || c == "rowid" {
			return c
		}
	}
	return ""
}

func nullableSQLCol(col string) string {
	if col == "" {
		return "''"
	}
	return col
}

func parseQoderTokenInfo(m map[string]any) (uncachedIn, cacheRead, outTok, thinkTok int64) {
	prompt, _ := anyFloat(m["prompt_tokens"])
	if prompt == 0 {
		prompt, _ = anyFloat(m["input_tokens"])
	}
	if prompt == 0 {
		prompt, _ = anyFloat(m["inputTokens"])
	}
	cached, _ := anyFloat(m["cached_tokens"])
	if cached == 0 {
		cached, _ = anyFloat(m["cache_read_tokens"])
	}
	if cached == 0 {
		cached, _ = anyFloat(m["cache_read_input_tokens"])
	}
	if cached == 0 {
		cached, _ = anyFloat(m["cachedTokens"])
	}
	comp, _ := anyFloat(m["completion_tokens"])
	if comp == 0 {
		comp, _ = anyFloat(m["output_tokens"])
	}
	if comp == 0 {
		comp, _ = anyFloat(m["outputTokens"])
	}
	think, _ := anyFloat(m["reasoning_tokens"])
	if think == 0 {
		think, _ = anyFloat(m["thinking_tokens"])
	}

	p := maxInt64(0, int64(prompt))
	c := maxInt64(0, int64(cached))
	// 若使用 OpenAI prompt_tokens + cached_tokens 口径，cached 包含于 prompt 内
	_, isOpenAIStyle := m["prompt_tokens"]
	if isOpenAIStyle && c > 0 && c <= p {
		uncachedIn = p - c
	} else {
		uncachedIn = p
	}
	return uncachedIn, c, maxInt64(0, int64(comp)), maxInt64(0, int64(think))
}

func parseQoderModelInfo(raw string, tokObj map[string]any) string {
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, "{") {
		var obj map[string]any
		if json.Unmarshal([]byte(trimmed), &obj) == nil && obj != nil {
			if m := firstString(obj, "model", "model_name", "modelName", "name", "id"); m != "" {
				return m
			}
		}
	} else if trimmed != "" {
		return trimmed
	}
	return firstString(tokObj, "model", "model_name", "modelName")
}

func parseQoderCLIJSONL(path, channel string) ([]model.AGUsageEvent, bool) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer f.Close()

	convID := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	projName := filepath.Base(filepath.Dir(path))
	reader := bufio.NewReaderSize(f, 64*1024)
	var events []model.AGUsageEvent
	lineNo := 0
	for {
		line, rErr := readBoundedJSONLLine(reader, codexMaxLineBytes)
		if len(line) > 0 {
			lineNo++
			trimmed := bytes.TrimSpace(line)
			if len(trimmed) > 0 && trimmed[0] == '{' {
				var doc map[string]any
				if json.Unmarshal(trimmed, &doc) == nil && doc != nil {
					usageObj := extractNestedUsageMap(doc)
					if usageObj != nil {
						inTok, cacheTok, outTok, thinkTok := parseQoderTokenInfo(usageObj)
						if inTok > 0 || cacheTok > 0 || outTok > 0 {
							tsMs := parseTraeTimestampMs(doc["timestamp"])
							if tsMs <= 0 {
								tsMs = parseTraeTimestampMs(doc["gmt_create"])
							}
							if tsMs <= 0 {
								tsMs = time.Now().UnixMilli()
							}
							modelName := model.NonEmptyOr(
								extractTraeNestedString(doc, []string{"message", "model"}, []string{"model"}, []string{"model_name"}),
								"auto",
							)
							totalIn := inTok + cacheTok
							var hitPct *float64
							if totalIn > 0 {
								v := math.Round((float64(cacheTok)/float64(totalIn)*100.0)*10) / 10
								hitPct = &v
							}
							events = append(events, model.AGUsageEvent{
								ID:              fmt.Sprintf("qoder-cli:%s:%s:%d", channel, convID, lineNo),
								ConversationID:  convID,
								StepIndex:       lineNo,
								ProjectName:     projName,
								TimestampMs:     tsMs,
								Model:           modelName,
								Kind:            channel,
								Role:            "cli",
								InputTokens:     inTok,
								CacheReadTokens: cacheTok,
								OutputTokens:    outTok,
								ThinkingTokens:  thinkTok,
								CacheHitPercent: hitPct,
								Status:          "success",
							})
						}
					}
				}
			}
		}
		if rErr == io.EOF || rErr != nil {
			break
		}
	}
	return events, true
}

func extractNestedUsageMap(doc map[string]any) map[string]any {
	if u, ok := doc["usage"].(map[string]any); ok {
		return u
	}
	if u, ok := doc["token_info"].(map[string]any); ok {
		return u
	}
	if msg, ok := doc["message"].(map[string]any); ok {
		if u, ok := msg["usage"].(map[string]any); ok {
			return u
		}
	}
	if turn, ok := doc["turnUsage"].(map[string]any); ok {
		return turn
	}
	return nil
}
