package desktophost

import (
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/color"
	"testing"
)

func TestDrawPlatformVectorGlyphOfficialBrands(t *testing.T) {
	platforms := []string{"codex", "antigravity", "workbuddy", "trae", "qoder", "kiro", "cursor"}
	hashes := make(map[string]string, len(platforms))
	ink := color.NRGBA{R: 37, G: 99, B: 235, A: 255}

	for _, p := range platforms {
		brand, ok := getPlatformBrandSVG(p)
		if !ok {
			t.Fatalf("missing official brand SVG for platform %q", p)
		}
		if len(brand.layers) == 0 || len(brand.layers[0].edges) == 0 {
			t.Fatalf("empty flattened SVG edges for platform %q", p)
		}

		img := image.NewRGBA(image.Rect(0, 0, 32, 32))
		drawPlatformVectorGlyph(img, p, 16, 16, 7.5, 1.5, ink)

		nonZero := 0
		for i := 3; i < len(img.Pix); i += 4 {
			if img.Pix[i] > 0 {
				nonZero++
			}
		}
		if nonZero < 20 {
			t.Fatalf("expected >=20 rasterized pixels for %q, got %d", p, nonZero)
		}

		sum := sha256.Sum256(img.Pix)
		h := hex.EncodeToString(sum[:])
		if prev, dup := hashes[h]; dup {
			t.Fatalf("platform %q rendered identical pixels to %q", p, prev)
		}
		hashes[h] = p
	}
}
