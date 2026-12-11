package spi

import (
	"strings"
	"testing"
	"time"
)

func TestProxyURLFormattingAndRedaction(t *testing.T) {
	if got := FormatHostForURL("2001:db8::1"); got != "[2001:db8::1]" {
		t.Fatalf("expected bracketed IPv6, got %q", got)
	}
	if got := FormatHostForURL("[::1]"); got != "[::1]" {
		t.Fatalf("should not double-bracket IPv6, got %q", got)
	}
	if got := FormatHostForURL("proxy.local"); got != "proxy.local" {
		t.Fatalf("unexpected hostname: %q", got)
	}

	if got := FormatRedactedProxyEndpoint("socks5h", "10.0.0.2", 1080, "alice", true); got != "socks5h://alice:***@10.0.0.2:1080" {
		t.Fatalf("unexpected redacted endpoint: %q", got)
	}
	if got := FormatRedactedProxyEndpoint("", "10.0.0.2", 8080, "", true); got != "http://***@10.0.0.2:8080" {
		t.Fatalf("unexpected password-only redacted endpoint: %q", got)
	}
	if got := RedactRawProxyURL("http://bob:topsecret@proxy.example:3128"); got != "http://bob:***@proxy.example:3128" {
		t.Fatalf("unexpected RedactRawProxyURL: %q", got)
	}
	if got := RedactRawProxyURL("http://proxy.example:3128"); got != "http://proxy.example:3128" {
		t.Fatalf("no-auth URL should remain unchanged, got %q", got)
	}

	if p := ParsePortInt("9090", "http"); p != 9090 {
		t.Fatalf("expected 9090, got %d", p)
	}
	if p := ParsePortInt("bad", "https"); p != 443 {
		t.Fatalf("expected https default 443, got %d", p)
	}
	if p := ParsePortInt("", "socks5h"); p != 1080 {
		t.Fatalf("expected socks5h default 1080, got %d", p)
	}
	if p := ParsePortInt("99999", "http"); p != 8080 {
		t.Fatalf("out-of-range port should fallback to 8080, got %d", p)
	}

	// ProxyBindingConfig.PublicCopy strips sealed auth and redacts CustomURL
	cfg := ProxyBindingConfig{
		Mode:             ProxyModeCustom,
		CustomURL:        "http://u:pass123@1.2.3.4:8888",
		CustomAuthSealed: "vault:sealed-blob",
	}
	pub := cfg.PublicCopy()
	if pub.CustomAuthSealed != "" {
		t.Fatalf("PublicCopy must strip CustomAuthSealed")
	}
	if strings.Contains(pub.CustomURL, "pass123") || pub.CustomURL != "http://u:***@1.2.3.4:8888" {
		t.Fatalf("PublicCopy leaked secret or failed redaction: %q", pub.CustomURL)
	}
	if !cfg.WebRTCGuardEnabled() {
		t.Fatalf("nil WebRTCLeakGuard should default to true")
	}
	off := false
	cfg.WebRTCLeakGuard = &off
	if cfg.WebRTCGuardEnabled() {
		t.Fatalf("explicit false WebRTCLeakGuard should return false")
	}

	// ResolvedProxySpec methods
	spec := ResolvedProxySpec{
		Mode:     ProxyModeCustom,
		Scheme:   "socks5h",
		Host:     "127.0.0.1",
		Port:     1080,
		Username: "u",
		Password: "p",
	}
	if !spec.HasAuth() || !spec.NeedsLocalBridge() {
		t.Fatalf("expected socks5h with auth to report HasAuth & NeedsLocalBridge")
	}
	if got := spec.RawURL(); got != "socks5h://u:p@127.0.0.1:1080" {
		t.Fatalf("unexpected RawURL: %q", got)
	}
	if got := spec.RedactedEndpoint(); got != "socks5h://u:***@127.0.0.1:1080" {
		t.Fatalf("unexpected RedactedEndpoint: %q", got)
	}

	plainHTTP := ResolvedProxySpec{Mode: ProxyModeCustom, Scheme: "http", Host: "10.0.0.1", Port: 8080}
	if plainHTTP.HasAuth() || plainHTTP.NeedsLocalBridge() {
		t.Fatalf("plain no-auth HTTP proxy should not need local bridge")
	}
	if got := (ResolvedProxySpec{Mode: ProxyModeDirect}).RedactedEndpoint(); got != "direct" {
		t.Fatalf("expected direct, got %q", got)
	}
	if got := (ResolvedProxySpec{Mode: ProxyModeInherit}).RedactedEndpoint(); got != "inherit" {
		t.Fatalf("expected inherit, got %q", got)
	}

	// StoredProxyProfile.ToView hides PasswordSealed
	view := (StoredProxyProfile{
		ID:              "px_1",
		Name:            "SG",
		Scheme:          "http",
		Host:            "1.2.3.4",
		Port:            8080,
		Username:        "usr",
		PasswordSealed:  "sealed-secret",
		ExpectedCountry: " sg ",
		LastProbe:       &ProxyProbeResult{Reachable: true, ExitIP: "1.2.3.4"},
	}).ToView()
	if !view.HasPassword || view.ExpectedCountry != "SG" || view.DisplayEndpoint != "http://usr:***@1.2.3.4:8080" {
		t.Fatalf("unexpected ToView: %+v", view)
	}
}

