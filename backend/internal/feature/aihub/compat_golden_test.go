package aihub

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"mote/backend/internal/core/contract"
)

type recordingRPCRegistrar struct {
	methods map[string]contract.HandlerFunc
}

func (r *recordingRPCRegistrar) Register(method string, fn contract.HandlerFunc) {
	if r.methods == nil {
		r.methods = make(map[string]contract.HandlerFunc)
	}
	r.methods[method] = fn
}

func (r *recordingRPCRegistrar) RegisterHTTPHandler(string, http.HandlerFunc) {}
func (r *recordingRPCRegistrar) CheckAuth(*http.Request) bool                 { return true }
func (r *recordingRPCRegistrar) BaseURL() string                              { return "http://127.0.0.1:0" }
func (r *recordingRPCRegistrar) AllowCORSHeaders(...string)                   {}

// TestCompatGoldenRPCRegistrationAndContractAlignment 锁定 AIHub 全部 RPC 方法声明与注册 1:1 对齐。
// 重构拆包全程不得遗漏、改名或破坏任何既有 RPC 契约。
func TestCompatGoldenRPCRegistrationAndContractAlignment(t *testing.T) {
	rt, _ := newTestRuntime(t)
	reg := &recordingRPCRegistrar{}
	rt.RegisterRPC(reg, RPCHostDeps{})

	fc := Contract()
	if len(fc.RPCSchemas) < 95 {
		t.Fatalf("unexpectedly few AIHub RPC schemas: %d", len(fc.RPCSchemas))
	}
	declared := make(map[string]struct{}, len(fc.RPCSchemas))
	for _, entry := range fc.RPCSchemas {
		declared[entry.Method] = struct{}{}
		if _, ok := reg.methods[entry.Method]; !ok {
			t.Fatalf("declared RPC %q was not registered by Runtime.RegisterRPC", entry.Method)
		}
	}
	for m := range reg.methods {
		if _, ok := declared[m]; !ok {
			t.Fatalf("registered RPC %q missing from Contract().RPCSchemas", m)
		}
	}
}

// TestCompatGoldenStateV4RoundtripAndZeroSecretLeakage 锁定 hub_state_v4 持久化 JSON 兼容性与公开快照零密文泄露。
func TestCompatGoldenStateV4RoundtripAndZeroSecretLeakage(t *testing.T) {
	rt, _ := newTestRuntime(t)

	sealedAcc, err := rt.vault.Seal("secret-access-token-xyz")
	if err != nil {
		t.Fatalf("seal access: %v", err)
	}
	sealedRef, err := rt.vault.Seal("secret-refresh-token-xyz")
	if err != nil {
		t.Fatalf("seal refresh: %v", err)
	}
	sealedKey, err := rt.vault.Seal("sk-secret-api-key-xyz")
	if err != nil {
		t.Fatalf("seal apikey: %v", err)
	}

	rawV4 := `{
		"settings": {"autoRefreshMinutes": 30, "restartOnSwitch": true, "privacyMode": false},
		"activeAccountIds": {"codex": "c1", "antigravity": "ag1", "workbuddy": "wb1", "trae": "t1", "qoder": "q1", "kiro": "k1", "cursor": "cu1"},
		"codexAccounts": [{"id":"c1","email":"c@example.com","authMode":"oauth","accessTokenSealed":` + mustJSONString(t, sealedAcc) + `,"refreshTokenSealed":` + mustJSONString(t, sealedRef) + `,"apiKeySealed":` + mustJSONString(t, sealedKey) + `}],
		"antigravityAccounts": [{"id":"ag1","email":"ag@example.com","accessTokenSealed":` + mustJSONString(t, sealedAcc) + `,"refreshTokenSealed":` + mustJSONString(t, sealedRef) + `}],
		"workBuddyAccounts": [{"id":"wb1","email":"wb@example.com","accessTokenSealed":` + mustJSONString(t, sealedAcc) + `}],
		"traeAccounts": [{"id":"t1","email":"t@example.com","variant":"trae_cn","accessTokenSealed":` + mustJSONString(t, sealedAcc) + `}],
		"qoderAccounts": [{"id":"q1","email":"q@example.com","channel":"qoder_cn","accessTokenSealed":` + mustJSONString(t, sealedAcc) + `}],
		"kiroAccounts": [{"id":"k1","email":"k@example.com","accessTokenSealed":` + mustJSONString(t, sealedAcc) + `}],
		"cursorAccounts": [{"id":"cu1","email":"cu@example.com","accessTokenSealed":` + mustJSONString(t, sealedAcc) + `}],
		"groups": [{"id":"g1","platform":"codex","name":"Work","order":1}],
		"tags": [{"id":"tag1","platform":"codex","name":"VIP"}]
	}`

	var loaded persistedHubStateV4
	if err := json.Unmarshal([]byte(rawV4), &loaded); err != nil {
		t.Fatalf("unmarshal golden v4 failed: %v", err)
	}
	normalizeLoadedStateV4(&loaded)

	if len(loaded.CodexAccounts) != 1 || len(loaded.AntigravityAccounts) != 1 ||
		len(loaded.WorkBuddyAccounts) != 1 || len(loaded.TraeAccounts) != 1 ||
		len(loaded.QoderAccounts) != 1 || len(loaded.KiroAccounts) != 1 ||
		len(loaded.CursorAccounts) != 1 {
		t.Fatalf("expected all 7 platform account slices preserved after v4 normalize")
	}

	rt.repo.Lock()
	(*rt.repo.StateLocked()) = loaded
	if err := rt.saveStateLocked(context.Background()); err != nil {
		rt.repo.Unlock()
		t.Fatalf("saveStateLocked: %v", err)
	}
	rt.repo.Unlock()

	snap := rt.Snapshot()
	if snap.Summary.TotalAccounts != 7 {
		t.Fatalf("expected 7 total accounts in snapshot summary, got %d", snap.Summary.TotalAccounts)
	}
	snapBytes, err := json.Marshal(snap)
	if err != nil {
		t.Fatalf("marshal snapshot: %v", err)
	}
	snapJSON := string(snapBytes)
	for _, forbidden := range []string{
		"secret-access-token-xyz",
		"secret-refresh-token-xyz",
		"sk-secret-api-key-xyz",
		sealedAcc,
		sealedRef,
		sealedKey,
		"Sealed",
	} {
		if strings.Contains(snapJSON, forbidden) {
			t.Fatalf("HubSnapshot leaked forbidden secret/sealed token %q", forbidden)
		}
	}
}

func mustJSONString(t *testing.T, s string) string {
	t.Helper()
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatalf("marshal string: %v", err)
	}
	return string(raw)
}
