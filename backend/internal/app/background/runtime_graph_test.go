package background

import (
	"bytes"
	"context"
	"net/http"
	"path/filepath"
	"testing"
	"time"
)

func TestRuntimeGraphCatalogAlignmentAndIPCAuth(t *testing.T) {
	dir := t.TempDir()
	g, err := NewRuntimeGraph(Config{
		CustomDataRoot: filepath.Join(dir, "mote-data"),
		ListenAddr:     "127.0.0.1:0",
		SessionToken:   "secret-test-session-token",
		RequireToken:   true,
	})
	if err != nil {
		t.Fatalf("NewRuntimeGraph failed: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if shutErr := g.Shutdown(ctx); shutErr != nil {
			t.Errorf("Shutdown failed: %v", shutErr)
		}
	}()

	if err = g.VerifyCatalogAlignment(); err != nil {
		t.Fatalf("RPC catalog drift detected: %v", err)
	}

	client := &http.Client{
		Timeout:   5 * time.Second,
		Transport: &http.Transport{DisableKeepAlives: true},
	}
	defer client.CloseIdleConnections()
	rpcURL := g.RPCServer.BaseURL() + "/api/rpc"

	// 1. 缺令牌必须 401
	unauthResp, err := client.Post(rpcURL, "application/json", bytes.NewBufferString(`{"method":"host.windowStatus"}`))
	if err != nil {
		t.Fatal(err)
	}
	unauthResp.Body.Close()
	if unauthResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", unauthResp.StatusCode)
	}

	// 2. 非法 JSON 必须 400
	badReq, _ := http.NewRequest(http.MethodPost, rpcURL, bytes.NewBufferString(`{bad-json`))
	badReq.Header.Set("X-Mote-Token", "secret-test-session-token")
	badResp, err := client.Do(badReq)
	if err != nil {
		t.Fatal(err)
	}
	badResp.Body.Close()
	if badResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on bad json, got %d", badResp.StatusCode)
	}

	// 3. 合法令牌 + 方法调用必须 200
	okReq, _ := http.NewRequest(http.MethodPost, rpcURL, bytes.NewBufferString(`{"requestId":"r1","method":"host.windowStatus","params":{}}`))
	okReq.Header.Set("X-Mote-Token", "secret-test-session-token")
	okResp, err := client.Do(okReq)
	if err != nil {
		t.Fatal(err)
	}
	okResp.Body.Close()
	if okResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on valid rpc, got %d", okResp.StatusCode)
	}
}

func TestRuntimeGraphShutdownCompletesPromptly(t *testing.T) {
	dir := t.TempDir()
	g, err := NewRuntimeGraph(Config{
		CustomDataRoot: filepath.Join(dir, "mote-data"),
		ListenAddr:     "127.0.0.1:0",
		SessionToken:   "shutdown-speed-token",
		RequireToken:   true,
	})
	if err != nil {
		t.Fatalf("NewRuntimeGraph failed: %v", err)
	}

	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := g.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown failed: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 1*time.Second {
		t.Fatalf("RuntimeGraph.Shutdown took too long: %v", elapsed)
	}
}
