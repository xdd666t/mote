package desktophost

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/font/opentype"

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

type surfaceColors struct {
	top      color.NRGBA
	bottom   color.NRGBA
	border   color.NRGBA
	topSheen color.NRGBA
}

type overlayPalette struct {
	slotHover     surfaceColors
	glassPlate    surfaceColors
	floatingPlate surfaceColors
	divider       color.NRGBA
	textMain      color.NRGBA
	textUnit      color.NRGBA
	textLabel     color.NRGBA
	upAccent      color.NRGBA
	downAccent    color.NRGBA
	ringTrack     color.NRGBA
	ringHealthy   color.NRGBA
	ringWarn      color.NRGBA
	ringCritical  color.NRGBA
	ringUnlimited color.NRGBA
	heatWarn      color.NRGBA
	heatHigh      color.NRGBA
}

// resolveOverlayPalette 采用 Windows 11 Fluent 中性半透明墨色体系：
// 次级文字、分隔线与圆环轨道全部使用中性黑白 Alpha 混合，自动吸收任意暖色/冷色/深色任务栏底色。
func resolveOverlayPalette(light bool) overlayPalette {
	if light {
		return overlayPalette{
			slotHover: surfaceColors{
				top:      color.NRGBA{255, 255, 255, 138},
				bottom:   color.NRGBA{255, 255, 255, 108},
				border:   color.NRGBA{0, 0, 0, 20},
				topSheen: color.NRGBA{255, 255, 255, 185},
			},
			glassPlate: surfaceColors{
				top:      color.NRGBA{255, 255, 255, 88},
				bottom:   color.NRGBA{255, 255, 255, 62},
				border:   color.NRGBA{0, 0, 0, 18},
				topSheen: color.NRGBA{255, 255, 255, 148},
			},
			floatingPlate: surfaceColors{
				top:      color.NRGBA{251, 252, 254, 232},
				bottom:   color.NRGBA{242, 245, 250, 224},
				border:   color.NRGBA{0, 0, 0, 26},
				topSheen: color.NRGBA{255, 255, 255, 215},
			},
			divider:       color.NRGBA{0, 0, 0, 26},
			textMain:      color.NRGBA{18, 20, 24, 242},
			textUnit:      color.NRGBA{18, 20, 24, 150},
			textLabel:     color.NRGBA{18, 20, 24, 148},
			upAccent:      color.NRGBA{79, 98, 216, 230},
			downAccent:    color.NRGBA{13, 138, 104, 234},
			ringTrack:     color.NRGBA{0, 0, 0, 28},
			ringHealthy:   color.NRGBA{13, 148, 106, 238},
			ringWarn:      color.NRGBA{202, 122, 0, 242},
			ringCritical:  color.NRGBA{202, 46, 32, 244},
			ringUnlimited: color.NRGBA{0, 103, 192, 238},
			heatWarn:      color.NRGBA{190, 108, 0, 242},
			heatHigh:      color.NRGBA{196, 43, 28, 245},
		}
	}
	return overlayPalette{
		slotHover: surfaceColors{
			top:      color.NRGBA{255, 255, 255, 34},
			bottom:   color.NRGBA{255, 255, 255, 22},
			border:   color.NRGBA{255, 255, 255, 34},
			topSheen: color.NRGBA{255, 255, 255, 58},
		},
		glassPlate: surfaceColors{
			top:      color.NRGBA{255, 255, 255, 22},
			bottom:   color.NRGBA{255, 255, 255, 13},
			border:   color.NRGBA{255, 255, 255, 26},
			topSheen: color.NRGBA{255, 255, 255, 44},
		},
		floatingPlate: surfaceColors{
			top:      color.NRGBA{32, 36, 44, 228},
			bottom:   color.NRGBA{24, 27, 34, 222},
			border:   color.NRGBA{255, 255, 255, 34},
			topSheen: color.NRGBA{255, 255, 255, 52},
		},
		divider:       color.NRGBA{255, 255, 255, 32},
		textMain:      color.NRGBA{255, 255, 255, 244},
		textUnit:      color.NRGBA{255, 255, 255, 156},
		textLabel:     color.NRGBA{255, 255, 255, 154},
		upAccent:      color.NRGBA{142, 154, 255, 238},
		downAccent:    color.NRGBA{52, 211, 153, 238},
		ringTrack:     color.NRGBA{255, 255, 255, 38},
		ringHealthy:   color.NRGBA{52, 211, 153, 242},
		ringWarn:      color.NRGBA{251, 191, 36, 244},
		ringCritical:  color.NRGBA{255, 123, 114, 246},
		ringUnlimited: color.NRGBA{96, 205, 255, 242},
		heatWarn:      color.NRGBA{252, 211, 77, 244},
		heatHigh:      color.NRGBA{255, 123, 114, 246},
	}
}

