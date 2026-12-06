//go:build windows

package platform

import (
	"bytes"
	"testing"
)

func TestDPAPIProtectAndUnprotectRoundtrip(t *testing.T) {
	if !SupportsDPAPI() {
		t.Fatal("expected SupportsDPAPI() == true on Windows")
	}
	plain := []byte("0123456789abcdef0123456789abcdef")
	blob, err := DPAPIProtect(plain)
	if err != nil {
		t.Fatalf("DPAPIProtect failed: %v", err)
	}
	if bytes.Equal(blob, plain) || bytes.Contains(blob, plain) {
		t.Fatal("DPAPI blob unexpectedly contains plaintext")
	}
	got, err := DPAPIUnprotect(blob)
	if err != nil {
		t.Fatalf("DPAPIUnprotect failed: %v", err)
	}
	if !bytes.Equal(got, plain) {
		t.Fatalf("DPAPI roundtrip mismatch: got %x, want %x", got, plain)
	}
}

func TestDPAPIWithEntropyRejectsWrongEntropyAndTampering(t *testing.T) {
	plain := []byte("super-secret-master-key-32bytes!")
	entropy := []byte("mote:test-entropy:v1")

	blob, err := DPAPIProtectWithEntropy(plain, entropy, "Mote Test Key")
	if err != nil {
		t.Fatalf("DPAPIProtectWithEntropy failed: %v", err)
	}

	got, err := DPAPIUnprotectWithEntropy(blob, entropy)
	if err != nil {
		t.Fatalf("DPAPIUnprotectWithEntropy failed: %v", err)
	}
	if !bytes.Equal(got, plain) {
		t.Fatalf("entropy roundtrip mismatch")
	}

	if _, wrongErr := DPAPIUnprotectWithEntropy(blob, []byte("mote:wrong-entropy")); wrongErr == nil {
		t.Fatal("expected wrong entropy to fail DPAPI unprotect")
	}
	if _, noEntropyErr := DPAPIUnprotect(blob); noEntropyErr == nil {
		t.Fatal("expected missing entropy to fail DPAPI unprotect")
	}

	tampered := append([]byte(nil), blob...)
	tampered[len(tampered)-1] ^= 0xFF
	if _, tamperErr := DPAPIUnprotectWithEntropy(tampered, entropy); tamperErr == nil {
		t.Fatal("expected tampered DPAPI blob to fail unprotect")
	}
}
