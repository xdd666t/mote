package desktophost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"mote/backend/internal/core/contract"
)

type domProbeReport struct {
	URL           string `json:"url"`
	Title         string `json:"title"`
	TextSample    string `json:"textSample"`
	HumanDetected bool   `json:"humanDetected"`
	HumanReason   string `json:"humanReason"`
	HasLoginForm  bool   `json:"hasLoginForm"`
	Clicked       bool   `json:"clicked"`
}

func (m *FreebiesSessionManager) evaluateVisitWindow(ctx context.Context, win *mygo.Window, req contract.FreebiesPageVisitReq) (contract.FreebiesPageVisitResult, error) {
	page := win.Page()
	if page == nil {
		win.Close()
		return contract.FreebiesPageVisitResult{Status: "failed", Message: "WebView 页面句柄不可用"}, nil
	}
	rep, err := probeVisitDOM(ctx, page, "", nil)
	if err != nil {
		win.Close()
		return contract.FreebiesPageVisitResult{Status: "failed", Message: "页面状态探测失败: " + err.Error()}, err
	}

	if rep.HumanDetected {
		win.Show()
		win.Focus()
		return contract.FreebiesPageVisitResult{
			Status:         "needs_human",
			CurrentURL:     rep.URL,
			PageTitle:      rep.Title,
			Message:        "检测到人机验证，已自动暂停并弹出隔离窗口交由您完成",
			HumanReason:    rep.HumanReason,
			WindowKeptOpen: true,
		}, nil
	}

	if isLoginRedirect(rep.URL, rep.HasLoginForm, req.LoginURLKeywords) {
		win.Show()
		win.Focus()
		return contract.FreebiesPageVisitResult{
			Status:         "auth_expired",
			CurrentURL:     rep.URL,
			PageTitle:      rep.Title,
			Message:        "站点登录态已失效，请在弹出的隔离窗口重新登录",
			HumanReason:    "登录态失效",
			WindowKeptOpen: true,
		}, nil
	}

	if sel := strings.TrimSpace(req.ClickSelector); sel != "" || len(req.AutoClickTexts) > 0 {
		if clickedRep, cErr := probeVisitDOM(ctx, page, sel, req.AutoClickTexts); cErr == nil && clickedRep.Clicked {
			select {
			case <-time.After(2200 * time.Millisecond):
			case <-ctx.Done():
			}
			if afterRep, aErr := probeVisitDOM(ctx, page, "", nil); aErr == nil {
				rep = afterRep
			}
		}
	}

	if rep.HumanDetected {
		win.Show()
		win.Focus()
		return contract.FreebiesPageVisitResult{
			Status:         "needs_human",
			CurrentURL:     rep.URL,
			PageTitle:      rep.Title,
			Message:        "点击签到后触发人机验证，已暂停并交由您接管",
			HumanReason:    rep.HumanReason,
			WindowKeptOpen: true,
		}, nil
	}

	res := classifyVisitReport(rep, req)
	win.Close()
	return res, nil
}

