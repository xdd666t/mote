package geminidesktop

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/contract"
)

const (
	PlatformID           = "geminidesktop"
	macBundleID          = "com.google.GeminiMacOS"
	keychainServiceName  = "Gemini Safe Storage"
	keychainAccountName  = "Gemini Keys"
	robinServiceOrigin   = "https://robinfrontend-pa.googleapis.com"
	robinServiceName     = "assistant.mobile.robin.RobinService"
	googleAuthURL        = "https://accounts.google.com/o/oauth2/auth"
	googleTokenURL       = "https://www.googleapis.com/oauth2/v4/token"
	googleUserInfoURL    = "https://www.googleapis.com/oauth2/v2/userinfo"
	oauthEnvClientID     = "MOTE_GEMINI_DESKTOP_CLIENT_ID"
	oauthEnvClientSecret = "MOTE_GEMINI_DESKTOP_CLIENT_SECRET"

	// 24x24 4-point Gemini star emblem.
	geminiDesktopBrandSVG = "M12 2C12.8 7.4 16.6 11.2 22 12C16.6 12.8 12.8 16.6 12 22C11.2 16.6 7.4 12.8 2 12C7.4 11.2 11.2 7.4 12 2Z"
)

type Payload struct {
	Email            string   `json:"email,omitempty"`
	GaiaID           string   `json:"gaiaId,omitempty"`
	ProfileName      string   `json:"profileName,omitempty"`
	ProfilePhotoURL  string   `json:"profilePhotoUrl,omitempty"`
	HostedDomain     string   `json:"hostedDomain,omitempty"`
	Alias            string   `json:"alias,omitempty"`
	Scopes           []string `json:"scopes,omitempty"`
	PlanType         string   `json:"planType,omitempty"`
	IsWorkspace      bool     `json:"isWorkspace,omitempty"`
	ExpiresAt        int64    `json:"expiresAt,omitempty"`
	TokenFingerprint string   `json:"tokenFingerprint,omitempty"`
}

type Credentials struct {
	AccessToken  string `json:"accessToken,omitempty"`
	RefreshToken string `json:"refreshToken,omitempty"`
	IDToken      string `json:"idToken,omitempty"`
	ClientID     string `json:"clientId,omitempty"`
	ClientSecret string `json:"clientSecret,omitempty"`
}

type UsageWindow struct {
	PoolType      uint32  `json:"poolType"`
	Title         string  `json:"title,omitempty"`
	Tooltip       string  `json:"tooltip,omitempty"`
	PctUsed       float64 `json:"pctUsed"`
	RemainingPct  int     `json:"remainingPct"`
	Remaining     *int64  `json:"remaining,omitempty"`
	Cap           *int64  `json:"cap,omitempty"`
	RefreshesAtMs int64   `json:"refreshesAtMs,omitempty"`
}

type OverageCredits struct {
	CreditsRemaining int64  `json:"creditsRemaining"`
	UseOverage       bool   `json:"useOverage,omitempty"`
	Title            string `json:"title,omitempty"`
	Description      string `json:"description,omitempty"`
	LearnMoreURL     string `json:"learnMoreUrl,omitempty"`
	ExpiresAtMs      int64  `json:"expiresAtMs,omitempty"`
}

type Quota struct {
	UserTier            string          `json:"userTier,omitempty"`
	UserTierCode        int             `json:"userTierCode,omitempty"`
	HasUsage            bool            `json:"hasUsage"`
	FiveHour            *UsageWindow    `json:"fiveHour,omitempty"`
	Weekly              *UsageWindow    `json:"weekly,omitempty"`
	OverageCredits      *OverageCredits `json:"overageCredits,omitempty"`
	IsWorkspace         *bool           `json:"isWorkspace,omitempty"`
	SmartModelSelection *bool           `json:"smartModelSelection,omitempty"`
	RemainingPercent    int             `json:"remainingPercent"`
	UpdatedAt           int64           `json:"updatedAt"`
}

