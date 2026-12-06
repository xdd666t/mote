package aihub

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/core/persistence"
)

const (
	agDBCacheVersion      = 1
	agArchiveRetentionMs  = 90 * 24 * 60 * 60 * 1000
	agArchiveMaxRequests  = 20000
	agScanMinIntervalMs   = 15 * 1000
	agCacheFlushMinMs     = 120 * 1000
	agMaxSingleCacheBytes = 32 * 1024 * 1024
)

var reAGConvDBFile = regexp.MustCompile(`^[\w-]+\.db$`)

type agFileEventsEntry struct {
	Stamp  string         `json:"stamp"`
	Events []AGUsageEvent `json:"events"`
}

type agDBEventsCacheDisk struct {
	Version int                          `json:"version"`
	Files   map[string]agFileEventsEntry `json:"files"`
}

// agUsageDBScanner 维护 Antigravity 会话数据库的增量指纹缓存与 90 天归档合并。
type agUsageDBScanner struct {
	mu           sync.Mutex
	homeDir      string
	cacheDir     string
	isolatedHost bool
	loadedDisk   bool
	fileCache    map[string]agFileEventsEntry
	archive      []AGUsageEvent
	lastScanAt   int64
	lastFlushAt  int64
	cachedEvents []AGUsageEvent
	dirtyDisk    bool
}

func newAGUsageDBScanner(homeDir, cacheDir string, isolatedHost bool) *agUsageDBScanner {
	return &agUsageDBScanner{
		homeDir:      homeDir,
		cacheDir:     cacheDir,
		isolatedHost: isolatedHost,
		fileCache:    make(map[string]agFileEventsEntry),
	}
}

func (s *agUsageDBScanner) dataDirs() []string {
	var candidates []string
	if !s.isolatedHost {
		if custom := strings.TrimSpace(os.Getenv("ANTIGRAVITY_APP_DATA_DIR")); custom != "" {
			candidates = append(candidates, custom)
		}
	}
	if strings.TrimSpace(s.homeDir) != "" {
		candidates = append(candidates, filepath.Join(s.homeDir, ".gemini", "antigravity"))
		if !s.isolatedHost {
			if cliCustom := strings.TrimSpace(os.Getenv("ANTIGRAVITY_CLI_DATA_DIR")); cliCustom != "" {
				candidates = append(candidates, cliCustom)
			} else {
				candidates = append(candidates, filepath.Join(s.homeDir, ".gemini", "antigravity-cli"))
			}
		} else {
			candidates = append(candidates, filepath.Join(s.homeDir, ".gemini", "antigravity-cli"))
		}
	}
	seen := make(map[string]struct{}, len(candidates))
	out := make([]string, 0, len(candidates))
	for _, dir := range candidates {
		cleaned := filepath.Clean(dir)
		key := strings.ToLower(cleaned)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, cleaned)
	}
	return out
}

func (s *agUsageDBScanner) loadDiskLocked() {
	if s.loadedDisk || s.cacheDir == "" {
		s.loadedDisk = true
		return
	}
	s.loadedDisk = true
	if raw, err := readFileLimited(filepath.Join(s.cacheDir, "db_events_cache_v1.json"), agMaxSingleCacheBytes); err == nil {
		var disk agDBEventsCacheDisk
		if json.Unmarshal(raw, &disk) == nil && disk.Version == agDBCacheVersion && disk.Files != nil {
			for k, v := range disk.Files {
				s.fileCache[k] = v
			}
		}
	}
	if raw, err := readFileLimited(filepath.Join(s.cacheDir, "usage_archive_v1.json"), agMaxSingleCacheBytes); err == nil {
		var archived []AGUsageEvent
		if json.Unmarshal(raw, &archived) == nil {
			s.archive = archived
		}
	}
}

func (s *agUsageDBScanner) flushDiskLocked(nowMs int64, force bool) {
	if s.cacheDir == "" || !s.dirtyDisk {
		return
	}
	if !force && nowMs-s.lastFlushAt < agCacheFlushMinMs {
		return
	}
	if err := os.MkdirAll(s.cacheDir, 0o700); err != nil {
		return
	}
	if b, err := json.Marshal(agDBEventsCacheDisk{Version: agDBCacheVersion, Files: s.fileCache}); err == nil {
		_ = persistence.AtomicWriteFile(filepath.Join(s.cacheDir, "db_events_cache_v1.json"), b, 0o600)
	}
	if b, err := json.Marshal(s.archive); err == nil {
		_ = persistence.AtomicWriteFile(filepath.Join(s.cacheDir, "usage_archive_v1.json"), b, 0o600)
	}
	s.dirtyDisk = false
	s.lastFlushAt = nowMs
}

