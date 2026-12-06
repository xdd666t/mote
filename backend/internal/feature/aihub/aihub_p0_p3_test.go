package aihub

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/logging"
	"mote/backend/internal/core/persistence"
	"mote/backend/internal/core/process"
)

type mockClientLauncher struct {
	mu                 sync.Mutex
	storeApp           process.StoreAppInfo
	hasStoreApp        bool
	runningImages      map[string]bool
	runningPIDs        map[uint32]bool
	stopTreeCalls      [][]string
	stopPathSubCalls   [][]string
	stopPIDCalls       [][]uint32
	launchStoreCalls   []string
	launchDetachedExes     []string
	launchDetachedArgs     [][]string
	launchDetachedEnvs     [][]string
	launchDetachedRemEnvs  [][]string
	launchTerminalCmds     []string
	launchTerminalEnvs     [][]string
	launchTerminalRemEnvs  [][]string
	focusedPIDs            []uint32
	nextPID                int
}

func newMockLauncher() *mockClientLauncher {
	return &mockClientLauncher{
		runningImages: map[string]bool{},
		runningPIDs:   map[uint32]bool{},
		nextPID:       4200,
	}
}

func (m *mockClientLauncher) DetectCodexStoreApp() (process.StoreAppInfo, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.storeApp, m.hasStoreApp
}

func (m *mockClientLauncher) IsAnyImageRunning(names []string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, n := range names {
		if m.runningImages[strings.ToLower(n)] {
			return true
		}
	}
	return false
}

func (m *mockClientLauncher) IsPIDRunning(pid uint32) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.runningPIDs[pid]
}

func (m *mockClientLauncher) FindPIDsByImageNames([]string) []uint32 {
	return nil
}

func (m *mockClientLauncher) FindPIDsByImageAndCmdline([]string, string) []uint32 {
	return nil
}

func (m *mockClientLauncher) FocusWindowByPID(pid uint32) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.focusedPIDs = append(m.focusedPIDs, pid)
	return m.runningPIDs[pid]
}

func (m *mockClientLauncher) StopProcessTree(_ context.Context, names []string, pathSubs []string, _ time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopTreeCalls = append(m.stopTreeCalls, append([]string(nil), names...))
	m.stopPathSubCalls = append(m.stopPathSubCalls, append([]string(nil), pathSubs...))
	for _, n := range names {
		delete(m.runningImages, strings.ToLower(n))
	}
	return nil
}

func (m *mockClientLauncher) StopPIDs(_ context.Context, pids []uint32, _ bool, _ time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopPIDCalls = append(m.stopPIDCalls, append([]uint32(nil), pids...))
	for _, p := range pids {
		delete(m.runningPIDs, p)
	}
	return nil
}

func (m *mockClientLauncher) LaunchStoreApp(_ context.Context, aumid string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.launchStoreCalls = append(m.launchStoreCalls, aumid)
	m.runningImages["codex.exe"] = true
	return nil
}

func (m *mockClientLauncher) LaunchDetachedWithEnv(exe string, args []string, extraEnv []string, workDir string) (int, error) {
	return m.LaunchDetachedWithOptions(process.LaunchDetachedOptions{
		Executable: exe,
		Args:       args,
		ExtraEnv:   extraEnv,
		WorkDir:    workDir,
	})
}

func (m *mockClientLauncher) LaunchDetachedWithOptions(opts process.LaunchDetachedOptions) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.launchDetachedExes = append(m.launchDetachedExes, opts.Executable)
	m.launchDetachedArgs = append(m.launchDetachedArgs, append([]string(nil), opts.Args...))
	m.launchDetachedEnvs = append(m.launchDetachedEnvs, append([]string(nil), opts.ExtraEnv...))
	m.launchDetachedRemEnvs = append(m.launchDetachedRemEnvs, append([]string(nil), opts.RemoveEnvKeys...))
	m.nextPID++
	pid := m.nextPID
	m.runningPIDs[uint32(pid)] = true
	return pid, nil
}