type Settings struct {
	AutoSwitch spi.PercentAutoSwitchConfig `json:"autoSwitch"`
}

func DefaultSettings() Settings {
	return Settings{
		AutoSwitch: spi.DefaultPercentAutoSwitchConfig(),
	}
}

func NormalizeSettings(in Settings) Settings {
	if in.AutoSwitch.Threshold <= 0 || in.AutoSwitch.Threshold > 100 {
		in.AutoSwitch.Threshold = 15
	}
	switch strings.ToLower(strings.TrimSpace(in.AutoSwitch.ScopeMode)) {
	case "group", "selected":
		in.AutoSwitch.ScopeMode = strings.ToLower(strings.TrimSpace(in.AutoSwitch.ScopeMode))
	default:
		in.AutoSwitch.ScopeMode = "all"
	}
	return in
}

func (p *Plugin) Descriptor() spi.PlatformDescriptor {
	return spi.PlatformDescriptor{
		ID:              PlatformID,
		DisplayName:     "Gemini Desktop",
		ShortName:       "Gemini",
		MicroCode:       "GM",
		BrandColorLight: "#2563EB",
		BrandColorDark:  "#60A5FA",
		BrandSoftBg:     "rgba(37, 99, 235, 0.12)",
		GlyphKind:       PlatformID,
		GlyphLayers:     []contract.GlyphLayerSpec{{Path: geminiDesktopBrandSVG, Opacity: 1.0}},
		GlyphScale:      2.15,
		Subtitle:        "Gemini Desktop (macOS 原生容器切号) + 跨平台 RobinService 5h/周限/AI Credits 实时额度监控",
		Order:           120,
		DefaultPinned:   false,
		SupportsOAuth:              true,
		SupportsCheckin:            false,
		SupportsMulti:              false,
		DefaultAutoRefreshDisabled: true,
		PathKeys: []spi.PathKeySpec{
			{Key: PlatformID, Label: "Gemini Desktop 应用路径"},
		},
	}
}

func (p *Plugin) DefaultPlatformSettings() json.RawMessage {
	return hostenv.MustMarshalJSON(DefaultSettings())
}

func (p *Plugin) NormalizePlatformSettings(raw json.RawMessage) json.RawMessage {
	cfg := DefaultSettings()
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &cfg)
	}
	return hostenv.MustMarshalJSON(NormalizeSettings(cfg))
}

func (p *Plugin) loadSettings(ctx context.Context) Settings {
	cfg := DefaultSettings()
	if p.svc.Store != nil {
		if raw := p.svc.Store.GetPlatformSettings(ctx); len(raw) > 0 {
			_ = json.Unmarshal(raw, &cfg)
		}
	}
	return NormalizeSettings(cfg)
}

func decodePayload(acc spi.StoredAccount) Payload {
	pl, _ := hostenv.UnmarshalJSON[Payload](acc.Payload)
	return pl
}

func decodeQuota(acc spi.StoredAccount) *Quota {
	q, ok := hostenv.UnmarshalJSON[Quota](acc.Quota)
	if !ok {
		return nil
	}
	return &q
}

func formatTierLabel(raw string) string {
	low := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case low == "" || low == "unknown" || low == "未知":
		return "UNKNOWN"
	case strings.Contains(low, "ultra") || low == "tier2":
		return "ULTRA"
	case strings.Contains(low, "neon"):
		return "NEON"
	case strings.Contains(low, "pro") || low == "tier1":
		return "PRO"
	case strings.Contains(low, "plus") || strings.Contains(low, "lite_user"):
		return "PLUS"
	case strings.Contains(low, "free") || strings.Contains(low, "basic_user"):
		return "FREE"
	default:
		return strings.ToUpper(strings.TrimSpace(raw))
	}
}

