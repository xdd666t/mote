package oauth

import (
	"context"
	"encoding/base64"
	"testing"

	"mote/backend/internal/feature/aihub/model"
)

func TestHelpersAndSessionManager(t *testing.T) {
	pay := base64.RawURLEncoding.EncodeToString([]byte(`{"email":"a@b.com","sub":"u1"}`))
	claims := DecodeJWTPayload("hdr." + pay + ".sig")
	if FirstString(claims, "email") != "a@b.com" {
		t.Fatalf("unexpected jwt claims: %+v", claims)
	}
	if PKCEChallenge("test-verifier") == "" {
		t.Fatal("expected non-empty PKCE challenge")
	}

	broadcasts := 0
	mgr := NewSessionManager(func() { broadcasts++ })
	ctx := mgr.Begin(context.Background(), model.OAuthSessionView{LoginID: "l1", Platform: model.PlatformCodex, Status: "pending"})
	if ctx.Err() != nil {
		t.Fatal("expected active session ctx")
	}
	mgr.SetPending(model.PlatformCodex, "pending-data")
	if mgr.GetPending(model.PlatformCodex) != "pending-data" {
		t.Fatal("pending data mismatch")
	}
	mgr.FinishWithNotice("l1", "completed", "", "", "", "")
	if snap := mgr.Snapshot(); snap == nil || snap.Status != "completed" {
		t.Fatalf("unexpected session snapshot: %+v", snap)
	}
	if mgr.GetPending(model.PlatformCodex) != nil {
		t.Fatal("completed session must clear pending slots")
	}
	mgr.Cancel("l1")
	if mgr.Snapshot() != nil || broadcasts < 3 {
		t.Fatalf("cancel failed, broadcasts=%d", broadcasts)
	}
}
