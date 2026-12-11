package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"mote/backend/internal/ai/automation"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/contract"
)

// RPCDeps 聚合 AI 微内核注册 RPC 时可选的桌面窗口宿主端口。
type RPCDeps struct {
	UsageWindowHost       contract.PlatformUsageWindowHost
	TaskbarHost           contract.TaskbarMonitorHost
	PersistTaskbarPlatform func(ctx context.Context, platform string)
	FocusMainWindow       func(platform string) error
	HidePopover           func()
	BaseURL               func() string
}

// RegisterRPC 向统一 JSON-RPC 服务器注册全部平台无关的 ai.* 路由，并挂载所有 spi.CustomRPCCapable 平台特有路由。
func (r *Runtime) RegisterRPC(reg contract.RPCRegistrar, deps RPCDeps) {
	if r == nil || reg == nil {
		return
	}
	reg.AllowCORSHeaders(CoreContract().CORSHeaders...)

	reg.Register("ai.getOverview", func(ctx context.Context, _ json.RawMessage) (any, error) {
		return r.BuildOverview(ctx), nil
	})
	reg.Register("ai.getPlatformSnapshot", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.BuildPlatformSnapshot(ctx, p.Platform)
	})
	reg.Register("ai.reconcileAll", func(ctx context.Context, _ json.RawMessage) (any, error) {
		return r.ReconcileAll(ctx), nil
	})
	reg.Register("ai.reconcilePlatform", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
		}](raw)
		if err != nil {
			return nil, err
		}
		r.ReconcilePlatform(ctx, p.Platform)
		return r.BuildPlatformSnapshot(ctx, p.Platform)
	})

	reg.Register("ai.importLocal", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
			Target   string `json:"target"`
		}](raw)
		if err != nil {
			return nil, err
		}
		if _, err = r.ImportLocal(ctx, p.Platform, p.Target); err != nil {
			return nil, err
		}
		return r.BuildPlatformSnapshot(ctx, p.Platform)
	})
	reg.Register("ai.importAllLocal", func(ctx context.Context, _ json.RawMessage) (any, error) {
		ov, count := r.ImportAllLocal(ctx)
		return map[string]any{"importedCount": count, "overview": ov}, nil
	})
	reg.Register("ai.switchAccount", func(ctx context.Context, raw json.RawMessage) (any, error) {
		opts, err := contract.DecodeParams[spi.SwitchOptions](raw)
		if err != nil {
			return nil, err
		}
		return r.SwitchAccount(ctx, opts.Platform, opts.AccountID, opts)
	})
	reg.Register("ai.refreshAccount", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
			ID       string `json:"id"`
			Force    *bool  `json:"force"`
		}](raw)
		if err != nil {
			return nil, err
		}
		force := true
		if p.Force != nil {
			force = *p.Force
		}
		return r.RefreshAccountImmediate(ctx, p.Platform, p.ID, force)
	})
	reg.Register("ai.refreshAll", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Scope        string    `json:"scope"`
			Force        *bool     `json:"force"`
			VisibleKeys  *[]string `json:"visibleKeys"`
			PriorityKeys *[]string `json:"priorityKeys"`
		}](raw)
		if err != nil {
			return nil, err
		}
		force := true
		if p.Force != nil {
			force = *p.Force
		}
		sc := strings.ToLower(strings.TrimSpace(p.Scope))
		nowMs := time.Now().UnixMilli()
		var allTargets []automation.RefreshTarget
		manualAllCtx := spi.WithAutoRefreshSource(ctx, spi.RefreshSourceManualAll)
		for _, plug := range r.AllPlugins() {
			plat := plug.Descriptor().ID
			if sc != "" && sc != "all" && sc != plat {
				continue
			}
			accs, _ := r.Repo.ListAccounts(ctx, plat)
			rf, hasFilter := plug.(spi.RefreshFilterCapable)
			for _, a := range accs {
				proj := plug.ProjectAccount(a, nowMs)
				if !proj.CanRefresh {
					continue
				}
				if hasFilter && !rf.ShouldAutoRefreshAccount(manualAllCtx, a, force) {
					continue
				}
				allTargets = append(allTargets, automation.RefreshTarget{
					Platform:  plat,
					AccountID: a.ID,
					Label:     spi.NonEmptyOr(proj.Title, spi.NonEmptyOr(a.DisplayName, a.Identity)),
				})
			}
		}
		visibleKeys := p.VisibleKeys
		if visibleKeys == nil {
			visibleKeys = p.PriorityKeys
		}
		if visibleKeys != nil {
			vis, hid := automation.PartitionTargetsByVisibleOrder(allTargets, *visibleKeys)
			taskID := r.Automation.LaunchPhasedRefresh("refresh_all", vis, hid, force)
			return map[string]any{"taskId": taskID}, nil
		}
		taskID := r.Automation.LaunchAsyncRefreshTargets("refresh_all", allTargets, force)
		return map[string]any{"taskId": taskID}, nil
	})
	reg.Register("ai.cancelTask", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			TaskID string `json:"taskId"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": r.CancelTask(strings.TrimSpace(p.TaskID))}, nil
	})
	reg.Register("ai.refreshActiveOnForeground", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, _ := contract.DecodeParams[struct {
			Scope string `json:"scope"`
		}](raw)
		refreshed := r.Automation.RefreshActiveOnForeground(ctx, p.Scope)
		return map[string]any{"refreshed": refreshed}, nil
	})
	reg.Register("ai.recomputeLiveQuota", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
		}](raw)
		if err != nil {
			return nil, err
		}
		changed := r.Automation.RecomputeLiveQuota(ctx, p.Platform)
		if changed == nil {
			changed = []string{}
		}
		return map[string]any{"changedPlatforms": changed}, nil
	})
	reg.Register("ai.batchRefresh", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string   `json:"platform"`
			IDs      []string `json:"ids"`
			Force    *bool    `json:"force"`
		}](raw)
		if err != nil {
			return nil, err
		}
		force := true
		if p.Force != nil {
			force = *p.Force
		}
		plat := strings.ToLower(strings.TrimSpace(p.Platform))
		plug, hasPlug := r.Plugin(plat)
		nowMs := time.Now().UnixMilli()
		targets := make([]automation.RefreshTarget, 0, len(p.IDs))
		for _, id := range p.IDs {
			cleanID := strings.TrimSpace(id)
			if cleanID == "" {
				continue
			}
			label := cleanID
			if hasPlug {
				if acc, found, gErr := r.Repo.GetAccount(ctx, plat, cleanID); gErr == nil && found {
					proj := plug.ProjectAccount(acc, nowMs)
					if !proj.CanRefresh {
						continue
					}
					label = spi.NonEmptyOr(proj.Title, spi.NonEmptyOr(acc.DisplayName, acc.Identity))
				}
			}
			targets = append(targets, automation.RefreshTarget{Platform: plat, AccountID: cleanID, Label: label})
		}
		taskID := r.Automation.LaunchAsyncRefreshTargets("batch_refresh", targets, force)
		return map[string]any{"taskId": taskID}, nil
	})
	reg.Register("ai.deleteAccounts", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string   `json:"platform"`
			IDs      []string `json:"ids"`
		}](raw)
		if err != nil {
			return nil, err
		}
		plug, ok := r.Plugin(p.Platform)
		if !ok {
			return nil, fmt.Errorf("未注册的 AI 平台: %s", p.Platform)
		}
		if _, err = r.Repo.DeleteAccountsToRecycle(ctx, p.Platform, p.IDs, func(a spi.StoredAccount) (string, string) {
			proj := plug.ProjectAccount(a, 0)
			return spi.NonEmptyOr(proj.Title, a.Identity), proj.PlanLabel
		}); err != nil {
			return nil, err
		}
		return r.NotifyAndReturnPlatformSnapshot(ctx, p.Platform)
	})
	reg.Register("ai.reorderAccounts", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform   string   `json:"platform"`
			OrderedIDs []string `json:"orderedIds"`
		}](raw)
		if err != nil {
			return nil, err
		}
		if err = r.Repo.ReorderAccounts(ctx, p.Platform, p.OrderedIDs); err != nil {
			return nil, err
		}
		return r.NotifyAndReturnPlatformSnapshot(ctx, p.Platform)
	})
	reg.Register("ai.updateAccountMeta", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string   `json:"platform"`
			ID       string   `json:"id"`
			GroupID  *string  `json:"groupId"`
			Tags     []string `json:"tags"`
			Notes    string   `json:"notes"`
		}](raw)
		if err != nil {
			return nil, err
		}
		if err = r.Repo.UpdateAccountMeta(ctx, p.Platform, p.ID, p.Notes, p.Tags, p.GroupID); err != nil {
			return nil, err
		}
		return r.NotifyAndReturnPlatformSnapshot(ctx, p.Platform)
	})
	reg.Register("ai.batchUpdateTags", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string   `json:"platform"`
			IDs      []string `json:"ids"`
			Tags     []string `json:"tags"`
			Mode     string   `json:"mode"`
		}](raw)
		if err != nil {
			return nil, err
		}
		if err = r.Repo.BatchUpdateTags(ctx, p.Platform, p.IDs, p.Mode, p.Tags); err != nil {
			return nil, err
		}
		return r.NotifyAndReturnPlatformSnapshot(ctx, p.Platform)
	})
	reg.Register("ai.batchAssignGroup", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string   `json:"platform"`
			IDs      []string `json:"ids"`
			GroupID  string   `json:"groupId"`
		}](raw)
		if err != nil {
			return nil, err
		}
		if err = r.Repo.BatchAssignGroup(ctx, p.Platform, p.IDs, p.GroupID); err != nil {
			return nil, err
		}
		return r.NotifyAndReturnPlatformSnapshot(ctx, p.Platform)
	})

	// 客户端控制
	reg.Register("ai.stopClient", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
			Target   string `json:"target"`
		}](raw)
		if err != nil {
			return nil, err
		}
		plug, ok := r.Plugin(p.Platform)
		if !ok {
			return nil, fmt.Errorf("未注册的 AI 平台: %s", p.Platform)
		}
		if err = plug.StopClient(ctx, p.Target); err != nil {
			return nil, err
		}
		r.InvalidateReconcileCache()
		return r.BuildPlatformSnapshot(ctx, p.Platform)
	})
	reg.Register("ai.launchClient", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
			Target   string `json:"target"`
		}](raw)
		if err != nil {
			return nil, err
		}
		plug, ok := r.Plugin(p.Platform)
		if !ok {
			return nil, fmt.Errorf("未注册的 AI 平台: %s", p.Platform)
		}
		if err = plug.LaunchClient(ctx, p.Target); err != nil {
			return nil, err
		}
		r.InvalidateReconcileCache()
		return r.BuildPlatformSnapshot(ctx, p.Platform)
	})
	reg.Register("ai.restartClient", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
			Target   string `json:"target"`
		}](raw)
		if err != nil {
			return nil, err
		}
		plug, ok := r.Plugin(p.Platform)
		if !ok {
			return nil, fmt.Errorf("未注册的 AI 平台: %s", p.Platform)
		}
		_ = plug.StopClient(ctx, p.Target)
		if err = plug.LaunchClient(ctx, p.Target); err != nil {
			return nil, err
		}
		r.InvalidateReconcileCache()
		return r.BuildPlatformSnapshot(ctx, p.Platform)
	})

	// OAuth 通用流程
	reg.Register("ai.startOAuth", func(ctx context.Context, raw json.RawMessage) (any, error) {
		req, err := contract.DecodeParams[spi.StartOAuthReq](raw)
		if err != nil {
			return nil, err
		}
		plug, ok := r.Plugin(req.Platform)
		if !ok {
			return nil, fmt.Errorf("未注册的 AI 平台: %s", req.Platform)
		}
		oc, ok := plug.(spi.OAuthCapable)
		if !ok {
			return nil, fmt.Errorf("平台 %s 不支持 OAuth 登录", req.Platform)
		}
		return oc.StartOAuth(ctx, req)
	})
	reg.Register("ai.submitOAuthCallback", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform    string `json:"platform"`
			LoginID     string `json:"loginId"`
			CallbackURL string `json:"callbackUrl"`
		}](raw)
		if err != nil {
			return nil, err
		}
		plug, ok := r.Plugin(p.Platform)
		if !ok {
			return nil, fmt.Errorf("未注册的 AI 平台: %s", p.Platform)
		}
		oc, ok := plug.(spi.OAuthCapable)
		if !ok {
			return nil, fmt.Errorf("平台 %s 不支持 OAuth 回调", p.Platform)
		}
		if err = oc.SubmitOAuthCallback(ctx, p.LoginID, p.CallbackURL); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	})
	reg.Register("ai.cancelOAuth", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, _ := contract.DecodeParams[struct {
			LoginID string `json:"loginId"`
		}](raw)
		r.OAuth.Cancel(p.LoginID)
		for _, plug := range r.AllPlugins() {
			if oc, ok := plug.(spi.OAuthCapable); ok {
				oc.ClearPendingOAuth()
			}
		}
		return map[string]any{"ok": true}, nil
	})

	// 每日签到
	reg.Register("ai.getCheckinStatus", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
			ID       string `json:"id"`
		}](raw)
		if err != nil {
			return nil, err
		}
		plug, ok := r.Plugin(p.Platform)
		if !ok {
			return nil, fmt.Errorf("未注册的 AI 平台: %s", p.Platform)
		}
		cc, ok := plug.(spi.CheckinCapable)
		if !ok {
			return nil, fmt.Errorf("平台 %s 不支持签到", p.Platform)
		}
		acc, found, err := r.Repo.GetAccount(ctx, p.Platform, p.ID)
		if err != nil || !found {
			return nil, errors.New("账号不存在")
		}
		chkCtx := ctx
		if r.Proxy != nil {
			chkCtx = r.Proxy.WithAccountProxy(ctx, p.Platform, acc.ID)
		}
		return cc.GetCheckinStatus(chkCtx, acc)
	})
	reg.Register("ai.performCheckin", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
			ID       string `json:"id"`
		}](raw)
		if err != nil {
			return nil, err
		}
		plug, ok := r.Plugin(p.Platform)
		if !ok {
			return nil, fmt.Errorf("未注册的 AI 平台: %s", p.Platform)
		}
		cc, ok := plug.(spi.CheckinCapable)
		if !ok {
			return nil, fmt.Errorf("平台 %s 不支持签到", p.Platform)
		}
		acc, found, err := r.Repo.GetAccount(ctx, p.Platform, p.ID)
		if err != nil || !found {
			return nil, errors.New("账号不存在")
		}
		chkCtx := ctx
		if r.Proxy != nil {
			chkCtx = r.Proxy.WithAccountProxy(ctx, p.Platform, acc.ID)
		}
		st, err := cc.PerformCheckin(chkCtx, acc)
		if err != nil {
			return nil, err
		}
		snap, _ := r.NotifyAndReturnPlatformSnapshot(ctx, p.Platform)
		return map[string]any{"state": st, "snapshot": snap}, nil
	})
	reg.Register("ai.performCheckinAll", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
			Trigger  string `json:"trigger"`
		}](raw)
		if err != nil {
			return nil, err
		}
		plug, ok := r.Plugin(p.Platform)
		if !ok {
			return nil, fmt.Errorf("未注册的 AI 平台: %s", p.Platform)
		}
		cc, ok := plug.(spi.CheckinCapable)
		if !ok {
			return nil, fmt.Errorf("平台 %s 不支持签到", p.Platform)
		}
		logRec, err := cc.PerformCheckinAll(ctx, spi.NonEmptyOr(p.Trigger, "manual"))
		if err != nil {
			return nil, err
		}
		snap, _ := r.NotifyAndReturnPlatformSnapshot(ctx, p.Platform)
		return map[string]any{"log": logRec, "snapshot": snap}, nil
	})
	reg.Register("ai.listCheckinLogs", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return r.Repo.ListCheckinLogs(ctx, p.Platform)
	})
	reg.Register("ai.clearCheckinLogs", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
		}](raw)
		if err != nil {
			return nil, err
		}
		if err = r.Repo.ClearCheckinLogs(ctx, p.Platform); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	})

	// 分组与标签
	reg.Register("ai.upsertGroup", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
			ID       string `json:"id"`
			Name     string `json:"name"`
		}](raw)
		if err != nil {
			return nil, err
		}
		if _, err = r.Repo.UpsertGroup(ctx, p.Platform, p.ID, p.Name); err != nil {
			return nil, err
		}
		return r.NotifyAndReturnPlatformSnapshot(ctx, p.Platform)
	})
	reg.Register("ai.deleteGroup", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
			ID       string `json:"id"`
		}](raw)
		if err != nil {
			return nil, err
		}
		if err = r.Repo.DeleteGroup(ctx, p.ID); err != nil {
			return nil, err
		}
		return r.NotifyAndReturnPlatformSnapshot(ctx, p.Platform)
	})
	reg.Register("ai.upsertTag", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
			ID       string `json:"id"`
			Name     string `json:"name"`
		}](raw)
		if err != nil {
			return nil, err
		}
		if _, err = r.Repo.UpsertTag(ctx, p.Platform, p.ID, p.Name); err != nil {
			return nil, err
		}
		return r.NotifyAndReturnPlatformSnapshot(ctx, p.Platform)
	})
	reg.Register("ai.deleteTag", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			Platform string `json:"platform"`
			ID       string `json:"id"`
		}](raw)
		if err != nil {
			return nil, err
		}
		if err = r.Repo.DeleteTag(ctx, p.ID); err != nil {
			return nil, err
		}
		return r.NotifyAndReturnPlatformSnapshot(ctx, p.Platform)
	})

	// 回收站、历史回滚、设置、唤醒、代理、指纹、多开、传输与用量
	r.registerInfraRPC(reg)
	r.registerOpsRPC(reg, deps)

	// 挂载各平台自治注册的专属 RPC（如 codex.upsertApiKey / antigravity.installCli / qoder.bootstrapInstance）
	for _, plug := range r.AllPlugins() {
		if cp, ok := plug.(spi.CustomRPCCapable); ok {
			if c := cp.Contract(); len(c.CORSHeaders) > 0 {
				reg.AllowCORSHeaders(c.CORSHeaders...)
			}
			cp.RegisterRPC(reg)
		}
	}
}
