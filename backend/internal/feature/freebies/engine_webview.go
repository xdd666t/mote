package freebies

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"mote/backend/internal/core/contract"
)

// OpenLoginCapture 为指定账号拉起独立隔离 WebView2 窗口，由用户完成正常登录与人机验证。
func (rt *Runtime) OpenLoginCapture(ctx context.Context, accountID string, startURL string) error {
	if rt.sessionHost == nil {
		return fmt.Errorf("当前无头环境未挂载隔离 WebView2 宿主")
	}
	acc, ok, err := rt.repo.getAccount(ctx, strings.TrimSpace(accountID))
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("未找到目标账号")
	}
	task, ok, err := rt.repo.getTask(ctx, acc.TaskID)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("未找到所属签到任务")
	}

	target := strings.TrimSpace(startURL)
	if target == "" && task.WebViewConfig != nil {
		target = firstNonEmpty(task.WebViewConfig.LoginURL, task.WebViewConfig.CheckinURL)
	}
	if target == "" {
		target = firstNonEmpty(task.SiteURL, func() string {
			if task.HTTPConfig != nil {
				return task.HTTPConfig.URL
			}
			return ""
		}())
	}
	if target == "" {
		return fmt.Errorf("未配置登录地址，请先填写站点 URL")
	}

	return rt.sessionHost.OpenLoginWindow(contract.FreebiesLoginSessionReq{
		SessionName: acc.SessionName,
		Title:       fmt.Sprintf("登录捕获 · %s (%s)", task.Name, acc.Label),
		StartURL:    target,
	})
}

