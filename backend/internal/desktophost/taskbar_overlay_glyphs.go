package desktophost

import (
	"image"
	"image/color"
	"math"

	"golang.org/x/image/vector"
)

// drawPlatformVectorGlyph 在微圆环中心绘制各 AI 平台专属的极简几何标识（全矢量抗锯齿，适配 100%~200% DPI）。
func drawPlatformVectorGlyph(img *image.RGBA, platform string, cx, cy, radius, scale float64, col color.NRGBA) {
	stroke := math.Max(1.05, 1.15*scale)
	switch platform {
	case "codex":
		// 极简六边形 + 中心微点（呼应 Codex 六角标志）
		drawRegularPolygonOutline(img, cx, cy, radius*0.95, 6, -math.Pi/2, stroke, col)
		drawFilledCircle(img, cx, cy, math.Max(1.0, 1.15*scale), col)
	case "antigravity":
		// 锐利纸飞机/三角箭头（呼应 Antigravity 标志）
		b := img.Bounds()
		ras := vector.NewRasterizer(b.Dx(), b.Dy())
		topX, topY := float32(cx), float32(cy-radius*0.98)
		rightX, rightY := float32(cx+radius*0.86), float32(cy+radius*0.82)
		notchX, notchY := float32(cx), float32(cy+radius*0.24)
		leftX, leftY := float32(cx-radius*0.86), float32(cy+radius*0.82)
		ras.MoveTo(topX, topY)
		ras.LineTo(rightX, rightY)
		ras.LineTo(notchX, notchY)
		ras.LineTo(leftX, leftY)
		ras.ClosePath()
		ras.Draw(img, b, image.NewUniform(col), image.Point{})
	case "workbuddy":
		// 干净几何 W 折线（呼应 WorkBuddy 标志）
		pts := [][2]float64{
			{cx - radius*0.88, cy - radius*0.58},
			{cx - radius*0.44, cy + radius*0.64},
			{cx, cy - radius*0.22},
			{cx + radius*0.44, cy + radius*0.64},
			{cx + radius*0.88, cy - radius*0.58},
		}
		drawPolylineStroke(img, pts, stroke, col)
	case "cursor":
		// 斜向极简指针箭头（呼应 Cursor 光标标志）
		b := img.Bounds()
		ras := vector.NewRasterizer(b.Dx(), b.Dy())
		ras.MoveTo(float32(cx-radius*0.65), float32(cy-radius*0.82))
		ras.LineTo(float32(cx+radius*0.85), float32(cy+radius*0.05))
		ras.LineTo(float32(cx+radius*0.12), float32(cy+radius*0.18))
		ras.LineTo(float32(cx-radius*0.18), float32(cy+radius*0.88))
		ras.ClosePath()
		ras.Draw(img, b, image.NewUniform(col), image.Point{})
	case "trae":
		// 精致四角星芒 ✦（呼应 Trae 标志）
		b := img.Bounds()
		ras := vector.NewRasterizer(b.Dx(), b.Dy())
		rOuter := radius * 1.02
		rInner := radius * 0.30
		for i := 0; i < 8; i++ {
			ang := -math.Pi/2 + float64(i)*math.Pi/4
			r := rInner
			if i%2 == 0 {
				r = rOuter
			}
			x := float32(cx + r*math.Cos(ang))
			y := float32(cy + r*math.Sin(ang))
			if i == 0 {
				ras.MoveTo(x, y)
			} else {
				ras.LineTo(x, y)
			}
		}
		ras.ClosePath()
		ras.Draw(img, b, image.NewUniform(col), image.Point{})
	case "qoder":
		// 极简 Q 圆环 + 右下斜尾
		drawMiniQuotaRing(img, cx-radius*0.06, cy-radius*0.06, radius*0.64, stroke, 100, true, col, color.NRGBA{})
		drawSegmentStroke(img, cx+radius*0.26, cy+radius*0.26, cx+radius*0.84, cy+radius*0.84, stroke, col)
	case "kiro":
		// 几何菱晶 + 中心微点（呼应 Kiro 标志）
		drawRegularPolygonOutline(img, cx, cy, radius*0.95, 4, -math.Pi/2, stroke, col)
		drawFilledCircle(img, cx, cy, math.Max(1.0, 1.1*scale), col)
	default:
		drawFilledCircle(img, cx, cy, math.Max(1.8, radius*0.48), col)
	}
}

func drawRegularPolygonOutline(img *image.RGBA, cx, cy, r float64, sides int, startAngle, stroke float64, col color.NRGBA) {
	if sides < 3 {
		return
	}
	pts := make([][2]float64, sides+1)
	for i := 0; i <= sides; i++ {
		ang := startAngle + float64(i%sides)*(2*math.Pi/float64(sides))
		pts[i] = [2]float64{cx + r*math.Cos(ang), cy + r*math.Sin(ang)}
	}
	drawPolylineStroke(img, pts, stroke, col)
}

func drawPolylineStroke(img *image.RGBA, pts [][2]float64, stroke float64, col color.NRGBA) {
	for i := 0; i+1 < len(pts); i++ {
		drawSegmentStroke(img, pts[i][0], pts[i][1], pts[i+1][0], pts[i+1][1], stroke, col)
	}
}

// drawSegmentStroke 使用解析胶囊距离场（Capsule SDF）绘制任意角度超清晰抗锯齿线段。
func drawSegmentStroke(img *image.RGBA, x1, y1, x2, y2, stroke float64, col color.NRGBA) {
	hs := stroke / 2.0
	pad := hs + 1.5
	minX := maxInt(img.Bounds().Min.X, int(math.Floor(math.Min(x1, x2)-pad)))
	maxX := minInt(img.Bounds().Max.X, int(math.Ceil(math.Max(x1, x2)+pad)))
	minY := maxInt(img.Bounds().Min.Y, int(math.Floor(math.Min(y1, y2)-pad)))
	maxY := minInt(img.Bounds().Max.Y, int(math.Ceil(math.Max(y1, y2)+pad)))

	vx, vy := x2-x1, y2-y1
	segLen2 := vx*vx + vy*vy
	for py := minY; py < maxY; py++ {
		fy := float64(py) + 0.5
		for px := minX; px < maxX; px++ {
			fx := float64(px) + 0.5
			var t float64
			if segLen2 > 1e-6 {
				t = clamp01(((fx-x1)*vx + (fy-y1)*vy) / segLen2)
			}
			dx := fx - (x1 + vx*t)
			dy := fy - (y1 + vy*t)
			cov := clamp01(0.5 - (math.Hypot(dx, dy) - hs))
			if cov <= 0 {
				continue
			}
			c := col
			c.A = uint8(math.Round(float64(c.A) * cov))
			blendPixel(img, px, py, c)
		}
	}
}
