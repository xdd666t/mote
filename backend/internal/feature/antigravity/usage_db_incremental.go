package antigravity

import (
	"database/sql"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"mote/backend/internal/ai/spi"
)

const agStepStatusRunning = 2

// convTailCursor 保存单个活跃会话 SQLite 库的增量读取游标，避免每次 WAL 变更对 31MB+ 会话库全表重扫。
type convTailCursor struct {
	lastGenIdx        int
	lastStepIdx       int
	lastDBSize        int64
	projName          string
	projPath          string
	knownExecEnum     int64
	timings           map[int]agStepTiming
	eventsByID        map[string]spi.UsageEvent
	lastStepActive    bool
	lastStepErr       string
	hasStepStatus     bool
	hasStepErrDetails bool
}

func probeStepSchema(db *sql.DB) (hasStatus, hasErrDetails bool) {
	rows, err := db.Query("PRAGMA table_info(steps)")
	if err != nil {
		return false, false
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, colType string
		var notNull, pk int
		var dflt sql.NullString
		if rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk) != nil {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "status":
			hasStatus = true
		case "error_details":
			hasErrDetails = true
		}
	}
	return hasStatus, hasErrDetails
}

// readConversationDBIncremental 在存在游标且库未缩容/重建时通过短生命周期常驻 RO 连接与原地游标更新，
// 仅拉取 WHERE idx > lastIdx 的增量行（含 steps.status 与 steps.error_details），将 32MB 活跃 WAL 热读耗时压至 < 0.2ms。
func (s *convDBScanner) readConversationDBIncremental(dbPath, conversationID string, cur *convTailCursor) (newEvents []spi.UsageEvent, allEvents []spi.UsageEvent, nextCur *convTailCursor, turnActive bool, stepErrs []string, ok bool) {
	st, err := os.Stat(dbPath)
	if err != nil || st.IsDir() || st.Size() > convMaxSQLiteBytes {
		return nil, nil, cur, false, nil, false
	}

	// 冷启动或数据库被 VACUUM/重建：释放旧 RO 句柄并执行一次完整基线读取建立游标。
	if cur == nil || st.Size() < cur.lastDBSize {
		s.evictROConn(dbPath)
		db, cleanup, openErr := openDirectReadOnlySQLite(dbPath)
		if openErr != nil {
			db, cleanup, openErr = openReadOnlySQLiteCopy(dbPath)
			if openErr != nil {
				return nil, nil, cur, false, nil, false
			}
		}
		defer cleanup()
		all, fullOK := readConversationDBEventsFromConn(db, conversationID)
		if !fullOK {
			return nil, nil, cur, false, nil, false
		}
		built := buildConvTailCursor(db, st.Size(), all)
		return all, all, built, built.lastStepActive, nil, true
	}

	db, openErr := s.acquireROConn(dbPath)
	if openErr != nil {
		return nil, nil, cur, false, nil, false
	}

	// 原地更新游标，零全量 map 拷贝。
	cur.lastDBSize = st.Size()

	// 1. 增量拉取新增 steps（优先直读原生 status + error_details 索引列，兼容最小测试 schema）。
	if cur.hasStepStatus {
		query := "SELECT idx, status, metadata, '' FROM steps WHERE idx > ? ORDER BY idx"
		if cur.hasStepErrDetails {
			query = "SELECT idx, status, metadata, COALESCE(error_details, '') FROM steps WHERE idx > ? ORDER BY idx"
		}
		if sRows, sErr := db.Query(query, cur.lastStepIdx); sErr == nil {
			for sRows.Next() {
				var idx, status int
				var meta []byte
				var errDet string
				if sRows.Scan(&idx, &status, &meta, &errDet) != nil {
					continue
				}
				m := decodePBMessage(meta)
				t := agStepTiming{
					created: pbTimestampMs(m.firstBytes(1)), viewable: pbTimestampMs(m.firstBytes(6)),
					finished: pbTimestampMs(m.firstBytes(7)), completed: pbTimestampMs(m.firstBytes(8)),
					started: pbTimestampMs(m.firstBytes(32)),
				}
				cur.timings[idx] = t
				trimmedErr := strings.TrimSpace(errDet)
				if trimmedErr != "" {
					stepErrs = append(stepErrs, trimmedErr)
				}
				if idx > cur.lastStepIdx {
					cur.lastStepIdx = idx
					cur.lastStepActive = (status == agStepStatusRunning)
					cur.lastStepErr = trimmedErr
				}
			}
			_ = sRows.Close()
		} else if !strings.Contains(strings.ToLower(sErr.Error()), "no such table") {
			s.evictROConn(dbPath)
			return nil, nil, cur, false, nil, false
		}
		if cur.lastStepIdx >= 0 {
			lastQ := "SELECT status, metadata, '' FROM steps WHERE idx = ?"
			if cur.hasStepErrDetails {
				lastQ = "SELECT status, metadata, COALESCE(error_details, '') FROM steps WHERE idx = ?"
			}
			var status int
			var meta []byte
			var errDet string
			if db.QueryRow(lastQ, cur.lastStepIdx).Scan(&status, &meta, &errDet) == nil {
				if len(meta) > 0 {
					m := decodePBMessage(meta)
					cur.timings[cur.lastStepIdx] = agStepTiming{
						created: pbTimestampMs(m.firstBytes(1)), viewable: pbTimestampMs(m.firstBytes(6)),
						finished: pbTimestampMs(m.firstBytes(7)), completed: pbTimestampMs(m.firstBytes(8)),
						started: pbTimestampMs(m.firstBytes(32)),
					}
				}
				trimmedErr := strings.TrimSpace(errDet)
				if trimmedErr != "" && trimmedErr != cur.lastStepErr {
					stepErrs = append(stepErrs, trimmedErr)
				}
				cur.lastStepErr = trimmedErr
				cur.lastStepActive = (status == agStepStatusRunning)
			}
		}
	} else {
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
				cur.timings[idx] = t
				if idx > cur.lastStepIdx {
					cur.lastStepIdx = idx
					cur.lastStepActive = (t.finished == nil && t.completed == nil)
				}
			}
			_ = sRows.Close()
		} else if !strings.Contains(strings.ToLower(sErr.Error()), "no such table") {
			s.evictROConn(dbPath)
			return nil, nil, cur, false, nil, false
		}
		if cur.lastStepIdx >= 0 {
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
	}

	// 2. 增量拉取新增及尾部行 gen_metadata（从 lastGenIdx-1 起查，捕获流式回合在同 idx 原地补写 Token/状态）。
	fromGenIdx := cur.lastGenIdx - 1
	if fromGenIdx < -1 {
		fromGenIdx = -1
	}
	rows, qErr := db.Query("SELECT idx, data FROM gen_metadata WHERE idx >= ? ORDER BY idx", fromGenIdx)
	if qErr != nil {
		if !strings.Contains(strings.ToLower(qErr.Error()), "no such table") {
			s.evictROConn(dbPath)
			return nil, nil, cur, false, nil, false
		}
	} else {
		for rows.Next() {
			var idx int
			var raw []byte
			if rows.Scan(&idx, &raw) != nil {
				continue
			}
			if idx > cur.lastGenIdx {
				cur.lastGenIdx = idx
			}
			ev, execEnum, valid := decodeSingleAGGenEvent(idx, raw, conversationID, cur.projName, cur.projPath, cur.knownExecEnum, cur.timings)
			if cur.knownExecEnum == 0 && execEnum > 0 {
				cur.knownExecEnum = execEnum
			}
			if !valid {
				continue
			}
			if prevEv, existed := cur.eventsByID[ev.ID]; existed && usageEventMeaningfullyEqual(prevEv, ev) {
				continue
			}
			cur.eventsByID[ev.ID] = ev
			newEvents = append(newEvents, ev)
		}
		_ = rows.Close()
	}

	if len(newEvents) > 0 {
		allEvents = make([]spi.UsageEvent, 0, len(cur.eventsByID))
		for _, ev := range cur.eventsByID {
			allEvents = append(allEvents, ev)
		}
	}
	return newEvents, allEvents, cur, cur.lastStepActive, stepErrs, true
}

