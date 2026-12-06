package kiro

import (
	"testing"

	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
)

func TestKiroDriverDescriptorAndClientIDHash(t *testing.T) {
	drv := NewDriver(providers.Deps{})
	if drv.ID() != model.PlatformKiro || drv.Descriptor().ID != model.PlatformKiro {
		t.Fatalf("unexpected kiro descriptor: %+v", drv.Descriptor())
	}
	h := ComputeClientIDHash("https://view.awsapps.com/start")
	if len(h) != 40 {
		t.Fatalf("expected 40-char SHA1 hex hash, got %q", h)
	}
}
