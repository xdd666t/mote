package aihub

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"mote/backend/internal/feature/aihub/providers/workbuddy"
)

func TestMultiInstanceTrueIsolationNeverPollutesGlobalCredentials(t *testing.T) {
	mock := newMockLauncher()
	rt, home := newIsolatedTestRuntime(t, mock)
	ctx := context.Background()

	// 伪造各平台可执行文件
	makeExe := func(name string) string {
		p := filepath.Join(home, "bin", name)
		_ = os.MkdirAll(filepath.Dir(p), 0o700)
		_ = os.WriteFile(p, []byte("fake"), 0o700)
		return p
	}
	_, _ = rt.UpdateSettings(ctx, SettingsPatchInput{
		CustomClientPaths: map[string]string{
			PlatformCursor:    makeExe("Cursor.exe"),
			PlatformTrae:      makeExe("Trae.exe"),
			TraeVariantCN:     makeExe("Trae CN.exe"),
			PlatformKiro:      makeExe("Kiro.exe"),
			PlatformWorkBuddy: makeExe("WorkBuddy.exe"),
			PlatformQoder:     makeExe("Qoder.exe"),
			QoderChannelCN:    makeExe("QoderCN.exe"),
		},
	})

	// 1. Cursor: 全局 state.vscdb 保持原账号，隔离目录写入目标账号
	globalCursorDB := rt.cursorStateDBPath()
	_ = os.MkdirAll(filepath.Dir(globalCursorDB), 0o700)
	_ = rt.injectCursorStateDB(globalCursorDB, storedCursorAccount{
		Email:             "global@cursor.dev",
		AccessTokenSealed: mustSeal(t, rt, "cursor-global-token"),
	})
	cursorAcc := storedCursorAccount{
		ID:                "cur_iso_1",
		Email:             "isolated@cursor.dev",
		AccessTokenSealed: mustSeal(t, rt, "cursor-isolated-token"),
		MembershipType:    "pro",
	}
	rt.repo.Lock()
	rt.repo.StateLocked().CursorAccounts = append(rt.repo.StateLocked().CursorAccounts, cursorAcc)
	rt.repo.StateLocked().ActiveAccountIDs[PlatformCursor] = "cur_global_orig"
	_ = rt.saveStateLocked(ctx)
	rt.repo.Unlock()

	_, curInst, err := rt.UpsertInstance(ctx, ManagedInstanceInput{
		Platform:      PlatformCursor,
		Name:          "Cursor 隔离号",
		BindAccountID: cursorAcc.ID,
	})
	if err != nil {
		t.Fatalf("upsert cursor instance: %v", err)
	}
	if _, _, err = rt.StartInstance(ctx, curInst.ID); err != nil {
		t.Fatalf("start cursor instance: %v", err)
	}
	// 校验全局 Cursor DB 未被污染
	if got := readSQLiteItemValue(t, globalCursorDB, cursorKeyAccessToken); got != "cursor-global-token" {
		t.Fatalf("global cursor token was polluted: got %q", got)
	}
	if rt.Snapshot().ActiveAccountIDs[PlatformCursor] != "cur_global_orig" {
		t.Fatalf("global active cursor account changed: %q", rt.Snapshot().ActiveAccountIDs[PlatformCursor])
	}
	// 校验实例内 state.vscdb 写入了目标账号
	instCursorDB := filepath.Join(curInst.ProfileDir, "User", "globalStorage", "state.vscdb")
	if got := readSQLiteItemValue(t, instCursorDB, cursorKeyAccessToken); got != "cursor-isolated-token" {
		t.Fatalf("instance cursor token mismatch: got %q", got)
	}

	// 同一个 Cursor 账号禁止并发双开
	_, curInst2, err := rt.UpsertInstance(ctx, ManagedInstanceInput{
		Platform:      PlatformCursor,
		Name:          "Cursor 重复号",
		BindAccountID: cursorAcc.ID,
	})
	if err != nil {
		t.Fatalf("upsert cursor instance 2: %v", err)
	}
	if _, _, err = rt.StartInstance(ctx, curInst2.ID); err == nil || !strings.Contains(err.Error(), "并发双开") {
		t.Fatalf("expected concurrent duplicate Cursor account blocked, got %v", err)
	}

	// 2. Trae: 全局 storage.json 不被污染，实例 storage.json 正确写入
	globalTraeStorage := rt.traeStoragePathForVariant(TraeVariantCN)
	_ = os.MkdirAll(filepath.Dir(globalTraeStorage), 0o700)
	origTraeContent := `{"globalMarker":"untouched"}`
	_ = os.WriteFile(globalTraeStorage, []byte(origTraeContent), 0o600)

	traeAcc := storedTraeAccount{
		ID:                "trae_iso_1",
		Variant:           TraeVariantCN,
		Email:             "isolated@trae.cn",
		UserID:            "uid_trae_iso",
		AccessTokenSealed: mustSeal(t, rt, "trae-isolated-token"),
	}
	rt.repo.Lock()
	rt.repo.StateLocked().TraeAccounts = append(rt.repo.StateLocked().TraeAccounts, traeAcc)
	_ = rt.saveStateLocked(ctx)
	rt.repo.Unlock()

	_, traeInst, err := rt.UpsertInstance(ctx, ManagedInstanceInput{
		Platform:      PlatformTrae,
		Name:          "Trae 隔离号",
		BindAccountID: traeAcc.ID,
	})
	if err != nil {
		t.Fatalf("upsert trae instance: %v", err)
	}
	if _, _, err = rt.StartInstance(ctx, traeInst.ID); err != nil {
		t.Fatalf("start trae instance: %v", err)
	}
	if rawGlobal, _ := os.ReadFile(globalTraeStorage); string(rawGlobal) != origTraeContent {
		t.Fatalf("global trae storage.json polluted: %s", string(rawGlobal))
	}
	instTraeStorage := filepath.Join(traeInst.ProfileDir, "User", "globalStorage", "storage.json")
	parsedTrae, err := readTraeLocalAuth(instTraeStorage, TraeVariantCN)
	if err != nil || parsedTrae.AccessToken != "trae-isolated-token" {
		t.Fatalf("expected isolated trae token written, got %+v err=%v", parsedTrae, err)
	}

	// 3. Kiro: 全局 ~/.aws/sso/cache 不被污染，实例目录和 HOME/USERPROFILE 完整隔离
	globalKiroAuth := rt.kiroAuthTokenPath()
	_ = os.MkdirAll(filepath.Dir(globalKiroAuth), 0o700)
	origKiro := `{"accessToken":"kiro-global-token"}`
	_ = os.WriteFile(globalKiroAuth, []byte(origKiro), 0o600)

	kiroAcc := storedKiroAccount{
		ID:                "kiro_iso_1",
		Email:             "isolated@kiro.dev",
		AuthMethod:        "social",
		AccessTokenSealed: mustSeal(t, rt, "kiro-isolated-token"),
		ProfileRawSealed:  mustSeal(t, rt, `{"arn":"arn:aws:kiro::123:profile/iso"}`),
	}
	rt.repo.Lock()
	rt.repo.StateLocked().KiroAccounts = append(rt.repo.StateLocked().KiroAccounts, kiroAcc)
	_ = rt.saveStateLocked(ctx)
	rt.repo.Unlock()

	_, kiroInst, err := rt.UpsertInstance(ctx, ManagedInstanceInput{
		Platform:      PlatformKiro,
		Name:          "Kiro 隔离号",
		BindAccountID: kiroAcc.ID,
	})
	if err != nil {
		t.Fatalf("upsert kiro instance: %v", err)
	}
	if _, _, err = rt.StartInstance(ctx, kiroInst.ID); err != nil {
		t.Fatalf("start kiro instance: %v", err)
	}
	if rawGlobal, _ := os.ReadFile(globalKiroAuth); string(rawGlobal) != origKiro {
		t.Fatalf("global kiro auth polluted: %s", string(rawGlobal))
	}
	instKiroAuth := filepath.Join(kiroInst.ProfileDir, ".aws", "sso", "cache", kiroLocalAuthFileName)
	rawInstKiro, err := os.ReadFile(instKiroAuth)
	if err != nil || !strings.Contains(string(rawInstKiro), "kiro-isolated-token") {
		t.Fatalf("expected isolated kiro auth written, err=%v raw=%s", err, string(rawInstKiro))
	}
	lastEnv := strings.Join(mock.launchDetachedEnvs[len(mock.launchDetachedEnvs)-1], ";")
	if !strings.Contains(lastEnv, "HOME="+kiroInst.ProfileDir) || !strings.Contains(lastEnv, "USERPROFILE="+kiroInst.ProfileDir) {
		t.Fatalf("expected Kiro HOME/USERPROFILE isolated env, got %s", lastEnv)
	}

	// 4. WorkBuddy: 全局 workbuddy-desktop.info 不被污染，实例目录与 LOCALAPPDATA/HOME 完整隔离
	globalWBAuth := rt.workBuddyAuthFilePath()
	_ = os.MkdirAll(filepath.Dir(globalWBAuth), 0o700)
	origWB := `{"auth":{"accessToken":"wb-global-token"}}`
	_ = os.WriteFile(globalWBAuth, []byte(origWB), 0o600)

	wbAcc := storedWorkBuddyAccount{
		ID:                "wb_iso_1",
		UID:               "wb_uid_iso",
		Nickname:          "WB隔离号",
		AccessTokenSealed: mustSeal(t, rt, "wb-isolated-token"),
	}
	rt.repo.Lock()
	rt.repo.StateLocked().WorkBuddyAccounts = append(rt.repo.StateLocked().WorkBuddyAccounts, wbAcc)
	_ = rt.saveStateLocked(ctx)
	rt.repo.Unlock()

	_, wbInst, err := rt.UpsertInstance(ctx, ManagedInstanceInput{
		Platform:      PlatformWorkBuddy,
		Name:          "WorkBuddy 隔离号",
		BindAccountID: wbAcc.ID,
	})
	if err != nil {
		t.Fatalf("upsert wb instance: %v", err)
	}
	if _, _, err = rt.StartInstance(ctx, wbInst.ID); err != nil {
		t.Fatalf("start wb instance: %v", err)
	}
	if rawGlobal, _ := os.ReadFile(globalWBAuth); string(rawGlobal) != origWB {
		t.Fatalf("global workbuddy auth polluted: %s", string(rawGlobal))
	}
	instWBAuth := workbuddy.InstanceAuthFilePath(wbInst.ProfileDir)
	rawInstWB, err := os.ReadFile(instWBAuth)
	if err != nil || !strings.Contains(string(rawInstWB), "wb-isolated-token") {
		t.Fatalf("expected isolated workbuddy auth written, err=%v raw=%s", err, string(rawInstWB))
	}
	wbLastEnv := strings.Join(mock.launchDetachedEnvs[len(mock.launchDetachedEnvs)-1], ";")
	if runtime.GOOS == "windows" && !strings.Contains(wbLastEnv, "LOCALAPPDATA="+filepath.Join(wbInst.ProfileDir, "localappdata")) {
		t.Fatalf("expected WorkBuddy LOCALAPPDATA isolated env on windows, got %s", wbLastEnv)
	}

	// 5. Qoder: 首次无 Local State 时绑定账号必须拦截且绝不触碰全局 Qoder 目录；不绑定可冷启动
	globalQoderCLI := filepath.Join(rt.qoderCLIDir(QoderChannelCN), qoderCLIUserFile)
	_ = os.MkdirAll(filepath.Dir(globalQoderCLI), 0o700)
	_ = os.WriteFile(globalQoderCLI, []byte("global-qoder-orig"), 0o600)

	qoderAcc := storedQoderAccount{
		ID:                "qd_iso_1",
		Channel:           QoderChannelCN,
		Email:             "iso@qoder.cn",
		UserID:            "qd_uid_1",
		AccessTokenSealed: mustSeal(t, rt, "qoder-isolated-token"),
	}
	rt.repo.Lock()
	rt.repo.StateLocked().QoderAccounts = append(rt.repo.StateLocked().QoderAccounts, qoderAcc)
	_ = rt.saveStateLocked(ctx)
	rt.repo.Unlock()

	_, qdBoundInst, err := rt.UpsertInstance(ctx, ManagedInstanceInput{
		Platform:      PlatformQoder,
		Name:          "Qoder 绑定号",
		BindAccountID: qoderAcc.ID,
	})
	if err != nil {
		t.Fatalf("upsert qoder bound instance: %v", err)
	}
	if _, _, err = rt.StartInstance(ctx, qdBoundInst.ID); err == nil || !strings.Contains(err.Error(), "Local State") {
		t.Fatalf("expected Qoder cold-start without Local State blocked cleanly, got %v", err)
	}
	if rawGlobal, _ := os.ReadFile(globalQoderCLI); string(rawGlobal) != "global-qoder-orig" {
		t.Fatalf("global qoder CLI file was polluted: %s", string(rawGlobal))
	}

	_, qdUnboundInst, err := rt.UpsertInstance(ctx, ManagedInstanceInput{
		Platform: PlatformQoder,
		Name:     "Qoder 首次冷启动",
	})
	if err != nil {
		t.Fatalf("upsert qoder unbound instance: %v", err)
	}
	if _, _, err = rt.StartInstance(ctx, qdUnboundInst.ID); err != nil {
		t.Fatalf("expected Qoder unbound cold-start allowed, got %v", err)
	}
}

