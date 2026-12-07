package platform

import "testing"

func TestCredentialSpecHelpersAndNofileTarget(t *testing.T) {
	spec := CredentialSpec{
		Service:                 "https://zed.dev",
		Account:                 "u-100",
		WindowsTarget:           "zed:url=https://zed.dev",
		Kind:                    CredentialKindInternet,
		ClearServiceBeforeWrite: true,
	}
	if spec.EffectiveKind() != CredentialKindInternet {
		t.Fatalf("unexpected kind: %s", spec.EffectiveKind())
	}
	if spec.EffectiveService() != "https://zed.dev" {
		t.Fatalf("unexpected service: %s", spec.EffectiveService())
	}
	if spec.EffectiveAccount() != "u-100" {
		t.Fatalf("unexpected account: %s", spec.EffectiveAccount())
	}
	if spec.EffectiveWindowsTarget() != "zed:url=https://zed.dev" {
		t.Fatalf("unexpected win target: %s", spec.EffectiveWindowsTarget())
	}

	generic := CredentialSpec{Service: "gemini", Account: "antigravity"}
	if generic.EffectiveKind() != CredentialKindGeneric {
		t.Fatalf("expected generic kind, got %s", generic.EffectiveKind())
	}
	if generic.EffectiveWindowsTarget() != "gemini" {
		t.Fatalf("expected fallback windows target, got %s", generic.EffectiveWindowsTarget())
	}

	if got := TargetNofileSoftLimit(256, 65536); got != 4096 {
		t.Fatalf("TargetNofileSoftLimit(256, 65536) = %d, want 4096", got)
	}
	if got := TargetNofileSoftLimit(256, 1024); got != 1024 {
		t.Fatalf("TargetNofileSoftLimit(256, 1024) = %d, want 1024", got)
	}
	if got := TargetNofileSoftLimit(8192, 65536); got != 8192 {
		t.Fatalf("TargetNofileSoftLimit(8192, 65536) = %d, want 8192", got)
	}
}
