package antigravity

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/ai/spi"
)

const (
	convScanMinIntervalMs = 8 * 1000
	convMaxSQLiteBytes    = 256 * 1024 * 1024
	convArchiveRetMs      = 90 * 24 * 60 * 60 * 1000
	convArchiveMaxReqs    = 20000
)

var reConvDBFile = regexp.MustCompile(`^[\w-]+\.db$`)

type convFileEntry struct {
	Stamp  string           `json:"stamp"`
	Events []spi.UsageEvent `json:"events"`
}

type roSQLiteHandle struct {
	db       *sql.DB
	lastUsed time.Time
}

type convDBScanner struct {
	mu             sync.Mutex
	homeDir        string
	cacheDir       string
	isolatedHost   bool
	store          *convCacheStore
	loaded         bool
	fileCache      map[string]convFileEntry
	archiveConvs   map[string][]spi.UsageEvent
	tailCursors    map[string]*convTailCursor
	lastScanAt     int64
	lastPruneAt    int64
	cached         []spi.UsageEvent
	cachedFound    bool
	cachedBoundSig string

	roMu         sync.Mutex
	roConns      map[string]*roSQLiteHandle
	roSweepTimer *time.Timer

	flushMu      sync.Mutex
	pendingDelta *convCacheDelta
	flushTimer   *time.Timer

	scanFlightMu sync.Mutex
	scanFlight   *convScanCall

	smartMu      sync.Mutex
	smartStatus  spi.SmartRefreshStatus
	smartHistory []int64
}

type convScanCall struct {
	done   chan struct{}
	events []spi.UsageEvent
	found  bool
}

func newConvDBScanner(homeDir, cacheDir string, isolated bool) *convDBScanner {
	return &convDBScanner{
		homeDir:      homeDir,
		cacheDir:     cacheDir,
		isolatedHost: isolated,
		store:        newConvCacheStore(cacheDir),
		fileCache:    make(map[string]convFileEntry),
		archiveConvs: make(map[string][]spi.UsageEvent),
		tailCursors:  make(map[string]*convTailCursor),
		roConns:      make(map[string]*roSQLiteHandle),
	}
}

func (s *convDBScanner) dataDirs() []string {
	var cands []string
	if !s.isolatedHost {
		if c := strings.TrimSpace(os.Getenv("ANTIGRAVITY_APP_DATA_DIR")); c != "" {
			cands = append(cands, c)
		}
	}
	if s.homeDir != "" {
		cands = append(cands, filepath.Join(s.homeDir, ".gemini", "antigravity"))
		if !s.isolatedHost {
			if c := strings.TrimSpace(os.Getenv("ANTIGRAVITY_CLI_DATA_DIR")); c != "" {
				cands = append(cands, c)
			} else {
				cands = append(cands, filepath.Join(s.homeDir, ".gemini", "antigravity-cli"))
			}
		} else {
			cands = append(cands, filepath.Join(s.homeDir, ".gemini", "antigravity-cli"))
		}
	}
	seen := map[string]bool{}
	var out []string
	for _, d := range cands {
		cl := filepath.Clean(d)
		k := strings.ToLower(cl)
		if !seen[k] {
			seen[k] = true
			out = append(out, cl)
		}
	}
	return out
}

