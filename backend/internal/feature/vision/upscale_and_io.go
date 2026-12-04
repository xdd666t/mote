package vision

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"mote/backend/internal/core/jobs"
	"mote/backend/internal/core/persistence"
	"mote/backend/internal/core/process"
)

type BatchUpscaleRequest struct {
	InputPaths   []string `json:"inputPaths"`
	OutputDir    string   `json:"outputDir,omitempty"`
	Scale        int      `json:"scale"`        // 2 | 4
	ModelName    string   `json:"modelName"`    // e.g. realesrgan-x4plus
	TileSize     int      `json:"tileSize"`     // 0 = auto, or 128/256/512
	OutputFormat string   `json:"outputFormat"` // "png" | "jpg" | "webp"
}

type SaveBlobRequest struct {
	DataBase64 string `json:"dataBase64"`
	FileName   string `json:"fileName"`
	OutputDir  string `json:"outputDir,omitempty"`
	SourcePath string `json:"sourcePath,omitempty"`
}

type SaveBlobResult struct {
	Path      string `json:"path"`
	FileName  string `json:"fileName"`
	SizeBytes int64  `json:"sizeBytes"`
}

var upscalePctRe = regexp.MustCompile(`(\d{1,3}(?:\.\d+)?)\s*%`)

func discoverUpscaleModels(binPath string) []string {
	defaults := []string{
		"realesrgan-x4plus",
		"realesrgan-x4plus-anime",
		"realesr-animevideov3",
		"ultrasharp",
		"remacri",
	}
	modelsDir := filepath.Join(filepath.Dir(binPath), "models")
	entries, err := os.ReadDir(modelsDir)
	if err != nil {
		return defaults
	}
	found := make(map[string]struct{})
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasSuffix(strings.ToLower(name), ".param") {
			found[strings.TrimSuffix(name, filepath.Ext(name))] = struct{}{}
		}
	}
	if len(found) == 0 {
		return defaults
	}
	list := make([]string, 0, len(found))
	for k := range found {
		list = append(list, k)
	}
	sort.Strings(list)
	return list
}

// SubmitAIUpscaleBatch 批量调用 Vulkan GPU upscayl-ncnn 执行 2× / 4× 超分。
func (r *Runtime) SubmitAIUpscaleBatch(req BatchUpscaleRequest) (jobs.JobRecord, error) {
	binPath, ok := r.lookup("upscayl-ncnn")
	if !ok {
		return jobs.JobRecord{}, fmt.Errorf("尚未安装 Real-ESRGAN / Upscayl NCNN 引擎，请先前往引擎中心一键拉取")
	}
	if len(req.InputPaths) == 0 {
		return jobs.JobRecord{}, fmt.Errorf("请至少选择一张待超分图片")
	}
	cleanInputs := make([]string, 0, len(req.InputPaths))
	for _, raw := range req.InputPaths {
		p := filepath.Clean(strings.TrimSpace(raw))
		if p == "" {
			continue
		}
		if _, err := os.Stat(p); err != nil {
			return jobs.JobRecord{}, fmt.Errorf("输入图片不存在: %s", p)
		}
		cleanInputs = append(cleanInputs, p)
	}
	if len(cleanInputs) == 0 {
		return jobs.JobRecord{}, fmt.Errorf("未提供有效图片路径")
	}

	scale := req.Scale
	if scale != 2 && scale != 4 {
		scale = 4
	}
	model := strings.TrimSpace(req.ModelName)
	if model == "" {
		model = "realesrgan-x4plus"
	}
	outFmt := strings.ToLower(strings.TrimSpace(req.OutputFormat))
	if outFmt != "png" && outFmt != "jpg" && outFmt != "webp" {
		outFmt = "png"
	}
	outDir := strings.TrimSpace(req.OutputDir)
	if outDir != "" {
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return jobs.JobRecord{}, fmt.Errorf("创建输出目录失败: %w", err)
		}
	}

	title := fmt.Sprintf("AI %d× 超分 · %s", scale, filepath.Base(cleanInputs[0]))
	if len(cleanInputs) > 1 {
		title = fmt.Sprintf("批量 AI %d× 超分 · %d 张", scale, len(cleanInputs))
	}

	jobRec := r.jobManager.Submit("vision.upscaleBatch", title, func(ctx context.Context, report jobs.Reporter) (string, error) {
		modelsDir := filepath.Join(filepath.Dir(binPath), "models")
		hasModelsDir := false
		if info, err := os.Stat(modelsDir); err == nil && info.IsDir() {
			hasModelsDir = true
		}

		total := len(cleanInputs)
		outputs := make([]string, 0, total)
		for idx, inPath := range cleanInputs {
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			targetDir := outDir
			if targetDir == "" {
				targetDir = filepath.Dir(inPath)
			}
			base := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
			outPath := filepath.Join(targetDir, fmt.Sprintf("%s_upscale_%dx.%s", base, scale, outFmt))

			basePct := float64(idx) / float64(total) * 100.0
			report(int(basePct)+2, fmt.Sprintf("GPU 超分 (%d/%d) · %s", idx+1, total, filepath.Base(inPath)), model)

			args := []string{
				"-i", inPath,
				"-o", outPath,
				"-s", strconv.Itoa(scale),
				"-n", model,
				"-f", outFmt,
			}
			if req.TileSize >= 32 {
				args = append(args, "-t", strconv.Itoa(req.TileSize))
			}
			if hasModelsDir {
				args = append(args, "-m", modelsDir)
			}

			out, err := process.RunOneShot(ctx, process.StartOptions{
				Name:       "upscayl-ncnn",
				Executable: binPath,
				Args:       args,
				WorkDir:    filepath.Dir(binPath),
				OnLine: func(line string) {
					if m := upscalePctRe.FindStringSubmatch(line); len(m) >= 2 {
						if p, parseErr := strconv.ParseFloat(m[1], 64); parseErr == nil {
							overall := int(basePct + (p/100.0)*(100.0/float64(total)))
							if overall > 99 {
								overall = 99
							}
							report(overall, fmt.Sprintf("GPU 逐块渲染 (%d/%d)", idx+1, total), strings.TrimSpace(line))
						}
					}
				},
			})
			if err != nil {
				return "", fmt.Errorf("AI 超分失败 (%s): %w (%s)", filepath.Base(inPath), err, strings.TrimSpace(out))
			}
			outputs = append(outputs, outPath)
		}
		if len(outputs) == 1 {
			return outputs[0], nil
		}
		return outputs[0], nil
	})
	return jobRec, nil
}

