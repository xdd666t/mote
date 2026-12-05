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

	// 1. 默认三联胶囊停靠左下角（96 DPI）
	cfg := contract.DefaultTaskbarMonitorConfig()
	rLeft := ComputeTaskbarOverlayRect(cfg, 96, tb, tray, mon)
	if rLeft.Left != 10 || rLeft.Width() != 218 || rLeft.Height() != 32 {
		t.Fatalf("unexpected left dock rect: %+v", rLeft)
	}
	if rLeft.Top != 1032+8 {
		t.Fatalf("expected vertical center at 1040, got %d", rLeft.Top)
	}

	// 2. 托盘左侧停靠（150% DPI = 144）
	cfg.Dock = "tray-left"
	cfg.Style = "capsule"
	rTray := ComputeTaskbarOverlayRect(cfg, 144, tb, tray, mon)
	if rTray.Right >= tray.Left {
		t.Fatalf("tray-left should stay to the left of tray: rect=%+v tray=%+v", rTray, tray)
	}

	// 3. 自由悬浮边界夹紧
	cfg.Dock = "floating"
	cfg.FloatX = 9999
	cfg.FloatY = -200
	rFloat := ComputeTaskbarOverlayRect(cfg, 96, tb, tray, mon)
	if rFloat.Right > mon.Right || rFloat.Top < mon.Top {
		t.Fatalf("floating rect not clamped to monitor: %+v", rFloat)
	}

	// 4. 速率格式化
	if got := strings.TrimSpace(FormatCompactSpeed(1536*1024, "bytes")); got != "1.5 MB/s" {
		t.Fatalf("expected 1.5 MB/s, got %q", got)
	}
	if got := strings.TrimSpace(FormatCompactSpeed(125000, "bits")); got != "1.0 Mbps" {
		t.Fatalf("expected 1.0 Mbps, got %q", got)
	}
}

func TestRenderTaskbarOverlayRGBANonEmpty(t *testing.T) {
	sample := contract.SystemMetricsSample{
		UploadBps:   245 * 1024,
		DownloadBps: 4.8 * 1024 * 1024,
		CPUPercent:  26,
		MemPercent:  62,
	}
	for _, style := range []string{"trio", "capsule", "minimal"} {
		for _, light := range []bool{true, false} {
			cfg := contract.DefaultTaskbarMonitorConfig()
			cfg.Style = style
			w, h := OverlayLogicalSize(style)
			img := RenderTaskbarOverlayRGBA(w, h, 96, cfg, sample, light)
			nonZero := 0
			for i := 3; i < len(img.Pix); i += 4 {
				if img.Pix[i] > 0 {
					nonZero++
				}
			}
			if nonZero == 0 {
				t.Fatalf("rendered overlay is completely transparent for style=%s light=%v", style, light)
			}
		}
	}
}
