package codex

import (
	"encoding/json"
	"slices"
	"strings"

	"mote/backend/internal/ai/hostenv"
)

// ResetCreditTime 只保留展示用时间戳，不保存可用于兑换的标识。
type ResetCreditTime struct {
	GrantedAt int64 `json:"grantedAt,omitempty"`
	ExpiresAt int64 `json:"expiresAt,omitempty"`
}

type resetCreditSummary struct {
	AvailableCount *int            `json:"available_count"`
	Credits        json.RawMessage `json:"credits"`
}

func (s resetCreditSummary) available() (int, []ResetCreditTime) {
	// 可选明细解析失败时，仍保留原配额和次数。
	var records []map[string]any
	var times []ResetCreditTime
	if json.Unmarshal(s.Credits, &records) == nil {
		for _, r := range records {
			if !strings.EqualFold(hostenv.FirstString(r, "status"), "available") {
				continue
			}
			times = append(times, ResetCreditTime{
				GrantedAt: hostenv.ParseTimestampMs(r["granted_at"]),
				ExpiresAt: hostenv.ParseTimestampMs(r["expires_at"]),
			})
		}
	}
	count := len(times)
	if s.AvailableCount != nil {
		count = max(0, *s.AvailableCount)
	}
	if len(times) > count {
		return count, nil
	}
	slices.SortStableFunc(times, func(a, b ResetCreditTime) int {
		if a.ExpiresAt == b.ExpiresAt {
			return 0
		}
		if b.ExpiresAt == 0 || (a.ExpiresAt > 0 && a.ExpiresAt < b.ExpiresAt) {
			return -1
		}
		return 1
	})
	return count, times
}
