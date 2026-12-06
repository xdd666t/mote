package automation

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"mote/backend/internal/core/persistence"
	"mote/backend/internal/feature/aihub/model"
)

const maxSwitchSnapshots = 20

type switchSnapshotManifest struct {
	ID        string               `json:"id"`
	Platform  string               `json:"platform"`
	CreatedAt int64                `json:"createdAt"`
	Files     []switchSnapshotFile `json:"files,omitempty"`
	WinCreds  []switchSnapshotCred `json:"winCreds,omitempty"`
}

type switchSnapshotFile struct {
	TargetPath string `json:"targetPath"`
	BackupName string `json:"backupName"`
	Existed    bool   `json:"existed"`
	Encrypted  bool   `json:"encrypted,omitempty"`
}

type switchSnapshotCred struct {
	Target     string `json:"target"`
	UserName   string `json:"userName"`
	Existed    bool   `json:"existed"`
	BlobSealed string `json:"blobSealed,omitempty"`
	BlobB64    string `json:"blobB64,omitempty"` // 仅用于兼容回滚旧版历史快照，写入时永不使用
}

func (c *Coordinator) switchSnapshotsDir() string {
	base := model.NonEmptyOr(c.env.Paths.DataDir, c.env.HomeDir)
	return filepath.Join(base, "aihub_switch_snapshots")
}

// captureSwitchSnapshot 在切号覆盖本机文件前留存 AES-256-GCM 加密快照，严禁明文或裸 Base64 落盘。
func (c *Coordinator) captureSwitchSnapshot(platformID string, filePaths []string, winCredTargets [][2]string) string {
	if c.env.Vault == nil {
		return ""
	}
	snapID := fmt.Sprintf("sw_%s_%d_%s", platformID, time.Now().Unix(), model.RandomHex(4))
	snapDir := filepath.Join(c.switchSnapshotsDir(), snapID)
	if err := os.MkdirAll(snapDir, 0o700); err != nil {
		return ""
	}
	man := switchSnapshotManifest{
		ID:        snapID,
		Platform:  platformID,
		CreatedAt: time.Now().UnixMilli(),
	}
	for i, fp := range filePaths {
		if strings.TrimSpace(fp) == "" {
			continue
		}
		raw, err := os.ReadFile(fp)
		if err != nil {
			man.Files = append(man.Files, switchSnapshotFile{TargetPath: fp, Existed: false})
			continue
		}
		sealed, sealErr := c.env.Vault.Seal(base64.StdEncoding.EncodeToString(raw))
		if sealErr != nil {
			continue
		}
		bName := fmt.Sprintf("file_%d.enc", i)
		if persistence.AtomicWriteFile(filepath.Join(snapDir, bName), []byte(sealed), 0o600) == nil {
			man.Files = append(man.Files, switchSnapshotFile{
				TargetPath: fp,
				BackupName: bName,
				Existed:    true,
				Encrypted:  true,
			})
		}
	}
	for _, pair := range winCredTargets {
		target, user := pair[0], pair[1]
		if target == "" {
			continue
		}
		raw, found, err := c.host.ReadWinCred(target)
		if err != nil || !found {
			man.WinCreds = append(man.WinCreds, switchSnapshotCred{Target: target, UserName: user, Existed: false})
			continue
		}
		sealed, sealErr := c.env.Vault.Seal(base64.StdEncoding.EncodeToString(raw))
		if sealErr != nil {
			continue
		}
		man.WinCreds = append(man.WinCreds, switchSnapshotCred{
			Target:     target,
			UserName:   user,
			Existed:    true,
			BlobSealed: sealed,
		})
	}
	encoded, err := json.MarshalIndent(man, "", "  ")
	if err != nil {
		return ""
	}
	if persistence.AtomicWriteFile(filepath.Join(snapDir, "manifest.json"), encoded, 0o600) != nil {
		return ""
	}
	c.pruneSwitchSnapshots()
	return snapID
}

func (c *Coordinator) pruneSwitchSnapshots() {
	dir := c.switchSnapshotsDir()
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) <= maxSwitchSnapshots {
		return
	}
	type item struct {
		name string
		mod  time.Time
	}
	var list []item
	for _, de := range entries {
		if !de.IsDir() {
			continue
		}
		info, iErr := de.Info()
		if iErr != nil {
			continue
		}
		list = append(list, item{name: de.Name(), mod: info.ModTime()})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].mod.After(list[j].mod) })
	for i := maxSwitchSnapshots; i < len(list); i++ {
		_ = os.RemoveAll(filepath.Join(dir, list[i].name))
	}
}

