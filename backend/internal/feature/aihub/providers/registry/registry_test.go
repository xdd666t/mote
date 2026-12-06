package registry

import (
	"testing"

	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
)

func TestRegistryCoversAllKnownPlatforms(t *testing.T) {
	reg := New(providers.Deps{})
	descs := model.KnownPlatformDescriptors()
	if len(reg.All()) != len(descs) {
		t.Fatalf("registry count mismatch: got %d want %d", len(reg.All()), len(descs))
	}
	for _, d := range descs {
		drv, ok := reg.For(d.ID)
		if !ok {
			t.Fatalf("missing driver for platform %s", d.ID)
		}
		if drv.Descriptor().ID != d.ID {
			t.Fatalf("descriptor ID mismatch for %s: got %s", d.ID, drv.Descriptor().ID)
		}
	}
	if got := len(reg.CheckinDrivers()); got != 2 {
		// Trae & Qoder implement PlatformCheckinLogRecord CheckinDriver; WorkBuddy uses dedicated WorkBuddyCheckinLogRecord
		t.Fatalf("expected 2 PlatformCheckinLogRecord CheckinDrivers (trae, qoder), got %d", got)
	}
}
