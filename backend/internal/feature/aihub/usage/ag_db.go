package usage

import (
	"database/sql"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"

	"mote/backend/internal/feature/aihub/model"
)

func readFileLimited(path string, maxBytes int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, maxBytes))
}

func agFileStamp(path string) string {
	st, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d:%d", st.ModTime().UnixMilli(), st.Size())
}

func agWalFileStamp(path string) (string, bool) {
	st, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", true
		}
		return "", false
	}
	if st.Size() <= 0 {
		return "", true
	}
	return fmt.Sprintf("%d:%d", st.ModTime().UnixMilli(), st.Size()), true
}

func isAGBufferedTailFlush(outTok int64, streamingMs, durationMs *float64) bool {
	if durationMs == nil || *durationMs <= 0 || streamingMs == nil {
		return false
	}
	return *streamingMs < 1500 && (*streamingMs / *durationMs) < 0.06 && outTok >= 500
}

type resolvedAGSpeed struct {
	DurationMs    *float64
	TPSDurationMs *float64
	TPS           *float64
	WholeTPS      *float64
	TPSMode       string
}

func resolveAGRequestSpeed(outTok int64, ttftMs, streamingMs, durationMs *float64) resolvedAGSpeed {
	resDur := durationMs
	if resDur == nil && ttftMs != nil && streamingMs != nil {
		v := *ttftMs + *streamingMs
		resDur = &v
	}
	bufferedTail := isAGBufferedTailFlush(outTok, streamingMs, resDur)
	isStreamed := streamingMs != nil && *streamingMs >= 500 && outTok >= 20 && !bufferedTail
	tpsDur := resDur
	if isStreamed {
		tpsDur = streamingMs
	}
	var tps, wholeTps *float64
	if outTok > 0 && tpsDur != nil && *tpsDur > 0 {
		v := math.Round((float64(outTok)*1000.0 / *tpsDur)*10) / 10
		tps = &v
	}
	if outTok > 0 && resDur != nil && *resDur > 0 {
		v := math.Round((float64(outTok)*1000.0 / *resDur)*10) / 10
		wholeTps = &v
	}
	mode := ""
	if tps != nil {
		if isStreamed {
			mode = "stream"
		} else {
			mode = "whole"
		}
	}
	return resolvedAGSpeed{
		DurationMs:    resDur,
		TPSDurationMs: tpsDur,
		TPS:           tps,
		WholeTPS:      wholeTps,
		TPSMode:       mode,
	}
}

type agStepTiming struct {
	createdMs   *float64
	viewableMs  *float64
	finishedMs  *float64
	completedMs *float64
	startedMs   *float64
}

type agCheckpointRow struct {
	idx        int
	status     int
	metaFields pbMessage
	timing     agStepTiming
}

func positiveElapsedMs(start, end *float64) *float64 {
	if start == nil || end == nil || *end <= *start {
		return nil
	}
	v := *end - *start
	return &v
}

const agMaxSQLiteCopyBytes int64 = 256 * 1024 * 1024

func copySQLiteFileReadOnly(src, dst string, maxBytes int64) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if st, sErr := in.Stat(); sErr == nil && st.Size() > maxBytes {
		return fmt.Errorf("sqlite snapshot exceeds limit (%d > %d)", st.Size(), maxBytes)
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, cpErr := io.Copy(out, io.LimitReader(in, maxBytes+1))
	closeErr := out.Close()
	if cpErr != nil {
		return cpErr
	}
	return closeErr
}

