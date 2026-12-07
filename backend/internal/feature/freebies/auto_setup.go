package freebies

import (
	"context"
	"fmt"
	"strings"

	"mote/backend/internal/core/contract"
)

// SmartSetupSiteInput 描述零表单一键托管输入（支持网址、cURL 或羊毛雷达 offerId）。
type SmartSetupSiteInput struct {
	Input        string `json:"input"`
	OfferID      string `json:"offerId,omitempty"`
	AccountLabel string `json:"accountLabel,omitempty"`
}

// SmartSetupSiteResult 描述一键托管后的即时状态与下一步最小人工指引。
type SmartSetupSiteResult struct {
	Status           string      `json:"status"` // ready | needs_login | needs_human | failed
	DetectedProtocol string      `json:"detectedProtocol"`
	SiteName         string      `json:"siteName"`
	Task             CheckinTask `json:"task"`
	Account          AccountView `json:"account"`
	GuideText        string      `json:"guideText,omitempty"`
	Message          string      `json:"message"`
	CanSyncKeys      bool        `json:"canSyncKeys,omitempty"`
}

// PollLoginCaptureResult 描述隔离窗口登录态自动轮询回执。
type PollLoginCaptureResult struct {
	Status      string      `json:"status"` // waiting | ready | needs_human | window_closed | failed
	Account     AccountView `json:"account"`
	Message     string      `json:"message"`
	GuideText   string      `json:"guideText,omitempty"`
	CookieCount int         `json:"cookieCount,omitempty"`
	CanSyncKeys bool        `json:"canSyncKeys,omitempty"`
}

// SmartSetupSite 零表单一键托管入口：自动识别 cURL / NewAPI 公益站 / 已知热门站 / 通用网页站，
// 自动创建任务与账号；若无凭据则一步拉起隔离登录窗等待用户完成登录。
func (rt *Runtime) SmartSetupSite(ctx context.Context, in SmartSetupSiteInput) (SmartSetupSiteResult, error) {
	raw := strings.TrimSpace(in.Input)
	var offer *OfferItem
	if oid := strings.TrimSpace(in.OfferID); oid != "" {
		if offers, err := rt.repo.listOffers(ctx); err == nil {
			for i := range offers {
				if offers[i].ID == oid {
					offer = &offers[i]
					break
				}
			}
		}
	}
	if raw == "" && offer != nil {
		raw = strings.TrimSpace(offer.ClaimURL)
	}
	if raw == "" {
		return SmartSetupSiteResult{}, fmt.Errorf("请输入站点网址或粘贴 cURL")
	}

	if looksLikeCurlCommand(raw) {
		return rt.smartSetupFromCurl(ctx, raw, strings.TrimSpace(in.AccountLabel))
	}

	normURL, parsedURL, err := normalizeSiteURL(raw)
	if err != nil {
		return SmartSetupSiteResult{}, err
	}

	tasks, _ := rt.repo.listTasks(ctx)
	accs, _ := rt.repo.listAccounts(ctx)
	targetHost := strings.ToLower(parsedURL.Hostname())

	var task CheckinTask
	var foundExisting bool
	detectedProtocol := "webview"
	for _, t := range tasks {
		if (offer != nil && t.LinkedOfferID == offer.ID) || (targetHost != "" && extractHostLower(t.SiteURL) == targetHost) {
			task = t
			foundExisting = true
			if isNewAPILikeTask(t) {
				detectedProtocol = "newapi"
			} else {
				detectedProtocol = t.Mode
			}
			break
		}
	}

	if !foundExisting {
		built, proto := rt.autoBuildTaskForURL(ctx, normURL, parsedURL, offer)
		savedTask, saveErr := rt.UpsertTask(ctx, built)
		if saveErr != nil {
			return SmartSetupSiteResult{}, saveErr
		}
		task = savedTask
		detectedProtocol = proto
	}

	label := strings.TrimSpace(in.AccountLabel)
	if label == "" {
		label = nextDefaultAccountLabel(task.ID, accs)
	}
	acc, err := rt.UpsertAccount(ctx, AccountUpsertInput{
		TaskID:  task.ID,
		Label:   label,
		Enabled: true,
	})
	if err != nil {
		return SmartSetupSiteResult{}, err
	}

	guide := fmt.Sprintf("请在弹出的安全窗口中登录「%s」（扫码或验证码均可），登录完成后会自动加密接管并试跑签到", task.Name)
	if rt.sessionHost != nil {
		loginURL := resolveLoginStartURL(task)
		if openErr := rt.OpenLoginCapture(ctx, acc.ID, loginURL); openErr != nil {
			return SmartSetupSiteResult{
				Status:           "failed",
				DetectedProtocol: detectedProtocol,
				SiteName:         task.Name,
				Task:             task,
				Account:          acc,
				Message:          "已建好任务，但打开登录窗口失败: " + openErr.Error(),
				CanSyncKeys:      isNewAPILikeTask(task),
			}, nil
		}
	}

	return SmartSetupSiteResult{
		Status:           "needs_login",
		DetectedProtocol: detectedProtocol,
		SiteName:         task.Name,
		Task:             task,
		Account:          acc,
		GuideText:        guide,
		Message:          fmt.Sprintf("已自动识别并配置「%s」，等待在安全窗口中完成一次登录", task.Name),
		CanSyncKeys:      isNewAPILikeTask(task),
	}, nil
}

