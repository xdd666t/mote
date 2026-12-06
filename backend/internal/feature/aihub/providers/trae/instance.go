package trae

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"mote/backend/internal/feature/aihub/model"
)

func (d *Driver) PrepareInstanceDir(ctx context.Context, inst model.ManagedInstance) (string, error) {
	exeKey := model.PlatformTrae
	if strings.TrimSpace(inst.TargetVariant) != "" {
		exeKey = model.NormalizeTraeVariant(inst.TargetVariant)
	}
	if strings.TrimSpace(inst.BindAccountID) == "" {
		return exeKey, nil
	}
	acc, ok := d.deps.Repo.FindTraeAccount(inst.BindAccountID)
	if !ok {
		return "", fmt.Errorf("实例绑定的 Trae 账号不存在: %s", inst.BindAccountID)
	}
	exeKey = model.NormalizeTraeVariant(acc.Variant)
	storagePath := filepath.Join(inst.ProfileDir, "User", "globalStorage", "storage.json")
	if err := d.injectTraeToStoragePath(ctx, storagePath, acc); err != nil {
		return "", err
	}
	return exeKey, nil
}

func (d *Driver) ReconcileInstanceWriteback(ctx context.Context, profileDir, accountID string) bool {
	acc, ok := d.deps.Repo.FindTraeAccount(accountID)
	if !ok {
		return false
	}
	storagePath := filepath.Join(profileDir, "User", "globalStorage", "storage.json")
	local, err := readTraeLocalAuth(storagePath, acc.Variant)
	if err != nil || local.AccessToken == "" || local.ExpiresAt <= acc.ExpiresAt {
		return false
	}
	sameUser := (acc.UserID != "" && local.UserID == acc.UserID) ||
		(acc.Email != "" && acc.Email != "unknown" && strings.EqualFold(acc.Email, local.Email))
	if !sameUser {
		return false
	}
	atSealed, err := d.deps.Env.SealSecret(local.AccessToken)
	if err != nil {
		return false
	}
	var rtSealed string
	if local.RefreshToken != "" {
		rtSealed, _ = d.deps.Env.SealSecret(local.RefreshToken)
	}
	var updated bool
	_ = d.deps.Repo.Mutate(ctx, func(st *model.PersistedHubStateV4) (bool, error) {
		for i := range st.TraeAccounts {
			if st.TraeAccounts[i].ID == acc.ID {
				st.TraeAccounts[i].AccessTokenSealed = atSealed
				if rtSealed != "" {
					st.TraeAccounts[i].RefreshTokenSealed = rtSealed
				}
				st.TraeAccounts[i].ExpiresAt = local.ExpiresAt
				updated = true
				return true, nil
			}
		}
		return false, nil
	})
	return updated
}
