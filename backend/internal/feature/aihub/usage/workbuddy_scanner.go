package usage

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/core/persistence"

	"mote/backend/internal/feature/aihub/model"
)

const (
	wbUsageCacheVersion = 1
	wbScanMinIntervalMs = 15 * 1000
)

var (
	reWBLogTimestamp = regexp.MustCompile(`(20\d{2}-\d{2}-\d{2}[T ]\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:?\d{2})?)`)
	reWBLogModel     = regexp.MustCompile(`(?i)(?:model["'=:\s]+)([a-z0-9._-]+)`)
)

// workbuddyUsageScanner 扫描 ~/.workbuddy / ~/.workbuddy-ai / ~/.codebuddy 本地 JSONL 以及本地 429 日志。
type workbuddyUsageScanner struct {
	mu           sync.Mutex
	cacheDir     string
	loadedDisk   bool
	fileCache    map[string]agFileEventsEntry
	archive      []model.AGUsageEvent
	lastScanAt   int64
	lastFlushAt  int64
	cachedEvents []model.AGUsageEvent
	foundJSONL   bool
	dirtyDisk    bool
}

func newWorkBuddyUsageScanner(cacheDir string) *workbuddyUsageScanner {
	return &workbuddyUsageScanner{
		cacheDir:  cacheDir,
		fileCache: make(map[string]agFileEventsEntry),
	}
}

func (e *Engine) workBuddyUsageDirs() (jsonlDirs []string, logDirs []string) {
	if strings.TrimSpace(e.env.HomeDir) != "" {
		jsonlDirs = append(jsonlDirs,
			filepath.Join(e.env.HomeDir, ".workbuddy", "projects"),
			filepath.Join(e.env.HomeDir, ".workbuddy-ai", "projects"),
			filepath.Join(e.env.HomeDir, ".codebuddy", "projects"),
		)
		logDirs = append(logDirs,
			filepath.Join(e.env.HomeDir, ".workbuddy", "logs"),
			filepath.Join(e.env.HomeDir, ".workbuddy-ai", "logs"),
		)
	}
	if strings.TrimSpace(e.env.AppDataDir) != "" {
		logDirs = append(logDirs, filepath.Join(e.env.AppDataDir, "WorkBuddy", "logs"))
	}
	return jsonlDirs, logDirs
}

func (s *workbuddyUsageScanner) loadDiskLocked() {
	if s.loadedDisk || s.cacheDir == "" {
		s.loadedDisk = true
		return
	}
	s.loadedDisk = true
	if raw, err := readFileLimited(filepath.Join(s.cacheDir, "workbuddy_events_cache_v1.json"), agMaxSingleCacheBytes); err == nil {
		var disk agDBEventsCacheDisk
		if json.Unmarshal(raw, &disk) == nil && disk.Version == wbUsageCacheVersion && disk.Files != nil {
			for k, v := range disk.Files {
				s.fileCache[k] = v
			}
		}
	}
	if raw, err := readFileLimited(filepath.Join(s.cacheDir, "workbuddy_usage_archive_v1.json"), agMaxSingleCacheBytes); err == nil {
		var archived []model.AGUsageEvent
		if json.Unmarshal(raw, &archived) == nil {
			s.archive = archived
		}
	}
}

func (s *workbuddyUsageScanner) flushDiskLocked(nowMs int64, force bool) {
	if s.cacheDir == "" || !s.dirtyDisk {
		return
	}
	if !force && nowMs-s.lastFlushAt < agCacheFlushMinMs {
		return
	}
	if err := os.MkdirAll(s.cacheDir, 0o700); err != nil {
		return
	}
	if b, err := json.Marshal(agDBEventsCacheDisk{Version: wbUsageCacheVersion, Files: s.fileCache}); err == nil {
		_ = persistence.AtomicWriteFile(filepath.Join(s.cacheDir, "workbuddy_events_cache_v1.json"), b, 0o600)
	}
	if b, err := json.Marshal(s.archive); err == nil {
		_ = persistence.AtomicWriteFile(filepath.Join(s.cacheDir, "workbuddy_usage_archive_v1.json"), b, 0o600)
	}
	s.dirtyDisk = false
	s.lastFlushAt = nowMs
}

