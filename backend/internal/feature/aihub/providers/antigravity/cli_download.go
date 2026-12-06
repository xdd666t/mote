package antigravity

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"mote/backend/internal/feature/aihub/model"
)

func (d *Driver) downloadAgyPayloadWithResume(ctx context.Context, client *http.Client, jobID, downloadURL, destPath string) (string, string) {
	var lastErr string
	for attempt := 1; attempt <= agyDownloadMaxRetries; attempt++ {
		if ctx.Err() != nil {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return "ANTIGRAVITY_CLI_INSTALL_TIMEOUT", "下载 agy 超时，请重试或检查网络代理"
			}
			return "ANTIGRAVITY_CLI_INSTALL_CANCELLED", "安装已取消"
		}
		var offset int64
		if st, err := os.Stat(destPath); err == nil && st.Size() > 0 {
			offset = st.Size()
		}
		errCode, errMsg := d.downloadAgyChunkAttempt(ctx, client, jobID, downloadURL, destPath, offset)
		if errCode == "" {
			return "", ""
		}
		if errCode == "ANTIGRAVITY_CLI_INSTALL_CANCELLED" || errCode == "ANTIGRAVITY_CLI_UNTRUSTED_DOWNLOAD_HOST" {
			return errCode, errMsg
		}
		lastErr = errMsg
		if attempt < agyDownloadMaxRetries {
			backoff := time.Duration(attempt) * 1500 * time.Millisecond
			timer := time.NewTimer(backoff)
			select {
			case <-ctx.Done():
				timer.Stop()
				return "ANTIGRAVITY_CLI_INSTALL_CANCELLED", "安装已取消"
			case <-timer.C:
			}
		}
	}
	return "ANTIGRAVITY_CLI_DOWNLOAD_FAILED", model.NonEmptyOr(lastErr, "下载官方 agy 二进制失败，请检查网络代理后重试")
}

func (d *Driver) downloadAgyChunkAttempt(ctx context.Context, client *http.Client, jobID, downloadURL, destPath string, offset int64) (string, string) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return "ANTIGRAVITY_CLI_DOWNLOAD_FAILED", err.Error()
	}
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return "ANTIGRAVITY_CLI_INSTALL_CANCELLED", "安装已取消"
		}
		return "ANTIGRAVITY_CLI_DOWNLOAD_FAILED", err.Error()
	}
	defer resp.Body.Close()

	var f *os.File
	var received int64
	var total int64
	switch {
	case offset > 0 && resp.StatusCode == http.StatusPartialContent:
		f, err = os.OpenFile(destPath, os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			return "ANTIGRAVITY_CLI_INSTALL_IO", err.Error()
		}
		received = offset
		if resp.ContentLength > 0 {
			total = offset + resp.ContentLength
		}
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		f, err = os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if err != nil {
			return "ANTIGRAVITY_CLI_INSTALL_IO", err.Error()
		}
		received = 0
		if resp.ContentLength > 0 {
			total = resp.ContentLength
		}
	default:
		return "ANTIGRAVITY_CLI_DOWNLOAD_FAILED", fmt.Sprintf("下载服务返回 HTTP %d", resp.StatusCode)
	}

	d.updateAgyInstallJob(jobID, func(s *AgyCLIInstallStatus) {
		s.Phase = "downloading"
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

		idleTimer := time.NewTimer(agyDownloadIdleTimeout)
		var res readResult
		select {
		case <-ctx.Done():
			idleTimer.Stop()
			_ = resp.Body.Close()
			_ = f.Close()
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return "ANTIGRAVITY_CLI_INSTALL_TIMEOUT", "下载 agy 总耗时超时"
			}
			return "ANTIGRAVITY_CLI_INSTALL_CANCELLED", "安装已取消"
		case <-idleTimer.C:
			_ = resp.Body.Close()
			_ = f.Close()
			return "ANTIGRAVITY_CLI_INSTALL_TIMEOUT", "下载连接长时间无响应（已自动准备断点续传重试）"
		case res = <-readCh:
			idleTimer.Stop()
		}

		if res.n > 0 {
			if _, wErr := f.Write(buf[:res.n]); wErr != nil {
				_ = f.Close()
				return "ANTIGRAVITY_CLI_INSTALL_IO", wErr.Error()
			}
			received += int64(res.n)
			if received-lastReported >= agyProgressReportStepBytes {
				lastReported = received
				curRecv := received
				d.updateAgyInstallJob(jobID, func(s *AgyCLIInstallStatus) {
					s.ReceivedBytes = curRecv
				})
			}
		}
		if res.err == io.EOF {
			break
		}
		if res.err != nil {
			_ = f.Close()
			return "ANTIGRAVITY_CLI_DOWNLOAD_FAILED", res.err.Error()
		}
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return "ANTIGRAVITY_CLI_INSTALL_IO", err.Error()
	}
	if err := f.Close(); err != nil {
		return "ANTIGRAVITY_CLI_INSTALL_IO", err.Error()
	}
	d.updateAgyInstallJob(jobID, func(s *AgyCLIInstallStatus) {
		s.ReceivedBytes = received
	})
	return "", ""
}

func verifyFileSHA512(path, expectedHex string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha512.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	actual := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(actual, strings.TrimSpace(expectedHex)) {
		return errors.New("下载文件 SHA-512 校验不匹配，已丢弃文件")
	}
	return nil
}

