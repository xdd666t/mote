package sysgeek

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"mote/backend/internal/core/process"
)

type ArchiveEntry struct {
	Path        string `json:"path"`
	SizeBytes   int64  `json:"sizeBytes"`
	PackedBytes int64  `json:"packedBytes"`
	IsDir       bool   `json:"isDir"`
	Modified    string `json:"modified"`
	Encrypted   bool   `json:"encrypted"`
}

type ArchiveListResult struct {
	ArchivePath string         `json:"archivePath"`
	EngineUsed  string         `json:"engineUsed"`
	Entries     []ArchiveEntry `json:"entries"`
	TotalSize   int64          `json:"totalSize"`
	ElapsedMs   int64          `json:"elapsedMs"`
}

type ArchiveExtractRequest struct {
	ArchivePath string `json:"archivePath"`
	OutputDir   string `json:"outputDir,omitempty"`
	Password    string `json:"password,omitempty"`
}

type ArchiveCreateRequest struct {
	InputPaths []string `json:"inputPaths"`
	OutputPath string   `json:"outputPath,omitempty"`
	Format     string   `json:"format"` // "7z" | "zip" | "tar"
	Password   string   `json:"password,omitempty"`
	Level      int      `json:"level"` // 0..9
}

type ArchiveActionResult struct {
	OutputPath string `json:"outputPath"`
	EngineUsed string `json:"engineUsed"`
	SizeBytes  int64  `json:"sizeBytes"`
	Detail     string `json:"detail"`
}

// ListArchive 优先调用 7zz l -slt 浏览任意格式归档（7z/zip/rar/tar/iso/gz）；未装 7zz 时对 .zip 回退标准库。
func (r *Runtime) ListArchive(ctx context.Context, archivePath, password string) (ArchiveListResult, error) {
	t0 := time.Now()
	clean := filepath.Clean(strings.TrimSpace(archivePath))
	if _, err := os.Stat(clean); err != nil {
		return ArchiveListResult{}, fmt.Errorf("压缩包不存在: %s", clean)
	}

	if bin, ok := r.lookupBinary("7zz"); ok {
		args := []string{"l", "-slt", "-ba"}
		if password != "" {
			args = append(args, "-p"+password)
		} else {
			args = append(args, "-p-")
		}
		args = append(args, clean)
		out, err := process.RunOneShot(ctx, process.StartOptions{
			Name:       "7zz-list",
			Executable: bin,
			Args:       args,
		})
		if err != nil && strings.TrimSpace(out) == "" {
			return ArchiveListResult{}, fmt.Errorf("7zz 读取压缩包失败: %w", err)
		}
		entries, total := parse7zSLT(out)
		return ArchiveListResult{
			ArchivePath: clean,
			EngineUsed:  "7zz",
			Entries:     entries,
			TotalSize:   total,
			ElapsedMs:   time.Since(t0).Milliseconds(),
		}, nil
	}

	if !strings.HasSuffix(strings.ToLower(clean), ".zip") {
		return ArchiveListResult{}, fmt.Errorf("浏览 %s 格式需先前往引擎中心一键拉取 7-Zip (7zz)", filepath.Ext(clean))
	}
	zr, err := zip.OpenReader(clean)
	if err != nil {
		return ArchiveListResult{}, fmt.Errorf("打开 ZIP 失败: %w", err)
	}
	defer zr.Close()
	entries := make([]ArchiveEntry, 0, len(zr.File))
	var total int64
	for _, f := range zr.File {
		entries = append(entries, ArchiveEntry{
			Path:        f.Name,
			SizeBytes:   int64(f.UncompressedSize64),
			PackedBytes: int64(f.CompressedSize64),
			IsDir:       f.FileInfo().IsDir(),
			Modified:    f.Modified.Format("2006-01-02 15:04"),
		})
		total += int64(f.UncompressedSize64)
	}
	return ArchiveListResult{
		ArchivePath: clean,
		EngineUsed:  "builtin-zip",
		Entries:     entries,
		TotalSize:   total,
		ElapsedMs:   time.Since(t0).Milliseconds(),
	}, nil
}

