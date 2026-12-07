package trae

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"mote/backend/internal/ai/hostenv"
)

const (
	traeSessionMementoKey = "memento/icube-ai-agent-storage"
	traeSessionListLimit  = 30
)

var traeSessionTransferMu sync.Mutex

// SessionTransferReport 描述 Trae workspace 会话元信息迁移结果（只读对待 SQLCipher 加密正文库）。
type SessionTransferReport struct {
	ScannedWorkspaces int
	CopiedKeys        int
	MergedKeys        int
}

func (p *Plugin) storagePathForVariant(variant string) string {
	spec := specForVariant(variant)
	baseDir := p.svc.Host.AppDataDir()
	switch runtime.GOOS {
	case "darwin":
		baseDir = filepath.Join(p.svc.Host.HomeDir(), "Library", "Application Support")
	case "linux":
		baseDir = filepath.Join(p.svc.Host.HomeDir(), ".config")
	}
	dirNames := []string{spec.DataDirName}
	switch spec.Variant {
	case VariantCN:
		dirNames = append(dirNames, "TraeWork CN", "TraeWork")
	case VariantGlobal:
		dirNames = append(dirNames, "TraeWork")
	}
	for _, dn := range dirNames {
		cand := filepath.Join(baseDir, dn, "User", "globalStorage", "storage.json")
		if hostenv.FileExistsRegular(cand) {
			return cand
		}
	}
	return filepath.Join(baseDir, spec.DataDirName, "User", "globalStorage", "storage.json")
}

// traeAppMatchesVariant 通过同目录 resources/app/product.json 校验 TraeWork 归属（CN vs Global）。
func traeAppMatchesVariant(exePath, variant string) bool {
	lowerBase := strings.ToLower(filepath.Base(exePath))
	if !strings.Contains(lowerBase, "traework") {
		return true
	}
	var prodPath string
	if strings.HasSuffix(lowerBase, ".app") {
		prodPath = filepath.Join(exePath, "Contents", "Resources", "app", "product.json")
	} else {
		prodPath = filepath.Join(filepath.Dir(exePath), "resources", "app", "product.json")
	}
	raw, err := os.ReadFile(prodPath)
	if err != nil {
		return true
	}
	var prod map[string]any
	if json.Unmarshal(raw, &prod) != nil {
		return true
	}
	hint := strings.ToLower(strings.Join([]string{
		hostenv.FirstString(prod, "nameShort", "applicationName", "dataFolderName", "urlProtocol"),
	}, " "))
	isCNProduct := strings.Contains(hint, "cn") || strings.Contains(hint, "trae.cn")
	if NormalizeVariant(variant) == VariantCN {
		return isCNProduct || !strings.Contains(hint, "trae.ai")
	}
	return !isCNProduct
}

func (p *Plugin) capturePrevTraeUID(storagePath, variant string) string {
	if !hostenv.FileExistsRegular(storagePath) {
		return ""
	}
	local, err := readTraeLocalAuth(storagePath, variant)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(local.UserID)
}

func (p *Plugin) maybeTransferSessionsOnSwitch(ctx context.Context, storagePath, sourceUID string, target Payload) (string, string) {
	cfg := p.loadSettings(ctx)
	if !cfg.ShareSessionsOnSwitch || p.svc.Host == nil {
		return "", ""
	}
	targetUID := strings.TrimSpace(target.UserID)
	if sourceUID == "" || targetUID == "" || sourceUID == targetUID {
		return "", ""
	}
	userDataDir := filepath.Dir(filepath.Dir(filepath.Dir(storagePath)))
	backupRoot := filepath.Join(p.svc.Host.Paths().BackupsDir, "session_transfer", "trae", fmt.Sprintf("%d", time.Now().UnixNano()))
	rep, err := TransferWorkspaceSessionState(userDataDir, sourceUID, targetUID, backupRoot)
	if err != nil {
		return "", "Trae 工作区会话共享失败（未影响切号）: " + err.Error()
	}
	if rep.CopiedKeys+rep.MergedKeys == 0 {
		return "", ""
	}
	return fmt.Sprintf("工作区会话(复制%d/合并%d)", rep.CopiedKeys, rep.MergedKeys), ""
}

