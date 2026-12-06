package aihub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"mote/backend/internal/core/persistence"
)

// validateManagedInstanceDir 校验任意平台的多开目录不得与该平台的默认宿主配置或凭据目录重叠，防止串号与覆盖。
func (r *Runtime) validateManagedInstanceDir(platformID, profileDir string) error {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	if plat == PlatformAntigravity {
		return r.validateAntigravityInstanceDir(profileDir)
	}
	cleanProfile, err := canonicalizePathForOverlap(profileDir)
	if err != nil {
		return fmt.Errorf("解析多开实例目录失败: %w", err)
	}
	var forbiddenRoots []string
	switch plat {
	case PlatformCodex:
		forbiddenRoots = []string{r.codexHomeDir()}
	case PlatformCursor:
		forbiddenRoots = []string{r.cursorDataRoot()}
	case PlatformTrae:
		for _, v := range allTraeVariants {
			storagePath := r.traeStoragePathForVariant(v)
			// storagePath 为 <DataRoot>/User/globalStorage/storage.json
			dataRoot := filepath.Dir(filepath.Dir(filepath.Dir(storagePath)))
			forbiddenRoots = append(forbiddenRoots, dataRoot)
		}
	case PlatformKiro:
		forbiddenRoots = []string{
			r.kiroDataRoot(),
			filepath.Join(r.homeDir, ".aws"),
			r.kiroSSOCacheDir(),
		}
	case PlatformWorkBuddy:
		forbiddenRoots = []string{
			filepath.Dir(r.workBuddyAuthFilePath()),
			filepath.Join(r.appDataDir, "WorkBuddy"),
		}
	case PlatformQoder:
		forbiddenRoots = []string{
			r.qoderDesktopDir(QoderChannelCN),
			r.qoderDesktopDir(QoderChannelGlobal),
			r.qoderIDEDataRoot(),
			r.qoderCLIDir(QoderChannelCN),
			r.qoderCLIDir(QoderChannelGlobal),
		}
	}
	for _, root := range forbiddenRoots {
		if strings.TrimSpace(root) == "" {
			continue
		}
		cleanRoot, rErr := canonicalizePathForOverlap(root)
		if rErr != nil || cleanRoot == "" {
			continue
		}
		if pathsOverlap(cleanProfile, cleanRoot) {
			return fmt.Errorf("多开目录 %s 与默认 %s 宿主数据目录 %s 重叠，已阻止启动以防串号污染", profileDir, plat, root)
		}
	}
	return nil
}

// checkInstanceAccountConcurrency 阻止同一账号在多个活跃客户端/实例中并发双开，防止 OAuth refresh_token 轮换碰撞或触发风控。
func (r *Runtime) checkInstanceAccountConcurrency(inst ManagedInstance) error {
	bindID := strings.TrimSpace(inst.BindAccountID)
	if bindID == "" {
		return nil
	}
	// Codex APIKey 模式不涉及 OAuth refresh_token 轮换，允许同 Key 多开。
	if inst.Platform == PlatformCodex {
		if acc, ok := r.findCodexAccount(bindID); ok && acc.AuthMode == "apikey" {
			return nil
		}
	}

	r.mu.RLock()
	others := append([]ManagedInstance(nil), r.state.Instances...)
	r.mu.RUnlock()
	for _, other := range others {
		if other.ID == inst.ID || other.Platform != inst.Platform {
			continue
		}
		if strings.TrimSpace(other.BindAccountID) != bindID {
			continue
		}
		otherRunning := other.LastPID > 0 && r.launcher().IsPIDRunning(other.LastPID)
		if otherRunning {
			return fmt.Errorf("该账号已在运行中的多开实例「%s」中使用，已阻止同号并发双开以防 Token 轮换碰撞或触发风控", other.Name)
		}
	}

	// Codex OAuth 账号额外校验本机主客户端是否正在使用同一账号，避免双端争抢 refresh_token 导致 refresh_token_reused。
	if inst.Platform == PlatformCodex {
		if acc, ok := r.findCodexAccount(bindID); ok && acc.AuthMode != "apikey" {
			if r.isCodexAccountUsedByHostClient(acc) {
				return errors.New("检测到本机 Codex 主客户端正在运行并使用同一 OAuth 账号，已阻止双开以防 refresh_token_reused 导致会话被吊销；请先关闭主客户端或切换其他账号")
			}
		}
	}
	return nil
}

