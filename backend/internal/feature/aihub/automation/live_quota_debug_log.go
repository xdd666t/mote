package automation

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/logging"
	"mote/backend/internal/feature/aihub/model"
)

const (
	liveQuotaLogFileName = "aihub_live_quota_calc.jsonl"
	liveQuotaLogMaxBytes = 10 * 1024 * 1024 // 10MB 轮转上限，防长期开启撑爆磁盘
)

// liveQuotaLogRecord 为单条本地实时配额推算/校验/决策结构化日志，用于离线分析误差与持续优化算法。
type liveQuotaLogRecord struct {
	Ts                      string   `json:"ts"`
	TsMs                    int64    `json:"tsMs"`
	Event                   string   `json:"event"` // "projection" | "reconcile" | "trigger" | "skip" | "recompute"
	Platform                string   `json:"platform"`
	AccountID               string   `json:"accountId,omitempty"`
	Account                 string   `json:"account,omitempty"`
	Tier                    string   `json:"tier,omitempty"`
	Bucket                  string   `json:"bucket,omitempty"`
	PricingMode             string   `json:"pricingMode,omitempty"`
	BudgetMode              string   `json:"budgetMode,omitempty"`
	BudgetUsd               float64  `json:"budgetUsd,omitempty"`
	BudgetSource            string   `json:"budgetSource,omitempty"`
	BudgetConfidence        string   `json:"budgetConfidence,omitempty"`
	AnchorPct               *int     `json:"anchorPct,omitempty"`
	AnchorFrac              *float64 `json:"anchorFrac,omitempty"`
	AnchorAtMs              int64    `json:"anchorAtMs,omitempty"`
	AnchorFromReset         bool     `json:"anchorFromReset,omitempty"`
	ResetAtMs               int64    `json:"resetAtMs,omitempty"`
	DeltaCostUsd            float64  `json:"deltaCostUsd,omitempty"`
	DeltaReqs               int      `json:"deltaReqs,omitempty"`
	UnpricedReqs            int      `json:"unpricedReqs,omitempty"`
	CycleCostUsd            float64  `json:"cycleCostUsd,omitempty"`
	CycleReqs               int      `json:"cycleReqs,omitempty"`
	CycleTokens             int64    `json:"cycleTokens,omitempty"`
	EstDropPct              float64  `json:"estDropPct,omitempty"`
	ProjectedPct            *int     `json:"projectedPct,omitempty"`
	ProjectedFrac           *float64 `json:"projectedFrac,omitempty"`
	FloorClampPct           *int     `json:"floorClampPct,omitempty"`
	FloorClamped            bool     `json:"floorClamped,omitempty"`
	RemoteNextPct           *int     `json:"remoteNextPct,omitempty"`
	RemoteNextFrac          *float64 `json:"remoteNextFrac,omitempty"`
	RealDropPct             *float64 `json:"realDropPct,omitempty"`
	CorrectionDeltaPct      *float64 `json:"correctionDeltaPct,omitempty"`
	ImpliedBudgetUsd        *float64 `json:"impliedBudgetUsd,omitempty"`
	ReconcileKind           string   `json:"reconcileKind,omitempty"`
	AntiPollutionSuppressed bool     `json:"antiPollutionSuppressed,omitempty"`
	Reason                  string   `json:"reason,omitempty"`
}

func resolveLiveQuotaLogPath(paths foundation.AppPaths) string {
	dir := strings.TrimSpace(paths.LogsDir)
	if dir == "" && strings.TrimSpace(paths.DataDir) != "" {
		dir = filepath.Join(strings.TrimSpace(paths.DataDir), "logs")
	}
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, liveQuotaLogFileName)
}

func newLiveQuotaManagerWithLog(logPath string, logger *logging.Logger) *liveQuotaManager {
	m := newLiveQuotaManager()
	m.logPath = strings.TrimSpace(logPath)
	m.logger = logger
	return m
}

func (m *liveQuotaManager) LogPath() string {
	if m == nil {
		return ""
	}
	return m.logPath
}

