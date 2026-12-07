package automation

import (
	"context"
	"sync"
	"testing"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/ai/store"
	"mote/backend/internal/core/foundation"
)

type mockAutoPlugin struct {
	id string
}

func (m *mockAutoPlugin) Descriptor() spi.PlatformDescriptor {
	return spi.PlatformDescriptor{ID: m.id, DisplayName: "Nova", SupportsLive: true}
}
func (m *mockAutoPlugin) Init(_ spi.RuntimeServices) {}
func (m *mockAutoPlugin) ProjectAccount(acc spi.StoredAccount, _ int64) spi.AccountProjection {
	return spi.AccountProjection{ID: acc.ID, Platform: m.id, Title: acc.Identity, CanRefresh: true, CanSwitch: true}
}
func (m *mockAutoPlugin) ProjectSummary(accs []spi.StoredAccount, _ string, _ int64) spi.PlatformSummary {
	return spi.PlatformSummary{Platform: m.id, Total: len(accs)}
}
func (m *mockAutoPlugin) RefreshAccount(_ context.Context, _ spi.StoredAccount, _ bool) (spi.AccountMutation, error) {
	return spi.AccountMutation{}, nil
}
func (m *mockAutoPlugin) SwitchAccount(_ context.Context, _ spi.StoredAccount, _ spi.SwitchOptions) (spi.SwitchResult, error) {
	return spi.SwitchResult{}, nil
}
func (m *mockAutoPlugin) ImportLocal(_ context.Context, _ string) ([]spi.UpsertAccountCmd, error) {
	return nil, nil
}
func (m *mockAutoPlugin) ReconcileClient(_ context.Context, _ []spi.StoredAccount, _ string) (spi.ClientStatus, string) {
	return spi.ClientStatus{}, ""
}
func (m *mockAutoPlugin) ResolveExecutable(_ map[string]string) spi.ExecutableTarget {
	return spi.ExecutableTarget{}
}
func (m *mockAutoPlugin) StopClient(_ context.Context, _ string) error   { return nil }
func (m *mockAutoPlugin) LaunchClient(_ context.Context, _ string) error { return nil }

type mockAutoHost struct {
	mu        sync.Mutex
	plugins   map[string]spi.PlatformPlugin
	refreshed []string
	events    []spi.ProgressEvent
}

func (h *mockAutoHost) AllPlugins() []spi.PlatformPlugin {
	out := make([]spi.PlatformPlugin, 0, len(h.plugins))
	for _, p := range h.plugins {
		out = append(out, p)
	}
	return out
}
func (h *mockAutoHost) Plugin(id string) (spi.PlatformPlugin, bool) {
	p, ok := h.plugins[id]
	return p, ok
}
func (h *mockAutoHost) RefreshAccount(_ context.Context, platformID, accountID string, _ bool) error {
	h.mu.Lock()
	h.refreshed = append(h.refreshed, platformID+":"+accountID)
	h.mu.Unlock()
	return nil
}
func (h *mockAutoHost) SwitchAccount(_ context.Context, _ string, _ string, _ spi.SwitchOptions) (spi.SwitchResult, error) {
	return spi.SwitchResult{}, nil
}
func (h *mockAutoHost) NotifyPlatformChanged(_ string) {}
func (h *mockAutoHost) InvalidateReconcileCache()      {}
func (h *mockAutoHost) ReconcilePlatform(_ context.Context, _ string) {}
func (h *mockAutoHost) BroadcastProgress(ev spi.ProgressEvent) {
	h.mu.Lock()
	h.events = append(h.events, ev)
	h.mu.Unlock()
}