func stageAgyBinaryFromPayload(payloadPath, lowerURL, stagedPath string) (string, string) {
	switch {
	case strings.HasSuffix(lowerURL, ".tar.gz"):
		return extractAgyFromTarGz(payloadPath, stagedPath)
	case strings.HasSuffix(lowerURL, ".zip"):
		return extractAgyFromZip(payloadPath, stagedPath)
	default:
		if err := copyFileSynced(payloadPath, stagedPath); err != nil {
			return "ANTIGRAVITY_CLI_INSTALL_IO", err.Error()
		}
		return "", ""
	}
}

func isAgyArchiveBinaryName(name string) bool {
	base := strings.ToLower(filepath.Base(strings.ReplaceAll(name, "\\", "/")))
	return base == "agy" || base == "agy.exe" || base == "antigravity" || base == "antigravity.exe"
}

func hasUnsafeArchivePath(entryName string) bool {
	cleaned := filepath.Clean(strings.ReplaceAll(entryName, "\\", "/"))
	return strings.HasPrefix(cleaned, "..") || filepath.IsAbs(cleaned) || strings.Contains(cleaned, "../")
}

func extractAgyFromTarGz(archivePath, destPath string) (string, string) {
	f, err := os.Open(archivePath)
	if err != nil {
		return "ANTIGRAVITY_CLI_INSTALL_IO", err.Error()
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return "ANTIGRAVITY_CLI_ARCHIVE_INVALID", err.Error()
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "ANTIGRAVITY_CLI_ARCHIVE_INVALID", err.Error()
		}
		if hasUnsafeArchivePath(hdr.Name) {
			return "ANTIGRAVITY_CLI_ARCHIVE_INVALID", "压缩包包含非法路径穿越项"
		}
		if hdr.Typeflag != tar.TypeReg || !isAgyArchiveBinaryName(hdr.Name) {
			continue
		}
		if err := writeReaderSynced(tr, destPath); err != nil {
			return "ANTIGRAVITY_CLI_INSTALL_IO", err.Error()
		}
		return "", ""
	}
	return "ANTIGRAVITY_CLI_ARCHIVE_BINARY_MISSING", "压缩包内未找到 agy 可执行文件"
}

func extractAgyFromZip(archivePath, destPath string) (string, string) {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return "ANTIGRAVITY_CLI_ARCHIVE_INVALID", err.Error()
	}
	defer zr.Close()
	for _, zf := range zr.File {
		if hasUnsafeArchivePath(zf.Name) {
			return "ANTIGRAVITY_CLI_ARCHIVE_INVALID", "ZIP 包含非法路径穿越项"
		}
		if zf.FileInfo().IsDir() || !isAgyArchiveBinaryName(zf.Name) {
			continue
		}
		rc, err := zf.Open()
		if err != nil {
			return "ANTIGRAVITY_CLI_ARCHIVE_INVALID", err.Error()
		}
		wErr := writeReaderSynced(rc, destPath)
		_ = rc.Close()
		if wErr != nil {
			return "ANTIGRAVITY_CLI_INSTALL_IO", wErr.Error()
		}
		return "", ""
	}
	return "ANTIGRAVITY_CLI_ARCHIVE_BINARY_MISSING", "ZIP 内未找到 agy 可执行文件"
}

func copyFileSynced(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	return writeReaderSynced(in, dst)
}

func writeReaderSynced(r io.Reader, dst string) error {
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, r); err != nil {
		_ = out.Close()
		return err
	}
	if err = out.Sync(); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func atomicPublishAgyBinary(stagedPath, targetPath string) error {
	delay := 50 * time.Millisecond
	var lastErr error
	for attempt := 1; attempt <= agyPublishRenameAttempts; attempt++ {
		if err := os.Rename(stagedPath, targetPath); err == nil {
			return nil
		} else {
			lastErr = err
		}
		if attempt < agyPublishRenameAttempts {
			time.Sleep(delay)
			delay *= 2
			if delay > 400*time.Millisecond {
				delay = 400 * time.Millisecond
			}
		}
	}
	return lastErr
}

func (d *Driver) runAgyPostInstallHandoff(targetPath string) {
	ctx, cancel := context.WithTimeout(context.Background(), agyPostInstallTimeout)
	defer cancel()
	runner := d.getAgyCLIRunner()
	extraEnv := []string{
		"AGY_CLI_NONINTERACTIVE_HEADLESS=1",
		"AGY_CLI_DISABLE_AUTO_UPDATE=true",
	}
	_, _ = runner(ctx, targetPath, []string{"install"}, filepath.Dir(targetPath), extraEnv, nil)
}

func (d *Driver) ensureAgyPathResolved(ctx context.Context, installedPath string) {
	d.invalidateAgyProbeCache()
	current := d.detectAgyCLIBinary()
	if strings.EqualFold(filepath.Clean(current), filepath.Clean(installedPath)) {
		return
	}
	if current != "" {
		if _, ver, ok := d.probeAgyBinaryVersion(ctx, current, agCLIVersionTimeout); ok && isAgyCLIVersionCompatible(ver) {
			return
		}
	}
	d.deps.Repo.Lock()
	if d.deps.Repo.StateLocked().Settings.CustomClientPaths == nil {
		d.deps.Repo.StateLocked().Settings.CustomClientPaths = map[string]string{}
	}
	d.deps.Repo.StateLocked().Settings.CustomClientPaths["antigravity_cli"] = installedPath
	_ = d.deps.Repo.SaveLocked(ctx)
	d.deps.Repo.Unlock()
}
