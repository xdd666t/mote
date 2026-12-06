package cursor

import (
	"encoding/binary"
	"errors"
	"math"
	"strconv"
	"strings"
	"time"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
)

// decodeCursorWalletBalanceGRPCWeb 解析 gRPC-Web 帧 + Protobuf field 2 (total) -> field 1 (Cent.val) 取反得余额分。
func decodeCursorWalletBalanceGRPCWeb(body []byte) (int64, bool, error) {
	var msg []byte
	statusOK := false
	for len(body) > 0 {
		if len(body) < 5 {
			return 0, false, errors.New("gRPC-Web 帧头不完整")
		}
		flags := body[0]
		sz := int(binary.BigEndian.Uint32(body[1:5]))
		body = body[5:]
		if len(body) < sz {
			return 0, false, errors.New("gRPC-Web 帧体不完整")
		}
		chunk := body[:sz]
		body = body[sz:]
		switch flags {
		case 0x00:
			if msg == nil {
				msg = chunk
			}
		case 0x80:
			for _, line := range strings.Split(string(chunk), "\n") {
				if k, v, ok := strings.Cut(line, ":"); ok && strings.EqualFold(strings.TrimSpace(k), "grpc-status") {
					if code, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && code == 0 {
						statusOK = true
					}
				}
			}
		}
	}
	if !statusOK || msg == nil {
		return 0, false, errors.New("Cursor 钱包 gRPC-Web 查询未成功")
	}
	totalBytes, found := readProtoField(msg, 2, 2)
	if !found {
		return 0, false, nil
	}
	valBytes, found := readProtoField(totalBytes, 1, 0)
	if !found || len(valBytes) == 0 {
		return 0, true, nil
	}
	uVal, n := binary.Uvarint(valBytes)
	if n <= 0 {
		return 0, false, errors.New("解析 Protobuf varint 失败")
	}
	return -int64(uVal), true, nil
}

func readProtoField(data []byte, wantField uint64, wantWire uint64) ([]byte, bool) {
	pos := 0
	for pos < len(data) {
		tag, n := binary.Uvarint(data[pos:])
		if n <= 0 {
			return nil, false
		}
		pos += n
		field := tag >> 3
		wire := tag & 7
		start := pos
		switch wire {
		case 0:
			_, vn := binary.Uvarint(data[pos:])
			if vn <= 0 {
				return nil, false
			}
			pos += vn
			if field == wantField && wire == wantWire {
				return data[start:pos], true
			}
		case 1:
			pos += 8
		case 2:
			ln, vn := binary.Uvarint(data[pos:])
			if vn <= 0 {
				return nil, false
			}
			pos += vn
			end := pos + int(ln)
			if end > len(data) {
				return nil, false
			}
			if field == wantField && wire == wantWire {
				return data[pos:end], true
			}
			pos = end
		case 5:
			pos += 4
		default:
			return nil, false
		}
		if pos > len(data) {
			return nil, false
		}
	}
	return nil, false
}

func isCursorUnifiedUsage(raw map[string]any, membership string) bool {
	if raw == nil {
		return strings.HasPrefix(strings.ToLower(membership), "unified_")
	}
	if b, ok := raw["isMerged"].(bool); ok && b {
		return true
	}
	pi, _ := raw["planInfo"].(map[string]any)
	per := strings.ToLower(model.NonEmptyOr(providers.FirstString(pi, "includedUsagePeriod", "included_usage_period"), providers.FirstString(raw, "includedUsagePeriod")))
	if per == "weekly" || per == "included_usage_period_weekly" || per == "2" {
		return true
	}
	if per == "monthly" || per == "included_usage_period_monthly" || per == "1" {
		return false
	}
	return strings.HasPrefix(strings.ToLower(membership), "unified_")
}

