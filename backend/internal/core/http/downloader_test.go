package netutil

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestDownloadFileSHA256AndZipSlipGuard(t *testing.T) {
	payload := []byte("mote-engine-binary-content")
	sumBytes := sha256.Sum256(payload)
	wantHash := hex.EncodeToString(sumBytes[:])

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	client := NewClient(0)
	defer client.CloseIdleConnections()

	dir := t.TempDir()
	dest := filepath.Join(dir, "tool.bin")
	gotHash, err := client.DownloadFile(context.Background(), DownloadOptions{
		URLs:           []string{srv.URL},
		DestPath:       dest,
		ExpectedSHA256: wantHash,
	})
	if err != nil || gotHash != wantHash {
		t.Fatalf("expected clean verified download, got hash=%q err=%v", gotHash, err)
	}

	if _, badErr := client.DownloadFile(context.Background(), DownloadOptions{
		URLs:           []string{srv.URL},
		DestPath:       filepath.Join(dir, "bad.bin"),
		ExpectedSHA256: "0000000000000000000000000000000000000000000000000000000000000000",
	}); badErr == nil {
		t.Fatal("expected SHA-256 mismatch error")
	}

	// Verify Zip-Slip rejection
	evilZip := filepath.Join(dir, "evil.zip")
	f, err := os.Create(evilZip)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("../escape.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("pwn"))
	_ = zw.Close()
	_ = f.Close()

	if extractErr := SafeExtractZip(evilZip, filepath.Join(dir, "out")); extractErr == nil {
		t.Fatal("expected Zip-Slip traversal to be rejected")
	}
}
