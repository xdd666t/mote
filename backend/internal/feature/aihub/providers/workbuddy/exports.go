package workbuddy

import (
	"context"

	"mote/backend/internal/feature/aihub/model"
)

const (
	PkgActivity = wbPkgActivity
	PkgExtra    = wbPkgExtra
	PkgFreeMon  = wbPkgFreeMon
	PkgProMon   = wbPkgProMon
)

var (
	BuildClientSession       = buildWBClientSession
	ClassifyQuotaRefreshErr  = classifyWorkBuddyQuotaRefreshError
	ContainsEncryptedWrapper = containsWBEncryptedWrapper
	DecodeSessionWithKey     = decodeWBSessionWithKey
	OfficialNodeExecutable   = officialWorkBuddyNodeExecutable
)

func (d *Driver) FetchResourceV59(ctx context.Context, access, uid, domain string) (map[string]any, error) {
	return d.fetchWorkBuddyResourceV59(ctx, access, uid, domain)
}

func (d *Driver) UpsertAccount(ctx context.Context, in WBLocalSession) (model.StoredWorkBuddyAccount, error) {
	return d.upsertWorkBuddyAccount(ctx, in)
}