func TestLaunchPhasedRefreshDualTrackAndZeroTargets(t *testing.T) {
	repo, err := store.NewRepository(nil, nil)
	if err != nil {
		t.Fatalf("new repo: %v", err)
	}
	defer repo.Close()

	var wg sync.WaitGroup
	host := &mockAutoHost{plugins: map[string]spi.PlatformPlugin{"nova": &mockAutoPlugin{id: "nova"}}}
	env := &hostenv.Env{AppPaths: foundation.AppPaths{DataDir: t.TempDir()}, Isolated: true}
	coord := NewCoordinator(repo, env, host, context.Background(), &wg)

	// 1. 0 目标时立刻广播 completed，防止前端永久转圈
	coord.LaunchPhasedRefresh("refresh_all", nil, nil, false)
	host.mu.Lock()
	if len(host.events) != 1 || host.events[0].Status != "completed" || len(host.events[0].Tracks) != 2 {
		t.Fatalf("expected immediate dual-track completed on zero targets, got %+v", host.events)
	}
	host.events = nil
	host.mu.Unlock()

	// 2. 双轨顺序刷新：visible 先于 hidden，附带真实账号标签
	vis := []RefreshTarget{
		{Platform: "nova", AccountID: "v1", Label: "alice@nova.dev"},
		{Platform: "nova", AccountID: "v2", Label: "bob@nova.dev"},
	}
	hid := []RefreshTarget{
		{Platform: "nova", AccountID: "h1", Label: "carol@nova.dev"},
	}
	coord.LaunchPhasedRefresh("refresh_all", vis, hid, true)
	wg.Wait()

	host.mu.Lock()
	defer host.mu.Unlock()
	if len(host.refreshed) != 3 || host.refreshed[0] != "nova:v1" || host.refreshed[1] != "nova:v2" || host.refreshed[2] != "nova:h1" {
		t.Fatalf("expected strict visible->hidden refresh order, got %v", host.refreshed)
	}
	if len(host.events) < 4 {
		t.Fatalf("expected multiple dual-track progress events, got %d", len(host.events))
	}
	last := host.events[len(host.events)-1]
	if last.Status != "completed" || last.Completed != 3 || last.Total != 3 || len(last.Tracks) != 2 {
		t.Fatalf("unexpected final progress event: %+v", last)
	}
	if last.Tracks[0].Key != "visible" || last.Tracks[0].Status != "completed" || last.Tracks[0].Completed != 2 ||
		last.Tracks[1].Key != "hidden" || last.Tracks[1].Status != "completed" || last.Tracks[1].Completed != 1 {
		t.Fatalf("unexpected final tracks: %+v", last.Tracks)
	}
	sawVisibleLabel := false
	for _, ev := range host.events {
		if ev.ActiveTrack == "visible" && ev.CurrentLabel == "alice@nova.dev" {
			sawVisibleLabel = true
			break
		}
	}
	if !sawVisibleLabel {
		t.Fatalf("expected CurrentLabel alice@nova.dev in visible track progress events")
	}

	// 3. 0 可见 + 1 隐藏：visible 轨标 skipped，hidden 轨正常完成
	host.events = nil
	host.refreshed = nil
	host.mu.Unlock()
	coord.LaunchPhasedRefresh("refresh_all", nil, hid, false)
	wg.Wait()
	host.mu.Lock()
	if len(host.events) == 0 || host.events[len(host.events)-1].Tracks[0].Status != "skipped" || host.events[len(host.events)-1].Tracks[1].Status != "completed" {
		t.Fatalf("expected visible=skipped hidden=completed, got %+v", host.events)
	}
}

func TestRefreshActiveOnForegroundCooldownAndModeFlags(t *testing.T) {
	repo, err := store.NewRepository(nil, nil)
	if err != nil {
		t.Fatalf("new repo: %v", err)
	}
	defer repo.Close()
	ctx := context.Background()
	acc, _, err := repo.UpsertAccount(ctx, spi.UpsertAccountCmd{
		Platform: "nova", Identity: "active@nova.dev", SetActive: true,
	})
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}

	var wg sync.WaitGroup
	host := &mockAutoHost{plugins: map[string]spi.PlatformPlugin{"nova": &mockAutoPlugin{id: "nova"}}}
	env := &hostenv.Env{
		AppPaths:  foundation.AppPaths{DataDir: t.TempDir()},
		Isolated:  true,
		RiskGuard: hostenv.NewRiskGuardState(),
	}
	coord := NewCoordinator(repo, env, host, ctx, &wg)

	// 首次前台切回刷新命中激活账号
	if got := coord.RefreshActiveOnForeground(ctx, "all"); got != 1 {
		t.Fatalf("expected 1 refreshed on first foreground, got %d", got)
	}
	// 60s 冷却内二次切回跳过
	if got := coord.RefreshActiveOnForeground(ctx, "all"); got != 0 {
		t.Fatalf("expected 0 refreshed inside 60s cooldown, got %d", got)
	}
	host.mu.Lock()
	if len(host.refreshed) != 1 || host.refreshed[0] != "nova:"+acc.ID {
		t.Fatalf("unexpected refreshed list: %v", host.refreshed)
	}
	host.mu.Unlock()

	// 验证 remote_first 仍开启本地推算，仅 manual_only 强制关闭
	g := spi.DefaultGlobalAISettings()
	g.RefreshStrategy.Mode = "remote_first"
	_ = repo.SaveGlobalSettings(ctx, g)
	if !coord.isPlatformLiveProjectionEnabled(ctx, "nova") {
		t.Fatalf("remote_first must keep live projection enabled")
	}
	g.RefreshStrategy.Mode = "manual_only"
	_ = repo.SaveGlobalSettings(ctx, g)
	if coord.isPlatformLiveProjectionEnabled(ctx, "nova") {
		t.Fatalf("manual_only must disable live projection")
	}

	// 验证关闭 foregroundRefreshEnabled 时直接返回 0
	g = spi.DefaultGlobalAISettings()
	g.RefreshStrategy.ForegroundRefreshEnabled = false
	_ = repo.SaveGlobalSettings(ctx, g)
	time.Sleep(1 * time.Millisecond)
	if got := coord.RefreshActiveOnForeground(ctx, "nova"); got != 0 {
		t.Fatalf("expected 0 when foregroundRefreshEnabled=false, got %d", got)
	}
}

