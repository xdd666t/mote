package aihub

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCursorSessionTokenAndDPoPBlock(t *testing.T) {
	jwt := makeFakeJWT(map[string]any{
		"sub":   "auth0|user_01JCURSOR",
		"email": "coder@cursor.sh",
		"exp":   time.Now().Add(time.Hour).Unix(),
	})
	if got, _ := normalizeCursorAccessToken("user_01JCURSOR::" + jwt); got != jwt {
		t.Fatalf("failed to strip :: prefix: got %q", got)
	}
	if got, _ := normalizeCursorAccessToken("user_01JCURSOR%3A%3A" + jwt); got != jwt {
		t.Fatalf("failed to strip %%3A%%3A prefix: got %q", got)
	}

	// DPoP token_type blocked
	if _, err := parseCursorPollResponse([]byte(`{"accessToken":"at","refreshToken":"rt","tokenType":"DPoP"}`)); err == nil || !strings.Contains(err.Error(), "CURSOR_OAUTH_DEVICE_BOUND") {
		t.Fatalf("expected DPoP hard block, got %v", err)
	}
	// session_rt_ prefix blocked
	if _, err := parseCursorPollResponse([]byte(`{"accessToken":"at","refreshToken":"session_rt_device_bound_123"}`)); err == nil || !strings.Contains(err.Error(), "CURSOR_OAUTH_DEVICE_BOUND") {
		t.Fatalf("expected session_rt_ hard block, got %v", err)
	}
	// Normal OAuth response accepted
	parsed, err := parseCursorPollResponse([]byte(`{"accessToken":"` + jwt + `","refreshToken":"rt_normal_ok","authId":"coder@cursor.sh"}`))
	if err != nil || parsed.AccessToken != jwt || parsed.Email != "coder@cursor.sh" {
		t.Fatalf("expected normal cursor poll accepted, got %+v err=%v", parsed, err)
	}
}

func TestCursorLocalStateDBSingleTxSwitch(t *testing.T) {
	rt, _, cleanup := newFourPlatformTestRuntime(t)
	defer cleanup()
	ctx := context.Background()

	dbPath := rt.cursorStateDBPath()
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		t.Fatalf("mkdir cursor state dir: %v", err)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	_, _ = db.Exec(`CREATE TABLE ItemTable (key TEXT UNIQUE ON CONFLICT REPLACE, value BLOB)`)
	jwt1 := makeFakeJWT(map[string]any{"sub": "auth0|u_one", "exp": time.Now().Add(time.Hour).Unix()})
	_, _ = db.Exec(`INSERT INTO ItemTable (key, value) VALUES
		('cursorAuth/accessToken', ?),
		('cursorAuth/refreshToken', 'rt_cursor_1'),
		('cursorAuth/cachedEmail', 'one@cursor.sh'),
		('cursorAuth/stripeMembershipType', 'pro'),
		('cursorAuth/stripeSubscriptionStatus', 'active'),
		('cursorAuth/cachedSignUpType', 'Auth_0'),
		('cursorAuth/stripeMembershipAuthId', 'auth0|u_one')`, jwt1)
	_ = db.Close()

	snap, err := rt.ImportLocalWithTarget(ctx, PlatformCursor, "")
	if err != nil {
		t.Fatalf("ImportLocal cursor failed: %v", err)
	}
	if len(snap.CursorAccounts) != 1 || snap.CursorAccounts[0].Email != "one@cursor.sh" {
		t.Fatalf("expected 1 cursor account, got %+v", snap.CursorAccounts)
	}

	jwt2 := makeFakeJWT(map[string]any{"sub": "auth0|u_two", "exp": time.Now().Add(time.Hour).Unix()})
	acc2, err := rt.upsertCursorAccount(ctx, cursorUpsertInput{
		Email:              "two@cursor.sh",
		AuthID:             "auth0|u_two",
		MembershipType:     "ultra",
		SubscriptionStatus: "active",
		AccessToken:        jwt2,
		RefreshToken:       "rt_cursor_2",
	})
	if err != nil {
		t.Fatalf("upsert cursor2: %v", err)
	}
	noRestart := false
	res, err := rt.SwitchAccountWithOptions(ctx, SwitchAccountOptions{
		Platform:      PlatformCursor,
		AccountID:     acc2.ID,
		RestartClient: &noRestart,
	})
	if err != nil || res.SnapshotID == "" {
		t.Fatalf("switch cursor failed: res=%+v err=%v", res, err)
	}

	reRead, err := rt.readCursorLocalAuth()
	if err != nil {
		t.Fatalf("re-read state.vscdb: %v", err)
	}
	if reRead.Email != "two@cursor.sh" || reRead.AccessToken != jwt2 || reRead.MembershipType != "ultra" {
		t.Fatalf("switched state.vscdb mismatch: %+v", reRead)
	}
}

