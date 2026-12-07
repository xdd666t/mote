package trae

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func TestTraeWorkspaceSessionTransferAndLimit30(t *testing.T) {
	root := t.TempDir()
	wsDir := filepath.Join(root, "User", "workspaceStorage", "ws_hash_1")
	backupDir := filepath.Join(root, "backups")
	if err := os.MkdirAll(wsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(wsDir, "state.vscdb")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath))
	if err != nil {
		t.Fatal(err)
	}
	_, _ = db.Exec(`CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value TEXT)`)
	_, _ = db.Exec(`INSERT INTO ItemTable VALUES ('1001_ai-chat:sessionRelation:main', '{"s1":"r1","s2":"r2"}')`)
	_, _ = db.Exec(`INSERT INTO ItemTable VALUES ('2002_ai-chat:sessionRelation:main', '{"s1":"keep_target"}')`)

	var srcList []map[string]any
	for i := 1; i <= 25; i++ {
		srcList = append(srcList, map[string]any{"sessionId": fmt.Sprintf("src_%d", i), "updatedAt": 1000 + i})
	}
	var dstList []map[string]any
	for i := 1; i <= 15; i++ {
		dstList = append(dstList, map[string]any{"sessionId": fmt.Sprintf("dst_%d", i), "updatedAt": 2000 + i})
	}
	srcMem, _ := json.Marshal(map[string]any{"currentSessionId": "src_25", "list": srcList})
	dstMem, _ := json.Marshal(map[string]any{"currentSessionId": "dst_15", "list": dstList})
	_, _ = db.Exec(`INSERT INTO ItemTable VALUES ('memento/icube-ai-agent-storage-1001', ?)`, string(srcMem))
	_, _ = db.Exec(`INSERT INTO ItemTable VALUES ('memento/icube-ai-agent-storage-2002', ?)`, string(dstMem))
	_ = db.Close()

	rep, err := TransferWorkspaceSessionState(root, "1001", "2002", backupDir)
	if err != nil {
		t.Fatalf("TransferWorkspaceSessionState failed: %v", err)
	}
	if rep.ScannedWorkspaces != 1 || rep.MergedKeys == 0 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	db2, _ := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath))
	defer db2.Close()
	var relVal, memVal string
	_ = db2.QueryRow(`SELECT value FROM ItemTable WHERE key='2002_ai-chat:sessionRelation:main'`).Scan(&relVal)
	var rel map[string]string
	_ = json.Unmarshal([]byte(relVal), &rel)
	if rel["s1"] != "keep_target" || rel["s2"] != "r2" {
		t.Fatalf("unexpected merged sessionRelation: %+v", rel)
	}
	_ = db2.QueryRow(`SELECT value FROM ItemTable WHERE key='memento/icube-ai-agent-storage-2002'`).Scan(&memVal)
	var mem struct {
		CurrentSessionID string           `json:"currentSessionId"`
		List             []map[string]any `json:"list"`
	}
	_ = json.Unmarshal([]byte(memVal), &mem)
	if len(mem.List) != 30 || mem.CurrentSessionID != "dst_15" {
		t.Fatalf("expected 30 capped sessions and current dst_15, got len=%d cur=%q", len(mem.List), mem.CurrentSessionID)
	}
}