func tierKeyForPlan(plan string) string {
	switch strings.ToUpper(strings.TrimSpace(plan)) {
	case "", "UNKNOWN", "未知":
		return "UNKNOWN"
	case "ULTRA", "NEON", "PRO", "PLUS", "FREE":
		return strings.ToUpper(strings.TrimSpace(plan))
	default:
		return spi.NormalizeTierKey(plan)
	}
}

func quotaChipTone(pct int) string {
	switch {
	case pct < 15:
		return "danger"
	case pct < 35:
		return "warning"
	default:
		return "success"
	}
}

func (p *Plugin) ProjectAccount(acc spi.StoredAccount, nowMs int64) spi.AccountProjection {
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}
	pl := decodePayload(acc)
	q := decodeQuota(acc)

	title := spi.NonEmptyOr(pl.ProfileName, spi.NonEmptyOr(pl.Email, spi.NonEmptyOr(acc.DisplayName, acc.Identity)))
	subtitle := pl.Email
	if subtitle == title {
		subtitle = spi.NonEmptyOr(pl.HostedDomain, pl.Alias)
	}
	rawPlan := pl.PlanType
	if q != nil && q.UserTier != "" {
		rawPlan = q.UserTier
	}
	plan := formatTierLabel(rawPlan)

	proj := spi.AccountProjection{
		ID:              acc.ID,
		Platform:        PlatformID,
		Title:           title,
		Subtitle:        subtitle,
		PlanLabel:       plan,
		TierKey:         tierKeyForPlan(plan),
		Health:          "healthy",
		Score:           50,
		PrimaryMetric:   "--",
		CanRefresh:      true,
		CanSwitch:       !acc.RequiresReauth && acc.Status != "banned",
		EligibleForAuto: !acc.RequiresReauth && acc.Status != "disabled" && acc.Status != "banned",
		SearchHaystack: strings.ToLower(strings.Join([]string{
			acc.ID, acc.Identity, acc.DisplayName, pl.Email, pl.ProfileName, pl.GaiaID, pl.Alias, pl.HostedDomain, plan, acc.Notes, strings.Join(acc.Tags, " "),
		}, " ")),
	}
	if acc.RequiresReauth {
		proj.Health, proj.Score = "abnormal", -100
		proj.StatusWarning = spi.NonEmptyOr(acc.ReauthReason, "Gemini Desktop 登录凭据已失效，请重新授权")
	} else if acc.QuotaError != "" {
		proj.StatusWarning = acc.QuotaError
	}
	if q == nil || !q.HasUsage {
		return proj
	}

	minPct := -1
	if q.FiveHour != nil {
		rem := hostenv.ClampQuotaInt(q.FiveHour.RemainingPct)
		minPct = rem
		var hint string
		if q.FiveHour.RefreshesAtMs > nowMs {
			proj.ResetAtMs = q.FiveHour.RefreshesAtMs
			hint = hostenv.FormatShortResetDuration(q.FiveHour.RefreshesAtMs - nowMs)
			proj.ResetHint = hint
		}
		proj.QuotaChips = append(proj.QuotaChips, spi.QuotaChip{
			Key: "five_hour", Label: "5h", Percentage: rem, ValueText: fmt.Sprintf("%d%%", rem),
			ResetAtMs: q.FiveHour.RefreshesAtMs, ResetHint: hint, Tone: quotaChipTone(rem),
		})
	}
	if q.Weekly != nil {
		rem := hostenv.ClampQuotaInt(q.Weekly.RemainingPct)
		if minPct < 0 || rem < minPct {
			minPct = rem
		}
		var hint string
		if q.Weekly.RefreshesAtMs > nowMs {
			if proj.ResetAtMs == 0 {
				proj.ResetAtMs = q.Weekly.RefreshesAtMs
			}
			hint = hostenv.FormatShortResetDuration(q.Weekly.RefreshesAtMs - nowMs)
		}
		proj.QuotaChips = append(proj.QuotaChips, spi.QuotaChip{
			Key: "weekly", Label: "周限", Percentage: rem, ValueText: fmt.Sprintf("%d%%", rem),
			ResetAtMs: q.Weekly.RefreshesAtMs, ResetHint: hint, Tone: quotaChipTone(rem),
		})
	}
	if minPct < 0 {
		minPct = hostenv.ClampQuotaInt(q.RemainingPercent)
	}
	proj.RemainingPct = hostenv.IntPtr(minPct)
	proj.Score = float64(minPct)
	proj.PrimaryMetric = fmt.Sprintf("%d%%", minPct)
	return proj
}

