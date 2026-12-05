package desktophost

import (
	"strings"
	"testing"

	"mote/backend/internal/feature/aihub"
)

func TestBuildTrayTooltipAndMenuItems(t *testing.T) {
	snap := &aihub.HubSnapshot{
		ActiveAccountIDs: map[string]string{
			aihub.PlatformCodex:       "c1",
			aihub.PlatformAntigravity: "a1",
			aihub.PlatformWorkBuddy:   "w1",
		},
		CodexAccounts: []aihub.CodexAccountRecord{
			{ID: "c1", Email: "cur@example.com", AuthMode: "oauth", Quota: &aihub.CodexQuota{HourlyPresent: true, HourlyPercentage: 25, WeeklyPresent: true, WeeklyPercentage: 60}},
			{ID: "c2", Email: "full@example.com", AuthMode: "oauth", Quota: &aihub.CodexQuota{HourlyPresent: true, HourlyPercentage: 100, WeeklyPresent: true, WeeklyPercentage: 95}},
		},
		AntigravityAccounts: []aihub.AntigravityAccountRecord{
			{ID: "a1", Email: "ag@example.com", Quota: &aihub.AntigravityQuota{Buckets: []aihub.AntigravityQuotaBucket{{Key: "claude:5h", Percentage: 80}}}},
		},
		WorkBuddyAccounts: []aihub.WorkBuddyAccountRecord{
			{ID: "w1", Nickname: "Tester", Quota: &aihub.WorkBuddyQuota{HasTotalLeft: true, TotalLeft: 1240}},
		},
	}

	tip := BuildTrayTooltip(snap)
	if !strings.Contains(tip, "Codex 25%/60%") || !strings.Contains(tip, "AG 80%") || !strings.Contains(tip, "WB 1240分") {
		t.Fatalf("unexpected tray tooltip: %q", tip)
	}

	items := BuildTrayMenuItems(snap, TrayCallbacks{})
	foundCodexSub := false
	foundRec := false
	for _, it := range items {
		if it.ID == "tray_group_codex" {
			foundCodexSub = true
			for _, sub := range it.Submenu {
				if strings.HasPrefix(sub.ID, "tray_codex_rec_") && strings.Contains(sub.Label, "full@example.com") {
					foundRec = true
				}
			}
		}
	}
	if !foundCodexSub || !foundRec {
		t.Fatalf("expected Codex submenu with recommended quick-switch entry")
	}
}
