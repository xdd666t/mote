package aihub

import (
	"bytes"
	"context"
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestQoderStrictChannelIsolation(t *testing.T) {
	cnInfo := map[string]any{"login_source": "qoder_cn"}
	globalInfo := map[string]any{"login_source": "qoder"}

	if err := validateQoderChannelMarker(cnInfo, nil, QoderChannelCN); err != nil {
		t.Fatalf("expected cn marker on cn channel ok, got %v", err)
	}
	if err := validateQoderChannelMarker(cnInfo, nil, QoderChannelGlobal); err == nil || !strings.Contains(err.Error(), qoderPlatformMismatchErr) {
		t.Fatalf("expected QODER_PLATFORM_MISMATCH for cn->global, got %v", err)
	}
	if err := validateQoderChannelMarker(globalInfo, nil, QoderChannelCN); err == nil || !strings.Contains(err.Error(), qoderPlatformMismatchErr) {
		t.Fatalf("expected QODER_PLATFORM_MISMATCH for global->cn, got %v", err)
	}

	rt, _, cleanup := newFourPlatformTestRuntime(t)
	defer cleanup()
	ctx := context.Background()

	rawCN := `{"token":"tok_cn_1","email":"a@qoder.cn","user":{"id":"u1","login_source":"qoder_cn"}}`
	if _, _, err := rt.importQoderTokens(ctx, rawCN, QoderChannelGlobal); err == nil || !strings.Contains(err.Error(), qoderPlatformMismatchErr) {
		t.Fatalf("expected cross-channel importQoderTokens blocked with QODER_PLATFORM_MISMATCH, got %v", err)
	}
	added, updated, err := rt.importQoderTokens(ctx, rawCN, QoderChannelCN)
	snap := rt.Snapshot()
	if err != nil || added+updated != 1 || len(snap.QoderAccounts) != 1 || snap.QoderAccounts[0].Channel != QoderChannelCN {
		t.Fatalf("expected valid CN import, added=%d updated=%d err=%v", added, updated, err)
	}
}

func TestQoderCLICryptoAndV10Roundtrip(t *testing.T) {
	cliDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(cliDir, "machine_id"), []byte("test-machine-id-987654"), 0o600); err != nil {
		t.Fatalf("write machine_id: %v", err)
	}
	plain := []byte(`{"token":"cli_secret_token","refreshToken":"cli_refresh_token"}`)
	enc, err := qoderEncryptCLIBytes(cliDir, plain)
	if err != nil {
		t.Fatalf("encrypt CLI bytes failed: %v", err)
	}
	if bytes.Contains(enc, []byte("cli_secret_token")) {
		t.Fatalf("CLI ciphertext leaked plaintext")
	}
	dec, err := qoderDecryptCLIBytes(cliDir, enc)
	if err != nil {
		t.Fatalf("decrypt CLI bytes failed: %v", err)
	}
	if !bytes.Equal(dec, plain) {
		t.Fatalf("CLI roundtrip mismatch: got %q want %q", dec, plain)
	}

	key := make([]byte, 32)
	_, _ = rand.Read(key)
	v10Enc, err := qoderEncryptV10WithKey(key, plain)
	if err != nil {
		t.Fatalf("encrypt v10 failed: %v", err)
	}
	if !bytes.HasPrefix(v10Enc, []byte("v10")) {
		t.Fatalf("expected v10 prefix")
	}
	v10Dec, err := qoderDecryptV10WithKey(key, v10Enc)
	if err != nil || !bytes.Equal(v10Dec, plain) {
		t.Fatalf("v10 roundtrip mismatch: err=%v dec=%q", err, v10Dec)
	}
}

