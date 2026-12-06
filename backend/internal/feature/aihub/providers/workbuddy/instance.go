package workbuddy

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
)

func InstanceAuthFilePath(profileDir string) string {
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(profileDir, "Library", "Application Support", "CodeBuddyExtension", "Data", "Public", "auth", wbAuthFileName)
	case "linux":
		return filepath.Join(profileDir, ".local", "share", "CodeBuddyExtension", "Data", "Public", "auth", wbAuthFileName)
	default:
		return filepath.Join(profileDir, "localappdata", "CodeBuddyExtension", "Data", "Public", "auth", wbAuthFileName)
	}
}

func (d *Driver) PrepareInstanceDir(ctx context.Context, inst model.ManagedInstance) ([]string, error) {
	env := providers.BuildIsolatedDesktopBaseEnv(inst.ProfileDir)
	if strings.TrimSpace(inst.BindAccountID) == "" {
		return env, nil
	}
	acc, ok := d.deps.Repo.FindWorkBuddyAccount(inst.BindAccountID)
	if !ok {
		return nil, fmt.Errorf("实例绑定的 WorkBuddy 账号不存在: %s", inst.BindAccountID)
	}
	if acc.RequiresReauth {
		return nil, errors.New("该 WorkBuddy 账号需要重新授权，已阻止启动多开实例")
	}
	authFile := InstanceAuthFilePath(inst.ProfileDir)
	if err := d.writeWorkBuddySessionToFile(ctx, authFile, acc, false); err != nil {
		return nil, err
	}
	return env, nil
}

func (d *Driver) ReconcileInstanceWriteback(ctx context.Context, profileDir, accountID string) bool {
	acc, ok := d.deps.Repo.FindWorkBuddyAccount(accountID)
	if !ok {
		return false
	}
	authFile := InstanceAuthFilePath(profileDir)
	if !providers.FileExistsRegular(authFile) || providers.FileExistsRegular(workBuddyLogoutMarkerPath(authFile)) {
		return false
	}
	raw, err := os.ReadFile(authFile)
	if err != nil || len(raw) == 0 {
		return false
	}
	parsed, err := d.parseWBLocalSecret(ctx, string(raw))
	if err != nil || parsed.AccessToken == "" || parsed.ExpiresAt <= acc.ExpiresAt {
		return false
	}
	if acc.UID != "" && parsed.UID != "" && !strings.EqualFold(acc.UID, parsed.UID) {
		return false
	}
	atSealed, err := d.deps.Env.SealSecret(parsed.AccessToken)
	if err != nil {
		return false
	}
	var rtSealed string
	if parsed.RefreshToken != "" {
		rtSealed, _ = d.deps.Env.SealSecret(parsed.RefreshToken)
	}
	var updated bool
	_ = d.deps.Repo.Mutate(ctx, func(st *model.PersistedHubStateV4) (bool, error) {
		for i := range st.WorkBuddyAccounts {
			if st.WorkBuddyAccounts[i].ID == acc.ID {
				st.WorkBuddyAccounts[i].AccessTokenSealed = atSealed
				if rtSealed != "" {
					st.WorkBuddyAccounts[i].RefreshTokenSealed = rtSealed
				}
				st.WorkBuddyAccounts[i].ExpiresAt = parsed.ExpiresAt
				updated = true
				return true, nil
			}
		}
		return false, nil
	})
	return updated
}
