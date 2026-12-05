package aihub

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/logging"
	"mote/backend/internal/core/persistence"
)

func newFourPlatformTestRuntime(t *testing.T) (*Runtime, string, func()) {
	t.Helper()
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
	_, _ = rt.UpdateSettings(context.Background(), SettingsPatchInput{AutoRefreshMinutes: intPtr(0)})
	cleanup := func() {
		rt.Shutdown(context.Background())
		_ = store.Close()
	}
	return rt, home, cleanup
}

func TestCockpitToolsAllPlatformsZIPAndEncryptedRoundtrip(t *testing.T) {
	rt1, _, cleanup1 := newFourPlatformTestRuntime(t)
	defer cleanup1()
	ctx := context.Background()

	// Build an 8-file cockpit-tools ZIP containing Codex, AG, WB, Trae, Trae CN, Qoder, Qoder CN, Kiro, Cursor
	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	addZip := func(name, content string) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		_, _ = w.Write([]byte(content))
	}
	codexJWT := makeFakeJWT(map[string]any{
		"email": "zip-codex@example.com",
		"exp":   time.Now().Add(time.Hour).Unix(),
	})
	cursorJWT := makeFakeJWT(map[string]any{
		"sub":   "auth0|zip_cursor",
		"email": "zip-cursor@example.com",
		"exp":   time.Now().Add(time.Hour).Unix(),
	})
	addZip("accounts/codex.json", `[{"email":"zip-codex@example.com","tokens":{"id_token":"`+codexJWT+`","access_token":"`+codexJWT+`","refresh_token":"rt_zip_codex"}}]`)
	addZip("accounts/antigravity.json", `[{"email":"zip-ag@gmail.com","token":{"access_token":"ya29.zip","refresh_token":"1//zip-ag","expires_in":3600}}]`)
	addZip("accounts/workbuddy.json", `[{"email":"zip-wb@qq.com","uid":"wb_zip_1","access_token":"wb_zip_tok","refresh_token":"wb_zip_rt"}]`)
	addZip("accounts/trae.json", `[{"email":"zip-trae@trae.ai","user_id":"tr_intl_1","access_token":"tr_intl_tok","refresh_token":"tr_intl_rt"}]`)
	addZip("accounts/trae_cn.json", `[{"email":"zip-trae-cn@trae.cn","user_id":"tr_cn_1","access_token":"tr_cn_tok","refresh_token":"tr_cn_rt"}]`)
	addZip("accounts/qoder.json", `[{"email":"zip-qoder@qoder.com","user_id":"qd_intl_1","access_token":"qd_intl_tok","refresh_token":"qd_intl_rt","user_info_raw":{"login_source":"qoder"}}]`)
	addZip("accounts/qoder_cn.json", `[{"email":"zip-qoder-cn@qoder.cn","user_id":"qd_cn_1","access_token":"qd_cn_tok","refresh_token":"qd_cn_rt","user_info_raw":{"login_source":"qoder_cn"}}]`)
	addZip("accounts/kiro.json", `[{"email":"zip-kiro@kiro.dev","access_token":"kr_tok","refresh_token":"kr_rt","auth_method":"social","login_provider":"Google"}]`)
	addZip("accounts/cursor.json", `[{"email":"zip-cursor@example.com","access_token":"`+cursorJWT+`","refresh_token":"cur_rt","membership_type":"pro"}]`)
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}

	prev, err := rt1.PreviewImportBytes("cockpit_full_backup.zip", zipBuf.Bytes(), "", "")
	if err != nil {
		t.Fatalf("PreviewImport zip failed: %v", err)
	}
	if prev.TotalAccounts != 9 {
		t.Fatalf("expected 9 total accounts across 7 unified platforms, got %d (platforms=%+v skipped=%+v)", prev.TotalAccounts, prev.Platforms, prev.SkippedPlatforms)
	}
	if len(prev.SkippedPlatforms) != 0 {
		t.Fatalf("expected 0 skipped platforms, got %+v", prev.SkippedPlatforms)
	}
	commitRes, err := rt1.CommitImport(ctx, ImportCommitInput{
		PreviewID:    prev.PreviewID,
		ImportGroups: true,
		RefreshAfter: false,
	})
	if err != nil {
		t.Fatalf("CommitImport failed: %v", err)
	}
	snap := commitRes.Snapshot
	if len(snap.TraeAccounts) != 2 || len(snap.QoderAccounts) != 2 || len(snap.KiroAccounts) != 1 || len(snap.CursorAccounts) != 1 {
		t.Fatalf("unexpected imported counts: trae=%d qoder=%d kiro=%d cursor=%d",
			len(snap.TraeAccounts), len(snap.QoderAccounts), len(snap.KiroAccounts), len(snap.CursorAccounts))
	}

	// Sanitized export must contain zero secrets
	sanExp, err := rt1.ExportData(ExportDataInput{Mode: "sanitized", Platform: "all"})
	if err != nil {
		t.Fatalf("sanitized export failed: %v", err)
	}
	for _, secret := range []string{"tr_cn_tok", "qd_cn_tok", "kr_rt", "cur_rt"} {
		if strings.Contains(sanExp.Content, secret) {
			t.Fatalf("sanitized export leaked secret %q", secret)
		}
	}

	// Encrypted export -> restore into fresh Runtime2
	encExp, err := rt1.ExportData(ExportDataInput{
		Mode:       "encrypted",
		Platform:   "all",
		Passphrase: "test-passphrase-2026",
	})
	if err != nil {
		t.Fatalf("encrypted export failed: %v", err)
	}
	if strings.Contains(encExp.Content, "tr_cn_tok") || strings.Contains(encExp.Content, "cur_rt") {
		t.Fatalf("encrypted export leaked plaintext credentials")
	}

	rt2, _, cleanup2 := newFourPlatformTestRuntime(t)
	defer cleanup2()
	prev2, err := rt2.PreviewImport(nil, encExp.Content, "", "test-passphrase-2026")
	if err != nil {
		t.Fatalf("PreviewImport encrypted failed: %v", err)
	}
	commit2, err := rt2.CommitImport(ctx, ImportCommitInput{PreviewID: prev2.PreviewID, RefreshAfter: false})
	if err != nil {
		t.Fatalf("CommitImport encrypted failed: %v", err)
	}
	if commit2.Snapshot.Summary.TotalAccounts != 9 {
		t.Fatalf("expected 9 accounts restored from encrypted export, got %d", commit2.Snapshot.Summary.TotalAccounts)
	}
}

