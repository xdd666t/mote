package boundless

import (
	"archive/zip"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"mote/backend/internal/core/foundation"
	netutil "mote/backend/internal/core/http"
	"mote/backend/internal/core/logging"
	"mote/backend/internal/core/persistence"
)

func TestBoundlessRemoteMountToggleAndUninstall(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/boundless/manifest.json" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"protocolVersion":"1.0",
			"moduleId":"boundless",
			"version":"0.1.0",
			"capabilities":{"nativeBackend":false},
			"workshops":[{"id":"vision"},{"id":"doc"}]
		}`))
	}))
	defer srv.Close()

	dir := t.TempDir()
	paths, err := foundation.ResolveAppPaths(filepath.Join(dir, "mote-data"))
	if err != nil {
		t.Fatal(err)
	}
	store, err := persistence.OpenStore(paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	rt := NewRuntime(paths, store, netutil.NewClient(0), logging.NewLogger(64), nil)
	snap, err := rt.MountRemote(context.Background(), srv.URL, "tok-1")
	if err != nil {
		t.Fatalf("MountRemote failed: %v", err)
	}
	if !snap.Installed || !snap.Running || snap.Mode != ModeRemoteURL || snap.Version != "0.1.0" {
		t.Fatalf("unexpected snap: %+v", snap)
	}
	if !snap.NeedsInitialPinReset || snap.InstallID == "" {
		t.Fatalf("expected NeedsInitialPinReset=true on fresh install, got %+v", snap)
	}
	snap, err = rt.AckInitialPins(context.Background(), snap.InstallID)
	if err != nil {
		t.Fatalf("AckInitialPins failed: %v", err)
	}
	if snap.NeedsInitialPinReset {
		t.Fatalf("expected NeedsInitialPinReset=false after ack, got %+v", snap)
	}
	if len(snap.EnabledWorkshops) != 2 {
		t.Fatalf("expected 2 enabled workshops, got %v", snap.EnabledWorkshops)
	}

	snap, err = rt.SetEnabledWorkshops(context.Background(), []string{"doc"})
	if err != nil {
		t.Fatalf("SetEnabledWorkshops failed: %v", err)
	}
	if len(snap.EnabledWorkshops) != 1 || snap.EnabledWorkshops[0] != "doc" {
		t.Fatalf("expected [doc], got %v", snap.EnabledWorkshops)
	}

	snap, err = rt.Uninstall(context.Background())
	if err != nil {
		t.Fatalf("Uninstall failed: %v", err)
	}
	if snap.Installed || snap.Running || snap.Mode != ModeUninstalled || len(snap.Manifest) != 0 {
		t.Fatalf("expected completely uninstalled snap, got %+v", snap)
	}
}

func TestBoundlessInstallArchiveRejectsZipSlip(t *testing.T) {
	dir := t.TempDir()
	badZip := filepath.Join(dir, "evil.zip")
	f, err := os.Create(badZip)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, _ := zw.Create("../escape.txt")
	_, _ = w.Write([]byte("evil"))
	_ = zw.Close()
	_ = f.Close()

	_, err = installArchiveIntoDir(context.Background(), nil, badZip, "", filepath.Join(dir, "dst"), dir)
	if err == nil {
		t.Fatal("expected zip-slip archive to be rejected")
	}
}

func TestResolveLatestReleaseAssetParsesZipAndSHA256(t *testing.T) {
	const fakeSHA = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/sha256" {
			_, _ = w.Write([]byte(fakeSHA + "  boundless-pack-0.1.0-windows-amd64.zip\n"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"tag_name": "v0.1.0",
			"assets": [
				{"name": "boundless-pack-0.1.0-windows-amd64.zip", "browser_download_url": "` + srv.URL + `/pack.zip"},
				{"name": "boundless-pack-0.1.0-windows-amd64.zip.sha256", "browser_download_url": "` + srv.URL + `/sha256"},
				{"name": "boundless-pack-0.1.0-linux-amd64.zip", "browser_download_url": "` + srv.URL + `/pack-linux.zip"},
				{"name": "boundless-pack-0.1.0-darwin-arm64.zip", "browser_download_url": "` + srv.URL + `/pack-darwin.zip"}
			]
		}`))
	}))
	defer srv.Close()

	t.Setenv("BOUNDLESS_RELEASE_API", srv.URL+"/latest")
	info, err := resolveLatestReleaseAsset(context.Background(), srv.Client())
	if err != nil {
		t.Fatalf("resolveLatestReleaseAsset failed: %v", err)
	}
	if info.TagName != "v0.1.0" || info.DownloadURL == "" {
		t.Fatalf("unexpected release info: %+v", info)
	}
}
