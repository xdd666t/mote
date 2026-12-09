package codex

import (
	"crypto/rand"
	"fmt"
	"strings"
)

const (
	DegradeTransportCLI = "cli-sandbox"

	DefaultDegradeBenchmarkID = "animation"
	DefaultDegradeModel       = "gpt-5.6-luna"
	DefaultDegradeEffort      = "medium"
	DefaultDegradeConcurrency = 1
	MaxDegradeConcurrency     = 3
	MaxDegradeAccounts        = 200
	MaxDegradePromptBytes     = 100 * 1024
	MaxDegradeArtifactBytes   = 4 * 1024 * 1024
	DefaultDegradeRetention   = 7
	MaxDegradeRetention       = 3650
	DegradePreviewRunes       = 1600
	DegradeHistoryDefaultPage = 20
)

const (
	DegradeStatusRunning     = "running"
	DegradeStatusCancelling  = "cancelling"
	DegradeStatusCompleted   = "completed"
	DegradeStatusCancelled   = "cancelled"
	DegradeStatusInterrupted = "interrupted"

	DegradeItemQueued      = "queued"
	DegradeItemRunning     = "running"
	DegradeItemCompleted   = "completed"
	DegradeItemFailed      = "failed"
	DegradeItemCancelled   = "cancelled"
	DegradeItemInterrupted = "interrupted"
)

// DegradeStartInput 是 codex.degradeStart RPC 的批量检测启动参数。
type DegradeStartInput struct {
	AccountIDs      []string `json:"accountIds"`
	BenchmarkID     string   `json:"benchmarkId"`
	Prompt          string   `json:"prompt,omitempty"`
	Model           string   `json:"model"`
	ReasoningEffort string   `json:"reasoningEffort,omitempty"`
	Concurrency     int      `json:"concurrency,omitempty"`
	RefreshAfter    bool     `json:"refreshAfter,omitempty"`
}

// DegradeTokenUsage 记录 CLI JSONL 输出解析到的单次 Token 消耗。
type DegradeTokenUsage struct {
	InputTokens       int64 `json:"inputTokens,omitempty"`
	CachedInputTokens int64 `json:"cachedInputTokens,omitempty"`
	OutputTokens      int64 `json:"outputTokens,omitempty"`
	TotalTokens       int64 `json:"totalTokens,omitempty"`
}

// DegradeQuotaSnapshot 记录检测前后的 5h 配额余量变化。
type DegradeQuotaSnapshot struct {
	ConsumedPercent          *float64 `json:"consumedPercent,omitempty"`
	BeforeRemainingPercent   *int     `json:"beforeRemainingPercent,omitempty"`
	RemainingPercent         *int     `json:"remainingPercent,omitempty"`
	WindowMinutes            int64    `json:"windowMinutes,omitempty"`
	ResetAt                  int64    `json:"resetAt,omitempty"`
}

// DegradeItem 表示批次内单个 Codex OAuth 账号的检测状态与摘要结果。
type DegradeItem struct {
	ID            string                `json:"id"`
	AccountID     string                `json:"accountId"`
	AccountEmail  string                `json:"accountEmail"`
	WorkspaceName string                `json:"workspaceName,omitempty"`
	PlanType      string                `json:"planType,omitempty"`
	Status        string                `json:"status"`
	StartedAt     int64                 `json:"startedAt,omitempty"`
	FinishedAt    int64                 `json:"finishedAt,omitempty"`
	RoundIndex    int                   `json:"roundIndex,omitempty"`
	TotalRounds   int                   `json:"totalRounds,omitempty"`
	ReplyPreview  string                `json:"replyPreview,omitempty"`
	HasHTML       bool                  `json:"hasHtml"`
	Error         string                `json:"error,omitempty"`
	ResponseModel string                `json:"responseModel,omitempty"`
	Usage         *DegradeTokenUsage    `json:"usage,omitempty"`
	Quota         *DegradeQuotaSnapshot `json:"quota,omitempty"`
}

// DegradeBatch 表示一次完整的 Codex 账号降智检测批次快照。
type DegradeBatch struct {
	ID           string        `json:"id"`
	Revision     uint64        `json:"revision"`
	CreatedAt    int64         `json:"createdAt"`
	FinishedAt   int64         `json:"finishedAt,omitempty"`
	Status       string        `json:"status"`
	BenchmarkID  string        `json:"benchmarkId"`
	Prompt       string        `json:"prompt"`
	Model        string        `json:"model"`
	Effort       string        `json:"effort"`
	Concurrency  int           `json:"concurrency"`
	RefreshAfter bool          `json:"refreshAfter"`
	Transport    string        `json:"transport"`
	Items        []DegradeItem `json:"items"`
	Error        string        `json:"error,omitempty"`
}

// DegradeArtifact 存储单个账号检测条目的完整回复与可选提取的 HTML/SVG 及 ModelTrace 分轮输出。
type DegradeArtifact struct {
	RawReply          string   `json:"rawReply"`
	HTML              string   `json:"html,omitempty"`
	SubReplies        []string `json:"subReplies,omitempty"`
	SubExpectedCounts []int    `json:"subExpectedCounts,omitempty"`
}

// DegradeBatchSummary 用于检测记录列表分页展示的轻量摘要。
type DegradeBatchSummary struct {
	ID          string `json:"id"`
	CreatedAt   int64  `json:"createdAt"`
	FinishedAt  int64  `json:"finishedAt,omitempty"`
	Status      string `json:"status"`
	BenchmarkID string `json:"benchmarkId"`
	Model       string `json:"model"`
	Effort      string `json:"effort"`
	Total       int    `json:"total"`
	Completed   int    `json:"completed"`
	Failed      int    `json:"failed"`
}

// DegradeHistoryPage 是 codex.degradeHistory 的分页响应。
type DegradeHistoryPage struct {
	Items   []DegradeBatchSummary `json:"items"`
	HasMore bool                  `json:"hasMore"`
	Total   int                   `json:"total"`
}

// DegradeRetentionSettings 是本地检测记录保留策略。
type DegradeRetentionSettings struct {
	Days int `json:"days"`
}

// DegradeCleanupSummary 是过期或全量清理操作返回结果。
type DegradeCleanupSummary struct {
	DeletedCount int `json:"deletedCount"`
}

func isDegradeBatchRunningStatus(status string) bool {
	return status == DegradeStatusRunning || status == DegradeStatusCancelling
}

func isDegradeItemTerminal(status string) bool {
	return status != DegradeItemQueued && status != DegradeItemRunning
}

func newDegradeUUIDv4() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func isValidDegradeUUID(raw string) bool {
	if len(raw) != 36 {
		return false
	}
	for i := 0; i < 36; i++ {
		c := raw[i]
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func normalizeDegradeBenchmarkID(raw string) string {
	clean := strings.TrimSpace(raw)
	if clean == "" {
		return DefaultDegradeBenchmarkID
	}
	if len(clean) > 64 {
		return clean[:64]
	}
	return clean
}

func normalizeDegradeConcurrency(v int) (int, error) {
	if v == 0 {
		return DefaultDegradeConcurrency, nil
	}
	if v < 1 || v > MaxDegradeConcurrency {
		return 0, fmt.Errorf("并发数必须在 1 到 %d 之间", MaxDegradeConcurrency)
	}
	return v, nil
}
