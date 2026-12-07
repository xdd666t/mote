package freebies

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"mote/backend/internal/core/contract"
)

// Contract 返回「羊毛雷达」独立业务模块的权威契约清单。
func Contract() contract.FeatureContract {
	return contract.FeatureContract{
		ID:               "freebies",
		RPCPrefixes:      []string{"freebies."},
		FrontendPkg:      "feature/freebies-ui",
		TraceConstPrefix: "Freebies",
		Trace: &contract.TraceNamespace{
			Prefix: "freebies",
			Defaults: map[string]string{
				"freebies.active_tool":     "overview",
				"freebies.radar_category":  "all",
				"freebies.radar_query":     "",
				"freebies.radar_only_diff": "false",
				"freebies.tasks_query":     "",
				"freebies.vault_query":     "",
			},
		},
		EventTopics: []contract.EventTopicEntry{
			{Topic: "freebies.updated", PayloadTS: "{ updatedAtMs: number }"},
			{Topic: "freebies.progress", PayloadTS: "Record<string, unknown>"},
			{Topic: "freebies.humanActionRequired", PayloadTS: "{ accountId: string; taskId: string; taskName: string; accountLabel: string; reason: string; windowOpen: boolean }"},
			{Topic: "freebies.navigateTool", PayloadTS: "{ tool: string }"},
		},
		RPCSchemas: []contract.RPCSchemaEntry{
			{Method: "freebies.snapshot", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
			{Method: "freebies.triggerAICheckinAll", ReqTS: "{ platformId: string }", RespTS: "Record<string, unknown>"},
			{Method: "freebies.refreshFeeds", ReqTS: "{ feedId?: string; force?: boolean }", RespTS: "{ results: unknown[] }"},
			{Method: "freebies.upsertFeed", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
			{Method: "freebies.deleteFeed", ReqTS: "{ id: string }", RespTS: "{ ok: boolean }"},
			{Method: "freebies.setOfferState", ReqTS: "Record<string, unknown>", RespTS: "{ ok: boolean }"},
			{Method: "freebies.upsertCustomOffer", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
			{Method: "freebies.deleteCustomOffer", ReqTS: "{ id: string }", RespTS: "{ ok: boolean }"},
			{Method: "freebies.parseCurl", ReqTS: "{ raw: string }", RespTS: "Record<string, unknown>"},
			{Method: "freebies.smartSetupSite", ReqTS: "{ input?: string; offerId?: string; accountLabel?: string }", RespTS: "Record<string, unknown>"},
			{Method: "freebies.pollLoginCapture", ReqTS: "{ accountId: string; forceConfirm?: boolean }", RespTS: "Record<string, unknown>"},
			{Method: "freebies.quickAddAccount", ReqTS: "{ taskId: string; label?: string }", RespTS: "Record<string, unknown>"},
			{Method: "freebies.upsertTask", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
			{Method: "freebies.deleteTask", ReqTS: "{ id: string }", RespTS: "{ ok: boolean }"},
			{Method: "freebies.upsertAccount", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
			{Method: "freebies.deleteAccount", ReqTS: "{ id: string; clearSession?: boolean }", RespTS: "{ ok: boolean }"},
			{Method: "freebies.runAccountCheckin", ReqTS: "{ accountId: string }", RespTS: "{ account: Record<string, unknown>; log: Record<string, unknown> }"},
			{Method: "freebies.runTaskCheckin", ReqTS: "{ taskId: string }", RespTS: "Record<string, unknown>"},
			{Method: "freebies.runAllDueCheckins", ReqTS: "{ includeAI?: boolean }", RespTS: "Record<string, unknown>"},
			{Method: "freebies.resetAccountCircuit", ReqTS: "{ accountId: string }", RespTS: "Record<string, unknown>"},
			{Method: "freebies.clearLogs", ReqTS: "Record<string, never>", RespTS: "{ ok: boolean }"},
			{Method: "freebies.openLoginCapture", ReqTS: "{ accountId: string; startUrl?: string }", RespTS: "{ ok: boolean }"},
			{Method: "freebies.captureAccountSession", ReqTS: "{ accountId: string; targetUrl?: string; localStorageKeys?: string[]; sessionStoreKeys?: string[]; closeAfter?: boolean }", RespTS: "{ account: Record<string, unknown>; cookieCount: number }"},
			{Method: "freebies.confirmHumanAction", ReqTS: "{ accountId: string }", RespTS: "Record<string, unknown>"},
			{Method: "freebies.closeSessionWindow", ReqTS: "{ accountId: string }", RespTS: "{ ok: boolean }"},
			{Method: "freebies.clearAccountSessionData", ReqTS: "{ accountId: string }", RespTS: "{ ok: boolean }"},
			{Method: "freebies.upsertVaultKey", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
			{Method: "freebies.smartImportVaultKey", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
			{Method: "freebies.syncVaultKeysFromTasks", ReqTS: "Record<string, never>", RespTS: "Record<string, unknown>"},
			{Method: "freebies.deleteVaultKey", ReqTS: "{ id: string }", RespTS: "{ ok: boolean }"},
			{Method: "freebies.probeVaultKey", ReqTS: "{ id: string }", RespTS: "Record<string, unknown>"},
			{Method: "freebies.probeAllVaultKeys", ReqTS: "Record<string, never>", RespTS: "{ total: number; healthy: number }"},
			{Method: "freebies.copyVaultSnippet", ReqTS: "{ id: string; format: string }", RespTS: "{ snippet: string }"},
			{Method: "freebies.updatePolicy", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
			{Method: "freebies.upsertProxy", ReqTS: "Record<string, unknown>", RespTS: "Record<string, unknown>"},
			{Method: "freebies.deleteProxy", ReqTS: "{ id: string }", RespTS: "{ ok: boolean }"},
			{Method: "freebies.testProxy", ReqTS: "{ id: string; probeUrl?: string }", RespTS: "Record<string, unknown>"},
		},
	}
}

// RegisterRPC 自治注册羊毛雷达模块全部 JSON-RPC 方法。
func (rt *Runtime) RegisterRPC(reg contract.RPCRegistrar) {
	bind := reg.Register

	bind("freebies.snapshot", func(ctx context.Context, _ json.RawMessage) (any, error) {
		return rt.Snapshot(ctx)
	})
	bind("freebies.triggerAICheckinAll", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ PlatformID string `json:"platformId"` }](raw)
		if err != nil {
			return nil, err
		}
		if rt.aiCheckins == nil {
			return nil, fmt.Errorf("AI 签到聚合接口未挂载")
		}
		res, err := rt.aiCheckins.TriggerPlatformCheckinAll(ctx, p.PlatformID, "freebies_overview")
		if err != nil {
			return nil, err
		}
		rt.notifyUpdated()
		return res, nil
	})
	bind("freebies.refreshFeeds", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			FeedID string `json:"feedId"`
			Force  bool   `json:"force"`
		}](raw)
		if err != nil {
			return nil, err
		}
		results, err := rt.RefreshFeeds(ctx, p.FeedID, p.Force)
		return map[string]any{"results": results}, err
	})
	bind("freebies.upsertFeed", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[FeedSource](raw)
		if err != nil {
			return nil, err
		}
		return rt.UpsertFeed(ctx, p)
	})
	bind("freebies.deleteFeed", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ ID string `json:"id"` }](raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, rt.DeleteFeed(ctx, p.ID)
	})
	bind("freebies.setOfferState", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[OfferState](raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, rt.SetOfferState(ctx, p)
	})
	bind("freebies.upsertCustomOffer", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[OfferItem](raw)
		if err != nil {
			return nil, err
		}
		return rt.UpsertCustomOffer(ctx, p)
	})
	bind("freebies.deleteCustomOffer", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ ID string `json:"id"` }](raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, rt.DeleteCustomOffer(ctx, p.ID)
	})
	bind("freebies.parseCurl", func(_ context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ Raw string `json:"raw"` }](raw)
		if err != nil {
			return nil, err
		}
		return ParseCurlCommand(p.Raw)
	})
	bind("freebies.smartSetupSite", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[SmartSetupSiteInput](raw)
		if err != nil {
			return nil, err
		}
		return rt.SmartSetupSite(ctx, p)
	})
	bind("freebies.pollLoginCapture", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			AccountID    string `json:"accountId"`
			ForceConfirm bool   `json:"forceConfirm"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return rt.PollLoginCapture(ctx, p.AccountID, p.ForceConfirm)
	})
	bind("freebies.quickAddAccount", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			TaskID string `json:"taskId"`
			Label  string `json:"label"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return rt.QuickAddAccount(ctx, p.TaskID, p.Label)
	})
	bind("freebies.upsertTask", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[CheckinTask](raw)
		if err != nil {
			return nil, err
		}
		return rt.UpsertTask(ctx, p)
	})
	bind("freebies.deleteTask", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ ID string `json:"id"` }](raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, rt.DeleteTask(ctx, p.ID)
	})
	bind("freebies.upsertAccount", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[AccountUpsertInput](raw)
		if err != nil {
			return nil, err
		}
		return rt.UpsertAccount(ctx, p)
	})
	bind("freebies.deleteAccount", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			ID           string `json:"id"`
			ClearSession bool   `json:"clearSession"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, rt.DeleteAccount(ctx, p.ID, p.ClearSession)
	})
	bind("freebies.runAccountCheckin", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ AccountID string `json:"accountId"` }](raw)
		if err != nil {
			return nil, err
		}
		acc, logEnt, err := rt.RunAccountCheckin(ctx, p.AccountID, "manual")
		if err != nil {
			return nil, err
		}
		return map[string]any{"account": acc, "log": logEnt}, nil
	})
	bind("freebies.runTaskCheckin", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ TaskID string `json:"taskId"` }](raw)
		if err != nil {
			return nil, err
		}
		return rt.RunTaskCheckin(ctx, p.TaskID, "manual")
	})
	bind("freebies.runAllDueCheckins", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ IncludeAI bool `json:"includeAI"` }](raw)
		if err != nil {
			return nil, err
		}
		return rt.RunAllDueCheckins(ctx, "manual", p.IncludeAI)
	})
	bind("freebies.resetAccountCircuit", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ AccountID string `json:"accountId"` }](raw)
		if err != nil {
			return nil, err
		}
		return rt.ResetAccountCircuit(ctx, p.AccountID)
	})
	bind("freebies.clearLogs", func(ctx context.Context, _ json.RawMessage) (any, error) {
		if err := rt.repo.clearLogs(ctx); err != nil {
			return nil, err
		}
		rt.notifyUpdated()
		return map[string]any{"ok": true}, nil
	})
	bind("freebies.openLoginCapture", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			AccountID string `json:"accountId"`
			StartURL  string `json:"startUrl"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, rt.OpenLoginCapture(ctx, p.AccountID, p.StartURL)
	})
	bind("freebies.captureAccountSession", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			AccountID        string   `json:"accountId"`
			TargetURL        string   `json:"targetUrl"`
			LocalStorageKeys []string `json:"localStorageKeys"`
			SessionStoreKeys []string `json:"sessionStoreKeys"`
			CloseAfter       bool     `json:"closeAfter"`
		}](raw)
		if err != nil {
			return nil, err
		}
		acc, cnt, err := rt.CaptureAccountSession(ctx, p.AccountID, p.TargetURL, p.LocalStorageKeys, p.SessionStoreKeys, p.CloseAfter)
		if err != nil {
			return nil, err
		}
		return map[string]any{"account": acc, "cookieCount": cnt}, nil
	})
	bind("freebies.confirmHumanAction", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ AccountID string `json:"accountId"` }](raw)
		if err != nil {
			return nil, err
		}
		return rt.ConfirmHumanAction(ctx, p.AccountID)
	})
	bind("freebies.closeSessionWindow", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ AccountID string `json:"accountId"` }](raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, rt.CloseSessionWindow(ctx, p.AccountID)
	})
	bind("freebies.clearAccountSessionData", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ AccountID string `json:"accountId"` }](raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, rt.ClearAccountSessionData(ctx, p.AccountID)
	})
	bind("freebies.upsertVaultKey", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[VaultKeyUpsertInput](raw)
		if err != nil {
			return nil, err
		}
		return rt.UpsertVaultKey(ctx, p)
	})
	bind("freebies.smartImportVaultKey", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[SmartVaultImportInput](raw)
		if err != nil {
			return nil, err
		}
		return rt.SmartImportVaultKey(ctx, p)
	})
	bind("freebies.syncVaultKeysFromTasks", func(ctx context.Context, _ json.RawMessage) (any, error) {
		return rt.SyncVaultKeysFromTasks(ctx)
	})
	bind("freebies.deleteVaultKey", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ ID string `json:"id"` }](raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, rt.DeleteVaultKey(ctx, p.ID)
	})
	bind("freebies.probeVaultKey", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ ID string `json:"id"` }](raw)
		if err != nil {
			return nil, err
		}
		return rt.ProbeVaultKey(ctx, p.ID)
	})
	bind("freebies.probeAllVaultKeys", func(ctx context.Context, _ json.RawMessage) (any, error) {
		total, healthy, err := rt.ProbeAllVaultKeys(ctx)
		if err != nil {
			return nil, err
		}
		return map[string]any{"total": total, "healthy": healthy}, nil
	})
	bind("freebies.copyVaultSnippet", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			ID     string `json:"id"`
			Format string `json:"format"`
		}](raw)
		if err != nil {
			return nil, err
		}
		snippet, err := rt.BuildVaultSnippet(ctx, p.ID, p.Format)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(snippet) == "" {
			return nil, fmt.Errorf("该条目尚未保存 API Key")
		}
		return map[string]any{"snippet": snippet}, nil
	})
	bind("freebies.updatePolicy", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[PolicyConfig](raw)
		if err != nil {
			return nil, err
		}
		return rt.UpdatePolicy(ctx, p)
	})
	bind("freebies.upsertProxy", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[ProxyUpsertInput](raw)
		if err != nil {
			return nil, err
		}
		return rt.UpsertProxy(ctx, p)
	})
	bind("freebies.deleteProxy", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct{ ID string `json:"id"` }](raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, rt.DeleteProxy(ctx, p.ID)
	})
	bind("freebies.testProxy", func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := contract.DecodeParams[struct {
			ID       string `json:"id"`
			ProbeURL string `json:"probeUrl"`
		}](raw)
		if err != nil {
			return nil, err
		}
		return rt.TestProxy(ctx, p.ID, p.ProbeURL)
	})
}