func parseCursorQuota(membership string, isEnterprise bool, raw map[string]any, sand *model.CursorSandUsage) *model.CursorQuota {
	q := &model.CursorQuota{
		PlanLabel: model.NonEmptyOr(membership, "Unknown"),
		PlanBadge: cursorPlanBadge(membership),
		UpdatedAt: time.Now().UnixMilli(),
	}
	if strings.EqualFold(membership, "unified_ultra") {
		q.PlanLabel = "X Ultra"
	} else if strings.EqualFold(membership, "super") {
		q.PlanLabel = "Super"
	}
	if sand != nil {
		cp := *sand
		q.SandUsage = &cp
	}
	if raw == nil {
		return q
	}
	desktopPlan, _ := raw["planUsage"].(map[string]any)
	if desktopPlan == nil {
		desktopPlan, _ = raw["plan_usage"].(map[string]any)
	}
	plan := desktopPlan
	if plan == nil {
		if ind, ok := raw["individualUsage"].(map[string]any); ok {
			plan, _ = ind["plan"].(map[string]any)
		}
	}
	unified := isCursorUnifiedUsage(raw, membership)
	q.UnifiedBilling = unified && !isEnterprise
	if unified {
		q.AllowancePeriod = "weekly"
		q.AllowanceResetAt = providers.ExtractNestedTimestampMs(raw, []string{"planInfo", "includedUsageResetsAt"}, []string{"includedUsageResetsAt"})
		if pct, ok := providers.AnyFloat(desktopPlan["totalPercentUsed"]); ok {
			p := int(math.Round(providers.ClampFloat(pct, 0, 100)))
			q.UsedPercent = p
			q.RemainingPercent = 100 - p
			q.HasUsage = true
		}
		if cred, ok := raw["credits"].(map[string]any); ok {
			snap := &model.CursorCreditsSnapshot{}
			if v, ok := providers.AnyFloat(cred["balanceCents"]); ok {
				n := int64(v)
				snap.BalanceCents = &n
			}
			if v, ok := providers.AnyFloat(cred["monthlyUsedCents"]); ok {
				n := int64(v)
				snap.MonthlyUsedCents = &n
			}
			if val, exists := cred["monthlyLimitCents"]; exists {
				if val == nil {
					snap.HasUnlimitedMonthlyCap = true
				} else if v, ok := providers.AnyFloat(val); ok {
					n := int64(v)
					snap.MonthlyLimitCents = &n
				}
			}
			if b, ok := cred["autoTopUpEnabled"].(bool); ok {
				snap.AutoTopUpEnabled = &b
			}
			q.Credits = snap
		}
		return q
	}

	q.AllowancePeriod = "monthly"
	q.AllowanceResetAt = providers.ExtractNestedTimestampMs(raw, []string{"billingCycleEnd"}, []string{"billing_cycle_end"}, []string{"planInfo", "billingCycleEnd"})
	if plan != nil {
		if pct, ok := providers.AnyFloat(plan["totalPercentUsed"]); ok {
			p := int(math.Round(providers.ClampFloat(pct, 0, 100)))
			q.UsedPercent = p
			q.RemainingPercent = 100 - p
			q.HasUsage = true
		}
		if ap, ok := providers.AnyFloat(plan["autoPercentUsed"]); ok {
			q.AutoPercentUsed = &ap
		}
		if ap, ok := providers.AnyFloat(plan["apiPercentUsed"]); ok {
			q.APIPercentUsed = &ap
		}
		if u, ok := providers.AnyFloat(plan["includedSpend"]); ok {
			n := int64(u)
			q.PlanUsedCents = &n
		} else if u, ok := providers.AnyFloat(plan["used"]); ok {
			n := int64(u)
			q.PlanUsedCents = &n
		}
		if l, ok := providers.AnyFloat(plan["limit"]); ok {
			n := int64(l)
			q.PlanLimitCents = &n
			if !q.HasUsage && q.PlanUsedCents != nil && l > 0 {
				p := int(math.Round(providers.ClampFloat(float64(*q.PlanUsedCents)/l*100, 0, 100)))
				q.UsedPercent = p
				q.RemainingPercent = 100 - p
				q.HasUsage = true
			}
		}
	}
	if ind, ok := raw["individualUsage"].(map[string]any); ok {
		if od, ok := ind["onDemand"].(map[string]any); ok {
			if u, ok := providers.AnyFloat(od["used"]); ok {
				n := int64(u)
				q.OnDemandUsedCents = &n
			}
			if l, ok := providers.AnyFloat(od["limit"]); ok {
				n := int64(l)
				q.OnDemandLimitCents = &n
			}
			if en, ok := od["enabled"].(bool); ok {
				q.OnDemandEnabled = &en
			}
		}
	}
	if b, ok := raw["isUnlimited"].(bool); ok {
		q.IsUnlimited = b
	}
	return q
}

func cursorPlanBadge(membership string) string {
	switch strings.ToLower(strings.TrimSpace(membership)) {
	case "free":
		return "FREE"
	case "pro", "pro_student":
		return "PRO"
	case "pro_plus":
		return "PRO_PLUS"
	case "ultra", "unified_ultra", "super":
		return "ULTRA"
	case "enterprise", "business", "team":
		return "ENTERPRISE"
	case "free_trial":
		return "FREE_TRIAL"
	default:
		if strings.TrimSpace(membership) != "" {
			return strings.ToUpper(strings.TrimSpace(membership))
		}
		return "UNKNOWN"
	}
}
