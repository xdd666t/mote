package antigravity

import (
	"database/sql"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"mote/backend/internal/ai/spi"
)

// convTailCursor 保存单个活跃会话 SQLite 库的增量读取游标，避免每次 WAL 变更对 31MB+ 会话库全表重扫。
type convTailCursor struct {
	lastGenIdx     int
	lastStepIdx    int
	lastDBSize     int64
	projName       string
	projPath       string
	knownExecEnum  int64
	timings        map[int]agStepTiming
	eventsByID     map[string]spi.UsageEvent
	lastStepActive bool
}

// readConversationDBIncremental 在存在游标且库未缩容/重建时仅读取 WHERE idx > lastIdx 的增量行，
// 相比全表扫描可将 30MB+ 活跃 WAL 的热读取耗时从几十毫秒压低至 < 2ms。
func readConversationDBIncremental(dbPath, conversationID string, cur *convTailCursor) (newEvents []spi.UsageEvent, allEvents []spi.UsageEvent, nextCur *convTailCursor, turnActive bool, ok bool) {
	st, err := os.Stat(dbPath)
	if err != nil || st.IsDir() || st.Size() > convMaxSQLiteBytes {
		return nil, nil, cur, false, false
	}

	// 冷启动或数据库被 VACUUM/重建：执行一次完整基线读取并建立游标。
	if cur == nil || st.Size() < cur.lastDBSize {
		db, cleanup, openErr := openDirectReadOnlySQLite(dbPath)
		if openErr != nil {
			db, cleanup, openErr = openReadOnlySQLiteCopy(dbPath)
			if openErr != nil {
				return nil, nil, cur, false, false
			}
		}
		defer cleanup()
		all, fullOK := readConversationDBEventsFromConn(db, conversationID)
		if !fullOK {
			return nil, nil, cur, false, false
		}
		built := buildConvTailCursor(db, st.Size(), all)
		return all, all, built, built.lastStepActive, true
	}

	db, cleanup, openErr := openDirectReadOnlySQLite(dbPath)
	if openErr != nil {
		return nil, nil, cur, false, false
	}
	defer cleanup()

	next := &convTailCursor{
		lastGenIdx:     cur.lastGenIdx,
		lastStepIdx:    cur.lastStepIdx,
		lastDBSize:     st.Size(),
		projName:       cur.projName,
		projPath:       cur.projPath,
		knownExecEnum:  cur.knownExecEnum,
		timings:        make(map[int]agStepTiming, len(cur.timings)+8),
		eventsByID:     make(map[string]spi.UsageEvent, len(cur.eventsByID)+4),
		lastStepActive: cur.lastStepActive,
	}
	for k, v := range cur.timings {
		next.timings[k] = v
	}
	for k, v := range cur.eventsByID {
		next.eventsByID[k] = v
	}

	// 1. 增量拉取新增 steps 的时间戳（用于新 gen_metadata 与回合进行态判定）。
	if sRows, sErr := db.Query("SELECT idx, metadata FROM steps WHERE idx > ? ORDER BY idx", cur.lastStepIdx); sErr == nil {
		for sRows.Next() {
			var idx int
			var meta []byte
			if sRows.Scan(&idx, &meta) != nil {
				continue
			}
			m := decodePBMessage(meta)
			t := agStepTiming{
				created: pbTimestampMs(m.firstBytes(1)), viewable: pbTimestampMs(m.firstBytes(6)),
				finished: pbTimestampMs(m.firstBytes(7)), completed: pbTimestampMs(m.firstBytes(8)),
				started: pbTimestampMs(m.firstBytes(32)),
			}
			next.timings[idx] = t
			if idx > next.lastStepIdx {
				next.lastStepIdx = idx
				next.lastStepActive = (t.finished == nil && t.completed == nil)
			}
		}
		_ = sRows.Close()
	} else if !strings.Contains(strings.ToLower(sErr.Error()), "no such table") {
		return nil, nil, cur, false, false
	}
	// 同时刷新最后一条 step 的完成态（前一次读到进行中，现在可能刚写入 finished/completed）。
	if next.lastStepIdx >= 0 {
		var meta []byte
		if db.QueryRow("SELECT metadata FROM steps WHERE idx = ?", next.lastStepIdx).Scan(&meta) == nil && len(meta) > 0 {
			m := decodePBMessage(meta)
			t := agStepTiming{
				created: pbTimestampMs(m.firstBytes(1)), viewable: pbTimestampMs(m.firstBytes(6)),
				finished: pbTimestampMs(m.firstBytes(7)), completed: pbTimestampMs(m.firstBytes(8)),
				started: pbTimestampMs(m.firstBytes(32)),
			}
			next.timings[next.lastStepIdx] = t
			next.lastStepActive = (t.finished == nil && t.completed == nil)
		}
	}

	// 2. 增量拉取新增 gen_metadata 行（WHERE idx > lastGenIdx），零全表扫描。
	rows, qErr := db.Query("SELECT idx, data FROM gen_metadata WHERE idx > ? ORDER BY idx", cur.lastGenIdx)
	if qErr != nil {
		if !strings.Contains(strings.ToLower(qErr.Error()), "no such table") {
			return nil, nil, cur, false, false
		}
	} else {
		for rows.Next() {
			var idx int
			var raw []byte
			if rows.Scan(&idx, &raw) != nil {
				continue
			}
			if idx > next.lastGenIdx {
				next.lastGenIdx = idx
			}
			ev, execEnum, valid := decodeSingleAGGenEvent(idx, raw, conversationID, next.projName, next.projPath, next.knownExecEnum, next.timings)
			if next.knownExecEnum == 0 && execEnum > 0 {
				next.knownExecEnum = execEnum
			}
			if !valid {
				continue
			}
			next.eventsByID[ev.ID] = ev
			newEvents = append(newEvents, ev)
		}
		_ = rows.Close()
	}

	allEvents = make([]spi.UsageEvent, 0, len(next.eventsByID))
	for _, ev := range next.eventsByID {
		allEvents = append(allEvents, ev)
	}
	return newEvents, allEvents, next, next.lastStepActive, true
}

