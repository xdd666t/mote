package doc

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"mote/backend/internal/core/persistence"
	"mote/backend/internal/core/process"
)

type OfficeMetadataResult struct {
	Path      string            `json:"path"`
	FileName  string            `json:"fileName"`
	Format    string            `json:"format"`
	Props     map[string]string `json:"props"`
	HasHidden bool              `json:"hasHidden"`
}

type OCRResult struct {
	InputPath  string     `json:"inputPath"`
	Engine     string     `json:"engine"`
	PlainText  string     `json:"plainText"`
	Markdown   string     `json:"markdown"`
	Blocks     []OCRBlock `json:"blocks"`
	ElapsedMs  int64      `json:"elapsedMs"`
}

type OCRBlock struct {
	Text  string        `json:"text"`
	Score float64       `json:"score"`
	Box   [4][2]float64 `json:"box,omitempty"`
}

type ConvertDocRequest struct {
	InputPath    string `json:"inputPath"`
	OutputPath   string `json:"outputPath"`
	TargetFormat string `json:"targetFormat"` // "pdf" | "docx" | "html" | "markdown" | "epub"
	EngineHint   string `json:"engineHint"`   // "auto" | "pandoc" | "typst" | "libreoffice"
}

type ConvertDocResult struct {
	InputPath  string `json:"inputPath"`
	OutputPath string `json:"outputPath"`
	EngineUsed string `json:"engineUsed"`
	AfterBytes int64  `json:"afterBytes"`
}

// InspectOfficeMetadata 纯 Go 零依赖解析 OOXML (.docx/.xlsx/.pptx) 的 docProps/core.xml 隐私属性。
func InspectOfficeMetadata(filePath string) (OfficeMetadataResult, error) {
	clean := filepath.Clean(strings.TrimSpace(filePath))
	zr, err := zip.OpenReader(clean)
	if err != nil {
		return OfficeMetadataResult{}, fmt.Errorf("无法作为 Office OOXML 文件打开 (%s): %w", filepath.Base(clean), err)
	}
	defer zr.Close()

	props := make(map[string]string)
	for _, f := range zr.File {
		low := strings.ToLower(f.Name)
		if low == "docprops/core.xml" || low == "docprops/app.xml" {
			rc, openErr := f.Open()
			if openErr != nil {
				continue
			}
			raw, _ := io.ReadAll(io.LimitReader(rc, 512*1024))
			_ = rc.Close()
			extractXMLFlatTags(raw, props)
		}
	}

	return OfficeMetadataResult{
		Path:      clean,
		FileName:  filepath.Base(clean),
		Format:    strings.ToUpper(strings.TrimPrefix(filepath.Ext(clean), ".")),
		Props:     props,
		HasHidden: len(props) > 0,
	}, nil
}

// ScrubOfficeMetadata 纯 Go 零损坏剥离 .docx/.xlsx/.pptx 中的作者、公司、最后修改人与编辑统计信息。
func ScrubOfficeMetadata(filePath string) (string, error) {
	clean := filepath.Clean(strings.TrimSpace(filePath))
	zr, err := zip.OpenReader(clean)
	if err != nil {
		return "", fmt.Errorf("打开 Office 文件失败: %w", err)
	}
	defer zr.Close()

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	cleanCoreXML := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/"></cp:coreProperties>`
	cleanAppXML := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties"></Properties>`

	for _, f := range zr.File {
		low := strings.ToLower(f.Name)
		hdr := f.FileHeader
		w, createErr := zw.CreateHeader(&hdr)
		if createErr != nil {
			_ = zw.Close()
			return "", createErr
		}
		if low == "docprops/core.xml" {
			_, _ = w.Write([]byte(cleanCoreXML))
			continue
		}
		if low == "docprops/app.xml" {
			_, _ = w.Write([]byte(cleanAppXML))
			continue
		}
		rc, openErr := f.Open()
		if openErr != nil {
			_ = zw.Close()
			return "", openErr
		}
		_, copyErr := io.Copy(w, rc)
		_ = rc.Close()
		if copyErr != nil {
			_ = zw.Close()
			return "", copyErr
		}
	}
	if err = zw.Close(); err != nil {
		return "", err
	}

	ext := filepath.Ext(clean)
	outPath := strings.TrimSuffix(clean, ext) + "_scrubbed" + ext
	if err = persistence.AtomicWriteFile(outPath, buf.Bytes(), 0o644); err != nil {
		return "", err
	}
	return outPath, nil
}

func extractXMLFlatTags(raw []byte, dst map[string]string) {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	var currentTag string
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			currentTag = t.Name.Local
		case xml.CharData:
			if currentTag != "" {
				val := strings.TrimSpace(string(t))
				if val != "" {
					dst[currentTag] = val
				}
			}
		case xml.EndElement:
			currentTag = ""
		}
	}
}

// RunOfflineOCR 调用 PaddleOCR-json.exe 执行 100% 离线高精度中英日韩 OCR 识别。
func (r *Runtime) RunOfflineOCR(ctx context.Context, imagePath string) (OCRResult, error) {
	binPath, ok := r.lookup("paddleocr-json")
	if !ok {
		return OCRResult{}, fmt.Errorf("尚未安装 PaddleOCR-json 引擎，请先前往引擎中心一键拉取")
	}
	clean := filepath.Clean(strings.TrimSpace(imagePath))
	if _, err := os.Stat(clean); err != nil {
		return OCRResult{}, fmt.Errorf("待识别图片不存在: %s", clean)
	}

	t0 := time.Now()
	out, err := process.RunOneShot(ctx, process.StartOptions{
		Name:       "PaddleOCR-json",
		Executable: binPath,
		Args:       []string{fmt.Sprintf("-image_path=%s", clean)},
		WorkDir:    filepath.Dir(binPath),
	})
	if err != nil && strings.TrimSpace(out) == "" {
		return OCRResult{}, fmt.Errorf("离线 OCR 执行失败: %w", err)
	}

	blocks := parsePaddleOCRJSONOutput(out)
	lines := make([]string, 0, len(blocks))
	for _, b := range blocks {
		lines = append(lines, b.Text)
	}
	plain := strings.Join(lines, "\n")
	return OCRResult{
		InputPath: clean,
		Engine:    "PaddleOCR-json",
		PlainText: plain,
		Markdown:  strings.Join(lines, "\n\n"),
		Blocks:    blocks,
		ElapsedMs: time.Since(t0).Milliseconds(),
	}, nil
}

