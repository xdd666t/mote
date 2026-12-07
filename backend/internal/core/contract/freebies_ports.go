package contract

import "context"

// AICheckinPlatformSummary 描述单个支持每日签到的 AI 平台聚合摘要（零平台硬编码）。
type AICheckinPlatformSummary struct {
	PlatformID          string `json:"platformId"`
	DisplayName         string `json:"displayName"`
	ShortName           string `json:"shortName"`
	TotalAccounts       int    `json:"totalAccounts"`
	CheckedInTodayCount int    `json:"checkedInTodayCount"`
	PendingCount        int    `json:"pendingCount"`
	LastCheckinAt       int64  `json:"lastCheckinAt,omitempty"`
	LastMessage         string `json:"lastMessage,omitempty"`
}

// AICheckinSummaryProvider 倒置桥接 AIRuntime 的跨平台每日签到聚合与触发能力。
type AICheckinSummaryProvider interface {
	SummarizeCheckins(ctx context.Context) []AICheckinPlatformSummary
	TriggerPlatformCheckinAll(ctx context.Context, platformID string, trigger string) (AICheckinPlatformSummary, error)
}