func probeVisitDOM(ctx context.Context, page *mygo.Page, clickSelector string, autoClickTexts []string) (domProbeReport, error) {
	var rep domProbeReport
	selJSON, _ := json.Marshal(clickSelector)
	textsJSON, _ := json.Marshal(autoClickTexts)
	script := fmt.Sprintf(`(() => {
		const href = String(location.href || "");
		const title = String(document.title || "");
		const text = String((document.body && document.body.innerText) || "").slice(0, 12000);
		let humanDetected = false;
		let humanReason = "";
		if (/challenges\.cloudflare\.com/i.test(href) || /just a moment|attention required|verify you are human|安全验证|人机验证/i.test(title)) {
			humanDetected = true;
			humanReason = "Cloudflare/站点人机挑战";
		} else if (document.querySelector('iframe[src*="turnstile"], iframe[src*="hcaptcha"], iframe[src*="recaptcha"], iframe[src*="geetest"], .cf-turnstile, #cf-challenge-running, .geetest_panel')) {
			humanDetected = true;
			humanReason = "页面出现验证码/滑块组件";
		}
		const hasLoginForm = Boolean(document.querySelector('input[type="password"]'));
		let clicked = false;
		const sel = %s;
		const autoTexts = %s;
		if (sel && !humanDetected) {
			try {
				const el = document.querySelector(sel);
				if (el && typeof el.click === "function") {
					el.click();
					clicked = true;
				}
			} catch (_) {}
		} else if (Array.isArray(autoTexts) && autoTexts.length > 0 && !humanDetected) {
			try {
				const candidates = Array.from(document.querySelectorAll('button, [role="button"], a'));
				const norm = (s) => String(s || "").replace(/\s+/g, " ").trim().toLowerCase();
				const wanted = autoTexts.map(norm).filter(Boolean);
				const isVisible = (el) => {
					const st = window.getComputedStyle(el);
					if (!st || st.display === "none" || st.visibility === "hidden" || st.opacity === "0") return false;
					if (el.disabled || el.getAttribute("aria-disabled") === "true") return false;
					const r = el.getBoundingClientRect();
					return r.width > 12 && r.height > 12;
				};
				let best = null;
				for (const kw of wanted) {
					for (const el of candidates) {
						if (!isVisible(el)) continue;
						const t = norm(el.innerText || el.textContent);
						if (!t || t.length > 24) continue;
						if (t.includes("已签到") || t.includes("已领取") || t.includes("明天")) continue;
						if (t === kw || t.includes(kw)) {
							best = el;
							break;
						}
					}
					if (best) break;
				}
				if (best && typeof best.click === "function") {
					best.click();
					clicked = true;
				}
			} catch (_) {}
		}
		return JSON.stringify({
			url: href,
			title,
			textSample: text,
			humanDetected,
			humanReason,
			hasLoginForm,
			clicked
		});
	})()`, string(selJSON), string(textsJSON))

	evalCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	val, err := page.EvalContext(evalCtx, script)
	if err != nil {
		return rep, err
	}
	raw, ok := val.(string)
	if !ok || raw == "" {
		return rep, errors.New("空 DOM 探测返回")
	}
	if err = json.Unmarshal([]byte(raw), &rep); err != nil {
		return rep, err
	}
	return rep, nil
}

func isLoginRedirect(currentURL string, hasPasswordInput bool, customMarkers []string) bool {
	lower := strings.ToLower(strings.TrimSpace(currentURL))
	markers := customMarkers
	if len(markers) == 0 {
		markers = defaultLoginPathMarkers
	}
	for _, m := range markers {
		clean := strings.ToLower(strings.TrimSpace(m))
		if clean != "" && strings.Contains(lower, clean) {
			return true
		}
	}
	return hasPasswordInput
}

func classifyVisitReport(rep domProbeReport, req contract.FreebiesPageVisitReq) contract.FreebiesPageVisitResult {
	combined := rep.Title + "\n" + rep.TextSample
	lowerCombined := strings.ToLower(combined)

	var rewardText string
	if rxRaw := strings.TrimSpace(req.RewardRegex); rxRaw != "" {
		if re, err := regexp.Compile(rxRaw); err == nil {
			if match := re.FindStringSubmatch(combined); len(match) > 1 {
				rewardText = strings.TrimSpace(match[1])
			} else if len(match) == 1 {
				rewardText = strings.TrimSpace(match[0])
			}
		}
	}

	for _, kw := range req.AlreadyKeywords {
		c := strings.ToLower(strings.TrimSpace(kw))
		if c != "" && strings.Contains(lowerCombined, c) {
			return contract.FreebiesPageVisitResult{
				Status:     "already",
				CurrentURL: rep.URL,
				PageTitle:  rep.Title,
				RewardText: rewardText,
				Message:    "今日已领取（匹配关键词：" + kw + "）",
			}
		}
	}
	for _, kw := range req.SuccessKeywords {
		c := strings.ToLower(strings.TrimSpace(kw))
		if c != "" && strings.Contains(lowerCombined, c) {
			return contract.FreebiesPageVisitResult{
				Status:     "ok",
				CurrentURL: rep.URL,
				PageTitle:  rep.Title,
				RewardText: rewardText,
				Message:    "页面巡检签到成功（匹配：" + kw + "）",
			}
		}
	}

	if len(req.SuccessKeywords) == 0 {
		return contract.FreebiesPageVisitResult{
			Status:     "ok",
			CurrentURL: rep.URL,
			PageTitle:  rep.Title,
			RewardText: rewardText,
			Message:    "隔离登录态页面访问完成",
		}
	}
	return contract.FreebiesPageVisitResult{
		Status:     "failed",
		CurrentURL: rep.URL,
		PageTitle:  rep.Title,
		RewardText: rewardText,
		Message:    "页面已加载但未匹配到预期成功文案",
	}
}