func parse7zSLT(raw string) ([]ArchiveEntry, int64) {
	blocks := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n\n")
	entries := make([]ArchiveEntry, 0, len(blocks))
	var total int64
	for _, blk := range blocks {
		if strings.TrimSpace(blk) == "" {
			continue
		}
		var ent ArchiveEntry
		for _, line := range strings.Split(blk, "\n") {
			k, v, ok := strings.Cut(line, " = ")
			if !ok {
				continue
			}
			switch strings.TrimSpace(k) {
			case "Path":
				ent.Path = strings.TrimSpace(v)
			case "Size":
				ent.SizeBytes, _ = strconv.ParseInt(strings.TrimSpace(v), 10, 64)
			case "Packed Size":
				ent.PackedBytes, _ = strconv.ParseInt(strings.TrimSpace(v), 10, 64)
			case "Folder":
				ent.IsDir = strings.TrimSpace(v) == "+"
			case "Modified":
				ent.Modified = strings.TrimSpace(v)
			case "Encrypted":
				ent.Encrypted = strings.TrimSpace(v) == "+"
			}
		}
		if ent.Path != "" {
			total += ent.SizeBytes
			entries = append(entries, ent)
		}
	}
	return entries, total
}

func (r *Runtime) ExtractArchive(ctx context.Context, req ArchiveExtractRequest) (ArchiveActionResult, error) {
	clean := filepath.Clean(strings.TrimSpace(req.ArchivePath))
	if _, err := os.Stat(clean); err != nil {
		return ArchiveActionResult{}, fmt.Errorf("压缩包不存在: %s", clean)
	}
	outDir := strings.TrimSpace(req.OutputDir)
	if outDir == "" {
		stem := strings.TrimSuffix(filepath.Base(clean), filepath.Ext(clean))
		outDir = filepath.Join(filepath.Dir(clean), stem+"_extracted")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return ArchiveActionResult{}, err
	}

	if bin, ok := r.lookupBinary("7zz"); ok {
		args := []string{"x", "-y", "-o" + outDir}
		if req.Password != "" {
			args = append(args, "-p"+req.Password)
		} else {
			args = append(args, "-p-")
		}
		args = append(args, clean)
		out, err := process.RunOneShot(ctx, process.StartOptions{
			Name:       "7zz-extract",
			Executable: bin,
			Args:       args,
		})
		if err != nil {
			return ArchiveActionResult{}, fmt.Errorf("7zz 解压失败: %w (%s)", err, strings.TrimSpace(out))
		}
		return ArchiveActionResult{OutputPath: outDir, EngineUsed: "7zz", Detail: "已安全解压至目录"}, nil
	}

	if !strings.HasSuffix(strings.ToLower(clean), ".zip") {
		return ArchiveActionResult{}, fmt.Errorf("解压 %s 需先安装 7-Zip (7zz) 引擎", filepath.Ext(clean))
	}
	zr, err := zip.OpenReader(clean)
	if err != nil {
		return ArchiveActionResult{}, err
	}
	defer zr.Close()
	absOut, _ := filepath.Abs(outDir)
	for _, f := range zr.File {
		dest := filepath.Join(absOut, filepath.Clean(f.Name))
		if !strings.HasPrefix(dest, absOut+string(os.PathSeparator)) && dest != absOut {
			return ArchiveActionResult{}, fmt.Errorf("检测到恶意路径穿越条目: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			_ = os.MkdirAll(dest, 0o755)
			continue
		}
		_ = os.MkdirAll(filepath.Dir(dest), 0o755)
		rc, openErr := f.Open()
		if openErr != nil {
			return ArchiveActionResult{}, openErr
		}
		outFile, createErr := os.Create(dest)
		if createErr != nil {
			_ = rc.Close()
			return ArchiveActionResult{}, createErr
		}
		_, copyErr := io.Copy(outFile, io.LimitReader(rc, 512*1024*1024))
		_ = rc.Close()
		_ = outFile.Close()
		if copyErr != nil {
			return ArchiveActionResult{}, copyErr
		}
	}
	return ArchiveActionResult{OutputPath: outDir, EngineUsed: "builtin-zip", Detail: "已安全解压 ZIP（含路径穿越防护）"}, nil
}

func (r *Runtime) CreateArchive(ctx context.Context, req ArchiveCreateRequest) (ArchiveActionResult, error) {
	if len(req.InputPaths) == 0 {
		return ArchiveActionResult{}, fmt.Errorf("请至少选择一个待打包文件或目录")
	}
	fmtExt := strings.ToLower(strings.TrimSpace(req.Format))
	if fmtExt != "7z" && fmtExt != "zip" && fmtExt != "tar" {
		fmtExt = "7z"
	}
	first := filepath.Clean(strings.TrimSpace(req.InputPaths[0]))
	outPath := strings.TrimSpace(req.OutputPath)
	if outPath == "" {
		stem := strings.TrimSuffix(filepath.Base(first), filepath.Ext(first))
		outPath = filepath.Join(filepath.Dir(first), fmt.Sprintf("%s_mote.%s", stem, fmtExt))
	}

	if bin, ok := r.lookupBinary("7zz"); ok {
		lvl := req.Level
		if lvl < 0 || lvl > 9 {
			lvl = 5
		}
		args := []string{"a", "-y", fmt.Sprintf("-mx=%d", lvl)}
		if req.Password != "" {
			args = append(args, "-p"+req.Password)
			if fmtExt == "7z" {
				args = append(args, "-mhe=on")
			}
		}
		args = append(args, outPath)
		args = append(args, req.InputPaths...)
		out, err := process.RunOneShot(ctx, process.StartOptions{
			Name:       "7zz-create",
			Executable: bin,
			Args:       args,
		})
		if err != nil {
			return ArchiveActionResult{}, fmt.Errorf("7zz 压缩打包失败: %w (%s)", err, strings.TrimSpace(out))
		}
		fi, _ := os.Stat(outPath)
		var sz int64
		if fi != nil {
			sz = fi.Size()
		}
		detail := fmt.Sprintf("7zz 打包完成 (%s)", strings.ToUpper(fmtExt))
		if req.Password != "" {
			detail += " · AES-256 加密"
		}
		return ArchiveActionResult{OutputPath: outPath, EngineUsed: "7zz", SizeBytes: sz, Detail: detail}, nil
	}

	if fmtExt != "zip" || req.Password != "" {
		return ArchiveActionResult{}, fmt.Errorf("创建 .%s 或加密归档需先前往引擎中心拉取 7-Zip (7zz)", fmtExt)
	}
	f, err := os.Create(outPath)
	if err != nil {
		return ArchiveActionResult{}, err
	}
	zw := zip.NewWriter(f)
	for _, p := range req.InputPaths {
		clean := filepath.Clean(strings.TrimSpace(p))
		_ = filepath.WalkDir(clean, func(curr string, d os.DirEntry, wErr error) error {
			if wErr != nil || d.IsDir() {
				return nil
			}
			rel, _ := filepath.Rel(filepath.Dir(clean), curr)
			w, cErr := zw.Create(filepath.ToSlash(rel))
			if cErr != nil {
				return cErr
			}
			src, oErr := os.Open(curr)
			if oErr != nil {
				return oErr
			}
			_, _ = io.Copy(w, src)
			_ = src.Close()
			return nil
		})
	}
	_ = zw.Close()
	_ = f.Close()
	fi, _ := os.Stat(outPath)
	var sz int64
	if fi != nil {
		sz = fi.Size()
	}
	return ArchiveActionResult{OutputPath: outPath, EngineUsed: "builtin-zip", SizeBytes: sz, Detail: "已打包 ZIP"}, nil
}
