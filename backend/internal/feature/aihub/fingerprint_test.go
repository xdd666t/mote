package aihub

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFingerprintVault_GenerateApplyCaptureAndCollision(t *testing.T) {
	mock := newMockLauncher()
	rt, home := newIsolatedTestRuntime(t, mock)
	ctx := context.Background()

	// 1. 生成标准格式设备指纹
	snap, fp, err := rt.GenerateFingerprintProfile(ctx, "隔离指纹 A", PlatformCursor)
	if err != nil {
		t.Fatalf("GenerateFingerprintProfile: %v", err)
	}
	if len(fp.MachineID) != 64 || len(fp.MacMachineID) != 64 {
		t.Fatalf("expected 64-hex machineId/macMachineId, got len=%d/%d", len(fp.MachineID), len(fp.MacMachineID))
	}
	if !strings.HasPrefix(fp.SqmID, "{") || !strings.HasSuffix(fp.SqmID, "}") {
		t.Fatalf("expected braced sqmId, got %q", fp.SqmID)
	}
	if len(fp.DevDeviceID) != 36 || len(fp.ServiceMachineID) != 36 {
		t.Fatalf("expected UUIDv4 devDeviceId/serviceMachineId, got %q / %q", fp.DevDeviceID, fp.ServiceMachineID)
	}
	if len(snap.FingerprintProfiles) != 1 {
		t.Fatalf("expected 1 fingerprint profile in snapshot, got %d", len(snap.FingerprintProfiles))
	}

	// 2. 非破坏性写入 VS Code 系目录（保留已有 storage.json/settings.json 键 + 同步 state.vscdb + machineid）
	profileDir := filepath.Join(home, "fp_test_profile")
	globalDir := filepath.Join(profileDir, "User", "globalStorage")
	_ = os.MkdirAll(globalDir, 0o700)
	_ = os.WriteFile(filepath.Join(globalDir, "storage.json"), []byte(`{"userCustomKey":"keep-me","telemetry.machineId":"old"}`), 0o600)
	_ = os.WriteFile(filepath.Join(profileDir, "User", "settings.json"), []byte(`{"editor.fontSize":15}`), 0o600)
	dbPath := filepath.Join(globalDir, "state.vscdb")
	_ = rt.injectCursorStateDB(dbPath, storedCursorAccount{
		Email:             "fp@cursor.dev",
		AccessTokenSealed: mustSeal(t, rt, "tok"),
	})

	if err = applyVSCodeFingerprint(profileDir, fp, true); err != nil {
		t.Fatalf("applyVSCodeFingerprint: %v", err)
	}
	rawStorage, _ := os.ReadFile(filepath.Join(globalDir, "storage.json"))
	var stDoc map[string]any
	_ = json.Unmarshal(rawStorage, &stDoc)
	if stDoc["userCustomKey"] != "keep-me" {
		t.Fatalf("existing storage.json key was clobbered: %s", string(rawStorage))
	}
	if stDoc["telemetry.machineId"] != fp.MachineID || stDoc["telemetry.devDeviceId"] != fp.DevDeviceID || stDoc["storage.serviceMachineId"] != fp.ServiceMachineID {
		t.Fatalf("fingerprint keys not applied to storage.json: %v", stDoc)
	}
	rawMid, _ := os.ReadFile(filepath.Join(profileDir, "machineid"))
	if string(rawMid) != fp.DevDeviceID {
		t.Fatalf("machineid file mismatch: got %q want %q", string(rawMid), fp.DevDeviceID)
	}
	if gotSvc := readSQLiteItemValue(t, dbPath, "storage.serviceMachineId"); gotSvc != fp.ServiceMachineID {
		t.Fatalf("state.vscdb serviceMachineId mismatch: got %q want %q", gotSvc, fp.ServiceMachineID)
	}
	rawSet, _ := os.ReadFile(filepath.Join(profileDir, "User", "settings.json"))
	if !strings.Contains(string(rawSet), `"editor.fontSize": 15`) || !strings.Contains(string(rawSet), `"telemetry.telemetryLevel": "off"`) {
		t.Fatalf("settings.json merge failed: %s", string(rawSet))
	}

	// 3. 仅读采集宿主现有指纹（写入伪造宿主 Cursor storage.json）
	hostCursorStorage := filepath.Join(rt.cursorDataRoot(), "User", "globalStorage", "storage.json")
	_ = os.MkdirAll(filepath.Dir(hostCursorStorage), 0o700)
	origHostStorage := `{"telemetry.machineId":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","telemetry.devDeviceId":"11111111-2222-4333-8444-555555555555"}`
	_ = os.WriteFile(hostCursorStorage, []byte(origHostStorage), 0o600)

	_, captured, err := rt.CaptureHostFingerprint(ctx, PlatformCursor, "采集的宿主指纹")
	if err != nil {
		t.Fatalf("CaptureHostFingerprint: %v", err)
	}
	if captured.MachineID != strings.Repeat("a", 64) || captured.DevDeviceID != "11111111-2222-4333-8444-555555555555" {
		t.Fatalf("captured fingerprint mismatch: %+v", captured)
	}
	if afterHost, _ := os.ReadFile(hostCursorStorage); string(afterHost) != origHostStorage {
		t.Fatalf("CaptureHostFingerprint must be read-only")
	}

	// 4. 跨实例同指纹碰撞告警验证
	_, inst1, _ := rt.UpsertInstance(ctx, ManagedInstanceInput{
		Platform:        PlatformCursor,
		Name:            "实例1",
		FingerprintMode: FingerprintModeBoundProfile,
		FingerprintID:   fp.ID,
	})
	_, inst2, _ := rt.UpsertInstance(ctx, ManagedInstanceInput{
		Platform:        PlatformCursor,
		Name:            "实例2",
		FingerprintMode: FingerprintModeBoundProfile,
		FingerprintID:   fp.ID,
	})
	_ = inst1
	annotated := rt.annotateInstanceForView(inst2)
	if !strings.Contains(strings.Join(annotated.IsolationWarnings, ";"), "共享同一设备指纹") {
		t.Fatalf("expected fingerprint collision warning, got %v", annotated.IsolationWarnings)
	}

	// 5. Codex .env 保留用户自定义项 + 正确增删代理键
	codexDir := filepath.Join(home, "codex_env_test")
	_ = os.MkdirAll(codexDir, 0o700)
	_ = os.WriteFile(filepath.Join(codexDir, ".env"), []byte("MY_CUSTOM_KEY=keep_val\nHTTP_PROXY=http://old:1\n"), 0o600)
	if err = applyCodexInstanceEnvFile(codexDir, "http://127.0.0.1:43210", "localhost,127.0.0.1", ProxyModeCustom); err != nil {
		t.Fatalf("applyCodexInstanceEnvFile custom: %v", err)
	}
	envRaw, _ := os.ReadFile(filepath.Join(codexDir, ".env"))
	if !strings.Contains(string(envRaw), "MY_CUSTOM_KEY=keep_val") || !strings.Contains(string(envRaw), "HTTPS_PROXY=http://127.0.0.1:43210") || strings.Contains(string(envRaw), "http://old:1") {
		t.Fatalf("unexpected codex .env content: %s", string(envRaw))
	}
	if err = applyCodexInstanceEnvFile(codexDir, "", "", ProxyModeDirect); err != nil {
		t.Fatalf("applyCodexInstanceEnvFile direct: %v", err)
	}
	envAfterDirect, _ := os.ReadFile(filepath.Join(codexDir, ".env"))
	if strings.Contains(string(envAfterDirect), "HTTP_PROXY") || !strings.Contains(string(envAfterDirect), "MY_CUSTOM_KEY=keep_val") {
		t.Fatalf("direct mode should strip proxy lines and keep custom keys: %s", string(envAfterDirect))
	}

	// 6. Qoder CLI machine_id 固定 + 白名单编辑偏好同步（不复制敏感凭据与 proxy/token 键）
	qoderCLIDir := filepath.Join(home, "qoder_cli_fp")
	if err = applyQoderCLIMachineID(qoderCLIDir, fp); err != nil {
		t.Fatalf("applyQoderCLIMachineID: %v", err)
	}
	if rawQMid, _ := os.ReadFile(filepath.Join(qoderCLIDir, qoderCLIMachineFile)); string(rawQMid) != fp.CLIMachineID {
		t.Fatalf("qoder CLI machine_id mismatch: got %q want %q", string(rawQMid), fp.CLIMachineID)
	}

	hostUserDir := filepath.Join(rt.cursorDataRoot(), "User")
	_ = os.MkdirAll(filepath.Join(hostUserDir, "globalStorage"), 0o700)
	_ = os.WriteFile(filepath.Join(hostUserDir, "keybindings.json"), []byte(`[{"key":"ctrl+k"}]`), 0o600)
	_ = os.WriteFile(filepath.Join(hostUserDir, "settings.json"), []byte(`{"editor.tabSize":2,"http.proxy":"http://leak:1","secretToken":"leak"}`), 0o600)
	_ = os.WriteFile(filepath.Join(hostUserDir, "globalStorage", "state.vscdb"), []byte("host-secret-db"), 0o600)

	syncDst := filepath.Join(home, "sync_dst_profile")
	rt.isolatedHost = false
	rt.syncSafeUserEditorAssets(PlatformCursor, syncDst)
	rt.isolatedHost = true

	if !fileExistsRegular(filepath.Join(syncDst, "User", "keybindings.json")) {
		t.Fatalf("expected whitelisted keybindings.json synced")
	}
	dstSetRaw, _ := os.ReadFile(filepath.Join(syncDst, "User", "settings.json"))
	if !strings.Contains(string(dstSetRaw), `"editor.tabSize": 2`) || strings.Contains(string(dstSetRaw), "leak") {
		t.Fatalf("synced settings.json must keep editor prefs and strip proxy/secret keys: %s", string(dstSetRaw))
	}
	if fileExistsRegular(filepath.Join(syncDst, "User", "globalStorage", "state.vscdb")) {
		t.Fatalf("syncSafeUserEditorAssets MUST NEVER copy state.vscdb")
	}
}
