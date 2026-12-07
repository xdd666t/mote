package trae

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"mote/backend/internal/ai/runtime"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/persistence"
)

func TestTraeByteCryptoDeviceProofQuotaAndSwitch(t *testing.T) {
	// 1. ByteCrypto AES-128-CBC + SHA-512 roundtrip
	plain := []byte(`{"token":"tr-secret-123","userId":"u1"}`)
	enc, err := traeByteCryptoEncryptV1(plain)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	dec, ok := traeByteCryptoDecrypt(enc)
	if !ok || string(dec) != string(plain) {
		t.Fatalf("decrypt mismatch: ok=%v got=%q", ok, string(dec))
	}

	// 2. Device P-256 KeyPair + Proof signature
	kp, err := generateDeviceKeyPair()
	if err != nil || kp.PrivateKeyPEM == "" || kp.PublicKeyPEM == "" {
		t.Fatalf("generateDeviceKeyPair: %v", err)
	}
	proof, err := signDeviceProof("ref-tok", kp.PrivateKeyPEM, traeIDEClientID)
	if err != nil || proof["Signature"] == "" {
		t.Fatalf("signDeviceProof: %v", err)
	}

	// 3. Credits & USD Quota parsing
	qCred := parseTraeQuota(VariantCN, map[string]any{
		"is_credits_billing": true,
		"user_entitlement_pack_list": []any{
			map[string]any{
				"display_desc": "Pro CN",
				"entitlement_base_info": map[string]any{
					"product_type": float64(1),
					"quota":        map[string]any{"credits_limit": float64(1000)},
				},
				"usage": map[string]any{"credits_amount": float64(250)},
			},
		},
	}, nil, nil, "", 0)
	if qCred.UsageModel != "credits" || qCred.RemainingPercent != 75 || qCred.PlanLabel != "Pro CN" {
		t.Fatalf("unexpected credits quota: %+v", qCred)
	}

	// 4. SwitchAccount atomic storage.json injection + readback
	dir := t.TempDir()
	vault, _ := persistence.OpenSecretVault(filepath.Join(dir, "vault.key"))
	plug := New()
	rt, err := runtime.NewRuntimeWithHome(dir, foundation.AppPaths{DataDir: dir}, nil, vault, nil, nil, plug)
	if err != nil {
		t.Fatalf("runtime: %v", err)
	}
	defer rt.Close()
	ctx := context.Background()
	cmd := plug.buildUpsertCmd(upsertInput{
		Email: "dev@trae.cn", UserID: "u99", Nickname: "TraeDev", Variant: VariantCN,
		AccessToken: "at-trae-cn", RefreshToken: "rt-trae-cn", DeviceKeyPair: &kp,
	}, "")
	acc, _, err := rt.Repo.UpsertAccount(ctx, cmd)
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
	restart := false
	res, err := rt.SwitchAccount(ctx, PlatformID, acc.ID, spi.SwitchOptions{RestartClient: &restart})
	if err != nil || res.WrittenTarget == "" {
		t.Fatalf("SwitchAccount: res=%+v err=%v", res, err)
	}
	local, err := readTraeLocalAuth(res.WrittenTarget, VariantCN)
	if err != nil || local.AccessToken != "at-trae-cn" || local.UserID != "u99" {
		t.Fatalf("readTraeLocalAuth mismatch: %+v err=%v", local, err)
	}
	proj := plug.ProjectAccount(acc, time.Now().UnixMilli())
	if proj.PartitionKey != VariantCN || !proj.CanCheckin {
		t.Fatalf("unexpected projection: %+v", proj)
	}

	san := plug.SanitizeExportAccount(spi.PortableAccount{
		Credentials: json.RawMessage(`{"accessToken":"at","refreshToken":"rt","authRaw":"{}","deviceKeyPair":"{}","profileRaw":"{}","entitlementRaw":"{}","usageRaw":"{}","serverRaw":"{}"}`),
	}, "encrypted")
	var got map[string]any
	if err := json.Unmarshal(san.Credentials, &got); err != nil {
		t.Fatalf("unmarshal sanitized creds: %v", err)
	}
	for _, stripped := range []string{"profileRaw", "entitlementRaw", "usageRaw", "serverRaw"} {
		if _, leaked := got[stripped]; leaked {
			t.Fatalf("expected %s stripped on Trae export", stripped)
		}
	}
	if got["accessToken"] != "at" || got["authRaw"] != "{}" || got["deviceKeyPair"] != "{}" {
		t.Fatalf("expected essential Trae creds preserved, got %+v", got)
	}
}

func TestTraeCreditsSkipsHiddenAndSetsResetTimestamps(t *testing.T) {
	endSec := int64(1798000000)
	nextBillSec := int64(1798086400)
	q := parseTraeQuota(VariantCN, map[string]any{
		"is_credits_billing": true,
		"user_entitlement_pack_list": []any{
			map[string]any{
				"is_hide":      true,
				"display_desc": "Hidden Old Pack",
				"entitlement_base_info": map[string]any{
					"product_type": float64(1),
					"quota":        map[string]any{"credits_limit": float64(9999)},
				},
				"usage": map[string]any{"credits_amount": float64(9999)},
			},
			map[string]any{
				"display_desc":      "Pro CN",
				"next_billing_time": float64(nextBillSec),
				"entitlement_base_info": map[string]any{
					"product_type": float64(1),
					"end_time":     float64(endSec),
					"quota":        map[string]any{"credits_limit": float64(1000)},
				},
				"usage": map[string]any{"credits_amount": float64(200)},
			},
		},
	}, nil, nil, "", 0)
	if q.CreditsLimit != 1000 || q.CreditsUsed != 200 || q.RemainingPercent != 80 {
		t.Fatalf("hidden pack leaked into credits total: %+v", q)
	}
	if q.ResetAt != endSec*1000 || q.NextBillingAt != nextBillSec*1000 {
		t.Fatalf("expected ResetAt=%d NextBillingAt=%d, got %d/%d", endSec*1000, nextBillSec*1000, q.ResetAt, q.NextBillingAt)
	}
}
