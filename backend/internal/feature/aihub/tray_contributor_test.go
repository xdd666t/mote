package aihub

import (
	"strings"
	"testing"
)

func TestBuildTrayContribution(t *testing.T) {
	snap := HubSnapshot{
		ActiveAccountIDs: map[string]string{
			PlatformCodex:       "c1",
			PlatformAntigravity: "a1",
			PlatformWorkBuddy:   "w1",
		},
		CodexAccounts: []CodexAccountRecord{
			{ID: "c1", Email: "cur@example.com", AuthMode: "oauth", Quota: &CodexQuota{HourlyPresent: true, HourlyPercentage: 25, WeeklyPresent: true, WeeklyPercentage: 60}},
			{ID: "c2", Email: "full@example.com", AuthMode: "oauth", Quota: &CodexQuota{HourlyPresent: true, HourlyPercentage: 100, WeeklyPresent: true, WeeklyPercentage: 95}},
		},
		AntigravityAccounts: []AntigravityAccountRecord{
			{ID: "a1", Email: "ag@example.com", Quota: &AntigravityQuota{Buckets: []AntigravityQuotaBucket{{Key: "claude:5h", Percentage: 80}}}},
		},
		WorkBuddyAccounts: []WorkBuddyAccountRecord{
			{ID: "w1", Nickname: "Tester", Quota: &WorkBuddyQuota{HasTotalLeft: true, TotalLeft: 1240}},
		},
	}

	contrib := BuildTrayContribution(snap)
	joinedTip := strings.Join(contrib.TooltipFragments, " | ")
	if !strings.Contains(joinedTip, "Codex 25%/60%") || !strings.Contains(joinedTip, "AG 80%") || !strings.Contains(joinedTip, "WB 1240分") {
		t.Fatalf("unexpected tray tooltip fragments: %q", joinedTip)
	}

	foundCodexSub := false
	foundRec := false
	for _, it := range contrib.Items {
		if it.ID == "tray_group_codex" {
			foundCodexSub = true
			for _, sub := range it.Submenu {
				if strings.HasPrefix(sub.ID, "tray_codex_rec_") &&
					strings.Contains(sub.Label, "full@example.com") &&
					sub.ActionID == "aihub:switch:codex:c2" {
					foundRec = true
				}
			}
		}
	}
	if !foundCodexSub || !foundRec {
		t.Fatalf("expected Codex submenu with recommended quick-switch action spec, got: %+v", contrib.Items)
	}
}
