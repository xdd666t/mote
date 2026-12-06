package aihub

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/logging"
	"mote/backend/internal/core/persistence"
)

// TestV4PersistenceSurvivesRestart 验证 v4 加密持久化层重启后三平台全部凭据零丢失且公开 Snapshot 零泄露。
func TestV4PersistenceSurvivesRestart(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	_ = os.MkdirAll(home, 0o755)
	paths := foundation.AppPaths{
		DataDir:    filepath.Join(root, "data"),
		DBPath:     filepath.Join(root, "data", "mote.db"),
		BackupsDir: filepath.Join(root, "backups"),
		TempDir:    filepath.Join(root, "tmp"),
	}
	_ = os.MkdirAll(paths.DataDir, 0o755)

	ctx := context.Background()
	openRT := func() (*Runtime, *persistence.Store) {
		store, err := persistence.OpenStore(paths.DBPath)
		if err != nil {
			t.Fatalf("open store: %v", err)
		}
		vault, err := persistence.OpenSecretVault(paths.DataDir)
		if err != nil {
			_ = store.Close()
			t.Fatalf("open vault: %v", err)
		}
		rt := NewRuntimeWithHome(paths, home, store, vault, logging.NewLogger(50), nil)
		_, _ = rt.UpdateSettings(ctx, SettingsPatchInput{AutoRefreshMinutes: intPtr(0)})
		return rt, store
	}

	rt1, store1 := openRT()
	codexJWT := makeFakeJWT(map[string]any{
		"email": "persist-codex@example.com",
		"exp":   time.Now().Add(time.Hour).Unix(),
		"https://api.openai.com/auth": map[string]any{
			"chatgpt_account_id": "acct_persist",
			"chatgpt_plan_type":  "plus",
		},
	})
	if _, err := rt1.upsertCodexFromOAuthTokens(ctx, codexTokenBundle{
		IDToken:      codexJWT,
		AccessToken:  codexJWT,
		RefreshToken: "rt_codex_secret_token",
	}, "acct_persist", ""); err != nil {
		t.Fatalf("upsert codex: %v", err)
	}
	if _, err := rt1.upsertAntigravityAccount(ctx, "persist-ag@gmail.com", "AG Persist", agTokenResponse{
		AccessToken:  "ya29.ag-persist-access",
		RefreshToken: "1//ag-persist-refresh",
		IDToken:      "ag-id-token",
		ExpiresIn:    3600,
	}, ""); err != nil {
		t.Fatalf("upsert ag: %v", err)
	}
	if _, err := rt1.upsertWorkBuddyAccount(ctx, wbUpsertInput{
		Email:        "persist-wb@qq.com",
		UID:          "wb_persist_uid",
		Nickname:     "重启验证",
		AccessToken:  "wb-persist-access",
		RefreshToken: "wb-persist-refresh",
		AuthRaw:      map[string]any{"accessToken": "wb-persist-access"},
		ProfileRaw:   map[string]any{"uid": "wb_persist_uid", "type": "personal"},
	}); err != nil {
		t.Fatalf("upsert wb: %v", err)
	}
	rt1.Shutdown(ctx)
	_ = store1.Close()

	// 模拟冷重启：使用同一 SQLite 与 SecretVault 重新构建 Runtime
	rt2, store2 := openRT()
	defer func() {
		rt2.Shutdown(ctx)
		_ = store2.Close()
	}()

	snap := rt2.Snapshot()
	if len(snap.CodexAccounts) != 1 || len(snap.AntigravityAccounts) != 1 || len(snap.WorkBuddyAccounts) != 1 {
		t.Fatalf("accounts lost after restart: codex=%d ag=%d wb=%d", len(snap.CodexAccounts), len(snap.AntigravityAccounts), len(snap.WorkBuddyAccounts))
	}
	// 公开快照序列化绝不可含明文 Token
	pubBytes, _ := json.Marshal(snap)
	pubStr := string(pubBytes)
	for _, secret := range []string{"rt_codex_secret_token", "1//ag-persist-refresh", "wb-persist-access", "wb-persist-refresh"} {
		if strings.Contains(pubStr, secret) {
			t.Fatalf("public snapshot leaked secret %q", secret)
		}
	}
	// 内部密文解封必须完整存活
	cAcc, _ := rt2.findCodexAccount(snap.CodexAccounts[0].ID)
	if rt2.openSecret(cAcc.RefreshTokenSealed) != "rt_codex_secret_token" {
		t.Fatalf("codex refresh token lost after restart")
	}
	aAcc, _ := rt2.findAntigravityAccount(snap.AntigravityAccounts[0].ID)
	if rt2.openSecret(aAcc.RefreshTokenSealed) != "1//ag-persist-refresh" {
		t.Fatalf("antigravity refresh token lost after restart")
	}
	wAcc, _ := rt2.findWorkBuddyAccount(snap.WorkBuddyAccounts[0].ID)
	if rt2.openSecret(wAcc.AccessTokenSealed) != "wb-persist-access" || rt2.openSecret(wAcc.RefreshTokenSealed) != "wb-persist-refresh" {
		t.Fatalf("workbuddy tokens lost after restart")
	}
}

