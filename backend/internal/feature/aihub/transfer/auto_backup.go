package transfer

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
	"mote/backend/internal/feature/aihub/model"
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
func (s *Service) BackupDir() string {
	base := strings.TrimSpace(s.env.Paths.BackupsDir)
	if base == "" {
		base = filepath.Join(model.NonEmptyOr(s.env.Paths.DataDir, s.env.HomeDir), "backups")
	}
	return filepath.Join(base, "aihub")
}

// CreateManagedBackup 立即创建一份加密本地托管备份（仅支持本机密钥库 vault 或主密码 encrypted，绝不降级明文）。
func (s *Service) CreateManagedBackup(ctx context.Context, trigger, format, passphrase string) (model.AutoBackupEntry, error) {
	dir := s.BackupDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return model.AutoBackupEntry{}, fmt.Errorf("创建备份目录失败: %w", err)
	}
	trig := strings.ToLower(strings.TrimSpace(trigger))
	if trig == "" {
		trig = "manual"
	}
	fmtMode := strings.ToLower(strings.TrimSpace(format))
	if fmtMode == "" {
		s.repo.RLock()
		fmtMode = model.NonEmptyOr(s.repo.StateLocked().Settings.AutoBackup.Format, "vault")
		s.repo.RUnlock()
	}
	if fmtMode == "cockpit_zip" || fmtMode == "cockpit_json" {
		return model.AutoBackupEntry{}, errors.New("为防止凭据明文泄露，托管备份已移除明文格式，请使用本机密钥库加密 (vault) 或主密码加密 (encrypted)")
	}

	stamp := time.Now().Format("2006-01-02_15-04-05")
	var fullPath string
	var accountCount int

	switch fmtMode {
	case "encrypted":
		if strings.TrimSpace(passphrase) == "" {
			return model.AutoBackupEntry{}, errors.New("主密码加密备份必须设置主密码，拒绝降级为明文备份")
		}
		fileName := fmt.Sprintf("mote_%s_backup_encrypted_%s.json", trig, stamp)
		fullPath = filepath.Join(dir, fileName)
		res, err := s.ExportData(ExportDataInput{
			Mode:       "encrypted",
			Platform:   "all",
			Passphrase: passphrase,
			SavePath:   fullPath,
		})
		if err != nil {
			return model.AutoBackupEntry{}, err
		}
		accountCount = res.AccountCount

	case "vault":
		if s.env.Vault == nil {
			return model.AutoBackupEntry{}, errors.New("本机加密密钥库未就绪，拒绝写入明文备份")
		}
		codexItems, agItems, wbItems, groups := s.collectCockpitExportData("all", nil)
		traeItems, qoderItems, kiroItems, cursorItems := s.collectNewPlatformCockpitItems("all", nil)
		totalCnt := len(codexItems) + len(agItems) + len(wbItems) + len(traeItems) + len(qoderItems) + len(kiroItems) + len(cursorItems)
		if totalCnt == 0 {
			return model.AutoBackupEntry{}, errors.New("当前没有可备份的账号")
		}
		bundle := s.buildCockpitDataTransferBundleAll(codexItems, agItems, wbItems, traeItems, qoderItems, kiroItems, cursorItems, groups)
		plain, err := json.Marshal(bundle)
		if err != nil {
			return model.AutoBackupEntry{}, err
		}
		sealed, err := s.env.Vault.Seal(string(plain))
		if err != nil {
			return model.AutoBackupEntry{}, fmt.Errorf("本机密钥库加密备份失败: %w", err)
		}
		plats := map[string]int{}
		if len(codexItems) > 0 {
			plats[model.PlatformCodex] = len(codexItems)
		}
		if len(agItems) > 0 {
			plats[model.PlatformAntigravity] = len(agItems)
		}
		if len(wbItems) > 0 {
			plats[model.PlatformWorkBuddy] = len(wbItems)
		}
		if len(traeItems) > 0 {
			plats[model.PlatformTrae] = len(traeItems)
		}
		if len(qoderItems) > 0 {
			plats[model.PlatformQoder] = len(qoderItems)
		}
		if len(kiroItems) > 0 {
			plats[model.PlatformKiro] = len(kiroItems)
		}
		if len(cursorItems) > 0 {
			plats[model.PlatformCursor] = len(cursorItems)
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
			return model.AutoBackupEntry{}, err
		}
		fileName := fmt.Sprintf("mote_%s_backup_vault_%s.json", trig, stamp)
		fullPath = filepath.Join(dir, fileName)
		if err = persistence.AtomicWriteFile(fullPath, append(encoded, '\n'), 0o600); err != nil {
			return model.AutoBackupEntry{}, err
		}
		accountCount = totalCnt

	default:
		return model.AutoBackupEntry{}, fmt.Errorf("不支持的备份格式: %s", fmtMode)
	}

	nowMs := time.Now().UnixMilli()
	s.repo.Lock()
	s.repo.StateLocked().Settings.AutoBackup.LastBackupAt = nowMs
	_ = s.repo.SaveLocked(ctx)
	s.repo.Unlock()

	_, _ = s.CleanupManagedBackups()
	s.host.BroadcastLatestSnapshot()
	entry := inspectBackupFileEntry(fullPath)
	if entry.AccountCount == 0 {
		entry.AccountCount = accountCount
	}
	return entry, nil
}

