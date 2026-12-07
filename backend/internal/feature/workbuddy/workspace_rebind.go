package workbuddy

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func (p *Plugin) electronDataDirForPartition(partition string) string {
	if p.svc.Host == nil {
		return ""
	}
	dirName := "WorkBuddy"
	if NormalizePartition(partition) == PartitionGlobal {
		dirName = "WorkBuddy AI"
	}
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(p.svc.Host.HomeDir(), "Library", "Application Support", dirName)
	case "linux":
		return filepath.Join(p.svc.Host.HomeDir(), ".config", dirName)
	default:
		return filepath.Join(p.svc.Host.AppDataDir(), dirName)
	}
}

// copyAndVerifyBackup 在写库前执行落盘备份并校验备份文件非空且与源文件大小一致（#3386）。
func copyAndVerifyBackup(srcPath, dstPath string) error {
	srcInfo, err := os.Stat(srcPath)
	if err != nil {
		return err
	}
	if err := copyFileBackup(srcPath, dstPath); err != nil {
		return err
	}
	dstInfo, err := os.Stat(dstPath)
	if err != nil {
		return fmt.Errorf("备份文件写入后校验失败: %w", err)
	}
	if !dstInfo.Mode().IsRegular() || dstInfo.Size() != srcInfo.Size() {
		return fmt.Errorf("备份文件大小校验不匹配 (src=%d, dst=%d)", srcInfo.Size(), dstInfo.Size())
	}
	return nil
}

// rebindWorkBuddyWorkspacePaths 在切号会话共享后，重定位 workbuddy.db 中引用旧账号 UID 作用域的工作区路径（#3364/#3373/#3374）。
func rebindWorkBuddyWorkspacePaths(dbPath, sourceUID, targetUID, backupDir string) (int, error) {
	if err := rejectSymlink(dbPath); err != nil {
		return 0, err
	}
	if sourceUID == "" || targetUID == "" || sourceUID == targetUID {
		return 0, nil
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath)+"?_busy_timeout=5000")
	if err != nil {
		return 0, err
	}
	defer db.Close()

	type tableTarget struct {
		table   string
		idCol   string
		pathCol string
	}
	var targets []tableTarget
	for _, tbl := range []string{"sessions", "spaces"} {
		cols := map[string]bool{}
		rows, qErr := db.Query("SELECT name FROM pragma_table_info('" + tbl + "')")
		if qErr != nil {
			continue
		}
		for rows.Next() {
			var name string
			if rows.Scan(&name) == nil {
				cols[name] = true
			}
		}
		_ = rows.Close()
		if !cols["id"] {
			continue
		}
		for _, col := range []string{"workspace_path", "work_dir", "cwd", "root_path"} {
			if cols[col] {
				targets = append(targets, tableTarget{table: tbl, idCol: "id", pathCol: col})
			}
		}
	}
	if len(targets) == 0 {
		return 0, nil
	}

	type pendingUpdate struct {
		table   string
		pathCol string
		rowID   string
		nextVal string
	}
	var updates []pendingUpdate
	for _, tgt := range targets {
		q := fmt.Sprintf("SELECT %s, %s FROM %s WHERE %s IS NOT NULL AND %s != ''", tgt.idCol, tgt.pathCol, tgt.table, tgt.pathCol, tgt.pathCol)
		rows, qErr := db.Query(q)
		if qErr != nil {
			continue
		}
		for rows.Next() {
			var id, rawPath string
			if rows.Scan(&id, &rawPath) != nil {
				continue
			}
			relocated, changed := relocateUIDScopedWorkspacePath(rawPath, sourceUID, targetUID)
			if changed {
				updates = append(updates, pendingUpdate{table: tgt.table, pathCol: tgt.pathCol, rowID: id, nextVal: relocated})
			}
		}
		_ = rows.Close()
	}
	if len(updates) == 0 {
		return 0, nil
	}
	if err := copyAndVerifyBackup(dbPath, filepath.Join(backupDir, filepath.Base(dbPath))); err != nil {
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
	total := 0
	for _, u := range updates {
		stmt := fmt.Sprintf("UPDATE %s SET %s = ? WHERE id = ?", u.table, u.pathCol)
		if res, eErr := conn.ExecContext(context.Background(), stmt, u.nextVal, u.rowID); eErr == nil {
			if n, _ := res.RowsAffected(); n > 0 {
				total += int(n)
			}
		}
	}
	if _, err = conn.ExecContext(context.Background(), "COMMIT"); err != nil {
		return 0, err
	}
	committed = true
	return total, nil
}

func relocateUIDScopedWorkspacePath(rawPath, sourceUID, targetUID string) (string, bool) {
	if rawPath == "" || sourceUID == "" || targetUID == "" {
		return rawPath, false
	}
	for _, sep := range []string{"/", `\`} {
		token := sep + sourceUID + sep
		if strings.Contains(rawPath, token) {
			return strings.ReplaceAll(rawPath, token, sep+targetUID+sep), true
		}
		suffix := sep + sourceUID
		if strings.HasSuffix(rawPath, suffix) {
			return strings.TrimSuffix(rawPath, suffix) + sep + targetUID, true
		}
	}
	return rawPath, false
}