func TestGlobalSettingsNormalizationQuietHoursAndTiers(t *testing.T) {
	gs := GlobalAISettings{
		DisplayCurrency: "invalid",
		PricingMode:     "bogus",
		RefreshStrategy: QuotaRefreshStrategySettings{
			Mode:                 "unknown",
			ActiveRefreshMinutes: 5,   // clamps up to 15
			AutoRefreshMinutes:   200, // clamps down to 120
			QuietHoursStart:      "99:99",
			QuietHoursEnd:        "bad",
			LocalPollSeconds:     3,   // clamps up to 10
			BudgetSourceMode:     "?",
			FloorClampPct:        99,  // clamps down to 10
		},
		AutoBackup: AutoBackupSettings{Format: "weird"},
	}
	NormalizeGlobalAISettings(&gs)
	if gs.DisplayCurrency != "USD" || gs.PricingMode != "standard" {
		t.Fatalf("unexpected currency/pricing normalization: %+v", gs)
	}
	if gs.RefreshStrategy.Mode != "hybrid" || gs.RefreshStrategy.ActiveRefreshMinutes != 15 || gs.RefreshStrategy.AutoRefreshMinutes != 120 {
		t.Fatalf("unexpected refresh strategy clamp: %+v", gs.RefreshStrategy)
	}
	if gs.RefreshStrategy.QuietHoursStart != "00:00" || gs.RefreshStrategy.QuietHoursEnd != "07:00" || gs.RefreshStrategy.LocalPollSeconds != 10 || gs.RefreshStrategy.FloorClampPct != 10 {
		t.Fatalf("unexpected quiet/poll/floor normalization: %+v", gs.RefreshStrategy)
	}
	if gs.AutoBackup.IntervalHours != 24 || gs.AutoBackup.Format != "vault" {
		t.Fatalf("unexpected autobackup defaults: %+v", gs.AutoBackup)
	}

	// Quiet hours across midnight (23:00 - 07:00) and daytime (09:00 - 17:00)
	overnight := QuotaRefreshStrategySettings{QuietHoursEnabled: true, QuietHoursStart: "23:00", QuietHoursEnd: "07:00"}
	if !IsTimeInQuietHours(overnight, time.Date(2026, 1, 1, 23, 30, 0, 0, time.UTC)) {
		t.Fatalf("23:30 should be inside overnight quiet hours")
	}
	if !IsTimeInQuietHours(overnight, time.Date(2026, 1, 1, 3, 0, 0, 0, time.UTC)) {
		t.Fatalf("03:00 should be inside overnight quiet hours")
	}
	if IsTimeInQuietHours(overnight, time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)) {
		t.Fatalf("12:00 should be outside overnight quiet hours")
	}
	daytime := QuotaRefreshStrategySettings{QuietHoursEnabled: true, QuietHoursStart: "09:00", QuietHoursEnd: "17:00"}
	if !IsTimeInQuietHours(daytime, time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)) || IsTimeInQuietHours(daytime, time.Date(2026, 1, 1, 17, 0, 0, 0, time.UTC)) {
		t.Fatalf("unexpected daytime quiet hours boundary")
	}

	// Platform auto-refresh toggle
	rs := QuotaRefreshStrategySettings{PlatformAutoRefresh: map[string]bool{"alpha": false}}
	if IsPlatformAutoRefreshEnabled(rs, "ALPHA") {
		t.Fatalf("disabled platform should return false")
	}
	if !IsPlatformAutoRefreshEnabled(rs, "beta") {
		t.Fatalf("unlisted platform should default true")
	}

	// NormalizeTierKey
	cases := map[string]string{
		"":            "FREE",
		"Ultra Lite":  "ULTRA_LITE",
		"Max 5x":      "ULTRA_LITE",
		"Flagship":    "ULTRA",
		"Team Plan":   "ENTERPRISE",
		"Pro Plus":    "PRO",
		"Trial 14d":   "TRIAL",
		"API Key":     "API_KEY",
		"免费版":        "FREE",
	}
	for in, want := range cases {
		if got := NormalizeTierKey(in); got != want {
			t.Fatalf("NormalizeTierKey(%q) = %q, want %q", in, got, want)
		}
	}

	// StableID determinism, MaskSecret, PortableBundleV2.PlatformAccountCounts
	if StableID("acc", " Alice@Example.COM ") != StableID("acc", "alice@example.com") {
		t.Fatalf("StableID should normalize case and whitespace")
	}
	if got := MaskSecret("short"); got != "****" {
		t.Fatalf("short secret mask = %q", got)
	}
	if got := MaskSecret("sk-1234567890abcdef"); !strings.HasPrefix(got, "sk-123") || !strings.HasSuffix(got, "cdef") {
		t.Fatalf("unexpected MaskSecret: %q", got)
	}
	bundle := PortableBundleV2{Accounts: []PortableAccount{
		{Platform: "alpha"}, {Platform: "ALPHA"}, {Platform: "beta"}, {Platform: "  "},
	}}
	counts := bundle.PlatformAccountCounts()
	if counts["alpha"] != 2 || counts["beta"] != 1 || len(counts) != 2 {
		t.Fatalf("unexpected PlatformAccountCounts: %+v", counts)
	}
}

