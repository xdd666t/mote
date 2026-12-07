package workbuddy

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func TestFindWorkBuddyMacAppSeparatesCNAndGlobal(t *testing.T) {
	home := t.TempDir()
	apps := filepath.Join(home, "Applications")
	cnApp := filepath.Join(apps, "WorkBuddy.app", "Contents")
	aiApp := filepath.Join(apps, "WorkBuddy AI.app", "Contents")
	if err := os.MkdirAll(cnApp, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(aiApp, 0o700); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(cnApp, "Info.plist"), []byte(`<plist><dict><key>CFBundleIdentifier</key><string>com.tencent.workbuddy</string></dict></plist>`), 0o600)
	_ = os.WriteFile(filepath.Join(aiApp, "Info.plist"), []byte(`<plist><dict><key>CFBundleIdentifier</key><string>com.workbuddy.workbuddy-ai</string></dict></plist>`), 0o600)

	if got := findWorkBuddyMacApp(home, true, false); got != filepath.Join(apps, "WorkBuddy AI.app") {
		t.Fatalf("expected Global app WorkBuddy AI.app, got %q", got)
	}
	if got := findWorkBuddyMacApp(home, true, true); got != filepath.Join(apps, "WorkBuddy.app") {
		t.Fatalf("expected CN app WorkBuddy.app, got %q", got)
	}
}

func TestTransferLocalSessionsWorkBuddy(t *testing.T) {
	root := t.TempDir()
	cfgDir := filepath.Join(root, ".workbuddy")
	elecDir := filepath.Join(root, "electron")
	extDir := filepath.Join(root, "WorkBuddyExtension", "Data")
	backupDir := filepath.Join(root, "backups")
	_ = os.MkdirAll(cfgDir, 0o700)
	_ = os.MkdirAll(elecDir, 0o700)

	// 1. Seed workbuddy.db with local session + cloud session + space + orphan space_id
	dbPath := filepath.Join(cfgDir, "workbuddy.db")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath))
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`
		CREATE TABLE spaces (id TEXT PRIMARY KEY, user_id TEXT, deleted_at INTEGER);
		CREATE TABLE sessions (id TEXT PRIMARY KEY, user_id TEXT, space_id TEXT, transport TEXT, deleted_at INTEGER);
		INSERT INTO spaces VALUES ('sp1', 'uid_a', -1);
		INSERT INTO sessions VALUES ('s1', 'uid_a', 'sp1', 'local', -1);
		INSERT INTO sessions VALUES ('s2', 'uid_a', 'missing_sp', 'local', -1);
		INSERT INTO sessions VALUES ('s3', 'uid_a', 'sp1', 'cloud', -1);
	`)
	if err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	// 2. Seed extension history
	srcWS := filepath.Join(extDir, "uid_a", "WorkBuddy", "uid_a", "history", "ws1")
	_ = os.MkdirAll(filepath.Join(srcWS, "conv1"), 0o700)
	_ = os.WriteFile(filepath.Join(srcWS, "conv1", "msg.json"), []byte(`{"hi":1}`), 0o600)
	_ = os.WriteFile(filepath.Join(srcWS, "index.json"), []byte(`{"conversations":[{"id":"conv1","lastMessageAt":2000}]}`), 0o600)

	// 3. Seed pins
	srcPinPath := filepath.Join(cfgDir, "storage", "user-uid_a-personal", "global", "conversations.json")
	_ = os.MkdirAll(filepath.Dir(srcPinPath), 0o700)
	_ = os.WriteFile(srcPinPath, []byte(`{"pinned":[{"id":"s1"}]}`), 0o600)

	rep, err := TransferLocalSessions(cfgDir, elecDir, []string{extDir}, "uid_a", "", "uid_b", "", backupDir)
	if err != nil {
		t.Fatalf("TransferLocalSessions failed: %v", err)
	}
	if rep.UpdatedSessionRows != 2 || rep.AddedConversations != 1 || rep.AddedPins != 1 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	// Verify DB state: s1/s2 remapped to uid_b, s2 space_id cleared to NULL, s3 cloud untouched
	db2, _ := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath))
	defer db2.Close()
	var u1, u2, u3 string
	var sp2 sql.NullString
	_ = db2.QueryRow("SELECT user_id FROM sessions WHERE id='s1'").Scan(&u1)
	_ = db2.QueryRow("SELECT user_id, space_id FROM sessions WHERE id='s2'").Scan(&u2, &sp2)
	_ = db2.QueryRow("SELECT user_id FROM sessions WHERE id='s3'").Scan(&u3)
	if u1 != "uid_b" || u2 != "uid_b" || sp2.Valid || u3 != "uid_a" {
		t.Fatalf("unexpected DB remap state: u1=%q u2=%q sp2=%+v u3=%q", u1, u2, sp2, u3)
	}

	// Verify pins written to target
	dstPinPath := filepath.Join(cfgDir, "storage", "user-uid_b-personal", "global", "conversations.json")
	raw, err := os.ReadFile(dstPinPath)
	if err != nil {
		t.Fatalf("expected target pins file: %v", err)
	}
	var pinDoc map[string]any
	_ = json.Unmarshal(raw, &pinDoc)
	if arr, _ := pinDoc["pinned"].([]any); len(arr) != 1 {
		t.Fatalf("expected 1 pinned item, got %+v", pinDoc)
	}
}
