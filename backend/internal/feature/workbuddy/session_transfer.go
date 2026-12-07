package workbuddy

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"mote/backend/internal/ai/hostenv"
)

const wbAIMacBundleID = "com.workbuddy.workbuddy-ai"

var (
	wbPlistBundleIDRe  = regexp.MustCompile(`(?s)<key>\s*CFBundleIdentifier\s*</key>\s*<string>\s*([^<\s]+)\s*</string>`)
	wbSessionTransferM sync.Mutex
)

func readMacBundleIdentifier(appBundle string) string {
	raw, err := os.ReadFile(filepath.Join(appBundle, "Contents", "Info.plist"))
	if err != nil {
		return ""
	}
	m := wbPlistBundleIDRe.FindSubmatch(raw)
	if len(m) != 2 {
		return ""
	}
	return strings.TrimSpace(string(m[1]))
}

// findWorkBuddyMacApp 严格区分 WorkBuddy 国内版（WorkBuddy.app）与 WorkBuddy AI 国际版（WorkBuddy AI.app / com.workbuddy.workbuddy-ai）。
func findWorkBuddyMacApp(homeDir string, isolated bool, isCN bool) string {
	var roots []string
	if homeDir != "" {
		roots = append(roots, filepath.Join(homeDir, "Applications"))
	}
	if !isolated {
		roots = append(roots, "/Applications")
	}
	names := []string{"WorkBuddy AI.app", "WorkBuddyAI.app"}
	if isCN {
		names = []string{"WorkBuddy.app", "WorkBuddy CN.app"}
	}
	for _, root := range roots {
		for _, name := range names {
			cand := filepath.Join(root, name)
			st, err := os.Stat(cand)
			if err != nil || !st.IsDir() {
				continue
			}
			bid := readMacBundleIdentifier(cand)
			if !isCN {
				if bid == "" || strings.EqualFold(bid, wbAIMacBundleID) {
					return cand
				}
				continue
			}
			if strings.EqualFold(bid, wbAIMacBundleID) {
				continue
			}
			return cand
		}
	}
	return ""
}

// SessionTransferReport 描述 WorkBuddy 切号本地会话迁移结果。
type SessionTransferReport struct {
	AddedConversations    int
	ReplacedConversations int
	UpdatedSessionRows    int
	ScannedWorkspaces     int
	AddedPins             int
	BackupDir             string
}

