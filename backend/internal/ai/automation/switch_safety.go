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

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/ai/store"
	"mote/backend/internal/core/persistence"
	"mote/backend/internal/core/platform"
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
	Spec       *platform.CredentialSpec `json:"spec,omitempty"`
	Target     string                   `json:"target,omitempty"`
	UserName   string                   `json:"userName,omitempty"`
	Existed    bool                     `json:"existed"`
	BlobSealed string                   `json:"blobSealed,omitempty"`
}

func (c switchSnapshotCred) effectiveSpec() platform.CredentialSpec {
	if c.Spec != nil {
		spec := *c.Spec
		if spec.Account == "" && c.UserName != "" {
			spec.Account = c.UserName
		}
		return spec
	}
	return platform.CredentialSpec{
		Service:       c.Target,
		Account:       c.UserName,
		WindowsTarget: c.Target,
	}
}

// SwitchSafety 管理切前 AES-256-GCM 文件与系统凭据快照、切号历史审计与原子回滚（完全零平台硬编码）。
type SwitchSafety struct {
	repo *store.Repository
	env  *hostenv.Env
}

var _ spi.SwitchSafetyServices = (*SwitchSafety)(nil)

func NewSwitchSafety(repo *store.Repository, env *hostenv.Env) *SwitchSafety {
	return &SwitchSafety{repo: repo, env: env}
}

func (s *SwitchSafety) SnapshotsDir() string {
	base := ""
	if s.env != nil {
		base = spi.NonEmptyOr(s.env.AppPaths.DataDir, s.env.Home)
	}
	return filepath.Join(base, "ai_switch_snapshots")
}

// CaptureSnapshot 在切号写盘覆盖前留存本机文件与系统凭据的 AES-256-GCM 加密快照。
func (s *SwitchSafety) CaptureSnapshot(platformID string, filePaths []string, credSpecs []platform.CredentialSpec) string {
	if s == nil || s.env == nil || s.env.SecretVault == nil {
		return ""
	}
	snapID := fmt.Sprintf("sw_%s_%d_%s", strings.ToLower(strings.TrimSpace(platformID)), time.Now().Unix(), spi.RandomHex(4))
	snapDir := filepath.Join(s.SnapshotsDir(), snapID)
	if err := os.MkdirAll(snapDir, 0o700); err != nil {
		return ""
	}
	man := switchSnapshotManifest{
		ID:        snapID,
		Platform:  strings.ToLower(strings.TrimSpace(platformID)),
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
		sealed, sealErr := s.env.SecretVault.Seal(base64.StdEncoding.EncodeToString(raw))
		if sealErr != nil {
			continue
		}
		bName := fmt.Sprintf("file_%d.enc", i)
		if persistence.AtomicWriteFile(filepath.Join(snapDir, bName), []byte(sealed), 0o600) == nil {
			man.Files = append(man.Files, switchSnapshotFile{
				TargetPath: fp, BackupName: bName, Existed: true, Encrypted: true,
			})
		}
	}
	if s.env.CredStore != nil {
		for _, spec := range credSpecs {
			if spec.EffectiveService() == "" && spec.EffectiveWindowsTarget() == "" {
				continue
			}
			specCopy := spec
			user, raw, found, err := s.env.CredStore.ReadWithUser(spec)
			if err != nil || !found {
				man.WinCreds = append(man.WinCreds, switchSnapshotCred{
					Spec:     &specCopy,
					Target:   spec.EffectiveWindowsTarget(),
					UserName: spec.EffectiveAccount(),
					Existed:  false,
				})
				continue
			}
			if user != "" {
				specCopy.Account = user
			}
			sealed, sealErr := s.env.SecretVault.Seal(base64.StdEncoding.EncodeToString(raw))
			if sealErr != nil {
				continue
			}
			man.WinCreds = append(man.WinCreds, switchSnapshotCred{
				Spec:       &specCopy,
				Target:     specCopy.EffectiveWindowsTarget(),
				UserName:   specCopy.EffectiveAccount(),
				Existed:    true,
				BlobSealed: sealed,
			})
		}
	}
	encoded, err := json.MarshalIndent(man, "", "  ")
	if err != nil {
		return ""
	}
	if persistence.AtomicWriteFile(filepath.Join(snapDir, "manifest.json"), encoded, 0o600) != nil {
		return ""
	}
	s.pruneSnapshots()
	return snapID
}

func (s *SwitchSafety) pruneSnapshots() {
	dir := s.SnapshotsDir()
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) <= maxSwitchSnapshots {
		return
	}
	type item struct {
		name string
		mod  time.Time
	}
	list := make([]item, 0, len(entries))
	for _, de := range entries {
		if !de.IsDir() {
			continue
		}
		if info, iErr := de.Info(); iErr == nil {
			list = append(list, item{name: de.Name(), mod: info.ModTime()})
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].mod.After(list[j].mod) })
	for i := maxSwitchSnapshots; i < len(list); i++ {
		_ = os.RemoveAll(filepath.Join(dir, list[i].name))
	}
}

