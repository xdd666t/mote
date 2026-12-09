package antigravity

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
)

func TestAntigravityWeeklyExhaustedGatingAndForbiddenNoRestore(t *testing.T) {
	nowMs := int64(1_800_000_000_000)

	// 1. isForbidden 绝不在本地把过期桶恢复为 100%
	qForb := &Quota{
		IsForbidden: true,
		Buckets: []QuotaBucket{
			{Key: "gemini:5h", Group: "gemini", Period: "5h", Percentage: 0, ResetAt: nowMs - 10_000, Exhausted: true},
			{Key: "gemini:weekly", Group: "gemini", Period: "weekly", Percentage: 0, ResetAt: nowMs - 10_000, Exhausted: true},
		},
	}
	effForb := computeEffectiveAntigravityBuckets(qForb, nowMs, false)
	if effForb[0].Percentage != 0 || effForb[1].Percentage != 0 {
		t.Fatalf("expected forbidden buckets never locally restored, got %+v", effForb)
	}

	// 2. 同组 weekly 耗尽且未到期时，阻止已到期的 5h 本地回弹为 100%
	qBlocked := &Quota{
		Buckets: []QuotaBucket{
			{Key: "claude:5h", Group: "claude", Period: "5h", Percentage: 0, ResetAt: nowMs - 60_000, Exhausted: true},
			{Key: "claude:weekly", Group: "claude", Period: "weekly", Percentage: 0, ResetAt: nowMs + 86_400_000, Exhausted: true},
		},
	}
	effBlocked := computeEffectiveAntigravityBuckets(qBlocked, nowMs, false)
	if effBlocked[0].Percentage != 0 {
		t.Fatalf("expected 5h blocked at 0%% while weekly is active-exhausted, got %d%%", effBlocked[0].Percentage)
	}

	// 3. 同组耗尽 weekly 到期恢复后，同步解除无 ResetAt 的被阻断 5h 桶
	qUnblocked := &Quota{
		Buckets: []QuotaBucket{
			{Key: "claude:5h", Group: "claude", Period: "5h", Percentage: 0, ResetAt: 0, Exhausted: true},
			{Key: "claude:weekly", Group: "claude", Period: "weekly", Percentage: 0, ResetAt: nowMs - 60_000, Exhausted: true},
		},
	}
	effUnblocked := computeEffectiveAntigravityBuckets(qUnblocked, nowMs, false)
	if effUnblocked[0].Percentage != 100 || effUnblocked[1].Percentage != 100 {
		t.Fatalf("expected weekly expiry to unblock 5h without resetAt, got %+v", effUnblocked)
	}
}

func TestAntigravityLoopbackDebugPortPreservationAndStderrRedaction(t *testing.T) {
	if got := extractSafeLoopbackDebugArgs([]string{"Antigravity.exe", "--remote-debugging-port=9222", "--remote-debugging-address=127.0.0.1"}, true); len(got) != 2 || got[0] != "--remote-debugging-port=9222" {
		t.Fatalf("expected loopback port+address preserved, got %v", got)
	}
	if got := extractSafeLoopbackDebugArgs([]string{"Antigravity.exe", "--remote-debugging-port=0"}, true); len(got) != 1 || got[0] != "--remote-debugging-port=0" {
		t.Fatalf("expected ephemeral port=0 (agy-powertools) preserved, got %v", got)
	}
	if got := extractSafeLoopbackDebugArgs([]string{"Antigravity.exe", "--remote-debugging-port", "0"}, true); len(got) != 1 || got[0] != "--remote-debugging-port=0" {
		t.Fatalf("expected space-separated port 0 preserved, got %v", got)
	}
	if got := extractSafeLoopbackDebugArgs([]string{"Antigravity.exe", "--remote-debugging-port=-1"}, true); got != nil {
		t.Fatalf("expected negative debug port rejected, got %v", got)
	}
	if got := extractSafeLoopbackDebugArgs([]string{"Antigravity.exe", "--remote-debugging-address=127.0.0.1", "--remote-debugging-port=9222"}, true); got != nil {
		t.Fatalf("expected Composer temporary pair ignored on desktop, got %v", got)
	}
	if got := extractSafeLoopbackDebugArgs([]string{"Antigravity.exe", "--remote-debugging-port=9222", "--remote-debugging-address=0.0.0.0"}, true); got != nil {
		t.Fatalf("expected non-loopback address rejected, got %v", got)
	}
	if got := extractSafeLoopbackDebugArgs([]string{"Antigravity.exe", "--type=renderer", "--remote-debugging-port=9222"}, true); got != nil {
		t.Fatalf("expected child process ignored, got %v", got)
	}

	// stderr 脱敏与 auth required 检测
	_, cliErr := parseAgyCLIUsageOutput(nil, []byte("AGY_ERROR: failed via http://alice:secret@127.0.0.1:7890 with Bearer ya29.supersecrettoken12345"), false)
	if cliErr == nil || !cliErr.FallbackOK || strings.Contains(cliErr.Message, "secret") || strings.Contains(cliErr.Message, "ya29.") {
		t.Fatalf("expected redacted fallback error, got %+v", cliErr)
	}
	_, authErr := parseAgyCLIUsageOutput(nil, []byte("Error: authentication required, please login again"), false)
	if authErr == nil || authErr.Code != "ANTIGRAVITY_QUOTA_AUTH_REQUIRED" || authErr.FallbackOK {
		t.Fatalf("expected ANTIGRAVITY_QUOTA_AUTH_REQUIRED non-fallback, got %+v", authErr)
	}
	if formatAntigravityDisplayTier("ULTRA LITE") != "ULTRA 5X" || formatAntigravityDisplayTier("ULTRA") != "ULTRA 20X" {
		t.Fatalf("unexpected tier formatting: %q / %q", formatAntigravityDisplayTier("ULTRA LITE"), formatAntigravityDisplayTier("ULTRA"))
	}
}