func validateSessionUID(uid string) error {
	trimmed := strings.TrimSpace(uid)
	if trimmed == "" || trimmed != uid || len(uid) > 128 {
		return errors.New("WorkBuddy UID 为空、过长或包含首尾空白")
	}
	if strings.ContainsAny(uid, `/\`) || strings.Contains(uid, "..") || strings.ContainsRune(uid, 0) {
		return errors.New("WorkBuddy UID 包含非法路径字符")
	}
	return nil
}

func rejectSymlink(path string) error {
	fi, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("拒绝通过符号链接读写 WorkBuddy 会话: %s", path)
	}
	return nil
}

func (p *Plugin) configRootForPartition(partition string) string {
	if p.svc.Host == nil {
		return ""
	}
	if NormalizePartition(partition) == PartitionGlobal {
		return filepath.Join(p.svc.Host.HomeDir(), ".workbuddy-ai")
	}
	return filepath.Join(p.svc.Host.HomeDir(), ".workbuddy")
}

func (p *Plugin) extensionDataDirs() []string {
	if p.svc.Host == nil {
		return nil
	}
	var base string
	switch runtime.GOOS {
	case "darwin":
		base = filepath.Join(p.svc.Host.HomeDir(), "Library", "Application Support")
	case "linux":
		base = filepath.Join(p.svc.Host.HomeDir(), ".local", "share")
	default:
		base = p.svc.Host.LocalAppDir()
	}
	return []string{
		filepath.Join(base, "WorkBuddyExtension", "Data"),
		filepath.Join(base, "CodeBuddyExtension", "Data"),
	}
}

func (p *Plugin) readDiskUIDForPartition(ctx context.Context, authFile, partition string) (string, string) {
	raw, err := os.ReadFile(authFile)
	if err != nil || len(raw) == 0 {
		return "", ""
	}
	parsed, err := p.parseLocalSecretFor(ctx, partition, string(raw))
	if err != nil {
		return "", ""
	}
	return strings.TrimSpace(parsed.UID), strings.TrimSpace(parsed.EnterpriseID)
}

func (p *Plugin) captureSourceUIDBeforeSwitch(ctx context.Context, authFile, partition, targetUID string) (string, string) {
	cfg := p.loadSettings(ctx)
	if !cfg.ShareSessionsOnSwitch || strings.TrimSpace(targetUID) == "" {
		return "", ""
	}
	if uid, ent := p.readDiskUIDForPartition(ctx, authFile, partition); uid != "" && uid != targetUID {
		return uid, ent
	}
	return p.resolvePrevDiskUID(ctx, partition, targetUID)
}

func (p *Plugin) maybeTransferSessionsOnSwitch(ctx context.Context, sourceUID, sourceEnt string, target Payload) (string, string) {
	cfg := p.loadSettings(ctx)
	if !cfg.ShareSessionsOnSwitch || p.svc.Host == nil {
		return "", ""
	}
	targetUID := strings.TrimSpace(target.UID)
	if targetUID == "" || sourceUID == "" || sourceUID == targetUID {
		return "", ""
	}
	ns := "workbuddy"
	if NormalizePartition(target.Partition) == PartitionGlobal {
		ns = "workbuddy_ai"
	}
	backupRoot := filepath.Join(p.svc.Host.Paths().BackupsDir, "session_transfer", ns, fmt.Sprintf("%d", time.Now().UnixNano()))
	configDir := p.configRootForPartition(target.Partition)
	electronDir := p.electronDataDirForPartition(target.Partition)
	var extDirs []string
	if NormalizePartition(target.Partition) == PartitionCN {
		extDirs = p.extensionDataDirs()
	}
	rep, err := TransferLocalSessions(configDir, electronDir, extDirs, sourceUID, sourceEnt, targetUID, target.EnterpriseID, backupRoot)
	if err != nil {
		return "", "会话共享失败（未影响切号）: " + err.Error()
	}
	total := rep.AddedConversations + rep.ReplacedConversations + rep.UpdatedSessionRows + rep.AddedPins
	if total == 0 {
		return "", ""
	}
	return fmt.Sprintf("会话共享(新增%d/更新DB %d/置顶%d)", rep.AddedConversations, rep.UpdatedSessionRows, rep.AddedPins), ""
}

func (p *Plugin) resolvePrevDiskUID(ctx context.Context, partition, targetUID string) (string, string) {
	if p.svc.Store == nil {
		return "", ""
	}
	prevID := p.svc.Store.GetActiveAccountID(ctx)
	if prevID == "" {
		return "", ""
	}
	prevAcc, ok, _ := p.svc.Store.GetAccount(ctx, prevID)
	if !ok {
		return "", ""
	}
	prevPl := decodePayload(prevAcc)
	if prevPl.Partition != NormalizePartition(partition) || strings.TrimSpace(prevPl.UID) == "" || prevPl.UID == targetUID {
		return "", ""
	}
	return strings.TrimSpace(prevPl.UID), strings.TrimSpace(prevPl.EnterpriseID)
}

// TransferLocalSessions 执行 WorkBuddy 本地会话正文合并、workbuddy.db / 旧版 vscdb 重映射与置顶任务合并。
func TransferLocalSessions(
	configDir, electronDir string,
	extensionDataDirs []string,
	sourceUID, sourceEnterpriseID string,
	targetUID, targetEnterpriseID string,
	backupRoot string,
) (SessionTransferReport, error) {
	if err := validateSessionUID(sourceUID); err != nil {
		return SessionTransferReport{}, err
	}
	if err := validateSessionUID(targetUID); err != nil {
		return SessionTransferReport{}, err
	}
	if sourceUID == targetUID {
		return SessionTransferReport{}, nil
	}
	wbSessionTransferM.Lock()
	defer wbSessionTransferM.Unlock()

	if err := rejectSymlink(configDir); err != nil {
		return SessionTransferReport{}, err
	}
	var rep SessionTransferReport
	for _, extDir := range extensionDataDirs {
		if st, err := os.Stat(filepath.Join(extDir, sourceUID)); err == nil && st.IsDir() {
			added, replaced, scanned, sErr := syncWBExtensionHistory(extDir, sourceUID, targetUID, filepath.Join(backupRoot, "ext"))
			if sErr != nil {
				return rep, sErr
			}
			rep.AddedConversations += added
			rep.ReplacedConversations += replaced
			rep.ScannedWorkspaces += scanned
			break
		}
	}

	wbDB := filepath.Join(configDir, "workbuddy.db")
	if hostenv.FileExistsRegular(wbDB) {
		rows, err := remapWorkBuddyDB(wbDB, sourceUID, targetUID, filepath.Join(backupRoot, "database"))
		if err != nil {
			return rep, err
		}
		rep.UpdatedSessionRows += rows
		if rebound, rErr := rebindWorkBuddyWorkspacePaths(wbDB, sourceUID, targetUID, filepath.Join(backupRoot, "workspace")); rErr == nil && rebound > 0 {
			rep.UpdatedSessionRows += rebound
		}
	}
	for _, legacyDB := range []string{
		filepath.Join(electronDir, "codebuddy-sessions.vscdb"),
		filepath.Join(configDir, "codebuddy-sessions.vscdb"),
	} {
		if hostenv.FileExistsRegular(legacyDB) {
			rows, err := remapLegacySessionsVSCDB(legacyDB, sourceUID, targetUID, filepath.Join(backupRoot, "legacy"))
			if err != nil {
				return rep, err
			}
			rep.UpdatedSessionRows += rows
			break
		}
	}
	if pins, err := transferLocalPins(configDir, sourceUID, sourceEnterpriseID, targetUID, targetEnterpriseID, filepath.Join(backupRoot, "pins")); err == nil {
		rep.AddedPins = pins
	}
	if entries, err := os.ReadDir(backupRoot); err == nil && len(entries) > 0 {
		rep.BackupDir = backupRoot
	}
	return rep, nil
}

func remapWorkBuddyDB(dbPath, sourceUID, targetUID, backupDir string) (int, error) {
	if err := rejectSymlink(dbPath); err != nil {
		return 0, err
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath)+"?_busy_timeout=5000")
	if err != nil {
		return 0, err
	}
	defer db.Close()

	cols := map[string]bool{}
	rows, err := db.Query("SELECT name FROM pragma_table_info('sessions')")
	if err != nil {
		return 0, err
	}
	for rows.Next() {
		var name string
		if rows.Scan(&name) == nil {
			cols[name] = true
		}
	}
	_ = rows.Close()
	if len(cols) == 0 {
		return 0, nil
	}
	localFilter := ""
	if cols["transport"] {
		localFilter = " AND transport = 'local'"
	}
	var hasSpaces int
	_ = db.QueryRow("SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='spaces')").Scan(&hasSpaces)

	var needSess, needSpace int
	_ = db.QueryRow("SELECT EXISTS(SELECT 1 FROM sessions WHERE user_id = ? AND user_id != ? AND (deleted_at IS NULL OR deleted_at = -1)"+localFilter+")", sourceUID, targetUID).Scan(&needSess)
	if hasSpaces == 1 {
		_ = db.QueryRow("SELECT EXISTS(SELECT 1 FROM spaces WHERE user_id = ? AND user_id != ? AND (deleted_at IS NULL OR deleted_at = -1))", sourceUID, targetUID).Scan(&needSpace)
	}
	if needSess == 0 && needSpace == 0 {
		return 0, nil
	}
	if err = copyAndVerifyBackup(dbPath, filepath.Join(backupDir, filepath.Base(dbPath))); err != nil {
		return 0, err
	}

	conn, err := db.Conn(context.Background())
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	if _, err = conn.ExecContext(context.Background(), "BEGIN IMMEDIATE"); err != nil {
		return 0, err
	}
	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
		}
	}()
	res, err := conn.ExecContext(context.Background(),
		"UPDATE sessions SET user_id = ? WHERE user_id = ? AND user_id != ? AND (deleted_at IS NULL OR deleted_at = -1)"+localFilter,
		targetUID, sourceUID, targetUID)
	if err != nil {
		return 0, err
	}
	affected, _ := res.RowsAffected()
	if hasSpaces == 1 {
		_, err = conn.ExecContext(context.Background(),
			"UPDATE spaces SET user_id = ? WHERE user_id = ? AND user_id != ? AND (deleted_at IS NULL OR deleted_at = -1)",
			targetUID, sourceUID, targetUID)
		if err != nil {
			return 0, err
		}
		if cols["space_id"] {
			_, _ = conn.ExecContext(context.Background(),
				`UPDATE sessions SET space_id = NULL
				 WHERE user_id = ? AND (deleted_at IS NULL OR deleted_at = -1)
				   AND space_id IS NOT NULL AND space_id != '-1'
				   AND NOT EXISTS (SELECT 1 FROM spaces sp WHERE sp.id = sessions.space_id AND sp.user_id = ?)`,
				targetUID, targetUID)
		}
	}
	if _, err = conn.ExecContext(context.Background(), "COMMIT"); err != nil {
		return 0, err
	}
	committed = true
	return int(affected), nil
}

func remapLegacySessionsVSCDB(dbPath, sourceUID, targetUID, backupDir string) (int, error) {
	if err := rejectSymlink(dbPath); err != nil {
		return 0, err
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath)+"?_busy_timeout=5000")
	if err != nil {
		return 0, err
	}
	defer db.Close()

	rows, err := db.Query("SELECT key, CAST(value AS TEXT) FROM ItemTable WHERE key LIKE 'session:%'")
	if err != nil {
		return 0, nil
	}
	type pair struct{ k, v string }
	var updates []pair
	for rows.Next() {
		var k, v string
		if rows.Scan(&k, &v) != nil {
			continue
		}
		var obj map[string]any
		if json.Unmarshal([]byte(v), &obj) != nil || obj == nil {
			continue
		}
		if uid, _ := obj["userId"].(string); uid == sourceUID {
			obj["userId"] = targetUID
			if enc, mErr := json.Marshal(obj); mErr == nil {
				updates = append(updates, pair{k: k, v: string(enc)})
			}
		}
	}
	_ = rows.Close()
	if len(updates) == 0 {
		return 0, nil
	}
	if err = copyAndVerifyBackup(dbPath, filepath.Join(backupDir, filepath.Base(dbPath))); err != nil {
		return 0, err
	}
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	for _, u := range updates {
		if _, err = tx.Exec("UPDATE ItemTable SET value = ? WHERE key = ?", u.v, u.k); err != nil {
			_ = tx.Rollback()
			return 0, err
		}
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return len(updates), nil
}
