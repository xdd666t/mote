package aihub

import (
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestTraeByteCryptoRoundtripAndDeviceProof(t *testing.T) {
	payload := []byte(`{"token":"tok_abc_123","refreshToken":"rt_xyz_456","userId":"u_9001","email":"dev@trae.cn"}`)
	enc, err := traeByteCryptoEncryptV1(payload)
	if err != nil {
		t.Fatalf("encrypt v1 failed: %v", err)
	}
	if strings.Contains(string(enc), "tok_abc_123") {
		t.Fatalf("encrypted blob leaked plaintext token")
	}
	dec, ok := traeByteCryptoDecrypt(enc)
	if !ok {
		t.Fatalf("decrypt v1 failed")
	}
	if string(dec) != string(payload) {
		t.Fatalf("roundtrip mismatch: got %q want %q", string(dec), string(payload))
	}

	kp, err := traeGenerateDeviceKeyPair()
	if err != nil {
		t.Fatalf("generate key pair failed: %v", err)
	}
	proof, err := traeSignDeviceProof("rt_device_proof_1", kp.PrivateKeyPEM, "client_trae_1")
	if err != nil {
		t.Fatalf("sign device proof failed: %v", err)
	}
	sigB64, _ := proof["Signature"].(string)
	nonce, _ := proof["Nonce"].(string)
	ts, _ := proof["Timestamp"].(int64)
	sigBytes, err := base64.StdEncoding.DecodeString(sigB64)
	if err != nil {
		t.Fatalf("decode sig b64: %v", err)
	}
	pubBlock, _ := pem.Decode([]byte(kp.PublicKeyPEM))
	if pubBlock == nil {
		t.Fatalf("invalid public key pem")
	}
	pubAny, err := x509.ParsePKIXPublicKey(pubBlock.Bytes)
	if err != nil {
		t.Fatalf("parse pubkey: %v", err)
	}
	pubKey := pubAny.(*ecdsa.PublicKey)
	msg := strings.Join([]string{
		"POST",
		traeAuthCodeExchangePath,
		"client_trae_1",
		"rt_device_proof_1",
		strconv.FormatInt(ts, 10),
		nonce,
	}, "\n")
	digest := sha256.Sum256([]byte(msg))
	if !ecdsa.VerifyASN1(pubKey, digest[:], sigBytes) {
		t.Fatalf("ECDSA P-256 ASN.1 DeviceProof signature verification failed")
	}
}

func TestTraeLocalImportAndSwitchRoundtrip(t *testing.T) {
	rt, home, cleanup := newFourPlatformTestRuntime(t)
	defer cleanup()
	ctx := context.Background()

	storagePath := rt.traeStoragePathForVariant(TraeVariantCN)
	if err := os.MkdirAll(filepath.Dir(storagePath), 0o755); err != nil {
		t.Fatalf("mkdir storage dir: %v", err)
	}
	authObj := map[string]any{
		"token":        "trae_cn_tok_1",
		"refreshToken": "trae_cn_rt_1",
		"userId":       "uid_trae_1",
		"account": map[string]any{
			"email":    "first@trae.cn",
			"username": "TraeOne",
		},
	}
	encAuth, err := encodeTraeCipherJSON(authObj)
	if err != nil {
		t.Fatalf("encode auth json: %v", err)
	}
	storageDoc := map[string]any{
		traeAuthStoragePrefix + "uid_trae_1": encAuth,
	}
	rawBytes, _ := json.Marshal(storageDoc)
	if err := os.WriteFile(storagePath, rawBytes, 0o600); err != nil {
		t.Fatalf("write storage.json: %v", err)
	}
	_ = home

	snap, err := rt.ImportLocalWithTarget(ctx, PlatformTrae, TraeVariantCN)
	if err != nil {
		t.Fatalf("ImportLocalTarget trae_cn failed: %v", err)
	}
	if len(snap.TraeAccounts) != 1 || snap.TraeAccounts[0].Variant != TraeVariantCN {
		t.Fatalf("expected 1 trae_cn account, got %+v", snap.TraeAccounts)
	}

	acc2, err := rt.upsertTraeAccount(ctx, traeUpsertInput{
		Email:        "second@trae.cn",
		UserID:       "uid_trae_2",
		Nickname:     "TraeTwo",
		Variant:      TraeVariantCN,
		AccessToken:  "trae_cn_tok_2",
		RefreshToken: "trae_cn_rt_2",
	})
	if err != nil {
		t.Fatalf("upsert second trae account: %v", err)
	}
	noRestart := false
	res, err := rt.SwitchAccountWithOptions(ctx, SwitchAccountOptions{
		Platform:      PlatformTrae,
		AccountID:     acc2.ID,
		RestartClient: &noRestart,
	})
	if err != nil {
		t.Fatalf("switch trae account failed: %v", err)
	}
	if res.SnapshotID == "" {
		t.Fatalf("expected pre-switch rollback snapshot ID")
	}

	reRead, err := readTraeLocalAuth(storagePath, TraeVariantCN)
	if err != nil {
		t.Fatalf("re-read storage.json after switch: %v", err)
	}
	if reRead.AccessToken != "trae_cn_tok_2" || reRead.UserID != "uid_trae_2" {
		t.Fatalf("switched storage.json mismatch: token=%q uid=%q", reRead.AccessToken, reRead.UserID)
	}
}

func TestTraeQuotaThreeBillingModels(t *testing.T) {
	// 1) Credits model (CN v2 / 3.4+)
	creditsResp := map[string]any{
		"is_credits_billing": true,
		"user_entitlement_pack_list": []any{
			map[string]any{
				"entitlement_base_info": map[string]any{
					"product_type": 4,
					"end_time":     time.Now().Add(48 * time.Hour).Unix(),
					"quota": map[string]any{
						"credits_limit": float64(500),
					},
				},
				"usage": map[string]any{
					"credits_amount": float64(125),
				},
			},
		},
	}
	q1 := parseTraeQuota(TraeVariantCN, creditsResp, nil, nil, "", 0)
	if q1.UsageModel != "credits" || !q1.HasUsage || q1.RemainingPercent != 75 || q1.CreditsRemaining != 375 {
		t.Fatalf("credits quota parse mismatch: %+v", q1)
	}

	// 2) Fast request model (CN v1)
	fastResp := map[string]any{
		"user_entitlement_pack_list": []any{
			map[string]any{
				"entitlement_base_info": map[string]any{
					"product_type": 1,
					"quota": map[string]any{
						"premium_model_fast_request_limit": float64(200),
					},
				},
				"usage": map[string]any{
					"premium_model_fast_amount": float64(50),
				},
			},
		},
	}
	q2 := parseTraeQuota(TraeVariantCN, fastResp, nil, nil, "", 0)
	if q2.UsageModel != "fast_request" || q2.FastRequestAvailable != 150 || q2.RemainingPercent != 75 {
		t.Fatalf("fast_request quota parse mismatch: %+v", q2)
	}

	// 3) Global USD model
	usdResp := map[string]any{
		"user_entitlement_pack_list": []any{
			map[string]any{
				"entitlement_base_info": map[string]any{
					"product_type": 1,
					"quota": map[string]any{
						"basic_usage_limit": float64(20),
						"bonus_usage_limit": float64(5),
					},
				},
				"usage": map[string]any{
					"basic_usage_amount": float64(10),
					"bonus_usage_amount": float64(0),
				},
			},
		},
	}
	q3 := parseTraeQuota(TraeVariantGlobal, usdResp, nil, nil, "", 0)
	if q3.UsageModel != "usd" || q3.TotalUSD != 20 || q3.BonusQuota != 5 || q3.SpentUSD != 10 || q3.RemainingPercent != 50 {
		t.Fatalf("usd quota parse mismatch: %+v", q3)
	}
}

func TestTraeCNCheckinIdempotentAndDedup(t *testing.T) {
	rt, _, cleanup := newFourPlatformTestRuntime(t)
	defer cleanup()
	ctx := context.Background()

	var claimHits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case traeCheckinClaimPath:
			hit := atomic.AddInt32(&claimHits, 1)
			if hit == 1 {
				_, _ = w.Write([]byte(`{"code":0,"message":"ok"}`))
			} else {
				_, _ = w.Write([]byte(`{"code":9095,"message":"already checked in"}`))
			}
		case traeCheckinStatusPath:
			_, _ = w.Write([]byte(`{"code":0,"credits":120,"enable":true,"is_checked_in":true}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	rt.providers.Trae.CNAPIBase = srv.URL

	globalAcc, _ := rt.upsertTraeAccount(ctx, traeUpsertInput{
		Email: "intl@trae.ai", UserID: "uid_intl", Variant: TraeVariantGlobal, AccessToken: "tok_intl",
	})
	if _, _, err := rt.PerformTraeCheckin(ctx, globalAcc.ID); err == nil {
		t.Fatalf("expected global trae checkin to be rejected")
	}

	cnAcc, _ := rt.upsertTraeAccount(ctx, traeUpsertInput{
		Email: "cn@trae.cn", UserID: "uid_shared_cn", Variant: TraeVariantCN, AccessToken: "tok_cn",
	})
	_, _ = rt.upsertTraeAccount(ctx, traeUpsertInput{
		Email: "cn-solo@trae.cn", UserID: "uid_shared_cn", Variant: TraeVariantSoloCN, AccessToken: "tok_cn_solo",
	})

	// First claim -> code 0
	_, st1, err := rt.PerformTraeCheckin(ctx, cnAcc.ID)
	if err != nil || !st1.CheckedInToday || st1.TotalCredits != 120 {
		t.Fatalf("first checkin failed: st=%+v err=%v", st1, err)
	}
	// Second claim -> code 9095 idempotent
	_, st2, err := rt.PerformTraeCheckin(ctx, cnAcc.ID)
	if err != nil || !st2.CheckedInToday || !strings.Contains(st2.LastMessage, "已签到") {
		t.Fatalf("idempotent 9095 checkin failed: st=%+v err=%v", st2, err)
	}
	// Batch checkin deduplicates same userId across trae_cn + trae_solo_cn
	_, logRec, err := rt.PerformTraeCheckinAll(ctx, "manual")
	if err != nil {
		t.Fatalf("batch checkin failed: %v", err)
	}
	if logRec.TotalAccounts != 1 || logRec.AlreadyCheckedCount != 1 {
		t.Fatalf("expected deduped total=1 already=1, got %+v", logRec)
	}
	if len(rt.ListTraeCheckinLogs()) != 1 {
		t.Fatalf("expected 1 persisted trae checkin log")
	}
}
