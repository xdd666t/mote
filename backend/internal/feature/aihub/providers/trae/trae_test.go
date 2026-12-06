package trae

import (
	"testing"

	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
)

func TestTraeDriverDescriptorAndByteCryptoRoundtrip(t *testing.T) {
	drv := NewDriver(providers.Deps{})
	if drv.ID() != model.PlatformTrae || drv.Descriptor().ID != model.PlatformTrae {
		t.Fatalf("unexpected trae descriptor: %+v", drv.Descriptor())
	}
	raw := []byte(`{"token":"secret-trae-token"}`)
	enc, err := ByteCryptoEncrypt(raw)
	if err != nil {
		t.Fatalf("ByteCryptoEncrypt: %v", err)
	}
	dec, ok := ByteCryptoDecrypt(enc)
	if !ok {
		t.Fatalf("ByteCryptoDecrypt failed")
	}
	if string(dec) != string(raw) {
		t.Fatalf("roundtrip mismatch: got %q want %q", string(dec), string(raw))
	}
	kp, err := GenerateDeviceKeyPair()
	if err != nil || kp.PrivateKeyPEM == "" || kp.PublicKeyPEM == "" {
		t.Fatalf("GenerateDeviceKeyPair failed: %v", err)
	}
}
