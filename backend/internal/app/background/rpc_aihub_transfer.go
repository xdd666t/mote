package background

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"mote/backend/internal/app/desktopipc"
	"mote/backend/internal/core/foundation"
	"mote/backend/internal/feature/aihub"
)

func (g *RuntimeGraph) registerAIHubTransferRPC() {
	reg := g.RPCServer.Register

	reg("aihub.reconcileLocal", func(_ context.Context, _ json.RawMessage) (any, error) {
		return g.AIHubRuntime.ReconcileLocal(), nil
	})
	reg("aihub.restartClient", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			Platform string `json:"platform"`
			Target   string `json:"target"`
		}](raw)
		if err != nil {
			return nil, err
		}
		if err := g.AIHubRuntime.RestartPlatformClient(ctx, p.Platform, p.Target); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	})
	reg("aihub.previewImport", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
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
			return g.AIHubRuntime.PreviewImportBytes(p.FileName, data, p.PlatformHint, p.Passphrase)
		}
		return g.AIHubRuntime.PreviewImport(p.FilePaths, p.RawText, p.PlatformHint, p.Passphrase)
	})
	reg("aihub.commitImport", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[aihub.ImportCommitInput](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.CommitImport(ctx, p)
	})
	reg("aihub.exportData", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[aihub.ExportDataInput](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.ExportData(p)
	})
	reg("aihub.pickSavePath", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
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
	reg("aihub.listBackups", func(_ context.Context, _ json.RawMessage) (any, error) {
		entries, err := g.AIHubRuntime.ListManagedBackups()
		if err != nil {
			return nil, err
		}
		return map[string]any{"dir": g.AIHubRuntime.BackupDir(), "entries": entries}, nil
	})
	reg("aihub.createBackup", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			Trigger    string `json:"trigger"`
			Format     string `json:"format"`
			Passphrase string `json:"passphrase"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.CreateManagedBackup(ctx, p.Trigger, p.Format, p.Passphrase)
	})
	reg("aihub.deleteBackup", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			FileName string `json:"fileName"`
		}](raw)
		if err != nil {
			return nil, err
		}
		if err := g.AIHubRuntime.DeleteManagedBackup(p.FileName); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	})
	reg("aihub.cleanupBackups", func(_ context.Context, _ json.RawMessage) (any, error) {
		removed, err := g.AIHubRuntime.CleanupManagedBackups()
		if err != nil {
			return nil, err
		}
		return map[string]any{"removed": removed}, nil
	})
	reg("aihub.openBackupDir", func(_ context.Context, _ json.RawMessage) (any, error) {
		dir := g.AIHubRuntime.BackupDir()
		_ = os.MkdirAll(dir, 0o700)
		if err := foundation.OpenPath(dir); err != nil {
			return nil, err
		}
		return map[string]any{"dir": dir, "ok": true}, nil
	})
	reg("aihub.upsertGroup", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			Platform string `json:"platform"`
			ID       string `json:"id"`
			Name     string `json:"name"`
		}](raw)
		if err != nil {
			return nil, err
		}
		snap, grp, err := g.AIHubRuntime.UpsertGroup(ctx, p.Platform, p.ID, p.Name)
		return map[string]any{"snapshot": snap, "group": grp}, err
	})
	reg("aihub.deleteGroup", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			ID string `json:"id"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.DeleteGroup(ctx, p.ID)
	})
	reg("aihub.batchUpdateTags", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			Platform string   `json:"platform"`
			IDs      []string `json:"ids"`
			Mode     string   `json:"mode"`
			Tags     []string `json:"tags"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.BatchUpdateTags(ctx, p.Platform, p.IDs, p.Mode, p.Tags)
	})
	reg("aihub.batchAssignGroup", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			Platform string   `json:"platform"`
			IDs      []string `json:"ids"`
			GroupID  string   `json:"groupId"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.BatchAssignGroup(ctx, p.Platform, p.IDs, p.GroupID)
	})
	reg("aihub.batchDelete", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			Platform string   `json:"platform"`
			IDs      []string `json:"ids"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.BatchDeleteAccounts(ctx, p.Platform, p.IDs)
	})
	reg("aihub.batchRefresh", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			Platform string   `json:"platform"`
			IDs      []string `json:"ids"`
			Force    bool     `json:"force"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.BatchRefreshAccounts(ctx, p.Platform, p.IDs, p.Force)
	})
	reg("aihub.listRecycled", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			Platform string `json:"platform"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"entries": g.AIHubRuntime.ListRecycled(p.Platform)}, nil
	})
	reg("aihub.restoreRecycled", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			RecycleID string `json:"recycleId"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.RestoreRecycled(ctx, p.RecycleID)
	})
	reg("aihub.exportRecycled", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			RecycleIDs []string `json:"recycleIds"`
			Passphrase string   `json:"passphrase"`
		}](raw)
		if err != nil {
			return nil, err
		}
		content, encrypted, err := g.AIHubRuntime.ExportRecycled(p.RecycleIDs, p.Passphrase)
		return map[string]any{"content": content, "encrypted": encrypted}, err
	})
	reg("aihub.purgeRecycled", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			RecycleIDs []string `json:"recycleIds"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.PurgeRecycled(ctx, p.RecycleIDs)
	})
	reg("aihub.emptyRecycleBin", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			Platform string `json:"platform"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.EmptyRecycleBin(ctx, p.Platform)
	})
	reg("aihub.listSwitchHistory", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			Platform string `json:"platform"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"entries": g.AIHubRuntime.ListSwitchHistory(p.Platform)}, nil
	})
	reg("aihub.rollbackSwitch", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			SnapshotID string `json:"snapshotId"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.RollbackSwitchSnapshot(ctx, p.SnapshotID)
	})
	reg("aihub.workbuddyCheckinAll", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			Trigger string `json:"trigger"`
		}](raw)
		if err != nil {
			return nil, err
		}
		snap, logRec, err := g.AIHubRuntime.PerformWorkBuddyCheckinAll(ctx, p.Trigger)
		return map[string]any{"snapshot": snap, "log": logRec}, err
	})
	reg("aihub.workbuddyCheckinLogs", func(_ context.Context, _ json.RawMessage) (any, error) {
		return map[string]any{"logs": g.AIHubRuntime.ListWorkBuddyCheckinLogs()}, nil
	})
	reg("aihub.clearWorkbuddyCheckinLogs", func(ctx context.Context, _ json.RawMessage) (any, error) {
		if err := g.AIHubRuntime.ClearWorkBuddyCheckinLogs(ctx); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	})
}
