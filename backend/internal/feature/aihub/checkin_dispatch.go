package aihub

import (
	"context"
	"fmt"
	"strings"
)

// GetPlatformCheckinStatus 统一查询支持每日签到的平台（WorkBuddy / Trae CN / Qoder CN）单账号签到状态。
func (r *Runtime) GetPlatformCheckinStatus(ctx context.Context, platformID, accountID string) (map[string]any, error) {
	switch strings.ToLower(strings.TrimSpace(platformID)) {
	case PlatformWorkBuddy:
		if acc, ok := r.findWorkBuddyAccount(accountID); ok {
			return map[string]any{"snapshot": r.Snapshot(), "state": acc.Checkin}, nil
		}
		return nil, fmt.Errorf("未找到 WorkBuddy 账号: %s", accountID)
	case PlatformTrae:
		snap, st, err := r.GetTraeCheckinStatus(ctx, accountID)
		return map[string]any{"snapshot": snap, "state": st}, err
	case PlatformQoder:
		snap, st, err := r.GetQoderCheckinStatus(ctx, accountID)
		return map[string]any{"snapshot": snap, "state": st}, err
	default:
		return nil, fmt.Errorf("平台 %s 不支持每日签到", platformID)
	}
}

// PerformPlatformCheckin 统一执行单账号每日签到（WorkBuddy / Trae CN / Qoder CN）。
func (r *Runtime) PerformPlatformCheckin(ctx context.Context, platformID, accountID string) (HubSnapshot, any, error) {
	switch strings.ToLower(strings.TrimSpace(platformID)) {
	case PlatformWorkBuddy:
		snap, st, err := r.PerformWorkBuddyCheckin(ctx, accountID)
		return snap, st, err
	case PlatformTrae:
		snap, st, err := r.PerformTraeCheckin(ctx, accountID)
		return snap, st, err
	case PlatformQoder:
		snap, st, err := r.PerformQoderCheckin(ctx, accountID)
		return snap, st, err
	default:
		return r.Snapshot(), nil, fmt.Errorf("平台 %s 不支持每日签到", platformID)
	}
}

// PerformPlatformCheckinAll 统一执行整平台批量每日签到并写入 30 天日志。
func (r *Runtime) PerformPlatformCheckinAll(ctx context.Context, platformID, trigger string) (HubSnapshot, PlatformCheckinLogRecord, error) {
	switch strings.ToLower(strings.TrimSpace(platformID)) {
	case PlatformWorkBuddy:
		return r.PerformWorkBuddyCheckinAll(ctx, trigger)
	case PlatformTrae:
		return r.PerformTraeCheckinAll(ctx, trigger)
	case PlatformQoder:
		return r.PerformQoderCheckinAll(ctx, trigger)
	default:
		return r.Snapshot(), PlatformCheckinLogRecord{}, fmt.Errorf("平台 %s 不支持每日签到", platformID)
	}
}

// ListPlatformCheckinLogs 返回指定平台近 30 天签到日志。
func (r *Runtime) ListPlatformCheckinLogs(platformID string) []PlatformCheckinLogRecord {
	switch strings.ToLower(strings.TrimSpace(platformID)) {
	case PlatformWorkBuddy:
		return r.ListWorkBuddyCheckinLogs()
	case PlatformTrae:
		return r.ListTraeCheckinLogs()
	case PlatformQoder:
		return r.ListQoderCheckinLogs()
	default:
		return nil
	}
}

// ClearPlatformCheckinLogs 清空指定平台签到历史日志。
func (r *Runtime) ClearPlatformCheckinLogs(ctx context.Context, platformID string) error {
	switch strings.ToLower(strings.TrimSpace(platformID)) {
	case PlatformWorkBuddy:
		return r.ClearWorkBuddyCheckinLogs(ctx)
	case PlatformTrae:
		return r.ClearTraeCheckinLogs(ctx)
	case PlatformQoder:
		return r.ClearQoderCheckinLogs(ctx)
	default:
		return fmt.Errorf("平台 %s 不支持每日签到", platformID)
	}
}
