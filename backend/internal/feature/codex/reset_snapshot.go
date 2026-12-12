package codex

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"mote/backend/internal/ai/spi"
	"time"
)

func creditDocKey(key [3]string) string {
	data, _ := json.Marshal(key)
	return fmt.Sprintf("reset-times:%x", sha256.Sum256(data))
}

func (r resetCreditResult) matches(acc spi.StoredAccount, now time.Time) bool {
	if r.CheckedAt <= 0 || r.CheckedAt > now.UnixMilli() || r.AvailableCount < 0 || len(r.Credits) > r.AvailableCount {
		return false
	}
	for _, credit := range r.Credits {
		if credit.ExpiresAt > 0 && credit.ExpiresAt <= now.UnixMilli() {
			return false
		}
	}
	q := decodeQuota(acc)
	if q == nil || q.UpdatedAt <= r.CheckedAt {
		return true
	}
	if q.ResetCreditsAvailable != r.AvailableCount {
		return false
	}
	for i, v := range q.ResetCredits {
		if i >= len(r.Credits) {
			return false
		}
		c := r.Credits[i]
		if (v.ExpiresAt > 0 && v.ExpiresAt != c.ExpiresAt) || (v.GrantedAt > 0 && v.GrantedAt != c.GrantedAt) {
			return false
		}
	}
	return true
}

// 仅恢复展示数据，兑换必须在当前进程重新获取确认。
func (p *Plugin) cachedResetTimes(ctx context.Context, id string) (*resetCreditResult, error) {
	acc, ok, err := p.svc.Store.GetAccount(ctx, id)
	if err != nil || !ok || acc.ID != id || acc.Platform != PlatformID {
		return nil, err
	}
	pl := decodePayload(acc)
	if !resetAllowed(acc, pl) {
		return nil, nil
	}
	key := [3]string{id, pl.AccountID, pl.UserID}
	raw, found, err := p.svc.Store.GetRawDocument(ctx, creditDocKey(key))
	if err != nil || !found {
		return nil, err
	}
	var r resetCreditResult
	now := time.Now()
	if json.Unmarshal([]byte(raw), &r) != nil || !r.matches(acc, now) || now.Sub(time.UnixMilli(r.CheckedAt)) > 30*24*time.Hour || len(r.Credits) != r.AvailableCount {
		return nil, nil
	}
	for _, c := range r.Credits {
		if c.ExpiresAt <= 0 {
			return nil, nil
		}
	}
	r.Confirmation = ""
	return &r, nil
}