func buildConvTailCursor(db *sql.DB, dbSize int64, allEvents []spi.UsageEvent) *convTailCursor {
	cur := &convTailCursor{
		lastGenIdx:  -1,
		lastStepIdx: -1,
		lastDBSize:  dbSize,
		timings:     make(map[int]agStepTiming, 16),
		eventsByID:  make(map[string]spi.UsageEvent, len(allEvents)),
	}
	for _, ev := range allEvents {
		cur.eventsByID[ev.ID] = ev
		if cur.projName == "" && ev.ProjectName != "" {
			cur.projName = ev.ProjectName
			cur.projPath = ev.ProjectPath
		}
	}
	var maxGen sql.NullInt64
	if db.QueryRow("SELECT MAX(idx) FROM gen_metadata").Scan(&maxGen) == nil && maxGen.Valid {
		cur.lastGenIdx = int(maxGen.Int64)
	}
	var maxStep sql.NullInt64
	if db.QueryRow("SELECT MAX(idx) FROM steps").Scan(&maxStep) == nil && maxStep.Valid {
		cur.lastStepIdx = int(maxStep.Int64)
		var meta []byte
		if db.QueryRow("SELECT metadata FROM steps WHERE idx = ?", cur.lastStepIdx).Scan(&meta) == nil && len(meta) > 0 {
			m := decodePBMessage(meta)
			t := agStepTiming{
				created: pbTimestampMs(m.firstBytes(1)), viewable: pbTimestampMs(m.firstBytes(6)),
				finished: pbTimestampMs(m.firstBytes(7)), completed: pbTimestampMs(m.firstBytes(8)),
				started: pbTimestampMs(m.firstBytes(32)),
			}
			cur.timings[cur.lastStepIdx] = t
			cur.lastStepActive = (t.finished == nil && t.completed == nil)
		}
	}
	return cur
}

