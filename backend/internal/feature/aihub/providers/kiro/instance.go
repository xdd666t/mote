package kiro

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
)

func (d *Driver) PrepareInstanceDir(inst model.ManagedInstance) ([]string, error) {
	env := providers.BuildIsolatedDesktopBaseEnv(inst.ProfileDir)
	if strings.TrimSpace(inst.BindAccountID) == "" {
		return env, nil
	}
	acc, ok := d.deps.Repo.FindKiroAccount(inst.BindAccountID)
	if !ok {
		return nil, fmt.Errorf("实例绑定的 Kiro 账号不存在: %s", inst.BindAccountID)
	}
	ssoCacheDir := filepath.Join(inst.ProfileDir, ".aws", "sso", "cache")
	profilePath := filepath.Join(inst.ProfileDir, "User", "globalStorage", "kiro.kiroagent", "profile.json")
	if err := d.injectKiroAccountToPaths(ssoCacheDir, profilePath, acc); err != nil {
		return nil, err
	}
	return env, nil
}

func (d *Driver) ReconcileInstanceWriteback(ctx context.Context, profileDir, accountID string) bool {
	acc, ok := d.deps.Repo.FindKiroAccount(accountID)
	if !ok {
		return false
	}
	raw, err := os.ReadFile(filepath.Join(profileDir, ".aws", "sso", "cache", kiroLocalAuthFileName))
	if err != nil || len(raw) == 0 {
		return false
	}
	var doc map[string]any
	if json.Unmarshal(raw, &doc) != nil || doc == nil {
		return false
	}
	localAT := providers.FirstString(doc, "accessToken", "access_token")
	localRT := providers.FirstString(doc, "refreshToken", "refresh_token")
	localExp := providers.ParseTimestampMs(doc["expiresAt"])
	if localAT == "" || localExp <= acc.ExpiresAt {
		return false
	}
	atSealed, err := d.deps.Env.SealSecret(localAT)
	if err != nil {
		return false
	}
	var rtSealed string
	if localRT != "" {
		rtSealed, _ = d.deps.Env.SealSecret(localRT)
	}
	var updated bool
	_ = d.deps.Repo.Mutate(ctx, func(st *model.PersistedHubStateV4) (bool, error) {
		for i := range st.KiroAccounts {
			if st.KiroAccounts[i].ID == acc.ID {
				st.KiroAccounts[i].AccessTokenSealed = atSealed
				if rtSealed != "" {
					st.KiroAccounts[i].RefreshTokenSealed = rtSealed
				}
				st.KiroAccounts[i].ExpiresAt = localExp
				updated = true
				return true, nil
			}
		}
		return false, nil
	})
	return updated
}
