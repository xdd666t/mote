package spi

import (
	"reflect"
	"testing"
)

func TestRankAutoGuardCandidatesStrategies(t *testing.T) {
	const (
		hourMs = int64(3600 * 1000)
		dayMs  = int64(24 * 3600 * 1000)
	)
	nowMs := int64(1_800_000_000_000)

	cands := []AutoGuardCandidate{
		{ID: "sub_18d_idle", Score: 100, Priority: 1, ExpiresAtMs: nowMs + 18*dayMs},
		{ID: "sub_9d_idle", Score: 100, Priority: 2, ExpiresAtMs: nowMs + 9*dayMs},
		{ID: "tick_4h", Score: 100, Priority: 3, ResetAtMs: nowMs + 4*hourMs, ExpiresAtMs: nowMs + 18*dayMs},
		{ID: "tick_1h", Score: 93, Priority: 4, ResetAtMs: nowMs + 1*hourMs, ExpiresAtMs: nowMs + 18*dayMs},
		{ID: "tick_low_20pct", Score: 20, Priority: 0, ResetAtMs: nowMs + 1800*1000, ExpiresAtMs: nowMs + 18*dayMs},
		{ID: "expiring_24h", Score: 60, Priority: 5, ExpiresAtMs: nowMs + 24*hourMs, Expiring: true},
	}

	// 1. FEFO 默认策略：临期 72h > 舒适余量且即将重置的 5h 窗口（1h < 4h） > 更早到期订阅（9d < 18d） > 低余量兜底
	gotFEFO := RankAutoGuardCandidates(AutoSwitchStrategyFEFO, cands, nowMs)
	wantFEFO := []string{"expiring_24h", "tick_1h", "tick_4h", "sub_9d_idle", "sub_18d_idle", "tick_low_20pct"}
	if !reflect.DeepEqual(gotFEFO, wantFEFO) {
		t.Fatalf("FEFO order mismatch:\ngot:  %v\nwant: %v", gotFEFO, wantFEFO)
	}

	// 2. MaxQuota 策略：分数从高到低，同分按 Priority 升序
	gotMax := RankAutoGuardCandidates(AutoSwitchStrategyMaxQuota, cands, nowMs)
	wantMax := []string{"sub_18d_idle", "sub_9d_idle", "tick_4h", "tick_1h", "expiring_24h", "tick_low_20pct"}
	if !reflect.DeepEqual(gotMax, wantMax) {
		t.Fatalf("MaxQuota order mismatch:\ngot:  %v\nwant: %v", gotMax, wantMax)
	}

	// 3. Priority 策略：严格遵循列表 Priority 升序
	gotPrio := RankAutoGuardCandidates(AutoSwitchStrategyPriority, cands, nowMs)
	wantPrio := []string{"tick_low_20pct", "sub_18d_idle", "sub_9d_idle", "tick_4h", "tick_1h", "expiring_24h"}
	if !reflect.DeepEqual(gotPrio, wantPrio) {
		t.Fatalf("Priority order mismatch:\ngot:  %v\nwant: %v", gotPrio, wantPrio)
	}
}

func TestClampTaskResumeMaxRelays(t *testing.T) {
	cases := []struct {
		in   int
		want int
	}{
		{-5, 3},
		{0, 3},
		{1, 1},
		{3, 3},
		{15, 15},
		{100, 100},
		{150, 100},
	}
	for _, tc := range cases {
		if got := ClampTaskResumeMaxRelays(tc.in); got != tc.want {
			t.Fatalf("ClampTaskResumeMaxRelays(%d) = %d, want %d", tc.in, got, tc.want)
		}
	}
}
