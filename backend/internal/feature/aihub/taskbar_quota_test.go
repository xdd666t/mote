package aihub

import (
	"testing"
	"time"
)

func TestBuildTaskbarQuotaSnapshotFromHub(t *testing.T) {
	nowMs := time.Now().UnixMilli()
	snap := HubSnapshot{
		ActiveAccountIDs: map[string]string{
			PlatformCodex:       "c1",
			PlatformAntigravity: "ag1",
			PlatformWorkBuddy:   "wb1",
			PlatformCursor:      "cu1",
		},
		CodexAccounts: []CodexAccountRecord{
			{
				ID:       "c1",
				Email:    "dev@example.com",
				PlanType: "plus",
				Quota: &CodexQuota{
					HourlyPresent:    true,
					HourlyPercentage: 86,
					HourlyResetAt:    nowMs + 2*3600*1000,
					WeeklyPresent:    true,
					WeeklyPercentage: 64,
					WeeklyResetAt:    nowMs + 3*24*3600*1000,
				},
			},
		},
		AntigravityAccounts: []AntigravityAccountRecord{
			{
				ID:    "ag1",
				Email: "ag@example.com",
				Quota: &AntigravityQuota{
					SubscriptionTier: "pro",
					Buckets: []AntigravityQuotaBucket{
						{Key: "gemini:5h", Label: "Gemini · 5h", Percentage: 50, ResetAt: nowMs + 3600*1000},
						{Key: "gemini:weekly", Label: "Gemini · Weekly", Percentage: 87, ResetAt: nowMs + 6*24*3600*1000},
						{Key: "claude:5h", Label: "Claude · 5h", Percentage: 100, ResetAt: nowMs + 3600*1000},
						{Key: "claude:weekly", Label: "Claude · Weekly", Percentage: 100, ResetAt: nowMs + 6*24*3600*1000},
					},
				},
			},
		},
		WorkBuddyAccounts: []WorkBuddyAccountRecord{
			{
				ID:       "wb1",
				Nickname: "wbuser",
				Quota: &WorkBuddyQuota{
					HasTotalLeft: true,
					TotalLeft:    1250,
				},
			},
		},
		CursorAccounts: []CursorAccountRecord{
			{
				ID:    "cu1",
				Email: "cur@example.com",
				Quota: &CursorQuota{
					HasUsage:         true,
					RemainingPercent: 15,
				},
			},
		},
	}

	got := BuildTaskbarQuotaSnapshotFromHub(snap, nowMs)
	if len(got.Platforms) != 4 {
		t.Fatalf("expected 4 platforms, got %d: %+v", len(got.Platforms), got.Platforms)
	}
	if got.Platforms[0].Platform != PlatformCodex || got.Platforms[0].PrimaryLabel != "5h" || got.Platforms[0].PrimaryText != "86%" || got.Platforms[0].SecondaryLabel != "7d" || got.Platforms[0].SecondaryText != "64%" {
		t.Fatalf("unexpected codex item: %+v", got.Platforms[0])
	}
	if got.Platforms[1].Platform != PlatformAntigravity || got.Platforms[1].PrimaryLabel != "5h" || got.Platforms[1].PrimaryPct != 50 || got.Platforms[1].SecondaryLabel != "7d" || got.Platforms[1].SecondaryPct != 87 {
		t.Fatalf("unexpected ag 5h/weekly item: %+v", got.Platforms[1])
	}
	if got.Platforms[2].Platform != PlatformWorkBuddy || got.Platforms[2].PrimaryText != "1.2k" {
		t.Fatalf("unexpected wb item: %+v", got.Platforms[2])
	}
	if got.Platforms[3].Platform != PlatformCursor || !got.Platforms[3].HasAlert || got.Platforms[3].PrimaryPct != 15 {
		t.Fatalf("unexpected cursor alert item: %+v", got.Platforms[3])
	}
}
