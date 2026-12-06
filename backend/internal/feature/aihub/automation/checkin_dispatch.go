package automation

import (
	"context"
	"fmt"
	"strings"
	"mote/backend/internal/feature/aihub/model"
)

// GetPlatformCheckinStatus 统一查询支持每日签到的平台（WorkBuddy / Trae CN / Qoder CN）单账号签到状态。
func (c *Coordinator) GetPlatformCheckinStatus(ctx context.Context, platformID, accountID string) (map[string]any, error) {
	switch strings.ToLower(strings.TrimSpace(platformID)) {
	case model.PlatformWorkBuddy:
		if acc, ok := c.repo.FindWorkBuddyAccount(accountID); ok {
			return map[string]any{"snapshot": c.host.Snapshot(), "state": acc.Checkin}, nil
		}
		return nil, fmt.Errorf("未找到 WorkBuddy 账号: %s", accountID)
	case model.PlatformTrae:
		snap, st, err := c.host.GetTraeCheckinStatus(ctx, accountID)
		return map[string]any{"snapshot": snap, "state": st}, err
	case model.PlatformQoder:
		snap, st, err := c.host.GetQoderCheckinStatus(ctx, accountID)
		return map[string]any{"snapshot": snap, "state": st}, err
	default:
		return nil, fmt.Errorf("平台 %s 不支持每日签到", platformID)
	}
}

// PerformPlatformCheckin 统一执行单账号每日签到（WorkBuddy / Trae CN / Qoder CN）。
func (c *Coordinator) PerformPlatformCheckin(ctx context.Context, platformID, accountID string) (model.HubSnapshot, any, error) {
	switch strings.ToLower(strings.TrimSpace(platformID)) {
	case model.PlatformWorkBuddy:
		snap, st, err := c.host.PerformWorkBuddyCheckin(ctx, accountID)
		return snap, st, err
	case model.PlatformTrae:
		snap, st, err := c.host.PerformTraeCheckin(ctx, accountID)
		return snap, st, err
	case model.PlatformQoder:
		snap, st, err := c.host.PerformQoderCheckin(ctx, accountID)
		return snap, st, err
	default:
		return c.host.Snapshot(), nil, fmt.Errorf("平台 %s 不支持每日签到", platformID)
	}
}

// PerformPlatformCheckinAll 统一执行整平台批量每日签到并写入 30 天日志。
func (c *Coordinator) PerformPlatformCheckinAll(ctx context.Context, platformID, trigger string) (model.HubSnapshot, model.PlatformCheckinLogRecord, error) {
	switch strings.ToLower(strings.TrimSpace(platformID)) {
	case model.PlatformWorkBuddy:
		return c.host.PerformWorkBuddyCheckinAll(ctx, trigger)
	case model.PlatformTrae:
		return c.host.PerformTraeCheckinAll(ctx, trigger)
	case model.PlatformQoder:
		return c.host.PerformQoderCheckinAll(ctx, trigger)
	default:
		return c.host.Snapshot(), model.PlatformCheckinLogRecord{}, fmt.Errorf("平台 %s 不支持每日签到", platformID)
	}
}

// ListPlatformCheckinLogs 返回指定平台近 30 天签到日志。
func (c *Coordinator) ListPlatformCheckinLogs(platformID string) []model.PlatformCheckinLogRecord {
	switch strings.ToLower(strings.TrimSpace(platformID)) {
	case model.PlatformWorkBuddy:
		return c.host.ListWorkBuddyCheckinLogs()
	case model.PlatformTrae:
		return c.host.ListTraeCheckinLogs()
	case model.PlatformQoder:
		return c.host.ListQoderCheckinLogs()
	default:
		return nil
	}
}

// ClearPlatformCheckinLogs 清空指定平台签到历史日志。
func (c *Coordinator) ClearPlatformCheckinLogs(ctx context.Context, platformID string) error {
	switch strings.ToLower(strings.TrimSpace(platformID)) {
	case model.PlatformWorkBuddy:
		return c.host.ClearWorkBuddyCheckinLogs(ctx)
	case model.PlatformTrae:
		return c.host.ClearTraeCheckinLogs(ctx)
	case model.PlatformQoder:
		return c.host.ClearQoderCheckinLogs(ctx)
	default:
		return fmt.Errorf("平台 %s 不支持每日签到", platformID)
	}
}
