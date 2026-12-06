package fingerprint

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"mote/backend/internal/core/logging"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/store"
)

func TestServiceGenerateApplyAndReadBack(t *testing.T) {
	repo := store.NewRepository(nil, logging.NewLogger(20))
	svc := NewService(repo, nil)
	fp, err := svc.GenerateProfile(context.Background(), "Isolated Test", model.PlatformCursor)
	if err != nil {
		t.Fatalf("GenerateProfile: %v", err)
	}
	if len(fp.MachineID) != 64 || !strings.HasPrefix(fp.SqmID, "{") {
		t.Fatalf("invalid generated fingerprint: %+v", fp)
	}

	profileDir := filepath.Join(t.TempDir(), "profile")
	if err := ApplyVSCodeFingerprint(profileDir, fp, true); err != nil {
		t.Fatalf("ApplyVSCodeFingerprint: %v", err)
	}
	got, ok := ReadFingerprintFromUserDataDir(profileDir)
	if !ok || got.MachineID != fp.MachineID || got.DevDeviceID != fp.DevDeviceID {
		t.Fatalf("read back fingerprint mismatch: ok=%v got=%+v", ok, got)
	}
}