func (s *SwitchSafety) RecordHistory(ctx context.Context, entry spi.SwitchHistoryEntry) {
	if s == nil || s.repo == nil {
		return
	}
	sealedRef := ""
	if strings.TrimSpace(entry.SnapshotID) != "" {
		sealedRef = "disk:" + strings.TrimSpace(entry.SnapshotID)
	}
	_ = s.repo.AppendSwitchHistory(ctx, entry, sealedRef)
}

func (s *SwitchSafety) ListHistory(ctx context.Context, platformID string) ([]spi.SwitchHistoryEntry, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.ListSwitchHistory(ctx, platformID)
}

// RollbackSnapshot 原子恢复本机凭据文件与系统凭据，返回被回滚的平台 ID。
func (s *SwitchSafety) RollbackSnapshot(ctx context.Context, snapshotID string) (string, error) {
	cleanID := filepath.Base(strings.TrimSpace(snapshotID))
	if cleanID == "" || cleanID == "." || cleanID == ".." || strings.ContainsAny(cleanID, `/\`) {
		return "", fmt.Errorf("无效的快照 ID")
	}
	snapDir := filepath.Join(s.SnapshotsDir(), cleanID)
	raw, err := os.ReadFile(filepath.Join(snapDir, "manifest.json"))
	if err != nil {
		return "", fmt.Errorf("未找到切前快照 %s: %w", cleanID, err)
	}
	var man switchSnapshotManifest
	if err = json.Unmarshal(raw, &man); err != nil {
		return "", fmt.Errorf("切前快照清单损坏: %w", err)
	}
	for _, f := range man.Files {
		if !f.Existed {
			_ = os.Remove(f.TargetPath)
			continue
		}
		data, rErr := os.ReadFile(filepath.Join(snapDir, f.BackupName))
		if rErr != nil {
			return "", fmt.Errorf("读取快照文件 %s 失败: %w", f.BackupName, rErr)
		}
		if f.Encrypted {
			if s.env == nil || s.env.SecretVault == nil {
				return "", fmt.Errorf("缺少本机密钥库，无法解密快照文件 %s", f.BackupName)
			}
			opened, oErr := s.env.SecretVault.Open(strings.TrimSpace(string(data)))
			if oErr != nil {
				return "", fmt.Errorf("解密快照文件 %s 失败: %w", f.BackupName, oErr)
			}
			decoded, dErr := base64.StdEncoding.DecodeString(opened)
			if dErr != nil {
				return "", fmt.Errorf("解析快照文件 %s 失败: %w", f.BackupName, dErr)
			}
			data = decoded
		}
		if wErr := persistence.AtomicWriteFile(f.TargetPath, data, 0o600); wErr != nil {
			return "", fmt.Errorf("还原文件 %s 失败: %w", f.TargetPath, wErr)
		}
	}
	if s.env != nil && s.env.CredStore != nil {
		for _, cred := range man.WinCreds {
			spec := cred.effectiveSpec()
			if !cred.Existed {
				_ = s.env.CredStore.Delete(spec)
				continue
			}
			if cred.BlobSealed == "" || s.env.SecretVault == nil {
				continue
			}
			opened, oErr := s.env.SecretVault.Open(cred.BlobSealed)
			if oErr != nil {
				return "", fmt.Errorf("解密系统凭据 %s 失败: %w", spec.DisplayLabel(), oErr)
			}
			blob, dErr := base64.StdEncoding.DecodeString(opened)
			if dErr != nil {
				continue
			}
			if wErr := s.env.CredStore.Write(spec, blob); wErr != nil {
				return "", fmt.Errorf("还原系统凭据 %s 失败: %w", spec.DisplayLabel(), wErr)
			}
		}
	}
	s.RecordHistory(ctx, spi.SwitchHistoryEntry{
		Platform:      man.Platform,
		AccountLabel:  "回滚快照 " + cleanID,
		Trigger:       "rollback",
		SnapshotID:    cleanID,
		WrittenTarget: "已还原切前本机状态",
		CreatedAt:     time.Now().UnixMilli(),
	})
	return man.Platform, nil
}

func (s *SwitchSafety) EmitStage(taskID string, step, total int, label, message string) {
	if s == nil || s.env == nil {
		return
	}
	curLabel := spi.NonEmptyOr(message, label)
	s.env.Broadcast("ai.progress", spi.ProgressEvent{
		TaskID: taskID, Kind: "switch_account", Label: label, CurrentLabel: curLabel,
		Done: step, Completed: step, Total: total, Message: message, Status: "running",
	})
}

func (s *SwitchSafety) EmitDone(taskID, label, warn string) {
	if s == nil || s.env == nil {
		return
	}
	msg := "切换完成"
	status := "completed"
	if strings.TrimSpace(warn) != "" {
		msg = warn
	}
	s.env.Broadcast("ai.progress", spi.ProgressEvent{
		TaskID: taskID, Kind: "switch_account", Label: label, CurrentLabel: msg,
		Done: 1, Completed: 1, Total: 1, Succeeded: 1, Message: msg, Status: status,
	})
}
