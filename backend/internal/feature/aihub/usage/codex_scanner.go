package usage

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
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
	codexUsageCacheVersion = 1
	codexScanMinIntervalMs = 15 * 1000
	codexMaxLineBytes      = 8 * 1024 * 1024
)

// codexUsageScanner 增量扫描本地及 WSL 的 ~/.codex/sessions 与 archived_sessions JSONL。
type codexUsageScanner struct {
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

func newCodexUsageScanner(cacheDir string) *codexUsageScanner {
	return &codexUsageScanner{
		cacheDir:  cacheDir,
		fileCache: make(map[string]agFileEventsEntry),
	}
}

func (s *codexUsageScanner) loadDiskLocked() {
	if s.loadedDisk || s.cacheDir == "" {
		s.loadedDisk = true
		return
	}
	s.loadedDisk = true
	if raw, err := readFileLimited(filepath.Join(s.cacheDir, "codex_events_cache_v1.json"), agMaxUsageCacheBytes); err == nil {
		var disk agDBEventsCacheDisk
		if json.Unmarshal(raw, &disk) == nil && disk.Version == codexUsageCacheVersion && disk.Files != nil {
			for k, v := range disk.Files {
				s.fileCache[k] = v
			}
		}
	}
	if raw, err := readFileLimited(filepath.Join(s.cacheDir, "codex_usage_archive_v1.json"), agMaxUsageCacheBytes); err == nil {
		var archived []model.AGUsageEvent
		if json.Unmarshal(raw, &archived) == nil {
			s.archive = archived
		}
	}
}

func (s *codexUsageScanner) flushDiskLocked(nowMs int64, force bool) {
	if s.cacheDir == "" || !s.dirtyDisk {
		return
	}
	if !force && nowMs-s.lastFlushAt < agCacheFlushMinMs {
		return
	}
	if err := os.MkdirAll(s.cacheDir, 0o700); err != nil {
		return
	}
	if b, err := json.Marshal(agDBEventsCacheDisk{Version: codexUsageCacheVersion, Files: s.fileCache}); err == nil {
		_ = persistence.AtomicWriteFile(filepath.Join(s.cacheDir, "codex_events_cache_v1.json"), b, 0o600)
	}
	if b, err := json.Marshal(s.archive); err == nil {
		_ = persistence.AtomicWriteFile(filepath.Join(s.cacheDir, "codex_usage_archive_v1.json"), b, 0o600)
	}
	s.dirtyDisk = false
	s.lastFlushAt = nowMs
}

// HasQuickChanges 仅做轻量的目录 stat 检查判断 Codex 会话 JSONL 是否有指纹变动，用于 20s 后台实时推算低开销巡检。
func (s *codexUsageScanner) HasQuickChanges(roots []string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadDiskLocked()
	if s.lastScanAt == 0 {
		return true
	}
	seenDir := make(map[string]struct{})
	for _, root := range roots {
		r := strings.TrimSpace(root)
		if r == "" {
			continue
		}
		for _, sub := range []string{"sessions", "archived_sessions"} {
			dir := filepath.Clean(filepath.Join(r, sub))
			dk := strings.ToLower(dir)
			if _, dup := seenDir[dk]; dup {
				continue
			}
			seenDir[dk] = struct{}{}
			if st, err := os.Stat(dir); err != nil || !st.IsDir() {
				continue
			}
			foundChange := false
			_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() || foundChange {
					return nil
				}
				if !strings.HasSuffix(strings.ToLower(d.Name()), ".jsonl") {
					return nil
				}
				cacheKey := strings.ToLower(filepath.ToSlash(path))
				stamp := agFileStamp(path)
				if stamp == "" {
					foundChange = true
					return fs.SkipAll
				}
				if cached, ok := s.fileCache[cacheKey]; !ok || cached.Stamp != stamp {
					foundChange = true
					return fs.SkipAll
				}
				return nil
			})
			if foundChange {
				return true
			}
		}
	}
	return false
}

