package background

import (
	"context"
	"encoding/json"

	"mote/backend/internal/app/desktopipc"
	"mote/backend/internal/feature/aihub"
	"mote/backend/internal/feature/vision"
)

func (g *RuntimeGraph) registerAIHubRPC() {
	reg := g.RPCServer.Register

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
	reg("aihub.usageStats", func(_ context.Context, _ json.RawMessage) (any, error) {
		return g.AIHubRuntime.ScanLocalUsage(), nil
	})
	reg("aihub.previewSwitchDiff", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ ID string `json:"id"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.PreviewSwitchDiff(p.ID)
	})
	reg("aihub.readRawConfig", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct{ Target string `json:"target"` }](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.ReadRawCLIConfig(p.Target)
	})
	reg("aihub.saveRawConfig", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			Target  string `json:"target"`
			Content string `json:"content"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.SaveRawCLIConfig(ctx, p.Target, p.Content)
	})
	reg("aihub.testMCPServer", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[aihub.MCPServerSpec](raw)
		if err != nil {
			return nil, err
		}
		return g.AIHubRuntime.TestMCPServer(ctx, p), nil
	})
	reg("aihub.listGlobalRules", func(_ context.Context, _ json.RawMessage) (any, error) {
		return map[string]any{"rules": g.AIHubRuntime.ListGlobalRules()}, nil
	})
	reg("aihub.saveGlobalRule", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[struct {
			RuleID  string `json:"ruleId"`
			Content string `json:"content"`
		}](raw)
		if err != nil {
			return nil, err
		}
		rules, err := g.AIHubRuntime.SaveGlobalRule(ctx, p.RuleID, p.Content)
		return map[string]any{"rules": rules}, err
	})
}

func (g *RuntimeGraph) registerVisionRPC() {
	reg := g.RPCServer.Register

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
	reg("vision.upscaleBatch", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[vision.BatchUpscaleRequest](raw)
		if err != nil {
			return nil, err
		}
		return g.VisionRuntime.SubmitAIUpscaleBatch(p)
	})
	reg("vision.saveBlob", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := desktopipc.DecodeParams[vision.SaveBlobRequest](raw)
		if err != nil {
			return nil, err
		}
		return g.VisionRuntime.SaveBlob(p)
	})
}