func (r *Runtime) isCodexAccountUsedByHostClient(acc storedCodexAccount) bool {
	if !r.launcher().IsAnyImageRunning([]string{"Codex.exe", "ChatGPT.exe", "codex.exe"}) {
		return false
	}
	raw, err := r.readCodexLocalAuthRaw()
	if err != nil {
		return false
	}
	curRefTok := strings.TrimSpace(r.openSecret(acc.RefreshTokenSealed))
	return codexRawMatchesAccount(raw, acc, curRefTok)
}

func (r *Runtime) validateAntigravityInstanceAccount(acc storedAntigravityAccount) error {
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
	return validateAntigravitySwitchPreconditions(acc, r.openSecret(acc.RefreshTokenSealed))
}

func workBuddyInstanceAuthFilePath(profileDir string) string {
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(profileDir, "Library", "Application Support", "CodeBuddyExtension", "Data", "Public", "auth", wbAuthFileName)
	case "linux":
		return filepath.Join(profileDir, ".local", "share", "CodeBuddyExtension", "Data", "Public", "auth", wbAuthFileName)
	default:
		return filepath.Join(profileDir, "localappdata", "CodeBuddyExtension", "Data", "Public", "auth", wbAuthFileName)
	}
}

func workBuddyInstanceIsolatedEnv(profileDir string) []string {
	env := []string{
		"HOME=" + profileDir,
		"USERPROFILE=" + profileDir,
	}
	switch runtime.GOOS {
	case "linux":
		env = append(env, "XDG_DATA_HOME="+filepath.Join(profileDir, ".local", "share"))
	case "windows":
		env = append(env, "LOCALAPPDATA="+filepath.Join(profileDir, "localappdata"))
	}
	return env
}

func (r *Runtime) prepareWorkBuddyInstanceDir(ctx context.Context, inst ManagedInstance) ([]string, error) {
	env := workBuddyInstanceIsolatedEnv(inst.ProfileDir)
	if strings.TrimSpace(inst.BindAccountID) == "" {
		return env, nil
	}
	acc, ok := r.findWorkBuddyAccount(inst.BindAccountID)
	if !ok {
		return nil, fmt.Errorf("实例绑定的 WorkBuddy 账号不存在: %s", inst.BindAccountID)
	}
	if acc.RequiresReauth {
		return nil, errors.New("该 WorkBuddy 账号需要重新授权，已阻止启动多开实例")
	}
	authFile := workBuddyInstanceAuthFilePath(inst.ProfileDir)
	if err := r.writeWorkBuddySessionToFile(ctx, authFile, acc, false); err != nil {
		return nil, err
	}
	return env, nil
}

func (r *Runtime) prepareCursorInstanceDir(inst ManagedInstance) error {
	if strings.TrimSpace(inst.BindAccountID) == "" {
		return nil
	}
	acc, ok := r.findCursorAccount(inst.BindAccountID)
	if !ok {
		return fmt.Errorf("实例绑定的 Cursor 账号不存在: %s", inst.BindAccountID)
	}
	dbPath := filepath.Join(inst.ProfileDir, "User", "globalStorage", "state.vscdb")
	return r.injectCursorStateDB(dbPath, acc)
}

func (r *Runtime) prepareTraeInstanceDir(ctx context.Context, inst ManagedInstance) (string, error) {
	exeKey := PlatformTrae
	if strings.TrimSpace(inst.BindAccountID) == "" {
		return exeKey, nil
	}
	acc, ok := r.findTraeAccount(inst.BindAccountID)
	if !ok {
		return "", fmt.Errorf("实例绑定的 Trae 账号不存在: %s", inst.BindAccountID)
	}
	exeKey = normalizeTraeVariant(acc.Variant)
	storagePath := filepath.Join(inst.ProfileDir, "User", "globalStorage", "storage.json")
	if err := r.injectTraeToStoragePath(ctx, storagePath, acc); err != nil {
		return "", err
	}
	return exeKey, nil
}