// SaveBlob 将前端 Canvas / WebGL2 / Konva / ZIP 产物原子落盘，便于资源管理器定位与跨工坊接力。
func (r *Runtime) SaveBlob(req SaveBlobRequest) (SaveBlobResult, error) {
	raw := strings.TrimSpace(req.DataBase64)
	if raw == "" {
		return SaveBlobResult{}, fmt.Errorf("写入内容为空")
	}
	if comma := strings.Index(raw, ","); comma >= 0 && strings.HasPrefix(raw[:comma], "data:") {
		raw = raw[comma+1:]
	}
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return SaveBlobResult{}, fmt.Errorf("Base64 解码失败: %w", err)
	}
	if len(data) > 200*1024*1024 {
		return SaveBlobResult{}, fmt.Errorf("单文件大小超过 200 MB 上限")
	}

	safeName := sanitizeFileName(req.FileName)
	targetDir := strings.TrimSpace(req.OutputDir)
	if targetDir == "" && strings.TrimSpace(req.SourcePath) != "" {
		srcDir := filepath.Dir(filepath.Clean(strings.TrimSpace(req.SourcePath)))
		if info, statErr := os.Stat(srcDir); statErr == nil && info.IsDir() {
			targetDir = srcDir
		}
	}
	if targetDir == "" {
		targetDir = filepath.Join(os.TempDir(), "mote-vision-exports")
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return SaveBlobResult{}, fmt.Errorf("创建导出目录失败: %w", err)
	}

	outPath := deduplicatePath(filepath.Join(targetDir, safeName))
	if err := persistence.AtomicWriteFile(outPath, data, 0o644); err != nil {
		return SaveBlobResult{}, err
	}
	return SaveBlobResult{
		Path:      outPath,
		FileName:  filepath.Base(outPath),
		SizeBytes: int64(len(data)),
	}, nil
}

func sanitizeFileName(name string) string {
	base := filepath.Base(strings.TrimSpace(name))
	base = strings.NewReplacer(":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_").Replace(base)
	if base == "" || base == "." || base == ".." {
		return "mote_export.png"
	}
	return base
}

func deduplicatePath(candidate string) string {
	if _, err := os.Stat(candidate); os.IsNotExist(err) {
		return candidate
	}
	ext := filepath.Ext(candidate)
	stem := strings.TrimSuffix(candidate, ext)
	for i := 1; i <= 999; i++ {
		next := fmt.Sprintf("%s_%d%s", stem, i, ext)
		if _, err := os.Stat(next); os.IsNotExist(err) {
			return next
		}
	}
	return candidate
}
