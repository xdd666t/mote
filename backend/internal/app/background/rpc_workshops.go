package background

import (
	"context"
	"encoding/json"

	"mote/backend/internal/app/desktopipc"
	"mote/backend/internal/feature/aihub"
	"mote/backend/internal/feature/doc"
	"mote/backend/internal/feature/media"
	"mote/backend/internal/feature/sysgeek"
	"mote/backend/internal/feature/vision"
)

func (g *RuntimeGraph) registerWorkshopRPC() {
	reg := g.RPCServer.Register

	// AI 额度看板与账号配置切换（零反代）
	reg("aihub.snapshot", func(_ context.Context, _ json.RawMessage) (any, error) {
		return g.AIHubRuntime.Snapshot(), nil
	})
	reg("aihub.upsertAccount", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[aihub.AccountUpsertInput](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.UpsertAccount(ctx, p)
	})
	reg("aihub.deleteAccount", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ ID string `json:"id"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.DeleteAccount(ctx, p.ID)
	})
	reg("aihub.reorderAccounts", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			OrderedIDs []string `json:"orderedIds"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.ReorderAccounts(ctx, p.OrderedIDs)
	})
	reg("aihub.activateAccount", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ ID string `json:"id"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.ActivateAccount(ctx, p.ID)
	})
	reg("aihub.captureCurrentCLI", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			Target string `json:"target"`
			Name   string `json:"name"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.CaptureCurrentCLI(ctx, p.Target, p.Name)
	})
	reg("aihub.probeQuota", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ ID string `json:"id"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.ProbeAccountQuota(ctx, p.ID)
	})
	reg("aihub.upsertMCPServer", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[aihub.MCPServerSpec](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.UpsertMCPServer(ctx, p)
	})
	reg("aihub.deleteMCPServer", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ ID string `json:"id"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.DeleteMCPServer(ctx, p.ID)
	})
	reg("aihub.syncMCPToTarget", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ Target string `json:"target"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.SyncMCPToTarget(ctx, p.Target)
	})
	reg("aihub.restoreSnapshot", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ SnapshotID string `json:"snapshotId"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.RestoreSnapshot(ctx, p.SnapshotID)
	})

	// Phase 2 — 视觉 AI 与图像处理工坊
	reg("vision.availability", func(_ context.Context, _ json.RawMessage) (any, error) {
		return g.VisionRuntime.Availability(), nil
	})
	reg("vision.inspect", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ Path string `json:"path"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.VisionRuntime.InspectImage(ctx, p.Path)
	})
	reg("vision.processBatch", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[vision.BatchProcessRequest](raw)
		if err != nil {
			return nil, err
		}
		return g.VisionRuntime.ProcessBatch(ctx, p)
	})
	reg("vision.scrubExif", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ Paths []string `json:"paths"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.VisionRuntime.ScrubExifWithEngine(ctx, p.Paths)
	})
	reg("vision.upscaleAI", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[vision.AIUpscaleRequest](raw)
		if err != nil {
			return nil, err
		}
		return g.VisionRuntime.SubmitAIUpscale(p)
	})

	// Phase 3 — PDF 与 Office 硬核文档工坊
	reg("doc.availability", func(_ context.Context, _ json.RawMessage) (any, error) {
		return g.DocRuntime.Availability(), nil
	})
	reg("doc.inspectPDF", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ Path string `json:"path"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.DocRuntime.InspectPDF(ctx, p.Path)
	})
	reg("doc.mergePDFs", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			InputPaths []string `json:"inputPaths"`
			OutputPath string   `json:"outputPath"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.DocRuntime.MergePDFs(ctx, p.InputPaths, p.OutputPath)
	})
	reg("doc.splitPDF", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			InputPath string `json:"inputPath"`
			OutDir    string `json:"outDir"`
			Span      int    `json:"span"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.DocRuntime.SplitPDF(ctx, p.InputPath, p.OutDir, p.Span)
	})
	reg("doc.extractPages", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			InputPath  string `json:"inputPath"`
			OutputPath string `json:"outputPath"`
			PageRanges string `json:"pageRanges"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.DocRuntime.ExtractPages(ctx, p.InputPath, p.OutputPath, p.PageRanges)
	})
	reg("doc.rotatePDF", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			InputPath  string `json:"inputPath"`
			OutputPath string `json:"outputPath"`
			Rotation   int    `json:"rotation"`
			PageRanges string `json:"pageRanges"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.DocRuntime.RotatePDF(ctx, p.InputPath, p.OutputPath, p.Rotation, p.PageRanges)
	})
	reg("doc.watermarkPDF", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			InputPath  string  `json:"inputPath"`
			OutputPath string  `json:"outputPath"`
			Text       string  `json:"text"`
			Opacity    float64 `json:"opacity"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.DocRuntime.WatermarkPDF(ctx, p.InputPath, p.OutputPath, p.Text, p.Opacity)
	})
	reg("doc.encryptPDF", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			InputPath  string `json:"inputPath"`
			OutputPath string `json:"outputPath"`
			UserPW     string `json:"userPw"`
			OwnerPW    string `json:"ownerPw"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.DocRuntime.EncryptPDF(ctx, p.InputPath, p.OutputPath, p.UserPW, p.OwnerPW)
	})
	reg("doc.decryptPDF", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			InputPath  string `json:"inputPath"`
			OutputPath string `json:"outputPath"`
			Password   string `json:"password"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.DocRuntime.DecryptPDF(ctx, p.InputPath, p.OutputPath, p.Password)
	})
	reg("doc.optimizePDF", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			InputPath  string `json:"inputPath"`
			OutputPath string `json:"outputPath"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.DocRuntime.OptimizePDF(ctx, p.InputPath, p.OutputPath)
	})
	reg("doc.imagesToPDF", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			ImagePaths []string `json:"imagePaths"`
			OutputPath string   `json:"outputPath"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.DocRuntime.ImagesToPDF(ctx, p.ImagePaths, p.OutputPath)
	})
	reg("doc.extractPDFImages", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			InputPath string `json:"inputPath"`
			OutDir    string `json:"outDir"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.DocRuntime.ExtractPDFImages(ctx, p.InputPath, p.OutDir)
	})
	reg("doc.inspectOfficeMeta", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ Path string `json:"path"` }](raw)
		if err != nil {
			return nil, err
		}
		return doc.InspectOfficeMetadata(p.Path)
	})
	reg("doc.scrubOfficeMeta", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ Path string `json:"path"` }](raw)
		if err != nil {
			return nil, err
		}
		out, err := doc.ScrubOfficeMetadata(p.Path)
		return map[string]any{"outputPath": out}, err
	})
	reg("doc.runOCR", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ ImagePath string `json:"imagePath"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.DocRuntime.RunOfflineOCR(ctx, p.ImagePath)
	})
	reg("doc.convertDocument", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[doc.ConvertDocRequest](raw)
		if err != nil {
			return nil, err
		}
		return g.DocRuntime.ConvertDocument(ctx, p)
	})

	// Phase 4 — 音视频与离线转写工坊
	reg("media.availability", func(_ context.Context, _ json.RawMessage) (any, error) {
		return g.MediaRuntime.Availability(), nil
	})
	reg("media.probe", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ Path string `json:"path"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.MediaRuntime.ProbeMedia(ctx, p.Path)
	})
	reg("media.trimLossless", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[media.TrimRequest](raw)
		if err != nil {
			return nil, err
		}
		return g.MediaRuntime.SubmitTrimLossless(p)
	})
	reg("media.transcode", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[media.TranscodeRequest](raw)
		if err != nil {
			return nil, err
		}
		return g.MediaRuntime.SubmitTranscode(p)
	})
	reg("media.makeGIF", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[media.GIFRequest](raw)
		if err != nil {
			return nil, err
		}
		return g.MediaRuntime.SubmitMakeGIF(p)
	})
	reg("media.probeYTDLP", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ URL string `json:"url"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.MediaRuntime.ProbeYTDLP(ctx, p.URL)
	})
	reg("media.downloadYTDLP", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[media.YTDLPDownloadRequest](raw)
		if err != nil {
			return nil, err
		}
		return g.MediaRuntime.SubmitYTDLPDownload(p)
	})
	reg("media.transcribeOffline", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[media.TranscribeRequest](raw)
		if err != nil {
			return nil, err
		}
		return g.MediaRuntime.SubmitOfflineTranscribe(p)
	})

	// Phase 5 — 高权限系统与隐私安全套件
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
	reg("sys.applyHosts", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ Content string `json:"content"` }](raw)
		if err != nil {
			return nil, err
		}
		msg, err := g.SysGeekRuntime.ApplyHostsContent(ctx, p.Content)
		return map[string]any{"message": msg}, err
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
}