func TestWebDAVSyncBridge7Platforms(t *testing.T) {
	rt1, _, cleanup1 := newFourPlatformTestRuntime(t)
	defer cleanup1()
	rt2, _, cleanup2 := newFourPlatformTestRuntime(t)
	defer cleanup2()
	ctx := context.Background()

	_, _ = rt1.upsertTraeAccount(ctx, traeUpsertInput{Email: "sync@trae.cn", UserID: "s_tr", Variant: TraeVariantCN, AccessToken: "sync_tr_tok"})
	_, _ = rt1.upsertQoderAccount(ctx, qoderUpsertInput{Email: "sync@qoder.cn", UserID: "s_qd", Channel: QoderChannelCN, AccessToken: "sync_qd_tok"})
	_, _ = rt1.upsertKiroAccount(ctx, kiroUpsertInput{Email: "sync@kiro.dev", UserID: "s_kr", AuthMethod: "social", AccessToken: "sync_kr_tok"})
	_, _ = rt1.upsertCursorAccount(ctx, cursorUpsertInput{Email: "sync@cursor.sh", AuthID: "auth0|s_cur", AccessToken: "sync_cur_tok", RefreshToken: "sync_cur_rt"})

	payload := rt1.ExportSyncSnapshot()
	raw, _ := json.Marshal(payload)
	if !strings.Contains(string(raw), "sync@trae.cn") || !strings.Contains(string(raw), "sync@cursor.sh") {
		t.Fatalf("sync payload missing new platforms")
	}

	if _, err := rt2.ApplySyncSnapshot(ctx, payload, "merge"); err != nil {
		t.Fatalf("ApplySyncSnapshot merge failed: %v", err)
	}
	snap2 := rt2.Snapshot()
	if len(snap2.TraeAccounts) != 1 || len(snap2.QoderAccounts) != 1 || len(snap2.KiroAccounts) != 1 || len(snap2.CursorAccounts) != 1 {
		t.Fatalf("WebDAV merge sync missed new platforms: trae=%d qoder=%d kiro=%d cursor=%d",
			len(snap2.TraeAccounts), len(snap2.QoderAccounts), len(snap2.KiroAccounts), len(snap2.CursorAccounts))
	}
}
