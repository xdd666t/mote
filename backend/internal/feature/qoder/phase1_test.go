package qoder

import (
	"os"
	"path/filepath"
	"testing"
)

func TestQoderCNIDESupportAndPortableRoot(t *testing.T) {
	cnSpec := specForChannel(ChannelCN)
	if !cnSpec.SupportsIDE || cnSpec.IDEDataDir != "QoderCN" {
		t.Fatalf("expected Qoder CN IDE enabled with QoderCN dir, got %+v", cnSpec)
	}

	root := t.TempDir()
	installDir := filepath.Join(root, "QoderPortable")
	dataDir := filepath.Join(installDir, "data")
	exePath := filepath.Join(installDir, "Qoder.exe")
	_ = os.MkdirAll(dataDir, 0o700)
	_ = os.WriteFile(exePath, []byte("stub"), 0o600)

	got := resolveQoderPortableUserData(exePath, true)
	want := filepath.Join(dataDir, "user-data")
	if got != want {
		t.Fatalf("expected portable user-data %q, got %q", want, got)
	}

	// product.json with "target" disables portable mode
	prodPath := filepath.Join(installDir, "resources", "app", "product.json")
	_ = os.MkdirAll(filepath.Dir(prodPath), 0o700)
	_ = os.WriteFile(prodPath, []byte(`{"target":"user"}`), 0o600)
	if got2 := resolveQoderPortableUserData(exePath, true); got2 != "" {
		t.Fatalf("expected portable disabled when product.json has target, got %q", got2)
	}
}