func TestAntigravityReconcileInstanceWriteback(t *testing.T) {
	p, rt, _ := newTestAntigravityPlugin(t)
	ctx := context.Background()
	acc, _, err := rt.Repo.UpsertAccount(ctx, spi.UpsertAccountCmd{
		ID: "ag_wb_1", Platform: PlatformID, Identity: "alice@gmail.com",
		CredentialsSealed: p.sealCredentials(Credentials{AccessToken: "ya29.old", RefreshToken: "1//rt_old"}),
		Payload:           hostenv.MustMarshalJSON(Payload{TokenExpirySec: time.Now().Unix() + 100}),
	})
	if err != nil {
		t.Fatal(err)
	}

	prof := t.TempDir()
	tokPath := filepath.Join(prof, ".gemini", agFallbackFileName)
	_ = os.MkdirAll(filepath.Dir(tokPath), 0o700)

	// 1. 跨号邮箱不得写回
	otherRaw, _ := json.Marshal(map[string]any{
		"id_token_email": "bob@gmail.com",
		"token": map[string]any{
			"access_token": "ya29.other", "refresh_token": "1//rt_other",
			"expiry": time.Now().Add(time.Hour).UTC().Format(time.RFC3339),
		},
	})
	_ = os.WriteFile(tokPath, otherRaw, 0o600)
	if p.ReconcileInstanceWriteback(ctx, prof, acc) {
		t.Fatalf("expected cross-account email writeback rejected")
	}

	// 2. 同账号续期 token 正确写回
	sameRaw, _ := json.Marshal(map[string]any{
		"id_token_email": "alice@gmail.com",
		"token": map[string]any{
			"access_token": "ya29.new", "refresh_token": "1//rt_new",
			"expiry": time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339),
		},
	})
	_ = os.WriteFile(tokPath, sameRaw, 0o600)
	if !p.ReconcileInstanceWriteback(ctx, prof, acc) {
		t.Fatalf("expected same-account rotated token writeback to succeed")
	}
	got, ok, _ := rt.Repo.GetAccount(ctx, PlatformID, acc.ID)
	if !ok || p.openCredentials(got).AccessToken != "ya29.new" || p.openCredentials(got).RefreshToken != "1//rt_new" {
		t.Fatalf("expected persisted rotated creds, got %+v", p.openCredentials(got))
	}
}

type agRecordingLauncher struct {
	hostenv.NoopClientLauncher
	lastExe  string
	lastArgs []string
}

func (l *agRecordingLauncher) LaunchDetachedWithEnv(exe string, args []string, _ []string, _ string) (int, error) {
	l.lastExe = exe
	l.lastArgs = append([]string(nil), args...)
	return 4242, nil
}

