package model

import (
	"testing"
	"time"
)

func TestModelStateV4DefaultsAndNormalization(t *testing.T) {
	st := DefaultStateV4()
	if st.Version != 4 || st.ActiveAccountIDs == nil || st.CodexAccounts == nil {
		t.Fatalf("unexpected default v4 state: %+v", st)
	}

	var empty PersistedHubStateV4
	NormalizeLoadedStateV4(&empty)
	if empty.Version != 4 || empty.TraeAccounts == nil || empty.ProxyProfiles == nil || empty.FingerprintProfiles == nil {
		t.Fatalf("NormalizeLoadedStateV4 left nil collections")
	}
	if !empty.Settings.QuotaRefreshStrategy.LocalProjectAntigravity {
		t.Fatalf("expected QuotaRefreshStrategy defaults applied on normalization")
	}
}

func TestModelCheckAntigravityOAuthScopeAndQuietHours(t *testing.T) {
	if missing, _ := CheckAntigravityOAuthScope(""); missing {
		t.Fatal("empty scope should not trigger false positive")
	}
	if missing, _ := CheckAntigravityOAuthScope("openid email " + AGRequiredAICodeScope); missing {
		t.Fatal("scope containing aicode should pass")
	}
	if missing, warn := CheckAntigravityOAuthScope("openid email"); !missing || warn == "" {
		t.Fatal("scope missing aicode should warn")
	}

	cfg := DefaultQuotaRefreshStrategySettings()
	cfg.QuietHoursEnabled = true
	cfg.QuietHoursStart = "23:00"
	cfg.QuietHoursEnd = "07:00"
	late := time.Date(2026, 12, 6, 23, 30, 0, 0, time.UTC)
	early := time.Date(2026, 12, 6, 3, 15, 0, 0, time.UTC)
	noon := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	if !IsTimeInQuietHours(cfg, late) || !IsTimeInQuietHours(cfg, early) || IsTimeInQuietHours(cfg, noon) {
		t.Fatal("cross-midnight quiet hours check failed")
	}
}

func TestModelKnownPlatformDescriptors(t *testing.T) {
	descs := KnownPlatformDescriptors()
	if len(descs) != 7 {
		t.Fatalf("expected 7 built-in platform descriptors, got %d", len(descs))
	}
	for _, d := range descs {
		if d.ID == "" || d.ShortName == "" || d.MicroCode == "" || d.BrandColorLight == "" || d.BrandColorDark == "" {
			t.Fatalf("incomplete descriptor: %+v", d)
		}
	}
}
