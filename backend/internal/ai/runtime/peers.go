package runtime

import (
	"context"
	"strings"

	"mote/backend/internal/ai/spi"
)

var _ spi.PeerAccountCatalog = (*Runtime)(nil)

func (r *Runtime) ListPlatformAccounts(ctx context.Context, platformID string) ([]spi.StoredAccount, error) {
	if r == nil || r.Repo == nil {
		return nil, nil
	}
	return r.Repo.ListAccounts(ctx, strings.ToLower(strings.TrimSpace(platformID)))
}

func (r *Runtime) GetPlatformAccount(ctx context.Context, platformID, accountID string) (spi.StoredAccount, bool, error) {
	if r == nil || r.Repo == nil {
		return spi.StoredAccount{}, false, nil
	}
	return r.Repo.GetAccount(ctx, strings.ToLower(strings.TrimSpace(platformID)), strings.TrimSpace(accountID))
}

func (r *Runtime) ProjectPlatformAccount(platformID string, acc spi.StoredAccount, nowMs int64) (spi.AccountProjection, bool) {
	p, ok := r.Plugin(platformID)
	if !ok || p == nil {
		return spi.AccountProjection{}, false
	}
	return p.ProjectAccount(acc, nowMs), true
}
