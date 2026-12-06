package workbuddy

import (
	"testing"

	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
)

func TestWorkBuddyDriverDescriptorAndSessionCrypto(t *testing.T) {
	drv := NewDriver(providers.Deps{})
	if drv.ID() != model.PlatformWorkBuddy || drv.Descriptor().ID != model.PlatformWorkBuddy {
		t.Fatalf("unexpected workbuddy descriptor: %+v", drv.Descriptor())
	}
	var rawKey [32]byte
	copy(rawKey[:], []byte("0123456789abcdef0123456789abcdef"))
	key := NewOfficialKey(rawKey)
	plain := map[string]any{
		"auth":    map[string]any{"accessToken": "tok-abc"},
		"account": map[string]any{"uid": "wb-u1", "nickname": "Alice"},
	}
	enc, err := EncodeSessionWithKey(plain, key)
	if err != nil {
		t.Fatalf("EncodeSessionWithKey: %v", err)
	}
	if !ContainsEncryptedWrapper(enc) {
		t.Fatalf("expected encrypted wrapper")
	}
	if err := DecodeSessionWithKey(enc, key); err != nil {
		t.Fatalf("DecodeSessionWithKey: %v", err)
	}
}
