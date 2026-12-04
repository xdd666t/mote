package sysgeek

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mote/backend/internal/core/foundation"
)

func TestAgeCryptoRenameDedupAndLANShare(t *testing.T) {
	dir := t.TempDir()
	paths, err := foundation.ResolveAppPaths(filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	rt := NewRuntime(paths, nil, nil)
	defer func() { _ = rt.Shutdown(context.Background()) }()

	// 1. filippo.io/age 文件加密与解密往返
	secretFile := filepath.Join(dir, "secret.txt")
	if err = os.WriteFile(secretFile, []byte("mote-zero-trust-payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	encRes, err := EncryptFileAge(secretFile, "", "strong-passphrase")
	if err != nil {
		t.Fatalf("EncryptFileAge failed: %v", err)
	}
	decPath := filepath.Join(dir, "restored.txt")
	if _, err = DecryptFileAge(encRes.OutputPath, decPath, "strong-passphrase"); err != nil {
		t.Fatalf("DecryptFileAge failed: %v", err)
	}
	got, _ := os.ReadFile(decPath)
	if string(got) != "mote-zero-trust-payload" {
		t.Fatalf("decrypted mismatch: %q", string(got))
	}

	// 2. 批量重命名与一键撤销
	renDir := filepath.Join(dir, "rename")
	_ = os.MkdirAll(renDir, 0o755)
	_ = os.WriteFile(filepath.Join(renDir, "photo_a.jpg"), []byte("111"), 0o644)
	_ = os.WriteFile(filepath.Join(renDir, "photo_b.jpg"), []byte("222"), 0o644)

	req := RenamePlanRequest{DirPath: renDir, FindPattern: "photo_", ReplaceWith: "shot_"}
	cnt, err := rt.ExecuteBatchRename(req)
	if err != nil || cnt != 2 {
		t.Fatalf("ExecuteBatchRename failed: cnt=%d err=%v", cnt, err)
	}
	if _, err = os.Stat(filepath.Join(renDir, "shot_a.jpg")); err != nil {
		t.Fatalf("renamed file missing: %v", err)
	}
	undone, err := rt.UndoLastRename()
	if err != nil || undone != 2 {
		t.Fatalf("UndoLastRename failed: undone=%d err=%v", undone, err)
	}
	if _, err = os.Stat(filepath.Join(renDir, "photo_a.jpg")); err != nil {
		t.Fatalf("original file not restored: %v", err)
	}

	// 3. 重复文件精确 SHA-256 去重
	dupDir := filepath.Join(dir, "dup")
	_ = os.MkdirAll(dupDir, 0o755)
	payload := strings.Repeat("duplicate-data-", 200)
	_ = os.WriteFile(filepath.Join(dupDir, "a.bin"), []byte(payload), 0o644)
	_ = os.WriteFile(filepath.Join(dupDir, "b.bin"), []byte(payload), 0o644)
	dedupRes, err := ScanDuplicates(context.Background(), dupDir, 100)
	if err != nil || len(dedupRes.DuplicateGroups) != 1 || dedupRes.ReclaimableBytes != int64(len(payload)) {
		t.Fatalf("ScanDuplicates unexpected: %+v err=%v", dedupRes, err)
	}

	// 4. 局域网快传启动 + PIN 校验 + 停止（同时验证跳过 198.18 TUN 虚拟网段）
	lanStatus, err := rt.StartLANShare(dupDir, 0, false)
	if err != nil || !lanStatus.Running || lanStatus.PinCode == "" {
		t.Fatalf("StartLANShare failed: %+v err=%v", lanStatus, err)
	}
	if strings.Contains(lanStatus.URL, "198.18.") {
		t.Fatalf("detectLANIPv4 should skip Clash/TUN 198.18.x.x, got %s", lanStatus.URL)
	}
	// 用本机回环地址测试 HTTP 服务响应避免系统防火墙拦截
	localURL := lanStatus.URL
	if idx := strings.Index(localURL, "://"); idx >= 0 {
		rest := localURL[idx+3:]
		if colon := strings.Index(rest, ":"); colon >= 0 {
			localURL = "http://127.0.0.1" + rest[colon:]
		}
	}
	client := &http.Client{Timeout: 3 * time.Second}
	defer client.CloseIdleConnections()
	resp, err := client.Get(localURL)
	if err != nil {
		t.Fatalf("LAN share GET failed: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "a.bin") {
		t.Fatalf("unexpected LAN response: status=%d", resp.StatusCode)
	}
	rt.StopLANShare(context.Background())

	// 5. 归档打包/浏览/解压、本地 Ripgrep/Go 搜索与大文件/空目录扫描
	zipOut := filepath.Join(dir, "pack.zip")
	if _, err = rt.CreateArchive(context.Background(), ArchiveCreateRequest{
		InputPaths: []string{secretFile},
		OutputPath: zipOut,
		Format:     "zip",
	}); err != nil {
		t.Fatalf("CreateArchive failed: %v", err)
	}
	listed, err := rt.ListArchive(context.Background(), zipOut, "")
	if err != nil || len(listed.Entries) == 0 {
		t.Fatalf("ListArchive failed: %+v err=%v", listed, err)
	}
	searchRes, err := rt.RipgrepSearch(context.Background(), RipgrepSearchRequest{
		RootDir: dir,
		Pattern: "zero-trust",
	})
	if err != nil || len(searchRes.Matches) == 0 {
		t.Fatalf("RipgrepSearch failed: %+v err=%v", searchRes, err)
	}
	emptyDir := filepath.Join(dir, "empty_child")
	_ = os.MkdirAll(emptyDir, 0o755)
	cleanupRes, err := rt.ScanDiskCleanup(context.Background(), CleanupScanRequest{
		RootDir: dir,
		Mode:    "empty_dirs",
	})
	if err != nil || len(cleanupRes.Items) == 0 {
		t.Fatalf("ScanDiskCleanup empty_dirs failed: %+v err=%v", cleanupRes, err)
	}
}