// TransferWorkspaceSessionState 合并 Trae workspaceStorage/*/state.vscdb 的账号会话索引与 memento（限 30 条），绝不修改加密正文库。
func TransferWorkspaceSessionState(userDataDir, sourceUID, targetUID, backupRoot string) (SessionTransferReport, error) {
	if err := validateTraeUID(sourceUID); err != nil {
		return SessionTransferReport{}, err
	}
	if err := validateTraeUID(targetUID); err != nil {
		return SessionTransferReport{}, err
	}
	if sourceUID == targetUID {
		return SessionTransferReport{}, nil
	}
	traeSessionTransferMu.Lock()
	defer traeSessionTransferMu.Unlock()

	wsRoot := filepath.Join(userDataDir, "User", "workspaceStorage")
	fi, err := os.Lstat(wsRoot)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return SessionTransferReport{}, nil
		}
		return SessionTransferReport{}, err
	}
	if fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
		return SessionTransferReport{}, nil
	}
	entries, err := os.ReadDir(wsRoot)
	if err != nil {
		return SessionTransferReport{}, err
	}
	var rep SessionTransferReport
	for _, entry := range entries {
		wsPath := filepath.Join(wsRoot, entry.Name())
		lfi, lErr := os.Lstat(wsPath)
		if lErr != nil || lfi.Mode()&os.ModeSymlink != 0 || !lfi.IsDir() {
			continue
		}
		dbPath := filepath.Join(wsPath, "state.vscdb")
		dbfi, dErr := os.Lstat(dbPath)
		if dErr != nil || dbfi.Mode()&os.ModeSymlink != 0 || dbfi.IsDir() {
			continue
		}
		copied, merged, rErr := remapTraeWorkspaceDB(dbPath, sourceUID, targetUID, filepath.Join(backupRoot, entry.Name(), "state.vscdb"))
		if rErr != nil {
			return rep, rErr
		}
		rep.ScannedWorkspaces++
		rep.CopiedKeys += copied
		rep.MergedKeys += merged
	}
	return rep, nil
}

func validateTraeUID(uid string) error {
	if strings.TrimSpace(uid) == "" || strings.TrimSpace(uid) != uid || len(uid) > 256 {
		return errors.New("Trae 用户 ID 为空、过长或包含首尾空白")
	}
	for _, r := range uid {
		if r < 32 || r == 127 {
			return errors.New("Trae 用户 ID 包含非法控制字符")
		}
	}
	return nil
}

func remapTraeAccountKey(key, sourceUID, targetUID string) (string, bool) {
	if rest, ok := strings.CutPrefix(key, sourceUID); ok && strings.HasPrefix(rest, "_") {
		return targetUID + rest, true
	}
	if prefix, ok := strings.CutSuffix(key, sourceUID); ok && (strings.HasSuffix(prefix, "_") || strings.HasSuffix(prefix, "-")) {
		return prefix + targetUID, true
	}
	return "", false
}

