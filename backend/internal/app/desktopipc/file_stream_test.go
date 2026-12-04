package desktopipc

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalFileRangeStreamingAndStageUpload(t *testing.T) {
	dir := t.TempDir()
	srv := NewServer(ServerConfig{
		ListenAddr:   "127.0.0.1:0",
		DataDir:      dir,
		StageDir:     filepath.Join(dir, "staged"),
		RequireToken: false,
	})
	if err := srv.Start(); err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer func() { _ = srv.Shutdown(context.Background()) }()

	// 1. 注册本地文件并验证 HTTP Range 206 流式读取
	samplePath := filepath.Join(dir, "clip.mp4")
	sampleBytes := []byte("0123456789abcdefghijklmnopqrstuvwxyz")
	if err := os.WriteFile(samplePath, sampleBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	meta, err := srv.RegisterLocalFile(samplePath)
	if err != nil {
		t.Fatalf("RegisterLocalFile failed: %v", err)
	}
	if meta.MimeType != "video/mp4" || !strings.Contains(meta.StreamURL, "/api/local-file/") {
		t.Fatalf("unexpected meta: %+v", meta)
	}

	req, _ := http.NewRequest(http.MethodGet, meta.StreamURL, nil)
	req.Header.Set("Range", "bytes=0-9")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("Range GET failed: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent || string(body) != "0123456789" {
		t.Fatalf("expected 206 '0123456789', got status=%d body=%q", resp.StatusCode, string(body))
	}

	// 2. 拒绝非法/伪造路径令牌
	badResp, err := http.Get(srv.BaseURL() + "/api/local-file/nonexistent-token")
	if err != nil {
		t.Fatal(err)
	}
	badResp.Body.Close()
	if badResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown token, got %d", badResp.StatusCode)
	}

	// 3. POST /api/stage-file 原始二进制暂存并立即返回可流式访问的 LocalFileMeta
	stageReq, _ := http.NewRequest(http.MethodPost, srv.BaseURL()+"/api/stage-file", bytes.NewReader([]byte("staged-payload-123")))
	stageReq.Header.Set("X-File-Name", "../evil/demo.png")
	stageResp, err := http.DefaultClient.Do(stageReq)
	if err != nil {
		t.Fatalf("stage-file failed: %v", err)
	}
	stageBody, _ := io.ReadAll(stageResp.Body)
	stageResp.Body.Close()
	if stageResp.StatusCode != http.StatusOK {
		t.Fatalf("stage-file status=%d body=%s", stageResp.StatusCode, string(stageBody))
	}
	var parsed struct {
		OK   bool          `json:"ok"`
		File LocalFileMeta `json:"file"`
	}
	if err := json.Unmarshal(stageBody, &parsed); err != nil || !parsed.OK {
		t.Fatalf("unexpected stage response: %s", string(stageBody))
	}
	if parsed.File.Name != "demo.png" {
		t.Fatalf("expected sanitized basename demo.png, got %q", parsed.File.Name)
	}
	if _, statErr := os.Stat(parsed.File.Path); statErr != nil {
		t.Fatalf("staged file missing on disk: %v", statErr)
	}
}