func (s *convDBScanner) ensureLoaded() {
	s.mu.Lock()
	if s.loaded {
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()

	files, archive := s.store.LoadAll()

	s.mu.Lock()
	if !s.loaded {
		s.fileCache = files
		s.archiveConvs = archive
		s.loaded = true
	}
	s.mu.Unlock()
}

func (s *convDBScanner) Scan(ctx context.Context, bypassThrottle, forceAll bool) ([]spi.UsageEvent, bool) {
	return s.ScanWithBoundDirs(ctx, bypassThrottle, forceAll, nil)
}

func (s *convDBScanner) ScanWithBoundDirs(ctx context.Context, bypassThrottle, forceAll bool, boundDirs []boundConvDir) ([]spi.UsageEvent, bool) {
	s.ensureLoaded()

	nowMs := time.Now().UnixMilli()
	s.mu.Lock()
	if !bypassThrottle && !forceAll && s.lastScanAt > 0 && nowMs-s.lastScanAt < convScanMinIntervalMs && s.cached != nil {
		cp := append([]spi.UsageEvent(nil), s.cached...)
		found := s.cachedFound
		s.mu.Unlock()
		return cp, found
	}
	s.mu.Unlock()

	// 同平台并发扫描走 SingleFlight 合并，避免后台 20s 轮询与前台弹窗互相穿透重复扫盘。
	if !forceAll {
		s.scanFlightMu.Lock()
		if call := s.scanFlight; call != nil {
			s.scanFlightMu.Unlock()
			select {
			case <-call.done:
				return append([]spi.UsageEvent(nil), call.events...), call.found
			case <-ctxDone(ctx):
				s.mu.Lock()
				cp := append([]spi.UsageEvent(nil), s.cached...)
				found := s.cachedFound
				s.mu.Unlock()
				return cp, found
			}
		}
		call := &convScanCall{done: make(chan struct{})}
		s.scanFlight = call
		s.scanFlightMu.Unlock()

		evs, found := s.runScanConcurrent(ctx, forceAll, boundDirs)
		call.events = evs
		call.found = found
		close(call.done)

		s.scanFlightMu.Lock()
		if s.scanFlight == call {
			s.scanFlight = nil
		}
		s.scanFlightMu.Unlock()
		return append([]spi.UsageEvent(nil), evs...), found
	}

	evs, found := s.runScanConcurrent(ctx, forceAll, boundDirs)
	return append([]spi.UsageEvent(nil), evs...), found
}

func ctxDone(ctx context.Context) <-chan struct{} {
	if ctx == nil {
		return nil
	}
	return ctx.Done()
}

type convFileCandidate struct {
	dbPath     string
	cacheKey   string
	convID     string
	stamp      string
	accountKey string
}

type convParseResult struct {
	cand   convFileCandidate
	events []spi.UsageEvent
	ok     bool
}

func (s *convDBScanner) runScanConcurrent(ctx context.Context, forceAll bool, boundDirs []boundConvDir) ([]spi.UsageEvent, bool) {
	nowMs := time.Now().UnixMilli()

	// 1. 锁外枚举全部目标目录中的 .db 文件与轻量 stamp（仅 stat，零重 IO）。
	sources := make([]boundConvDir, 0, len(s.dataDirs())+len(boundDirs))
	seenDirs := map[string]bool{}
	for _, b := range boundDirs {
		cl := filepath.Clean(b.Dir)
		lk := strings.ToLower(cl)
		if cl != "" && !seenDirs[lk] {
			seenDirs[lk] = true
			sources = append(sources, boundConvDir{Dir: cl, AccountKey: b.AccountKey})
		}
	}
	for _, d := range s.dataDirs() {
		cl := filepath.Clean(d)
		lk := strings.ToLower(cl)
		if cl != "" && !seenDirs[lk] {
			seenDirs[lk] = true
			sources = append(sources, boundConvDir{Dir: cl})
		}
	}

	candidates := make([]convFileCandidate, 0, 64)
	activePaths := make(map[string]bool, 64)
	foundLocal := false
	for _, src := range sources {
		if ctx != nil && ctx.Err() != nil {
			break
		}
		convDir := filepath.Join(src.Dir, "conversations")
		entries, err := os.ReadDir(convDir)
		if err != nil {
			continue
		}
		for _, ent := range entries {
			if ent.IsDir() || !reConvDBFile.MatchString(ent.Name()) {
				continue
			}
			foundLocal = true
			dbPath := filepath.Join(convDir, ent.Name())
			cacheKey := strings.ToLower(filepath.ToSlash(dbPath))
			activePaths[cacheKey] = true
			convID := strings.TrimSuffix(ent.Name(), ".db")
			stamp := convFileStampFromEntry(dbPath, ent) + "|" + convFileStamp(dbPath+"-wal")
			candidates = append(candidates, convFileCandidate{
				dbPath:     dbPath,
				cacheKey:   cacheKey,
				convID:     convID,
				stamp:      stamp,
				accountKey: src.AccountKey,
			})
		}
	}

	var boundSigB strings.Builder
	for _, b := range sources {
		boundSigB.WriteString(strings.ToLower(b.Dir))
		boundSigB.WriteByte('=')
		boundSigB.WriteString(b.AccountKey)
		boundSigB.WriteByte('|')
	}
	boundSig := boundSigB.String()

	// 2. 短锁比对内存缓存，挑出真正需要重新解析的变更/冷文件列表。
	s.mu.Lock()
	cachedHits := make(map[string][]spi.UsageEvent, len(candidates))
	toParse := make([]convFileCandidate, 0, 16)
	for _, cand := range candidates {
		cached, ok := s.fileCache[cand.cacheKey]
		if !forceAll && ok && cand.stamp != "|" && cached.Stamp == cand.stamp {
			cachedHits[cand.cacheKey] = cached.Events
		} else {
			toParse = append(toParse, cand)
		}
	}
	// 零变更快速短路：无新增/修改/删除文件且绑定目录与过期修剪窗口未变，直接复用已排序缓存（跳过 20k 事件重建与 sort.Slice）。
	if !forceAll &&
		len(toParse) == 0 &&
		len(activePaths) == len(s.fileCache) &&
		s.cached != nil &&
		s.cachedFound == foundLocal &&
		s.cachedBoundSig == boundSig &&
		s.lastPruneAt > 0 && nowMs-s.lastPruneAt < 3600*1000 {
		s.lastScanAt = nowMs
		out := s.cached
		s.mu.Unlock()
		return out, foundLocal
	}
	s.mu.Unlock()

	// 3. 锁外启动多核有界 Worker Pool 并发解析全部变更/未缓存的 .db 会话库。
	parsedResults := parseConvCandidatesConcurrent(ctx, toParse)

	// 4. 短锁合并内存缓存与归档会话，并计算最小增量 SQLite 写集。
	cutoff := nowMs - convArchiveRetMs
	delta := convCacheDelta{
		Upserts:         make(map[string]convFileEntry, len(parsedResults)),
		ArchiveUpserts:  make(map[string][]spi.UsageEvent),
		ArchivePruneMin: cutoff,
	}

	s.mu.Lock()
	for _, res := range parsedResults {
		if res.ok {
			ent := convFileEntry{Stamp: res.cand.stamp, Events: res.events}
			s.fileCache[res.cand.cacheKey] = ent
			delta.Upserts[res.cand.cacheKey] = ent
			cachedHits[res.cand.cacheKey] = res.events
		} else if prev, ok := s.fileCache[res.cand.cacheKey]; ok {
			cachedHits[res.cand.cacheKey] = prev.Events
		}
	}

	parsedConvs := make(map[string]bool, len(candidates))
	unique := make(map[string]spi.UsageEvent, len(candidates)*8)
	for _, cand := range candidates {
		parsedConvs[cand.convID] = true
		for _, ev := range cachedHits[cand.cacheKey] {
			if cand.accountKey != "" {
				ev.AccountEmail = cand.accountKey
			}
			if _, dup := unique[ev.ID]; !dup {
				unique[ev.ID] = ev
			}
		}
	}

	// 将已从磁盘删除但仍在 90 天保留期内的会话迁入 archiveConvs，不丢失历史数据。
	for k, ent := range s.fileCache {
		if activePaths[k] {
			continue
		}
		delete(s.fileCache, k)
		delta.DeletedKeys = append(delta.DeletedKeys, k)
		var kept []spi.UsageEvent
		convID := ""
		for _, ev := range ent.Events {
			if ev.TimestampMs >= cutoff {
				kept = append(kept, ev)
				if convID == "" {
					convID = ev.ConversationID
				}
			}
		}
		if convID != "" && len(kept) > 0 {
			s.archiveConvs[convID] = kept
			delta.ArchiveUpserts[convID] = kept
		}
	}

	// 合并仍有效的已归档历史会话，同时清理超 90 天条目。
	for cid, evs := range s.archiveConvs {
		if parsedConvs[cid] {
			continue
		}
		hasFresh := false
		for _, ev := range evs {
			if ev.TimestampMs >= cutoff {
				hasFresh = true
				if _, dup := unique[ev.ID]; !dup {
					unique[ev.ID] = ev
				}
			}
		}
		if !hasFresh {
			delete(s.archiveConvs, cid)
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

	s.cached = all
	s.cachedFound = foundLocal
	s.cachedBoundSig = boundSig
	s.lastScanAt = nowMs
	s.lastPruneAt = nowMs
	s.mu.Unlock()

	// 5. 锁外执行增量 SQLite 单行持久化（仅在有文件变动时触发，耗时 <5ms）。
	if len(delta.Upserts) > 0 || len(delta.DeletedKeys) > 0 || len(delta.ArchiveUpserts) > 0 {
		s.store.SaveDelta(delta)
	}
	return all, foundLocal
}

func parseConvCandidatesConcurrent(ctx context.Context, jobs []convFileCandidate) []convParseResult {
	n := len(jobs)
	if n == 0 {
		return nil
	}
	results := make([]convParseResult, n)
	if n == 1 {
		evs, ok := readConversationDBEvents(jobs[0].dbPath, jobs[0].convID)
		results[0] = convParseResult{cand: jobs[0], events: evs, ok: ok}
		return results
	}
	workers := runtime.NumCPU()
	if workers < 2 {
		workers = 2
	} else if workers > 6 {
		workers = 6
	}
	if workers > n {
		workers = n
	}

	idxCh := make(chan int, n)
	for i := 0; i < n; i++ {
		idxCh <- i
	}
	close(idxCh)

	var wg sync.WaitGroup
	wg.Add(workers)
	for w := 0; w < workers; w++ {
		go func() {
			defer wg.Done()
			for idx := range idxCh {
				if ctx != nil && ctx.Err() != nil {
					return
				}
				cand := jobs[idx]
				evs, ok := readConversationDBEvents(cand.dbPath, cand.convID)
				results[idx] = convParseResult{cand: cand, events: evs, ok: ok}
			}
		}()
	}
	wg.Wait()
	return results
}

func convFileStampFromEntry(path string, ent os.DirEntry) string {
	if ent != nil {
		if st, err := ent.Info(); err == nil {
			return fmt.Sprintf("%d:%d", st.ModTime().UnixMilli(), st.Size())
		}
	}
	return convFileStamp(path)
}

func convFileStamp(path string) string {
	st, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d:%d", st.ModTime().UnixMilli(), st.Size())
}