func (s *workbuddyUsageScanner) Scan(jsonlDirs, logDirs []string, force bool) ([]model.AGUsageEvent, bool, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadDiskLocked()

	nowMs := time.Now().UnixMilli()
	if !force && s.lastScanAt > 0 && nowMs-s.lastScanAt < wbScanMinIntervalMs && s.cachedEvents != nil {
		out := make([]model.AGUsageEvent, len(s.cachedEvents))
		copy(out, s.cachedEvents)
		return out, false, s.foundJSONL
	}

	activePaths := make(map[string]struct{})
	unique := make(map[string]model.AGUsageEvent)
	changed := false
	foundJSONL := false
	reparsed := 0

	for _, dir := range jsonlDirs {
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			continue
		}
		_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(strings.ToLower(d.Name()), ".jsonl") {
				return nil
			}
			foundJSONL = true
			cacheKey := strings.ToLower(filepath.ToSlash(path))
			activePaths[cacheKey] = struct{}{}
			stamp := agFileStamp(path)
			cached, hasCached := s.fileCache[cacheKey]
			needRead := force || !hasCached || stamp == "" || cached.Stamp != stamp
			var evs []model.AGUsageEvent
			if needRead {
				if parsed, ok := parseWorkBuddyJSONL(path); ok {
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

	// 被动扫描本地日志中的 429 限频事件（借鉴 cockpit-tools workbuddy_log_limits）
	for _, dir := range logDirs {
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			continue
		}
		_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			lower := strings.ToLower(d.Name())
			if !strings.HasSuffix(lower, ".log") && !strings.HasSuffix(lower, ".txt") {
				return nil
			}
			cacheKey := "log:" + strings.ToLower(filepath.ToSlash(path))
			activePaths[cacheKey] = struct{}{}
			stamp := agFileStamp(path)
			cached, hasCached := s.fileCache[cacheKey]
			needRead := force || !hasCached || stamp == "" || cached.Stamp != stamp
			var evs []model.AGUsageEvent
			if needRead {
				if parsed, ok := parseWorkBuddyRateLimitLog(path); ok {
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
	s.foundJSONL = foundJSONL
	s.lastScanAt = nowMs
	if s.dirtyDisk && (force || reparsed >= 6 || s.lastFlushAt == 0 || nowMs-s.lastFlushAt >= agCacheFlushMinMs) {
		s.flushDiskLocked(nowMs, force || reparsed >= 6 || s.lastFlushAt == 0)
	}
	out := make([]model.AGUsageEvent, len(all))
	copy(out, all)
	return out, changed, foundJSONL
}

func parseWorkBuddyJSONL(path string) ([]model.AGUsageEvent, bool) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer f.Close()

	convID := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	projName := filepath.Base(filepath.Dir(path))
	reader := bufio.NewReaderSize(f, 64*1024)
	var events []model.AGUsageEvent
	seenMsg := make(map[string]struct{})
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
						inRaw, _ := anyFloat(usageObj["input_tokens"])
						if inRaw == 0 {
							inRaw, _ = anyFloat(usageObj["prompt_tokens"])
						}
						cacheRead, _ := anyFloat(usageObj["cache_read_input_tokens"])
						if cacheRead == 0 {
							cacheRead, _ = anyFloat(usageObj["cached_tokens"])
						}
						cacheCreate, _ := anyFloat(usageObj["cache_creation_input_tokens"])
						outRaw, _ := anyFloat(usageObj["output_tokens"])
						if outRaw == 0 {
							outRaw, _ = anyFloat(usageObj["completion_tokens"])
						}
						// Anthropic / Claude Code 口径：input_tokens、cache_read、cache_creation 彼此互斥
						uncachedIn := maxInt64(0, int64(inRaw)+int64(cacheCreate))
						cRead := maxInt64(0, int64(cacheRead))
						outTok := maxInt64(0, int64(outRaw))
						if uncachedIn == 0 && cRead == 0 && outTok == 0 {
							goto nextLine
						}
						msgID := extractTraeNestedString(doc, []string{"message", "id"}, []string{"requestId"}, []string{"uuid"})
						if msgID != "" {
							if _, dup := seenMsg[msgID]; dup {
								goto nextLine
							}
							seenMsg[msgID] = struct{}{}
						}
						tsMs := parseTraeTimestampMs(doc["timestamp"])
						if tsMs <= 0 {
							tsMs = time.Now().UnixMilli()
						}
						modelName := model.NonEmptyOr(
							extractTraeNestedString(doc, []string{"message", "model"}, []string{"model"}, []string{"modelId"}),
							"auto",
						)
						var ttftPtr, durPtr *float64
						if mc, ok := doc["model_calls"].([]any); ok && len(mc) > 0 {
							if first, ok := mc[0].(map[string]any); ok {
								if ftl, ok := anyFloat(first["first_token_latency_ms"]); ok && ftl > 0 {
									v := ftl
									ttftPtr = &v
								}
								if dur, ok := anyFloat(first["duration_ms"]); ok && dur > 0 {
									v := dur
									durPtr = &v
								}
							}
						}
						spd := resolveAGRequestSpeed(outTok, ttftPtr, nil, durPtr)
						totalIn := uncachedIn + cRead
						var hitPct *float64
						if totalIn > 0 {
							v := math.Round((float64(cRead)/float64(totalIn)*100.0)*10) / 10
							hitPct = &v
						}
						evID := fmt.Sprintf("wb:%s:%s", convID, model.NonEmptyOr(msgID, fmt.Sprintf("%d", lineNo)))
						events = append(events, model.AGUsageEvent{
							ID:              evID,
							ConversationID:  convID,
							StepIndex:       lineNo,
							ProjectName:     projName,
							TimestampMs:     tsMs,
							Model:           modelName,
							InputTokens:     uncachedIn,
							CacheReadTokens: cRead,
							OutputTokens:    outTok,
							CacheHitPercent: hitPct,
							TTFTMs:          ttftPtr,
							DurationMs:      spd.DurationMs,
							TPSDurationMs:   spd.TPSDurationMs,
							TPS:             spd.TPS,
							WholeTPS:        spd.WholeTPS,
							TPSMode:         spd.TPSMode,
							Status:          "success",
						})
					}
				}
			}
		}
	nextLine:
		if rErr == io.EOF || rErr != nil {
			break
		}
	}
	return events, true
}

func parseWorkBuddyRateLimitLog(path string) ([]model.AGUsageEvent, bool) {
	raw, err := readFileLimited(path, 2*1024*1024)
	if err != nil {
		return nil, false
	}
	lines := strings.Split(string(raw), "\n")
	var events []model.AGUsageEvent
	base := filepath.Base(path)
	for i, line := range lines {
		lower := strings.ToLower(line)
		if !strings.Contains(lower, "429") && !strings.Contains(lower, "rate limit") && !strings.Contains(lower, "too many requests") && !strings.Contains(lower, "quota exceeded") {
			continue
		}
		var tsMs int64
		if m := reWBLogTimestamp.FindStringSubmatch(line); len(m) == 2 {
			tsMs = parseTraeTimestampMs(strings.Replace(m[1], " ", "T", 1))
		}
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
		events = append(events, model.AGUsageEvent{
			ID:             fmt.Sprintf("wb:log:%s:%d:%d", base, tsMs, i+1),
			ConversationID: "log:" + base,
			StepIndex:      i + 1,
			TimestampMs:    tsMs,
			Model:          modelName,
			Kind:           "rate_limit",
			Status:         "error",
			Error:          msg,
		})
	}
	return events, true
}