func remapTraeWorkspaceDB(dbPath, sourceUID, targetUID, backupPath string) (copied, merged int, err error) {
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath)+"?_busy_timeout=3000")
	if err != nil {
		return 0, 0, err
	}
	defer db.Close()

	rows, err := db.Query("SELECT key, CAST(value AS TEXT) FROM ItemTable")
	if err != nil {
		return 0, 0, nil
	}
	allItems := make(map[string]string)
	for rows.Next() {
		var k, v string
		if rows.Scan(&k, &v) == nil {
			allItems[k] = v
		}
	}
	_ = rows.Close()

	type writeOp struct {
		key       string
		val       string
		overwrite bool
	}
	var ops []writeOp

	for k, srcVal := range allItems {
		dstKey, ok := remapTraeAccountKey(k, sourceUID, targetUID)
		if !ok {
			continue
		}
		dstVal, exists := allItems[dstKey]
		switch {
		case !exists:
			ops = append(ops, writeOp{key: dstKey, val: srcVal})
			copied++
		case strings.Contains(dstKey, "sessionRelation"):
			if next, changed := mergeTraeJSONObjects(srcVal, dstVal); changed {
				ops = append(ops, writeOp{key: dstKey, val: next, overwrite: true})
				merged++
			}
		case (strings.Contains(dstKey, "currentAgentData") || strings.Contains(dstKey, "AI.agent.")) && dstVal != srcVal:
			ops = append(ops, writeOp{key: dstKey, val: srcVal, overwrite: true})
			merged++
		}
	}

	srcMemKey := traeSessionMementoKey + "-" + sourceUID
	dstMemKey := traeSessionMementoKey + "-" + targetUID
	legacyMem, hasLegacy := allItems[traeSessionMementoKey]
	srcMem, hasSrc := allItems[srcMemKey]
	if !hasSrc && hasLegacy {
		srcMem, hasSrc = legacyMem, true
	}
	dstMem, hasDst := allItems[dstMemKey]
	if hasSrc {
		mergedMem, ok := mergeTraeSessionMementos(srcMem, dstMem, hasDst)
		if ok {
			if !hasDst || dstMem != mergedMem {
				ops = append(ops, writeOp{key: dstMemKey, val: mergedMem, overwrite: hasDst})
				if hasDst {
					merged++
				} else {
					copied++
				}
			}
			if !hasLegacy || legacyMem != mergedMem {
				ops = append(ops, writeOp{key: traeSessionMementoKey, val: mergedMem, overwrite: hasLegacy})
				if hasLegacy {
					merged++
				} else {
					copied++
				}
			}
		}
	}

	if len(ops) == 0 {
		return 0, 0, nil
	}
	if err = copyTraeBackup(dbPath, backupPath); err != nil {
		return 0, 0, err
	}
	tx, err := db.Begin()
	if err != nil {
		return 0, 0, err
	}
	for _, op := range ops {
		if op.overwrite {
			_, err = tx.Exec("UPDATE ItemTable SET value = ? WHERE key = ?", op.val, op.key)
		} else {
			_, err = tx.Exec("INSERT OR IGNORE INTO ItemTable(key, value) VALUES (?, ?)", op.key, op.val)
		}
		if err != nil {
			_ = tx.Rollback()
			return 0, 0, err
		}
	}
	return copied, merged, tx.Commit()
}

func mergeTraeJSONObjects(srcText, dstText string) (string, bool) {
	var src, dst map[string]any
	if json.Unmarshal([]byte(srcText), &src) != nil || json.Unmarshal([]byte(dstText), &dst) != nil || src == nil || dst == nil {
		return dstText, false
	}
	changed := false
	for k, v := range src {
		if _, exists := dst[k]; !exists {
			dst[k] = v
			changed = true
		}
	}
	if !changed {
		return dstText, false
	}
	enc, err := json.Marshal(dst)
	if err != nil {
		return dstText, false
	}
	return string(enc), true
}

func mergeTraeSessionMementos(srcText, dstText string, hasDst bool) (string, bool) {
	var srcObj map[string]any
	if json.Unmarshal([]byte(srcText), &srcObj) != nil || srcObj == nil {
		return "", false
	}
	var dstObj map[string]any
	if hasDst {
		_ = json.Unmarshal([]byte(dstText), &dstObj)
	}
	if dstObj == nil {
		dstObj = map[string]any{"list": []any{}}
	}
	seen := make(map[string]bool)
	var list []map[string]any
	appendFrom := func(obj map[string]any) {
		arr, _ := obj["list"].([]any)
		for _, el := range arr {
			m, ok := el.(map[string]any)
			if !ok {
				continue
			}
			id := strings.TrimSpace(hostenv.FirstString(m, "sessionId"))
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			list = append(list, m)
		}
	}
	appendFrom(dstObj)
	appendFrom(srcObj)
	sort.Slice(list, func(i, j int) bool {
		ti, _ := hostenv.JSONInt64Field(list[i], "updatedAt")
		tj, _ := hostenv.JSONInt64Field(list[j], "updatedAt")
		return ti > tj
	})
	if len(list) > traeSessionListLimit {
		list = list[:traeSessionListLimit]
	}
	kept := make(map[string]bool, len(list))
	for _, it := range list {
		kept[strings.TrimSpace(hostenv.FirstString(it, "sessionId"))] = true
	}
	cur := strings.TrimSpace(hostenv.FirstString(dstObj, "currentSessionId"))
	if !kept[cur] {
		cur = strings.TrimSpace(hostenv.FirstString(srcObj, "currentSessionId"))
	}
	if kept[cur] {
		dstObj["currentSessionId"] = cur
	}
	dstObj["list"] = list
	enc, err := json.Marshal(dstObj)
	if err != nil {
		return "", false
	}
	return string(enc), true
}

func copyTraeBackup(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}