func parseHexColorNRGBA(hex string, alpha uint8) (color.NRGBA, bool) {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(s) != 6 {
		return color.NRGBA{}, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return color.NRGBA{}, false
	}
	return color.NRGBA{
		R: uint8((v >> 16) & 0xFF),
		G: uint8((v >> 8) & 0xFF),
		B: uint8(v & 0xFF),
		A: alpha,
	}, true
}

func platformBrandDotColorForQuota(q contract.TaskbarAIPlatformQuota, light bool) color.NRGBA {
	if light {
		if c, ok := parseHexColorNRGBA(q.BrandColorLight, 240); ok {
			return c
		}
	} else {
		if c, ok := parseHexColorNRGBA(q.BrandColorDark, 245); ok {
			return c
		}
	}
	return platformBrandDotColor(q.Platform, light)
}

func platformBrandDotColor(platform string, light bool) color.NRGBA {
	if light {
		switch platform {
		case "codex":
			return color.NRGBA{16, 148, 112, 240}
		case "antigravity":
			return color.NRGBA{79, 98, 224, 240}
		case "workbuddy":
			return color.NRGBA{217, 119, 6, 240}
		case "cursor":
			return color.NRGBA{8, 145, 178, 240}
		case "trae":
			return color.NRGBA{219, 39, 119, 240}
		case "qoder":
			return color.NRGBA{124, 58, 237, 240}
		case "kiro":
			return color.NRGBA{147, 51, 234, 240}
		default:
			return color.NRGBA{0, 103, 192, 235}
		}
	}
	switch platform {
	case "codex":
		return color.NRGBA{52, 211, 153, 245}
	case "antigravity":
		return color.NRGBA{129, 140, 248, 245}
	case "workbuddy":
		return color.NRGBA{251, 191, 36, 245}
	case "cursor":
		return color.NRGBA{56, 189, 248, 245}
	case "trae":
		return color.NRGBA{244, 114, 182, 245}
	case "qoder":
		return color.NRGBA{167, 139, 250, 245}
	case "kiro":
		return color.NRGBA{192, 132, 252, 245}
	default:
		return color.NRGBA{96, 205, 255, 240}
	}
}

// RenderTaskbarOverlayRGBA 兼容渲染入口（默认无 AI 快照、静息态）。
func RenderTaskbarOverlayRGBA(
	w, h, dpi int,
	cfg contract.TaskbarMonitorConfig,
	sample contract.SystemMetricsSample,
	systemLightTheme bool,
) *image.RGBA {
	plan := ComputeOverlayLayoutPlan(cfg, contract.TaskbarAIQuotaSnapshot{}, 0, dpi, h)
	plan.Width = w
	plan.Height = h
	return RenderTaskbarOverlayComposite(plan, dpi, cfg, sample, systemLightTheme, false, -1)
}

