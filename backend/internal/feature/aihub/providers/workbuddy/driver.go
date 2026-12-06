package workbuddy

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"sync"

	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
)

const maxCheckinLogDays = 30

type Driver struct {
	deps    providers.Deps
	APIBase string

	wbKeyMu       sync.Mutex
	wbKeyCache    wbKeyState
	WBKeyOverride *wbOfficialKey
}

func NewDriver(deps providers.Deps) *Driver {
	return &Driver{
		deps:    deps,
		APIBase: "https://copilot.tencent.com",
	}
}

func (d *Driver) ID() string { return model.PlatformWorkBuddy }
func (d *Driver) Descriptor() model.PlatformDescriptor {
	return providers.PlatformDescriptorByID(model.PlatformWorkBuddy)
}

func (d *Driver) RefreshAccount(ctx context.Context, accountID string, _ bool) error {
	return d.refreshWorkBuddyAccount(ctx, accountID)
}

func (d *Driver) ImportLocal(ctx context.Context, _ string) error {
	return d.importWorkBuddyFromLocal(ctx)
}

func (d *Driver) SwitchAccount(ctx context.Context, accountID string) error {
	_, err := d.switchWorkBuddyAccount(ctx, model.SwitchAccountOptions{
		Platform:  model.PlatformWorkBuddy,
		AccountID: accountID,
	}, false)
	return err
}

func (d *Driver) SwitchAccountWithOptions(ctx context.Context, opts model.SwitchAccountOptions, restart bool) (model.SwitchAccountResult, error) {
	return d.switchWorkBuddyAccount(ctx, opts, restart)
}

func (d *Driver) StartOAuth(ctx context.Context, reauthAccountID string) (model.OAuthSessionView, error) {
	return d.startWorkBuddyOAuth(ctx, reauthAccountID)
}

func (d *Driver) RunDueAutoCheckins() {
	d.runDueAutoCheckins()
}

func (d *Driver) AuthFilePath() string { return d.workBuddyAuthFilePath() }
func (d *Driver) WriteSessionToFile(ctx context.Context, authFile string, acc model.StoredWorkBuddyAccount, touchHost bool) error {
	return d.writeWorkBuddySessionToFile(ctx, authFile, acc, touchHost)
}
func (d *Driver) ParseLocalSecret(ctx context.Context, raw string) (WBLocalSession, error) {
	return d.parseWBLocalSecret(ctx, raw)
}

func (d *Driver) DetectLocalCredential() (bool, string) {
	return d.detectWorkBuddyLocalCredential()
}

func (d *Driver) IdentifyDiskAccount(list []model.StoredWorkBuddyAccount) (diskID, diskLabel string) {
	authFile := d.workBuddyAuthFilePath()
	if !providers.FileExistsRegular(authFile) || providers.FileExistsRegular(workBuddyLogoutMarkerPath(authFile)) {
		return "", ""
	}
	raw, err := os.ReadFile(authFile)
	if err != nil {
		return "", ""
	}
	var doc map[string]any
	if json.Unmarshal(raw, &doc) != nil {
		return "", ""
	}
	if containsWBEncryptedWrapper(doc) {
		d.wbKeyMu.Lock()
		cachedKey := d.wbKeyCache.key
		d.wbKeyMu.Unlock()
		if cachedKey != nil {
			_ = decodeWBSessionWithKey(doc, cachedKey)
		}
	}
	accObj, _ := doc["account"].(map[string]any)
	uid := model.NonEmptyOr(providers.FirstString(doc, "uid"), providers.FirstString(accObj, "uid", "id"))
	email := model.NonEmptyOr(providers.FirstString(doc, "email"), providers.FirstString(accObj, "email"))
	if uid == "" {
		if tok := extractWBJSONAccessToken(doc); tok != "" {
			u, _ := extractWBTokenParts(tok)
			uid = u
		}
	}
	for _, a := range list {
		if (uid != "" && strings.EqualFold(a.UID, uid)) || (strings.Contains(email, "@") && strings.EqualFold(a.Email, email)) {
			return a.ID, model.NonEmptyOr(a.Nickname, model.NonEmptyOr(a.Email, a.UID))
		}
	}
	return "", ""
}

type (
	WBLocalSession = wbUpsertInput
	WBOfficialKey  = wbOfficialKey
)

const AuthFileName = wbAuthFileName

var (
	BuildQuotaFromRaw    = buildWorkBuddyQuotaFromRaw
	LogoutMarkerPath     = workBuddyLogoutMarkerPath
	NewOfficialKey       = newWBOfficialKey
	EncodeSessionWithKey = encodeWBSessionWithKey
)

var _ providers.PlatformDriver = (*Driver)(nil)
