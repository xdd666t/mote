package desktophost

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"

	"mote/backend/internal/core/contract"
)

type overlayFontCache struct {
	once    sync.Once
	semi    *opentype.Font
	regular *opentype.Font
	mu      sync.Mutex
	faces   map[string]font.Face
}

var sharedOverlayFonts = &overlayFontCache{
	faces: make(map[string]font.Face),
}

func (c *overlayFontCache) loadOnce() {
	c.once.Do(func() {
		winDir := os.Getenv("SystemRoot")
		if winDir == "" {
			winDir = `C:\Windows`
		}
		fontsDir := filepath.Join(winDir, "Fonts")
		semiCandidates := []string{
			filepath.Join(fontsDir, "seguisb.ttf"),
			filepath.Join(fontsDir, "segoeuib.ttf"),
			filepath.Join(fontsDir, "segoeui.ttf"),
			filepath.Join(fontsDir, "arialbd.ttf"),
		}
		regCandidates := []string{
			filepath.Join(fontsDir, "segoeui.ttf"),
			filepath.Join(fontsDir, "seguisb.ttf"),
			filepath.Join(fontsDir, "arial.ttf"),
		}
		for _, p := range semiCandidates {
			if raw, err := os.ReadFile(p); err == nil {
				if parsed, pErr := opentype.Parse(raw); pErr == nil {
					c.semi = parsed
					break
				}
			}
		}
		for _, p := range regCandidates {
			if raw, err := os.ReadFile(p); err == nil {
				if parsed, pErr := opentype.Parse(raw); pErr == nil {
					c.regular = parsed
					break
				}
			}
		}
		if c.regular == nil {
			c.regular = c.semi
		}
		if c.semi == nil {
			c.semi = c.regular
		}
	})
}

func (c *overlayFontCache) face(semi bool, sizePt float64, dpi int) font.Face {
	c.loadOnce()
	f := c.regular
	if semi {
		f = c.semi
	}
	if f == nil {
		return basicfont.Face7x13
	}
	if dpi <= 0 {
		dpi = 96
	}
	key := fmt.Sprintf("%v:%.2f:%d", semi, sizePt, dpi)
	c.mu.Lock()
	defer c.mu.Unlock()
	if cached, ok := c.faces[key]; ok {
		return cached
	}
	fc, err := opentype.NewFace(f, &opentype.FaceOptions{
		Size:    sizePt,
		DPI:     float64(dpi),
		Hinting: font.HintingFull,
	})
	if err != nil {
		return basicfont.Face7x13
	}
	c.faces[key] = fc
	return fc
}

type overlayPalette struct {
	bgTop      color.NRGBA
	bgBottom   color.NRGBA
	border     color.NRGBA
	topSheen   color.NRGBA
	divider    color.NRGBA
	textMain   color.NRGBA
	textMuted  color.NRGBA
	textShadow color.NRGBA
	upAccent   color.NRGBA
	downAccent color.NRGBA
	barTrack   color.NRGBA
	barLow     color.NRGBA
	barWarn    color.NRGBA
	barHigh    color.NRGBA
}

func resolveOverlayPalette(light bool) overlayPalette {
	if light {
		return overlayPalette{
			bgTop:      color.NRGBA{255, 255, 255, 224},
			bgBottom:   color.NRGBA{244, 247, 252, 214},
			border:     color.NRGBA{15, 23, 42, 34},
			topSheen:   color.NRGBA{255, 255, 255, 210},
			divider:    color.NRGBA{15, 23, 42, 26},
			textMain:   color.NRGBA{15, 23, 42, 248},
			textMuted:  color.NRGBA{71, 85, 105, 235},
			textShadow: color.NRGBA{255, 255, 255, 165},
			upAccent:   color.NRGBA{79, 70, 229, 255},
			downAccent: color.NRGBA{5, 150, 105, 255},
			barTrack:   color.NRGBA{15, 23, 42, 24},
			barLow:     color.NRGBA{37, 99, 235, 235},
			barWarn:    color.NRGBA{217, 119, 6, 245},
			barHigh:    color.NRGBA{220, 38, 38, 245},
		}
	}
	return overlayPalette{
		bgTop:      color.NRGBA{30, 38, 54, 216},
		bgBottom:   color.NRGBA{20, 26, 38, 212},
		border:     color.NRGBA{248, 250, 252, 38},
		topSheen:   color.NRGBA{255, 255, 255, 36},
		divider:    color.NRGBA{248, 250, 252, 30},
		textMain:   color.NRGBA{248, 250, 252, 250},
		textMuted:  color.NRGBA{148, 163, 184, 240},
		textShadow: color.NRGBA{10, 14, 22, 185},
		upAccent:   color.NRGBA{129, 140, 248, 255},
		downAccent: color.NRGBA{52, 211, 153, 255},
		barTrack:   color.NRGBA{248, 250, 252, 32},
		barLow:     color.NRGBA{96, 165, 250, 240},
		barWarn:    color.NRGBA{251, 191, 36, 245},
		barHigh:    color.NRGBA{248, 113, 113, 245},
	}
}