func decodeSingleAGGenEvent(idx int, raw []byte, conversationID, projName, projPath string, knownExecEnum int64, timings map[int]agStepTiming) (spi.UsageEvent, int64, bool) {
	gen := decodePBMessage(raw)
	chat := gen.nested(1)
	planExec := gen.nested(3).nested(60)
	u := chat.nested(4)
	mEnum, eEnum := chat.firstInt(3, 0), planExec.firstInt(1, 0)
	modelName := spi.NonEmptyOr(chat.firstString(21), spi.NonEmptyOr(chat.firstString(19), knownModelEnums[mEnum]))
	errStr := gen.firstString(5)
	inTok := max(int64(0), u.firstInt(2, 0))
	cacheTok := max(int64(0), u.firstInt(5, 0))
	outTok := max(int64(0), u.firstInt(3, 0))
	if modelName == "" && errStr == "" && outTok == 0 && inTok == 0 && cacheTok == 0 {
		return spi.UsageEvent{}, eEnum, false
	}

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
	var tsMs int64
	minStep := -1
	for _, si := range steps {
		if minStep < 0 || si < minStep {
			minStep = si
		}
		if t, ok := timings[si]; ok && t.created != nil {
			if tsMs == 0 || int64(*t.created) < tsMs {
				tsMs = int64(*t.created)
			}
		}
	}
	if tsMs == 0 {
		tsMs = time.Now().UnixMilli()
	}

	role := ""
	effExec := eEnum
	if effExec == 0 {
		effExec = knownExecEnum
	}
	if effExec > 0 && mEnum > 0 {
		if mEnum == effExec {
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

	ttftMs, streamMs := pbTimestampMs(chat.firstBytes(11)), pbTimestampMs(chat.firstBytes(12))
	spd := resolveAGRequestSpeed(outTok, ttftMs, streamMs, nil)
	var hitPct *float64
	if tot := inTok + cacheTok; tot > 0 {
		v := math.Round((float64(cacheTok)/float64(tot)*100.0)*10) / 10
		hitPct = &v
	}
	status := "recorded"
	if errStr != "" {
		status = "error"
	} else if outTok > 0 {
		status = "success"
	}
	evID := spi.NonEmptyOr(reqID, fmt.Sprintf("%s:%s:%d:%d:%s", conversationID, gen.firstString(4), idx, tsMs, modelName))
	return spi.UsageEvent{
		ID: evID, ConversationID: conversationID, StepIndex: minStep, ProjectName: projName, ProjectPath: projPath,
		TimestampMs: tsMs, Model: modelName, Role: role, InputTokens: inTok, CacheReadTokens: cacheTok,
		OutputTokens: outTok, ThinkingTokens: max(int64(0), u.firstInt(9, 0)), ResponseTokens: max(int64(0), u.firstInt(10, 0)),
		CacheHitPercent: hitPct, TTFTMs: ttftMs, StreamingMs: streamMs, DurationMs: spd.DurationMs,
		TPSDurationMs: spd.TPSDurationMs, TPS: spd.TPS, WholeTPS: spd.WholeTPS, TPSMode: spd.TPSMode,
		Status: status, Error: errStr, Retries: int(max(int64(0), chat.firstInt(14, 0))), RetryErrors: rErrs,
	}, eEnum, true
}

// IngestChangedPaths 仅对 OS 内核监听器上报的 1-2 个变更会话库做增量读取与缓存融合（0 次全目录 ReadDir）。
func (s *convDBScanner) IngestChangedPaths(changedPaths []string, nowMs int64) (newEvents []spi.UsageEvent, turnActive bool, turnCompleted bool, errMsgs []string) {
	if s == nil || len(changedPaths) == 0 {
		return nil, false, false, nil
	}
	s.ensureLoaded()

	// 归一去重：将 .db-wal / .db-shm 映射回对应的主 .db 路径。
	dbPaths := make([]string, 0, len(changedPaths))
	seen := make(map[string]struct{}, len(changedPaths))
	for _, raw := range changedPaths {
		p := filepath.Clean(strings.TrimSpace(raw))
		if p == "" {
			continue
		}
		low := strings.ToLower(p)
		switch {
		case strings.HasSuffix(low, ".db-wal"):
			p = p[:len(p)-4]
		case strings.HasSuffix(low, ".db-shm"):
			p = p[:len(p)-4]
		case strings.HasSuffix(low, ".db"):
		default:
			continue
		}
		base := filepath.Base(p)
		if !reConvDBFile.MatchString(base) {
			continue
		}
		lk := strings.ToLower(p)
		if _, dup := seen[lk]; dup {
			continue
		}
		seen[lk] = struct{}{}
		dbPaths = append(dbPaths, p)
	}
	if len(dbPaths) == 0 {
		return nil, false, false, nil
	}

	delta := convCacheDelta{
		Upserts:         make(map[string]convFileEntry, len(dbPaths)),
		ArchiveUpserts:  make(map[string][]spi.UsageEvent),
		ArchivePruneMin: nowMs - convArchiveRetMs,
	}

	anyChanged := false
	for _, dbPath := range dbPaths {
		cacheKey := strings.ToLower(filepath.ToSlash(dbPath))
		convID := strings.TrimSuffix(filepath.Base(dbPath), ".db")
		stamp := convFileStamp(dbPath) + "|" + convFileStamp(dbPath+"-wal")

		s.mu.Lock()
		prevCur := s.tailCursors[cacheKey]
		wasActive := prevCur != nil && prevCur.lastStepActive
		s.mu.Unlock()

		incNew, allEvs, nextCur, activeNow, ok := readConversationDBIncremental(dbPath, convID, prevCur)
		if !ok {
			continue
		}
		if activeNow {
			turnActive = true
		} else if wasActive && !activeNow {
			turnCompleted = true
		}
		for _, ev := range incNew {
			if strings.TrimSpace(ev.Error) != "" {
				errMsgs = append(errMsgs, ev.Error)
			}
			errMsgs = append(errMsgs, ev.RetryErrors...)
		}
		if len(incNew) > 0 {
			newEvents = append(newEvents, incNew...)
		}

		s.mu.Lock()
		if s.tailCursors == nil {
			s.tailCursors = make(map[string]*convTailCursor)
		}
		s.tailCursors[cacheKey] = nextCur
		ent := convFileEntry{Stamp: stamp, Events: allEvs}
		s.fileCache[cacheKey] = ent
		delta.Upserts[cacheKey] = ent
		if len(incNew) > 0 || s.cached == nil {
			anyChanged = true
		}
		s.mu.Unlock()
	}

	if anyChanged {
		s.mu.Lock()
		// 将新增事件快速合入内存有序缓存，保持时间倒序，避免重扫其他 900+ 文件。
		existing := make(map[string]spi.UsageEvent, len(s.cached)+len(newEvents))
		for _, ev := range s.cached {
			existing[ev.ID] = ev
		}
		for _, ev := range newEvents {
			existing[ev.ID] = ev
		}
		merged := make([]spi.UsageEvent, 0, len(existing))
		for _, ev := range existing {
			merged = append(merged, ev)
		}
		sort.Slice(merged, func(i, j int) bool {
			if merged[i].TimestampMs != merged[j].TimestampMs {
				return merged[i].TimestampMs > merged[j].TimestampMs
			}
			return merged[i].ID < merged[j].ID
		})
		s.cached = merged
		s.cachedFound = true
		s.lastScanAt = nowMs
		s.mu.Unlock()

		if len(delta.Upserts) > 0 {
			s.store.SaveDelta(delta)
		}
	}
	return newEvents, turnActive, turnCompleted, errMsgs
}
