package aihub

import (
	"context"
	"encoding/json"

	"mote/backend/internal/core/contract"
)

// RPCHostDeps 是宿主层向 AIHub 注入的可选窗口桥接端口。
type RPCHostDeps struct {
	FocusMainWindow         func(platform string) error
	OnSelectTaskbarPlatform func(platform string)
	OpenUsageWindow         func(target contract.PlatformUsageWindowTarget) (bool, error)
	CloseUsageWindow        func()
	MinimizeUsageWindow     func()
	MaximizeUsageWindow     func()
}

// RegisterRPC 将 AIHub 工坊全部 RPC 处理器自治挂载到统一 IPC 路由器。
func (r *Runtime) RegisterRPC(reg contract.RPCRegistrar, deps RPCHostDeps) {
	bind := reg.Register

	bind("aihub.snapshot", func(_ context.Context, _ json.RawMessage) (any, error) {
		return r.Snapshot(), nil
	})
	bind("aihub.updateSettings", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[SettingsPatchInput](raw)
		if err != nil {
			return nil, err
		}
		return r.UpdateSettings(ctx, p)
	})
	bind("aihub.importLocal", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
			Target   string `json:"target"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.ImportLocalWithTarget(ctx, p.Platform, p.Target)
	})
	bind("aihub.importTokens", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
			Raw      string `json:"raw"`
			Variant  string `json:"variant"`
			Channel  string `json:"channel"`
		}](raw)
		if err != nil {
			return nil, err
		}
		hint := p.Platform
		if p.Platform == PlatformTrae && p.Variant != "" {
			hint = p.Variant
		} else if p.Platform == PlatformQoder && p.Channel != "" {
			hint = p.Channel
		}
		snap, cnt, err := r.ImportTokens(ctx, hint, p.Raw)
		return map[string]any{"snapshot": snap, "importedCount": cnt}, err
	})
	bind("aihub.startOAuth", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[StartOAuthOptions](raw)
		if err != nil {
			return nil, err
		}
		return r.StartOAuthWithOptions(ctx, p)
	})
	bind("aihub.submitOAuthCallback", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform    string `json:"platform"`
			LoginID     string `json:"loginId"`
			CallbackURL string `json:"callbackUrl"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.SubmitOAuthCallback(ctx, p.Platform, p.LoginID, p.CallbackURL)
	})
	bind("aihub.cancelOAuth", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			LoginID string `json:"loginId"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.CancelOAuth(p.LoginID), nil
	})
	bind("aihub.upsertCodexApiKey", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[CodexAPIKeyInput](raw)
		if err != nil {
			return nil, err
		}
		return r.UpsertCodexAPIKey(ctx, p)
	})
	bind("aihub.deleteAccount", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
			ID       string `json:"id"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.DeleteAccount(ctx, p.Platform, p.ID)
	})
	bind("aihub.reorderAccounts", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform   string   `json:"platform"`
			OrderedIDs []string `json:"orderedIds"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.ReorderAccounts(ctx, p.Platform, p.OrderedIDs)
	})
	bind("aihub.updateAccountMeta", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string   `json:"platform"`
			ID       string   `json:"id"`
			Notes    string   `json:"notes"`
			Tags     []string `json:"tags"`
			GroupID  *string  `json:"groupId"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.UpdateAccountMeta(ctx, p.Platform, p.ID, p.Notes, p.Tags, p.GroupID)
	})
	bind("aihub.refreshAccount", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
			ID       string `json:"id"`
			Force    bool   `json:"force"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.RefreshAccount(ctx, p.Platform, p.ID, p.Force)
	})
	bind("aihub.refreshAll", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Scope       string    `json:"scope"`
			Force       bool      `json:"force"`
			VisibleKeys *[]string `json:"visibleKeys,omitempty"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.RefreshAllWithOrder(ctx, p.Scope, p.Force, p.VisibleKeys)
	})
	bind("aihub.switchAccount", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[SwitchAccountOptions](raw)
		if err != nil {
			return nil, err
		}
		return r.SwitchAccountWithOptions(ctx, p)
	})
	bind("aihub.workbuddyCheckinStatus", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			ID string `json:"id"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.GetWorkBuddyCheckinStatus(ctx, p.ID)
	})
	bind("aihub.workbuddyCheckin", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			ID string `json:"id"`
		}](raw)
		if err != nil {
			return nil, err
		}
		snap, state, err := r.PerformWorkBuddyCheckin(ctx, p.ID)
		return map[string]any{"snapshot": snap, "state": state}, err
	})
	bind("aihub.exportAccounts", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
		}](raw)
		if err != nil {
			return nil, err
		}
		content, err := r.ExportAccounts(p.Platform)
		return map[string]any{"content": content}, err
	})

	r.registerTransferRPC(reg)
	r.registerAdvancedRPC(reg, deps)
}