func buildTestGRPCWebWalletBody(rawProtoVarint uint64) []byte {
	// Inner Cent message: field 1 (wire 0 varint) = rawProtoVarint
	var inner bytes.Buffer
	var tmp [binary.MaxVarintLen64]byte
	n := binary.PutUvarint(tmp[:], (1<<3)|0)
	inner.Write(tmp[:n])
	n = binary.PutUvarint(tmp[:], rawProtoVarint)
	inner.Write(tmp[:n])

	// Outer Wallet message: field 2 (wire 2 length-delimited) = inner
	var outer bytes.Buffer
	n = binary.PutUvarint(tmp[:], (2<<3)|2)
	outer.Write(tmp[:n])
	n = binary.PutUvarint(tmp[:], uint64(inner.Len()))
	outer.Write(tmp[:n])
	outer.Write(inner.Bytes())

	// gRPC-Web data frame (0x00) + trailer frame (0x80)
	var frame bytes.Buffer
	frame.WriteByte(0x00)
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(outer.Len()))
	frame.Write(lenBuf[:])
	frame.Write(outer.Bytes())

	trailer := []byte("grpc-status: 0\r\n")
	frame.WriteByte(0x80)
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(trailer)))
	frame.Write(lenBuf[:])
	frame.Write(trailer)
	return frame.Bytes()
}

func TestCursorGRPCWebWalletAndQuotaParse(t *testing.T) {
	// Credit balance of $15.50 (1550 cents) is encoded as -1550 in two's complement varint
	neg1550 := int64(-1550)
	bal, ok, err := decodeCursorWalletBalanceGRPCWeb(buildTestGRPCWebWalletBody(uint64(neg1550)))
	if err != nil || !ok || bal != 1550 {
		t.Fatalf("expected wallet balance +1550 cents, got bal=%d ok=%v err=%v", bal, ok, err)
	}

	// Overdrawn/owe $5.00 (+500 raw -> -500 cents balance)
	balNeg, ok, err := decodeCursorWalletBalanceGRPCWeb(buildTestGRPCWebWalletBody(500))
	if err != nil || !ok || balNeg != -500 {
		t.Fatalf("expected wallet balance -500 cents, got bal=%d ok=%v err=%v", balNeg, ok, err)
	}

	summary := map[string]any{
		"membershipType":   "pro_plus",
		"billingCycleEnd":  time.Now().Add(72 * time.Hour).UTC().Format(time.RFC3339),
		"individualUsage": map[string]any{
			"plan": map[string]any{
				"totalPercentUsed": float64(35),
				"autoPercentUsed":  float64(20),
				"apiPercentUsed":   float64(15),
				"used":             float64(700),
				"limit":            float64(2000),
			},
			"onDemand": map[string]any{
				"enabled": true,
				"used":    float64(120),
				"limit":   float64(5000),
			},
		},
	}
	summary["creditsSnapshot"] = map[string]any{
		"balanceCents": bal,
	}
	sand := &CursorSandUsage{PercentUsed: 12.5}
	q := parseCursorQuota("pro_plus", false, summary, sand)
	if q.PlanBadge != "PRO_PLUS" || !q.HasUsage || q.RemainingPercent != 65 {
		t.Fatalf("unexpected cursor quota: %+v", q)
	}
	if q.SandUsage == nil || q.SandUsage.PercentUsed != 12.5 {
		t.Fatalf("expected sand usage preserved: %+v", q.SandUsage)
	}
}