// CaptureAccountSession 从该账号的隔离 WebView2 会话提取 Cookie（含 HttpOnly）与前端存储键，立即经 DPAPI 密文入库。
func (rt *Runtime) CaptureAccountSession(ctx context.Context, accountID string, targetURL string, lsKeys, ssKeys []string, closeAfter bool) (AccountView, int, error) {
	if rt.sessionHost == nil {
		return AccountView{}, 0, fmt.Errorf("当前无头环境未挂载隔离 WebView2 宿主")
	}
	acc, ok, err := rt.repo.getAccount(ctx, strings.TrimSpace(accountID))
	if err != nil {
		return AccountView{}, 0, err
	}
	if !ok {
		return AccountView{}, 0, fmt.Errorf("未找到目标账号")
	}
	task, ok, err := rt.repo.getTask(ctx, acc.TaskID)
	if err != nil {
		return AccountView{}, 0, err
	}
	if !ok {
		return AccountView{}, 0, fmt.Errorf("未找到所属签到任务")
	}

	if len(lsKeys) == 0 {
		if task.WebViewConfig != nil && len(task.WebViewConfig.LocalStorageKeys) > 0 {
			lsKeys = task.WebViewConfig.LocalStorageKeys
		} else {
			lsKeys = []string{"user", "token", "access_token", "auth_token", "new-api-user"}
		}
	}
	if len(ssKeys) == 0 && task.WebViewConfig != nil {
		ssKeys = task.WebViewConfig.SessionStoreKeys
	}
	effURL := firstNonEmpty(targetURL, task.SiteURL)
	if effURL == "" && task.HTTPConfig != nil {
		effURL = task.HTTPConfig.URL
	}

	captured, err := rt.sessionHost.CaptureSession(ctx, contract.FreebiesCaptureReq{
		SessionName:      acc.SessionName,
		TargetURL:        effURL,
		LocalStorageKeys: lsKeys,
		SessionStoreKeys: ssKeys,
		CloseAfter:       closeAfter,
	})
	if err != nil {
		return AccountView{}, 0, err
	}

	creds, _ := openCredentials(rt.vault, acc.CredSealed)
	if strings.TrimSpace(captured.CookieHeader) != "" {
		creds.Cookie = captured.CookieHeader
	}
	if len(captured.LocalStorage) > 0 {
		if creds.LocalStorage == nil {
			creds.LocalStorage = make(map[string]string)
		}
		for k, v := range captured.LocalStorage {
			creds.LocalStorage[k] = v
		}
		// 自动识别 NewAPI / OneAPI 常见的 localStorage.user JSON 中的 id 与 access_token
		if rawUser, exists := captured.LocalStorage["user"]; exists {
			var uObj map[string]any
			if json.Unmarshal([]byte(rawUser), &uObj) == nil {
				if uid, okID := extractJSONPathString(uObj, "id"); okID && uid != "" && creds.UserID == "" {
					creds.UserID = uid
				}
				if tok, okTok := extractJSONPathString(uObj, "access_token"); okTok && tok != "" && creds.Authorization == "" {
					creds.Authorization = "Bearer " + tok
				}
			}
		}
		if uid, okID := captured.LocalStorage["new-api-user"]; okID && strings.TrimSpace(uid) != "" {
			creds.UserID = strings.TrimSpace(uid)
		}
		if tok := firstNonEmpty(captured.LocalStorage["access_token"], captured.LocalStorage["token"], captured.LocalStorage["auth_token"]); tok != "" && creds.Authorization == "" {
			if strings.HasPrefix(strings.ToLower(tok), "bearer ") {
				creds.Authorization = tok
			} else {
				creds.Authorization = "Bearer " + tok
			}
		}
	}

	sealed, summary, err := sealCredentials(rt.vault, &creds)
	if err != nil {
		return AccountView{}, 0, err
	}
	acc.CredSealed = sealed
	acc.CredSummary = summary
	// 重新捕获凭据后自动解除熔断与人工等待状态
	acc.CircuitOpen = false
	acc.CircuitReason = ""
	acc.ConsecutiveAuthFailures = 0
	if acc.Status == StatusAuthExpired || acc.Status == StatusCircuitOpen || acc.Status == StatusNeedsHuman {
		acc.Status = StatusIdle
	}
	acc.LastMessage = fmt.Sprintf("已从隔离会话加密捕获凭据（Cookie %d 项）", len(captured.Cookies))

	saved, err := rt.repo.saveAccount(ctx, acc)
	if err != nil {
		return AccountView{}, 0, err
	}
	rt.clearHumanWait(saved.ID)
	rt.notifyUpdated()
	return rt.toAccountView(saved), len(captured.Cookies), nil
}

func (rt *Runtime) executeWebViewCheckin(ctx context.Context, task CheckinTask, acc AccountRecord) checkinExecOutcome {
	start := time.Now()
	if rt.sessionHost == nil {
		return checkinExecOutcome{Status: StatusFailed, Message: "当前无头环境无法运行隔离 WebView2 巡检", DurationMs: time.Since(start).Milliseconds()}
	}
	req := buildPageVisitReq(task, acc, rt.repo.getPolicy(ctx))
	if req.URL == "" {
		return checkinExecOutcome{Status: StatusFailed, Message: "WebView2 巡检配置缺少目标页面 URL", DurationMs: time.Since(start).Milliseconds()}
	}
	res, err := rt.sessionHost.RunPageVisitCheckin(ctx, req)
	out := checkinExecOutcome{
		Status:          res.Status,
		RewardText:      res.RewardText,
		Message:         res.Message,
		HumanReason:     res.HumanReason,
		HumanWindowOpen: res.WindowKeptOpen,
		DurationMs:      time.Since(start).Milliseconds(),
	}
	if err != nil && out.Status == "" {
		out.Status = StatusFailed
		out.Message = err.Error()
	}
	return out
}