func usageEventMeaningfullyEqual(a, b spi.UsageEvent) bool {
	return a.TimestampMs == b.TimestampMs &&
		a.Model == b.Model &&
		a.InputTokens == b.InputTokens &&
		a.CacheReadTokens == b.CacheReadTokens &&
		a.OutputTokens == b.OutputTokens &&
		a.ThinkingTokens == b.ThinkingTokens &&
		a.ResponseTokens == b.ResponseTokens &&
		a.Status == b.Status &&
		a.Error == b.Error &&
		len(a.RetryErrors) == len(b.RetryErrors)
}

func buildConvTailCursor(db *sql.DB, dbSize int64, allEvents []spi.UsageEvent) *convTailCursor {
	hasStatus, hasErrDetails := probeStepSchema(db)
	cur := &convTailCursor{
		lastGenIdx:        -1,
		lastStepIdx:       -1,
		lastDBSize:        dbSize,
		timings:           make(map[int]agStepTiming, 16),
		eventsByID:        make(map[string]spi.UsageEvent, len(allEvents)),
		hasStepStatus:     hasStatus,
		hasStepErrDetails: hasErrDetails,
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
		if hasStatus {
			qLast := "SELECT status, metadata, '' FROM steps WHERE idx = ?"
			if hasErrDetails {
				qLast = "SELECT status, metadata, COALESCE(error_details, '') FROM steps WHERE idx = ?"
			}
			var status int
			var meta []byte
			var errDet string
			if db.QueryRow(qLast, cur.lastStepIdx).Scan(&status, &meta, &errDet) == nil {
				if len(meta) > 0 {
					m := decodePBMessage(meta)
					cur.timings[cur.lastStepIdx] = agStepTiming{
						created: pbTimestampMs(m.firstBytes(1)), viewable: pbTimestampMs(m.firstBytes(6)),
						finished: pbTimestampMs(m.firstBytes(7)), completed: pbTimestampMs(m.firstBytes(8)),
						started: pbTimestampMs(m.firstBytes(32)),
					}
				}
				cur.lastStepErr = strings.TrimSpace(errDet)
				cur.lastStepActive = (status == agStepStatusRunning)
			}
		} else {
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
	}
	return cur
}

// mergeNewEventsDESC 将少量新增事件按时间倒序插入已排序的 cached 切片，避免每步重建 20k Map 与全量 sort.Slice。
func mergeNewEventsDESC(existing []spi.UsageEvent, incoming []spi.UsageEvent) []spi.UsageEvent {
	if len(incoming) == 0 {
		return existing
	}
	out := existing
	for _, ev := range incoming {
		dupIdx := -1
		insertAt := len(out)
		for i := range out {
			if out[i].ID == ev.ID {
				dupIdx = i
				break
			}
			if insertAt == len(out) {
				if ev.TimestampMs > out[i].TimestampMs || (ev.TimestampMs == out[i].TimestampMs && ev.ID < out[i].ID) {
					insertAt = i
				}
			}
			// 新事件时间戳大于后续元素时已确定无同 ID 重复（检查前 64 项即可覆盖乱序抖动）。
			if i >= 64 && insertAt < len(out) && out[i].TimestampMs < ev.TimestampMs {
				break
			}
		}
		if dupIdx >= 0 {
			out[dupIdx] = ev
			continue
		}
		out = append(out, spi.UsageEvent{})
		copy(out[insertAt+1:], out[insertAt:])
		out[insertAt] = ev
	}
	return out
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
	s.ingestMu.Lock()
	defer s.ingestMu.Unlock()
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

		isColdBaseline := prevCur == nil
		incNew, allEvs, nextCur, activeNow, stepErrs, ok := s.readConversationDBIncremental(dbPath, convID, prevCur)
		if !ok {
			continue
		}
		if activeNow {
			turnActive = true
		} else if wasActive && !activeNow {
			turnCompleted = true
		}
		if len(stepErrs) > 0 {
			errMsgs = append(errMsgs, stepErrs...)
		}
		for _, ev := range incNew {
			// 冷启动基线全量建游标时跳过历史陈旧错误（仅放行 30s 内新鲜报错），避免重启后误将旧 429/401 当成实时限流信号触发切号风暴。
			if isColdBaseline && (ev.TimestampMs <= 0 || nowMs-ev.TimestampMs > 30_000) {
				continue
			}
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
		if len(allEvs) > 0 {
			ent := convFileEntry{Stamp: stamp, Events: allEvs}
			s.fileCache[cacheKey] = ent
			delta.Upserts[cacheKey] = ent
		}
		if len(incNew) > 0 || s.cached == nil {
			anyChanged = true
		}
		s.mu.Unlock()
	}

	if anyChanged {
		s.mu.Lock()
		// 增量合并与版本更新一起发布，原位修订也会使旧索引失效。
		s.cached = mergeNewEventsDESC(s.cached, newEvents)
		s.revision++
		s.cachedFound = true
		s.lastScanAt = nowMs
		s.mu.Unlock()

		if len(delta.Upserts) > 0 {
			s.scheduleSaveDelta(delta)
		}
	}
	return newEvents, turnActive, turnCompleted, errMsgs
}
