package codex

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha1"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
)

func (p *Plugin) downloadCodexArchiveWithResume(ctx context.Context, client *http.Client, job *codexCLIInstallJob, downloadURL, destPath string) (string, bool) {
	var lastErr string
	for attempt := 1; attempt <= codexDownloadMaxRetries; attempt++ {
		if ctx.Err() != nil {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return "下载 Codex CLI 超时，请检查网络代理后重试", false
			}
			return "", true
		}
		var offset int64
		if st, err := os.Stat(destPath); err == nil && st.Size() > 0 {
			offset = st.Size()
		}
		errMsg, cancelled := p.downloadCodexChunk(ctx, client, job, downloadURL, destPath, offset)
		if errMsg == "" && !cancelled {
			return "", false
		}
		if cancelled {
			return "", true
		}
		lastErr = errMsg
		if attempt < codexDownloadMaxRetries {
			t := time.NewTimer(time.Duration(attempt) * 1500 * time.Millisecond)
			select {
			case <-ctx.Done():
				t.Stop()
				return "", true
			case <-t.C:
			}
		}
	}
	return spi.NonEmptyOr(lastErr, "下载官方 Codex CLI 失败，请检查网络代理后重试"), false
}

func (p *Plugin) downloadCodexChunk(ctx context.Context, client *http.Client, job *codexCLIInstallJob, downloadURL, destPath string, offset int64) (string, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return err.Error(), false
	}
	req.Header.Set("User-Agent", "Mote-Codex-Installer/1.0")
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return "", true
		}
		return err.Error(), false
	}
	defer resp.Body.Close()

	var f *os.File
	var received, total int64
	switch {
	case offset > 0 && resp.StatusCode == http.StatusPartialContent:
		f, err = os.OpenFile(destPath, os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			return err.Error(), false
		}
		received = offset
		if resp.ContentLength > 0 {
			total = offset + resp.ContentLength
		}
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		f, err = os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if err != nil {
			return err.Error(), false
		}
		if resp.ContentLength > 0 {
			total = resp.ContentLength
		}
	default:
		return fmt.Sprintf("下载服务返回 HTTP %d", resp.StatusCode), false
	}

	p.updateCLIInstallJob(job, func(s *CodexCLIStatus) {
		s.InstallPhase = "downloading"
		s.ReceivedBytes = received
		if total > 0 {
			s.TotalBytes = total
		}
	})

	buf := make([]byte, 64*1024)
	lastReported := received
	type readResult struct {
		n   int
		err error
	}
	for {
		readCh := make(chan readResult, 1)
		go func() {
			n, rErr := resp.Body.Read(buf)
			readCh <- readResult{n: n, err: rErr}
		}()
		idleTimer := time.NewTimer(codexDownloadIdleTimeout)
		var res readResult
		select {
		case <-ctx.Done():
			idleTimer.Stop()
			_ = resp.Body.Close()
			_ = f.Close()
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return "下载总耗时超时", false
			}
			return "", true
		case <-idleTimer.C:
			_ = resp.Body.Close()
			_ = f.Close()
			return "下载连接长时间无响应（已自动准备断点续传重试）", false
		case res = <-readCh:
			idleTimer.Stop()
		}
		if res.n > 0 {
			if _, wErr := f.Write(buf[:res.n]); wErr != nil {
				_ = f.Close()
				return wErr.Error(), false
			}
			received += int64(res.n)
			if received-lastReported >= codexProgressReportStep {
				lastReported = received
				cur := received
				p.updateCLIInstallJob(job, func(s *CodexCLIStatus) { s.ReceivedBytes = cur })
			}
		}
		if res.err == io.EOF {
			break
		}
		if res.err != nil {
			_ = f.Close()
			return res.err.Error(), false
		}
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err.Error(), false
	}
	if err := f.Close(); err != nil {
		return err.Error(), false
	}
	p.updateCLIInstallJob(job, func(s *CodexCLIStatus) { s.ReceivedBytes = received })
	return "", false
}

func verifyCodexArchiveIntegrity(path, expectedSHA512Hex, expectedSHA1Hex string) error {
	if expectedSHA512Hex == "" && expectedSHA1Hex == "" {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if expectedSHA512Hex != "" {
		h := sha512.New()
		if _, err := io.Copy(h, f); err != nil {
			return err
		}
		if !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), expectedSHA512Hex) {
			return errors.New("下载包 SHA-512 完整性校验失败，已自动丢弃")
		}
		return nil
	}
	h := sha1.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), expectedSHA1Hex) {
		return errors.New("下载包 SHA-1 完整性校验失败，已自动丢弃")
	}
	return nil
}

func isCodexArchiveBinaryName(entryName string) bool {
	base := strings.ToLower(filepath.Base(strings.ReplaceAll(entryName, "\\", "/")))
	if runtime.GOOS == "windows" {
		return base == "codex.exe" ||
			base == "codex-x86_64-pc-windows-msvc.exe" ||
			base == "codex-aarch64-pc-windows-msvc.exe"
	}
	return base == "codex" ||
		base == "codex-aarch64-apple-darwin" ||
		base == "codex-x86_64-apple-darwin" ||
		base == "codex-x86_64-unknown-linux-musl" ||
		base == "codex-aarch64-unknown-linux-musl"
}

func extractCodexFromTarGz(archivePath, destPath string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("解压 gzip 失败: %w", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("读取 tar 包失败: %w", err)
		}
		cleaned := filepath.Clean(strings.ReplaceAll(hdr.Name, "\\", "/"))
		if strings.HasPrefix(cleaned, "..") || filepath.IsAbs(cleaned) || strings.Contains(cleaned, "../") {
			return errors.New("压缩包包含非法路径穿越项")
		}
		if hdr.Typeflag != tar.TypeReg || !isCodexArchiveBinaryName(hdr.Name) {
			continue
		}
		out, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err != nil {
			return err
		}
		if _, err = io.Copy(out, tr); err != nil {
			_ = out.Close()
			return err
		}
		if err = out.Sync(); err != nil {
			_ = out.Close()
			return err
		}
		return out.Close()
	}
	return errors.New("安装包内未找到 codex 可执行文件")
}

func atomicPublishCodexBinary(stagedPath, targetPath string) error {
	delay := 50 * time.Millisecond
	var lastErr error
	for attempt := 1; attempt <= codexPublishRenameAttempts; attempt++ {
		if hostenv.FileExistsRegular(targetPath) {
			_ = os.Remove(targetPath)
		}
		if err := os.Rename(stagedPath, targetPath); err == nil {
			return nil
		} else {
			lastErr = err
		}
		if attempt < codexPublishRenameAttempts {
			time.Sleep(delay)
			delay *= 2
			if delay > 400*time.Millisecond {
				delay = 400 * time.Millisecond
			}
		}
	}
	return lastErr
}