func TestMultiInstanceGuardsCodexAntigravityAndDirectoryOverlap(t *testing.T) {
	mock := newMockLauncher()
	rt, home := newIsolatedTestRuntime(t, mock)
	ctx := context.Background()

	fakeCodex := filepath.Join(home, "Codex.exe")
	_ = os.WriteFile(fakeCodex, []byte("fake"), 0o700)
	fakeAG := filepath.Join(home, "Antigravity.exe")
	_ = os.WriteFile(fakeAG, []byte("fake"), 0o700)
	_, _ = rt.UpdateSettings(ctx, SettingsPatchInput{
		CustomClientPaths: map[string]string{
			PlatformCodex:       fakeCodex,
			PlatformAntigravity: fakeAG,
		},
	})

	// 1. Codex DeviceRestricted / TokenRevoked 账号在启动多开实例前即拦截
	now := time.Now().Unix()
	jwt := makeFakeJWT(map[string]any{"email": "dev@openai.com", "exp": now + 3600})
	accRestricted := storedCodexAccount{
		ID:                 "cx_restricted",
		Email:              "dev@openai.com",
		AuthMode:           "oauth",
		DeviceRestricted:   true,
		AccessTokenSealed:  mustSeal(t, rt, jwt),
		RefreshTokenSealed: mustSeal(t, rt, "rt-dev"),
	}
	accHealthy := storedCodexAccount{
		ID:                 "cx_healthy",
		AccountID:          "acct_healthy",
		Email:              "healthy@openai.com",
		AuthMode:           "oauth",
		AccessTokenSealed:  mustSeal(t, rt, jwt),
		RefreshTokenSealed: mustSeal(t, rt, "rt-healthy"),
	}
	rt.repo.Lock()
	rt.repo.StateLocked().CodexAccounts = append(rt.repo.StateLocked().CodexAccounts, accRestricted, accHealthy)
	_ = rt.saveStateLocked(ctx)
	rt.repo.Unlock()

	_, instRestricted, _ := rt.UpsertInstance(ctx, ManagedInstanceInput{
		Platform:      PlatformCodex,
		Name:          "受限号实例",
		BindAccountID: accRestricted.ID,
	})
	if _, _, err := rt.StartInstance(ctx, instRestricted.ID); err == nil || !strings.Contains(err.Error(), "Device limit reached") {
		t.Fatalf("expected restricted Codex account blocked before start, got %v", err)
	}

	// 2. Codex OAuth 本机主客户端正在使用同一账号时，拦截多开启动防止 refresh_token_reused
	codexHostAuth, _ := json.Marshal(map[string]any{
		"tokens": map[string]any{
			"access_token":  jwt,
			"refresh_token": "rt-healthy",
			"account_id":    "acct_healthy",
		},
	})
	_ = os.MkdirAll(rt.codexHomeDir(), 0o700)
	_ = os.WriteFile(filepath.Join(rt.codexHomeDir(), "auth.json"), codexHostAuth, 0o600)
	mock.mu.Lock()
	mock.runningImages["codex.exe"] = true
	mock.mu.Unlock()

	_, instHealthy1, _ := rt.UpsertInstance(ctx, ManagedInstanceInput{
		Platform:      PlatformCodex,
		Name:          "健康号实例1",
		BindAccountID: accHealthy.ID,
	})
	if _, _, err := rt.StartInstance(ctx, instHealthy1.ID); err == nil || !strings.Contains(err.Error(), "refresh_token_reused") {
		t.Fatalf("expected Codex host-client conflict blocked, got %v", err)
	}

	// 关闭主客户端后允许启动实例1，但禁止再启动绑定同号的实例2
	mock.mu.Lock()
	delete(mock.runningImages, "codex.exe")
	mock.mu.Unlock()
	if _, _, err := rt.StartInstance(ctx, instHealthy1.ID); err != nil {
		t.Fatalf("expected healthy Codex instance 1 to start, got %v", err)
	}
	_, instHealthy2, _ := rt.UpsertInstance(ctx, ManagedInstanceInput{
		Platform:      PlatformCodex,
		Name:          "健康号实例2",
		BindAccountID: accHealthy.ID,
	})
	if _, _, err := rt.StartInstance(ctx, instHealthy2.ID); err == nil || !strings.Contains(err.Error(), "并发双开") {
		t.Fatalf("expected duplicate running Codex OAuth instance blocked, got %v", err)
	}

	// 3. Antigravity 禁用/受限账号拦截
	agForbidden := storedAntigravityAccount{
		ID:                 "ag_forbidden",
		Email:              "forbid@gmail.com",
		RefreshTokenSealed: mustSeal(t, rt, "ag-rt-1"),
		Quota:              &AntigravityQuota{IsForbidden: true},
	}
	rt.repo.Lock()
	rt.repo.StateLocked().AntigravityAccounts = append(rt.repo.StateLocked().AntigravityAccounts, agForbidden)
	_ = rt.saveStateLocked(ctx)
	rt.repo.Unlock()

	_, agInst, _ := rt.UpsertInstance(ctx, ManagedInstanceInput{
		Platform:      PlatformAntigravity,
		Name:          "受限 AG 实例",
		BindAccountID: agForbidden.ID,
	})
	if _, _, err := rt.StartInstance(ctx, agInst.ID); err == nil || !strings.Contains(err.Error(), "受限") {
		t.Fatalf("expected forbidden Antigravity account blocked, got %v", err)
	}

	// 4. 各平台宿主目录重叠校验
	if err := rt.validateManagedInstanceDir(PlatformCodex, filepath.Join(rt.codexHomeDir(), "sub")); err == nil {
		t.Fatal("expected overlapping Codex dir rejected")
	}
	if err := rt.validateManagedInstanceDir(PlatformCursor, rt.cursorDataRoot()); err == nil {
		t.Fatal("expected overlapping Cursor dir rejected")
	}
	if err := rt.validateManagedInstanceDir(PlatformKiro, filepath.Join(home, ".aws", "nested")); err == nil {
		t.Fatal("expected overlapping Kiro ~/.aws dir rejected")
	}
	if err := rt.validateManagedInstanceDir(PlatformWorkBuddy, filepath.Dir(rt.workBuddyAuthFilePath())); err == nil {
		t.Fatal("expected overlapping WorkBuddy auth dir rejected")
	}
}