// RenderTaskbarOverlayRGBA 将任务栏网速/三联胶囊渲染为预乘 Alpha 的 RGBA 画布。
func RenderTaskbarOverlayRGBA(
	w, h, dpi int,
	cfg contract.TaskbarMonitorConfig,
	sample contract.SystemMetricsSample,
	systemLightTheme bool,
) *image.RGBA {
	if w < 16 {
		w = 16
	}
	if h < 16 {
		h = 16
	}
	if dpi <= 0 {
		dpi = 96
	}
	scale := float64(dpi) / 96.0
	px := func(v float64) float64 { return v * scale }

	isLight := systemLightTheme
	switch cfg.Theme {
	case "light":
		isLight = true
	case "dark":
		isLight = false
	}
	pal := resolveOverlayPalette(isLight)
	img := image.NewRGBA(image.Rect(0, 0, w, h))

	// 1. 磨砂胶囊底板（极简文字模式不画底板）
	if cfg.Style != "minimal" {
		radius := px(9.5)
		if radius > float64(h)/2-1 {
			radius = float64(h)/2 - 1
		}
		drawGlassCapsule(img, 0.5, 0.5, float64(w)-1.0, float64(h)-1.0, radius, pal)
	}

	speedFace := sharedOverlayFonts.face(true, 8.6, dpi)
	labelFace := sharedOverlayFonts.face(true, 7.2, dpi)
	valFace := sharedOverlayFonts.face(true, 8.2, dpi)

	upText := strings.TrimSpace(FormatCompactSpeed(sample.UploadBps, cfg.Unit))
	downText := strings.TrimSpace(FormatCompactSpeed(sample.DownloadBps, cfg.Unit))

	topBaseline := int(math.Round(float64(h)*0.42)) + int(math.Round(px(1.2)))
	botBaseline := int(math.Round(float64(h)*0.84)) - int(math.Round(px(0.5)))

	arrowX := px(10)
	textLeft := int(math.Round(px(22)))
	netRight := w - int(math.Round(px(10)))
	if cfg.Style == "minimal" {
		arrowX = px(4)
		textLeft = int(math.Round(px(15)))
		netRight = w - int(math.Round(px(4)))
	}
	if cfg.Style == "trio" {
		netRight = int(math.Round(px(110)))
	}

	// 2. 矢量上传 / 下载箭头与速率数值（右对齐防抖）
	arrowSize := px(5.6)
	drawArrowUp(img, arrowX, float64(h)*0.29, arrowSize, pal.upAccent)
	drawArrowDown(img, arrowX, float64(h)*0.71, arrowSize, pal.downAccent)

	drawTextAligned(img, speedFace, upText, textLeft, netRight, topBaseline, pal.textMain, cfg.Style == "minimal", pal.textShadow)
	drawTextAligned(img, speedFace, downText, textLeft, netRight, botBaseline, pal.textMain, cfg.Style == "minimal", pal.textShadow)

	// 3. 三联模式：分隔线 + CPU / 内存紧凑遥测 + 微型进度条
	if cfg.Style == "trio" {
		divX := int(math.Round(px(118)))
		divTop := int(math.Round(px(6)))
		divBot := h - int(math.Round(px(6)))
		for y := divTop; y < divBot; y++ {
			blendPixel(img, divX, y, pal.divider)
		}

		cpuPct := clampPercent(sample.CPUPercent)
		memPct := clampPercent(sample.MemPercent)

		metricLeft := int(math.Round(px(126)))
		metricRight := w - int(math.Round(px(10)))
		barLeft := float64(metricLeft) + px(26)
		barWidth := float64(metricRight) - barLeft - px(28)
		barH := math.Max(2.2, px(2.6))

		// CPU 行
		drawTextLeft(img, labelFace, "CPU", metricLeft, topBaseline, pal.textMuted)
		if barWidth >= px(16) {
			drawMicroBar(img, barLeft, float64(h)*0.29-barH/2, barWidth, barH, cpuPct, pal)
		}
		drawTextAligned(img, valFace, fmt.Sprintf("%d%%", int(math.Round(cpuPct))), metricLeft, metricRight, topBaseline, pal.textMain, false, color.NRGBA{})

		// RAM 行
		drawTextLeft(img, labelFace, "RAM", metricLeft, botBaseline, pal.textMuted)
		if barWidth >= px(16) {
			drawMicroBar(img, barLeft, float64(h)*0.71-barH/2, barWidth, barH, memPct, pal)
		}
		drawTextAligned(img, valFace, fmt.Sprintf("%d%%", int(math.Round(memPct))), metricLeft, metricRight, botBaseline, pal.textMain, false, color.NRGBA{})
	}

	return img
}