func TestDefaultGlobalAISettingsAndScheduledPollingResetV1(t *testing.T) {
	def := DefaultGlobalAISettings()
	if def.RefreshStrategy.ActiveRefreshMinutes != 0 || def.RefreshStrategy.AutoRefreshMinutes != 0 {
		t.Fatalf("default scheduled polling intervals must both be 0, got active=%d auto=%d",
			def.RefreshStrategy.ActiveRefreshMinutes, def.RefreshStrategy.AutoRefreshMinutes)
	}
	if !def.ScheduledPollingResetV1 {
		t.Fatalf("DefaultGlobalAISettings must set ScheduledPollingResetV1=true")
	}

	// 旧配置首次迁移：清空 ActiveRefreshMinutes / AutoRefreshMinutes（含 QuotaRefreshCustomProfile）并将 remote_first 降回 hybrid
	legacy := GlobalAISettings{
		RefreshStrategy: QuotaRefreshStrategySettings{
			Mode:                 "remote_first",
			ActiveRefreshMinutes: 15,
			AutoRefreshMinutes:   30,
		},
		QuotaRefreshCustomProfile: &QuotaRefreshStrategySettings{
			Mode:                 "custom",
			ActiveRefreshMinutes: 30,
			AutoRefreshMinutes:   60,
		},
	}
	if !EnforceScheduledPollingResetV1(&legacy) {
		t.Fatalf("expected EnforceScheduledPollingResetV1 to return true for unmigrated settings")
	}
	if !legacy.ScheduledPollingResetV1 || legacy.RefreshStrategy.Mode != "hybrid" ||
		legacy.RefreshStrategy.ActiveRefreshMinutes != 0 || legacy.RefreshStrategy.AutoRefreshMinutes != 0 {
		t.Fatalf("unexpected migrated RefreshStrategy: %+v (flag=%v)", legacy.RefreshStrategy, legacy.ScheduledPollingResetV1)
	}
	if legacy.QuotaRefreshCustomProfile.ActiveRefreshMinutes != 0 || legacy.QuotaRefreshCustomProfile.AutoRefreshMinutes != 0 {
		t.Fatalf("expected QuotaRefreshCustomProfile intervals reset to 0, got %+v", legacy.QuotaRefreshCustomProfile)
	}

	// 已迁移后若用户主动再次开启定时轮询，不得被重复清零
	legacy.RefreshStrategy.Mode = "custom"
	legacy.RefreshStrategy.ActiveRefreshMinutes = 15
	legacy.RefreshStrategy.AutoRefreshMinutes = 60
	if EnforceScheduledPollingResetV1(&legacy) {
		t.Fatalf("expected EnforceScheduledPollingResetV1 to be no-op once ScheduledPollingResetV1=true")
	}
	if legacy.RefreshStrategy.ActiveRefreshMinutes != 15 || legacy.RefreshStrategy.AutoRefreshMinutes != 60 {
		t.Fatalf("expected opt-in intervals preserved after migration, got %+v", legacy.RefreshStrategy)
	}
}
