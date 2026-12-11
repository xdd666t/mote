package geminidesktop

import (
	"bytes"
	"compress/gzip"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mote/backend/internal/ai/hostenv"
	airuntime "mote/backend/internal/ai/runtime"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/persistence"
)

func TestGeminiGRPCFallbackAndField21And403NonReauth(t *testing.T) {
	// GetUsageInfo with empty tier (field 2 absent) and GetUserStatus with workspace=true + field 21 = 3 (Ultra)
	usagePayload := []byte{}
	// field 2 (wire 2): { field 1 = 1 } => 0x12 0x02 0x08 0x01; field 21 (wire 0): (21<<3)|0 = 0xa8 0x01, value 3 => 0x03
	statusPayload := []byte{0x12, 0x02, 0x08, 0x01, 0xa8, 0x01, 0x03}

	var gzipBuf bytes.Buffer
	gw := gzip.NewWriter(&gzipBuf)
	_, _ = gw.Write(statusPayload)
	_ = gw.Close()
	gzipFramed := make([]byte, 5+gzipBuf.Len())
	gzipFramed[0] = 1
	gzipFramed[1] = byte(gzipBuf.Len() >> 24)
	gzipFramed[2] = byte(gzipBuf.Len() >> 16)
	gzipFramed[3] = byte(gzipBuf.Len() >> 8)
	gzipFramed[4] = byte(gzipBuf.Len())
	copy(gzipFramed[5:], gzipBuf.Bytes())

	mode := "grpc_fallback"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if mode == "forbidden" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/$rpc/") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.Header.Get("Content-Type") != "application/grpc+proto" {
			w.WriteHeader(http.StatusUnsupportedMediaType)
			return
		}
		w.Header().Set("grpc-status", "0")
		if strings.HasSuffix(r.URL.Path, "/GetUsageInfo") {
			_, _ = w.Write(frameGRPCMessage(usagePayload))
			return
		}
		if strings.HasSuffix(r.URL.Path, "/GetUserStatus") {
			w.Header().Set("grpc-encoding", "gzip")
			_, _ = w.Write(gzipFramed)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	dir := t.TempDir()
	vault, err := persistence.OpenSecretVault(filepath.Join(dir, "vault.key"))
	if err != nil {
		t.Fatal(err)
	}
	plug := New()
	plug.RobinOrigin = srv.URL
	rt, err := airuntime.NewRuntimeWithHome(dir, foundation.AppPaths{DataDir: dir}, nil, vault, nil, nil, plug)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { rt.Close() })

	acc := spi.StoredAccount{
		ID:                "gem_1",
		Platform:          PlatformID,
		Payload:           hostenv.MustMarshalJSON(Payload{Email: "u@example.com"}),
		CredentialsSealed: plug.sealCredentials(Credentials{AccessToken: "ya29.test"}),
	}
	mut, err := plug.RefreshAccount(context.Background(), acc, false)
	if err != nil {
		t.Fatalf("expected gRPC fallback refresh to succeed, got %v", err)
	}
	if !mut.TouchedRefreshed {
		t.Fatal("expected TouchedRefreshed=true")
	}
	q, ok := hostenv.UnmarshalJSON[Quota](mut.Quota)
	if !ok || q.UserTier != "Ultra" || q.UserTierCode != 3 || q.IsWorkspace == nil || !*q.IsWorkspace {
		t.Fatalf("expected field 21 Ultra + workspace=true, got %+v", q)
	}

	mode = "forbidden"
	mut403, err403 := plug.RefreshAccount(context.Background(), acc, false)
	if err403 == nil {
		t.Fatal("expected error on HTTP 403")
	}
	if mut403.RequiresReauth != nil && *mut403.RequiresReauth {
		t.Fatal("Gemini Desktop HTTP 403 must NOT set RequiresReauth=true")
	}
	if !mut403.TouchedRefreshed {
		t.Fatal("expected TouchedRefreshed=true on 403 error")
	}
}

