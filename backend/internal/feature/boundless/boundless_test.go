package boundless

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"mote/backend/internal/core/foundation"
	netutil "mote/backend/internal/core/http"
	"mote/backend/internal/core/logging"
	"mote/backend/internal/core/persistence"
)

func newTestRuntime(t *testing.T) (*Runtime, string) {
	t.Helper()
	dir := t.TempDir()
	paths, err := foundation.ResolveAppPaths(filepath.Join(dir, "mote-data"))
	if err != nil {
		t.Fatal(err)
	}
	store, err := persistence.OpenStore(paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	rt := NewRuntime(paths, store, netutil.NewClient(0), logging.NewLogger(64), nil)
	return rt, dir
}

func createFakePackZip(t *testing.T, zipPath, version, platform, marker string) string {
	t.Helper()
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	binName := "boundlessd"
	if runtime.GOOS == "windows" {
		binName = "boundlessd.exe"
	}
	if w, err := zw.Create(binName); err != nil {
		t.Fatal(err)
	} else {
		_, _ = w.Write([]byte("fake-bin-" + version + "-" + marker))
	}
	if w, err := zw.Create("web-dist/index.html"); err != nil {
		t.Fatal(err)
	} else {
		_, _ = w.Write([]byte("<html>" + version + "</html>"))
	}
	meta, _ := json.Marshal(packMetadata{
		ModuleID:   "boundless",
		ModuleName: "Boundless",
		Version:    version,
		Platform:   platform,
		Binary:     binName,
		WebDist:    "web-dist",
	})
	if w, err := zw.Create("pack.json"); err != nil {
		t.Fatal(err)
	} else {
		_, _ = w.Write(meta)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func makeFakeStartFn(workshopMap map[string][]string, failVersion string) func(context.Context, resolvedPackLayout) (string, string, json.RawMessage, manifestHeader, error) {
	return func(_ context.Context, layout resolvedPackLayout) (string, string, json.RawMessage, manifestHeader, error) {
		if failVersion != "" && layout.Version == failVersion {
			return "", "", nil, manifestHeader{}, errors.New("simulated start crash on " + failVersion)
		}
		ids := workshopMap[layout.Version]
		if len(ids) == 0 {
			ids = []string{"vision", "doc"}
		}
		type ws struct {
			ID string `json:"id"`
		}
		var hdr manifestHeader
		hdr.ProtocolVersion = "1.0"
		hdr.ModuleID = "boundless"
		hdr.Version = layout.Version
		hdr.Capabilities.NativeBackend = true
		wsPayload := make([]ws, 0, len(ids))
		for _, id := range ids {
			wsPayload = append(wsPayload, ws{ID: id})
			hdr.Workshops = append(hdr.Workshops, struct {
				ID string `json:"id"`
			}{ID: id})
		}
		raw, _ := json.Marshal(map[string]any{
			"protocolVersion": "1.0",
			"moduleId":        "boundless",
			"version":         layout.Version,
			"capabilities":    map[string]any{"nativeBackend": true},
			"workshops":       wsPayload,
		})
		return "http://127.0.0.1:19999", "tok-" + layout.Version, raw, hdr, nil
	}
}

func TestCompareSemver(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.1.0", "0.2.0", -1},
		{"v0.1.0", "0.1.0", 0},
		{"0.1.10", "0.1.2", 1},
		{"1.0.0-beta.1", "1.0.0", -1},
		{"0.2.0", "0.2.0+build1", 0},
	}
	for _, tc := range cases {
		if got := compareSemver(tc.a, tc.b); got != tc.want {
			t.Fatalf("compareSemver(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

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

	rt, _ := newTestRuntime(t)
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

func TestBoundlessStageArchiveRejectsZipSlip(t *testing.T) {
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

	_, err = stageArchiveToDir(context.Background(), nil, badZip, "", "", filepath.Join(dir, "stage"), dir, nil)
	if err == nil {
		t.Fatal("expected zip-slip archive to be rejected")
	}
}

func TestResolveLatestReleaseAssetParsesReleaseNotesSizeAndSHA256(t *testing.T) {
	const fakeSHA = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	assetName := fmt.Sprintf("boundless-pack-0.2.0-%s-%s.zip", runtime.GOOS, runtime.GOARCH)
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/sha256" {
			_, _ = w.Write([]byte(fakeSHA + "  " + assetName + "\n"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"tag_name": "v0.2.0",
			"body": "### 新特性\n- 支持热升级与自动回滚",
			"html_url": "https://github.com/xdd666t/boundless/releases/tag/v0.2.0",
			"published_at": "2026-12-06T10:00:00Z",
			"assets": [
				{"name": "` + assetName + `", "size": 12345678, "browser_download_url": "` + srv.URL + `/pack.zip"},
				{"name": "` + assetName + `.sha256", "size": 96, "browser_download_url": "` + srv.URL + `/sha256"}
			]
		}`))
	}))
	defer srv.Close()

	t.Setenv("BOUNDLESS_RELEASE_API", srv.URL+"/latest")
	info, err := resolveLatestReleaseAsset(context.Background(), srv.Client(), "")
	if err != nil {
		t.Fatalf("resolveLatestReleaseAsset failed: %v", err)
	}
	if info.Version != "0.2.0" || info.SHA256 != fakeSHA || info.SizeBytes != 12345678 || !strings.Contains(info.ReleaseNotes, "热升级") {
		t.Fatalf("unexpected release info: %+v", info)
	}
}

func TestFetchReleaseFromRedirectFallback(t *testing.T) {
	const fakeSHA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	assetName := fmt.Sprintf("boundless-pack-0.3.0-%s-%s.zip", runtime.GOOS, runtime.GOARCH)
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/latest":
			w.Header().Set("Location", srv.URL+"/releases/tag/v0.3.0")
			w.WriteHeader(http.StatusFound)
		case "/releases/download/v0.3.0/" + assetName + ".sha256":
			_, _ = w.Write([]byte(fakeSHA + "  " + assetName + "\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	t.Setenv("BOUNDLESS_RELEASE_PAGE", srv.URL+"/releases/latest")
	t.Setenv("BOUNDLESS_DOWNLOAD_BASE", srv.URL+"/releases/download")
	info, err := fetchReleaseFromRedirect(context.Background(), srv.Client(), "")
	if err != nil {
		t.Fatalf("fetchReleaseFromRedirect failed: %v", err)
	}
	if info.Version != "0.3.0" || info.SHA256 != fakeSHA || !strings.HasSuffix(info.DownloadURL, assetName) {
		t.Fatalf("unexpected redirect release info: %+v", info)
	}
}

func TestBoundlessUpgradePreservesPinsMergesWorkshopsAndGuardsActiveJobs(t *testing.T) {
	rt, dir := newTestRuntime(t)
	platformKey := runtime.GOOS + "/" + runtime.GOARCH
	zipV1 := filepath.Join(dir, "pack-v1.zip")
	zipV2 := filepath.Join(dir, "pack-v2.zip")
	shaV1 := createFakePackZip(t, zipV1, "0.1.0", platformKey, "v1")
	shaV2 := createFakePackZip(t, zipV2, "0.2.0", platformKey, "v2")

	rt.smokeVerifyFn = func(_ context.Context, _ resolvedPackLayout, _ string) error { return nil }
	rt.startPackFn = makeFakeStartFn(map[string][]string{
		"0.1.0": {"vision", "doc"},
		"0.2.0": {"vision", "doc", "media"},
	}, "")

	// 1. 首次安装 v0.1.0 并确认初次默认不固定
	snap, err := rt.InstallArchive(context.Background(), zipV1, shaV1)
	if err != nil {
		t.Fatalf("install v1 failed: %v", err)
	}
	origInstallID := snap.InstallID
	if !snap.NeedsInitialPinReset || snap.Version != "0.1.0" {
		t.Fatalf("unexpected v1 snap: %+v", snap)
	}
	snap, err = rt.AckInitialPins(context.Background(), origInstallID)
	if err != nil || snap.NeedsInitialPinReset {
		t.Fatalf("ack initial pins failed: %+v, %v", snap, err)
	}

	// 2. 活跃任务守卫：无 Force 时拦截升级，旧版本不受影响
	rt.hasActiveWorkFn = func() bool { return true }
	_, err = rt.Upgrade(context.Background(), UpgradeOptions{Source: zipV2, ExpectedSHA256: shaV2})
	if err == nil || !strings.Contains(err.Error(), ErrCodeActiveJobs) {
		t.Fatalf("expected active jobs guard error, got: %v", err)
	}
	if cur := rt.Snapshot(); cur.Version != "0.1.0" {
		t.Fatalf("expected v0.1.0 intact after blocked upgrade, got %s", cur.Version)
	}

	// 3. 确认 Force 升级到 v0.2.0：保留 InstallID（不清空侧栏固定）且自动纳入新扩展功能 media
	snap, err = rt.Upgrade(context.Background(), UpgradeOptions{Source: zipV2, ExpectedSHA256: shaV2, Force: true})
	if err != nil {
		t.Fatalf("force upgrade v2 failed: %v", err)
	}
	if snap.Version != "0.2.0" || snap.InstallID != origInstallID || snap.NeedsInitialPinReset {
		t.Fatalf("upgrade must preserve InstallID and avoid pin reset: %+v", snap)
	}
	if len(snap.EnabledWorkshops) != 3 {
		t.Fatalf("expected new workshop 'media' auto-enabled, got %v", snap.EnabledWorkshops)
	}
	if _, err := os.Stat(managedBackupDir(rt.managedDir)); !os.IsNotExist(err) {
		t.Fatalf("expected backup dir cleaned up after successful upgrade")
	}
}

func TestBoundlessUpgradeAutomaticRollbackOnStartFailure(t *testing.T) {
	rt, dir := newTestRuntime(t)
	platformKey := runtime.GOOS + "/" + runtime.GOARCH
	zipV1 := filepath.Join(dir, "pack-v1.zip")
	zipV2 := filepath.Join(dir, "pack-v2.zip")
	shaV1 := createFakePackZip(t, zipV1, "0.1.0", platformKey, "good")
	shaV2 := createFakePackZip(t, zipV2, "0.2.0", platformKey, "broken")

	rt.smokeVerifyFn = func(_ context.Context, _ resolvedPackLayout, _ string) error { return nil }
	rt.startPackFn = makeFakeStartFn(map[string][]string{
		"0.1.0": {"vision", "doc"},
		"0.2.0": {"vision", "doc"},
	}, "0.2.0")

	if _, err := rt.InstallArchive(context.Background(), zipV1, shaV1); err != nil {
		t.Fatalf("install v1 failed: %v", err)
	}

	snap, err := rt.Upgrade(context.Background(), UpgradeOptions{Source: zipV2, ExpectedSHA256: shaV2})
	if err == nil || !strings.Contains(err.Error(), "已自动回滚") {
		t.Fatalf("expected rollback error, got: %v", err)
	}
	if snap.Version != "0.1.0" || !snap.Running {
		t.Fatalf("expected automatic rollback to running v0.1.0, got: %+v", snap)
	}
	meta := readPackMetadata(rt.managedDir)
	if meta.Version != "0.1.0" {
		t.Fatalf("expected on-disk managedDir restored to v0.1.0, got %+v", meta)
	}
}

func TestBoundlessCheckUpdateAndSkipVersionAndCrashRecovery(t *testing.T) {
	rt, dir := newTestRuntime(t)
	platformKey := runtime.GOOS + "/" + runtime.GOARCH
	zipV1 := filepath.Join(dir, "pack-v1.zip")
	shaV1 := createFakePackZip(t, zipV1, "0.1.0", platformKey, "v1")
	rt.smokeVerifyFn = func(_ context.Context, _ resolvedPackLayout, _ string) error { return nil }
	rt.startPackFn = makeFakeStartFn(nil, "")

	if _, err := rt.InstallArchive(context.Background(), zipV1, shaV1); err != nil {
		t.Fatalf("install v1 failed: %v", err)
	}

	assetName := fmt.Sprintf("boundless-pack-0.2.0-%s-%s.zip", runtime.GOOS, runtime.GOARCH)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"tag_name": "v0.2.0",
			"body": "修复若干问题",
			"assets": [{"name": "` + assetName + `", "size": 2048, "browser_download_url": "https://example.invalid/p.zip"}]
		}`))
	}))
	defer srv.Close()
	t.Setenv("BOUNDLESS_RELEASE_API", srv.URL)

	snap, err := rt.CheckUpdate(context.Background(), true)
	if err != nil {
		t.Fatalf("CheckUpdate failed: %v", err)
	}
	if !snap.Update.HasUpdate || snap.Update.LatestVersion != "0.2.0" || snap.Update.Phase != UpdatePhaseAvailable {
		t.Fatalf("expected available update v0.2.0, got %+v", snap.Update)
	}

	// 跳过 v0.2.0 后，后台静默检查不再标记为 available
	if _, err = rt.SkipUpdateVersion(context.Background(), "0.2.0"); err != nil {
		t.Fatalf("SkipUpdateVersion failed: %v", err)
	}
	snap, err = rt.CheckUpdate(context.Background(), false)
	if err != nil {
		t.Fatalf("silent CheckUpdate failed: %v", err)
	}
	if snap.Update.Phase != UpdatePhaseIdle || snap.Update.SkippedVersion != "0.2.0" {
		t.Fatalf("expected skipped silent check to stay idle, got %+v", snap.Update)
	}

	// 崩溃恢复：若主目录丢失但 .backup 完整存在，recoverManagedDirIfNeeded 自动恢复
	backupDir := managedBackupDir(rt.managedDir)
	if err := os.Rename(rt.managedDir, backupDir); err != nil {
		t.Fatal(err)
	}
	recoverManagedDirIfNeeded(rt.managedDir)
	if meta := readPackMetadata(rt.managedDir); meta.Version != "0.1.0" {
		t.Fatalf("expected crash recovery from .backup to restore v0.1.0, got %+v", meta)
	}
}
