package usage

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"mote/backend/internal/feature/aihub/model"
)

func pbReadVarint(data []byte, offset int) (uint64, int, error) {
	var res uint64
	var shift uint
	pos := offset
	for {
		if pos >= len(data) {
			return 0, pos, errors.New("protobuf varint 数据不完整")
		}
		b := data[pos]
		res |= uint64(b&0x7F) << shift
		pos++
		if b&0x80 == 0 {
			return res, pos, nil
		}
		shift += 7
		if shift > 63 {
			return 0, pos, errors.New("protobuf varint 溢出")
		}
	}
}

func agBucketOrder(key string) int {
	orders := map[string]int{"gemini:5h": 1, "gemini:weekly": 2, "claude:5h": 3, "claude:weekly": 4}
	if n, ok := orders[key]; ok {
		return n
	}
	return 99
}

func resolveAGQuotaAnchorAtMs(acc model.StoredAntigravityAccount) int64 {
	if acc.Quota != nil && acc.Quota.UpdatedAt > 0 {
		return acc.Quota.UpdatedAt
	}
	return acc.LastRefreshedAt
}

func resolveCodexQuotaAnchorAtMs(acc model.StoredCodexAccount) int64 {
	if acc.Quota != nil && acc.Quota.UpdatedAt > 0 {
		return acc.Quota.UpdatedAt
	}
	return acc.LastRefreshedAt
}

func anyFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	}
	return 0, false
}

func clampFloat(v, minV, maxV float64) float64 {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

func extractTraeNestedString(root map[string]any, paths ...[]string) string {
	if root == nil {
		return ""
	}
	for _, p := range paths {
		var cur any = root
		for _, seg := range p {
			m, ok := cur.(map[string]any)
			if !ok || m == nil {
				cur = nil
				break
			}
			cur = m[seg]
		}
		switch v := cur.(type) {
		case string:
			if strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		case float64:
			return fmt.Sprintf("%.0f", v)
		}
	}
	return ""
}

func parseISO8601MsLocal(raw string) int64 {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05Z"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UnixMilli()
		}
	}
	return 0
}

func parseTraeTimestampMs(v any) int64 {
	switch x := v.(type) {
	case float64:
		n := int64(x)
		if n <= 0 {
			return 0
		}
		if n > 10_000_000_000 {
			return n
		}
		return n * 1000
	case int64:
		if x <= 0 {
			return 0
		}
		if x > 10_000_000_000 {
			return x
		}
		return x * 1000
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return 0
		}
		if ms := parseISO8601MsLocal(s); ms > 0 {
			return ms
		}
		if n, err := json.Number(s).Int64(); err == nil && n > 0 {
			if n > 10_000_000_000 {
				return n
			}
			return n * 1000
		}
	}
	return 0
}

func cursorSessionCookieHeader(accessTok string) string {
	parts := strings.Split(strings.TrimSpace(accessTok), ".")
	if len(parts) < 2 {
		return ""
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		raw, err = base64.URLEncoding.DecodeString(parts[1])
		if err != nil {
			return ""
		}
	}
	var claims map[string]any
	if json.Unmarshal(raw, &claims) != nil {
		return ""
	}
	sub := firstString(claims, "sub")
	if sub == "" {
		return ""
	}
	uid := sub
	if idx := strings.LastIndex(sub, "|"); idx >= 0 && idx+1 < len(sub) {
		uid = sub[idx+1:]
	}
	return "WorkosCursorSessionToken=" + uid + "%3A%3A" + accessTok
}

func traeVariantDisplayName(variant string) string {
	switch model.NormalizeTraeVariant(variant) {
	case model.TraeVariantGlobal:
		return "Trae 国际版"
	case model.TraeVariantSoloCN:
		return "Trae SOLO 国内版"
	case model.TraeVariantSolo:
		return "Trae SOLO 国际版"
	default:
		return "Trae 国内版"
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func normalizeAGSubscriptionTier(raw string) string {
	u := strings.ToUpper(strings.TrimSpace(raw))
	switch {
	case u == "":
		return ""
	case strings.Contains(u, "ULTRA") && strings.Contains(u, "LITE"):
		return "ULTRA LITE"
	case strings.Contains(u, "ULTRA"):
		return "ULTRA"
	case strings.Contains(u, "PRO"):
		return "PRO"
	case strings.Contains(u, "FREE") || strings.Contains(u, "LEGACY"):
		return "FREE"
	default:
		return u
	}
}

func tierSmartRefreshThresholds(cfg model.AntigravitySmartRefreshSettings, tier string) (drop5hPct, dropWeeklyPct float64) {
	switch normalizeAGSubscriptionTier(tier) {
	case "ULTRA LITE":
		return cfg.UltraLite5hDropPct, cfg.UltraLiteWeeklyDropPct
	case "ULTRA":
		return cfg.Ultra5hDropPct, cfg.UltraWeeklyDropPct
	case "PRO":
		return cfg.Pro5hDropPct, cfg.ProWeeklyDropPct
	default:
		return cfg.Free5hDropPct, cfg.FreeWeeklyDropPct
	}
}

func hydrateSmartRefreshDefaults(st *model.AGSmartRefreshRuntimeStatus, cfg model.AntigravitySmartRefreshSettings, tier string, tracker *agQuotaTracker) {
	if st == nil {
		return
	}
	if strings.TrimSpace(tier) != "" {
		st.Tier = normalizeAGSubscriptionTier(tier)
	}
	if st.Threshold5hPct <= 0 || st.ThresholdWeeklyPct <= 0 {
		d5, dw := tierSmartRefreshThresholds(cfg, st.Tier)
		if st.Threshold5hPct <= 0 {
			st.Threshold5hPct = math.Round(d5*100) / 100
		}
		if st.ThresholdWeeklyPct <= 0 {
			st.ThresholdWeeklyPct = math.Round(dw*100) / 100
		}
	}
	if (st.Budget5hUsd <= 0 || st.BudgetWeeklyUsd <= 0) && tracker != nil {
		b5, bw := tracker.BudgetForPool(st.ActiveEmail, st.Tier, model.NonEmptyOr(st.ActivePool, "gemini"))
		if st.Budget5hUsd <= 0 {
			st.Budget5hUsd = math.Round(b5*100) / 100
		}
		if st.BudgetWeeklyUsd <= 0 {
			st.BudgetWeeklyUsd = math.Round(bw*100) / 100
		}
	}
}