// openAGReadOnlySQLite 将目标 SQLite（及非空 -wal/-journal）以纯共享只读句柄复制到私有临时目录后再打开，
// 彻底杜绝在源目录创建/改写 .db-shm 或与 Antigravity language_server 争抢 WAL 锁及阻塞 checkpoint。
func openAGReadOnlySQLite(dbPath string) (*sql.DB, func(), error) {
	tmpDir, err := os.MkdirTemp("", "mote-ag-sqlite-*")
	if err != nil {
		return nil, nil, err
	}
	snapPath := filepath.Join(tmpDir, "snap.db")
	if err := copySQLiteFileReadOnly(dbPath, snapPath, agMaxSQLiteCopyBytes); err != nil {
		_ = os.RemoveAll(tmpDir)
		return nil, nil, err
	}
	for _, suffix := range []string{"-wal", "-journal"} {
		sideSrc := dbPath + suffix
		if st, sErr := os.Stat(sideSrc); sErr == nil && !st.IsDir() && st.Size() > 0 {
			if cErr := copySQLiteFileReadOnly(sideSrc, snapPath+suffix, agMaxSQLiteCopyBytes); cErr != nil && !os.IsNotExist(cErr) {
				_ = os.RemoveAll(tmpDir)
				return nil, nil, cErr
			}
		}
	}
	// 仅对私有临时副本建连以允许 SQLite 离线恢复 -wal 中的已提交帧，随后切换 query_only=ON 保护只读查询。
	dsn := "file:" + filepath.ToSlash(snapPath) + "?_pragma=busy_timeout(1000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		_ = os.RemoveAll(tmpDir)
		return nil, nil, err
	}
	db.SetMaxOpenConns(1)
	if pErr := db.Ping(); pErr != nil {
		_ = db.Close()
		_ = os.RemoveAll(tmpDir)
		return nil, nil, pErr
	}
	if _, qErr := db.Exec("PRAGMA query_only=ON;"); qErr != nil {
		_ = db.Close()
		_ = os.RemoveAll(tmpDir)
		return nil, nil, qErr
	}
	cleanup := func() {
		_ = db.Close()
		_ = os.RemoveAll(tmpDir)
	}
	return db, cleanup, nil
}

