package codex

import (
	"context"
	"errors"

	"mote/backend/internal/ai/spi"
)

var _ spi.WakeupCapable = (*Plugin)(nil)

// WakeupAccount 执行 Codex 定时窗口唤醒（通过轻量远端配额核验/刷新维持窗口活跃）。
func (p *Plugin) WakeupAccount(ctx context.Context, acc spi.StoredAccount, _ string) error {
	pl := decodePayload(acc)
	if pl.AuthMode == "apikey" {
		return errors.New("API Key 账号不支持配额唤醒")
	}
	if acc.RequiresReauth || acc.Status == "disabled" || acc.Status == "banned" || pl.DeviceRestricted {
		return errors.New("账号当前状态不可唤醒")
	}
	if p.svc.Events != nil {
		return p.svc.Events.TriggerRefreshAccount(ctx, PlatformID, acc.ID, true)
	}
	_, err := p.RefreshAccount(ctx, acc, true)
	return err
}
