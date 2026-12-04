package doc

import (
	"archive/zip"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestPDFCPUFullRoundtripAndOfficeScrub(t *testing.T) {
	dir := t.TempDir()
	img1 := filepath.Join(dir, "p1.png")
	img2 := filepath.Join(dir, "p2.png")
	writeSolidPNG(t, img1, color.RGBA{R: 37, G: 99, B: 235, A: 255})
	writeSolidPNG(t, img2, color.RGBA{R: 16, G: 185, B: 129, A: 255})

	rt := NewRuntime(nil, nil)
	ctx := context.Background()

	// 1. 图片合成 2 页 PDF
	pdfPath := filepath.Join(dir, "built.pdf")
	made, err := rt.ImagesToPDF(ctx, []string{img1, img2}, pdfPath)
	if err != nil {
		t.Fatalf("ImagesToPDF failed: %v", err)
	}
	if made.PageCount != 2 {
		t.Fatalf("expected 2 pages, got %d", made.PageCount)
	}

	// 2. 探测页数
	insp, err := rt.InspectPDF(ctx, pdfPath)
	if err != nil || insp.PageCount != 2 || insp.Encrypted {
		t.Fatalf("unexpected inspect: %+v err=%v", insp, err)
	}

	// 3. 文字水印 + AES-256 加密 + 解密 + 优化
	wmRes, err := rt.WatermarkPDF(ctx, pdfPath, "", "CONFIDENTIAL", 0.3)
	if err != nil {
		t.Fatalf("WatermarkPDF failed: %v", err)
	}
	encRes, err := rt.EncryptPDF(ctx, wmRes.OutputPath, "", "mote-pass", "mote-owner")
	if err != nil {
		t.Fatalf("EncryptPDF failed: %v", err)
	}
	encInsp, err := rt.InspectPDF(ctx, encRes.OutputPath)
	if err != nil || !encInsp.Encrypted {
		t.Fatalf("expected encrypted PDF inspect, got %+v err=%v", encInsp, err)
	}
	decRes, err := rt.DecryptPDF(ctx, encRes.OutputPath, "", "mote-pass")
	if err != nil || decRes.PageCount != 2 {
		t.Fatalf("DecryptPDF failed: %+v err=%v", decRes, err)
	}

	// 4. Office OOXML 隐私属性透视与剥离
	fakeDocx := filepath.Join(dir, "report.docx")
	createFakeDocx(t, fakeDocx)
	meta, err := InspectOfficeMetadata(fakeDocx)
	if err != nil || meta.Props["creator"] != "SecretAuthor" {
		t.Fatalf("expected SecretAuthor metadata, got %+v err=%v", meta, err)
	}
	scrubbed, err := ScrubOfficeMetadata(fakeDocx)
	if err != nil {
		t.Fatalf("ScrubOfficeMetadata failed: %v", err)
	}
	afterMeta, err := InspectOfficeMetadata(scrubbed)
	if err != nil || afterMeta.Props["creator"] != "" {
		t.Fatalf("expected metadata stripped, got %+v err=%v", afterMeta, err)
	}
}

func writeSolidPNG(t *testing.T, p string, c color.RGBA) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 120, 120))
	for y := 0; y < 120; y++ {
		for x := 0; x < 120; x++ {
			img.Set(x, y, c)
		}
	}
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func createFakeDocx(t *testing.T, p string) {
	t.Helper()
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, _ := zw.Create("docProps/core.xml")
	_, _ = w.Write([]byte(`<?xml version="1.0"?><cp:coreProperties xmlns:cp="urn:cp" xmlns:dc="urn:dc"><dc:creator>SecretAuthor</dc:creator></cp:coreProperties>`))
	w2, _ := zw.Create("word/document.xml")
	_, _ = w2.Write([]byte(`<w:document/>`))
	_ = zw.Close()
	_ = f.Close()
}
