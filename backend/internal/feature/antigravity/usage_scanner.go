package antigravity

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/persistence"
)

const (
	convScanMinIntervalMs = 15 * 1000
	convMaxSQLiteBytes    = 256 * 1024 * 1024
	convArchiveRetMs      = 90 * 24 * 60 * 60 * 1000
	convArchiveMaxReqs    = 20000
)

var reConvDBFile = regexp.MustCompile(`^[\w-]+\.db$`)

type convFileEntry struct {
	Stamp  string           `json:"stamp"`
	Events []spi.UsageEvent `json:"events"`
}

type convDBScanner struct {
	mu           sync.Mutex
	homeDir      string
	cacheDir     string
	isolatedHost bool
	loaded       bool
	fileCache    map[string]convFileEntry
	archive      []spi.UsageEvent
	lastScanAt   int64
	cached       []spi.UsageEvent
	dirty        bool

	smartMu      sync.Mutex
	smartStatus  spi.SmartRefreshStatus
	smartHistory []int64
}

func newConvDBScanner(homeDir, cacheDir string, isolated bool) *convDBScanner {
	return &convDBScanner{
		homeDir: homeDir, cacheDir: cacheDir, isolatedHost: isolated,
		fileCache: make(map[string]convFileEntry),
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

func (s *convDBScanner) loadDiskLocked() {
	if s.loaded || s.cacheDir == "" {
		s.loaded = true
		return
	}
	s.loaded = true
	if raw, err := os.ReadFile(filepath.Join(s.cacheDir, "db_events_cache_v1.json")); err == nil {
		var disk struct {
			Files map[string]convFileEntry `json:"files"`
		}
		if json.Unmarshal(raw, &disk) == nil && disk.Files != nil {
			s.fileCache = disk.Files
		}
	}
	if raw, err := os.ReadFile(filepath.Join(s.cacheDir, "usage_archive_v1.json")); err == nil {
		var arch []spi.UsageEvent
		if json.Unmarshal(raw, &arch) == nil {
			s.archive = arch
		}
	}
}

func (s *convDBScanner) flushDiskLocked() {
	if s.cacheDir == "" || !s.dirty {
		return
	}
	_ = os.MkdirAll(s.cacheDir, 0o700)
	if b, err := json.Marshal(struct {
		Files map[string]convFileEntry `json:"files"`
	}{Files: s.fileCache}); err == nil {
		_ = persistence.AtomicWriteFile(filepath.Join(s.cacheDir, "db_events_cache_v1.json"), b, 0o600)
	}
	if b, err := json.Marshal(s.archive); err == nil {
		_ = persistence.AtomicWriteFile(filepath.Join(s.cacheDir, "usage_archive_v1.json"), b, 0o600)
	}
	s.dirty = false
}

func (s *convDBScanner) Scan(ctx context.Context, bypassThrottle, forceAll bool) ([]spi.UsageEvent, bool) {
	return s.ScanWithBoundDirs(ctx, bypassThrottle, forceAll, nil)
}

func (s *convDBScanner) ScanWithBoundDirs(ctx context.Context, bypassThrottle, forceAll bool, boundDirs []boundConvDir) ([]spi.UsageEvent, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadDiskLocked()

	nowMs := time.Now().UnixMilli()
	if !bypassThrottle && !forceAll && s.lastScanAt > 0 && nowMs-s.lastScanAt < convScanMinIntervalMs && s.cached != nil {
		return append([]spi.UsageEvent(nil), s.cached...), len(s.cached) > 0
	}

	activePaths := map[string]bool{}
	parsedConvs := map[string]bool{}
	unique := map[string]spi.UsageEvent{}
	changed, foundLocal := false, false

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
			stamp := convFileStamp(dbPath) + "|" + convFileStamp(dbPath+"-wal")
			cached, ok := s.fileCache[cacheKey]
			var evs []spi.UsageEvent
			if forceAll || !ok || stamp == "|" || cached.Stamp != stamp {
				if decoded, dOK := readConversationDBEvents(dbPath, convID); dOK {
					evs = decoded
					s.fileCache[cacheKey] = convFileEntry{Stamp: stamp, Events: decoded}
					changed = true
				} else if ok {
					evs = cached.Events
				}
			} else {
				evs = cached.Events
			}
			parsedConvs[convID] = true
			for _, ev := range evs {
				if src.AccountKey != "" {
					ev.AccountEmail = src.AccountKey
				}
				if _, dup := unique[ev.ID]; !dup {
					unique[ev.ID] = ev
				}
			}
		}
	}
	for k := range s.fileCache {
		if !activePaths[k] {
			delete(s.fileCache, k)
			changed = true
		}
	}
	cutoff := nowMs - convArchiveRetMs
	for _, ev := range s.archive {
		if ev.TimestampMs >= cutoff && !parsedConvs[ev.ConversationID] {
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
		if len(all) > convArchiveMaxReqs {
			s.archive = append([]spi.UsageEvent(nil), all[:convArchiveMaxReqs]...)
		} else {
			s.archive = append([]spi.UsageEvent(nil), all...)
		}
		s.dirty = true
		s.flushDiskLocked()
	}
	s.cached = all
	s.lastScanAt = nowMs
	return append([]spi.UsageEvent(nil), all...), foundLocal
}

func convFileStamp(path string) string {
	st, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d:%d", st.ModTime().UnixMilli(), st.Size())
}

func openReadOnlySQLiteCopy(dbPath string) (*sql.DB, func(), error) {
	tmpDir, err := os.MkdirTemp("", "mote-ag-sqlite-*")
	if err != nil {
		return nil, nil, err
	}
	snapPath := filepath.Join(tmpDir, "snap.db")
	copyLimited := func(src, dst string) error {
		in, e := os.Open(src)
		if e != nil {
			return e
		}
		defer in.Close()
		if st, sErr := in.Stat(); sErr == nil && st.Size() > convMaxSQLiteBytes {
			return fmt.Errorf("sqlite snapshot exceeds limit")
		}
		out, e := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if e != nil {
			return e
		}
		_, cpErr := io.Copy(out, io.LimitReader(in, convMaxSQLiteBytes+1))
		if cErr := out.Close(); cpErr == nil {
			cpErr = cErr
		}
		return cpErr
	}
	if err := copyLimited(dbPath, snapPath); err != nil {
		_ = os.RemoveAll(tmpDir)
		return nil, nil, err
	}
	for _, suf := range []string{"-wal", "-journal"} {
		if st, sErr := os.Stat(dbPath + suf); sErr == nil && !st.IsDir() && st.Size() > 0 {
			_ = copyLimited(dbPath+suf, snapPath+suf)
		}
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(snapPath)+"?_pragma=busy_timeout(1000)")
	if err != nil {
		_ = os.RemoveAll(tmpDir)
		return nil, nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA query_only=ON;"); err != nil {
		_ = db.Close()
		_ = os.RemoveAll(tmpDir)
		return nil, nil, err
	}
	return db, func() { _ = db.Close(); _ = os.RemoveAll(tmpDir) }, nil
}

func readConversationDBEvents(dbPath, conversationID string) ([]spi.UsageEvent, bool) {
	db, cleanup, err := openReadOnlySQLiteCopy(dbPath)
	if err != nil {
		return nil, false
	}
	defer cleanup()

	type decodedGen struct {
		idx                        int
		execID, errStr, model, req string
		role                       string
		steps                      []int
		modelEnum, execEnum        int64
		inTok, cacheTok, outTok    int64
		thinkTok, respTok          int64
		retries                    int
		retryErrs                  []string
		ttftMs, streamMs           *float64
	}
	var gens []decodedGen
	if rows, qErr := db.Query("SELECT idx, data FROM gen_metadata ORDER BY idx"); qErr == nil {
		for rows.Next() {
			var idx int
			var raw []byte
			if rows.Scan(&idx, &raw) != nil {
				continue
			}
			gen := decodePBMessage(raw)
			chat := gen.nested(1)
			planExec := gen.nested(3).nested(60)
			u := chat.nested(4)
			mEnum, eEnum := chat.firstInt(3, 0), planExec.firstInt(1, 0)
			modelName := spi.NonEmptyOr(chat.firstString(21), spi.NonEmptyOr(chat.firstString(19), knownModelEnums[mEnum]))
			var steps []int
			for _, v := range gen[2] {
				if v.wire == 0 {
					steps = append(steps, int(v.varint))
				} else if v.wire == 2 {
					for off := 0; off < len(v.bytes); {
						num, next, rErr := pbReadVarint(v.bytes, off)
						if rErr != nil {
							break
						}
						steps = append(steps, int(num))
						off = next
					}
				}
			}
			role := ""
			if eEnum > 0 {
				if mEnum == eEnum {
					role = "execution"
				} else {
					role = "planner"
				}
			}
			reqID := ""
			for _, ev := range chat[20] {
				if ev.wire == 2 {
					em := decodePBMessage(ev.bytes)
					if em.firstString(1) == "request_id" {
						reqID = em.firstString(2)
						break
					}
				}
			}
			var rErrs []string
			for _, ev := range chat[17] {
				if ev.wire == 2 {
					if m := strings.TrimSpace(decodePBMessage(ev.bytes).firstString(3)); m != "" {
						rErrs = append(rErrs, m)
					}
				}
			}
			gens = append(gens, decodedGen{
				idx: idx, execID: gen.firstString(4), errStr: gen.firstString(5), model: modelName, req: reqID,
				role: role, steps: steps, modelEnum: mEnum, execEnum: eEnum,
				inTok: max(int64(0), u.firstInt(2, 0)), cacheTok: max(int64(0), u.firstInt(5, 0)),
				outTok: max(int64(0), u.firstInt(3, 0)), thinkTok: max(int64(0), u.firstInt(9, 0)),
				respTok: max(int64(0), u.firstInt(10, 0)), retries: int(max(int64(0), chat.firstInt(14, 0))),
				retryErrs: rErrs, ttftMs: pbTimestampMs(chat.firstBytes(11)), streamMs: pbTimestampMs(chat.firstBytes(12)),
			})
		}
		_ = rows.Close()
	}

	coveredSteps := make(map[int]struct{})
	coveredReqIDs := make(map[string]struct{})
	type stepModelHint struct {
		step, genIdx int
		modelEnum    int64
		modelName    string
	}
	var modelHints []stepModelHint
	var knownExecEnum int64
	for _, g := range gens {
		if knownExecEnum == 0 && g.execEnum > 0 {
			knownExecEnum = g.execEnum
		}
		maxStep := -1
		for _, si := range g.steps {
			coveredSteps[si] = struct{}{}
			if si > maxStep {
				maxStep = si
			}
		}
		if g.req != "" {
			coveredReqIDs[g.req] = struct{}{}
		}
		name := spi.NonEmptyOr(g.model, knownModelEnums[g.modelEnum])
		if name != "" {
			modelHints = append(modelHints, stepModelHint{step: maxStep, genIdx: g.idx, modelEnum: g.modelEnum, modelName: name})
		}
	}
	resolvePrecedingModel := func(stepIdx int, mEnum int64) string {
		var best, matching *stepModelHint
		later := func(a, b *stepModelHint) bool {
			return b == nil || a.step > b.step || (a.step == b.step && a.genIdx > b.genIdx)
		}
		for i := range modelHints {
			h := &modelHints[i]
			if h.step < 0 || h.step >= stepIdx {
				continue
			}
			if later(h, best) {
				best = h
			}
			if mEnum > 0 && h.modelEnum == mEnum && later(h, matching) {
				matching = h
			}
		}
		if matching != nil {
			return matching.modelName
		}
		if mEnum > 0 && knownModelEnums[mEnum] != "" {
			return knownModelEnums[mEnum]
		}
		if best != nil {
			return best.modelName
		}
		return ""
	}

	hasStepType, hasStatus, hasPayload := false, false, false
	if cols, cErr := db.Query("PRAGMA table_info(steps)"); cErr == nil {
		for cols.Next() {
			var cid, notnull, pk int
			var name, ctype string
			var dflt sql.NullString
			if cols.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk) == nil {
				switch name {
				case "step_type":
					hasStepType = true
				case "status":
					hasStatus = true
				case "step_payload":
					hasPayload = true
				}
			}
		}
		_ = cols.Close()
	}

	timings := map[int]agStepTiming{}
	var cpRows []agCheckpointRow
	stepSQL := "SELECT idx, metadata FROM steps ORDER BY idx"
	if hasStepType && hasStatus {
		stepSQL = "SELECT idx, step_type, status, metadata FROM steps ORDER BY idx"
	} else if hasStepType {
		stepSQL = "SELECT idx, step_type, metadata FROM steps ORDER BY idx"
	}
	if rows, sErr := db.Query(stepSQL); sErr == nil {
		for rows.Next() {
			var idx, stepType, status int
			var meta []byte
			var scanErr error
			if hasStepType && hasStatus {
				var stN, statN sql.NullInt64
				scanErr = rows.Scan(&idx, &stN, &statN, &meta)
				stepType, status = int(stN.Int64), int(statN.Int64)
			} else if hasStepType {
				var stN sql.NullInt64
				scanErr = rows.Scan(&idx, &stN, &meta)
				stepType = int(stN.Int64)
			} else {
				scanErr = rows.Scan(&idx, &meta)
			}
			if scanErr != nil {
				continue
			}
			m := decodePBMessage(meta)
			t := agStepTiming{
				created: pbTimestampMs(m.firstBytes(1)), viewable: pbTimestampMs(m.firstBytes(6)),
				finished: pbTimestampMs(m.firstBytes(7)), completed: pbTimestampMs(m.firstBytes(8)),
				started: pbTimestampMs(m.firstBytes(32)),
			}
			timings[idx] = t
			if hasStepType && stepType == 23 {
				cpRows = append(cpRows, agCheckpointRow{idx: idx, status: status, meta: m, timing: t})
			}
		}
		_ = rows.Close()
	}

	projName, projPath := "", ""
	var wsBlob []byte
	if db.QueryRow("SELECT data FROM trajectory_metadata_blob WHERE id = 'main'").Scan(&wsBlob) == nil && len(wsBlob) > 0 {
		for _, ent := range decodePBMessage(wsBlob)[1] {
			if ent.wire == 2 {
				w := decodePBMessage(ent.bytes)
				if uri := spi.NonEmptyOr(w.firstString(1), w.firstString(2)); uri != "" {
					projName, projPath = parseWorkspaceURI(uri)
					break
				}
			}
		}
	}

	events := make([]spi.UsageEvent, 0, len(gens)+len(cpRows))
	for _, g := range gens {
		if g.model == "" && g.errStr == "" && g.outTok == 0 && g.inTok == 0 && g.cacheTok == 0 {
			continue
		}
		var tsMs int64
		minStep := -1
		for _, si := range g.steps {
			if minStep < 0 || si < minStep {
				minStep = si
			}
			if t, ok := timings[si]; ok && t.created != nil {
				if tsMs == 0 || int64(*t.created) < tsMs {
					tsMs = int64(*t.created)
				}
			}
		}
		role := g.role
		if role == "" && knownExecEnum > 0 && g.modelEnum > 0 {
			if g.modelEnum == knownExecEnum {
				role = "execution"
			} else {
				role = "planner"
			}
		}
		ttftMs, streamMs := g.ttftMs, g.streamMs
		var stepDurMs *float64
		if len(g.steps) == 1 && (ttftMs == nil || streamMs == nil) {
			if t, ok := timings[g.steps[0]]; ok {
				start, end := t.created, t.finished
				if start == nil {
					start = t.started
				}
				if end == nil {
					end = t.completed
				}
				if ttftMs == nil {
					ttftMs = positiveElapsedMs(start, t.viewable)
				}
				if streamMs == nil {
					streamMs = positiveElapsedMs(t.viewable, end)
				}
				stepDurMs = positiveElapsedMs(start, end)
			}
		}
		spd := resolveAGRequestSpeed(g.outTok, ttftMs, streamMs, stepDurMs)
		var hitPct *float64
		if tot := g.inTok + g.cacheTok; tot > 0 {
			v := math.Round((float64(g.cacheTok)/float64(tot)*100.0)*10) / 10
			hitPct = &v
		}
		status := "recorded"
		if g.errStr != "" {
			status = "error"
		} else if g.outTok > 0 {
			status = "success"
		}
		evID := spi.NonEmptyOr(g.req, fmt.Sprintf("%s:%s:%d:%d:%s", conversationID, g.execID, g.idx, tsMs, g.model))
		events = append(events, spi.UsageEvent{
			ID: evID, ConversationID: conversationID, StepIndex: minStep, ProjectName: projName, ProjectPath: projPath,
			TimestampMs: tsMs, Model: g.model, Role: role, InputTokens: g.inTok, CacheReadTokens: g.cacheTok,
			OutputTokens: g.outTok, ThinkingTokens: g.thinkTok, ResponseTokens: g.respTok, CacheHitPercent: hitPct,
			TTFTMs: ttftMs, StreamingMs: streamMs, DurationMs: spd.DurationMs, TPSDurationMs: spd.TPSDurationMs,
			TPS: spd.TPS, WholeTPS: spd.WholeTPS, TPSMode: spd.TPSMode,
			Status: status, Error: g.errStr, Retries: g.retries, RetryErrors: g.retryErrs,
		})
	}
	events = append(events, extractAGCheckpointEvents(db, cpRows, coveredSteps, coveredReqIDs, resolvePrecedingModel, conversationID, projName, projPath, hasStatus, hasPayload)...)
	return events, true
}
