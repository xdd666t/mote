package cursor

import (
	"encoding/json"
	"fmt"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/contract"
)

var (
	_ spi.CockpitExportCapable   = (*Plugin)(nil)
	_ spi.InstanceProcessCapable = (*Plugin)(nil)
	_ spi.TaskbarQuotaCapable    = (*Plugin)(nil)
)

func (p *Plugin) ProcessImageNames(_ string) []string {
	return []string{"Cursor.exe"}
}

func (p *Plugin) ExportCockpitItem(acc spi.StoredAccount, rawCreds json.RawMessage) (map[string]any, bool) {
	pl := decodePayload(acc)
	var cm map[string]any
	_ = json.Unmarshal(rawCreds, &cm)
	item := map[string]any{
		"id":                 acc.ID,
		"email":              acc.Identity,
		"auth_id":            pl.AuthID,
		"name":               pl.Name,
		"membership_type":    pl.MembershipType,
		"subscription_status": pl.SubscriptionStatus,
		"sign_up_type":       pl.SignUpType,
		"access_token":       hostenv.FirstString(cm, "accessToken", "access_token"),
		"created_at":         acc.CreatedAt / 1000,
		"last_used":          acc.LastUsedAt / 1000,
	}
	if rt := hostenv.FirstString(cm, "refreshToken", "refresh_token"); rt != "" {
		item["refresh_token"] = rt
	}
	if len(acc.Tags) > 0 {
		item["tags"] = acc.Tags
	}
	if acc.Notes != "" {
		item["notes"] = acc.Notes
	}
	if raw := hostenv.FirstString(cm, "authRaw"); raw != "" {
		var obj any
		if json.Unmarshal([]byte(raw), &obj) == nil {
			item["cursor_auth_raw"] = obj
		}
	}
	return item, true
}

func (p *Plugin) FormatTaskbarQuota(base contract.TaskbarAIPlatformQuota, active spi.StoredAccount, _ spi.AccountProjection, _ int64) contract.TaskbarAIPlatformQuota {
	q := decodeQuota(active)
	item := base
	item.ShortName = "Cursor"
	item.PrimaryLabel = "CR"
	item.PrimaryPct = -1
	item.PrimaryText = "--"
	item.SecondaryLabel = ""
	item.SecondaryPct = -1
	item.SecondaryText = item.AccountLabel
	item.HasAlert = false
	if q != nil {
		if q.IsUnlimited {
			item.Unlimited = true
			item.PrimaryLabel = "CR"
			item.PrimaryPct = 100
			item.PrimaryText = "MAX"
		} else if q.HasUsage {
			item.PrimaryPct = hostenv.ClampQuotaInt(q.RemainingPercent)
			item.PrimaryText = fmt.Sprintf("%d%%", item.PrimaryPct)
			item.HasAlert = item.PrimaryPct < 20
		}
	}
	return item
}
