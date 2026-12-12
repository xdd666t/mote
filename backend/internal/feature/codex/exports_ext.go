package codex

import (
	"encoding/json"
	"fmt"
	"runtime"
	"strings"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/contract"
)

var (
	_ spi.CockpitExportCapable   = (*Plugin)(nil)
	_ spi.SettingsSyncSanitizer  = (*Plugin)(nil)
	_ spi.InstanceProcessCapable = (*Plugin)(nil)
	_ spi.TaskbarQuotaCapable    = (*Plugin)(nil)
)

func codexProcessNames() []string {
	if runtime.GOOS == "windows" {
		return []string{"Codex.exe", "ChatGPT.exe", "codex.exe"}
	}
	return []string{"Codex", "ChatGPT", "codex"}
}

func codexMacAppPathFilters() []string {
	return []string{"Codex.app/", "ChatGPT.app/"}
}

func (p *Plugin) ProcessImageNames(_ string) []string {
	return codexProcessNames()
}

func (p *Plugin) SanitizeSyncedSettings(incoming, local json.RawMessage) json.RawMessage {
	var inCfg, locCfg Settings
	inCfg = DefaultSettings()
	locCfg = DefaultSettings()
	if len(incoming) > 0 {
		_ = json.Unmarshal(incoming, &inCfg)
	}
	if len(local) > 0 {
		_ = json.Unmarshal(local, &locCfg)
	}
	// 本机强绑定路径严禁跨机同步：导出时（local 为空）一律剥离，导入时一律保留本机既有值（含空串），
	// 防止 Windows 的 `\\wsl$\...` / `C:\...\Codex.exe` 污染 macOS / Linux。
	inCfg.WSLConfigDir = locCfg.WSLConfigDir
	inCfg.SpecifiedAppPath = locCfg.SpecifiedAppPath
	if runtime.GOOS != "windows" && strings.TrimSpace(inCfg.WSLConfigDir) == "" {
		inCfg.SyncWSL = false
	}
	return hostenv.MustMarshalJSON(NormalizeSettings(inCfg))
}

func (p *Plugin) ExportCockpitItem(acc spi.StoredAccount, rawCreds json.RawMessage) (map[string]any, bool) {
	pl := decodePayload(acc)
	q := decodeQuota(acc)
	var cm map[string]any
	_ = json.Unmarshal(rawCreds, &cm)
	item := map[string]any{
		"id":         acc.ID,
		"email":      acc.Identity,
		"auth_mode":  spi.NonEmptyOr(pl.AuthMode, "oauth"),
		"plan_type":  pl.PlanType,
		"created_at": acc.CreatedAt / 1000,
		"last_used":  acc.LastUsedAt / 1000,
	}
	if pl.AccountName != "" {
		item["account_name"] = pl.AccountName
	}
	if pl.AccountStructure != "" {
		item["account_structure"] = pl.AccountStructure
	}
	if pl.SubscriptionActiveUntil != "" {
		item["subscription_active_until"] = pl.SubscriptionActiveUntil
	}
	if pl.AccountID != "" {
		item["account_id"] = pl.AccountID
	}
	if pl.OrganizationID != "" {
		item["organization_id"] = pl.OrganizationID
	}
	if pl.UserID != "" {
		item["user_id"] = pl.UserID
	}
	if acc.Notes != "" {
		item["account_note"] = acc.Notes
	}
	if len(acc.Tags) > 0 {
		item["tags"] = acc.Tags
	}
	if acc.LastSwitchedAt > 0 {
		item["last_switched_at"] = acc.LastSwitchedAt / 1000
	}
	if acc.LastRefreshedAt > 0 {
		item["usage_updated_at"] = acc.LastRefreshedAt / 1000
	}
	if pl.TokenGeneration > 0 {
		item["token_generation"] = pl.TokenGeneration
	}
	if pl.TokenUpdatedAt > 0 {
		item["token_updated_at"] = pl.TokenUpdatedAt
	}
	if strings.EqualFold(pl.AuthMode, "apikey") {
		item["openai_api_key"] = hostenv.FirstString(cm, "apiKey", "openai_api_key")
		if pl.APIBaseURL != "" {
			item["api_base_url"] = pl.APIBaseURL
		}
		if pl.APIModel != "" {
			item["model"] = pl.APIModel
		}
	} else {
		item["tokens"] = map[string]any{
			"id_token":      hostenv.FirstString(cm, "idToken", "id_token"),
			"access_token":  hostenv.FirstString(cm, "accessToken", "access_token"),
			"refresh_token": hostenv.FirstString(cm, "refreshToken", "refresh_token"),
		}
	}
	if q != nil {
		item["quota"] = map[string]any{
			"hourly_percentage":       q.HourlyPercentage,
			"hourly_reset_time":       q.HourlyResetAt / 1000,
			"hourly_window_minutes":   q.HourlyWindowMinutes,
			"hourly_window_present":   q.HourlyPresent,
			"weekly_percentage":       q.WeeklyPercentage,
			"weekly_reset_time":       q.WeeklyResetAt / 1000,
			"weekly_window_minutes":   q.WeeklyWindowMinutes,
			"weekly_window_present":   q.WeeklyPresent,
			"reset_credits_available": q.ResetCreditsAvailable,
		}
	}
	return item, true
}

func (p *Plugin) FormatTaskbarQuota(base contract.TaskbarAIPlatformQuota, active spi.StoredAccount, _ spi.AccountProjection, nowMs int64) contract.TaskbarAIPlatformQuota {
	pl := decodePayload(active)
	q := decodeQuota(active)
	item := base
	item.ShortName = "Codex"
	item.PrimaryLabel = "5h"
	item.PrimaryPct = -1
	item.PrimaryText = "--"
	item.SecondaryLabel = "7d"
	item.SecondaryPct = -1
	item.SecondaryText = "--"
	item.HasAlert = false
	if strings.EqualFold(pl.AuthMode, "apikey") {
		item.PlanBadge = "API"
		item.PrimaryLabel = "API"
		item.PrimaryText = "Key"
		item.SecondaryLabel = ""
		item.SecondaryText = item.AccountLabel
		return item
	}
	hasH, hPct, hasW, wPct := effectiveQuota(q, nowMs)
	if hasH || hasW {
		if hasH {
			item.PrimaryLabel = "5h"
			item.PrimaryPct = hPct
			item.PrimaryText = fmt.Sprintf("%d%%", hPct)
			if hPct < 20 {
				item.HasAlert = true
			}
		}
		if hasW {
			item.SecondaryLabel = "7d"
			item.SecondaryPct = wPct
			item.SecondaryText = fmt.Sprintf("%d%%", wPct)
			if wPct < 20 {
				item.HasAlert = true
			}
		} else if q != nil && q.HourlyResetAt > nowMs {
			item.SecondaryLabel = "RST"
			item.SecondaryText = hostenv.FormatShortResetDuration(q.HourlyResetAt - nowMs)
		}
		if !hasH && hasW {
			item.PrimaryLabel = "7d"
			item.PrimaryPct = wPct
			item.PrimaryText = fmt.Sprintf("%d%%", wPct)
			item.SecondaryLabel = ""
			item.SecondaryPct = -1
			item.SecondaryText = spi.NonEmptyOr(item.PlanBadge, item.AccountLabel)
		}
	}
	return item
}

func (p *Plugin) FlushUsageCalibration() { p.calibrator.Flush() }
