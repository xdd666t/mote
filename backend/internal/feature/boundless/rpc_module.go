package boundless

import (
	"context"
	"encoding/json"

	"mote/backend/internal/core/contract"
)

// Contract 返回 Mote 无界（Boundless）宿主融合管理模块的自治契约清单。
func Contract() contract.FeatureContract {
	return contract.FeatureContract{
		ID:          "boundless",
		RPCPrefixes: []string{"boundless."},
		FrontendPkg: "feature/boundless-ui",
		EventTopics: []contract.EventTopicEntry{
			{Topic: "boundless.updated", PayloadTS: "Record<string, unknown>"},
		},
		RPCSchemas: []contract.RPCSchemaEntry{
			{Method: "boundless.status", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
			{Method: "boundless.detectLocal", ReqTS: "Record<string, never>", RespTS: "{ found: boolean; sourcePath: string; binaryPath: string; webDistDir: string; kind: string }"},
			{Method: "boundless.install", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
			{Method: "boundless.mountLocal", ReqTS: "{ path: string }", RespTS: "Record<string, unknown>"},
			{Method: "boundless.mountRemote", ReqTS: "{ url: string; token?: string }", RespTS: "Record<string, unknown>"},
			{Method: "boundless.installArchive", ReqTS: "{ source: string; expectedSha256?: string }", RespTS: "Record<string, unknown>"},
			{Method: "boundless.setEnabledWorkshops", ReqTS: "{ workshopIds: string[] }", RespTS: "Record<string, unknown>"},
			{Method: "boundless.start", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
			{Method: "boundless.stop", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
			{Method: "boundless.ackInitialPins", ReqTS: "{ installId?: string }", RespTS: "Record<string, unknown>"},
			{Method: "boundless.checkUpdate", ReqTS: "{ manual?: boolean }", RespTS: "Record<string, unknown>"},
			{Method: "boundless.upgrade", ReqTS: "{ source?: string; expectedSha256?: string; force?: boolean; switchToManaged?: boolean }", RespTS: "Record<string, unknown>"},
			{Method: "boundless.skipUpdate", ReqTS: "{ version: string }", RespTS: "Record<string, unknown>"},
			{Method: "boundless.uninstall", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
		},
	}
}

// RegisterRPC 自治注册无界模块管理全部 JSON-RPC 方法。
func (r *Runtime) RegisterRPC(reg contract.RPCRegistrar) {
	bind := reg.Register

	bind("boundless.status", func(_ context.Context, _ json.RawMessage) (any, error) {
		return r.Snapshot(), nil
	})
	bind("boundless.detectLocal", func(_ context.Context, _ json.RawMessage) (any, error) {
		return DetectLocalBoundless(), nil
	})
	bind("boundless.install", func(ctx context.Context, _ json.RawMessage) (any, error) {
		return r.AutoInstall(ctx)
	})
	bind("boundless.mountLocal", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ Path string `json:"path"` }](raw)
		if err != nil {
			return nil, err
		}
		return r.MountLocal(ctx, p.Path)
	})
	bind("boundless.mountRemote", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			URL   string `json:"url"`
			Token string `json:"token"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.MountRemote(ctx, p.URL, p.Token)
	})
	bind("boundless.installArchive", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Source         string `json:"source"`
			ExpectedSHA256 string `json:"expectedSha256"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.InstallArchive(ctx, p.Source, p.ExpectedSHA256)
	})
	bind("boundless.setEnabledWorkshops", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			WorkshopIDs []string `json:"workshopIds"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.SetEnabledWorkshops(ctx, p.WorkshopIDs)
	})
	bind("boundless.start", func(ctx context.Context, _ json.RawMessage) (any, error) {
		return r.Start(ctx)
	})
	bind("boundless.stop", func(_ context.Context, _ json.RawMessage) (any, error) {
		return r.Stop(), nil
	})
	bind("boundless.ackInitialPins", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			InstallID string `json:"installId"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.AckInitialPins(ctx, p.InstallID)
	})
	bind("boundless.checkUpdate", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Manual *bool `json:"manual"`
		}](raw)
		if err != nil {
			return nil, err
		}
		manual := true
		if p.Manual != nil {
			manual = *p.Manual
		}
		return r.CheckUpdate(ctx, manual)
	})
	bind("boundless.upgrade", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[UpgradeOptions](raw)
		if err != nil {
			return nil, err
		}
		return r.Upgrade(ctx, p)
	})
	bind("boundless.skipUpdate", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Version string `json:"version"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.SkipUpdateVersion(ctx, p.Version)
	})
	bind("boundless.uninstall", func(ctx context.Context, _ json.RawMessage) (any, error) {
		return r.Uninstall(ctx)
	})
}
