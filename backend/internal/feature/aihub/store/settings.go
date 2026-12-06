package store

import (
	"context"
	"strings"

	"mote/backend/internal/feature/aihub/model"
)

type SettingsUpdateFlags struct {
	AgyPathUpdated      bool
	SmartUpdated        bool
	LiveQuotaUpdated    bool
	ClientConfigChanged bool
}

func IsValidCustomClientPathKey(key string) bool {
	switch key {
	case model.PlatformCodex, model.PlatformAntigravity, model.PlatformWorkBuddy,
		model.PlatformTrae, model.PlatformQoder, model.PlatformKiro, model.PlatformCursor,
		"antigravity_ide", "antigravity_cli",
		model.TraeVariantCN, model.TraeVariantSoloCN, model.TraeVariantSolo,
		model.QoderChannelCN, "qoder_cn_desktop", "qoder_cn_cli", "qoder_desktop", "qoder_ide", "qoder_cli":
		return true
	}
	return false
}

func (r *Repository) ApplySettingsPatch(ctx context.Context, in model.SettingsPatchInput) (SettingsUpdateFlags, error) {
	var flags SettingsUpdateFlags
	err := r.Mutate(ctx, func(st *model.PersistedHubStateV4) (bool, error) {
		if in.ActiveRefreshMinutes != nil {
			m := *in.ActiveRefreshMinutes
			model.NormalizeRefreshIntervals(&m, nil)
			st.Settings.ActiveRefreshMinutes = m
		}
		if in.AutoRefreshMinutes != nil {
			m := *in.AutoRefreshMinutes
			model.NormalizeRefreshIntervals(nil, &m)
			st.Settings.AutoRefreshMinutes = m
		}
		if in.CodexRefreshPlanFilter != nil {
			st.Settings.CodexRefreshPlanFilter = model.NormalizePlanFilterList(*in.CodexRefreshPlanFilter)
		}
		if in.RestartOnSwitch != nil {
			st.Settings.RestartOnSwitch = *in.RestartOnSwitch
		}
		if in.PrivacyMode != nil {
			st.Settings.PrivacyMode = *in.PrivacyMode
		}
		if in.CustomClientPaths != nil {
			if st.Settings.CustomClientPaths == nil {
				st.Settings.CustomClientPaths = map[string]string{}
			}
			for k, v := range in.CustomClientPaths {
				key := strings.ToLower(strings.TrimSpace(k))
				if IsValidCustomClientPathKey(key) {
					trimmed := strings.TrimSpace(v)
					if trimmed == "" {
						delete(st.Settings.CustomClientPaths, key)
					} else {
						st.Settings.CustomClientPaths[key] = trimmed
					}
					if key == "antigravity_cli" {
						flags.AgyPathUpdated = true
					}
				}
			}
		}
		if in.CodexSyncWSL != nil {
			st.Settings.CodexSyncWSL = *in.CodexSyncWSL
		}
		if in.CodexWSLConfigDir != nil {
			st.Settings.CodexWSLConfigDir = strings.TrimSpace(*in.CodexWSLConfigDir)
		}
		if in.CodexRestartAppOnSwitch != nil {
			st.Settings.CodexRestartAppOnSwitch = *in.CodexRestartAppOnSwitch
		}
		if in.CodexSpecifiedAppPath != nil {
			st.Settings.CodexSpecifiedAppPath = strings.TrimSpace(*in.CodexSpecifiedAppPath)
		}
		if in.AntigravitySyncIDE != nil {
			st.Settings.AntigravitySyncIDE = *in.AntigravitySyncIDE
		}
		if in.AntigravitySyncCLI != nil {
			st.Settings.AntigravitySyncCLI = *in.AntigravitySyncCLI
		}
		if in.AntigravityStrictCLIMode != nil {
			st.Settings.AntigravityStrictCLIMode = *in.AntigravityStrictCLIMode
		}
		if in.AntigravitySmartRefresh != nil {
			cfg := *in.AntigravitySmartRefresh
			model.NormalizeAntigravitySmartRefreshSettings(&cfg)
			st.Settings.AntigravitySmartRefresh = cfg
			flags.SmartUpdated = true
		}
		if in.LiveQuotaProjectionEnabled != nil {
			st.Settings.LiveQuotaProjectionEnabled = *in.LiveQuotaProjectionEnabled
			flags.LiveQuotaUpdated = true
		}
		if in.QuotaRefreshStrategy != nil {
			qs := *in.QuotaRefreshStrategy
			model.NormalizeQuotaRefreshStrategySettings(&qs)
			st.Settings.QuotaRefreshStrategy = qs
			flags.LiveQuotaUpdated = true
		}
		if in.QuotaRefreshCustomProfile != nil {
			st.Settings.QuotaRefreshCustomProfile = model.CloneQuotaRefreshCustomProfile(in.QuotaRefreshCustomProfile)
		} else if st.Settings.QuotaRefreshStrategy.Mode == "custom" {
			st.Settings.QuotaRefreshCustomProfile = model.CustomProfileFromSettings(st.Settings)
		}
		if in.WorkBuddyAutoCheckin != nil {
			cfg := *in.WorkBuddyAutoCheckin
			if strings.TrimSpace(cfg.StartTime) == "" {
				cfg.StartTime = "08:30"
			}
			if strings.TrimSpace(cfg.EndTime) == "" {
				cfg.EndTime = "10:30"
			}
			st.Settings.WorkBuddyAutoCheckin = cfg
		}
		if in.TraeAutoCheckin != nil {
			cfg := *in.TraeAutoCheckin
			cfg.StartTime = model.NonEmptyOr(cfg.StartTime, "08:30")
			cfg.EndTime = model.NonEmptyOr(cfg.EndTime, "10:30")
			st.Settings.TraeAutoCheckin = cfg
		}
		if in.QoderAutoCheckin != nil {
			cfg := *in.QoderAutoCheckin
			cfg.StartTime = model.NonEmptyOr(cfg.StartTime, "08:30")
			cfg.EndTime = model.NonEmptyOr(cfg.EndTime, "10:30")
			st.Settings.QoderAutoCheckin = cfg
		}
		if in.AutoBackup != nil {
			ab := *in.AutoBackup
			ab.LastBackupAt = st.Settings.AutoBackup.LastBackupAt
			if ab.IntervalHours <= 0 {
				ab.IntervalHours = 24
			}
			if ab.RetentionDays <= 0 {
				ab.RetentionDays = 15
			}
			if ab.MaxCount <= 0 {
				ab.MaxCount = 20
			}
			if ab.Format != "encrypted" && ab.Format != "vault" {
				ab.Format = "vault"
			}
			st.Settings.AutoBackup = ab
		}
		if in.AutoGuard != nil {
			ag := *in.AutoGuard
			if ag.Codex.ScopeMode == "" {
				ag.Codex.ScopeMode = "all"
			}
			if ag.Antigravity.ScopeMode == "" {
				ag.Antigravity.ScopeMode = "all"
			}
			st.Settings.AutoGuard = ag
		}
		if in.WakeupRiskAccepted != nil {
			st.Settings.WakeupRiskAccepted = *in.WakeupRiskAccepted
		}
		return true, nil
	})
	flags.ClientConfigChanged = in.CustomClientPaths != nil ||
		in.CodexSyncWSL != nil ||
		in.CodexWSLConfigDir != nil ||
		in.CodexSpecifiedAppPath != nil ||
		in.AntigravitySyncIDE != nil ||
		in.AntigravitySyncCLI != nil ||
		in.AntigravityStrictCLIMode != nil
	return flags, err
}
