package systools

import (
	"context"
	"encoding/json"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"mote/backend/internal/core/contract"
	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/persistence"
)

func TestHostsMigrationAndTaskbarPersistence(t *testing.T) {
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

	// 模拟老版本 sysgeek 存储的 Hosts 方案，验证 systools 自动无损迁移
	legacy := []HostsProfile{
		{ID: "hosts_legacy_1", Name: "本地开发", Content: "127.0.0.1 api.local", Enabled: true, UpdatedAt: 1000},
	}
	raw, _ := json.Marshal(legacy)
	if err = store.PutDocument(context.Background(), legacySysGeekNamespace, hostsProfilesKey, string(raw), 1000); err != nil {
		t.Fatal(err)
	}

	rt := NewRuntime(paths, store, nil, nil)
	defer func() { _ = rt.Shutdown(context.Background()) }()

	snap := rt.HostsSnapshot()
	if len(snap.Profiles) != 1 || snap.Profiles[0].Name != "本地开发" {
		t.Fatalf("expected migrated legacy hosts profile, got %+v", snap.Profiles)
	}

	// 验证任务栏配置持久化
	cfg := contract.DefaultTaskbarMonitorConfig()
	cfg.Enabled = true
	cfg.Style = "trio"
	cfg.Dock = "tray-left"
	cfg.OffsetX = 24
	if _, err = rt.SetTaskbarConfig(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}

	rt2 := NewRuntime(paths, store, nil, nil)
	defer func() { _ = rt2.Shutdown(context.Background()) }()
	got := rt2.TaskbarState().Config
	if !got.Enabled || got.Dock != "tray-left" || got.OffsetX != 24 {
		t.Fatalf("taskbar config not persisted: %+v", got)
	}
}

func TestLiveMetricsSampling(t *testing.T) {
	c := newMetricsCollector()
	_ = c.Sample("")
	time.Sleep(220 * time.Millisecond)
	s := c.Sample("")
	if s.TimestampMs <= 0 {
		t.Fatalf("invalid timestamp: %+v", s)
	}
	if runtime.GOOS == "windows" {
		if s.MemTotalMB == 0 || s.MemPercent <= 0 {
			t.Fatalf("expected real Windows memory stats, got %+v", s)
		}
		if len(c.ListAdapters()) == 0 {
			t.Fatalf("expected at least one network adapter on Windows")
		}
	}
}