func buildSanitizedCockpitBackupZip(t *testing.T) []byte {
	t.Helper()
	codexJWT1 := makeFakeJWT(map[string]any{
		"email": "codex1@example.com",
		"exp":   time.Now().Add(time.Hour).Unix(),
		"https://api.openai.com/auth": map[string]any{
			"chatgpt_account_id": "acct_zip_1",
			"chatgpt_plan_type":  "plus",
		},
	})
	codexJWT2 := makeFakeJWT(map[string]any{
		"email": "codex2@example.com",
		"exp":   time.Now().Add(time.Hour).Unix(),
		"https://api.openai.com/auth": map[string]any{
			"chatgpt_account_id": "acct_zip_2",
			"chatgpt_plan_type":  "team",
		},
	})

	codexItems := []map[string]any{
		{
			"email": "codex1@example.com",
			"tags":  []string{"主力"},
			"tokens": map[string]any{
				"id_token": codexJWT1, "access_token": codexJWT1, "refresh_token": "rt_zip_c1", "account_id": "acct_zip_1",
			},
			"quota": map[string]any{"hourly_percentage": 88, "weekly_percentage": 64},
		},
		{
			"email": "codex2@example.com",
			"tags":  []string{"团队"},
			"tokens": map[string]any{
				"id_token": codexJWT2, "access_token": codexJWT2, "refresh_token": "rt_zip_c2", "account_id": "acct_zip_2",
			},
		},
	}

	// 27 个 Antigravity 账号同时出现在 antigravity 与 antigravity_ide 中，验证自动去重并合并标签
	agMain := make([]map[string]any, 0, 27)
	agIDE := make([]map[string]any, 0, 27)
	for i := 1; i <= 27; i++ {
		email := fmt.Sprintf("ag%02d@example.com", i)
		rt := fmt.Sprintf("1//zip-ag-rt-%02d", i)
		agMain = append(agMain, map[string]any{"email": email, "refresh_token": rt, "tags": []string{"导入组"}})
		agIDE = append(agIDE, map[string]any{"email": email, "refresh_token": rt, "tags": []string{"IDE同步"}})
	}

	// 8 个 WorkBuddy 账号，含真实 resourceSummary.Packages 与 resources 明细
	wbItems := make([]map[string]any, 0, 8)
	for i := 1; i <= 8; i++ {
		uid := fmt.Sprintf("wb_uid_%02d", i)
		email := fmt.Sprintf("wb%02d@example.com", i)
		wbItems = append(wbItems, map[string]any{
			"uid":            uid,
			"email":          email,
			"nickname":       fmt.Sprintf("WB用户%02d", i),
			"access_token":   fmt.Sprintf("wb_tok_%02d", i),
			"refresh_token":  fmt.Sprintf("wb_ref_%02d", i),
			"checkin_streak": i,
			"tags":           []string{"日常签到"},
			"auth_raw":       map[string]any{"accessToken": fmt.Sprintf("wb_tok_%02d", i)},
			"profile_raw":    map[string]any{"uid": uid, "nickname": fmt.Sprintf("WB用户%02d", i), "type": "personal"},
			"quota_raw": map[string]any{
				"userResource": map[string]any{
					"code": 0,
					"data": map[string]any{
						"resourceSummary": map[string]any{
							"IsPaidUser":              false,
							"SubscriptionPackageCode": wbPkgFreeMon,
							"Packages": []map[string]any{
								{"PackageCode": wbPkgFreeMon, "CycleRemainCapacity": 120.5},
								{"PackageCode": wbPkgActivity, "CycleRemainCapacity": 35.0},
							},
						},
						"resources": []map[string]any{
							{
								"ResourceId":                 fmt.Sprintf("res_%d_1", i),
								"PackageCode":                wbPkgFreeMon,
								"PackageName":                "免费月包",
								"Status":                     0,
								"CycleCapacitySizePrecise":   "200",
								"CycleCapacityRemainPrecise": "120.5",
							},
							{
								"ResourceId":                 fmt.Sprintf("res_%d_2", i),
								"PackageCode":                wbPkgActivity,
								"PackageName":                "签到奖励",
								"Status":                     0,
								"CycleCapacitySizePrecise":   "50",
								"CycleCapacityRemainPrecise": "35",
								"DeductionEndTime":           time.Now().Add(10 * time.Hour).UnixMilli(),
							},
						},
					},
				},
			},
		})
	}

	// 6 个非目标平台 codebuddy_cn 账号（必须被干净跳过并在预览中列出）
	skippedCB := make([]map[string]any, 0, 6)
	for i := 1; i <= 6; i++ {
		skippedCB = append(skippedCB, map[string]any{"uid": fmt.Sprintf("cb_%d", i), "email": fmt.Sprintf("cb%d@example.com", i)})
	}

	backupDoc := map[string]any{
		"schema":      "cockpit-tools.data-transfer",
		"version":     1,
		"exported_at": time.Now().UTC().Format(time.RFC3339),
		"accounts": map[string]any{
			"platforms": map[string]any{
				"codex":           map[string]any{"exported_data": codexItems},
				"antigravity":     map[string]any{"exported_data": agMain},
				"antigravity_ide": map[string]any{"exported_data": agIDE},
				"workbuddy":       map[string]any{"exported_data": wbItems},
				"codebuddy_cn":    map[string]any{"exported_data": skippedCB},
			},
		},
		"config": map[string]any{
			"account_groups": []map[string]any{
				{"name": "AG主力池", "accountRefs": []map[string]any{{"email": "ag01@example.com"}, {"email": "ag02@example.com"}}},
				{"name": "AG备用池", "accountRefs": []map[string]any{{"email": "ag03@example.com"}}},
			},
			"platform_account_groups": map[string]any{
				"workbuddy": []map[string]any{
					{"name": "WB签到组", "accountRefs": []map[string]any{{"uid": "wb_uid_01"}}},
				},
			},
		},
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	bBytes, _ := json.MarshalIndent(backupDoc, "", "  ")
	w1, _ := zw.Create("backup.json")
	_, _ = w1.Write(bBytes)
	w2, _ := zw.Create("manifest.json")
	_, _ = w2.Write([]byte(`{"schema":"cockpit-tools.auto-backup-archive","version":1}`))
	_ = zw.Close()
	return buf.Bytes()
}

// TestCockpitZipPreviewCommitAndThreeTrackExportRoundtrip 复现真实 cockpit-tools ZIP 结构，验证导入预览/落库/分组/跳过平台与加密+ZIP双轨往返。
func TestCockpitZipPreviewCommitAndThreeTrackExportRoundtrip(t *testing.T) {
	rt, _ := newTestRuntime(t)
	ctx := context.Background()

	zipBytes := buildSanitizedCockpitBackupZip(t)
	prev, err := rt.PreviewImportBytes("cockpit_auto_backup_full_test.zip", zipBytes, "", "")
	if err != nil {
		t.Fatalf("PreviewImportBytes failed: %v", err)
	}
	if prev.TotalAccounts != 37 || prev.TotalGroups != 3 {
		t.Fatalf("expected 37 accounts (2+27+8) and 3 groups, got total=%d groups=%d", prev.TotalAccounts, prev.TotalGroups)
	}
	if len(prev.SkippedPlatforms) != 1 || prev.SkippedPlatforms[0].Platform != "codebuddy_cn" || prev.SkippedPlatforms[0].Count != 6 {
		t.Fatalf("expected codebuddy_cn(6) skipped, got %+v", prev.SkippedPlatforms)
	}

	commitRes, err := rt.CommitImport(ctx, ImportCommitInput{
		PreviewID:    prev.PreviewID,
		ImportGroups: true,
		RefreshAfter: false,
	})
	if err != nil {
		t.Fatalf("CommitImport failed: %v", err)
	}
	if commitRes.ImportedCount != 37 || commitRes.ImportedGroups != 3 {
		t.Fatalf("unexpected commit counts: %+v", commitRes)
	}
	snap := commitRes.Snapshot
	if len(snap.CodexAccounts) != 2 || len(snap.AntigravityAccounts) != 27 || len(snap.WorkBuddyAccounts) != 8 {
		t.Fatalf("unexpected account counts: c=%d a=%d w=%d", len(snap.CodexAccounts), len(snap.AntigravityAccounts), len(snap.WorkBuddyAccounts))
	}
	// 验证 Antigravity 标签去重合并 + 分组落盘
	var ag01 *AntigravityAccountRecord
	for i := range snap.AntigravityAccounts {
		if snap.AntigravityAccounts[i].Email == "ag01@example.com" {
			ag01 = &snap.AntigravityAccounts[i]
			break
		}
	}
	if ag01 == nil || ag01.GroupID == "" || len(ag01.Tags) != 2 {
		t.Fatalf("expected ag01 grouped with 2 merged tags, got %+v", ag01)
	}
	// 验证 WorkBuddy 离线重建积分精确对齐 resourceSummary.Packages (120.5 + 35.0 = 155.5)
	wb01 := snap.WorkBuddyAccounts[0]
	if wb01.Quota == nil || !wb01.Quota.HasTotalLeft || wb01.Quota.TotalLeft != 155.5 || wb01.Quota.Expiring24h != 35 {
		t.Fatalf("expected offline workbuddy quota 155.5 / expiring 35, got %+v", wb01.Quota)
	}

	// 轨道 1：主密码口令加密导出（内置 Mote 最优结构 + gzip-9） -> 新建空 Runtime 解密导入往返
	encRes, err := rt.ExportData(ExportDataInput{Mode: "encrypted", Platform: "all", Passphrase: "strong-passphrase-42"})
	if err != nil || encRes.AccountCount != 37 {
		t.Fatalf("encrypted export failed: err=%v res=%+v", err, encRes)
	}
	if !strings.Contains(encRes.Content, `"compression":"gzip"`) {
		t.Fatalf("expected gzip compression metadata in encrypted export envelope")
	}
	if strings.Contains(encRes.Content, "1//zip-ag-rt-01") || strings.Contains(encRes.Content, "wb_tok_01") {
		t.Fatal("encrypted export leaked plaintext secrets")
	}

	rtFresh, _ := newTestRuntime(t)
	needPassPrev, err := rtFresh.PreviewImport(nil, encRes.Content, "", "")
	if err != nil || !needPassPrev.NeedsPassphrase {
		t.Fatalf("expected NeedsPassphrase=true, got err=%v prev=%+v", err, needPassPrev)
	}
	if _, wrongErr := rtFresh.PreviewImport(nil, encRes.Content, "", "wrong-pass"); wrongErr == nil {
		t.Fatal("expected wrong passphrase to fail decryption")
	}
	decPrev, err := rtFresh.PreviewImport(nil, encRes.Content, "", "strong-passphrase-42")
	if err != nil || decPrev.TotalAccounts != 37 {
		t.Fatalf("decrypt preview failed: err=%v prev=%+v", err, decPrev)
	}
	reCommit, err := rtFresh.CommitImport(ctx, ImportCommitInput{PreviewID: decPrev.PreviewID, ImportGroups: true, RefreshAfter: false})
	if err != nil || reCommit.ImportedCount != 37 {
		t.Fatalf("encrypted roundtrip commit failed: %v", err)
	}
	freshSnap := rtFresh.Snapshot()
	if len(freshSnap.WorkBuddyAccounts) != 8 || freshSnap.WorkBuddyAccounts[0].Quota == nil || freshSnap.WorkBuddyAccounts[0].Quota.TotalLeft != 155.5 {
		t.Fatalf("expected structured WorkBuddy quota preserved across gzip Mote portable export, got %+v", freshSnap.WorkBuddyAccounts)
	}

	// 轨道 1b：单账号 cockpit-tools 兼容 JSON 导出（数组形态，可直接导入 cockpit-tools）与无损回导
	cockpitSingleRes, err := rt.ExportData(ExportDataInput{
		Mode:       "cockpit_json",
		Platform:   PlatformAntigravity,
		AccountIDs: []string{ag01.ID},
	})
	if err != nil || cockpitSingleRes.AccountCount != 1 {
		t.Fatalf("single cockpit_json export failed: err=%v res=%+v", err, cockpitSingleRes)
	}
	var cockpitArr []map[string]any
	if uErr := json.Unmarshal([]byte(cockpitSingleRes.Content), &cockpitArr); uErr != nil || len(cockpitArr) != 1 {
		t.Fatalf("expected JSON array for single-platform cockpit_json, got err=%v content=%s", uErr, cockpitSingleRes.Content)
	}
	if cockpitArr[0]["email"] != "ag01@example.com" || cockpitArr[0]["refresh_token"] != "1//zip-ag-rt-01" {
		t.Fatalf("unexpected cockpit_json item: %+v", cockpitArr[0])
	}
	// 单账号分享导出必须自动剥离个人分组、标签、备注等私有组织字段
	if _, hasTags := cockpitArr[0]["tags"]; hasTags {
		t.Fatalf("expected single-account cockpit_json to strip personal tags, got %+v", cockpitArr[0])
	}
	if _, hasNotes := cockpitArr[0]["notes"]; hasNotes {
		t.Fatalf("expected single-account cockpit_json to strip personal notes, got %+v", cockpitArr[0])
	}
	rtCockpit, _ := newTestRuntime(t)
	cpPrev, err := rtCockpit.PreviewImport(nil, cockpitSingleRes.Content, PlatformAntigravity, "")
	if err != nil || cpPrev.TotalAccounts != 1 {
		t.Fatalf("cockpit_json re-import preview failed: err=%v prev=%+v", err, cpPrev)
	}

	// 轨道 1c：Mote 原生最优结构 JSON（mote.aihub.portable.v1）单账号导出验证（剔除冗余 quotaRaw 及个人分组/标签/备注/排序，保留结构化配额）
	moteSingleRes, err := rt.ExportData(ExportDataInput{
		Mode:       "mote_json",
		Platform:   PlatformWorkBuddy,
		AccountIDs: []string{wb01.ID},
	})
	if err != nil || moteSingleRes.AccountCount != 1 {
		t.Fatalf("single mote_json export failed: err=%v res=%+v", err, moteSingleRes)
	}
	var parsedMoteSingle MotePortableBundle
	if uErr := json.Unmarshal([]byte(moteSingleRes.Content), &parsedMoteSingle); uErr != nil {
		t.Fatalf("unmarshal single mote_json failed: %v", uErr)
	}
	if parsedMoteSingle.Schema != motePortableSchemaV1 || len(parsedMoteSingle.Groups) != 0 || len(parsedMoteSingle.Tags) != 0 {
		t.Fatalf("single-account mote_json should strip top-level groups/tags, got %+v", parsedMoteSingle)
	}
	if len(parsedMoteSingle.WorkBuddyAccounts) != 1 {
		t.Fatalf("expected 1 workbuddy account, got %d", len(parsedMoteSingle.WorkBuddyAccounts))
	}
	wbExported := parsedMoteSingle.WorkBuddyAccounts[0]
	if wbExported.GroupID != "" || len(wbExported.Tags) != 0 || wbExported.Notes != "" || wbExported.Priority != 0 || wbExported.LastSwitchedAt != 0 || wbExported.LastUsedAt != 0 {
		t.Fatalf("single-account mote_json should strip personal metadata, got %+v", wbExported)
	}
	for _, forbidden := range []string{`"quotaRaw"`, `"groupId"`, `"tags"`, `"notes"`, `"priority"`} {
		if strings.Contains(moteSingleRes.Content, forbidden) {
			t.Fatalf("single-account mote_json should strip %s, got: %s", forbidden, moteSingleRes.Content)
		}
	}
	rtMote, _ := newTestRuntime(t)
	motePrev, err := rtMote.PreviewImport(nil, moteSingleRes.Content, "", "")
	if err != nil || motePrev.TotalAccounts != 1 || motePrev.DetectedFormat != motePortableSchemaV1 {
		t.Fatalf("mote_json preview failed: err=%v prev=%+v", err, motePrev)
	}
	moteCommit, err := rtMote.CommitImport(ctx, ImportCommitInput{PreviewID: motePrev.PreviewID, ImportGroups: true, RefreshAfter: false})
	if err != nil || moteCommit.ImportedCount != 1 {
		t.Fatalf("mote_json commit failed: err=%v res=%+v", err, moteCommit)
	}
	if wbRe := rtMote.Snapshot().WorkBuddyAccounts[0]; wbRe.Quota == nil || wbRe.Quota.TotalLeft != 155.5 {
		t.Fatalf("expected WorkBuddy quota preserved in mote_json roundtrip, got %+v", wbRe.Quota)
	}

	// 轨道 2：本机密钥库 AES-256-GCM 托管备份、密文校验、还原预览与清理
	entry, err := rt.CreateManagedBackup(ctx, "manual", "vault", "")
	if err != nil || entry.AccountCount != 37 || entry.Format != "vault" {
		t.Fatalf("CreateManagedBackup(vault) failed: err=%v entry=%+v", err, entry)
	}
	backupRaw, err := os.ReadFile(entry.FilePath)
	if err != nil {
		t.Fatalf("read vault backup: %v", err)
	}
	for _, secret := range []string{"1//zip-ag-rt-01", "wb_tok_01", "rt_zip_c1"} {
		if strings.Contains(string(backupRaw), secret) {
			t.Fatalf("vault backup leaked plaintext secret %q", secret)
		}
	}
	vaultPrev, err := rt.PreviewImport([]string{entry.FilePath}, "", "", "")
	if err != nil || vaultPrev.TotalAccounts != 37 || vaultPrev.DetectedFormat != moteVaultBackupFmt {
		t.Fatalf("vault backup preview failed: err=%v prev=%+v", err, vaultPrev)
	}
	listed, err := rt.ListManagedBackups()
	if err != nil || len(listed) != 1 {
		t.Fatalf("ListManagedBackups failed: err=%v len=%d", err, len(listed))
	}
	if err = rt.DeleteManagedBackup(entry.FileName); err != nil {
		t.Fatalf("DeleteManagedBackup failed: %v", err)
	}
}

// TestZipSlipRejection 验证 ZIP 路径穿越攻击被严格拦截。
func TestZipSlipRejection(t *testing.T) {
	rt, _ := newTestRuntime(t)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("../../evil.json")
	_, _ = w.Write([]byte(`{}`))
	_ = zw.Close()

	if _, err := rt.PreviewImportBytes("evil.zip", buf.Bytes(), "", ""); err == nil || !strings.Contains(err.Error(), "路径穿越") {
		t.Fatalf("expected zip-slip rejection error, got: %v", err)
	}
}

// TestRecycleBinAndSwitchRollbackAndWSLAndCheckinAll 验证回收站、WSL 同步、切前快照回滚与 WorkBuddy 批量签到日志。
func TestRecycleBinAndSwitchRollbackAndWSLAndCheckinAll(t *testing.T) {
	rt, home := newTestRuntime(t)
	ctx := context.Background()

	// 准备原始 auth.json（作为切前基线）
	codexDir := filepath.Join(home, ".codex")
	wslDir := filepath.Join(home, "wsl_codex")
	_ = os.MkdirAll(codexDir, 0o755)
	_ = os.MkdirAll(wslDir, 0o755)
	origAuth := `{"auth_mode":"apikey","OPENAI_API_KEY":"sk-original-before-switch"}`
	_ = os.WriteFile(filepath.Join(codexDir, "auth.json"), []byte(origAuth), 0o600)

	_, err := rt.UpdateSettings(ctx, SettingsPatchInput{
		CodexSyncWSL:      boolPtr(true),
		CodexWSLConfigDir: strPtr(wslDir),
	})
	if err != nil {
		t.Fatalf("enable wsl sync: %v", err)
	}

	snap, err := rt.UpsertCodexAPIKey(ctx, CodexAPIKeyInput{Name: "Key A", APIKey: "sk-key-alpha-1111"})
	if err != nil || len(snap.CodexAccounts) != 1 {
		t.Fatalf("upsert key A: %v", err)
	}
	idA := snap.CodexAccounts[0].ID

	// 切换并验证 WSL 同步 + 切前快照记录
	swRes, err := rt.SwitchAccount(ctx, PlatformCodex, idA, boolPtr(false))
	if err != nil || !swRes.WSLSynced || swRes.SnapshotID == "" {
		t.Fatalf("expected WSL synced & snapshot ID, got err=%v res=%+v", err, swRes)
	}
	wslRaw, err := os.ReadFile(filepath.Join(wslDir, "auth.json"))
	if err != nil || !strings.Contains(string(wslRaw), "sk-key-alpha-1111") {
		t.Fatalf("expected WSL auth.json updated, got err=%v raw=%s", err, string(wslRaw))
	}
	hist := rt.ListSwitchHistory(PlatformCodex)
	if len(hist) != 1 || hist[0].SnapshotID != swRes.SnapshotID {
		t.Fatalf("expected switch history entry, got %+v", hist)
	}
	// 验证切号快照目录中不存在明文 API Key
	snapFiles, _ := os.ReadDir(filepath.Join(rt.switchSnapshotsDir(), swRes.SnapshotID))
	for _, de := range snapFiles {
		rawSnap, _ := os.ReadFile(filepath.Join(rt.switchSnapshotsDir(), swRes.SnapshotID, de.Name()))
		if strings.Contains(string(rawSnap), "sk-original-before-switch") {
			t.Fatalf("codex switch snapshot %s leaked plaintext API key", de.Name())
		}
	}

	// 原子回滚切前快照：原始 auth.json 应精准恢复
	if _, err = rt.RollbackSwitchSnapshot(ctx, swRes.SnapshotID); err != nil {
		t.Fatalf("rollback switch snapshot: %v", err)
	}
	restoredAuth, _ := os.ReadFile(filepath.Join(codexDir, "auth.json"))
	if string(restoredAuth) != origAuth {
		t.Fatalf("expected original auth.json restored, got: %s", string(restoredAuth))
	}

	// 软删除 -> 回收站无密码导出（绝不含明文）-> 加密导出 -> 恢复
	snap, err = rt.DeleteAccount(ctx, PlatformCodex, idA)
	if err != nil || len(snap.CodexAccounts) != 0 || snap.Summary.RecycledCount != 1 {
		t.Fatalf("soft delete failed: err=%v summary=%+v", err, snap.Summary)
	}
	recycled := rt.ListRecycled(PlatformCodex)
	if len(recycled) != 1 {
		t.Fatalf("expected 1 recycled item, got %d", len(recycled))
	}
	sanRec, isEnc, err := rt.ExportRecycled([]string{recycled[0].RecycleID}, "")
	if err != nil || isEnc || strings.Contains(sanRec, "sk-key-alpha-1111") {
		t.Fatalf("sanitized recycle export leaked secret or failed: enc=%v err=%v", isEnc, err)
	}
	encRec, isEnc, err := rt.ExportRecycled([]string{recycled[0].RecycleID}, "recycle-pass-99")
	if err != nil || !isEnc || strings.Contains(encRec, "sk-key-alpha-1111") || !strings.Contains(encRec, moteEncExportFmt) {
		t.Fatalf("encrypted recycle export failed: enc=%v err=%v", isEnc, err)
	}
	snap, err = rt.RestoreRecycled(ctx, recycled[0].RecycleID)
	if err != nil || len(snap.CodexAccounts) != 1 || snap.Summary.RecycledCount != 0 {
		t.Fatalf("restore recycled failed: err=%v summary=%+v", err, snap.Summary)
	}

	// 验证 Codex 小数余量向上取整（99.4% 已用 -> 1% 剩余）与直连 WinCred 配置解析
	used := 99.4
	if rem := codexRemainingPct(&codexWindowInfo{UsedPercent: &used}); rem != 1 {
		t.Fatalf("expected ceil(100-99.4)=1, got %d", rem)
	}
	_ = os.WriteFile(filepath.Join(codexDir, "config.toml"), []byte("[features]\nsecret_auth_storage = false\n"), 0o600)
	if !isCodexDirectKeyringStore(codexDir) {
		t.Fatal("expected isCodexDirectKeyringStore=true when secret_auth_storage=false")
	}

	// 验证 WorkBuddy 批量签到与 30 天日志读写
	wbSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/billing/meter/daily-checkin":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"streak_days": 5, "credit": 20, "message": "签到成功"}})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{}})
		}
	}))
	defer wbSrv.Close()
	rt.providers.WorkBuddy.APIBase = wbSrv.URL
	if _, err = rt.upsertWorkBuddyAccount(ctx, wbUpsertInput{UID: "wb_chk_1", Email: "chk1@example.com", AccessToken: "tok1"}); err != nil {
		t.Fatalf("upsert wb: %v", err)
	}
	_, logRec, err := rt.PerformWorkBuddyCheckinAll(ctx, "manual")
	if err != nil || logRec.SuccessCount != 1 {
		t.Fatalf("PerformWorkBuddyCheckinAll failed: err=%v log=%+v", err, logRec)
	}
	if logs := rt.ListWorkBuddyCheckinLogs(); len(logs) != 1 {
		t.Fatalf("expected 1 checkin log, got %d", len(logs))
	}
	if err = rt.ClearWorkBuddyCheckinLogs(ctx); err != nil || len(rt.ListWorkBuddyCheckinLogs()) != 0 {
		t.Fatalf("ClearWorkBuddyCheckinLogs failed: %v", err)
	}
}

func strPtr(s string) *string { return &s }