func TestAutoRefreshTenSecondsNormalizationAndRiskGuard(t *testing.T) {
	// 1. 兼容旧版 30m 配置
	legacy := spi.DefaultGlobalAISettings()
	legacy.RefreshStrategy.AutoRefreshMinutes = 30
	legacy.RefreshStrategy.AutoRefreshSeconds = 0
	spi.NormalizeGlobalAISettings(&legacy)
	if got := legacy.RefreshStrategy.AutoRefreshInterval(); got != 30*time.Minute {
		t.Fatalf("expected 30m legacy interval, got %v", got)
	}

	// 2. 10s 档位规范化并清零分钟字段避免歧义
	tenSec := spi.DefaultGlobalAISettings()
	tenSec.RefreshStrategy.Mode = "custom"
	tenSec.RefreshStrategy.AutoRefreshSeconds = 10
	tenSec.RefreshStrategy.AutoRefreshMinutes = 30
	spi.NormalizeGlobalAISettings(&tenSec)
	if tenSec.RefreshStrategy.AutoRefreshSeconds != 10 || tenSec.RefreshStrategy.AutoRefreshMinutes != 0 {
		t.Fatalf("expected normalized 10s / 0m, got %ds / %dm", tenSec.RefreshStrategy.AutoRefreshSeconds, tenSec.RefreshStrategy.AutoRefreshMinutes)
	}
	if got := tenSec.RefreshStrategy.AutoRefreshInterval(); got != 10*time.Second {
		t.Fatalf("expected 10s interval, got %v", got)
	}

	// 3. 小于 10s 的正秒数自动钳制至 10s
	tooSmall := spi.DefaultGlobalAISettings()
	tooSmall.RefreshStrategy.AutoRefreshSeconds = 3
	spi.NormalizeGlobalAISettings(&tooSmall)
	if tooSmall.RefreshStrategy.AutoRefreshSeconds != 10 {
		t.Fatalf("expected clamped 10s, got %d", tooSmall.RefreshStrategy.AutoRefreshSeconds)
	}

	// 4. RiskGuard 在 10s 巡检下放行 10s 节拍，但 429 风控退避仍然生效
	rg := hostenv.NewRiskGuardState()
	t0 := time.Now()
	rg.MarkAutoRefreshAttempt("nova", "a1", t0)
	if ok, reason := rg.CanAutoRefreshAccountWithMinInterval("nova", "a1", t0.Add(5*time.Second), 9*time.Second); ok || reason != "min_interval" {
		t.Fatalf("expected blocked at 5s inside 9s floor, got ok=%v reason=%q", ok, reason)
	}
	if ok, reason := rg.CanAutoRefreshAccountWithMinInterval("nova", "a1", t0.Add(10*time.Second), 9*time.Second); !ok {
		t.Fatalf("expected allowed at 10s with 9s floor, got reason=%q", reason)
	}
	rg.RecordRateLimitOrRisk("nova", "a1", 2*time.Minute, "nova_429", false)
	if ok, reason := rg.CanAutoRefreshAccountWithMinInterval("nova", "a1", time.Now().Add(10*time.Second), 9*time.Second); ok || reason != "nova_429" {
		t.Fatalf("expected 429 backoff to still block 10s patrol, got ok=%v reason=%q", ok, reason)
	}
}

func TestBatchRefreshExecutesImmediatelyWithoutJitterDelay(t *testing.T) {
	repo, err := store.NewRepository(nil, nil)
	if err != nil {
		t.Fatalf("new repo: %v", err)
	}
	defer repo.Close()

	var wg sync.WaitGroup
	host := &mockAutoHost{plugins: map[string]spi.PlatformPlugin{"nova": &mockAutoPlugin{id: "nova"}}}
	// Isolated=false 才会触发真实 SleepWithJitter；若 batch_refresh 误加 250~600ms 抖动，4 个账号必超 750ms
	env := &hostenv.Env{AppPaths: foundation.AppPaths{DataDir: t.TempDir()}, Isolated: false}
	coord := NewCoordinator(repo, env, host, context.Background(), &wg)

	targets := []RefreshTarget{
		{Platform: "nova", AccountID: "a1", Label: "a1"},
		{Platform: "nova", AccountID: "a2", Label: "a2"},
		{Platform: "nova", AccountID: "a3", Label: "a3"},
		{Platform: "nova", AccountID: "a4", Label: "a4"},
	}
	start := time.Now()
	coord.LaunchAsyncRefreshTargets("batch_refresh", targets, true)
	wg.Wait()
	elapsed := time.Since(start)

	if elapsed >= 200*time.Millisecond {
		t.Fatalf("expected batch_refresh to execute immediately without jitter delay, took %v", elapsed)
	}
	host.mu.Lock()
	defer host.mu.Unlock()
	if len(host.refreshed) != 4 {
		t.Fatalf("expected 4 refreshed accounts, got %v", host.refreshed)
	}
}
