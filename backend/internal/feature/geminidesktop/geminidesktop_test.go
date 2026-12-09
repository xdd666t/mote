package geminidesktop

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/logging"
	"mote/backend/internal/core/persistence"
	"mote/backend/internal/core/platform"
)

func makeTestKeystore() (Keystore, []byte) {
	var key [32]byte
	for i := range key {
		key[i] = byte(i + 1)
	}
	kd := KeyData{ID: keyIDCredentials, Version: 2, Payload: key}
	raw := EncodeKeystoreForTest([]KeyData{kd})
	return Keystore{Keys: []KeyData{kd}}, raw
}

func TestAccountConfigPreservesUnknownFields(t *testing.T) {
	unknown := appendStringField(nil, 9, "preserve-me")
	unknown = appendVarintField(unknown, 11, 42)
	var raw []byte
	raw = append(raw, unknown...)
	raw = appendStringField(raw, 4, "user0")
	var stored []byte
	stored = appendStringField(stored, 1, "user0")
	stored = appendVarintField(stored, 2, 2)
	stored = appendStringField(stored, 7, "nested-unknown")
	raw = appendBytesField(raw, 6, stored)

	cfg, err := ParseAccountConfig(raw)
	if err != nil {
		t.Fatalf("ParseAccountConfig failed: %v", err)
	}
	if cfg.Active != "user0" || len(cfg.Stored) != 1 {
		t.Fatalf("unexpected parsed config: active=%q stored=%d", cfg.Active, len(cfg.Stored))
	}
	cfg.Select("user1")
	reencoded := cfg.Encode()
	cfg2, err := ParseAccountConfig(reencoded)
	if err != nil {
		t.Fatalf("re-parse failed: %v", err)
	}
	if cfg2.Active != "user1" || len(cfg2.Stored) != 2 {
		t.Fatalf("unexpected re-parsed config: active=%q stored=%d", cfg2.Active, len(cfg2.Stored))
	}
	if string(cfg2.Unknown) != string(unknown) {
		t.Fatalf("unknown bytes were not preserved")
	}
}

func TestKeystoreFormatsAndContainerRoundTrip(t *testing.T) {
	ks, raw := makeTestKeystore()
	if _, err := ParseKeystore(raw); err != nil {
		t.Fatalf("raw keystore failed: %v", err)
	}
	if _, err := ParseKeystore([]byte(hex.EncodeToString(raw))); err != nil {
		t.Fatalf("hex keystore failed: %v", err)
	}
	if _, err := ParseKeystore([]byte(base64.StdEncoding.EncodeToString(raw))); err != nil {
		t.Fatalf("base64 keystore failed: %v", err)
	}

	isFST := true
	rec := StoredCredentialData{
		GaiaID:       "100200300",
		Email:        "gemini@example.com",
		Scopes:       []string{"openid", "https://www.googleapis.com/auth/gemini", "openid"},
		RefreshToken: "1//refresh-secret",
		ProfileName:  "Gemini Tester",
		IsFST:        &isFST,
	}
	enc, err := EncryptAuthContainer(rec, ks)
	if err != nil {
		t.Fatalf("EncryptAuthContainer failed: %v", err)
	}
	dec, canonical, err := DecryptAuthContainer(enc, ks)
	if err != nil {
		t.Fatalf("DecryptAuthContainer failed: %v", err)
	}
	if !canonical {
		t.Fatalf("expected canonical single-field scopes")
	}
	if dec.Email != rec.Email || dec.RefreshToken != rec.RefreshToken || len(dec.Scopes) != 2 {
		t.Fatalf("decrypted mismatch: %+v", dec)
	}

	// Verify legacy repeated scope fields are detected as non-canonical and normalized.
	var legacy []byte
	legacy = appendStringField(legacy, 2, "legacy@example.com")
	legacy = appendStringField(legacy, 3, "openid")
	legacy = appendStringField(legacy, 3, "email")
	parsedLegacy, isCanon, err := ParseStoredCredentialData(legacy)
	if err != nil || isCanon || len(parsedLegacy.Scopes) != 2 {
		t.Fatalf("expected non-canonical legacy scopes, got isCanon=%v scopes=%v err=%v", isCanon, parsedLegacy.Scopes, err)
	}
}

