package cursor

import (
	"testing"

	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
)

func TestCursorDriverDescriptorAndTokenNormalize(t *testing.T) {
	drv := NewDriver(providers.Deps{})
	if drv.ID() != model.PlatformCursor || drv.Descriptor().ID != model.PlatformCursor {
		t.Fatalf("unexpected cursor descriptor: %+v", drv.Descriptor())
	}
	tok, uid := NormalizeAccessToken("WorkosCursorSessionToken=user_123%3A%3Ajwt.body.sig; Path=/")
	if tok != "jwt.body.sig" || uid != "user_123" {
		t.Fatalf("unexpected normalize result: tok=%q uid=%q", tok, uid)
	}
}
