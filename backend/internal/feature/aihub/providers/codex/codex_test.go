package codex

import (
	"os"
	"path/filepath"
	"testing"

	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
)

func TestCodexDriverDescriptorAndGuards(t *testing.T) {
	drv := NewDriver(providers.Deps{})
	if drv.ID() != model.PlatformCodex || drv.Descriptor().ID != model.PlatformCodex {
		t.Fatalf("unexpected codex descriptor: %+v", drv.Descriptor())
	}
	kind, reauth, revoked, _ := ClassifyAuthError("refresh_token_reused", "")
	if kind != AuthErrReused || !reauth || !revoked {
		t.Fatalf("expected refresh_token_reused classified as reused+reauth+revoked, got kind=%s reauth=%v revoked=%v", kind, reauth, revoked)
	}
	used := 33.2
	if got := RemainingPct(&WindowInfo{UsedPercent: &used}); got != 67 {
		t.Fatalf("expected RemainingPct(33.2)=67, got %d", got)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(`cli_auth_credentials_store = "ephemeral"`+"\n"), 0o600); err != nil {
		t.Fatalf("write config.toml: %v", err)
	}
	if mode := ParseCredStoreMode(dir); mode != CredStoreEphemeral {
		t.Fatalf("expected ephemeral store mode, got %s", mode)
	}
}