// RenderTaskbarOverlayComposite 按动态多模块布局、悬停分区与实时 AI 额度渲染预乘 Alpha 位图。
// 兼容旧调用签名：hoverAISlot >= 0 时自动构造对应 AI 分区高亮。
func RenderTaskbarOverlayComposite(
	plan OverlayLayoutPlan,
	dpi int,
	cfg contract.TaskbarMonitorConfig,
	sample contract.SystemMetricsSample,
	systemLightTheme bool,
	hovered bool,
	hoverAISlot int,
) *image.RGBA {
	zone := OverlayHitZone{AISlot: -1}
	if hovered && hoverAISlot >= 0 && hoverAISlot < len(plan.AISlots) {
		slot := plan.AISlots[hoverAISlot]
		zone = OverlayHitZone{Kind: "ai", AISlot: hoverAISlot, Left: slot.Left, Right: slot.Right}
	}
	return RenderTaskbarOverlayWithZone(plan, dpi, cfg, sample, systemLightTheme, hovered, zone)
}

// RenderTaskbarOverlayWithZone 按三区独立悬停态（网速 / CPU&RAM / AI 槽）渲染任务栏预乘 Alpha 位图。
func RenderTaskbarOverlayWithZone(
	plan OverlayLayoutPlan,
	dpi int,
	cfg contract.TaskbarMonitorConfig,
	sample contract.SystemMetricsSample,
	systemLightTheme bool,
	hovered bool,
	hoverZone OverlayHitZone,
) *image.RGBA {
	w, h := plan.Width, plan.Height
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
	hasZoneHover := hovered && hoverZone.Kind != "" && hoverZone.Right > hoverZone.Left

	// 1. 整体背景材质（移到边角/间隙不触发整条高亮，仅各交互分区独立高亮）
	surface := cfg.EffectiveSurface()
	if cfg.Dock == "floating" {
		radius := clampRadius(px(8.0), h)
		drawFluentPlate(img, 0.5, 0.5, float64(w)-1.0, float64(h)-1.0, radius, pal.floatingPlate)
	} else if surface == "glass" {
		radius := clampRadius(px(6.0), h)
		drawFluentPlate(img, 0.5, 0.5, float64(w)-1.0, float64(h)-1.0, radius, pal.glassPlate)
	} else if !cfg.ClickThrough {
		// 视觉不可见的 1/255 命中底板，保证透明融合态下整条稳定响应悬停/点击/滚轮
		radius := clampRadius(px(5.0), h)
		drawRoundedRectFill(img, 0.5, 0.5, float64(w)-1.0, float64(h)-1.0, radius, color.NRGBA{0, 0, 0, 1})
	}

	// 若鼠标停留在网速 / CPU&RAM / AI 任意独立分区上，仅在该分区绘制 Fluent 柔和底板，传达“单击可展开专属浮窗”
	if hasZoneHover {
		padX := px(3.5)
		padY := px(2.0)
		sx := math.Max(1.0, float64(hoverZone.Left)-padX)
		sr := math.Min(float64(w)-1.0, float64(hoverZone.Right)+padX)
		if sr > sx+4 {
			drawFluentPlate(img, sx, padY, sr-sx, float64(h)-padY*2, clampRadius(px(5.0), h), pal.slotHover)
		}
	}

	speedValFace := sharedOverlayFonts.face(true, 8.4, dpi)
	speedUnitFace := sharedOverlayFonts.face(false, 7.0, dpi)
	labelFace := sharedOverlayFonts.face(false, 7.0, dpi)
	pctFace := sharedOverlayFonts.face(true, 8.2, dpi)
	aiSubFace := sharedOverlayFonts.face(false, 6.9, dpi)
	microTagFace := sharedOverlayFonts.face(true, 6.1, dpi)

	row1Center := float64(h) * 0.335
	row2Center := float64(h) * 0.675
	topSpeedBase := baselineForCenter(speedValFace, row1Center)
	botSpeedBase := baselineForCenter(speedValFace, row2Center)
	topLabelBase := baselineForCenter(labelFace, row1Center)
	botLabelBase := baselineForCenter(labelFace, row2Center)
	topPctBase := baselineForCenter(pctFace, row1Center)
	botPctBase := baselineForCenter(pctFace, row2Center)
	botAISubBase := baselineForCenter(aiSubFace, row2Center)
	botMicroTagBase := baselineForCenter(microTagFace, row2Center)

	// 2. 实时网速模块
	if plan.ShowNet {
		upVal, upUnit := FormatCompactSpeedParts(sample.UploadBps, cfg.Unit)
		downVal, downUnit := FormatCompactSpeedParts(sample.DownloadBps, cfg.Unit)
		arrowX := math.Floor(float64(plan.NetLeft)+px(4.5)) + 0.5
		valMinLeft := plan.NetLeft + int(math.Round(px(10.0)))
		valRight := plan.NetLeft + int(math.Round(px(35.0)))
		unitLeft := plan.NetLeft + int(math.Round(px(37.5)))
		arrowH := px(6.8)

		drawSlenderArrowUp(img, arrowX, row1Center, arrowH, scale, pal.upAccent)
		drawSlenderArrowDown(img, arrowX, row2Center, arrowH, scale, pal.downAccent)
		drawTextRight(img, speedValFace, upVal, valMinLeft, valRight, topSpeedBase, pal.textMain)
		drawTextLeft(img, speedUnitFace, upUnit, unitLeft, topSpeedBase, pal.textUnit)
		drawTextRight(img, speedValFace, downVal, valMinLeft, valRight, botSpeedBase, pal.textMain)
		drawTextLeft(img, speedUnitFace, downUnit, unitLeft, botSpeedBase, pal.textUnit)
	}

	// 3. CPU & RAM 极简无进度条模块（立省 ~50 DIP）
	if plan.ShowCpuRam {
		if plan.CpuDivX > 0 {
			drawVerticalDivider(img, plan.CpuDivX, h, scale, pal.divider)
		}
		cpuPct := clampPercent(sample.CPUPercent)
		memPct := clampPercent(sample.MemPercent)
		cpuCol := resolveHeatInk(cpuPct, pal)
		memCol := resolveHeatInk(memPct, pal)

		drawTextLeft(img, labelFace, "CPU", plan.CpuLeft, topLabelBase, pal.textLabel)
		drawTextRight(img, pctFace, fmt.Sprintf("%d%%", int(math.Round(cpuPct))), plan.CpuLeft+int(math.Round(px(21))), plan.CpuRight, topPctBase, cpuCol)
		drawTextLeft(img, labelFace, "RAM", plan.CpuLeft, botLabelBase, pal.textLabel)
		drawTextRight(img, pctFace, fmt.Sprintf("%d%%", int(math.Round(memPct))), plan.CpuLeft+int(math.Round(px(21))), plan.CpuRight, botPctBase, memCol)
	}

	// 4. AI 额度微圆环仪表模块（专属平台几何徽标 + 与 CPU/RAM 严格对称的 5h/7d 双行排版）
	for _, slot := range plan.AISlots {
		if slot.DivX > 0 {
			drawVerticalDivider(img, slot.DivX, h, scale, pal.divider)
		}
		q := slot.Quota
		brandCol := platformBrandDotColorForQuota(q, isLight)
		ringCol := resolveQuotaRingColor(q, pal)
		glyphKey := q.GlyphKind
		if glyphKey == "" {
			glyphKey = q.Platform
		}

		textLeft := slot.Left
		if !plan.CompactAI {
			ringCx := float64(slot.Left) + px(10.2)
			ringCy := float64(h) * 0.50
			ringR := px(8.8)
			ringStroke := math.Max(1.6, px(1.85))
			drawMiniQuotaRing(img, ringCx, ringCy, ringR, ringStroke, q.PrimaryPct, q.Unlimited, ringCol, pal.ringTrack)
			drawPlatformVectorGlyph(img, glyphKey, ringCx, ringCy, px(4.3), scale, brandCol)
			textLeft = slot.Left + int(math.Round(px(23.5)))
		} else {
			// 紧凑模式上下对称栈叠：上行绘平台极简几何标识，下行正下方居中放 2 字母平台短码（与左侧 ↑/↓ 双行严丝合缝）
			glyphCx := float64(slot.Left) + px(6.8)
			drawPlatformVectorGlyph(img, glyphKey, glyphCx, row1Center, px(3.85), scale, brandCol)
			tagCol := brandCol
			tagCol.A = clampByte(float64(brandCol.A) * 0.85)
			drawTextCentered(img, microTagFace, platformMicroCodeForQuota(q), glyphCx, botMicroTagBase, tagCol)
			textLeft = slot.Left + int(math.Round(px(17.5)))
		}

		rightEdge := slot.Right
		valMinLeft := textLeft + int(math.Round(px(15.0)))

		// 上行：5h / PT / TR / QD / KR / CR（左，与 CPU 同字号）+ 主数值（右对齐，与 22% 同字号）
		pLabel := sanitizeOverlayText(q.PrimaryLabel)
		if pLabel == "" {
			pLabel = sanitizeOverlayText(q.ShortName)
		}
		pText := sanitizeOverlayText(q.PrimaryText)
		if pText == "" {
			pText = "--"
		}
		drawTextLeft(img, labelFace, pLabel, textLeft, topLabelBase, pal.textLabel)
		pValCol := resolveQuotaValueInk(q.PrimaryPct, q.Unlimited, q.HasAlert, pal)
		drawTextRight(img, pctFace, pText, valMinLeft, rightEdge, topPctBase, pValCol)

		// 下行：7d / 24h / RST / EXP（左，与 RAM 同字号）+ 次数值（右对齐，严格对称）
		sLabel := sanitizeOverlayText(q.SecondaryLabel)
		sText := sanitizeOverlayText(q.SecondaryText)
		if sText == "" {
			sText = sanitizeOverlayText(q.AccountLabel)
		}
		if sText == "" {
			sText = sanitizeOverlayText(q.PlanBadge)
		}
		if sLabel != "" {
			drawTextLeft(img, labelFace, sLabel, textLeft, botLabelBase, pal.textLabel)
			sValCol := pal.textUnit
			sFace := aiSubFace
			if q.SecondaryPct >= 0 {
				sFace = pctFace
				sValCol = resolveQuotaValueInk(q.SecondaryPct, false, q.SecondaryPct < 20, pal)
			}
			drawTextRight(img, sFace, truncateTextToWidth(sFace, sText, rightEdge-valMinLeft+4), valMinLeft, rightEdge, botPctBase, sValCol)
		} else if sText != "" {
			sub := truncateTextToWidth(aiSubFace, sText, rightEdge-textLeft)
			drawTextRight(img, aiSubFace, sub, textLeft, rightEdge, botAISubBase, pal.textUnit)
		}
	}

	return img
}

func resolveQuotaValueInk(pct int, unlimited bool, alert bool, pal overlayPalette) color.NRGBA {
	if unlimited {
		return pal.textMain
	}
	if alert || (pct >= 0 && pct < 20) {
		return pal.ringCritical
	}
	if pct >= 0 && pct < 45 {
		return pal.heatWarn
	}
	return pal.textMain
}

func resolveHeatInk(pct float64, pal overlayPalette) color.NRGBA {
	if pct >= 88 {
		return pal.heatHigh
	}
	if pct >= 70 {
		return pal.heatWarn
	}
	return pal.textMain
}

func resolveQuotaRingColor(q contract.TaskbarAIPlatformQuota, pal overlayPalette) color.NRGBA {
	if q.Unlimited {
		return pal.ringUnlimited
	}
	if q.PrimaryPct < 0 {
		return pal.ringUnlimited
	}
	if q.PrimaryPct < 20 || q.HasAlert {
		return pal.ringCritical
	}
	if q.PrimaryPct < 45 {
		return pal.ringWarn
	}
	return pal.ringHealthy
}
