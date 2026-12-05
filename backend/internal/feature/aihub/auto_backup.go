package aihub

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"mote/backend/internal/core/persistence"
)

const moteVaultBackupFmt = "mote-aihub-vault-v1"

type vaultAIHubEnvelope struct {
	Format       string         `json:"format"`
	Cipher       string         `json:"cipher"`
	AccountCount int            `json:"accountCount"`
	Platforms    map[string]int `json:"platforms,omitempty"`
	Ciphertext   string         `json:"ciphertext"`
	ExportedAt   string         `json:"exportedAt"`
}

// BackupDir 返回 AI 额度中心托管备份目录。
func (r *Runtime) BackupDir() string {
	base := strings.TrimSpace(r.paths.BackupsDir)
	if base == "" {
		base = filepath.Join(nonEmptyOr(r.paths.DataDir, r.homeDir), "backups")
	}
	return filepath.Join(base, "aihub")
}

// CreateManagedBackup 立即创建一份加密本地托管备份（仅支持本机密钥库 vault 或主密码 encrypted，绝不降级明文）。
func (r *Runtime) CreateManagedBackup(ctx context.Context, trigger, format, passphrase string) (AutoBackupEntry, error) {
	dir := r.BackupDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return AutoBackupEntry{}, fmt.Errorf("创建备份目录失败: %w", err)
	}
	trig := strings.ToLower(strings.TrimSpace(trigger))
	if trig == "" {
		trig = "manual"
	}
	fmtMode := strings.ToLower(strings.TrimSpace(format))
	if fmtMode == "" {
		r.mu.RLock()
		fmtMode = nonEmptyOr(r.state.Settings.AutoBackup.Format, "vault")
		r.mu.RUnlock()
	}
	if fmtMode == "cockpit_zip" || fmtMode == "cockpit_json" {
		return AutoBackupEntry{}, errors.New("为防止凭据明文泄露，托管备份已移除明文格式，请使用本机密钥库加密 (vault) 或主密码加密 (encrypted)")
	}

	stamp := time.Now().Format("2006-01-02_15-04-05")
	var fullPath string
	var accountCount int

	switch fmtMode {
	case "encrypted":
		if strings.TrimSpace(passphrase) == "" {
			return AutoBackupEntry{}, errors.New("主密码加密备份必须设置主密码，拒绝降级为明文备份")
		}
		fileName := fmt.Sprintf("mote_%s_backup_encrypted_%s.json", trig, stamp)
		fullPath = filepath.Join(dir, fileName)
		res, err := r.ExportData(ExportDataInput{
			Mode:       "encrypted",
			Platform:   "all",
			Passphrase: passphrase,
			SavePath:   fullPath,
		})
		if err != nil {
			return AutoBackupEntry{}, err
		}
		accountCount = res.AccountCount

	case "vault":
		if r.vault == nil {
			return AutoBackupEntry{}, errors.New("本机加密密钥库未就绪，拒绝写入明文备份")
		}
		codexItems, agItems, wbItems, groups := r.collectCockpitExportData("all", nil)
		traeItems, qoderItems, kiroItems, cursorItems := r.collectNewPlatformCockpitItems("all", nil)
		totalCnt := len(codexItems) + len(agItems) + len(wbItems) + len(traeItems) + len(qoderItems) + len(kiroItems) + len(cursorItems)
		if totalCnt == 0 {
			return AutoBackupEntry{}, errors.New("当前没有可备份的账号")
		}
		bundle := r.buildCockpitDataTransferBundleAll(codexItems, agItems, wbItems, traeItems, qoderItems, kiroItems, cursorItems, groups)
		plain, err := json.Marshal(bundle)
		if err != nil {
			return AutoBackupEntry{}, err
		}
		sealed, err := r.vault.Seal(string(plain))
		if err != nil {
			return AutoBackupEntry{}, fmt.Errorf("本机密钥库加密备份失败: %w", err)
		}
		plats := map[string]int{}
		if len(codexItems) > 0 {
			plats[PlatformCodex] = len(codexItems)
		}
		if len(agItems) > 0 {
			plats[PlatformAntigravity] = len(agItems)
		}
		if len(wbItems) > 0 {
			plats[PlatformWorkBuddy] = len(wbItems)
		}
		if len(traeItems) > 0 {
			plats[PlatformTrae] = len(traeItems)
		}
		if len(qoderItems) > 0 {
			plats[PlatformQoder] = len(qoderItems)
		}
		if len(kiroItems) > 0 {
			plats[PlatformKiro] = len(kiroItems)
		}
		if len(cursorItems) > 0 {
			plats[PlatformCursor] = len(cursorItems)
		}
		env := vaultAIHubEnvelope{
			Format:       moteVaultBackupFmt,
			Cipher:       "AES-256-GCM-LOCAL-VAULT",
			AccountCount: totalCnt,
			Platforms:    plats,
			Ciphertext:   sealed,
			ExportedAt:   time.Now().UTC().Format(time.RFC3339),
		}
		encoded, err := json.MarshalIndent(env, "", "  ")
		if err != nil {
			return AutoBackupEntry{}, err
		}
		fileName := fmt.Sprintf("mote_%s_backup_vault_%s.json", trig, stamp)
		fullPath = filepath.Join(dir, fileName)
		if err = persistence.AtomicWriteFile(fullPath, append(encoded, '\n'), 0o600); err != nil {
			return AutoBackupEntry{}, err
		}
		accountCount = totalCnt

	default:
		return AutoBackupEntry{}, fmt.Errorf("不支持的备份格式: %s", fmtMode)
	}

	nowMs := time.Now().UnixMilli()
	r.mu.Lock()
	r.state.Settings.AutoBackup.LastBackupAt = nowMs
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()

	_, _ = r.CleanupManagedBackups()
	r.broadcastSnapshot()
	entry := inspectBackupFileEntry(fullPath)
	if entry.AccountCount == 0 {
		entry.AccountCount = accountCount
	}
	return entry, nil
}

