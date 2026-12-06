package hostenv

import (
	"context"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestMemoryCredentialStoreRoundtrip(t *testing.T) {
	store := NewMemoryCredentialStore()
	if _, ok, err := store.Read("missing"); err != nil || ok {
		t.Fatalf("expected missing entry, ok=%v err=%v", ok, err)
	}
	if err := store.Write("gemini:antigravity", "user", []byte("secret-bytes")); err != nil {
		t.Fatalf("write failed: %v", err)
	}
	raw, ok, err := store.Read("gemini:antigravity")
	if err != nil || !ok || string(raw) != "secret-bytes" {
		t.Fatalf("read mismatch: raw=%q ok=%v err=%v", string(raw), ok, err)
	}
	if err := store.Delete("gemini:antigravity"); err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	if _, ok, _ := store.Read("gemini:antigravity"); ok {
		t.Fatalf("expected deleted entry to be gone")
	}
}

func TestAccountRefreshFlightDeduplicatesConcurrentCalls(t *testing.T) {
	flight := NewAccountRefreshFlight()
	var runs int32
	var wg sync.WaitGroup
	gate := make(chan struct{})

	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = flight.Do(context.Background(), "codex:acc1", func() error {
				atomic.AddInt32(&runs, 1)
				<-gate
				return nil
			})
		}()
	}
	time.Sleep(25 * time.Millisecond)
	close(gate)
	wg.Wait()

	if got := atomic.LoadInt32(&runs); got != 1 {
		t.Fatalf("expected singleflight to run fn once, ran %d times", got)
	}
}

func TestRiskGuardCooldownAndBackoff(t *testing.T) {
	rg := NewRiskGuardState()
	now := time.Now()
	if ok, _ := rg.CanAutoRefreshAccount("codex", "a1", now); !ok {
		t.Fatal("expected fresh account allowed")
	}
	rg.MarkAutoRefreshAttempt("codex", "a1", now)
	if ok, reason := rg.CanAutoRefreshAccount("codex", "a1", now.Add(time.Minute)); ok || reason != "min_interval" {
		t.Fatalf("expected min_interval block, ok=%v reason=%q", ok, reason)
	}
	backoff := rg.RecordRateLimitOrRisk("codex", "a1", 0, "codex_429", true)
	if backoff < 2*time.Minute {
		t.Fatalf("expected >=2m backoff, got %v", backoff)
	}
	if ok, _ := rg.CanForegroundRefreshAccount("codex", "a2", now.Add(time.Second)); ok {
		t.Fatal("expected platform-wide backoff to block sibling account")
	}
	rg.ClearAccountBackoff("codex", "a1")
	if ok, _ := rg.CanForegroundRefreshAccount("codex", "a2", now.Add(time.Second)); !ok {
		t.Fatal("expected clear backoff to lift block")
	}

	h := http.Header{}
	h.Set("Retry-After", "90")
	if d := ParseRetryAfterDuration(h); d != 90*time.Second {
		t.Fatalf("expected 90s retry-after, got %v", d)
	}
	if !IsExplicitCodexDeviceLimitMessage([]byte(`{"error":{"message":"Device limit reached"}}`)) {
		t.Fatal("expected explicit device limit detection")
	}
	if IsExplicitCodexDeviceLimitMessage([]byte(`{"error":{"message":"Device limit reached for workspace"}}`)) {
		t.Fatal("must not false-positive on extended message")
	}
}
