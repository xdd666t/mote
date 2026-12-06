package tray

import (
	"testing"
	"time"

	"mote/backend/internal/feature/aihub/model"
)

func TestBuildTaskbarQuotaSnapshotFromHub(t *testing.T) {
	nowMs := time.Now().UnixMilli()
	snap := model.HubSnapshot{
		ActiveAccountIDs: map[string]string{
			model.PlatformCodex:       "c1",
			model.PlatformAntigravity: "ag1",
			model.PlatformWorkBuddy:   "wb1",
			model.PlatformCursor:      "cu1",
		},
		CodexAccounts: []model.CodexAccountRecord{
			{
				ID:       "c1",
				Email:    "dev@example.com",
				PlanType: "plus",
				Quota: &model.CodexQuota{
					HourlyPresent:    true,
					HourlyPercentage: 86,
					HourlyResetAt:    nowMs + 2*3600*1000,
					WeeklyPresent:    true,
					WeeklyPercentage: 64,
					WeeklyResetAt:    nowMs + 3*24*3600*1000,
				},
			},
		},
		AntigravityAccounts: []model.AntigravityAccountRecord{
			{
				ID:    "ag1",
				Email: "ag@example.com",
				Quota: &model.AntigravityQuota{
					SubscriptionTier: "pro",
					Buckets: []model.AntigravityQuotaBucket{
						{Key: "gemini:5h", Label: "Gemini · 5h", Percentage: 50, ResetAt: nowMs + 3600*1000},
						{Key: "gemini:weekly", Label: "Gemini · Weekly", Percentage: 87, ResetAt: nowMs + 6*24*3600*1000},
						{Key: "claude:5h", Label: "Claude · 5h", Percentage: 100, ResetAt: nowMs + 3600*1000},
						{Key: "claude:weekly", Label: "Claude · Weekly", Percentage: 100, ResetAt: nowMs + 6*24*3600*1000},
					},
				},
			},
		},
		WorkBuddyAccounts: []model.WorkBuddyAccountRecord{
			{
				ID:       "wb1",
				Nickname: "wbuser",
				Quota: &model.WorkBuddyQuota{
					HasTotalLeft: true,
					TotalLeft:    1250,
				},
			},
		},
		CursorAccounts: []model.CursorAccountRecord{
			{
				ID:    "cu1",
				Email: "cur@example.com",
				Quota: &model.CursorQuota{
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
	if got.Platforms[0].Platform != model.PlatformCodex || got.Platforms[0].PrimaryLabel != "5h" || got.Platforms[0].PrimaryText != "86%" || got.Platforms[0].SecondaryLabel != "7d" || got.Platforms[0].SecondaryText != "64%" {
		t.Fatalf("unexpected codex item: %+v", got.Platforms[0])
	}
	if got.Platforms[1].Platform != model.PlatformAntigravity || got.Platforms[1].PrimaryLabel != "5h" || got.Platforms[1].PrimaryPct != 50 || got.Platforms[1].SecondaryLabel != "7d" || got.Platforms[1].SecondaryPct != 87 {
		t.Fatalf("unexpected ag 5h/weekly item: %+v", got.Platforms[1])
	}
	if got.Platforms[2].Platform != model.PlatformWorkBuddy || got.Platforms[2].PrimaryText != "1.2k" {
		t.Fatalf("unexpected wb item: %+v", got.Platforms[2])
	}
	if got.Platforms[3].Platform != model.PlatformCursor || !got.Platforms[3].HasAlert || got.Platforms[3].PrimaryPct != 15 {
		t.Fatalf("unexpected cursor alert item: %+v", got.Platforms[3])
	}
}