// HasQuickChanges 仅做轻量的 stat 检查判断会话目录中是否有 .db 或 -wal 指纹变动，用于后台智能刷新低开销轮询。
func (s *agUsageDBScanner) HasQuickChanges() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadDiskLocked()
	if s.lastScanAt == 0 {
		return true
	}
	for _, dir := range s.dataDirs() {
		convDir := filepath.Join(dir, "conversations")
		entries, err := os.ReadDir(convDir)
		if err != nil {
			continue
		}
		for _, ent := range entries {
			if ent.IsDir() || !reAGConvDBFile.MatchString(ent.Name()) {
				continue
			}
			dbPath := filepath.Join(convDir, ent.Name())
			cacheKey := strings.ToLower(filepath.ToSlash(dbPath))
			mainStamp := agFileStamp(dbPath)
			walStamp, walOK := agWalFileStamp(dbPath + "-wal")
			if !walOK || mainStamp == "" {
				return true
			}
			stamp := mainStamp + "|" + walStamp
			if cached, ok := s.fileCache[cacheKey]; !ok || cached.Stamp != stamp {
				return true
			}
		}
	}
	return false
}

// Scan 增量扫描本地所有 Antigravity 会话 SQLite 库，返回按时间降序排列的全部请求事件与是否有变更。
func (s *agUsageDBScanner) Scan(force bool) ([]AGUsageEvent, bool) {
	return s.ScanCtx(context.Background(), force)
}

// ScanCtx 支持外部 context 取消中断的增量扫描，确保退出/关机时毫秒级回收。
func (s *agUsageDBScanner) ScanCtx(ctx context.Context, force bool) ([]AGUsageEvent, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadDiskLocked()

	nowMs := time.Now().UnixMilli()
	if !force && s.lastScanAt > 0 && nowMs-s.lastScanAt < agScanMinIntervalMs && s.cachedEvents != nil {
		out := make([]AGUsageEvent, len(s.cachedEvents))
		copy(out, s.cachedEvents)
		return out, false
	}

	activePaths := make(map[string]struct{})
	parsedConvs := make(map[string]struct{})
	unique := make(map[string]AGUsageEvent)
	changed := false
	reparsedCount := 0

	for _, dir := range s.dataDirs() {
		if ctx != nil && ctx.Err() != nil {
			out := make([]AGUsageEvent, len(s.cachedEvents))
			copy(out, s.cachedEvents)
			return out, false
		}
		convDir := filepath.Join(dir, "conversations")
		entries, err := os.ReadDir(convDir)
		if err != nil {
			continue
		}
		for _, ent := range entries {
			if ctx != nil && ctx.Err() != nil {
				out := make([]AGUsageEvent, len(s.cachedEvents))
				copy(out, s.cachedEvents)
				return out, false
			}
			if ent.IsDir() || !reAGConvDBFile.MatchString(ent.Name()) {
				continue
			}
			dbPath := filepath.Join(convDir, ent.Name())
			cacheKey := strings.ToLower(filepath.ToSlash(dbPath))
			activePaths[cacheKey] = struct{}{}
			convID := strings.TrimSuffix(ent.Name(), ".db")

			mainStamp := agFileStamp(dbPath)
			walStamp, walOK := agWalFileStamp(dbPath + "-wal")
			stamp := ""
			if walOK && mainStamp != "" {
				stamp = mainStamp + "|" + walStamp
			}

			cached, hasCached := s.fileCache[cacheKey]
			needRead := force || !hasCached || stamp == "" || cached.Stamp != stamp
			var evs []AGUsageEvent
			if needRead {
				if decoded, ok := readAGConversationEvents(dbPath, convID); ok {
					evs = decoded
					if stamp != "" {
						s.fileCache[cacheKey] = agFileEventsEntry{Stamp: stamp, Events: decoded}
					}
					changed = true
					reparsedCount++
				} else if hasCached {
					evs = cached.Events
				} else {
					continue
				}
			} else {
				evs = cached.Events
			}
			parsedConvs[convID] = struct{}{}
			for _, ev := range evs {
				if _, dup := unique[ev.ID]; !dup {
					unique[ev.ID] = ev
				}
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
		if _, active := parsedConvs[ev.ConversationID]; active {
			continue
		}
		if _, dup := unique[ev.ID]; !dup {
			unique[ev.ID] = ev
		}
	}

	all := make([]AGUsageEvent, 0, len(unique))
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
		nextArchive := make([]AGUsageEvent, 0, minInt(len(all), agArchiveMaxRequests))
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
	if s.dirtyDisk && (force || reparsedCount >= 8 || s.lastFlushAt == 0 || nowMs-s.lastFlushAt >= agCacheFlushMinMs) {
		s.flushDiskLocked(nowMs, force || reparsedCount >= 8 || s.lastFlushAt == 0)
	}

	out := make([]AGUsageEvent, len(all))
	copy(out, all)
	return out, changed
}