func (p *Plugin) ProjectSummary(accs []spi.StoredAccount, activeID string, nowMs int64) spi.PlatformSummary {
	return hostenv.BuildStandardSummary(PlatformID, accs, activeID, func(a spi.StoredAccount) spi.AccountProjection {
		return p.ProjectAccount(a, nowMs)
	})
}

const (
	gdBackgroundRefreshMinIntervalMs = 60 * 60 * 1000
	gdForegroundRefreshMinIntervalMs = 15 * 60 * 1000
	gdIdleFullSkipIntervalMs         = 12 * 60 * 60 * 1000
)

func (p *Plugin) RefreshMaxConcurrency() int { return 1 }

func (p *Plugin) RefreshSpacingMs() (int, int) { return 2000, 4500 }

func (p *Plugin) ShouldAutoRefreshAccount(ctx context.Context, acc spi.StoredAccount, force bool) bool {
	if force {
		return true
	}
	if acc.RequiresReauth || acc.Status == "disabled" || acc.Status == "banned" {
		return false
	}
	src := spi.AutoRefreshSource(ctx)
	if src == spi.RefreshSourceBackground || src == spi.RefreshSourceActiveOnly || src == spi.RefreshSourceForeground {
		nowMs := time.Now().UnixMilli()
		if acc.LastRefreshedAt > 0 {
			minGap := int64(gdBackgroundRefreshMinIntervalMs)
			if src == spi.RefreshSourceForeground {
				minGap = int64(gdForegroundRefreshMinIntervalMs)
			}
			if nowMs-acc.LastRefreshedAt < minGap {
				return false
			}
			q := decodeQuota(acc)
			if q != nil && q.HasUsage && q.RemainingPercent >= 100 && nowMs-acc.LastRefreshedAt < gdIdleFullSkipIntervalMs {
				if src == spi.RefreshSourceForeground {
					return false
				}
				activeID := ""
				if p.svc.Store != nil {
					activeID = p.svc.Store.GetActiveAccountID(ctx)
				}
				if activeID == "" || acc.ID != activeID {
					return false
				}
			}
		}
	}
	return true
}

func (p *Plugin) FormatTaskbarQuota(base contract.TaskbarAIPlatformQuota, active spi.StoredAccount, _ spi.AccountProjection, _ int64) contract.TaskbarAIPlatformQuota {
	q := decodeQuota(active)
	item := base
	item.ShortName = "Gemini"
	item.PrimaryLabel = "5h"
	item.PrimaryPct = -1
	item.PrimaryText = "--"
	item.SecondaryLabel = "周"
	item.SecondaryPct = -1
	item.SecondaryText = "--"
	item.HasAlert = active.RequiresReauth
	if q != nil && q.HasUsage {
		if q.FiveHour != nil {
			rem := hostenv.ClampQuotaInt(q.FiveHour.RemainingPct)
			item.PrimaryPct = rem
			item.PrimaryText = fmt.Sprintf("%d%%", rem)
			if rem < 20 {
				item.HasAlert = true
			}
		}
		if q.Weekly != nil {
			rem := hostenv.ClampQuotaInt(q.Weekly.RemainingPct)
			item.SecondaryPct = rem
			item.SecondaryText = fmt.Sprintf("%d%%", rem)
			if rem < 20 {
				item.HasAlert = true
			}
		}
	}
	return item
}
