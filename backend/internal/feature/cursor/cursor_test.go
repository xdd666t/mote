package cursor

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/runtime"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/persistence"
)

func TestCursorTokenNormalizeDPoPQuotaWalletAndSwitch(t *testing.T) {
	// 1. Cookie / uid::jwt normalization
	tok, uid := normalizeAccessToken("WorkosCursorSessionToken=user_42%3A%3Ajwt.payload.sig; Path=/")
	if tok != "jwt.payload.sig" || uid != "user_42" {
		t.Fatalf("unexpected normalize result: tok=%q uid=%q", tok, uid)
	}

	// 2. DPoP session block
	if _, err := parsePollResponse([]byte(`{"accessToken":"a","refreshToken":"session_rt_xyz","tokenType":"DPoP"}`)); err == nil {
		t.Fatalf("expected DPoP device-bound response rejected")
	}

	// 3. gRPC-Web wallet protobuf decoder (field 2 -> field 1 varint = -2500 cents -> +2500 cents)
	// Let's encode field 1 varint = uint64(-2500) -> Wait: in two's complement int64(-2500) encoded as uvarint:
	inner := make([]byte, 0, 16)
	inner = append(inner, 0x08) // field 1, wire 0
	var vbuf [10]byte
	negVal := int64(-2500)
	vn := binary.PutUvarint(vbuf[:], uint64(negVal))
	inner = append(inner, vbuf[:vn]...)
	msg := append([]byte{0x12, byte(len(inner))}, inner...) // field 2, wire 2
	trailer := []byte("grpc-status: 0\r\n")
	frame := make([]byte, 0, 5+len(msg)+5+len(trailer))
	frame = append(frame, 0x00, 0, 0, 0, byte(len(msg)))
	frame = append(frame, msg...)
	frame = append(frame, 0x80, 0, 0, 0, byte(len(trailer)))
	frame = append(frame, trailer...)
	cents, ok, err := decodeWalletBalanceGRPCWeb(frame)
	if err != nil || !ok || cents != 2500 {
		t.Fatalf("unexpected wallet balance: cents=%d ok=%v err=%v", cents, ok, err)
	}

	// 4. Unified & Legacy quota parser
	q := parseCursorQuota("pro", false, map[string]any{
		"individualUsage": map[string]any{
			"plan": map[string]any{"includedSpend": 500.0, "limit": 2000.0},
		},
	}, nil)
	if q.PlanBadge != "PRO" || !q.HasUsage || q.UsedPercent != 25 || q.RemainingPercent != 75 {
		t.Fatalf("unexpected legacy quota: %+v", q)
	}

	// 5. CSV usage parser
	csvData := "Date,Kind,Model,Input (w/o Cache Write),Cache Read,Output Tokens,Cost\n2026-04-01T10:00:00Z,Included,claude-3-7-sonnet,1000,500,300,$0.12\n"
	evs, ok := parseUsageCSVBytes([]byte(csvData), "cur_1", "dev@cursor.sh")
	if !ok || len(evs) != 1 || evs[0].InputTokens != 1000 || evs[0].CacheReadTokens != 500 {
		t.Fatalf("unexpected CSV parse result: ok=%v evs=%+v", ok, evs)
	}

	// 6. Single-transaction state.vscdb switch + stale key deletion + reconcile
	dir := t.TempDir()
	vault, _ := persistence.OpenSecretVault(filepath.Join(dir, "vault.key"))
	plug := New()
	rt, err := runtime.NewRuntimeWithHome(dir, foundation.AppPaths{DataDir: dir}, nil, vault, nil, nil, plug)
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()

	// Seed stale team key that switch must delete
	staleTeam := "old-team"
	_ = hostenv.WriteSQLiteItemTable(plug.stateDBPath(), map[string]*string{cursorKeyCachedTeam: &staleTeam})

	ctx := context.Background()
	cmd := plug.buildUpsertCmd(upsertInput{
		Email: "dev@cursor.sh", AuthID: "auth0|u_1", Name: "CursorDev",
		MembershipType: "pro", AccessToken: "at_cursor_1", RefreshToken: "rt_cursor_1",
	}, "")
	acc, _, err := rt.Repo.UpsertAccount(ctx, cmd)
	if err != nil {
		t.Fatal(err)
	}
	restart := false
	res, err := rt.SwitchAccount(ctx, PlatformID, acc.ID, spi.SwitchOptions{RestartClient: &restart})
	if err != nil || res.AccountID != acc.ID || res.AccountLabel != "dev@cursor.sh" {
		t.Fatalf("SwitchAccount failed: res=%+v err=%v", res, err)
	}
	kv, err := hostenv.ReadSQLiteItemTable(plug.stateDBPath(), []string{cursorKeyAccessToken, cursorKeyCachedEmail, cursorKeyCachedTeam})
	if err != nil || kv[cursorKeyAccessToken] != "at_cursor_1" || kv[cursorKeyCachedTeam] != "" {
		t.Fatalf("state.vscdb mismatch after switch: %+v err=%v", kv, err)
	}
	st, matched := plug.ReconcileClient(ctx, []spi.StoredAccount{acc}, acc.ID)
	if !st.Detected || matched != acc.ID || st.ActiveLabel != "dev@cursor.sh" {
		t.Fatalf("ReconcileClient mismatch: st=%+v matched=%s", st, matched)
	}
	proj := plug.ProjectAccount(acc, time.Now().UnixMilli())
	if proj.Platform != PlatformID || proj.Title != "dev@cursor.sh" || proj.Subtitle != "CursorDev" {
		t.Fatalf("unexpected projection: %+v", proj)
	}

	san := plug.SanitizeExportAccount(spi.PortableAccount{
		Credentials: json.RawMessage(`{"accessToken":"at","refreshToken":"rt","authRaw":{"accessToken":"at"},"usageRaw":{"big":1}}`),
	}, "encrypted")
	var got map[string]any
	if err := json.Unmarshal(san.Credentials, &got); err != nil {
		t.Fatalf("unmarshal sanitized creds: %v", err)
	}
	for _, stripped := range []string{"authRaw", "usageRaw"} {
		if _, leaked := got[stripped]; leaked {
			t.Fatalf("expected %s stripped on Cursor export", stripped)
		}
	}
	if got["accessToken"] != "at" || got["refreshToken"] != "rt" {
		t.Fatalf("expected essential Cursor creds preserved, got %+v", got)
	}
}
