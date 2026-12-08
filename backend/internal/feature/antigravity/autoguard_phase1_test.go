package antigravity

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/process"
)

func TestAntigravityAutoVerifyBypassesCacheAndSkipsCreditsSubprocess(t *testing.T) {
	p, _, root := newTestAntigravityPlugin(t)
	ctx := context.Background()

	fakeBin := filepath.Join(root, "agy.exe")
	_ = os.WriteFile(fakeBin, []byte("fake"), 0o755)
	p.AgyBinaryOverride = fakeBin

	var usageCalls atomic.Int32
	var creditsCalls atomic.Int32
	p.AgyRunner = func(_ context.Context, _ string, args []string, workDir string, _ []string, _ []string) (process.CaptureResult, error) {
		if len(args) > 0 && args[0] == "--version" {
			return process.CaptureResult{ExitCode: 0, Stdout: []byte("agy 1.5.25\n")}, nil
		}
		if len(args) > 0 && args[0] == "usage" {
			usageCalls.Add(1)
			logPath := filepath.Join(workDir, ".gemini", "antigravity-cli", "cli.log")
			_ = os.WriteFile(logPath, []byte("composite_token_storage.go:12 Using file-based token storage\nserver_oauth.go:99 applyAuthResult: email=fast@gmail.com\n"), 0o600)
			out := `{"status":"SUCCESS","command":{"name":"/usage","data":{"groups":[{"buckets":[{"id":"gemini-5h","window":"5h","remaining_fraction":0.10,"reset_time":"2099-01-01T00:00:00Z"}]}]}}}`
			return process.CaptureResult{ExitCode: 0, Stdout: []byte(out)}, nil
		}
		if len(args) > 1 && args[1] == "/credits" {
			creditsCalls.Add(1)
			return process.CaptureResult{ExitCode: 0, Stdout: []byte(`{"credits":500}`)}, nil
		}
		return process.CaptureResult{ExitCode: 1}, nil
	}

	sealed := p.sealCredentials(Credentials{AccessToken: "ya29.ok", RefreshToken: "1//ref"})
	acc := spi.StoredAccount{
		ID: "ag_fast", Platform: PlatformID, Identity: "fast@gmail.com",
		CredentialsSealed: sealed,
		Quota: hostenv.MustMarshalJSON(Quota{
			SubscriptionTier: "PRO",
			Credits:          []Credit{{CreditType: "AI_CREDITS", Amount: "888"}},
			Buckets:          []QuotaBucket{{Key: "gemini:5h", Group: "gemini", Period: "5h", Percentage: 50}},
		}),
	}

	// 1. 预置 5s 前的 60s 内存缓存，普通 force=false 命中缓存（usageCalls == 0）
	p.cacheMu.Lock()
	p.qCache[acc.Identity] = cachedQuota{
		UpdatedAt: time.Now().Add(-5 * time.Second),
		Quota: &Quota{
			SubscriptionTier: "PRO",
			Buckets:          []QuotaBucket{{Key: "gemini:5h", Group: "gemini", Period: "5h", Percentage: 50}},
		},
	}
	p.cacheMu.Unlock()

	if _, err := p.RefreshAccount(ctx, acc, false); err != nil {
		t.Fatalf("cached refresh failed: %v", err)
	}
	if usageCalls.Load() != 0 {
		t.Fatalf("expected non-verify refresh to hit agCacheTTL, usageCalls=%d", usageCalls.Load())
	}

	// 2. 带 spi.WithAutoVerifyRefresh(ctx) 必须穿透 60s 缓存直接调用 agy usage，且跳过 /credits 子进程并保留旧 Credits
	mut, err := p.RefreshAccount(spi.WithAutoVerifyRefresh(ctx), acc, false)
	if err != nil {
		t.Fatalf("auto-verify refresh failed: %v", err)
	}
	if usageCalls.Load() != 1 {
		t.Fatalf("expected auto-verify to bypass 60s cache and invoke agy usage once, got %d", usageCalls.Load())
	}
	if creditsCalls.Load() != 0 {
		t.Fatalf("expected auto-verify to skip slow /credits subprocess, got %d calls", creditsCalls.Load())
	}
	qAfter, ok := hostenv.UnmarshalJSON[Quota](mut.Quota)
	if !ok || len(qAfter.Buckets) == 0 || qAfter.Buckets[0].Percentage != 10 {
		t.Fatalf("expected fresh 10%% quota after auto-verify, got %+v", qAfter)
	}
	if len(qAfter.Credits) == 0 || qAfter.Credits[0].Amount != "888" {
		t.Fatalf("expected prior credits preserved on auto-verify, got %+v", qAfter.Credits)
	}
}

func TestAntigravityTaskAutoResumeCaptureAndDispatch(t *testing.T) {
	p, _, root := newTestAntigravityPlugin(t)
	ctx := context.Background()

	convDir := filepath.Join(root, ".gemini", "antigravity", "conversations")
	_ = os.MkdirAll(convDir, 0o700)
	dbFile := filepath.Join(convDir, "conv-ag-99.db")
	_ = os.WriteFile(dbFile, []byte("placeholder"), 0o600)

	captured, ok := p.CaptureActiveTaskContext(ctx, time.Now().UnixMilli())
	if !ok || captured == nil || captured.SessionID != "conv-ag-99" {
		t.Fatalf("expected captured conv-ag-99, got ok=%v ctx=%+v", ok, captured)
	}

	fakeBin := filepath.Join(root, "agy.exe")
	_ = os.WriteFile(fakeBin, []byte("fake"), 0o755)
	p.AgyBinaryOverride = fakeBin
	var gotArgs []string
	p.TaskResumeRunner = func(_ context.Context, _ string, args []string, _ string) (string, error) {
		gotArgs = append([]string(nil), args...)
		return "PID=777", nil
	}

	res := p.ResumeInterruptedTask(ctx, captured, spi.TaskResumeOptions{Mode: spi.TaskResumeModeAuto})
	if !res.Succeeded || res.Mode != "direct_resume" || len(gotArgs) < 4 || gotArgs[0] != "--resume" || gotArgs[1] != "conv-ag-99" {
		t.Fatalf("expected agy --resume direct_resume, got res=%+v args=%v", res, gotArgs)
	}

	resHandoff := p.ResumeInterruptedTask(ctx, captured, spi.TaskResumeOptions{Mode: spi.TaskResumeModeHandoffOnly})
	if !resHandoff.Succeeded || resHandoff.Mode != "handoff_relay" || len(gotArgs) < 2 || gotArgs[0] != "-p" {
		t.Fatalf("expected agy -p handoff_relay, got res=%+v args=%v", resHandoff, gotArgs)
	}
}