func (m *mockClientLauncher) WaitForNewProcess(_ context.Context, _ []string, _ map[uint32]struct{}, _ time.Duration) (uint32, bool) {
	return 4201, true
}

func (m *mockClientLauncher) LaunchInTerminal(workDir string, cmd string, extraEnv []string) error {
	return m.LaunchInTerminalWithRemoveEnv(workDir, cmd, extraEnv, nil)
}

func (m *mockClientLauncher) LaunchInTerminalWithRemoveEnv(_ string, cmd string, extraEnv []string, removeEnv []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.launchTerminalCmds = append(m.launchTerminalCmds, cmd)
	m.launchTerminalEnvs = append(m.launchTerminalEnvs, append([]string(nil), extraEnv...))
	m.launchTerminalRemEnvs = append(m.launchTerminalRemEnvs, append([]string(nil), removeEnv...))
	return nil
}

func newIsolatedTestRuntime(t *testing.T, mock *mockClientLauncher) (*Runtime, string) {
	t.Helper()
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	dataDir := filepath.Join(tmp, "data")
	_ = os.MkdirAll(home, 0o700)
	_ = os.MkdirAll(dataDir, 0o700)
	paths := foundation.AppPaths{
		DataDir: dataDir,
		TempDir: filepath.Join(tmp, "temp"),
		DBPath:  filepath.Join(dataDir, "mote.db"),
	}
	store, err := persistence.OpenStore(paths.DBPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	vault, err := persistence.OpenSecretVault(dataDir)
	if err != nil {
		t.Fatalf("open vault: %v", err)
	}
	rt := NewRuntimeWithHome(paths, home, store, vault, logging.NewLogger(100), nil)
	t.Cleanup(func() { rt.Shutdown(context.Background()) })
	if mock != nil {
		rt.procLauncher = mock
	}
	zero := 0
	_, _ = rt.UpdateSettings(context.Background(), SettingsPatchInput{
		AutoRefreshMinutes:   &zero,
		ActiveRefreshMinutes: &zero,
	})
	return rt, home
}

func TestCodexSwitchStopsTreeAndLaunchesStoreAUMID(t *testing.T) {
	mock := newMockLauncher()
	mock.hasStoreApp = true
	mock.storeApp = process.StoreAppInfo{
		AppUserModelID:  "OpenAI.Codex_2p2nqsd0c76g0!App",
		PackageName:     "OpenAI.Codex",
		Version:         "26.1123.13983.0",
		InstallLocation: `C:\Program Files\WindowsApps\OpenAI.Codex_26.1123.13983.0_x64__2p2nqsd0c76g0`,
		MainExePath:     `C:\Program Files\WindowsApps\OpenAI.Codex_26.1123.13983.0_x64__2p2nqsd0c76g0\app\Codex.exe`,
	}
	mock.runningImages["codex.exe"] = true

	rt, _ := newIsolatedTestRuntime(t, mock)
	ctx := context.Background()

	snap, err := rt.UpsertCodexAPIKey(ctx, CodexAPIKeyInput{
		Name:   "StoreKey",
		APIKey: "sk-test-msix-1234567890",
	})
	if err != nil || len(snap.CodexAccounts) != 1 {
		t.Fatalf("upsert codex key: %v", err)
	}
	accID := snap.CodexAccounts[0].ID

	// 1. 快照必须正确识别 MSIX Store 安装态
	var codexClient *PlatformClientStatus
	for i := range snap.Clients {
		if snap.Clients[i].Platform == PlatformCodex {
			codexClient = &snap.Clients[i]
		}
	}
	if codexClient == nil || !codexClient.ClientExeExists || codexClient.InstallKind != "msix" || codexClient.StoreAppID != "OpenAI.Codex_2p2nqsd0c76g0!App" {
		t.Fatalf("expected msix codex client status, got: %+v", codexClient)
	}

	// 2. 切号并重启：必须先整树停掉 Codex.exe + \windowsapps\openai.codex，再通过 Store AUMID 启动，绝不裸跑 WindowsApps exe
	restart := true
	res, err := rt.SwitchAccountWithOptions(ctx, SwitchAccountOptions{
		Platform:      PlatformCodex,
		AccountID:     accID,
		RestartClient: &restart,
	})
	if err != nil {
		t.Fatalf("switch codex failed: %v", err)
	}
	if !res.Restarted || res.RestartWarn != "" {
		t.Fatalf("expected clean store restart, got restarted=%v warn=%q", res.Restarted, res.RestartWarn)
	}
	if len(mock.stopTreeCalls) != 1 || len(mock.stopPathSubCalls) != 1 {
		t.Fatalf("expected 1 stop tree call, got %d", len(mock.stopTreeCalls))
	}
	joinedPaths := strings.Join(mock.stopPathSubCalls[0], ",")
	if !strings.Contains(joinedPaths, `\windowsapps\openai.codex`) {
		t.Fatalf("expected windowsapps path filter on codex stop, got %q", joinedPaths)
	}
	if len(mock.launchStoreCalls) != 1 || mock.launchStoreCalls[0] != "OpenAI.Codex_2p2nqsd0c76g0!App" {
		t.Fatalf("expected Store AUMID launch, got %v", mock.launchStoreCalls)
	}
	if len(mock.launchDetachedExes) != 0 {
		t.Fatalf("must NOT raw-launch WindowsApps exe, got %v", mock.launchDetachedExes)
	}
}

func TestWorkBuddy512TopLevelFieldSync(t *testing.T) {
	existing := map[string]any{
		"accessToken":  "old-access",
		"refreshToken": "old-refresh",
		"domain":       "old.tencent.com",
		"uid":          "old-uid",
		"workspaceId":  "ws-keep-me",
	}
	acc := storedWorkBuddyAccount{
		ID:        "wb_1",
		UID:       "new-uid-999",
		Nickname:  "Tester",
		Domain:    "copilot.tencent.com",
		TokenType: "Bearer",
		ExpiresAt: time.Now().Add(2 * time.Hour).UnixMilli(),
	}
	session := buildWBClientSession(acc, "new-access-tok", "new-refresh-tok", nil, nil, existing)
	if session["accessToken"] != "new-access-tok" {
		t.Fatalf("expected root accessToken synced for WB 5.12+, got %v", session["accessToken"])
	}
	if session["refreshToken"] != "new-refresh-tok" {
		t.Fatalf("expected root refreshToken synced, got %v", session["refreshToken"])
	}
	if session["uid"] != "new-uid-999" {
		t.Fatalf("expected root uid synced, got %v", session["uid"])
	}
	if session["workspaceId"] != "ws-keep-me" {
		t.Fatalf("expected unrelated top-level fields preserved, got %v", session["workspaceId"])
	}
	if _, injected := session["access_token"]; injected {
		t.Fatalf("must not introduce nonexistent top-level snake_case keys")
	}
}

func TestAntigravitySpuriousSubscriptionErrorFiltered(t *testing.T) {
	q := &AntigravityQuota{
		Models: []AntigravityModelQuota{{Name: "gemini-2.5-pro", DisplayName: "Gemini 2.5 Pro", Percentage: 80}},
	}
	if !isSpuriousAGSubscriptionError(&agGoogleAPIError{Code: 403, Reason: "SUBSCRIPTION_REQUIRED", Message: "valid license required"}, q) {
		t.Fatalf("expected spurious SUBSCRIPTION_REQUIRED to be filtered when valid models exist")
	}
	if isSpuriousAGSubscriptionError(&agGoogleAPIError{Code: 403, Reason: "VALIDATION_REQUIRED", Message: "verify account"}, q) {
		t.Fatalf("real VALIDATION_REQUIRED must not be filtered")
	}
}

func TestAutoSwitchThresholdCooldownAndNotification(t *testing.T) {
	mock := newMockLauncher()
	rt, _ := newIsolatedTestRuntime(t, mock)
	ctx := context.Background()

	var notifMu sync.Mutex
	var notifs []DesktopNotification
	doneCh := make(chan struct{}, 2)
	rt.SetNotificationHandler(func(n DesktopNotification) {
		notifMu.Lock()
		notifs = append(notifs, n)
		notifMu.Unlock()
		doneCh <- struct{}{}
	})

	lowSealed, _ := rt.sealSecret("tok-low")
	highSealed, _ := rt.sealSecret("tok-high")
	now := time.Now().UnixMilli()
	rt.mu.Lock()
	rt.state.CodexAccounts = []storedCodexAccount{
		{
			ID: "cx_low", Email: "low@example.com", AuthMode: "oauth", AccessTokenSealed: lowSealed,
			Quota: &CodexQuota{HourlyPresent: true, HourlyPercentage: 8, WeeklyPresent: true, WeeklyPercentage: 60, UpdatedAt: now},
		},
		{
			ID: "cx_high", Email: "high@example.com", AuthMode: "oauth", AccessTokenSealed: highSealed,
			Quota: &CodexQuota{HourlyPresent: true, HourlyPercentage: 95, WeeklyPresent: true, WeeklyPercentage: 90, UpdatedAt: now},
		},
	}
	rt.state.ActiveAccountIDs[PlatformCodex] = "cx_low"
	rt.state.Settings.AutoGuard.Codex = CodexAutoSwitchConfig{
		AlertEnabled:        true,
		AutoSwitchEnabled:   true,
		PrimaryThreshold:    15,
		SecondaryThreshold:  10,
		ScopeMode:           "all",
		RestartOnAutoSwitch: false,
	}
	_ = rt.saveStateLocked(ctx)
	rt.mu.Unlock()
	rt.invalidateReconcileCache()

	rt.evaluateAutoGuard(ctx, PlatformCodex)

	snap := rt.Snapshot()
	if snap.ActiveAccountIDs[PlatformCodex] != "cx_high" {
		t.Fatalf("expected auto-switch to cx_high, got %q", snap.ActiveAccountIDs[PlatformCodex])
	}
	hist := rt.ListSwitchHistory(PlatformCodex)
	if len(hist) == 0 || hist[0].Trigger != "auto" || !strings.Contains(hist[0].AutoReason, "5h") {
		t.Fatalf("expected auto trigger history entry, got %+v", hist)
	}
	select {
	case <-doneCh:
	case <-time.After(2 * time.Second):
		t.Fatalf("expected desktop notification on auto-switch")
	}
}

func TestManagedInstancesLifecycleAndSharedAssets(t *testing.T) {
	mock := newMockLauncher()
	rt, home := newIsolatedTestRuntime(t, mock)
	ctx := context.Background()

	// 准备伪造的 Codex 可执行文件与默认 ~/.codex/skills + AGENTS.md
	fakeExe := filepath.Join(home, "Codex.exe")
	_ = os.WriteFile(fakeExe, []byte("fake"), 0o600)
	_ = os.MkdirAll(filepath.Join(home, ".codex", "skills", "demo"), 0o700)
	_ = os.WriteFile(filepath.Join(home, ".codex", "skills", "demo", "SKILL.md"), []byte("# demo"), 0o600)
	_ = os.WriteFile(filepath.Join(home, ".codex", "AGENTS.md"), []byte("# rules"), 0o600)
	_, _ = rt.UpdateSettings(ctx, SettingsPatchInput{
		CustomClientPaths: map[string]string{PlatformCodex: fakeExe},
	})

	snap, err := rt.UpsertCodexAPIKey(ctx, CodexAPIKeyInput{Name: "InstKey", APIKey: "sk-inst-123456"})
	if err != nil {
		t.Fatalf("upsert key: %v", err)
	}
	accID := snap.CodexAccounts[0].ID

	_, inst, err := rt.UpsertInstance(ctx, ManagedInstanceInput{
		Platform:      PlatformCodex,
		Name:          "Work Instance",
		BindAccountID: accID,
		LaunchMode:    "app",
	})
	if err != nil {
		t.Fatalf("upsert instance: %v", err)
	}

	_, started, err := rt.StartInstance(ctx, inst.ID)
	if err != nil {
		t.Fatalf("start instance: %v", err)
	}
	if !started.Running || started.LastPID == 0 {
		t.Fatalf("expected running instance with PID, got %+v", started)
	}
	if !fileExistsRegular(filepath.Join(inst.ProfileDir, "auth.json")) {
		t.Fatalf("expected projected auth.json in instance profile dir")
	}
	if !fileExistsRegular(filepath.Join(inst.ProfileDir, "AGENTS.md")) || !fileExistsRegular(filepath.Join(inst.ProfileDir, "skills", "demo", "SKILL.md")) {
		t.Fatalf("expected shared skills and AGENTS.md synced to instance dir")
	}
	if len(mock.launchDetachedEnvs) != 1 || !strings.Contains(strings.Join(mock.launchDetachedEnvs[0], ";"), "CODEX_HOME="+inst.ProfileDir) {
		t.Fatalf("expected CODEX_HOME env on launch, got %v", mock.launchDetachedEnvs)
	}

	if _, err = rt.StopInstance(ctx, inst.ID, false); err != nil {
		t.Fatalf("stop instance: %v", err)
	}
	if _, err = rt.DeleteInstance(ctx, inst.ID); err != nil {
		t.Fatalf("delete instance: %v", err)
	}
	if _, statErr := os.Stat(inst.ProfileDir); !os.IsNotExist(statErr) {
		t.Fatalf("expected managed instance dir removed on delete")
	}
}

func TestWakeupTaskLifecycleAndManualRun(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"plan_type": "plus",
			"rate_limit": map[string]any{
				"primary_window":   map[string]any{"used_percent": 10.0, "limit_window_seconds": 18000},
				"secondary_window": map[string]any{"used_percent": 20.0, "limit_window_seconds": 604800},
			},
		})
	}))
	defer srv.Close()

	rt, _ := newIsolatedTestRuntime(t, newMockLauncher())
	rt.codexUsageURL = srv.URL
	rt.codexCheckURL = ""
	ctx := context.Background()

	tokSealed, _ := rt.sealSecret("eyJhbGciOiJub25lIn0.eyJleHAiOjQxMDI0NDQ4MDB9.")
	rt.mu.Lock()
	rt.state.CodexAccounts = []storedCodexAccount{
		{ID: "cx_wake", Email: "wake@example.com", AuthMode: "oauth", AccessTokenSealed: tokSealed},
	}
	_ = rt.saveStateLocked(ctx)
	rt.mu.Unlock()

	_, task, err := rt.UpsertWakeupTask(ctx, WakeupTaskInput{
		Platform:   PlatformCodex,
		Name:       "早间唤醒",
		Enabled:    true,
		Mode:       "schedule",
		Times:      []string{"08:00"},
		AccountIDs: []string{"cx_wake"},
	})
	if err != nil {
		t.Fatalf("upsert wakeup task: %v", err)
	}
	_, entry, err := rt.RunWakeupTaskNow(ctx, task.ID)
	if err != nil {
		t.Fatalf("run wakeup task: %v", err)
	}
	if entry.Succeeded != 1 || entry.Failed != 0 {
		t.Fatalf("expected 1 succeeded wakeup, got %+v", entry)
	}
	if len(rt.ListWakeupHistory(PlatformCodex)) != 1 {
		t.Fatalf("expected 1 wakeup history item")
	}
	if _, err = rt.DeleteWakeupTask(ctx, task.ID); err != nil {
		t.Fatalf("delete wakeup task: %v", err)
	}
}