func clampPercent(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

func drawGlassCapsule(img *image.RGBA, x, y, w, h, r float64, pal overlayPalette) {
	cx := x + w/2
	cy := y + h/2
	hx := w/2 - r
	hy := h/2 - r
	bounds := img.Bounds()
	for py := bounds.Min.Y; py < bounds.Max.Y; py++ {
		t := float64(py-bounds.Min.Y) / math.Max(1, float64(bounds.Dy()-1))
		fill := lerpNRGBA(pal.bgTop, pal.bgBottom, t)
		for px := bounds.Min.X; px < bounds.Max.X; px++ {
			fx := math.Abs(float64(px)+0.5-cx) - hx
			fy := math.Abs(float64(py)+0.5-cy) - hy
			ox := math.Max(fx, 0)
			oy := math.Max(fy, 0)
			dist := math.Hypot(ox, oy) + math.Min(math.Max(fx, fy), 0) - r

			// 抗锯齿填充覆盖率
			cov := clamp01(0.5 - dist)
			if cov <= 0 {
				continue
			}
			c := fill
			c.A = uint8(math.Round(float64(c.A) * cov))
			blendPixel(img, px, py, c)

			// 1px 精致边框描边
			borderCov := clamp01(1.0 - math.Abs(dist+0.5))
			if borderCov > 0 {
				bc := pal.border
				if float64(py) < y+2.2 {
					bc = lerpNRGBA(pal.topSheen, pal.border, 0.55)
				}
				bc.A = uint8(math.Round(float64(bc.A) * borderCov))
				blendPixel(img, px, py, bc)
			}
		}
	}
}

func drawMicroBar(img *image.RGBA, x, y, w, h, pct float64, pal overlayPalette) {
	r := h / 2
	drawRoundedRectFill(img, x, y, w, h, r, pal.barTrack)
	fillW := w * (pct / 100.0)
	if fillW < h {
		fillW = h
	}
	barColor := pal.barLow
	if pct >= 90 {
		barColor = pal.barHigh
	} else if pct >= 75 {
		barColor = pal.barWarn
	}
	drawRoundedRectFill(img, x, y, fillW, h, r, barColor)
}

func drawRoundedRectFill(img *image.RGBA, x, y, w, h, r float64, col color.NRGBA) {
	if w <= 0 || h <= 0 {
		return
	}
	if r > w/2 {
		r = w / 2
	}
	if r > h/2 {
		r = h / 2
	}
	minX := maxInt(img.Bounds().Min.X, int(math.Floor(x-1)))
	maxX := minInt(img.Bounds().Max.X, int(math.Ceil(x+w+1)))
	minY := maxInt(img.Bounds().Min.Y, int(math.Floor(y-1)))
	maxY := minInt(img.Bounds().Max.Y, int(math.Ceil(y+h+1)))
	cx := x + w/2
	cy := y + h/2
	hx := w/2 - r
	hy := h/2 - r
	for py := minY; py < maxY; py++ {
		for px := minX; px < maxX; px++ {
			fx := math.Abs(float64(px)+0.5-cx) - hx
			fy := math.Abs(float64(py)+0.5-cy) - hy
			dist := math.Hypot(math.Max(fx, 0), math.Max(fy, 0)) + math.Min(math.Max(fx, fy), 0) - r
			cov := clamp01(0.5 - dist)
			if cov <= 0 {
				continue
			}
			c := col
			c.A = uint8(math.Round(float64(c.A) * cov))
			blendPixel(img, px, py, c)
		}
	}
}

func drawArrowUp(img *image.RGBA, cx, cy, size float64, col color.NRGBA) {
	b := img.Bounds()
	ras := vector.NewRasterizer(b.Dx(), b.Dy())
	half := float32(size * 0.55)
	top := float32(cy - size*0.48)
	bot := float32(cy + size*0.44)
	mid := float32(cx)
	ras.MoveTo(mid, top)
	ras.LineTo(mid+half, bot)
	ras.LineTo(mid-half, bot)
	ras.ClosePath()
	ras.Draw(img, b, image.NewUniform(col), image.Point{})
}

func drawArrowDown(img *image.RGBA, cx, cy, size float64, col color.NRGBA) {
	b := img.Bounds()
	ras := vector.NewRasterizer(b.Dx(), b.Dy())
	half := float32(size * 0.55)
	top := float32(cy - size*0.44)
	bot := float32(cy + size*0.48)
	mid := float32(cx)
	ras.MoveTo(mid-half, top)
	ras.LineTo(mid+half, top)
	ras.LineTo(mid, bot)
	ras.ClosePath()
	ras.Draw(img, b, image.NewUniform(col), image.Point{})
}

func drawTextLeft(img *image.RGBA, fc font.Face, text string, x, baseline int, col color.NRGBA) {
	d := &font.Drawer{
		Dst:  img,
		Src:  image.NewUniform(col),
		Face: fc,
		Dot:  fixed.P(x, baseline),
	}
	d.DrawString(text)
}

func drawTextAligned(img *image.RGBA, fc font.Face, text string, minLeft, rightEdge, baseline int, col color.NRGBA, shadow bool, shadowCol color.NRGBA) {
	adv := font.MeasureString(fc, text).Round()
	x := rightEdge - adv
	if x < minLeft {
		x = minLeft
	}
	if shadow {
		drawTextLeft(img, fc, text, x, baseline+1, shadowCol)
	}
	drawTextLeft(img, fc, text, x, baseline, col)
}

func lerpNRGBA(a, b color.NRGBA, t float64) color.NRGBA {
	t = clamp01(t)
	lerp := func(x, y uint8) uint8 {
		return uint8(math.Round(float64(x)*(1-t) + float64(y)*t))
	}
	return color.NRGBA{
		R: lerp(a.R, b.R),
		G: lerp(a.G, b.G),
		B: lerp(a.B, b.B),
		A: lerp(a.A, b.A),
	}
}

func blendPixel(img *image.RGBA, x, y int, src color.NRGBA) {
	if !image.Pt(x, y).In(img.Bounds()) || src.A == 0 {
		return
	}
	off := img.PixOffset(x, y)
	sa := float64(src.A) / 255.0
	sr := float64(src.R) * sa
	sg := float64(src.G) * sa
	sb := float64(src.B) * sa

	inv := 1.0 - sa
	dr := float64(img.Pix[off+0])
	dg := float64(img.Pix[off+1])
	db := float64(img.Pix[off+2])
	da := float64(img.Pix[off+3])

	img.Pix[off+0] = clampByte(sr + dr*inv)
	img.Pix[off+1] = clampByte(sg + dg*inv)
	img.Pix[off+2] = clampByte(sb + db*inv)
	img.Pix[off+3] = clampByte(float64(src.A) + da*inv)
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func clampByte(v float64) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(math.Round(v))
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// rgbaToPremultipliedBGRA 将 image.RGBA (已预乘 Alpha) 复制为 Win32 UpdateLayeredWindow 所需的 BGRA 字节序列。
func rgbaToPremultipliedBGRA(img *image.RGBA, dst []byte) {
	src := img.Pix
	n := len(src)
	if len(dst) < n {
		n = len(dst)
	}
	for i := 0; i+3 < n; i += 4 {
		dst[i+0] = src[i+2] // B
		dst[i+1] = src[i+1] // G
		dst[i+2] = src[i+0] // R
		dst[i+3] = src[i+3] // A
	}
}

// unused draw import guard for vector.Draw compatibility
var _ = draw.Over