func (r *Runtime) prepareKiroInstanceDir(inst ManagedInstance) ([]string, error) {
	env := []string{
		"HOME=" + inst.ProfileDir,
		"USERPROFILE=" + inst.ProfileDir,
	}
	if strings.TrimSpace(inst.BindAccountID) == "" {
		return env, nil
	}
	acc, ok := r.findKiroAccount(inst.BindAccountID)
	if !ok {
		return nil, fmt.Errorf("实例绑定的 Kiro 账号不存在: %s", inst.BindAccountID)
	}
	ssoCacheDir := filepath.Join(inst.ProfileDir, ".aws", "sso", "cache")
	profilePath := filepath.Join(inst.ProfileDir, "User", "globalStorage", "kiro.kiroagent", "profile.json")
	if err := r.injectKiroAccountToPaths(ssoCacheDir, profilePath, acc); err != nil {
		return nil, err
	}
	return env, nil
}

func (r *Runtime) prepareQoderInstanceDir(inst ManagedInstance) (string, []string, error) {
	env := []string{
		"HOME=" + inst.ProfileDir,
		"USERPROFILE=" + inst.ProfileDir,
	}
	exeKey := PlatformQoder
	if strings.TrimSpace(inst.BindAccountID) == "" {
		return exeKey, env, nil
	}
	acc, ok := r.findQoderAccount(inst.BindAccountID)
	if !ok {
		return "", nil, fmt.Errorf("实例绑定的 Qoder 账号不存在: %s", inst.BindAccountID)
	}
	ch := normalizeQoderChannel(acc.Channel)
	exeKey = ch
	spec := qoderSpecForChannel(ch)

	info := r.unsealJSONMap(acc.UserInfoRawSealed)
	plan := r.unsealJSONMap(acc.UserPlanRawSealed)
	usage := r.unsealJSONMap(acc.CreditUsageRawSealed)
	if err := validateQoderChannelMarker(info, plan, ch); err != nil {
		return "", nil, fmt.Errorf("渠道隔离拦截 (%s): 禁止跨区注入多开实例", err.Error())
	}

	accessTok := r.openSecret(acc.AccessTokenSealed)
	refreshTok := r.openSecret(acc.RefreshTokenSealed)
	if strings.TrimSpace(accessTok) == "" {
		return "", nil, errors.New("Qoder 账号缺少 accessToken，请重新登录")
	}

	// 1. 写入实例独立 HOME 下的 CLI 凭据（始终安全且不触碰宿主全局）
	cliDir := filepath.Join(inst.ProfileDir, spec.CLIDir, ".auth")
	cliProfile := buildQoderClientProfile(acc, info, accessTok, refreshTok, false)
	if rawCLI, err := json.Marshal(cliProfile); err == nil {
		if encCLI, err := qoderEncryptCLIBytes(cliDir, rawCLI); err == nil {
			_ = persistence.AtomicWriteFile(filepath.Join(cliDir, qoderCLIUserFile), encCLI, 0o600)
		}
	}

	// 2. Desktop/IDE 凭据依赖实例自身的 Local State（Electron DPAPI 密钥）。
	// 严禁复写宿主全局目录或拷贝宿主 Local State（防止共享遥测指纹与污染主端）。
	localStatePath := filepath.Join(inst.ProfileDir, "Local State")
	if !fileExistsRegular(localStatePath) {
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

	// 国际版同步写入实例内的 IDE state.vscdb，完全不触碰全局 Qoder IDE。
	if spec.SupportsIDE {
		instDBPath := filepath.Join(inst.ProfileDir, "User", "globalStorage", "state.vscdb")
		_ = r.injectQoderIDEStateDBAt(inst.ProfileDir, instDBPath, info, plan, usage, accessTok, refreshTok)
	}
	return exeKey, env, nil
}