func TestMultiInstanceHardening_ProxyFlagsLockCleanupCloneResetWriteback(t *testing.T) {
	mock := newMockLauncher()
	rt, home := newIsolatedTestRuntime(t, mock)
	ctx := context.Background()

	makeExe := func(name string) string {
		p := filepath.Join(home, "bin", name)
		_ = os.MkdirAll(filepath.Dir(p), 0o700)
		_ = os.WriteFile(p, []byte("fake"), 0o700)
		return p
	}
	_, _ = rt.UpdateSettings(ctx, SettingsPatchInput{
		CustomClientPaths: map[string]string{
			PlatformCursor: makeExe("Cursor.exe"),
			PlatformCodex:  makeExe("Codex.exe"),
			PlatformQoder:  makeExe("Qoder.exe"),
		},
	})

	// 1. 带密码 SOCKS5 代理 + WebRTC/DNS 防泄露 + 隔离扩展目录 + 陈旧 Chromium Lock 清理
	_, proxyProf, err := rt.UpsertProxyProfile(ctx, ProxyProfileInput{
		Name:     "SOCKS5 隔离节点",
		Scheme:   "socks5h",
		Host:     "127.0.0.1",
		Port:     19999,
		Username: "secret_u",
		Password: "secret_p",
	})
	if err != nil {
		t.Fatalf("UpsertProxyProfile: %v", err)
	}
	_, curInst, err := rt.UpsertInstance(ctx, ManagedInstanceInput{
		Platform:       PlatformCursor,
		Name:           "Cursor 防泄露实例",
		ExtensionsMode: ExtensionsModeIsolated,
		Proxy: &ProxyBindingConfig{
			Mode:           ProxyModeProfile,
			ProfileID:      proxyProf.ID,
			StrictDNSGuard: true,
		},
	})
	if err != nil {
		t.Fatalf("UpsertInstance cursor: %v", err)
	}
	// 预先制造残留 SingletonLock 检验启动前自动清理
	staleLock := filepath.Join(curInst.ProfileDir, "SingletonLock")
	_ = os.MkdirAll(curInst.ProfileDir, 0o700)
	_ = os.WriteFile(staleLock, []byte("stale"), 0o600)

	_, startedCur, err := rt.StartInstance(ctx, curInst.ID)
	if err != nil {
		t.Fatalf("StartInstance cursor with proxy: %v", err)
	}
	if fileExistsRegular(staleLock) {
		t.Fatalf("expected stale SingletonLock cleaned before launch")
	}
	argsJoined := strings.Join(mock.launchDetachedArgs[len(mock.launchDetachedArgs)-1], " ")
	if !strings.Contains(argsJoined, "--proxy-server=http://127.0.0.1:") {
		t.Fatalf("expected loopback proxy bridge in CLI args, got: %s", argsJoined)
	}
	if strings.Contains(argsJoined, "secret_u") || strings.Contains(argsJoined, "secret_p") {
		t.Fatalf("CLI args leaked proxy credentials: %s", argsJoined)
	}
	if !strings.Contains(argsJoined, "--force-webrtc-ip-handling-policy=disable_non_proxied_udp") ||
		!strings.Contains(argsJoined, "--host-resolver-rules=MAP * ~NOTFOUND , EXCLUDE 127.0.0.1 , EXCLUDE localhost") ||
		!strings.Contains(argsJoined, "--extensions-dir="+filepath.Join(curInst.ProfileDir, "extensions")) {
		t.Fatalf("missing expected anti-leak / isolated extensions CLI flags: %s", argsJoined)
	}

	// 聚焦已运行实例窗口
	focused, err := rt.FocusInstanceWindow(startedCur.ID)
	if err != nil || !focused || len(mock.focusedPIDs) == 0 {
		t.Fatalf("FocusInstanceWindow failed: focused=%v err=%v pids=%v", focused, err, mock.focusedPIDs)
	}

	// 2. CloneInstance 生成独立目录与全新指纹（绝不复用原指纹）
	_, cloned, err := rt.CloneInstance(ctx, startedCur.ID, "Cursor 克隆副本")
	if err != nil {
		t.Fatalf("CloneInstance: %v", err)
	}
	origFP := ""
	if startedCur.InlineFingerprint != nil {
		origFP = startedCur.InlineFingerprint.MachineID
	}
	clonedFP := ""
	if cloned.InlineFingerprint != nil {
		clonedFP = cloned.InlineFingerprint.MachineID
	}
	if cloned.ProfileDir == startedCur.ProfileDir || clonedFP == "" || clonedFP == origFP {
		t.Fatalf("cloned instance must have distinct dir and fresh sticky fingerprint: orig=%q cloned=%q", origFP, clonedFP)
	}

	// 停止后执行 ResetInstanceProfile（保留 settings.json 编辑器偏好，清理缓存/锁文件）
	if _, err = rt.StopInstance(ctx, startedCur.ID, false); err != nil {
		t.Fatalf("StopInstance: %v", err)
	}
	_ = os.WriteFile(filepath.Join(startedCur.ProfileDir, "cache_junk.tmp"), []byte("junk"), 0o600)
	if _, err = rt.ResetInstanceProfile(ctx, startedCur.ID, true); err != nil {
		t.Fatalf("ResetInstanceProfile: %v", err)
	}
	if fileExistsRegular(filepath.Join(startedCur.ProfileDir, "cache_junk.tmp")) {
		t.Fatalf("expected cache_junk.tmp removed by ResetInstanceProfile")
	}
	if !fileExistsRegular(filepath.Join(startedCur.ProfileDir, "User", "settings.json")) {
		t.Fatalf("expected User/settings.json preserved when preserveEditorPrefs=true")
	}

	// 3. Codex StopInstance 权威凭据回采：实例内 auth.json 轮换新 token 后，停机写回 Store 避免 refresh_token_reused
	oldExp := time.Now().Unix() + 1200
	newExp := time.Now().Unix() + 7200
	oldJWT := makeFakeJWT(map[string]any{"email": "wb@openai.com", "exp": oldExp})
	newJWT := makeFakeJWT(map[string]any{"email": "wb@openai.com", "exp": newExp})
	cxAcc := storedCodexAccount{
		ID:                 "cx_wb_1",
		AccountID:          "acct_wb_1",
		Email:              "wb@openai.com",
		AuthMode:           "oauth",
		AccessTokenSealed:  mustSeal(t, rt, oldJWT),
		RefreshTokenSealed: mustSeal(t, rt, "rt-old-1"),
	}
	rt.repo.Lock()
	rt.repo.StateLocked().CodexAccounts = append(rt.repo.StateLocked().CodexAccounts, cxAcc)
	_ = rt.saveStateLocked(ctx)
	rt.repo.Unlock()

	_, cxInst, _ := rt.UpsertInstance(ctx, ManagedInstanceInput{
		Platform:      PlatformCodex,
		Name:          "Codex 回采实例",
		BindAccountID: cxAcc.ID,
	})
	if _, _, err = rt.StartInstance(ctx, cxInst.ID); err != nil {
		t.Fatalf("StartInstance codex: %v", err)
	}
	// 模拟运行期间 Codex 轮换了实例目录内的 auth.json
	rotatedAuth, _ := json.Marshal(map[string]any{
		"tokens": map[string]any{
			"access_token":  newJWT,
			"refresh_token": "rt-rotated-2",
			"account_id":    "acct_wb_1",
		},
	})
	_ = os.WriteFile(filepath.Join(cxInst.ProfileDir, "auth.json"), rotatedAuth, 0o600)
	if _, err = rt.StopInstance(ctx, cxInst.ID, false); err != nil {
		t.Fatalf("StopInstance codex: %v", err)
	}
	updatedAcc, ok := rt.findCodexAccount(cxAcc.ID)
	if !ok || rt.openSecret(updatedAcc.RefreshTokenSealed) != "rt-rotated-2" {
		t.Fatalf("expected rotated refresh_token written back to store on StopInstance, got %q", rt.openSecret(updatedAcc.RefreshTokenSealed))
	}

	// 4. Qoder 一键初始化（BootstrapQoderInstance）允许在无 Local State 时启动完成初始化
	_, qdInst, _ := rt.UpsertInstance(ctx, ManagedInstanceInput{
		Platform: PlatformQoder,
		Name:     "Qoder 引导实例",
	})
	if _, startedQD, err := rt.BootstrapQoderInstance(ctx, qdInst.ID); err != nil || !startedQD.Running {
		t.Fatalf("BootstrapQoderInstance failed: err=%v inst=%+v", err, startedQD)
	}
}

func mustSeal(t *testing.T, rt *Runtime, plain string) string {
	t.Helper()
	sealed, err := rt.sealSecret(plain)
	if err != nil {
		t.Fatalf("seal secret: %v", err)
	}
	return sealed
}

func readSQLiteItemValue(t *testing.T, dbPath, key string) string {
	t.Helper()
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open sqlite %s: %v", dbPath, err)
	}
	defer db.Close()
	var val string
	if err := db.QueryRow(`SELECT value FROM ItemTable WHERE key = ?`, key).Scan(&val); err != nil {
		t.Fatalf("query key %s from %s: %v", key, dbPath, err)
	}
	return val
}