// ConfirmHumanAction 在用户于弹出的隔离窗口完成人机验证或重新登录后，重新核验巡检结果并归档。
func (rt *Runtime) ConfirmHumanAction(ctx context.Context, accountID string) (AccountView, error) {
	if rt.sessionHost == nil {
		return AccountView{}, fmt.Errorf("未挂载隔离 WebView2 宿主")
	}
	acc, ok, err := rt.repo.getAccount(ctx, strings.TrimSpace(accountID))
	if err != nil {
		return AccountView{}, err
	}
	if !ok {
		return AccountView{}, fmt.Errorf("未找到目标账号")
	}
	task, ok, err := rt.repo.getTask(ctx, acc.TaskID)
	if err != nil {
		return AccountView{}, err
	}
	if !ok {
		return AccountView{}, fmt.Errorf("未找到所属签到任务")
	}

	req := buildPageVisitReq(task, acc, rt.repo.getPolicy(ctx))
	start := time.Now()
	res, err := rt.sessionHost.ConfirmHumanAction(ctx, acc.SessionName, req)
	if err != nil && res.Status == "" {
		return rt.toAccountView(acc), err
	}
	out := checkinExecOutcome{
		Status:          res.Status,
		RewardText:      res.RewardText,
		Message:         res.Message,
		HumanReason:     res.HumanReason,
		HumanWindowOpen: res.WindowKeptOpen,
		DurationMs:      time.Since(start).Milliseconds(),
	}
	updated, applyErr := rt.applyCheckinOutcome(ctx, task, acc, "human_confirm", out)
	if applyErr != nil {
		return AccountView{}, applyErr
	}
	return rt.toAccountView(updated), nil
}

func (rt *Runtime) CloseSessionWindow(ctx context.Context, accountID string) error {
	if rt.sessionHost == nil {
		return nil
	}
	acc, ok, err := rt.repo.getAccount(ctx, strings.TrimSpace(accountID))
	if err != nil || !ok {
		return err
	}
	rt.clearHumanWait(acc.ID)
	err = rt.sessionHost.CloseSessionWindow(acc.SessionName)
	rt.notifyUpdated()
	return err
}

func (rt *Runtime) ClearAccountSessionData(ctx context.Context, accountID string) error {
	if rt.sessionHost == nil {
		return nil
	}
	acc, ok, err := rt.repo.getAccount(ctx, strings.TrimSpace(accountID))
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("未找到目标账号")
	}
	rt.clearHumanWait(acc.ID)
	if err = rt.sessionHost.ClearSessionData(acc.SessionName); err != nil {
		return err
	}
	acc.LastMessage = "已清理该账号独立隔离 WebView2 缓存"
	_, _ = rt.repo.saveAccount(ctx, acc)
	rt.notifyUpdated()
	return nil
}

func buildPageVisitReq(task CheckinTask, acc AccountRecord, policy PolicyConfig) contract.FreebiesPageVisitReq {
	var wc WebViewCheckinConfig
	if task.WebViewConfig != nil {
		wc = *task.WebViewConfig
	}
	target := firstNonEmpty(wc.CheckinURL, wc.LoginURL, task.SiteURL)
	visible := wc.Visible || policy.ShowWebViewOnRun
	autoClicks := wc.AutoClickTexts
	if strings.TrimSpace(wc.ClickSelector) == "" && len(autoClicks) == 0 && task.TemplateID == "tpl_webview_auto" {
		autoClicks = defaultAutoClickKws
	}
	return contract.FreebiesPageVisitReq{
		SessionName:      acc.SessionName,
		Title:            fmt.Sprintf("受控巡检 · %s (%s)", task.Name, acc.Label),
		URL:              target,
		Visible:          visible,
		WaitMs:           wc.WaitMs,
		ClickSelector:    wc.ClickSelector,
		AutoClickTexts:   autoClicks,
		SuccessKeywords:  wc.SuccessKeywords,
		AlreadyKeywords:  wc.AlreadyKeywords,
		LoginURLKeywords: wc.LoginURLKeywords,
		RewardRegex:      wc.RewardRegex,
		TimeoutSec:       wc.TimeoutSec,
	}
}
