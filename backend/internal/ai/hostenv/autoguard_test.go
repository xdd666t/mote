package hostenv

import (
	"testing"

	"mote/backend/internal/ai/spi"
)

func TestEvaluatePercentAutoGuardThresholdBoundaries(t *testing.T) {
	pcts := map[string]int{
		"a1": 15, // 恰好等于阈值 15%
		"a2": 15, // 候选等于阈值，不得选中
		"a3": 16, // 候选严格高于阈值
	}
	project := func(a spi.StoredAccount) spi.AccountProjection {
		p := pcts[a.ID]
		return spi.AccountProjection{
			ID: a.ID, RemainingPct: &p, EligibleForAuto: true, CanSwitch: true,
		}
	}
	accs := []spi.StoredAccount{{ID: "a1"}, {ID: "a2"}, {ID: "a3"}}
	cfg := spi.PercentAutoSwitchConfig{AutoSwitchEnabled: true, Threshold: 15}

	// 1. 当前剩余 == 阈值 时应触发切号，并跳过 == 阈值的 a2，选中严格大于阈值的 a3
	dec := EvaluatePercentAutoGuard(cfg, accs, "a1", project, "Test")
	if !dec.ShouldSwitch || dec.CandidateID != "a3" {
		t.Fatalf("expected switch to a3 at exact threshold boundary, got %+v", dec)
	}

	// 2. 若仅剩等于阈值的候选 a2，不得发生无效切换
	decNoCand := EvaluatePercentAutoGuard(cfg, []spi.StoredAccount{{ID: "a1"}, {ID: "a2"}}, "a1", project, "Test")
	if decNoCand.ShouldSwitch {
		t.Fatalf("expected no switch when only candidate equals threshold, got %+v", decNoCand)
	}

	// 3. 当前剩余 > 阈值时不得触发
	pcts["a1"] = 16
	decAbove := EvaluatePercentAutoGuard(cfg, accs, "a1", project, "Test")
	if decAbove.ShouldSwitch {
		t.Fatalf("expected no switch when active account > threshold, got %+v", decAbove)
	}
}
