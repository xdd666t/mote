package desktophost

import (
	"strings"
	"testing"

	"mote/backend/internal/core/contract"
)

func TestComputeTaskbarOverlayRectAndFormat(t *testing.T) {
	tb := OverlayRect{Left: 0, Top: 1032, Right: 1920, Bottom: 1080}
	tray := OverlayRect{Left: 1680, Top: 1032, Right: 1920, Bottom: 1080}
	mon := OverlayRect{Left: 0, Top: 0, Right: 1920, Bottom: 1080}

	// 1. 默认网速 + 极简无进度条 CPU/RAM（无 AI 账号时紧凑 133x38）
	cfg := contract.DefaultTaskbarMonitorConfig()
	rLeft := ComputeTaskbarOverlayRect(cfg, 96, tb, tray, mon)
	if rLeft.Left != 10 || rLeft.Width() != 133 || rLeft.Height() != 38 {
		t.Fatalf("unexpected left dock rect without AI accounts: %+v", rLeft)
	}
	if rLeft.Top != 1032+5 {
		t.Fatalf("expected vertical center at 1037, got %d", rLeft.Top)
	}

	// 2. 带 AI 额度时动态扩展宽度并准确提供 AI 槽位命中区
	quota := contract.TaskbarAIQuotaSnapshot{
		Platforms: []contract.TaskbarAIPlatformQuota{
			{Platform: "codex", ShortName: "Codex", PrimaryPct: 86, PrimaryText: "86%", SecondaryText: "7d 64%"},
			{Platform: "antigravity", ShortName: "AG", PrimaryPct: 92, PrimaryText: "92%", SecondaryText: "C92·G100"},
		},
	}
	plan1 := ComputeOverlayLayoutPlan(cfg, quota, 0, 96, 44)
	if len(plan1.AISlots) != 1 || plan1.Width <= rLeft.Width() {
		t.Fatalf("expected 1 AI slot and wider bar, got plan=%+v", plan1)
	}
	if hit := plan1.HitTestAISlot((plan1.AISlots[0].Left + plan1.AISlots[0].Right) / 2); hit != 0 {
		t.Fatalf("expected HitTestAISlot=0, got %d", hit)
	}
	if hit := plan1.HitTestAISlot(plan1.NetLeft + 4); hit != -1 {
		t.Fatalf("expected HitTestAISlot=-1 on net area, got %d", hit)
	}

	// 3. 固定 2 个 AI 平台并排显示
	cfg.AiPlatforms = []string{"codex", "antigravity"}
	plan2 := ComputeOverlayLayoutPlan(cfg, quota, 0, 96, 44)
	if len(plan2.AISlots) != 2 || plan2.Width <= plan1.Width {
		t.Fatalf("expected 2 pinned AI slots, got plan=%+v", plan2)
	}

	// 4. 托盘左侧停靠（150% DPI = 144）
	cfg.Dock = "tray-left"
	cfg.ShowCpuRam = contract.BoolPtr(false)
	cfg.ShowAiQuota = contract.BoolPtr(false)
	rTray := ComputeTaskbarOverlayRect(cfg, 144, tb, tray, mon)
	if rTray.Right >= tray.Left {
		t.Fatalf("tray-left should stay to the left of tray: rect=%+v tray=%+v", rTray, tray)
	}

	// 5. 自由悬浮边界夹紧
	cfg.Dock = "floating"
	cfg.FloatX = 9999
	cfg.FloatY = -200
	rFloat := ComputeTaskbarOverlayRect(cfg, 96, tb, tray, mon)
	if rFloat.Right > mon.Right || rFloat.Top < mon.Top {
		t.Fatalf("floating rect not clamped to monitor: %+v", rFloat)
	}

	// 6. 速率拆分与格式化
	val, unit := FormatCompactSpeedParts(1536*1024, "bytes")
	if val != "1.5" || unit != "MB/s" {
		t.Fatalf("expected (1.5, MB/s), got (%q, %q)", val, unit)
	}
	if got := strings.TrimSpace(FormatCompactSpeed(1536*1024, "bytes")); got != "1.5 MB/s" {
		t.Fatalf("expected 1.5 MB/s, got %q", got)
	}
	if got := strings.TrimSpace(FormatCompactSpeed(125000, "bits")); got != "1.0 Mbps" {
		t.Fatalf("expected 1.0 Mbps, got %q", got)
	}
}

func TestRenderTaskbarOverlayCompositeWithAIQuota(t *testing.T) {
	sample := contract.SystemMetricsSample{
		UploadBps:   18.5 * 1024,
		DownloadBps: 84.4 * 1024,
		CPUPercent:  12,
		MemPercent:  51,
	}
	quota := contract.TaskbarAIQuotaSnapshot{
		Platforms: []contract.TaskbarAIPlatformQuota{
			{Platform: "codex", ShortName: "Codex", PrimaryPct: 86, PrimaryText: "86%", SecondaryText: "7d 64%"},
			{Platform: "cursor", ShortName: "Cursor", PrimaryPct: 14, PrimaryText: "14%", SecondaryText: "dev", HasAlert: true},
		},
	}

	for _, mode := range []string{"ring", "compact"} {
		for _, light := range []bool{true, false} {
			for _, hoverSlot := range []int{-1, 0} {
				cfg := contract.DefaultTaskbarMonitorConfig()
				cfg.AiQuotaMode = mode
				plan := ComputeOverlayLayoutPlan(cfg, quota, 0, 144, 66)
				img := RenderTaskbarOverlayComposite(plan, 144, cfg, sample, light, hoverSlot >= 0, hoverSlot)
				nonZero := 0
				for i := 3; i < len(img.Pix); i += 4 {
					if img.Pix[i] > 0 {
						nonZero++
					}
				}
				if nonZero == 0 {
					t.Fatalf("rendered overlay is completely transparent: mode=%s light=%v hoverSlot=%d", mode, light, hoverSlot)
				}
				if hoverSlot == -1 {
					off := img.PixOffset(plan.Width/2, 3)
					if a := img.Pix[off+3]; a != 1 {
						t.Fatalf("expected seamless idle hitbox alpha=1 at top-center, got %d", a)
					}
				}
			}
		}
	}
}
