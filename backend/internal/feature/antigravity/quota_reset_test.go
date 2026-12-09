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