// ListManagedBackups 列出全部本地托管备份文件（按创建时间倒序）。
func (r *Runtime) ListManagedBackups() ([]AutoBackupEntry, error) {
	dir := r.BackupDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []AutoBackupEntry{}, nil
		}
		return nil, err
	}
	out := make([]AutoBackupEntry, 0, len(entries))
	for _, de := range entries {
		if de.IsDir() {
			continue
		}
		name := de.Name()
		lower := strings.ToLower(name)
		if !strings.HasSuffix(lower, ".zip") && !strings.HasSuffix(lower, ".json") {
			continue
		}
		out = append(out, inspectBackupFileEntry(filepath.Join(dir, name)))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt != out[j].CreatedAt {
			return out[i].CreatedAt > out[j].CreatedAt
		}
		return out[i].FileName > out[j].FileName
	})
	return out, nil
}

// DeleteManagedBackup 安全删除备份目录中的单个文件（防止路径穿越）。
func (r *Runtime) DeleteManagedBackup(fileName string) error {
	cleanName := filepath.Base(strings.TrimSpace(fileName))
	if cleanName == "" || cleanName == "." || cleanName == ".." || strings.ContainsAny(cleanName, `/\`) {
		return fmt.Errorf("无效的备份文件名")
	}
	target := filepath.Join(r.BackupDir(), cleanName)
	if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// CleanupManagedBackups 按保留天数与最大份数策略清理过期备份，返回清理数量。
func (r *Runtime) CleanupManagedBackups() (int, error) {
	r.mu.RLock()
	retDays := r.state.Settings.AutoBackup.RetentionDays
	maxCnt := r.state.Settings.AutoBackup.MaxCount
	r.mu.RUnlock()
	if retDays <= 0 {
		retDays = 15
	}
	if maxCnt <= 0 {
		maxCnt = 20
	}
	list, err := r.ListManagedBackups()
	if err != nil {
		return 0, err
	}
	cutoff := time.Now().Add(-time.Duration(retDays) * 24 * time.Hour).UnixMilli()
	removed := 0
	for i, item := range list {
		expired := item.CreatedAt < cutoff
		overflow := i >= maxCnt
		if expired || overflow {
			if os.Remove(item.FilePath) == nil {
				removed++
			}
		}
	}
	return removed, nil
}

func inspectBackupFileEntry(fullPath string) AutoBackupEntry {
	info, err := os.Stat(fullPath)
	entry := AutoBackupEntry{
		FileName: filepath.Base(fullPath),
		FilePath: fullPath,
		Trigger:  "manual",
		Format:   "json",
	}
	if err == nil {
		entry.SizeBytes = info.Size()
		entry.CreatedAt = info.ModTime().UnixMilli()
	}
	lower := strings.ToLower(entry.FileName)
	if strings.Contains(lower, "_auto_") {
		entry.Trigger = "auto"
	} else if strings.Contains(lower, "_guard_") {
		entry.Trigger = "guard"
	}
	if strings.HasSuffix(lower, ".zip") {
		entry.Format = "cockpit_zip"
		readZipBackupMeta(fullPath, &entry)
		return entry
	}
	if raw, rErr := os.ReadFile(fullPath); rErr == nil {
		var probe struct {
			Format       string         `json:"format"`
			AccountCount int            `json:"accountCount"`
			Platforms    map[string]int `json:"platforms"`
			Accounts     struct {
				Summary struct {
					AccountCount int `json:"account_count"`
				} `json:"summary"`
			} `json:"accounts"`
		}
		if json.Unmarshal(raw, &probe) == nil {
			switch probe.Format {
			case moteVaultBackupFmt:
				entry.Format = "vault"
				entry.AccountCount = probe.AccountCount
				entry.Platforms = probe.Platforms
			case moteEncExportFmt:
				entry.Format = "encrypted"
			default:
				entry.AccountCount = probe.Accounts.Summary.AccountCount
			}
		}
	}
	return entry
}

func readZipBackupMeta(zipPath string, entry *AutoBackupEntry) {
	rc, err := zip.OpenReader(zipPath)
	if err != nil {
		return
	}
	defer rc.Close()
	for _, f := range rc.File {
		if strings.ToLower(filepath.ToSlash(f.Name)) != "manifest.json" {
			continue
		}
		r, oErr := f.Open()
		if oErr != nil {
			return
		}
		raw, _ := io.ReadAll(io.LimitReader(r, 256*1024))
		_ = r.Close()
		var man struct {
			Platforms []struct {
				Platform     string `json:"platform"`
				AccountCount int    `json:"account_count"`
			} `json:"platforms"`
		}
		if json.Unmarshal(raw, &man) == nil {
			plats := make(map[string]int, len(man.Platforms))
			total := 0
			for _, p := range man.Platforms {
				plats[p.Platform] = p.AccountCount
				total += p.AccountCount
			}
			entry.Platforms = plats
			entry.AccountCount = total
		}
		return
	}
}

func (r *Runtime) startAutoBackupLoop() {
	r.bgWG.Add(1)
	go func() {
		defer r.bgWG.Done()
		for {
			r.mu.RLock()
			cfg := r.state.Settings.AutoBackup
			total := len(r.state.CodexAccounts) + len(r.state.AntigravityAccounts) + len(r.state.WorkBuddyAccounts)
			r.mu.RUnlock()

			if !cfg.Enabled || total == 0 {
				select {
				case <-r.bgCtx.Done():
					return
				case <-r.backupWake:
					continue
				}
			}
			interval := time.Duration(maxInt(1, cfg.IntervalHours)) * time.Hour
			nextAt := time.UnixMilli(cfg.LastBackupAt).Add(interval)
			wait := time.Until(nextAt)
			if cfg.LastBackupAt <= 0 || wait < 0 {
				wait = 30 * time.Second
			}
			timer := time.NewTimer(wait)
			select {
			case <-r.bgCtx.Done():
				timer.Stop()
				return
			case <-r.backupWake:
				timer.Stop()
				continue
			case <-timer.C:
				ctx, cancel := context.WithTimeout(r.bgCtx, 30*time.Second)
				_, _ = r.CreateManagedBackup(ctx, "auto", "vault", "")
				cancel()
			}
		}
	}()
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (r *Runtime) buildCockpitAccountTransferBundle(codexItems, agItems, wbItems []any) map[string]any {
	if codexItems == nil {
		codexItems = []any{}
	}
	if agItems == nil {
		agItems = []any{}
	}
	if wbItems == nil {
		wbItems = []any{}
	}
	return map[string]any{
		"schema":      "cockpit-tools.account-transfer",
		"version":     1,
		"exported_at": time.Now().UTC().Format(time.RFC3339Nano),
		"summary": map[string]any{
			"platform_count": 3,
			"account_count":  len(codexItems) + len(agItems) + len(wbItems),
		},
		"platforms": map[string]any{
			"codex":       map[string]any{"account_count": len(codexItems), "exported_data": codexItems},
			"antigravity": map[string]any{"account_count": len(agItems), "exported_data": agItems},
			"workbuddy":   map[string]any{"account_count": len(wbItems), "exported_data": wbItems},
		},
	}
}

func (r *Runtime) buildCockpitDataTransferBundle(codexItems, agItems, wbItems []any, groups []AccountGroup) map[string]any {
	r.mu.RLock()
	codexByGroup := map[string][]map[string]any{}
	for _, a := range r.state.CodexAccounts {
		if a.GroupID != "" {
			codexByGroup[a.GroupID] = append(codexByGroup[a.GroupID], map[string]any{"platform": "codex", "email": a.Email, "accountId": a.AccountID})
		}
	}
	agByGroup := map[string][]map[string]any{}
	for _, a := range r.state.AntigravityAccounts {
		if a.GroupID != "" {
			agByGroup[a.GroupID] = append(agByGroup[a.GroupID], map[string]any{"platform": "antigravity", "email": a.Email})
		}
	}
	wbByGroup := map[string][]map[string]any{}
	for _, a := range r.state.WorkBuddyAccounts {
		if a.GroupID != "" {
			wbByGroup[a.GroupID] = append(wbByGroup[a.GroupID], map[string]any{"platform": "workbuddy", "email": a.Email, "uid": a.UID})
		}
	}
	r.mu.RUnlock()

	var agGroups, codexGroups, wbGroups []map[string]any
	for _, g := range groups {
		var refs []map[string]any
		switch g.Platform {
		case PlatformAntigravity:
			refs = agByGroup[g.ID]
			if refs == nil {
				refs = []map[string]any{}
			}
			agGroups = append(agGroups, map[string]any{"id": g.ID, "name": g.Name, "createdAt": g.CreatedAt, "accountRefs": refs})
		case PlatformCodex:
			refs = codexByGroup[g.ID]
			if refs == nil {
				refs = []map[string]any{}
			}
			codexGroups = append(codexGroups, map[string]any{"id": g.ID, "name": g.Name, "createdAt": g.CreatedAt, "accountRefs": refs})
		case PlatformWorkBuddy:
			refs = wbByGroup[g.ID]
			if refs == nil {
				refs = []map[string]any{}
			}
			wbGroups = append(wbGroups, map[string]any{"id": g.ID, "name": g.Name, "createdAt": g.CreatedAt, "accountRefs": refs})
		}
	}
	if agGroups == nil {
		agGroups = []map[string]any{}
	}
	if codexGroups == nil {
		codexGroups = []map[string]any{}
	}
	if wbGroups == nil {
		wbGroups = []map[string]any{}
	}

	nowStr := time.Now().UTC().Format(time.RFC3339Nano)
	return map[string]any{
		"schema":      "cockpit-tools.data-transfer",
		"version":     1,
		"exported_at": nowStr,
		"sections":    map[string]bool{"accounts": true, "config": true},
		"accounts":    r.buildCockpitAccountTransferBundle(codexItems, agItems, wbItems),
		"config": map[string]any{
			"account_groups":          agGroups,
			"codex_account_groups":    codexGroups,
			"platform_account_groups": map[string]any{"workbuddy": wbGroups},
		},
	}
}

func (r *Runtime) buildCockpitDataTransferBundleAll(codexItems, agItems, wbItems, traeItems, qoderItems, kiroItems, cursorItems []any, groups []AccountGroup) map[string]any {
	base := r.buildCockpitDataTransferBundle(codexItems, agItems, wbItems, groups)
	base["accounts"] = r.buildCockpitAccountTransferBundleAll(codexItems, agItems, wbItems, traeItems, qoderItems, kiroItems, cursorItems)
	return base
}
