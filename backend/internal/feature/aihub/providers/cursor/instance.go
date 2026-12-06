package cursor

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"

	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
)

func (d *Driver) PrepareInstanceDir(inst model.ManagedInstance) error {
	if strings.TrimSpace(inst.BindAccountID) == "" {
		return nil
	}
	acc, ok := d.deps.Repo.FindCursorAccount(inst.BindAccountID)
	if !ok {
		return fmt.Errorf("实例绑定的 Cursor 账号不存在: %s", inst.BindAccountID)
	}
	dbPath := filepath.Join(inst.ProfileDir, "User", "globalStorage", "state.vscdb")
	return d.injectCursorStateDB(dbPath, acc)
}

func (d *Driver) ReconcileInstanceWriteback(ctx context.Context, profileDir, accountID string) bool {
	acc, ok := d.deps.Repo.FindCursorAccount(accountID)
	if !ok {
		return false
	}
	dbPath := filepath.Join(profileDir, "User", "globalStorage", "state.vscdb")
	if !providers.FileExistsRegular(dbPath) {
		return false
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath)+"?mode=ro&_busy_timeout=2000")
	if err != nil {
		return false
	}
	defer db.Close()
	var localAT, localRT, localEmail string
	_ = db.QueryRow(`SELECT value FROM ItemTable WHERE key = ?`, cursorKeyAccessToken).Scan(&localAT)
	_ = db.QueryRow(`SELECT value FROM ItemTable WHERE key = ?`, cursorKeyRefreshToken).Scan(&localRT)
	_ = db.QueryRow(`SELECT value FROM ItemTable WHERE key = ?`, cursorKeyCachedEmail).Scan(&localEmail)
	localAT, _ = normalizeCursorAccessToken(localAT)
	if localAT == "" || (acc.Email != "" && localEmail != "" && !strings.EqualFold(acc.Email, strings.TrimSpace(localEmail))) {
		return false
	}
	curAT := d.deps.Env.OpenSecret(acc.AccessTokenSealed)
	if localAT == curAT || providers.JWTExpUnix(localAT) <= providers.JWTExpUnix(curAT) {
		return false
	}
	atSealed, err := d.deps.Env.SealSecret(localAT)
	if err != nil {
		return false
	}
	var rtSealed string
	if strings.TrimSpace(localRT) != "" {
		rtSealed, _ = d.deps.Env.SealSecret(strings.TrimSpace(localRT))
	}
	var updated bool
	_ = d.deps.Repo.Mutate(ctx, func(st *model.PersistedHubStateV4) (bool, error) {
		for i := range st.CursorAccounts {
			if st.CursorAccounts[i].ID == acc.ID {
				st.CursorAccounts[i].AccessTokenSealed = atSealed
				if rtSealed != "" {
					st.CursorAccounts[i].RefreshTokenSealed = rtSealed
				}
				updated = true
				return true, nil
			}
		}
		return false, nil
	})
	return updated
}