func parsePaddleOCRJSONOutput(raw string) []OCRBlock {
	blocks := make([]OCRBlock, 0)
	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "{") {
			continue
		}
		var payload struct {
			Code int `json:"code"`
			Data []struct {
				Text  string        `json:"text"`
				Score float64       `json:"score"`
				Box   [4][2]float64 `json:"box"`
			} `json:"data"`
		}
		if json.Unmarshal([]byte(trimmed), &payload) == nil && len(payload.Data) > 0 {
			for _, d := range payload.Data {
				if t := strings.TrimSpace(d.Text); t != "" {
					blocks = append(blocks, OCRBlock{Text: t, Score: d.Score, Box: d.Box})
				}
			}
			break
		}
	}
	return blocks
}

// ConvertDocument 根据目标格式自动路由至 Typst / 本机 LibreOffice / Pandoc 执行本地无损转换。
func (r *Runtime) ConvertDocument(ctx context.Context, req ConvertDocRequest) (ConvertDocResult, error) {
	inPath := filepath.Clean(strings.TrimSpace(req.InputPath))
	if _, err := os.Stat(inPath); err != nil {
		return ConvertDocResult{}, fmt.Errorf("源文档不存在: %s", inPath)
	}
	targetFmt := strings.ToLower(strings.TrimSpace(req.TargetFormat))
	if targetFmt == "" {
		targetFmt = "pdf"
	}
	outPath := strings.TrimSpace(req.OutputPath)
	if outPath == "" {
		ext := "." + targetFmt
		if targetFmt == "markdown" {
			ext = ".md"
		}
		outPath = strings.TrimSuffix(inPath, filepath.Ext(inPath)) + "_converted" + ext
	}

	inExt := strings.ToLower(filepath.Ext(inPath))
	hint := strings.ToLower(strings.TrimSpace(req.EngineHint))

	// 1. Typst 编译 (.typ -> .pdf)
	if hint == "typst" || (inExt == ".typ" && targetFmt == "pdf") {
		bin, ok := r.lookup("typst")
		if !ok {
			return ConvertDocResult{}, fmt.Errorf("未安装 Typst 引擎，请在引擎中心一键拉取")
		}
		out, err := process.RunOneShot(ctx, process.StartOptions{
			Name:       "typst",
			Executable: bin,
			Args:       []string{"compile", inPath, outPath},
		})
		if err != nil {
			return ConvertDocResult{}, fmt.Errorf("Typst 编译失败: %w (%s)", err, strings.TrimSpace(out))
		}
		return finalizeConvertResult(inPath, outPath, "Typst")
	}

	// 2. Office -> PDF 优先走本机 LibreOffice 100% 排版还原
	isOfficeSrc := inExt == ".docx" || inExt == ".doc" || inExt == ".xlsx" || inExt == ".xls" || inExt == ".pptx" || inExt == ".ppt"
	if hint == "libreoffice" || (isOfficeSrc && targetFmt == "pdf") {
		if bin, ok := r.lookup("libreoffice"); ok {
			outDir := filepath.Dir(outPath)
			out, err := process.RunOneShot(ctx, process.StartOptions{
				Name:       "libreoffice",
				Executable: bin,
				Args:       []string{"--headless", "--convert-to", targetFmt, "--outdir", outDir, inPath},
			})
			if err != nil {
				return ConvertDocResult{}, fmt.Errorf("LibreOffice 转换失败: %w (%s)", err, strings.TrimSpace(out))
			}
			generated := filepath.Join(outDir, strings.TrimSuffix(filepath.Base(inPath), inExt)+"."+targetFmt)
			return finalizeConvertResult(inPath, generated, "LibreOffice")
		}
		if hint == "libreoffice" {
			return ConvertDocResult{}, fmt.Errorf("未探测到本机 LibreOffice，请安装或在引擎中心绑定 soffice 路径")
		}
	}

	// 3. 万能格式互转走 Pandoc
	bin, ok := r.lookup("pandoc")
	if !ok {
		return ConvertDocResult{}, fmt.Errorf("未安装 Pandoc 引擎，请前往引擎中心一键拉取")
	}
	out, err := process.RunOneShot(ctx, process.StartOptions{
		Name:       "pandoc",
		Executable: bin,
		Args:       []string{inPath, "-o", outPath},
	})
	if err != nil {
		return ConvertDocResult{}, fmt.Errorf("Pandoc 转换失败: %w (%s)", err, strings.TrimSpace(out))
	}
	return finalizeConvertResult(inPath, outPath, "Pandoc")
}

func finalizeConvertResult(inPath, outPath, engineUsed string) (ConvertDocResult, error) {
	info, err := os.Stat(outPath)
	if err != nil {
		return ConvertDocResult{}, fmt.Errorf("未生成目标转换文件: %s", outPath)
	}
	return ConvertDocResult{
		InputPath:  inPath,
		OutputPath: outPath,
		EngineUsed: engineUsed,
		AfterBytes: info.Size(),
	}, nil
}