// ListManagedBackups 列出全部本地托管备份文件（按创建时间倒序）。
func (s *Service) ListManagedBackups() ([]model.AutoBackupEntry, error) {
	dir := s.BackupDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []model.AutoBackupEntry{}, nil
		}
		return nil, err
	}
	out := make([]model.AutoBackupEntry, 0, len(entries))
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
func (s *Service) DeleteManagedBackup(fileName string) error {
	cleanName := filepath.Base(strings.TrimSpace(fileName))
	if cleanName == "" || cleanName == "." || cleanName == ".." || strings.ContainsAny(cleanName, `/\`) {
		return fmt.Errorf("无效的备份文件名")
	}
	target := filepath.Join(s.BackupDir(), cleanName)
	if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// CleanupManagedBackups 按保留天数与最大份数策略清理过期备份，返回清理数量。
func (s *Service) CleanupManagedBackups() (int, error) {
	s.repo.RLock()
	retDays := s.repo.StateLocked().Settings.AutoBackup.RetentionDays
	maxCnt := s.repo.StateLocked().Settings.AutoBackup.MaxCount
	s.repo.RUnlock()
	if retDays <= 0 {
		retDays = 15
	}
	if maxCnt <= 0 {
		maxCnt = 20
	}
	list, err := s.ListManagedBackups()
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

func inspectBackupFileEntry(fullPath string) model.AutoBackupEntry {
	info, err := os.Stat(fullPath)
	entry := model.AutoBackupEntry{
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

func readZipBackupMeta(zipPath string, entry *model.AutoBackupEntry) {
	rc, err := zip.OpenReader(zipPath)
	if err != nil {
		return
	}
	defer rc.Close()
	for _, f := range rc.File {
		if strings.ToLower(filepath.ToSlash(f.Name)) != "manifest.json" {
			continue
		}
		zr, oErr := f.Open()
		if oErr != nil {
			return
		}
		raw, _ := io.ReadAll(io.LimitReader(zr, 256*1024))
		_ = zr.Close()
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

func (s *Service) startAutoBackupLoop() {
	s.bgWG.Add(1)
	go func() {
		defer s.bgWG.Done()
		for {
			s.repo.RLock()
			cfg := s.repo.StateLocked().Settings.AutoBackup
			total := len(s.repo.StateLocked().CodexAccounts) + len(s.repo.StateLocked().AntigravityAccounts) + len(s.repo.StateLocked().WorkBuddyAccounts)
			s.repo.RUnlock()

			if !cfg.Enabled || total == 0 {
				select {
				case <-s.bgCtx.Done():
					return
				case <-s.backupWake:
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
			case <-s.bgCtx.Done():
				timer.Stop()
				return
			case <-s.backupWake:
				timer.Stop()
				continue
			case <-timer.C:
				ctx, cancel := context.WithTimeout(s.bgCtx, 30*time.Second)
				_, _ = s.CreateManagedBackup(ctx, "auto", "vault", "")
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

func (s *Service) buildCockpitAccountTransferBundle(codexItems, agItems, wbItems []any) map[string]any {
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

func (s *Service) buildCockpitDataTransferBundle(codexItems, agItems, wbItems []any, groups []model.AccountGroup) map[string]any {
	s.repo.RLock()
	codexByGroup := map[string][]map[string]any{}
	for _, a := range s.repo.StateLocked().CodexAccounts {
		if a.GroupID != "" {
			codexByGroup[a.GroupID] = append(codexByGroup[a.GroupID], map[string]any{"platform": "codex", "email": a.Email, "accountId": a.AccountID})
		}
	}
	agByGroup := map[string][]map[string]any{}
	for _, a := range s.repo.StateLocked().AntigravityAccounts {
		if a.GroupID != "" {
			agByGroup[a.GroupID] = append(agByGroup[a.GroupID], map[string]any{"platform": "antigravity", "email": a.Email})
		}
	}
	wbByGroup := map[string][]map[string]any{}
	for _, a := range s.repo.StateLocked().WorkBuddyAccounts {
		if a.GroupID != "" {
			wbByGroup[a.GroupID] = append(wbByGroup[a.GroupID], map[string]any{"platform": "workbuddy", "email": a.Email, "uid": a.UID})
		}
	}
	s.repo.RUnlock()

	var agGroups, codexGroups, wbGroups []map[string]any
	for _, g := range groups {
		var refs []map[string]any
		switch g.Platform {
		case model.PlatformAntigravity:
			refs = agByGroup[g.ID]
			if refs == nil {
				refs = []map[string]any{}
			}
			agGroups = append(agGroups, map[string]any{"id": g.ID, "name": g.Name, "createdAt": g.CreatedAt, "accountRefs": refs})
		case model.PlatformCodex:
			refs = codexByGroup[g.ID]
			if refs == nil {
				refs = []map[string]any{}
			}
			codexGroups = append(codexGroups, map[string]any{"id": g.ID, "name": g.Name, "createdAt": g.CreatedAt, "accountRefs": refs})
		case model.PlatformWorkBuddy:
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
		"accounts":    s.buildCockpitAccountTransferBundle(codexItems, agItems, wbItems),
		"config": map[string]any{
			"account_groups":          agGroups,
			"codex_account_groups":    codexGroups,
			"platform_account_groups": map[string]any{"workbuddy": wbGroups},
		},
	}
}

func (s *Service) buildCockpitDataTransferBundleAll(codexItems, agItems, wbItems, traeItems, qoderItems, kiroItems, cursorItems []any, groups []model.AccountGroup) map[string]any {
	base := s.buildCockpitDataTransferBundle(codexItems, agItems, wbItems, groups)
	base["accounts"] = s.buildCockpitAccountTransferBundleAll(codexItems, agItems, wbItems, traeItems, qoderItems, kiroItems, cursorItems)
	return base
}