func (c *Coordinator) recordSwitchHistory(ctx context.Context, entry model.SwitchHistoryEntry) {
	if entry.ID == "" {
		entry.ID = "sh_" + model.RandomHex(6)
	}
	if entry.SwitchedAt == 0 {
		entry.SwitchedAt = time.Now().UnixMilli()
	}
	c.repo.Lock()
	c.repo.StateLocked().SwitchHistory = append([]model.SwitchHistoryEntry{entry}, c.repo.StateLocked().SwitchHistory...)
	if len(c.repo.StateLocked().SwitchHistory) > maxSwitchHistoryItems {
		c.repo.StateLocked().SwitchHistory = c.repo.StateLocked().SwitchHistory[:maxSwitchHistoryItems]
	}
	_ = c.repo.SaveLocked(ctx)
	c.repo.Unlock()
}

// ListSwitchHistory 返回切号审计历史（按时间倒序）。
func (c *Coordinator) ListSwitchHistory(platformID string) []model.SwitchHistoryEntry {
	filter := strings.ToLower(strings.TrimSpace(platformID))
	c.repo.RLock()
	out := make([]model.SwitchHistoryEntry, 0, len(c.repo.StateLocked().SwitchHistory))
	for _, h := range c.repo.StateLocked().SwitchHistory {
		if filter != "" && filter != "all" && h.Platform != filter {
			continue
		}
		out = append(out, h)
	}
	c.repo.RUnlock()
	return out
}

// RollbackSwitchSnapshot 将本机凭据文件与系统凭据原子回滚到切前快照状态。
func (c *Coordinator) RollbackSwitchSnapshot(ctx context.Context, snapshotID string) (model.HubSnapshot, error) {
	cleanID := filepath.Base(strings.TrimSpace(snapshotID))
	if cleanID == "" || cleanID == "." || cleanID == ".." || strings.ContainsAny(cleanID, `/\`) {
		return c.host.Snapshot(), fmt.Errorf("无效的快照 ID")
	}
	snapDir := filepath.Join(c.switchSnapshotsDir(), cleanID)
	raw, err := os.ReadFile(filepath.Join(snapDir, "manifest.json"))
	if err != nil {
		return c.host.Snapshot(), fmt.Errorf("未找到切前快照 %s: %w", cleanID, err)
	}
	var man switchSnapshotManifest
	if err = json.Unmarshal(raw, &man); err != nil {
		return c.host.Snapshot(), fmt.Errorf("切前快照清单损坏: %w", err)
	}
	for _, f := range man.Files {
		if !f.Existed {
			_ = os.Remove(f.TargetPath)
			continue
		}
		data, rErr := os.ReadFile(filepath.Join(snapDir, f.BackupName))
		if rErr != nil {
			return c.host.Snapshot(), fmt.Errorf("读取快照文件 %s 失败: %w", f.BackupName, rErr)
		}
		if f.Encrypted {
			if c.env.Vault == nil {
				return c.host.Snapshot(), fmt.Errorf("缺少本机密钥库，无法解密快照文件 %s", f.BackupName)
			}
			opened, oErr := c.env.Vault.Open(strings.TrimSpace(string(data)))
			if oErr != nil {
				return c.host.Snapshot(), fmt.Errorf("解密快照文件 %s 失败: %w", f.BackupName, oErr)
			}
			decoded, dErr := base64.StdEncoding.DecodeString(opened)
			if dErr != nil {
				return c.host.Snapshot(), fmt.Errorf("解析快照文件 %s 失败: %w", f.BackupName, dErr)
			}
			data = decoded
		}
		if wErr := persistence.AtomicWriteFile(f.TargetPath, data, 0o600); wErr != nil {
			return c.host.Snapshot(), fmt.Errorf("还原文件 %s 失败: %w", f.TargetPath, wErr)
		}
	}
	for _, cred := range man.WinCreds {
		if !cred.Existed {
			_ = c.host.DeleteWinCred(cred.Target)
			continue
		}
		b64Str := cred.BlobB64
		if cred.BlobSealed != "" {
			if c.env.Vault == nil {
				return c.host.Snapshot(), fmt.Errorf("缺少本机密钥库，无法解密系统凭据 %s", cred.Target)
			}
			opened, oErr := c.env.Vault.Open(cred.BlobSealed)
			if oErr != nil {
				return c.host.Snapshot(), fmt.Errorf("解密系统凭据 %s 失败: %w", cred.Target, oErr)
			}
			b64Str = opened
		}
		blob, dErr := base64.StdEncoding.DecodeString(b64Str)
		if dErr != nil {
			continue
		}
		if wErr := c.host.WriteWinCred(cred.Target, cred.UserName, blob); wErr != nil {
			return c.host.Snapshot(), fmt.Errorf("还原系统凭据 %s 失败: %w", cred.Target, wErr)
		}
	}

	c.recordSwitchHistory(ctx, model.SwitchHistoryEntry{
		Platform:      man.Platform,
		AccountLabel:  "回滚快照 " + cleanID,
		SnapshotID:    cleanID,
		WrittenTarget: "已还原切前本机状态",
		SwitchedAt:    time.Now().UnixMilli(),
	})
	c.host.InvalidateReconcileCache()
	snap := c.host.ReconcileLocal()
	return snap, nil
}