func TestRobinUsageProtobufAndHTTPFetch(t *testing.T) {
	// Build a realistic RobinService GetUsageInfo Protobuf payload:
	// user_tier_code=3 (Ultra), pool 1 (5h, 25% used), pool 2 (Weekly, 60% used), pool 3 (Overage credits = 450)
	var ts5h []byte
	ts5h = appendVarintField(ts5h, 1, 1800000000)

	var tooltip []byte
	tooltip = appendStringField(tooltip, 1, "5小时额度")
	var sec []byte
	sec = appendStringField(sec, 1, "说明")
	sec = appendStringField(sec, 2, "滚动重置")
	tooltip = appendBytesField(tooltip, 2, sec)

	var win5h []byte
	win5h = appendBytesField(win5h, 1, ts5h)
	win5h = appendVarint(win5h, (2<<3)|5)
	var pct5h [4]byte
	binary.LittleEndian.PutUint32(pct5h[:], math.Float32bits(0.25))
	win5h = append(win5h, pct5h[:]...)
	win5h = appendStringField(win5h, 3, "5-hour window")
	win5h = appendBytesField(win5h, 4, tooltip)

	var pool1 []byte
	pool1 = appendVarintField(pool1, 1, 1)
	pool1 = appendBytesField(pool1, 2, win5h)

	var winWeek []byte
	winWeek = appendVarint(winWeek, (2<<3)|5)
	var pctWeek [4]byte
	binary.LittleEndian.PutUint32(pctWeek[:], math.Float32bits(0.60))
	winWeek = append(winWeek, pctWeek[:]...)

	var pool2 []byte
	pool2 = appendVarintField(pool2, 1, 2)
	pool2 = appendBytesField(pool2, 2, winWeek)

	var credits []byte
	credits = appendVarintField(credits, 2, 450)
	credits = appendVarintField(credits, 3, 1)
	credits = appendStringField(credits, 4, "AI Credits")

	var pool3 []byte
	pool3 = appendVarintField(pool3, 1, 3)
	pool3 = appendBytesField(pool3, 3, credits)

	var usageResp []byte
	usageResp = appendVarintField(usageResp, 2, 3)
	usageResp = appendBytesField(usageResp, 3, pool1)
	usageResp = appendBytesField(usageResp, 3, pool2)
	usageResp = appendBytesField(usageResp, 3, pool3)

	var wsNested []byte
	wsNested = appendVarintField(wsNested, 1, 1)
	userStatusResp := appendBytesField(nil, 2, wsNested)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-ios-bundle-identifier") != macBundleID {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.URL.Path == "/$rpc/"+robinServiceName+"/GetUsageInfo" {
			_, _ = w.Write(usageResp)
			return
		}
		if r.URL.Path == "/$rpc/"+robinServiceName+"/GetUserStatus" {
			_, _ = w.Write(userStatusResp)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	p := New()
	p.RobinOrigin = srv.URL
	p.Init(spi.RuntimeServices{
		Host: &hostenv.Env{Client: srv.Client()},
	})

	q, err := p.fetchRobinUsage(context.Background(), "ya29.test-token")
	if err != nil {
		t.Fatalf("fetchRobinUsage failed: %v", err)
	}
	if q.UserTier != "Ultra" || q.FiveHour == nil || q.FiveHour.RemainingPct != 75 ||
		q.Weekly == nil || q.Weekly.RemainingPct != 40 ||
		q.OverageCredits == nil || q.OverageCredits.CreditsRemaining != 450 ||
		q.IsWorkspace == nil || !*q.IsWorkspace {
		t.Fatalf("unexpected parsed quota: %+v", q)
	}
	if q.FiveHour.Tooltip != "5小时额度 · 说明: 滚动重置" {
		t.Fatalf("unexpected tooltip: %q", q.FiveHour.Tooltip)
	}
}

