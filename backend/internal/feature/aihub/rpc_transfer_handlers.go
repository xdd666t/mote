package aihub

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"mote/backend/internal/core/contract"
	"mote/backend/internal/core/foundation"
)

func (r *Runtime) registerTransferRPC(reg contract.RPCRegistrar) {
	bind := reg.Register

	bind("aihub.reconcileLocal", func(_ context.Context, _ json.RawMessage) (any, error) {
		return r.ReconcileLocal(), nil
	})
	bind("aihub.restartClient", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
			Target   string `json:"target"`
		}](raw)
		if err != nil {
			return nil, err
		}
		if err := r.RestartPlatformClient(ctx, p.Platform, p.Target); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	})
	bind("aihub.previewImport", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			FilePaths       []string `json:"filePaths"`
			RawText         string   `json:"rawText"`
			FileName        string   `json:"fileName"`
			FileBytesBase64 string   `json:"fileBytesBase64"`
			PlatformHint    string   `json:"platformHint"`
			Passphrase      string   `json:"passphrase"`
		}](raw)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(p.FileBytesBase64) != "" {
			data, decErr := base64.StdEncoding.DecodeString(strings.TrimSpace(p.FileBytesBase64))
			if decErr != nil {
				return nil, fmt.Errorf("文件内容 Base64 解码失败: %w", decErr)
			}
			return r.PreviewImportBytes(p.FileName, data, p.PlatformHint, p.Passphrase)
		}
		return r.PreviewImport(p.FilePaths, p.RawText, p.PlatformHint, p.Passphrase)
	})
	bind("aihub.commitImport", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[ImportCommitInput](raw)
		if err != nil {
			return nil, err
		}
		return r.CommitImport(ctx, p)
	})
	bind("aihub.exportData", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[ExportDataInput](raw)
		if err != nil {
			return nil, err
		}
		return r.ExportData(p)
	})
	bind("aihub.pickSavePath", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Title       string   `json:"title"`
			DefaultName string   `json:"defaultName"`
			Extensions  []string `json:"extensions"`
		}](raw)
		if err != nil {
			return nil, err
		}
		var filters []foundation.FileFilter
		if len(p.Extensions) > 0 {
			filters = []foundation.FileFilter{{Name: "导出文件", Extensions: p.Extensions}}
		}
		dest, pickErr := foundation.SaveFileDialog(p.Title, p.DefaultName, filters)
		if pickErr != nil || strings.TrimSpace(dest) == "" {
			return map[string]any{"path": nil}, nil
		}
		return map[string]any{"path": dest}, nil
	})
	bind("aihub.listBackups", func(_ context.Context, _ json.RawMessage) (any, error) {
		entries, err := r.ListManagedBackups()
		if err != nil {
			return nil, err
		}
		return map[string]any{"dir": r.BackupDir(), "entries": entries}, nil
	})
	bind("aihub.createBackup", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Trigger    string `json:"trigger"`
			Format     string `json:"format"`
			Passphrase string `json:"passphrase"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.CreateManagedBackup(ctx, p.Trigger, p.Format, p.Passphrase)
	})
	bind("aihub.deleteBackup", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			FileName string `json:"fileName"`
		}](raw)
		if err != nil {
			return nil, err
		}
		if err := r.DeleteManagedBackup(p.FileName); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	})
	bind("aihub.cleanupBackups", func(_ context.Context, _ json.RawMessage) (any, error) {
		removed, err := r.CleanupManagedBackups()
		if err != nil {
			return nil, err
		}
		return map[string]any{"removed": removed}, nil
	})
	bind("aihub.openBackupDir", func(_ context.Context, _ json.RawMessage) (any, error) {
		dir := r.BackupDir()
		_ = os.MkdirAll(dir, 0o700)
		if err := foundation.OpenPath(dir); err != nil {
			return nil, err
		}
		return map[string]any{"dir": dir, "ok": true}, nil
	})
	bind("aihub.upsertGroup", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
			ID       string `json:"id"`
			Name     string `json:"name"`
		}](raw)
		if err != nil {
			return nil, err
		}
		snap, grp, err := r.UpsertGroup(ctx, p.Platform, p.ID, p.Name)
		return map[string]any{"snapshot": snap, "group": grp}, err
	})
	bind("aihub.deleteGroup", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			ID string `json:"id"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.DeleteGroup(ctx, p.ID)
	})
	bind("aihub.upsertTag", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
			ID       string `json:"id"`
			Name     string `json:"name"`
		}](raw)
		if err != nil {
			return nil, err
		}
		snap, tag, err := r.UpsertTag(ctx, p.Platform, p.ID, p.Name)
		return map[string]any{"snapshot": snap, "tag": tag}, err
	})
	bind("aihub.deleteTag", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			ID string `json:"id"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.DeleteTag(ctx, p.ID)
	})
	bind("aihub.batchUpdateTags", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string   `json:"platform"`
			IDs      []string `json:"ids"`
			Mode     string   `json:"mode"`
			Tags     []string `json:"tags"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.BatchUpdateTags(ctx, p.Platform, p.IDs, p.Mode, p.Tags)
	})
	bind("aihub.batchAssignGroup", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string   `json:"platform"`
			IDs      []string `json:"ids"`
			GroupID  string   `json:"groupId"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.BatchAssignGroup(ctx, p.Platform, p.IDs, p.GroupID)
	})
	bind("aihub.batchDelete", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string   `json:"platform"`
			IDs      []string `json:"ids"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.BatchDeleteAccounts(ctx, p.Platform, p.IDs)
	})
	bind("aihub.batchRefresh", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string   `json:"platform"`
			IDs      []string `json:"ids"`
			Force    bool     `json:"force"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.BatchRefreshAccounts(ctx, p.Platform, p.IDs, p.Force)
	})
	bind("aihub.listRecycled", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"entries": r.ListRecycled(p.Platform)}, nil
	})
	bind("aihub.restoreRecycled", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			RecycleID string `json:"recycleId"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.RestoreRecycled(ctx, p.RecycleID)
	})
	bind("aihub.exportRecycled", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			RecycleIDs []string `json:"recycleIds"`
			Passphrase string   `json:"passphrase"`
		}](raw)
		if err != nil {
			return nil, err
		}
		content, encrypted, err := r.ExportRecycled(p.RecycleIDs, p.Passphrase)
		return map[string]any{"content": content, "encrypted": encrypted}, err
	})
	bind("aihub.purgeRecycled", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			RecycleIDs []string `json:"recycleIds"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.PurgeRecycled(ctx, p.RecycleIDs)
	})
	bind("aihub.emptyRecycleBin", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.EmptyRecycleBin(ctx, p.Platform)
	})
	bind("aihub.listSwitchHistory", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"entries": r.ListSwitchHistory(p.Platform)}, nil
	})
	bind("aihub.rollbackSwitch", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			SnapshotID string `json:"snapshotId"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.RollbackSwitchSnapshot(ctx, p.SnapshotID)
	})
	bind("aihub.workbuddyCheckinAll", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Trigger string `json:"trigger"`
		}](raw)
		if err != nil {
			return nil, err
		}
		snap, logRec, err := r.PerformWorkBuddyCheckinAll(ctx, p.Trigger)
		return map[string]any{"snapshot": snap, "log": logRec}, err
	})
	bind("aihub.workbuddyCheckinLogs", func(_ context.Context, _ json.RawMessage) (any, error) {
		return map[string]any{"logs": r.ListWorkBuddyCheckinLogs()}, nil
	})
	bind("aihub.clearWorkbuddyCheckinLogs", func(ctx context.Context, _ json.RawMessage) (any, error) {
		if err := r.ClearWorkBuddyCheckinLogs(ctx); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	})
	bind("aihub.platformCheckinStatus", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
			ID       string `json:"id"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.GetPlatformCheckinStatus(ctx, p.Platform, p.ID)
	})
	bind("aihub.platformCheckin", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
			ID       string `json:"id"`
		}](raw)
		if err != nil {
			return nil, err
		}
		snap, state, err := r.PerformPlatformCheckin(ctx, p.Platform, p.ID)
		return map[string]any{"snapshot": snap, "state": state}, err
	})
	bind("aihub.platformCheckinAll", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
			Trigger  string `json:"trigger"`
		}](raw)
		if err != nil {
			return nil, err
		}
		snap, logRec, err := r.PerformPlatformCheckinAll(ctx, p.Platform, p.Trigger)
		return map[string]any{"snapshot": snap, "log": logRec}, err
	})
	bind("aihub.platformCheckinLogs", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"logs": r.ListPlatformCheckinLogs(p.Platform)}, nil
	})
	bind("aihub.clearPlatformCheckinLogs", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
		}](raw)
		if err != nil {
			return nil, err
		}
		if err := r.ClearPlatformCheckinLogs(ctx, p.Platform); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	})
}