// QuickAddAccount 为已有任务零表单新增隔离小号并直接拉起登录窗。
func (rt *Runtime) QuickAddAccount(ctx context.Context, taskID string, label string) (SmartSetupSiteResult, error) {
	task, ok, err := rt.repo.getTask(ctx, strings.TrimSpace(taskID))
	if err != nil {
		return SmartSetupSiteResult{}, err
	}
	if !ok {
		return SmartSetupSiteResult{}, fmt.Errorf("未找到目标签到任务")
	}
	accs, _ := rt.repo.listAccounts(ctx)
	cleanLabel := strings.TrimSpace(label)
	if cleanLabel == "" {
		cleanLabel = nextDefaultAccountLabel(task.ID, accs)
	}
	acc, err := rt.UpsertAccount(ctx, AccountUpsertInput{
		TaskID:  task.ID,
		Label:   cleanLabel,
		Enabled: true,
	})
	if err != nil {
		return SmartSetupSiteResult{}, err
	}
	if rt.sessionHost != nil {
		_ = rt.OpenLoginCapture(ctx, acc.ID, resolveLoginStartURL(task))
	}
	proto := task.Mode
	if isNewAPILikeTask(task) {
		proto = "newapi"
	}
	return SmartSetupSiteResult{
		Status:           "needs_login",
		DetectedProtocol: proto,
		SiteName:         task.Name,
		Task:             task,
		Account:          acc,
		GuideText:        fmt.Sprintf("请在弹出的独立窗口中登录「%s · %s」，登录成功后会自动接管（与主号完全隔离防串号）", task.Name, acc.Label),
		Message:          fmt.Sprintf("已创建独立账号「%s」，请在新窗口中登录", acc.Label),
		CanSyncKeys:      isNewAPILikeTask(task),
	}, nil
}

// PollLoginCapture 非破坏性地探测隔离登录窗口是否已完成登录；一旦检测到登录成功（或用户点击手动确认），
// 自动加密捕获凭据、关闭窗口并立即试跑一次签到验证。
func (rt *Runtime) PollLoginCapture(ctx context.Context, accountID string, forceConfirm bool) (PollLoginCaptureResult, error) {
	if rt.sessionHost == nil {
		return PollLoginCaptureResult{}, fmt.Errorf("当前无头环境未挂载隔离 WebView2 宿主")
	}
	acc, ok, err := rt.repo.getAccount(ctx, strings.TrimSpace(accountID))
	if err != nil {
		return PollLoginCaptureResult{}, err
	}
	if !ok {
		return PollLoginCaptureResult{}, fmt.Errorf("未找到目标账号")
	}
	task, ok, err := rt.repo.getTask(ctx, acc.TaskID)
	if err != nil {
		return PollLoginCaptureResult{}, err
	}
	if !ok {
		return PollLoginCaptureResult{}, fmt.Errorf("未找到所属签到任务")
	}

	lsKeys := []string{"user", "token", "access_token", "auth_token", "new-api-user"}
	if task.WebViewConfig != nil && len(task.WebViewConfig.LocalStorageKeys) > 0 {
		lsKeys = task.WebViewConfig.LocalStorageKeys
	}
	effURL := firstNonEmpty(task.SiteURL, func() string {
		if task.HTTPConfig != nil {
			return task.HTTPConfig.URL
		}
		return ""
	}())

	inspected, err := rt.sessionHost.InspectLoginSession(ctx, contract.FreebiesCaptureReq{
		SessionName:      acc.SessionName,
		TargetURL:        effURL,
		LocalStorageKeys: lsKeys,
		CloseAfter:       false,
	})
	if err != nil {
		return PollLoginCaptureResult{
			Status:  "waiting",
			Account: rt.toAccountView(acc),
			Message: "正在等待页面稳定...",
		}, nil
	}

	if !forceConfirm && !inspected.WindowOpen {
		return PollLoginCaptureResult{
			Status:  "window_closed",
			Account: rt.toAccountView(acc),
			Message: "登录窗口已关闭，如需继续请点击「去登录」重新打开",
		}, nil
	}

	if !forceConfirm && !isLoginSessionReady(task, inspected) {
		return PollLoginCaptureResult{
			Status:  "waiting",
			Account: rt.toAccountView(acc),
			Message: "正在等待您在安全窗口中完成登录...",
		}, nil
	}

	capView, cookieCount, err := rt.CaptureAccountSession(ctx, acc.ID, effURL, lsKeys, nil, true)
	if err != nil {
		return PollLoginCaptureResult{
			Status:  "failed",
			Account: rt.toAccountView(acc),
			Message: "捕获登录态失败: " + err.Error(),
		}, nil
	}

	runView, _, runErr := rt.RunAccountCheckin(ctx, acc.ID, "auto_setup")
	if runErr != nil {
		return PollLoginCaptureResult{
			Status:      "ready",
			Account:     capView,
			CookieCount: cookieCount,
			Message:     fmt.Sprintf("已加密接管登录态（Cookie %d 项），后台将在错峰时段自动签到", cookieCount),
			CanSyncKeys: isNewAPILikeTask(task),
		}, nil
	}
	if runView.Status == StatusNeedsHuman {
		return PollLoginCaptureResult{
			Status:      "needs_human",
			Account:     runView,
			CookieCount: cookieCount,
			GuideText:   fmt.Sprintf("「%s」弹出人机验证，请在新窗口勾选通过后点击「我已完成」", task.Name),
			Message:     firstNonEmpty(runView.LastMessage, "需要完成一次人机验证"),
			CanSyncKeys: isNewAPILikeTask(task),
		}, nil
	}
	if runView.Status == StatusOK || runView.Status == StatusAlready {
		msg := fmt.Sprintf("托管完成！「%s」%s", task.Name, firstNonEmpty(runView.LastMessage, "已完成今日签到"))
		if runView.LastBalanceText != "" {
			msg += " · 余额 " + runView.LastBalanceText
		}
		return PollLoginCaptureResult{
			Status:      "ready",
			Account:     runView,
			CookieCount: cookieCount,
			Message:     msg,
			CanSyncKeys: isNewAPILikeTask(task),
		}, nil
	}
	return PollLoginCaptureResult{
		Status:      "ready",
		Account:     runView,
		CookieCount: cookieCount,
		Message:     fmt.Sprintf("已接管「%s」登录态，首次试跑提示：%s（可稍后重试或微调）", task.Name, firstNonEmpty(runView.LastMessage, "已保存")),
		CanSyncKeys: isNewAPILikeTask(task),
	}, nil
}