func TestNativeMacOSImportAndSwitchRoundTrip(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	dataDir := filepath.Join(root, "data")
	_ = os.MkdirAll(home, 0o755)
	_ = os.MkdirAll(dataDir, 0o755)

	vault, err := persistence.OpenSecretVault(dataDir)
	if err != nil {
		t.Fatalf("open vault: %v", err)
	}
	memCreds := hostenv.NewMemoryCredentialStore()
	ks, ksRaw := makeTestKeystore()
	_ = memCreds.Write(platform.CredentialSpec{Service: keychainServiceName, Account: keychainAccountName}, ksRaw)

	env := &hostenv.Env{
		AppPaths:    foundation.AppPaths{DataDir: dataDir},
		Home:        home,
		Isolated:    true,
		CredStore:   memCreds,
		SecretVault: vault,
		Log:         logging.NewLogger(20),
	}
	p := New()
	p.nativeSupportedOverride = func() bool { return true }
	p.Init(spi.RuntimeServices{Host: env})

	// Seed an initial local macOS account in user0.
	isFST := true
	seedEnc, err := EncryptAuthContainer(StoredCredentialData{
		GaiaID:       "gaia-1",
		Email:        "first@gmail.com",
		RefreshToken: "1//rt-first",
		Scopes:       []string{"openid"},
		IsFST:        &isFST,
	}, ks)
	if err != nil {
		t.Fatalf("seed encrypt: %v", err)
	}
	appRoot := p.macAppSupportRoot()
	_ = os.MkdirAll(filepath.Join(appRoot, "Data", "user0"), 0o700)
	_ = os.WriteFile(filepath.Join(appRoot, "Data", "user0", "auth"), seedEnc, 0o600)
	var cfg AccountConfig
	cfg.Select("user0")
	_ = os.WriteFile(filepath.Join(appRoot, "account_config"), cfg.Encode(), 0o600)

	cmds, err := p.ImportLocal(context.Background(), "")
	if err != nil || len(cmds) != 1 || cmds[0].Identity != "first@gmail.com" {
		t.Fatalf("ImportLocal failed: cmds=%+v err=%v", cmds, err)
	}

	// Switch to a second account -> allocates user1 & updates account_config.
	acc2 := spi.StoredAccount{
		ID:                "geminidesktop_2",
		Platform:          PlatformID,
		Identity:          "second@gmail.com",
		CredentialsSealed: p.sealCredentials(Credentials{RefreshToken: "1//rt-second"}),
		Payload:           hostenv.MustMarshalJSON(Payload{Email: "second@gmail.com", GaiaID: "gaia-2"}),
	}
	res, err := p.SwitchAccount(context.Background(), acc2, spi.SwitchOptions{})
	if err != nil || res.AccountID != acc2.ID {
		t.Fatalf("SwitchAccount failed: res=%+v err=%v", res, err)
	}

	updatedRaw, err := os.ReadFile(filepath.Join(appRoot, "account_config"))
	if err != nil {
		t.Fatalf("read updated account_config: %v", err)
	}
	updatedCfg, err := ParseAccountConfig(updatedRaw)
	if err != nil || updatedCfg.Active != "user1" {
		t.Fatalf("expected active user1, got %q err=%v", updatedCfg.Active, err)
	}
	dec2, _, err := DecryptAuthContainer(mustRead(t, filepath.Join(appRoot, "Data", "user1", "auth")), ks)
	if err != nil || dec2.Email != "second@gmail.com" || dec2.RefreshToken != "1//rt-second" {
		t.Fatalf("unexpected switched container: %+v err=%v", dec2, err)
	}

	// Re-test ImportLocal with mock token + RobinService server to verify tier/quota & SetActive are populated.
	var win5h []byte
	win5h = appendVarint(win5h, (2<<3)|5)
	var pct [4]byte
	binary.LittleEndian.PutUint32(pct[:], math.Float32bits(0.10))
	win5h = append(win5h, pct[:]...)
	var pool1 []byte
	pool1 = appendVarintField(pool1, 1, 1)
	pool1 = appendBytesField(pool1, 2, win5h)
	var usageResp []byte
	usageResp = appendVarintField(usageResp, 2, 2) // Pro
	usageResp = appendBytesField(usageResp, 3, pool1)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			_, _ = w.Write([]byte(`{"access_token":"at-import","expires_in":3600}`))
		case "/$rpc/" + robinServiceName + "/GetUsageInfo":
			_, _ = w.Write(usageResp)
		case "/$rpc/" + robinServiceName + "/GetUserStatus":
			w.WriteHeader(http.StatusNotFound)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	t.Setenv(oauthEnvClientID, "1234567890-testclient.apps.googleusercontent.com")
	pWithNet := New()
	pWithNet.nativeSupportedOverride = func() bool { return true }
	pWithNet.TokenURL = srv.URL + "/token"
	pWithNet.RobinOrigin = srv.URL
	pWithNet.Init(spi.RuntimeServices{
		Host: &hostenv.Env{
			AppPaths: foundation.AppPaths{DataDir: dataDir}, Home: home, Isolated: true,
			CredStore: memCreds, SecretVault: vault, Log: logging.NewLogger(20), Client: srv.Client(),
		},
	})
	cmdsNet, err := pWithNet.ImportLocal(context.Background(), "")
	if err != nil || len(cmdsNet) != 2 {
		t.Fatalf("ImportLocal with network failed: cmds=%+v err=%v", cmdsNet, err)
	}
	var foundUser1Active bool
	for _, c := range cmdsNet {
		if c.Identity == "second@gmail.com" && c.SetActive {
			foundUser1Active = true
		}
		if len(c.Quota) == 0 {
			t.Fatalf("expected non-empty Quota on ImportLocal for %s, err=%q", c.Identity, c.QuotaError)
		}
		pl, _ := hostenv.UnmarshalJSON[Payload](c.Payload)
		if pl.PlanType != "Pro" {
			t.Fatalf("expected PlanType=Pro on ImportLocal, got %q", pl.PlanType)
		}
	}
	if !foundUser1Active {
		t.Fatalf("expected active alias user1 (second@gmail.com) to have SetActive=true")
	}
}