func TestAntigravityLaunchInjectsPowertoolsDebugPortWhenActive(t *testing.T) {
	p, rt, root := newTestAntigravityPlugin(t)
	rec := &agRecordingLauncher{}
	p.svc.Host.(*hostenv.Env).ProcLauncher = rec

	fakeExe := filepath.Join(root, "Antigravity.exe")
	if err := os.WriteFile(fakeExe, []byte("stub"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	gs := rt.Repo.GetGlobalSettings(ctx)
	gs.CustomClientPaths = map[string]string{PlatformID: fakeExe}
	if err := rt.Repo.SaveGlobalSettings(ctx, gs); err != nil {
		t.Fatal(err)
	}

	// 1. 未安装 agy-powertools 时不注入调试参数
	if err := p.LaunchClient(ctx, "desktop"); err != nil {
		t.Fatalf("LaunchClient without powertools: %v", err)
	}
	if len(rec.lastArgs) != 0 {
		t.Fatalf("expected no debug args without powertools, got %v", rec.lastArgs)
	}

	// 2. 安装 agy-powertools 且默认启用时，冷启动/重启均自动补齐 --remote-debugging-port=0
	pluginDir := filepath.Join(root, ".gemini", "config", "plugins", "agy-powertools")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(`{"name":"agy-powertools"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := p.LaunchClient(ctx, "desktop"); err != nil {
		t.Fatalf("LaunchClient with powertools: %v", err)
	}
	if len(rec.lastArgs) != 1 || rec.lastArgs[0] != "--remote-debugging-port=0" {
		t.Fatalf("expected [--remote-debugging-port=0], got %v", rec.lastArgs)
	}

	// 2b. 通过 SwitchAccount 冷启动重启 Antigravity（且原进程未运行时），同样应自动注入 --remote-debugging-port=0
	rec.lastArgs = nil
	swAcc, _, err := rt.Repo.UpsertAccount(ctx, spi.UpsertAccountCmd{
		ID:       "ag_pt_sw",
		Platform: PlatformID,
		Identity: "powertools@gmail.com",
		CredentialsSealed: p.sealCredentials(Credentials{
			AccessToken:  "ya29.fresh",
			RefreshToken: "1//rt_fresh",
		}),
		Payload: hostenv.MustMarshalJSON(Payload{TokenExpirySec: time.Now().Unix() + 3600}),
	})
	if err != nil {
		t.Fatal(err)
	}
	swRes, err := p.SwitchAccount(ctx, swAcc, spi.SwitchOptions{Target: "desktop"})
	if err != nil {
		t.Fatalf("SwitchAccount with powertools: %v", err)
	}
	if !swRes.Restarted || len(rec.lastArgs) != 1 || rec.lastArgs[0] != "--remote-debugging-port=0" {
		t.Fatalf("expected SwitchAccount to restart with [--remote-debugging-port=0], got restarted=%v args=%v warn=%q", swRes.Restarted, rec.lastArgs, swRes.RestartWarn)
	}

	// 3. 若已捕获到合法调试端口，保持原参数不重复追加
	if err := p.launchClientWithArgs(ctx, "desktop", []string{"--remote-debugging-port=9222"}); err != nil {
		t.Fatalf("launchClientWithArgs preserved: %v", err)
	}
	if len(rec.lastArgs) != 1 || rec.lastArgs[0] != "--remote-debugging-port=9222" {
		t.Fatalf("expected preserved port 9222 without duplicate, got %v", rec.lastArgs)
	}

	// 4. ide / cli 目标不受影响
	if got := p.resolveLaunchDebugArgs("ide", nil); len(got) != 0 {
		t.Fatalf("expected ide target not to inject powertools arg, got %v", got)
	}

	// 5. 在 plugin_data/agy-powertools/settings.json 禁用时不注入
	settingsPath := filepath.Join(root, ".gemini", "antigravity", "plugin_data", "agy-powertools", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settingsPath, []byte(`{"enabled":false}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := p.LaunchClient(ctx, "desktop"); err != nil {
		t.Fatalf("LaunchClient with disabled settings: %v", err)
	}
	if len(rec.lastArgs) != 0 {
		t.Fatalf("expected no debug args when powertools settings disabled, got %v", rec.lastArgs)
	}

	// 6. 重新启用 settings.json 但在 config.json 中禁用插件时不注入
	if err := os.WriteFile(settingsPath, []byte(`{"enabled":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(root, ".gemini", "config", "config.json")
	if err := os.WriteFile(configPath, []byte(`{"plugins":{"agy-powertools":{"enabled":false}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := p.LaunchClient(ctx, "desktop"); err != nil {
		t.Fatalf("LaunchClient with disabled config.json: %v", err)
	}
	if len(rec.lastArgs) != 0 {
		t.Fatalf("expected no debug args when config.json disables powertools, got %v", rec.lastArgs)
	}
}
