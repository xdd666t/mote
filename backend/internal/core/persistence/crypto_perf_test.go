package persistence

import "testing"

func TestSecretVaultCachedAEADAndFingerprint(t *testing.T) {
	vault, err := OpenSecretVault(t.TempDir())
	if err != nil {
		t.Fatalf("OpenSecretVault failed: %v", err)
	}
	plain := `{"access_token":"tok_abc123","refresh_token":"ref_xyz"}`
	sealed, err := vault.Seal(plain)
	if err != nil {
		t.Fatalf("Seal failed: %v", err)
	}
	opened, err := vault.Open(sealed)
	if err != nil || opened != plain {
		t.Fatalf("Open mismatch: got %q err=%v", opened, err)
	}

	fp1 := vault.Fingerprint("ab", "c")
	fp2 := vault.Fingerprint("a", "bc")
	fp3 := vault.Fingerprint("ab", "c")
	if fp1 == "" || len(fp1) != 32 {
		t.Fatalf("unexpected fingerprint length: %q", fp1)
	}
	if fp1 == fp2 {
		t.Fatalf("expected length-prefixed HMAC to separate (ab,c) from (a,bc)")
	}
	if fp1 != fp3 {
		t.Fatalf("expected deterministic fingerprint")
	}
}

func BenchmarkSecretVaultOpen(b *testing.B) {
	vault, err := OpenSecretVault(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	sealed, err := vault.Seal(`{"access_token":"tok_abc123","refresh_token":"ref_xyz"}`)
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := vault.Open(sealed); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSecretVaultFingerprint(b *testing.B) {
	vault, err := OpenSecretVault(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = vault.Fingerprint("tok_abc123", "ref_xyz")
	}
}
