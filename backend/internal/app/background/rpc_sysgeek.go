package background

import (
	"context"
	"encoding/json"

	"mote/backend/internal/app/desktopipc"
	"mote/backend/internal/feature/sysgeek"
)

func (g *RuntimeGraph) registerSysGeekRPC() {
	reg := g.RPCServer.Register

	reg("sys.availability", func(_ context.Context, _ json.RawMessage) (any, error) {
		return g.SysGeekRuntime.Availability(), nil
	})
	reg("sys.hostsSnapshot", func(_ context.Context, _ json.RawMessage) (any, error) {
		return g.SysGeekRuntime.HostsSnapshot(), nil
	})
	reg("sys.upsertHostsProfile", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[sysgeek.HostsProfile](raw)
		if err != nil {
			return nil, err
		}
		return g.SysGeekRuntime.UpsertHostsProfile(ctx, p)
	})
	reg("sys.deleteHostsProfile", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ ID string `json:"id"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.SysGeekRuntime.DeleteHostsProfile(ctx, p.ID)
	})
	reg("sys.composeHosts", func(_ context.Context, _ json.RawMessage) (any, error) {
		return map[string]any{"content": g.SysGeekRuntime.ComposeEnabledHosts()}, nil
	})
	reg("sys.applyHosts", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ Content string `json:"content"` }](raw)
		if err != nil {
			return nil, err
		}
		msg, err := g.SysGeekRuntime.ApplyHostsContent(ctx, p.Content)
		return map[string]any{"message": msg}, err
	})
	reg("sys.flushDNS", func(ctx context.Context, _ json.RawMessage) (any, error) {
		msg, err := g.SysGeekRuntime.FlushDNS(ctx)
		return map[string]any{"message": msg}, err
	})
	reg("sys.archiveList", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			ArchivePath string `json:"archivePath"`
			Password    string `json:"password"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.SysGeekRuntime.ListArchive(ctx, p.ArchivePath, p.Password)
	})
	reg("sys.archiveExtract", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[sysgeek.ArchiveExtractRequest](raw)
		if err != nil {
			return nil, err
		}
		return g.SysGeekRuntime.ExtractArchive(ctx, p)
	})
	reg("sys.archiveCreate", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[sysgeek.ArchiveCreateRequest](raw)
		if err != nil {
			return nil, err
		}
		return g.SysGeekRuntime.CreateArchive(ctx, p)
	})
	reg("sys.ripgrepSearch", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[sysgeek.RipgrepSearchRequest](raw)
		if err != nil {
			return nil, err
		}
		return g.SysGeekRuntime.RipgrepSearch(ctx, p)
	})
	reg("sys.scanDiskCleanup", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[sysgeek.CleanupScanRequest](raw)
		if err != nil {
			return nil, err
		}
		return g.SysGeekRuntime.ScanDiskCleanup(ctx, p)
	})
	reg("sys.trashCleanupFiles", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ Paths []string `json:"paths"` }](raw)
		if err != nil {
			return nil, err
		}
		n, err := g.SysGeekRuntime.TrashCleanupFiles(p.Paths)
		return map[string]any{"trashed": n}, err
	})
	reg("sys.listPorts", func(ctx context.Context, _ json.RawMessage) (any, error) {
		list, err := g.SysGeekRuntime.ListListeningPorts(ctx)
		if list == nil {
			list = []sysgeek.PortEntry{}
		}
		return map[string]any{"ports": list}, err
	})
	reg("sys.killProcess", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ PID int `json:"pid"` }](raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, g.SysGeekRuntime.KillProcessByPID(ctx, p.PID)
	})
	reg("sys.inspectEnv", func(_ context.Context, _ json.RawMessage) (any, error) {
		return sysgeek.InspectEnvironment(), nil
	})
	reg("sys.saveUserPath", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ Entries []string `json:"entries"` }](raw)
		if err != nil {
			return nil, err
		}
		bak, err := g.SysGeekRuntime.SaveUserPath(ctx, p.Entries)
		return map[string]any{"backupPath": bak}, err
	})
	reg("sys.upsertUserEnv", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			Key   string `json:"key"`
			Value string `json:"value"`
		}](raw)
		if err != nil {
			return nil, err
		}
		bak, err := g.SysGeekRuntime.UpsertUserEnvVar(ctx, p.Key, p.Value)
		return map[string]any{"backupPath": bak}, err
	})
	reg("sys.deleteUserEnv", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ Key string `json:"key"` }](raw)
		if err != nil {
			return nil, err
		}
		bak, err := g.SysGeekRuntime.DeleteUserEnvVar(ctx, p.Key)
		return map[string]any{"backupPath": bak}, err
	})
	reg("sys.ageEncrypt", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			InputPath  string `json:"inputPath"`
			OutputPath string `json:"outputPath"`
			Passphrase string `json:"passphrase"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return sysgeek.EncryptFileAge(p.InputPath, p.OutputPath, p.Passphrase)
	})
	reg("sys.ageDecrypt", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			InputPath  string `json:"inputPath"`
			OutputPath string `json:"outputPath"`
			Passphrase string `json:"passphrase"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return sysgeek.DecryptFileAge(p.InputPath, p.OutputPath, p.Passphrase)
	})
	reg("sys.previewRename", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[sysgeek.RenamePlanRequest](raw)
		if err != nil {
			return nil, err
		}
		items, err := sysgeek.PreviewBatchRename(p)
		if items == nil {
			items = []sysgeek.RenamePreviewItem{}
		}
		return map[string]any{"items": items}, err
	})
	reg("sys.executeRename", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[sysgeek.RenamePlanRequest](raw)
		if err != nil {
			return nil, err
		}
		n, err := g.SysGeekRuntime.ExecuteBatchRename(p)
		return map[string]any{"renamed": n}, err
	})
	reg("sys.undoRename", func(_ context.Context, _ json.RawMessage) (any, error) {
		n, err := g.SysGeekRuntime.UndoLastRename()
		return map[string]any{"restored": n}, err
	})
	reg("sys.scanDuplicates", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			RootDir      string `json:"rootDir"`
			MinSizeBytes int64  `json:"minSizeBytes"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return sysgeek.ScanDuplicates(ctx, p.RootDir, p.MinSizeBytes)
	})
	reg("sys.lanShareStatus", func(_ context.Context, _ json.RawMessage) (any, error) {
		return g.SysGeekRuntime.LANShareStatus(), nil
	})
	reg("sys.lanShareStart", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			ShareDir    string `json:"shareDir"`
			Port        int    `json:"port"`
			AllowUpload bool   `json:"allowUpload"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.SysGeekRuntime.StartLANShare(p.ShareDir, p.Port, p.AllowUpload)
	})
	reg("sys.lanShareStop", func(ctx context.Context, _ json.RawMessage) (any, error) {
		return g.SysGeekRuntime.StopLANShare(ctx), nil
	})
	reg("sys.lanShareSetText", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ Text string `json:"text"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.SysGeekRuntime.SetLANSharedText(p.Text), nil
	})
}