func (rt *Runtime) smartSetupFromCurl(ctx context.Context, rawCurl, accountLabel string) (SmartSetupSiteResult, error) {
	parsed, err := ParseCurlCommand(rawCurl)
	if err != nil {
		return SmartSetupSiteResult{}, err
	}
	tasks, _ := rt.repo.listTasks(ctx)
	accs, _ := rt.repo.listAccounts(ctx)
	targetHost := extractHostLower(parsed.SiteURL)

	var task CheckinTask
	var found bool
	for _, t := range tasks {
		if targetHost != "" && extractHostLower(t.SiteURL) == targetHost && t.Mode == TaskModeHTTP {
			task = t
			found = true
			break
		}
	}
	if !found {
		saved, saveErr := rt.UpsertTask(ctx, CheckinTask{
			Name:       parsed.SuggestedName,
			SiteURL:    parsed.SiteURL,
			Category:   OfferCatDaily,
			Mode:       TaskModeHTTP,
			TemplateID: inferCurlTemplateID(parsed.HTTPConfig),
			Enabled:    true,
			ResetHour:  0,
			HTTPConfig: &parsed.HTTPConfig,
		})
		if saveErr != nil {
			return SmartSetupSiteResult{}, saveErr
		}
		task = saved
	}
	label := accountLabel
	if label == "" {
		label = nextDefaultAccountLabel(task.ID, accs)
	}
	acc, err := rt.UpsertAccount(ctx, AccountUpsertInput{
		TaskID:      task.ID,
		Label:       label,
		Enabled:     true,
		Credentials: &parsed.ExtractedSecrets,
	})
	if err != nil {
		return SmartSetupSiteResult{}, err
	}

	runView, _, runErr := rt.RunAccountCheckin(ctx, acc.ID, "auto_setup")
	if runErr != nil {
		return SmartSetupSiteResult{
			Status:           "ready",
			DetectedProtocol: "http_curl",
			SiteName:         task.Name,
			Task:             task,
			Account:          acc,
			Message:          "已自动导入 cURL 并加密保存凭据",
			CanSyncKeys:      isNewAPILikeTask(task),
		}, nil
	}
	st := "ready"
	if runView.Status == StatusNeedsHuman {
		st = "needs_human"
	}
	return SmartSetupSiteResult{
		Status:           st,
		DetectedProtocol: "http_curl",
		SiteName:         task.Name,
		Task:             task,
		Account:          runView,
		Message:          fmt.Sprintf("已自动导入「%s」并验证：%s", task.Name, firstNonEmpty(runView.LastMessage, "已就绪")),
		CanSyncKeys:      isNewAPILikeTask(task),
	}, nil
}