func logIntPtr(v int) *int             { return &v }
func logFloat64Ptr(v float64) *float64 { return &v }

func round4(v float64) float64 { return math.Round(v*10000) / 10000 }
func round2(v float64) float64 { return math.Round(v*100) / 100 }

// EmitDebugLog 在用户开启本地计算调试日志时，写入结构化 JSONL 文件并同步摘要至运行期诊断日志。默认关闭时零 I/O。
func (m *liveQuotaManager) EmitDebugLog(enabled bool, rec liveQuotaLogRecord, summary string) {
	if m == nil || !enabled {
		return
	}
	if rec.TsMs <= 0 {
		rec.TsMs = time.Now().UnixMilli()
	}
	rec.Ts = time.UnixMilli(rec.TsMs).Format("2006-01-02T15:04:05.000Z07:00")

	if m.logger != nil && strings.TrimSpace(summary) != "" {
		m.logger.Info("aihub.live_quota", "%s", summary)
	}
	if m.logPath == "" {
		return
	}
	line, err := json.Marshal(rec)
	if err != nil {
		return
	}
	line = append(line, '\n')

	m.logMu.Lock()
	defer m.logMu.Unlock()
	if err := os.MkdirAll(filepath.Dir(m.logPath), 0o755); err != nil {
		return
	}
	if fi, statErr := os.Stat(m.logPath); statErr == nil && fi.Size() >= liveQuotaLogMaxBytes {
		backup := strings.TrimSuffix(m.logPath, ".jsonl") + ".1.jsonl"
		_ = os.Remove(backup)
		_ = os.Rename(m.logPath, backup)
	}
	f, err := os.OpenFile(m.logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	_, _ = f.Write(line)
	_ = f.Close()
}

func (m *liveQuotaManager) logProjection(
	enabled bool,
	platform, accountID, account, tier, bucket, pricingMode, budgetMode string,
	anchorAtMs, resetAtMs, nowMs int64,
	cycleCost float64, cycleReqs int, cycleTokens int64,
	projPct int, projFrac float64, floorClampPct int,
	meta model.LiveQuotaWindowMeta,
) {
	if m == nil || !enabled {
		return
	}
	rec := liveQuotaLogRecord{
		TsMs:             nowMs,
		Event:            "projection",
		Platform:         platform,
		AccountID:        accountID,
		Account:          account,
		Tier:             tier,
		Bucket:           bucket,
		PricingMode:      pricingMode,
		BudgetMode:       budgetMode,
		BudgetUsd:        meta.BudgetUsd,
		BudgetSource:     meta.BudgetSource,
		BudgetConfidence: meta.BudgetConfidence,
		AnchorPct:        logIntPtr(meta.AnchorPercentage),
		AnchorFrac:       logFloat64Ptr(meta.AnchorFraction),
		AnchorAtMs:       anchorAtMs,
		AnchorFromReset:  meta.AnchorFromReset,
		ResetAtMs:        resetAtMs,
		DeltaCostUsd:     meta.DeltaCostUsd,
		DeltaReqs:        meta.DeltaRequests,
		UnpricedReqs:     meta.UnpricedRequests,
		CycleCostUsd:     round4(cycleCost),
		CycleReqs:        cycleReqs,
		CycleTokens:      cycleTokens,
		EstDropPct:       meta.EstimatedDropPct,
		ProjectedPct:     logIntPtr(projPct),
		ProjectedFrac:    logFloat64Ptr(projFrac),
		FloorClampPct:    logIntPtr(floorClampPct),
		FloorClamped:     meta.FloorClamped,
	}
	summary := fmt.Sprintf("[PROJECT] %s %s %s anchor=%d%%->proj=%d%% drop=%.2f%% delta=$%.4f/%dreq bud=$%.2f(%s/%s) clamp=%v",
		platform, account, bucket, meta.AnchorPercentage, projPct, meta.EstimatedDropPct,
		meta.DeltaCostUsd, meta.DeltaRequests, meta.BudgetUsd, meta.BudgetSource, budgetMode, meta.FloorClamped)
	m.EmitDebugLog(true, rec, summary)
}

func (m *liveQuotaManager) logReconcile(
	enabled bool,
	platform, accountID, account, tier, bucket, pricingMode, budgetMode string,
	prevAnchorPct int, prevAnchorFrac float64, prevAnchorAtMs, nextResetAtMs, nowMs int64,
	prevProjFrac, nextFrac float64, nextPct int,
	deltaCost float64, deltaReqs, unpriced int,
	budgetUsd float64, budgetSrc, kind string, corrPct float64, suppressed bool,
) {
	if m == nil || !enabled {
		return
	}
	realDrop := round2((prevAnchorFrac - nextFrac) * 100.0)
	estDrop := round2(math.Max(0, prevAnchorFrac-prevProjFrac) * 100.0)
	prevProjPct := clampQuotaInt(int(math.Round(prevProjFrac * 100.0)))
	var implied *float64
	if (prevAnchorFrac-nextFrac) >= 0.01 && deltaCost > 0 {
		v := round2(deltaCost / (prevAnchorFrac - nextFrac))
		implied = &v
	}
	rec := liveQuotaLogRecord{
		TsMs:                    nowMs,
		Event:                   "reconcile",
		Platform:                platform,
		AccountID:               accountID,
		Account:                 account,
		Tier:                    tier,
		Bucket:                  bucket,
		PricingMode:             pricingMode,
		BudgetMode:              budgetMode,
		BudgetUsd:               round2(budgetUsd),
		BudgetSource:            budgetSrc,
		AnchorPct:               logIntPtr(prevAnchorPct),
		AnchorFrac:              logFloat64Ptr(round4(prevAnchorFrac)),
		AnchorAtMs:              prevAnchorAtMs,
		ResetAtMs:               nextResetAtMs,
		DeltaCostUsd:            round4(deltaCost),
		DeltaReqs:               deltaReqs,
		UnpricedReqs:            unpriced,
		EstDropPct:              estDrop,
		ProjectedPct:            logIntPtr(prevProjPct),
		ProjectedFrac:           logFloat64Ptr(round4(prevProjFrac)),
		RemoteNextPct:           logIntPtr(nextPct),
		RemoteNextFrac:          logFloat64Ptr(round4(nextFrac)),
		RealDropPct:             logFloat64Ptr(realDrop),
		CorrectionDeltaPct:      logFloat64Ptr(corrPct),
		ImpliedBudgetUsd:        implied,
		ReconcileKind:           kind,
		AntiPollutionSuppressed: suppressed,
	}
	impliedStr := "-"
	if implied != nil {
		impliedStr = fmt.Sprintf("$%.2f", *implied)
	}
	summary := fmt.Sprintf("[RECONCILE] %s %s %s anchor=%d%%->proj=%d%%->remote=%d%% err=%+.2f%% realDrop=%.2f%% estDrop=%.2f%% delta=$%.4f/%dreq bud=$%.2f implied=%s kind=%s blockMem=%v",
		platform, account, bucket, prevAnchorPct, prevProjPct, nextPct, corrPct, realDrop, estDrop,
		deltaCost, deltaReqs, budgetUsd, impliedStr, kind, suppressed)
	m.EmitDebugLog(true, rec, summary)
}

func (m *liveQuotaManager) logDecision(
	enabled bool,
	event, platform, accountID, account, reason string,
	deltaCost float64, deltaReqs int, estDropPct float64, nowMs int64,
) {
	if m == nil || !enabled {
		return
	}
	rec := liveQuotaLogRecord{
		TsMs:         nowMs,
		Event:        event,
		Platform:     platform,
		AccountID:    accountID,
		Account:      account,
		DeltaCostUsd: round4(deltaCost),
		DeltaReqs:    deltaReqs,
		EstDropPct:   round2(estDropPct),
		Reason:       reason,
	}
	summary := fmt.Sprintf("[%s] %s %s reason=%s delta=$%.4f/%dreq estDrop=%.2f%%",
		strings.ToUpper(event), platform, account, reason, deltaCost, deltaReqs, estDropPct)
	m.EmitDebugLog(true, rec, summary)
}