func readAGConversationEvents(dbPath, conversationID string) ([]model.AGUsageEvent, bool) {
	db, cleanup, err := openAGReadOnlySQLite(dbPath)
	if err != nil {
		return nil, false
	}
	defer cleanup()

	// 1. 解析 gen_metadata
	var gens []decodedAGGeneration
	coveredSteps := make(map[int]struct{})
	coveredReqIDs := make(map[string]struct{})
	if rows, qErr := db.Query("SELECT idx, data FROM gen_metadata ORDER BY idx"); qErr == nil {
		for rows.Next() {
			var idx int
			var raw []byte
			if rows.Scan(&idx, &raw) != nil {
				continue
			}
			g := decodeAGGeneration(idx, raw)
			gens = append(gens, g)
			for _, si := range g.StepIndices {
				coveredSteps[si] = struct{}{}
			}
			if g.RequestID != "" {
				coveredReqIDs[g.RequestID] = struct{}{}
			}
		}
		_ = rows.Close()
	}

	// 建立历史步骤模型索引，用于反查 Checkpoint 步骤所用模型
	type stepModelHint struct {
		step      int
		genIndex  int
		modelEnum int64
		modelName string
	}
	var modelHints []stepModelHint
	for _, g := range gens {
		name := g.ModelName
		if name == "" && g.ModelEnum > 0 {
			name = knownAGModelEnums[g.ModelEnum]
		}
		if name == "" {
			continue
		}
		maxStep := -1
		for _, s := range g.StepIndices {
			if s > maxStep {
				maxStep = s
			}
		}
		modelHints = append(modelHints, stepModelHint{step: maxStep, genIndex: g.Index, modelEnum: g.ModelEnum, modelName: name})
	}
	resolvePrecedingModel := func(stepIdx int, modelEnum int64) string {
		var best, matching *stepModelHint
		later := func(a, b *stepModelHint) bool {
			return b == nil || a.step > b.step || (a.step == b.step && a.genIndex > b.genIndex)
		}
		for i := range modelHints {
			h := &modelHints[i]
			if h.step < 0 || h.step >= stepIdx {
				continue
			}
			if later(h, best) {
				best = h
			}
			if modelEnum > 0 && h.modelEnum == modelEnum && later(h, matching) {
				matching = h
			}
		}
		if matching != nil {
			return matching.modelName
		}
		if modelEnum > 0 && knownAGModelEnums[modelEnum] != "" {
			return knownAGModelEnums[modelEnum]
		}
		if best != nil {
			return best.modelName
		}
		return ""
	}

	// 2. 探查 steps 表结构并提取时间戳与 Checkpoint(step_type == 23)
	hasStepType, hasStatus, hasPayload := false, false, false
	if cols, cErr := db.Query("PRAGMA table_info(steps)"); cErr == nil {
		for cols.Next() {
			var cid int
			var name, ctype string
			var notnull, pk int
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

	timings := make(map[int]agStepTiming)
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
				var stNull, statNull sql.NullInt64
				scanErr = rows.Scan(&idx, &stNull, &statNull, &meta)
				stepType = int(stNull.Int64)
				status = int(statNull.Int64)
			} else if hasStepType {
				var stNull sql.NullInt64
				scanErr = rows.Scan(&idx, &stNull, &meta)
				stepType = int(stNull.Int64)
			} else {
				scanErr = rows.Scan(&idx, &meta)
			}
			if scanErr != nil {
				continue
			}
			msg := decodePBMessage(meta)
			t := agStepTiming{
				createdMs:   pbDurationMs(msg.firstBytes(1)),
				viewableMs:  pbDurationMs(msg.firstBytes(6)),
				finishedMs:  pbDurationMs(msg.firstBytes(7)),
				completedMs: pbDurationMs(msg.firstBytes(8)),
				startedMs:   pbDurationMs(msg.firstBytes(32)),
			}
			timings[idx] = t
			if hasStepType && stepType == 23 {
				cpRows = append(cpRows, agCheckpointRow{idx: idx, status: status, metaFields: msg, timing: t})
			}
		}
		_ = rows.Close()
	}

	// 3. 工作区元数据
	var ws *decodedAGWorkspace
	var blob []byte
	if db.QueryRow("SELECT data FROM trajectory_metadata_blob WHERE id = 'main'").Scan(&blob) == nil && len(blob) > 0 {
		ws = decodeAGWorkspaceMetadata(blob)
	}
	projectName, projectPath := "", ""
	if ws != nil {
		projectName, projectPath = ws.Name, ws.Path
	}

	// 4. 组装常规生成请求事件
	var knownExecEnum int64
	for _, g := range gens {
		if g.ExecutionModelEnum > 0 {
			knownExecEnum = g.ExecutionModelEnum
			break
		}
	}
	events := make([]model.AGUsageEvent, 0, len(gens)+len(cpRows))
	for _, g := range gens {
		if g.ModelName == "" && g.Error == "" && g.OutputTokens == 0 && g.InputTokens == 0 && g.CacheReadTokens == 0 {
			continue
		}
		var tsMs int64
		hasTS := false
		minStep := -1
		for _, si := range g.StepIndices {
			if minStep < 0 || si < minStep {
				minStep = si
			}
			if t, ok := timings[si]; ok && t.createdMs != nil {
				cand := int64(*t.createdMs)
				if !hasTS || cand < tsMs {
					tsMs = cand
					hasTS = true
				}
			}
		}
		role := g.Role
		if role == "" && knownExecEnum > 0 && g.ModelEnum > 0 {
			if g.ModelEnum == knownExecEnum {
				role = "execution"
			} else {
				role = "planner"
			}
		}
		ttftMs := g.TTFTMs
		streamMs := g.StreamingMs
		var stepDurMs *float64
		if len(g.StepIndices) == 1 && (ttftMs == nil || streamMs == nil) {
			if t, ok := timings[g.StepIndices[0]]; ok {
				start := t.createdMs
				if start == nil {
					start = t.startedMs
				}
				end := t.finishedMs
				if end == nil {
					end = t.completedMs
				}
				if ttftMs == nil {
					ttftMs = positiveElapsedMs(start, t.viewableMs)
				}
				if streamMs == nil {
					streamMs = positiveElapsedMs(t.viewableMs, end)
				}
				stepDurMs = positiveElapsedMs(start, end)
			}
		}
		spd := resolveAGRequestSpeed(g.OutputTokens, ttftMs, streamMs, stepDurMs)
		evID := g.RequestID
		if evID == "" {
			evID = fmt.Sprintf("%s:%s:%d:%d:%s", conversationID, g.ExecutionID, g.Index, tsMs, g.ModelName)
		}
		totalIn := g.InputTokens + g.CacheReadTokens
		var hitPct *float64
		if totalIn > 0 {
			v := math.Round((float64(g.CacheReadTokens)/float64(totalIn)*100.0)*10) / 10
			hitPct = &v
		}
		status := "recorded"
		if g.Error != "" {
			status = "error"
		} else if g.OutputTokens > 0 {
			status = "success"
		}
		events = append(events, model.AGUsageEvent{
			ID:              evID,
			ConversationID:  conversationID,
			StepIndex:       minStep,
			ProjectName:     projectName,
			ProjectPath:     projectPath,
			TimestampMs:     tsMs,
			Model:           g.ModelName,
			Role:            role,
			InputTokens:     g.InputTokens,
			CacheReadTokens: g.CacheReadTokens,
			OutputTokens:    g.OutputTokens,
			ThinkingTokens:  g.ThinkingTokens,
			ResponseTokens:  g.ResponseTokens,
			CacheHitPercent: hitPct,
			TTFTMs:          ttftMs,
			StreamingMs:     streamMs,
			DurationMs:      spd.DurationMs,
			TPSDurationMs:   spd.TPSDurationMs,
			TPS:             spd.TPS,
			WholeTPS:        spd.WholeTPS,
			TPSMode:         spd.TPSMode,
			Status:          status,
			Error:           g.Error,
			Retries:         g.Retries,
			RetryErrors:     g.RetryErrors,
		})
	}

	// 5. 组装 Checkpoint/Compaction 隐藏 LLM 调用事件
	for _, cp := range cpRows {
		if _, covered := coveredSteps[cp.idx]; covered {
			continue
		}
		usage := cp.metaFields.nested(9)
		if len(usage) == 0 || (usage.firstInt(2, 0) <= 0 && usage.firstInt(3, 0) <= 0 && usage.firstInt(5, 0) <= 0) {
			usage = cp.metaFields.nested(28).nested(2)
		}
		if len(usage) == 0 {
			continue
		}
		inTok := maxInt64(0, usage.firstInt(2, 0))
		outTok := maxInt64(0, usage.firstInt(3, 0))
		cacheTok := maxInt64(0, usage.firstInt(5, 0))
		if inTok == 0 && outTok == 0 && cacheTok == 0 {
			continue
		}
		reqID := usage.firstString(7)
		if reqID == "" {
			reqID = usage.firstString(11)
		}
		if reqID == "" {
			reqID = cp.metaFields.firstString(35)
		}
		if reqID != "" {
			if _, dup := coveredReqIDs[reqID]; dup {
				continue
			}
			coveredReqIDs[reqID] = struct{}{}
		}
		var payload []byte
		if hasPayload {
			_ = db.QueryRow("SELECT step_payload FROM steps WHERE idx = ?", cp.idx).Scan(&payload)
		}
		isCompaction := classifyAGCheckpoint(payload, cp.status, hasStatus, hasPayload)
		startAnchor := cp.timing.createdMs
		if startAnchor == nil {
			startAnchor = cp.timing.startedMs
		}
		endAnchor := cp.timing.completedMs
		if endAnchor == nil {
			endAnchor = cp.timing.finishedMs
		}
		durMs := positiveElapsedMs(startAnchor, endAnchor)
		var tsMs int64
		if startAnchor != nil {
			tsMs = int64(*startAnchor)
		} else if endAnchor != nil {
			tsMs = int64(*endAnchor)
		}
		spd := resolveAGRequestSpeed(outTok, nil, nil, durMs)
		totalIn := inTok + cacheTok
		var hitPct *float64
		if totalIn > 0 {
			v := math.Round((float64(cacheTok)/float64(totalIn)*100.0)*10) / 10
			hitPct = &v
		}
		kind := "checkpoint"
		if isCompaction {
			kind = "compaction"
		}
		evID := reqID
		if evID == "" {
			evID = fmt.Sprintf("checkpoint:%s:%d:%d", conversationID, cp.idx, tsMs)
		}
		status := "recorded"
		if outTok > 0 {
			status = "success"
		}
		events = append(events, model.AGUsageEvent{
			ID:              evID,
			ConversationID:  conversationID,
			StepIndex:       cp.idx,
			ProjectName:     projectName,
			ProjectPath:     projectPath,
			TimestampMs:     tsMs,
			Model:           resolvePrecedingModel(cp.idx, usage.firstInt(1, 0)),
			Role:            kind,
			Kind:            kind,
			InputTokens:     inTok,
			CacheReadTokens: cacheTok,
			OutputTokens:    outTok,
			ThinkingTokens:  maxInt64(0, usage.firstInt(9, 0)),
			ResponseTokens:  maxInt64(0, usage.firstInt(10, 0)),
			CacheHitPercent: hitPct,
			DurationMs:      spd.DurationMs,
			TPSDurationMs:   spd.TPSDurationMs,
			TPS:             spd.TPS,
			WholeTPS:        spd.WholeTPS,
			TPSMode:         spd.TPSMode,
			Status:          status,
		})
	}
	return events, true
}
