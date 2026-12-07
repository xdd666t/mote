package zed

import (
	"encoding/json"
	"fmt"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/contract"
)

func (p *Plugin) ExportCockpitItem(acc spi.StoredAccount, rawCreds json.RawMessage) (map[string]any, bool) {
	pl := decodePayload(acc)
	var cm map[string]any
	_ = json.Unmarshal(rawCreds, &cm)
	userID := spi.NonEmptyOr(hostenv.FirstString(cm, "userId", "user_id"), pl.UserID)
	accessToken := hostenv.FirstString(cm, "accessToken", "access_token")
	if userID == "" || accessToken == "" {
		return nil, false
	}
	item := map[string]any{
		"id":           acc.ID,
		"user_id":      userID,
		"github_login": spi.NonEmptyOr(pl.GitHubLogin, acc.Identity),
		"display_name": spi.NonEmptyOr(pl.DisplayName, acc.DisplayName),
		"avatar_url":   pl.AvatarURL,
		"plan_raw":     pl.PlanRaw,
		"access_token": accessToken,
		"created_at":   acc.CreatedAt / 1000,
		"last_used":    acc.LastUsedAt / 1000,
	}
	if len(acc.Tags) > 0 {
		item["tags"] = acc.Tags
	}
	if acc.Notes != "" {
		item["notes"] = acc.Notes
	}
	return item, true
}

func (p *Plugin) FormatTaskbarQuota(base contract.TaskbarAIPlatformQuota, active spi.StoredAccount, _ spi.AccountProjection, _ int64) contract.TaskbarAIPlatformQuota {
	q := decodeQuota(active)
	item := base
	item.ShortName = "Zed"
	item.PrimaryLabel = "ZD"
	item.PrimaryPct = -1
	item.PrimaryText = "--"
	item.SecondaryLabel = ""
	item.SecondaryPct = -1
	item.SecondaryText = item.AccountLabel
	item.HasAlert = false
	if q == nil {
		return item
	}
	if q.IsUnlimited {
		item.Unlimited = true
		item.PrimaryPct = 100
		item.PrimaryText = "MAX"
		return item
	}
	if q.HasUsage {
		item.PrimaryPct = hostenv.ClampQuotaInt(q.RemainingPercent)
		item.PrimaryText = fmt.Sprintf("%d%%", item.PrimaryPct)
		item.HasAlert = item.PrimaryPct < 20
	}
	return item
}
