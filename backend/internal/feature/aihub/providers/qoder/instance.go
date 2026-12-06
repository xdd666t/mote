package qoder

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"mote/backend/internal/core/persistence"
	"mote/backend/internal/feature/aihub/fingerprint"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/providers"
)

func (d *Driver) PrepareInstanceDir(inst model.ManagedInstance, fp *model.DeviceFingerprintProfile) (string, []string, error) {
	env := providers.BuildIsolatedDesktopBaseEnv(inst.ProfileDir)
	exeKey := model.PlatformQoder
	if strings.TrimSpace(inst.TargetVariant) != "" {
		exeKey = model.NormalizeQoderChannel(inst.TargetVariant)
	}
	if strings.TrimSpace(inst.BindAccountID) == "" {
		return exeKey, env, nil
	}
	acc, ok := d.deps.Repo.FindQoderAccount(inst.BindAccountID)
	if !ok {
		return "", nil, fmt.Errorf("实例绑定的 Qoder 账号不存在: %s", inst.BindAccountID)
	}
	ch := model.NormalizeQoderChannel(acc.Channel)
	exeKey = ch
	spec := qoderSpecForChannel(ch)

	info := providers.UnsealJSONMap(d.deps.Env, acc.UserInfoRawSealed)
	plan := providers.UnsealJSONMap(d.deps.Env, acc.UserPlanRawSealed)
	usageMap := providers.UnsealJSONMap(d.deps.Env, acc.CreditUsageRawSealed)
	if err := validateQoderChannelMarker(info, plan, ch); err != nil {
		return "", nil, fmt.Errorf("渠道隔离拦截 (%s): 禁止跨区注入多开实例", err.Error())
	}

	accessTok := d.deps.Env.OpenSecret(acc.AccessTokenSealed)
	refreshTok := d.deps.Env.OpenSecret(acc.RefreshTokenSealed)
	if strings.TrimSpace(accessTok) == "" {
		return "", nil, errors.New("Qoder 账号缺少 accessToken，请重新登录")
	}

	cliDir := filepath.Join(inst.ProfileDir, spec.CLIDir, ".auth")
	if fp != nil {
		_ = fingerprint.ApplyQoderCLIMachineID(cliDir, *fp)
	}
	cliProfile := buildQoderClientProfile(acc, info, accessTok, refreshTok, false)
	if rawCLI, err := json.Marshal(cliProfile); err == nil {
		if encCLI, err := qoderEncryptCLIBytes(cliDir, rawCLI); err == nil {
			_ = persistence.AtomicWriteFile(filepath.Join(cliDir, qoderCLIUserFile), encCLI, 0o600)
		}
	}

	localStatePath := filepath.Join(inst.ProfileDir, "Local State")
	if !providers.FileExistsRegular(localStatePath) {
		return "", nil, errors.New("Qoder 多开实例首次启动前尚未生成独立的 Local State 加密密钥，已阻止覆盖全局登录态；请先将绑定账号设为「不绑定」启动一次并关闭（或在独立窗口内手动登录），之后即可绑定账号隔离启动")
	}
	key, err := qoderLoadElectronKey(inst.ProfileDir)
	if err != nil {
		return "", nil, fmt.Errorf("读取实例 Qoder Local State 密钥失败: %w", err)
	}
	defer clear(key)

	deskProfile := buildQoderClientProfile(acc, info, accessTok, refreshTok, true)
	rawDesk, err := json.Marshal(deskProfile)
	if err != nil {
		return "", nil, err
	}
	encDesk, err := qoderEncryptV10WithKey(key, rawDesk)
	if err != nil {
		return "", nil, err
	}
	if err := persistence.AtomicWriteFile(filepath.Join(inst.ProfileDir, qoderDesktopAuthFile), encDesk, 0o600); err != nil {
		return "", nil, fmt.Errorf("写入实例 Qoder Desktop 凭据失败: %w", err)
	}
	for _, ov := range qoderDesktopOverlayFiles {
		_ = os.Remove(filepath.Join(inst.ProfileDir, ov))
	}
	_ = d.injectQoderIDEStateDBAt(inst.ProfileDir, filepath.Join(inst.ProfileDir, "User", "globalStorage", "state.vscdb"), info, plan, usageMap, accessTok, refreshTok)
	return exeKey, env, nil
}