func mustRead(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	return b
}

func TestGeminiDesktopUsageHasUsageLearnMoreGRPCStatusAnd403Refresh(t *testing.T) {
	// 1. Overage-only response (no 5h/weekly window) MUST keep HasUsage=false and parse LearnMoreURL (field 6)
	var credits []byte
	credits = appendVarintField(credits, 2, 120)
	credits = appendStringField(credits, 4, "AI Credits")
	credits = appendStringField(credits, 6, "https://gemini.google.com/credits")
	var pool3 []byte
	pool3 = appendVarintField(pool3, 1, 3)
	pool3 = appendBytesField(pool3, 3, credits)
	var ovOnly []byte
	ovOnly = appendVarintField(ovOnly, 2, 2)
	ovOnly = appendBytesField(ovOnly, 3, pool3)

	qOv, err := ParseUsageInfoResponse(ovOnly)
	if err != nil {
		t.Fatalf("ParseUsageInfoResponse overage-only: %v", err)
	}
	if qOv.HasUsage {
		t.Fatalf("overage-only response must NOT set HasUsage=true (false 0%% danger): %+v", qOv)
	}
	if qOv.OverageCredits == nil || qOv.OverageCredits.LearnMoreURL != "https://gemini.google.com/credits" {
		t.Fatalf("expected LearnMoreURL parsed from field 6, got %+v", qOv.OverageCredits)
	}

	// 2. gRPC transport without grpc-status header/trailer MUST fail
	noStatusSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/$rpc/"+robinServiceName+"/GetUsageInfo" {
			w.WriteHeader(http.StatusNotImplemented)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(frameGRPCMessage(ovOnly))
	}))
	defer noStatusSrv.Close()
	p := New()
	p.RobinOrigin = noStatusSrv.URL
	if _, err := p.callRobinMethod(context.Background(), "at", "GetUsageInfo"); err == nil {
		t.Fatalf("expected gRPC response missing grpc-status to fail")
	}

	// 3. HTTP 403 triggers one-time token refresh retry in RefreshAccount
	var refreshed bool
	var win5h []byte
	win5h = appendVarint(win5h, (2<<3)|5)
	var pct [4]byte
	binary.LittleEndian.PutUint32(pct[:], math.Float32bits(0.20))
	win5h = append(win5h, pct[:]...)
	var pool1 []byte
	pool1 = appendVarintField(pool1, 1, 1)
	pool1 = appendBytesField(pool1, 2, win5h)
	var validUsage []byte
	validUsage = appendVarintField(validUsage, 2, 2)
	validUsage = appendBytesField(validUsage, 3, pool1)

	retrySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			refreshed = true
			_, _ = w.Write([]byte(`{"access_token":"fresh-tok","expires_in":3600}`))
		case "/$rpc/" + robinServiceName + "/GetUsageInfo":
			if r.Header.Get("Authorization") != "Bearer fresh-tok" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(validUsage)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer retrySrv.Close()

	dir := t.TempDir()
	vault, _ := persistence.OpenSecretVault(filepath.Join(dir, "vault.key"))
	p2 := New()
	p2.RobinOrigin = retrySrv.URL
	p2.TokenURL = retrySrv.URL + "/token"
	p2.Init(spi.RuntimeServices{
		Host: &hostenv.Env{
			AppPaths: foundation.AppPaths{DataDir: dir}, Home: dir, Isolated: true,
			SecretVault: vault, Log: logging.NewLogger(10), Client: retrySrv.Client(),
		},
	})
	acc := spi.StoredAccount{
		ID: "gd_403", Platform: PlatformID, Identity: "g@example.com",
		CredentialsSealed: p2.sealCredentials(Credentials{
			AccessToken: "stale-tok", RefreshToken: "1//rt", ClientID: "cid", ClientSecret: "csec",
		}),
		Payload: hostenv.MustMarshalJSON(Payload{Email: "g@example.com", ExpiresAt: 9999999999999}),
	}
	mut, err := p2.RefreshAccount(context.Background(), acc, true)
	if err != nil || !refreshed {
		t.Fatalf("expected HTTP 403 to trigger token refresh retry and succeed, refreshed=%v mut=%+v err=%v", refreshed, mut, err)
	}
}
