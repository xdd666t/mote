package antigravity

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"mote/backend/internal/core/persistence"
	"mote/backend/internal/feature/aihub/model"
)

func (d *Driver) ValidateInstanceAccount(acc model.StoredAntigravityAccount) error {
	if acc.Disabled {
		return errors.New("该 Antigravity 账号已禁用，已阻止启动多开实例以保护账号安全")
	}
	if acc.RequiresReauth {
		return errors.New("该 Antigravity 账号需要重新授权，请先重新 OAuth 登录后再启动实例")
	}
	if acc.Quota != nil && acc.Quota.IsForbidden {
		return errors.New("该 Antigravity 账号处于服务端受限状态（403/Forbidden），已阻止启动多开实例以防持续触碰风控")
	}
	switch strings.ToUpper(strings.TrimSpace(acc.ErrorReason)) {
	case "ACCOUNT_DISABLED", "VALIDATION_REQUIRED", "SUBSCRIPTION_REQUIRED", "AUTH_FAILED":
		return fmt.Errorf("该 Antigravity 账号当前处于受限状态（%s），已阻止启动多开实例以保护账号安全", acc.ErrorReason)
	}
	return validateAntigravitySwitchPreconditions(acc, d.deps.Env.OpenSecret(acc.RefreshTokenSealed))
}

func (d *Driver) PrepareInstanceDir(ctx context.Context, inst model.ManagedInstance) error {
	geminiDir := filepath.Join(inst.ProfileDir, ".gemini")
	if err := os.MkdirAll(geminiDir, 0o700); err != nil {
		return fmt.Errorf("准备 Antigravity 实例凭据目录失败: %w", err)
	}
	if strings.TrimSpace(inst.BindAccountID) == "" {
		return nil
	}
	acc, ok := d.deps.Repo.FindAntigravityAccount(inst.BindAccountID)
	if !ok {
		return fmt.Errorf("实例绑定的 Antigravity 账号不存在: %s", inst.BindAccountID)
	}
	if err := d.ValidateInstanceAccount(acc); err != nil {
		return err
	}
	agCtx := d.deps.Host.WithAccountProxy(ctx, model.PlatformAntigravity, acc.ID)
	access, refresh, idTok, expirySec, err := d.ensureAntigravityFreshToken(agCtx, acc)
	if err != nil {
		return fmt.Errorf("准备实例 Antigravity Token 失败: %w", err)
	}
	var payload agSystemCredentialPayload
	payload.Token.AccessToken = access
	payload.Token.TokenType = "Bearer"
	payload.Token.RefreshToken = refresh
	payload.Token.Expiry = time.Unix(expirySec, 0).UTC().Format("2006-01-02T15:04:05.000000Z")
	payload.AuthMethod = "consumer"
	payload.IDToken = idTok
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if err = persistence.AtomicWriteFile(filepath.Join(geminiDir, agFallbackFileName), raw, 0o600); err != nil {
		return fmt.Errorf("写入 Antigravity 实例凭据失败: %w", err)
	}
	cliDir := filepath.Join(geminiDir, "antigravity-cli")
	if err = os.MkdirAll(cliDir, 0o700); err == nil {
		_ = persistence.AtomicWriteFile(filepath.Join(cliDir, agCLISessionFileName), raw, 0o600)
	}
	if strings.EqualFold(strings.TrimSpace(inst.TargetVariant), "ide") {
		instDBPath := filepath.Join(inst.ProfileDir, "User", "globalStorage", "state.vscdb")
		_ = os.MkdirAll(filepath.Dir(instDBPath), 0o700)
		_ = injectAntigravityStateDB(ctx, instDBPath, acc, access, refresh, idTok, expirySec)
	}
	return nil
}
