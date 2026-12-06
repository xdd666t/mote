package antigravity

import (
	"strings"
	"testing"

	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
)

func TestAntigravityDriverDescriptorAndIsolationEnv(t *testing.T) {
	drv := NewDriver(providers.Deps{})
	if drv.ID() != model.PlatformAntigravity || drv.Descriptor().ID != model.PlatformAntigravity {
		t.Fatalf("unexpected antigravity descriptor: %+v", drv.Descriptor())
	}
	env := DesktopIsolatedEnv("/tmp/ag-iso-test")
	joined := strings.Join(env, "\n")
	if !strings.Contains(joined, DesktopForceFileTokenEnv+"=1") {
		t.Fatalf("expected isolation env marker %s=1, got %q", DesktopForceFileTokenEnv, joined)
	}
	if got := NormalizeSubscriptionTier("ultra lite"); got != "ULTRA LITE" {
		t.Fatalf("expected ULTRA LITE, got %q", got)
	}
}
