package engines

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"mote/backend/internal/core/foundation"
	netutil "mote/backend/internal/core/http"
	"mote/backend/internal/core/jobs"
	"mote/backend/internal/core/logging"
	"mote/backend/internal/core/persistence"
)

func TestEngineHubProbeAndBindCustomPath(t *testing.T) {
	dir := t.TempDir()
	paths, err := foundation.ResolveAppPaths(filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	store, err := persistence.OpenStore(paths.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	httpClient := netutil.NewClient(0)
	defer httpClient.CloseIdleConnections()
	jobMgr := jobs.NewManager(store, 2, nil)
	defer func() { _ = jobMgr.Shutdown(context.Background()) }()

	rt := NewRuntime(paths, store, httpClient, jobMgr, logging.NewLogger(100), nil, nil)
	snap := rt.Snapshot()
	if snap.TotalCount < 10 {
		t.Fatalf("expected full engine catalog, got %d", snap.TotalCount)
	}

	// 内置引擎（pdfcpu / age）必须默认处于 builtin 就绪态
	builtinReady := 0
	for _, e := range snap.Engines {
		if e.Spec.Tier == "builtin" && e.Status == "builtin" {
			builtinReady++
		}
	}
	if builtinReady < 2 {
		t.Fatalf("expected >=2 builtin engines ready, got %d", builtinReady)
	}

	// 绑定自定义本机可执行路径必须立即生效并持久化
	fakeBin := filepath.Join(dir, "cli-proxy-api.exe")
	if err = os.WriteFile(fakeBin, []byte("stub"), 0o755); err != nil {
		t.Fatal(err)
	}
	updated, err := rt.BindCustomPath(context.Background(), "cliproxyapi", fakeBin)
	if err != nil {
		t.Fatalf("BindCustomPath failed: %v", err)
	}
	resolved, ok := rt.ResolveBinary("cliproxyapi")
	if !ok || resolved != fakeBin {
		t.Fatalf("expected resolved binary %q, got %q (ok=%v)", fakeBin, resolved, ok)
	}
	if updated.ReadyCount < snap.ReadyCount {
		t.Fatalf("ready count should not drop after bind")
	}
}