func TestGeminiAllocateAliasVerifiesOwnership(t *testing.T) {
	root := t.TempDir()
	var keyBytes [32]byte
	copy(keyBytes[:], "0123456789abcdef0123456789abcdef")
	ks := Keystore{
		Keys: []KeyData{{ID: 1, Version: 1, Payload: keyBytes}},
	}
	otherRaw, err := EncryptAuthContainer(StoredCredentialData{
		GaiaID:       "gaia-other",
		Email:        "other@example.com",
		RefreshToken: "rt-other",
	}, ks)
	if err != nil {
		t.Fatal(err)
	}
	u0Dir := filepath.Join(root, "Data", "user0")
	if err := os.MkdirAll(u0Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(u0Dir, "auth"), otherRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	var cfg AccountConfig
	cfg.Select("user0")

	got := allocateAlias(cfg, "user0", root, ks, "me@example.com", "gaia-me")
	if got == "user0" {
		t.Fatal("allocateAlias must not overwrite alias owned by another GaiaID/email")
	}
	if got != "user1" {
		t.Fatalf("expected user1, got %q", got)
	}
}

func TestGeminiDesktopTierProjectionAndCockpitAliases(t *testing.T) {
	p := New()

	// 1. 未拉取配额 / 空套餐不得伪标 FREE，必须投影为 UNKNOWN
	unfetched := spi.StoredAccount{
		ID:       "gd_unknown",
		Platform: PlatformID,
		Identity: "u@gmail.com",
		Payload:  hostenv.MustMarshalJSON(Payload{Email: "u@gmail.com"}),
	}
	projUnknown := p.ProjectAccount(unfetched, 1_700_000_000_000)
	if projUnknown.PlanLabel != "UNKNOWN" || projUnknown.TierKey != "UNKNOWN" {
		t.Fatalf("expected empty tier to project UNKNOWN/UNKNOWN (not FREE), got PlanLabel=%q TierKey=%q", projUnknown.PlanLabel, projUnknown.TierKey)
	}

	// 2. Plus 必须保持 TierKey=PLUS（不能被 NormalizeTierKey 折叠为 PRO）
	plusAcc := spi.StoredAccount{
		ID:       "gd_plus",
		Platform: PlatformID,
		Identity: "plus@gmail.com",
		Quota:    hostenv.MustMarshalJSON(Quota{UserTier: "Plus", UserTierCode: 4}),
	}
	projPlus := p.ProjectAccount(plusAcc, 1_700_000_000_000)
	if projPlus.PlanLabel != "PLUS" || projPlus.TierKey != "PLUS" {
		t.Fatalf("expected Plus -> PLUS/PLUS, got PlanLabel=%q TierKey=%q", projPlus.PlanLabel, projPlus.TierKey)
	}

	// 3. 套餐别名映射（TIER1/TIER2/LITE_USER/BASIC_USER/TIER_NEON）与 ClaimImportItem plan_tier
	aliases := map[string]string{
		"TIER1":      "PRO",
		"TIER2":      "ULTRA",
		"LITE_USER":  "PLUS",
		"BASIC_USER": "FREE",
		"TIER_NEON":  "NEON",
	}
	for raw, want := range aliases {
		if got := formatTierLabel(raw); got != want {
			t.Fatalf("formatTierLabel(%q) = %q, want %q", raw, got, want)
		}
	}

	cmd, claimed, err := p.ClaimImportItem(map[string]any{
		"email":         "cockpit@gmail.com",
		"gaia_id":       "gaia-cockpit",
		"refresh_token": "1//rt-cockpit",
		"plan_tier":     "TIER2",
		"usage": map[string]any{
			"is_workspace_user": true,
		},
	}, "geminidesktop")
	if err != nil || !claimed {
		t.Fatalf("ClaimImportItem failed: claimed=%v err=%v", claimed, err)
	}
	pl := decodePayload(spi.StoredAccount{Payload: cmd.Payload})
	if pl.PlanType != "TIER2" || !pl.IsWorkspace {
		t.Fatalf("expected plan_tier=TIER2 & IsWorkspace=true, got %+v", pl)
	}
}

func TestGeminiDesktopDefaultAutoRefreshDisabledAndPacing(t *testing.T) {
	p := New()
	desc := p.Descriptor()
	if !desc.DefaultAutoRefreshDisabled {
		t.Fatalf("expected DefaultAutoRefreshDisabled=true on geminidesktop descriptor")
	}
	if p.RefreshMaxConcurrency() != 1 {
		t.Fatalf("expected RefreshMaxConcurrency=1, got %d", p.RefreshMaxConcurrency())
	}
	minJ, maxJ := p.RefreshSpacingMs()
	if minJ < 2000 || maxJ < minJ {
		t.Fatalf("expected RefreshSpacingMs >= 2000ms, got (%d, %d)", minJ, maxJ)
	}

	rs := spi.DefaultGlobalAISettings().RefreshStrategy
	if spi.IsPlatformAutoRefreshEnabledForDescriptor(rs, desc) {
		t.Fatalf("expected geminidesktop auto refresh disabled by default in hybrid mode")
	}
	rs.Mode = "custom"
	rs.PlatformAutoRefresh = map[string]bool{PlatformID: true}
	if !spi.IsPlatformAutoRefreshEnabledForDescriptor(rs, desc) {
		t.Fatalf("expected geminidesktop auto refresh enabled when explicitly opted in under custom mode")
	}

	nowMs := int64(1_800_000_000_000)
	fullAcc := spi.StoredAccount{
		ID:              "gd_full",
		Platform:        PlatformID,
		LastRefreshedAt: nowMs - 2*3600*1000,
		Quota:           hostenv.MustMarshalJSON(Quota{HasUsage: true, RemainingPercent: 100}),
	}
	// 注：ShouldAutoRefreshAccount 使用 time.Now()，故以相对当前时间构造 LastRefreshedAt
	nowReal := time.Now().UnixMilli()
	fullAcc.LastRefreshedAt = nowReal - 2*3600*1000
	if p.ShouldAutoRefreshAccount(spi.WithAutoRefreshSource(context.Background(), spi.RefreshSourceBackground), fullAcc, false) {
		t.Fatalf("expected 100%% idle geminidesktop account skipped within 12h")
	}
	recentPartial := spi.StoredAccount{
		ID:              "gd_recent",
		Platform:        PlatformID,
		LastRefreshedAt: nowReal - 20*60*1000,
		Quota:           hostenv.MustMarshalJSON(Quota{HasUsage: true, RemainingPercent: 60}),
	}
	if p.ShouldAutoRefreshAccount(spi.WithAutoRefreshSource(context.Background(), spi.RefreshSourceBackground), recentPartial, false) {
		t.Fatalf("expected <60m cooldown enforced in background")
	}
	if !p.ShouldAutoRefreshAccount(spi.WithAutoRefreshSource(context.Background(), spi.RefreshSourceManualAll), recentPartial, true) {
		t.Fatalf("expected manual_all force=true allowed")
	}
}
