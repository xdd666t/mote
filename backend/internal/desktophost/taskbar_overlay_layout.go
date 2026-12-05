package desktophost

import (
	"fmt"
	"math"

	"mote/backend/internal/core/contract"
)

// OverlayRect 表示屏幕像素坐标矩形。
type OverlayRect struct {
	Left   int
	Top    int
	Right  int
	Bottom int
}

func (r OverlayRect) Width() int  { return r.Right - r.Left }
func (r OverlayRect) Height() int { return r.Bottom - r.Top }

// OverlayLogicalSize 返回各外观风格在 96 DPI 下的逻辑宽高 (DIP)。
func OverlayLogicalSize(style string) (w, h int) {
	switch style {
	case "capsule":
		return 118, 32
	case "minimal":
		return 108, 32
	default: // "trio"
		return 218, 32
	}
}

// ComputeTaskbarOverlayRect 根据任务栏/托盘几何、DPI 与用户配置计算物理像素坐标。
func ComputeTaskbarOverlayRect(
	cfg contract.TaskbarMonitorConfig,
	dpi int,
	taskbar OverlayRect,
	tray OverlayRect,
	monitor OverlayRect,
) OverlayRect {
	if dpi <= 0 {
		dpi = 96
	}
	scale := float64(dpi) / 96.0
	dip := func(v int) int {
		return int(math.Round(float64(v) * scale))
	}

	lw, lh := OverlayLogicalSize(cfg.Style)
	w := dip(lw)
	h := dip(lh)
	tbH := taskbar.Height()
	if tbH > 0 && h > tbH-dip(4) {
		h = tbH - dip(4)
		if h < dip(22) {
			h = dip(22)
		}
	}

	var x, y int
	switch cfg.Dock {
	case "floating":
		if cfg.FloatX == 0 && cfg.FloatY == 0 {
			x = monitor.Right - w - dip(20)
			if taskbar.Top > monitor.Top {
				y = taskbar.Top - h - dip(14)
			} else {
				y = monitor.Bottom - h - dip(64)
			}
		} else {
			x = cfg.FloatX
			y = cfg.FloatY
		}
		if monitor.Width() > w {
			if x < monitor.Left {
				x = monitor.Left
			}
			if x+w > monitor.Right {
				x = monitor.Right - w
			}
		}
		if monitor.Height() > h {
			if y < monitor.Top {
				y = monitor.Top
			}
			if y+h > monitor.Bottom {
				y = monitor.Bottom - h
			}
		}
	case "tray-left":
		offset := dip(cfg.OffsetX)
		if offset < dip(6) {
			offset = dip(6)
		}
		if tray.Width() > 0 && tray.Left > taskbar.Left+w {
			x = tray.Left - w - offset
		} else {
			x = taskbar.Right - w - dip(180) - offset
		}
		y = taskbar.Top + (tbH-h)/2
		if taskbar.Width() > w {
			if x < taskbar.Left+dip(4) {
				x = taskbar.Left + dip(4)
			}
			if x+w > taskbar.Right-dip(4) {
				x = taskbar.Right - w - dip(4)
			}
		}
	default: // "left"（默认停靠任务栏左下角）
		offset := dip(cfg.OffsetX)
		if offset < dip(6) {
			offset = dip(6)
		}
		x = taskbar.Left + offset
		y = taskbar.Top + (tbH-h)/2
		if taskbar.Width() > w && x+w > taskbar.Right-dip(4) {
			x = taskbar.Right - w - dip(4)
		}
	}

	return OverlayRect{
		Left:   x,
		Top:    y,
		Right:  x + w,
		Bottom: y + h,
	}
}

// FormatCompactSpeed 将每秒字节数格式化为固定宽度的紧凑网速字符串，防止数字跳动。
func FormatCompactSpeed(bytesPerSec float64, unit string) string {
	if bytesPerSec < 0 || math.IsNaN(bytesPerSec) || math.IsInf(bytesPerSec, 0) {
		bytesPerSec = 0
	}
	if unit == "bits" {
		bps := bytesPerSec * 8
		switch {
		case bps < 1000:
			return fmt.Sprintf("%4.0f bps", bps)
		case bps < 1000*1000:
			v := bps / 1000
			if v >= 100 {
				return fmt.Sprintf("%4.0f Kbps", v)
			}
			return fmt.Sprintf("%4.1f Kbps", v)
		case bps < 1000*1000*1000:
			v := bps / (1000 * 1000)
			if v >= 100 {
				return fmt.Sprintf("%4.0f Mbps", v)
			}
			return fmt.Sprintf("%4.1f Mbps", v)
		default:
			return fmt.Sprintf("%4.2f Gbps", bps/(1000*1000*1000))
		}
	}

	switch {
	case bytesPerSec < 1024:
		return fmt.Sprintf("%4.0f B/s", bytesPerSec)
	case bytesPerSec < 1024*1024:
		v := bytesPerSec / 1024
		if v >= 100 {
			return fmt.Sprintf("%4.0f KB/s", v)
		}
		return fmt.Sprintf("%4.1f KB/s", v)
	case bytesPerSec < 1024*1024*1024:
		v := bytesPerSec / (1024 * 1024)
		if v >= 100 {
			return fmt.Sprintf("%4.0f MB/s", v)
		}
		return fmt.Sprintf("%4.1f MB/s", v)
	default:
		return fmt.Sprintf("%4.2f GB/s", bytesPerSec/(1024*1024*1024))
	}
}