func TestQoderQuotaEnvelopeAndSentinelExpiry(t *testing.T) {
	// Ratio (0..1) + 9999-12-31 sentinel expiry -> expiresAt should be 0
	usageRatio := map[string]any{
		"qoderUsage": map[string]any{
			"userQuota": map[string]any{
				"used":       float64(25),
				"total":      float64(100),
				"percentage": 0.25,
			},
			"addOnQuota": map[string]any{
				"used":       float64(10),
				"total":      float64(50),
				"percentage": float64(20),
			},
			"totalUsagePercentage": 0.25,
			"expiresAt":            "9999-12-31T23:59:59Z",
		},
	}
	plan := map[string]any{
		"plan_tier_name": "PRO",
	}
	q := parseQoderQuota(nil, plan, usageRatio, "")
	if !q.HasUsage || q.TotalUsagePercent != 25 || q.RemainingPercent != 75 {
		t.Fatalf("expected 25%% used / 75%% remaining, got %+v", q)
	}
	if !q.UserQuota.Present || q.UserQuota.Remaining != 75 || q.UserQuota.Percentage != 25 {
		t.Fatalf("userQuota mismatch: %+v", q.UserQuota)
	}
	if !q.AddOnQuota.Present || q.AddOnQuota.Remaining != 40 || q.AddOnQuota.Percentage != 20 {
		t.Fatalf("addOnQuota mismatch: %+v", q.AddOnQuota)
	}
	if q.ExpiresAt != 0 {
		t.Fatalf("expected 9999-12-31 sentinel cleared to 0, got %d", q.ExpiresAt)
	}
	entQ := parseQoderQuota(nil, plan, map[string]any{"displayMode": "enterprise"}, "")
	if !entQ.IsEnterpriseManaged {
		t.Fatalf("expected displayMode=enterprise -> IsEnterpriseManaged=true")
	}
}

func TestQoderCNCheckinIdempotent409And401AutoRenew(t *testing.T) {
	rt, _, cleanup := newFourPlatformTestRuntime(t)
	defer cleanup()
	ctx := context.Background()

	var campaignHits int32
	var claimHits int32
	var renewHits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/v1/deviceToken/"):
			atomic.AddInt32(&renewHits, 1)
			_, _ = w.Write([]byte(`{"device_token":"qoder_fresh_tok","refresh_token":"qoder_fresh_rt"}`))
		case r.URL.Path == "/sash/api/v1/me/campaigns":
			hit := atomic.AddInt32(&campaignHits, 1)
			if hit == 1 && r.Header.Get("Authorization") == "Bearer qoder_expired_tok" {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":"expired"}`))
				return
			}
			_, _ = w.Write([]byte(`{"campaigns":[{"campaignId":"camp_1","campaignKey":"daily_cn_1","actionType":"CLAIM_BENEFIT","claimStatus":"CLAIMABLE","benefit":{"amount":30,"validity":{"mode":"RELATIVE_DAYS","days":7}}}]}`))
		case strings.HasSuffix(r.URL.Path, "/claim"):
			hit := atomic.AddInt32(&claimHits, 1)
			if hit == 1 {
				w.WriteHeader(http.StatusConflict)
				_, _ = w.Write([]byte(`{"message":"already claimed"}`))
				return
			}
			_, _ = w.Write([]byte(`{"code":0}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	rt.providers.Qoder.CNAPIBase = srv.URL

	globalAcc, _ := rt.upsertQoderAccount(ctx, qoderUpsertInput{
		Email: "intl@qoder.com", UserID: "q_intl", Channel: QoderChannelGlobal, AccessToken: "tok_intl",
	})
	if _, _, err := rt.PerformQoderCheckin(ctx, globalAcc.ID); err == nil {
		t.Fatalf("expected global qoder checkin to be rejected")
	}

	cnAcc, _ := rt.upsertQoderAccount(ctx, qoderUpsertInput{
		Email:        "cn@qoder.cn",
		UserID:       "q_cn_1",
		Channel:      QoderChannelCN,
		AccessToken:  "qoder_expired_tok",
		RefreshToken: "qoder_old_rt",
	})
	_, st, err := rt.PerformQoderCheckin(ctx, cnAcc.ID)
	if err != nil {
		t.Fatalf("expected 401 auto-renew + 409 idempotent checkin to succeed, got %v", err)
	}
	if !st.CheckedInToday {
		t.Fatalf("expected CheckedInToday=true, got %+v", st)
	}
	if atomic.LoadInt32(&renewHits) < 1 {
		t.Fatalf("expected 401 to trigger token renewal")
	}
}