func (s *codexUsageScanner) Scan(roots []string, force bool) ([]model.AGUsageEvent, bool) {
	return s.ScanCtx(context.Background(), roots, force)
}

func (s *codexUsageScanner) ScanCtx(ctx context.Context, roots []string, force bool) ([]model.AGUsageEvent, bool) {
	return s.scanCtx(ctx, roots, force, force)
}

func (s *codexUsageScanner) ScanIncrementalCtx(ctx context.Context, roots []string, bypassThrottle bool) ([]model.AGUsageEvent, bool) {
	return s.scanCtx(ctx, roots, bypassThrottle, false)
}

func (s *codexUsageScanner) scanCtx(ctx context.Context, roots []string, bypassThrottle, forceReparseAll bool) ([]model.AGUsageEvent, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadDiskLocked()

	nowMs := time.Now().UnixMilli()
	if !bypassThrottle && s.lastScanAt > 0 && nowMs-s.lastScanAt < codexScanMinIntervalMs && s.cachedEvents != nil {
		out := make([]model.AGUsageEvent, len(s.cachedEvents))
		copy(out, s.cachedEvents)
		return out, false
	}

	activePaths := make(map[string]struct{})
	parsedConvs := make(map[string]struct{})
	unique := make(map[string]model.AGUsageEvent)
	changed := false
	reparsed := 0

	var scanDirs []string
	seenDir := make(map[string]struct{})
	for _, root := range roots {
		r := strings.TrimSpace(root)
		if r == "" {
			continue
		}
		for _, sub := range []string{"sessions", "archived_sessions"} {
			dir := filepath.Clean(filepath.Join(r, sub))
			k := strings.ToLower(dir)
			if _, dup := seenDir[k]; dup {
				continue
			}
			seenDir[k] = struct{}{}
			if st, err := os.Stat(dir); err == nil && st.IsDir() {
				scanDirs = append(scanDirs, dir)
			}
		}
	}

	cancelled := false
	for _, dir := range scanDirs {
		if ctx != nil && ctx.Err() != nil {
			cancelled = true
			break
		}
		_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if ctx != nil && ctx.Err() != nil {
				cancelled = true
				return fs.SkipAll
			}
			if err != nil || d.IsDir() {
				return nil
			}
			if !strings.HasSuffix(strings.ToLower(d.Name()), ".jsonl") {
				return nil
			}
			cacheKey := strings.ToLower(filepath.ToSlash(path))
			activePaths[cacheKey] = struct{}{}
			stamp := agFileStamp(path)

			cached, hasCached := s.fileCache[cacheKey]
			needRead := forceReparseAll || !hasCached || stamp == "" || cached.Stamp != stamp
			var evs []model.AGUsageEvent
			if needRead {
				if parsed, ok := parseCodexRolloutJSONL(path); ok {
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
				if ev.ConversationID != "" {
					parsedConvs[ev.ConversationID] = struct{}{}
				}
				if _, dup := unique[ev.ID]; !dup {
					unique[ev.ID] = ev
				}
			}
			return nil
		})
		if cancelled {
			break
		}
	}
	if cancelled {
		out := make([]model.AGUsageEvent, len(s.cachedEvents))
		copy(out, s.cachedEvents)
		return out, false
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
		if _, active := parsedConvs[ev.ConversationID]; active {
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
	if s.dirtyDisk && (forceReparseAll || reparsed >= 8 || s.lastFlushAt == 0 || nowMs-s.lastFlushAt >= agCacheFlushMinMs) {
		s.flushDiskLocked(nowMs, forceReparseAll || reparsed >= 8 || s.lastFlushAt == 0)
	}
	out := make([]model.AGUsageEvent, len(all))
	copy(out, all)
	return out, changed
}

type codexTokenTuple struct {
	Input     int64
	Cached    int64
	Output    int64
	Reasoning int64
	Total     int64
}

func extractCodexTokenTuple(raw map[string]any) (codexTokenTuple, bool) {
	if raw == nil {
		return codexTokenTuple{}, false
	}
	inTok, hasIn := anyFloat(raw["input_tokens"])
	cached, _ := anyFloat(raw["cached_input_tokens"])
	if cached == 0 {
		cached, _ = anyFloat(raw["cache_read_input_tokens"])
	}
	outTok, hasOut := anyFloat(raw["output_tokens"])
	reason, _ := anyFloat(raw["reasoning_output_tokens"])
	tot, hasTot := anyFloat(raw["total_tokens"])
	if !hasIn && !hasOut && !hasTot {
		return codexTokenTuple{}, false
	}
	return codexTokenTuple{
		Input:     maxInt64(0, int64(inTok)),
		Cached:    maxInt64(0, int64(cached)),
		Output:    maxInt64(0, int64(outTok)),
		Reasoning: maxInt64(0, int64(reason)),
		Total:     maxInt64(0, int64(tot)),
	}, true
}

// parseCodexRolloutJSONL 流式解析单个 Codex rollout-*.jsonl，严格避免 total_token_usage 累计重复与 cached_input_tokens 双算。
func parseCodexRolloutJSONL(path string) ([]model.AGUsageEvent, bool) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer f.Close()

	baseName := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	convID := baseName
	projectPath := ""
	projectName := ""
	sessionSource := ""
	currentModel := ""

	var prevTotal codexTokenTuple
	hasPrevTotal := false
	stepIdx := 0
	var events []model.AGUsageEvent

	reader := bufio.NewReaderSize(f, 64*1024)
	lineNo := 0
	for {
		line, readErr := readBoundedJSONLLine(reader, codexMaxLineBytes)
		if len(line) > 0 {
			lineNo++
			trimmed := bytes.TrimSpace(line)
			if len(trimmed) > 0 && trimmed[0] == '{' {
				var doc map[string]any
				if json.Unmarshal(trimmed, &doc) == nil && doc != nil {
					typ := firstString(doc, "type")
					tsMs := parseTraeTimestampMs(doc["timestamp"])
					payload, _ := doc["payload"].(map[string]any)
					if payload == nil {
						payload = doc
					}
					switch typ {
					case "session_meta":
						if id := firstString(payload, "id", "session_id"); id != "" {
							convID = id
						}
						if cwd := firstString(payload, "cwd", "workspace"); cwd != "" {
							projectPath = cwd
							projectName = filepath.Base(filepath.Clean(cwd))
						}
						if src := firstString(payload, "source", "originator"); src != "" {
							sessionSource = src
						}
						if m := firstString(payload, "model"); m != "" && currentModel == "" {
							currentModel = m
						}
					case "turn_context":
						if m := firstString(payload, "model"); m != "" {
							currentModel = m
						}
						if cwd := firstString(payload, "cwd"); cwd != "" && projectPath == "" {
							projectPath = cwd
							projectName = filepath.Base(filepath.Clean(cwd))
						}
					case "event_msg":
						pType := firstString(payload, "type")
						switch pType {
						case "token_count":
							info, _ := payload["info"].(map[string]any)
							if info == nil {
								break
							}
							if m := firstString(info, "model"); m != "" {
								currentModel = m
							}
							lastMap, _ := info["last_token_usage"].(map[string]any)
							totMap, _ := info["total_token_usage"].(map[string]any)
							lastTuple, hasLast := extractCodexTokenTuple(lastMap)
							totTuple, hasTot := extractCodexTokenTuple(totMap)

							var delta codexTokenTuple
							hasDelta := false
							if hasTot {
								if hasPrevTotal {
									// 若累计值未变化，说明是重复快照（如仅 rate_limits 刷新），跳过防重复计数
									if totTuple.Input == prevTotal.Input && totTuple.Cached == prevTotal.Cached && totTuple.Output == prevTotal.Output && totTuple.Total == prevTotal.Total {
										break
									}
									if totTuple.Input >= prevTotal.Input && totTuple.Output >= prevTotal.Output {
										delta = codexTokenTuple{
											Input:     maxInt64(0, totTuple.Input-prevTotal.Input),
											Cached:    maxInt64(0, totTuple.Cached-prevTotal.Cached),
											Output:    maxInt64(0, totTuple.Output-prevTotal.Output),
											Reasoning: maxInt64(0, totTuple.Reasoning-prevTotal.Reasoning),
										}
										hasDelta = true
									} else if hasLast {
										delta = lastTuple
										hasDelta = true
									}
								} else {
									if hasLast && lastTuple.Input <= totTuple.Input && lastTuple.Output <= totTuple.Output && (totTuple.Input == lastTuple.Input || totTuple.Input == 0) {
										delta = lastTuple
									} else {
										delta = totTuple
									}
									hasDelta = true
								}
								prevTotal = totTuple
								hasPrevTotal = true
							} else if hasLast {
								delta = lastTuple
								hasDelta = true
							}

							if !hasDelta || (delta.Input == 0 && delta.Cached == 0 && delta.Output == 0) {
								break
							}
							// 关键防双算：Codex 的 input_tokens 包含 cached_input_tokens
							uncachedIn := delta.Input - delta.Cached
							if uncachedIn < 0 {
								uncachedIn = 0
							}
							cacheRead := delta.Cached
							outTok := delta.Output
							totalIn := uncachedIn + cacheRead
							var hitPct *float64
							if totalIn > 0 {
								v := math.Round((float64(cacheRead)/float64(totalIn)*100.0)*10) / 10
								hitPct = &v
							}
							modelName := model.NonEmptyOr(currentModel, "gpt-5-codex")
							stepIdx++
							events = append(events, model.AGUsageEvent{
								ID:              fmt.Sprintf("codex:%s:%d:%d", convID, tsMs, lineNo),
								ConversationID:  convID,
								StepIndex:       stepIdx,
								ProjectName:     projectName,
								ProjectPath:     projectPath,
								TimestampMs:     tsMs,
								Model:           modelName,
								Role:            sessionSource,
								Kind:            sessionSource,
								InputTokens:     uncachedIn,
								CacheReadTokens: cacheRead,
								OutputTokens:    outTok,
								ThinkingTokens:  delta.Reasoning,
								CacheHitPercent: hitPct,
								Status:          "success",
							})
						case "error", "turn_aborted":
							errMsg := firstString(payload, "message", "error", "reason")
							if errMsg == "" {
								break
							}
							stepIdx++
							events = append(events, model.AGUsageEvent{
								ID:             fmt.Sprintf("codex:err:%s:%d:%d", convID, tsMs, lineNo),
								ConversationID: convID,
								StepIndex:      stepIdx,
								ProjectName:    projectName,
								ProjectPath:    projectPath,
								TimestampMs:    tsMs,
								Model:          model.NonEmptyOr(currentModel, "gpt-5-codex"),
								Role:           sessionSource,
								Kind:           pType,
								Status:         "error",
								Error:          errMsg,
							})
						}
					}
				}
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			break
		}
	}
	return events, true
}

// readBoundedJSONLLine 读取单行 JSONL；若单行超过 maxBytes 则安全丢弃该超长行并继续读下一行，避免 OOM 或 bufio.Scanner 中断。
func readBoundedJSONLLine(r *bufio.Reader, maxBytes int) ([]byte, error) {
	var buf []byte
	exceeded := false
	for {
		chunk, isPrefix, err := r.ReadLine()
		if !exceeded {
			if len(buf)+len(chunk) > maxBytes {
				exceeded = true
				buf = nil
			} else {
				buf = append(buf, chunk...)
			}
		}
		if err != nil {
			if exceeded {
				return nil, err
			}
			return buf, err
		}
		if !isPrefix {
			if exceeded {
				return nil, nil
			}
			return buf, nil
		}
	}
}
