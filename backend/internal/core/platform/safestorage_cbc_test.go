package platform

import (
	"bytes"
	"encoding/hex"
	"testing"
)

func TestSafeStorageCBCVectorsAndRoundtrip(t *testing.T) {
	// Chromium Linux v10 已知公开向量：PBKDF2-HMAC-SHA1("peanuts", "saltysalt", 1, 16)
	peanutsKey, err := DeriveSafeStorageCBCKey("peanuts", 1)
	if err != nil {
		t.Fatalf("DeriveSafeStorageCBCKey(peanuts): %v", err)
	}
	if got := hex.EncodeToString(peanutsKey); got != "fd621fe5a2b402539dfa147ca9272778" {
		t.Fatalf("unexpected peanuts key vector: %s", got)
	}

	emptyKey, err := DeriveSafeStorageCBCKey("", 1)
	if err != nil {
		t.Fatalf("DeriveSafeStorageCBCKey(empty): %v", err)
	}
	if got := hex.EncodeToString(emptyKey); got != "d0d0ec9c7d77d43ac54187fa4818d17f" {
		t.Fatalf("unexpected empty key vector: %s", got)
	}

	// macOS v10 (1003 iterations) roundtrip
	macKey, err := DeriveSafeStorageCBCKey("sample-macos-keychain-pass", 1003)
	if err != nil {
		t.Fatalf("DeriveSafeStorageCBCKey(macos): %v", err)
	}
	plain := []byte(`{"accessToken":"secret-session-token","account":"demo@example.com"}`)
	enc, err := EncryptSafeStorageCBC(safeStorageV10Pref, macKey, plain)
	if err != nil {
		t.Fatalf("EncryptSafeStorageCBC: %v", err)
	}
	if !bytes.HasPrefix(enc, safeStorageV10Pref) {
		t.Fatalf("expected v10 prefix")
	}
	dec, err := DecryptSafeStorageCBC(safeStorageV10Pref, macKey, enc)
	if err != nil || !bytes.Equal(dec, plain) {
		t.Fatalf("DecryptSafeStorageCBC mismatch: (%q, %v)", string(dec), err)
	}

	// Wrong key must fail PKCS7 validation
	if _, err := DecryptSafeStorageCBC(safeStorageV10Pref, peanutsKey, enc); err == nil {
		t.Fatalf("expected wrong key decryption to fail")
	}

	// Linux v11 roundtrip
	linuxV11Key, err := DeriveSafeStorageCBCKey("gnome-keyring-secret-value", 1)
	if err != nil {
		t.Fatalf("DeriveSafeStorageCBCKey(linux v11): %v", err)
	}
	encV11, err := EncryptSafeStorageCBC(safeStorageV11Pref, linuxV11Key, plain)
	if err != nil {
		t.Fatalf("EncryptSafeStorageCBC(v11): %v", err)
	}
	decV11, err := DecryptSafeStorageCBC(safeStorageV11Pref, linuxV11Key, encV11)
	if err != nil || !bytes.Equal(decV11, plain) {
		t.Fatalf("DecryptSafeStorageCBC(v11) mismatch: (%q, %v)", string(decV11), err)
	}

	names := extractSafeStorageAppNames("/Users/dev/Library/Application Support/Code - Insiders")
	if len(names) == 0 || names[0] != "Code - Insiders" {
		t.Fatalf("unexpected app names: %+v", names)
	}
}
