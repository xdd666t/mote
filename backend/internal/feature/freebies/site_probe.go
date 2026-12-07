package freebies

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"mote/backend/internal/core/contract"
)

var (
	htmlTitleRe         = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	defaultAutoClickKws = []string{
		"每日签到", "立即签到", "一键签到", "签到领", "点此签到",
		"签到", "立即领取", "领取积分", "每日打卡", "Check in",
	}
	defaultLoginMarkers = []string{
		"/login", "/signin", "/sign-in", "/passport", "/oauth", "/auth/login", "/account/login",
	}
)

// RecommendedSite 描述自动签到工坊的「一键开启热门站点」卡片项。
type RecommendedSite struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Provider   string `json:"provider"`
	SiteURL    string `json:"siteUrl"`
	Category   string `json:"category"`
	ValueText  string `json:"valueText,omitempty"`
	ResetHour  int    `json:"resetHour"`
	OfferID    string `json:"offerId,omitempty"`
	Mode       string `json:"mode"`
	Configured bool   `json:"configured"`
}

type knownSitePreset struct {
	ID          string
	Name        string
	Provider    string
	HostMatch   string
	SiteURL     string
	LoginURL    string
	CheckinURL  string
	Category    string
	ValueText   string
	ResetHour   int
	AutoClicks  []string
	LoginKws    []string
	AlreadyKws  []string
	SuccessKws  []string
	RewardRegex string
}

var builtInSitePresets = []knownSitePreset{
	{
		ID:         "preset_modelscope",
		Name:       "魔搭社区",
		Provider:   "魔搭社区",
		HostMatch:  "modelscope.cn",
		SiteURL:    "https://modelscope.cn",
		LoginURL:   "https://modelscope.cn/login",
		CheckinURL: "https://modelscope.cn/my/overview",
		Category:   OfferCatDaily,
		ValueText:  "每日登录领 200 魔粒",
		ResetHour:  0,
		LoginKws:   []string{"/login", "passport.aliyun.com"},
		AlreadyKws: []string{"今日已签到", "已领取"},
	},
	{
		ID:         "preset_monkeycode",
		Name:       "长亭 MonkeyCode",
		Provider:   "长亭科技",
		HostMatch:  "monkeycode",
		SiteURL:    "https://monkeycode.chaitin.cn",
		LoginURL:   "https://monkeycode.chaitin.cn",
		CheckinURL: "https://monkeycode.chaitin.cn",
		Category:   OfferCatDaily,
		ValueText:  "每日签到领 100 积分",
		ResetHour:  0,
		AutoClicks: []string{"每日签到", "立即签到", "签到", "领取"},
		AlreadyKws: []string{"今日已签", "已签到", "已领取"},
		SuccessKws: []string{"签到成功", "领取成功", "已签到"},
	},
	{
		ID:         "preset_haimian",
		Name:       "海绵音乐",
		Provider:   "海绵音乐",
		HostMatch:  "haimian.com",
		SiteURL:    "https://www.haimian.com",
		LoginURL:   "https://www.haimian.com",
		CheckinURL: "https://www.haimian.com",
		Category:   OfferCatDaily,
		ValueText:  "每日登录领免费灵感积分",
		ResetHour:  5,
		AlreadyKws: []string{"今日已领", "已签到"},
	},
}

// BuildRecommendedSites 融合内置热门站点与羊毛雷达每日/周期项目，生成零配置一键开启列表。
func BuildRecommendedSites(offers []OfferItem, tasks []CheckinTask) []RecommendedSite {
	taskHosts := make(map[string]bool, len(tasks))
	linkedOffers := make(map[string]bool, len(tasks))
	for _, t := range tasks {
		if h := extractHostLower(t.SiteURL); h != "" {
			taskHosts[h] = true
		}
		if t.LinkedOfferID != "" {
			linkedOffers[t.LinkedOfferID] = true
		}
	}

	out := make([]RecommendedSite, 0, 12)
	seenHost := make(map[string]bool)
	seenName := make(map[string]bool)

	for _, p := range builtInSitePresets {
		host := extractHostLower(p.SiteURL)
		seenHost[host] = true
		seenName[strings.ToLower(strings.TrimSpace(p.Name))] = true
		out = append(out, RecommendedSite{
			ID:         p.ID,
			Name:       p.Name,
			Provider:   p.Provider,
			SiteURL:    p.SiteURL,
			Category:   p.Category,
			ValueText:  p.ValueText,
			ResetHour:  p.ResetHour,
			Mode:       TaskModeWebView,
			Configured: taskHosts[host],
		})
	}

	for _, o := range offers {
		if o.RemovedAt > 0 || o.TrackStatus == TrackIgnored || o.ClaimURL == "" {
			continue
		}
		if o.Category != OfferCatDaily && o.Category != OfferCatWeekly && o.Category != OfferCatMonthly {
			continue
		}
		host := extractHostLower(o.ClaimURL)
		displayName := firstNonEmpty(o.Provider, o.Title)
		nameKey := strings.ToLower(strings.TrimSpace(displayName))
		if host == "" || seenHost[host] || (nameKey != "" && seenName[nameKey]) {
			continue
		}
		seenHost[host] = true
		if nameKey != "" {
			seenName[nameKey] = true
		}
		out = append(out, RecommendedSite{
			ID:         "offer_" + o.ID,
			Name:       displayName,
			Provider:   o.Provider,
			SiteURL:    o.ClaimURL,
			Category:   o.Category,
			ValueText:  firstNonEmpty(o.ValueText, o.Title),
			ResetHour:  inferResetHour(o.Title + " " + o.HowToClaim),
			OfferID:    o.ID,
			Mode:       TaskModeWebView,
			Configured: linkedOffers[o.ID] || taskHosts[host],
		})
		if len(out) >= 12 {
			break
		}
	}
	return out
}

func (rt *Runtime) autoBuildTaskForURL(ctx context.Context, normURL string, parsed *url.URL, offer *OfferItem) (CheckinTask, string) {
	origin := parsed.Scheme + "://" + parsed.Host
	hostLower := strings.ToLower(parsed.Hostname())

	for _, p := range builtInSitePresets {
		if strings.Contains(hostLower, p.HostMatch) {
			cat := p.Category
			linkedID := ""
			if offer != nil {
				linkedID = offer.ID
				if offer.Category != OfferCatOther {
					cat = offer.Category
				}
			}
			return CheckinTask{
				Name:          p.Name,
				SiteURL:       p.SiteURL,
				Category:      cat,
				Mode:          TaskModeWebView,
				TemplateID:    p.ID,
				LinkedOfferID: linkedID,
				Enabled:       true,
				ResetHour:     p.ResetHour,
				WebViewConfig: &WebViewCheckinConfig{
					LoginURL:         p.LoginURL,
					CheckinURL:       p.CheckinURL,
					Visible:          false,
					WaitMs:           3200,
					AutoClickTexts:   p.AutoClicks,
					SuccessKeywords:  p.SuccessKws,
					AlreadyKeywords:  p.AlreadyKws,
					LoginURLKeywords: p.LoginKws,
					RewardRegex:      p.RewardRegex,
					TimeoutSec:       40,
				},
			}, "preset"
		}
	}

	if statusInfo, ok := rt.probeNewAPIStatus(ctx, origin); ok {
		name := firstNonEmpty(statusInfo.SystemName, func() string {
			if offer != nil {
				return firstNonEmpty(offer.Provider, offer.Title)
			}
			return ""
		}(), parsed.Hostname())
		divisor := statusInfo.QuotaPerUnit
		if divisor <= 0 {
			divisor = 500000
		}
		linkedID := ""
		if offer != nil {
			linkedID = offer.ID
		}
		return CheckinTask{
			Name:          name,
			SiteURL:       origin,
			Category:      OfferCatDaily,
			Mode:          TaskModeHTTP,
			TemplateID:    "tpl_newapi_standard",
			LinkedOfferID: linkedID,
			Enabled:       true,
			ResetHour:     0,
			HTTPConfig: &HTTPCheckinConfig{
				Method:           http.MethodPost,
				URL:              origin + "/api/user/checkin",
				ContentType:      "application/json",
				Headers:          map[string]string{"Accept": "application/json", "New-Api-User": "{{userId}}"},
				Body:             "{}",
				BalanceURL:       origin + "/api/user/self",
				BalanceMethod:    http.MethodGet,
				BalanceJSONPath:  "data.quota",
				BalanceDivisor:   divisor,
				BalanceUnit:      "$",
				SuccessJSONPath:  "success",
				SuccessExpected:  "true",
				SuccessKeywords:  []string{"签到成功", "success", "获得"},
				AlreadyKeywords:  []string{"已签到", "already", "重复签到"},
				AuthFailKeywords: []string{"未登录", "unauthorized", "无权进行此操作", "登录已过期"},
				RewardJSONPath:   "message",
				TimeoutSec:       20,
			},
			WebViewConfig: &WebViewCheckinConfig{
				LoginURL:         origin + "/login",
				CheckinURL:       origin,
				LocalStorageKeys: []string{"user", "token", "access_token", "new-api-user"},
			},
		}, "newapi"
	}

	siteName := ""
	cat := OfferCatDaily
	resetHour := 0
	linkedID := ""
	if offer != nil {
		siteName = firstNonEmpty(offer.Provider, offer.Title)
		if offer.Category == OfferCatWeekly || offer.Category == OfferCatMonthly {
			cat = offer.Category
		}
		resetHour = inferResetHour(offer.Title + " " + offer.HowToClaim)
		linkedID = offer.ID
	}
	if siteName == "" {
		siteName = firstNonEmpty(rt.fetchHTMLTitle(ctx, normURL), parsed.Hostname())
	}
	return CheckinTask{
		Name:          siteName,
		SiteURL:       origin,
		Category:      cat,
		Mode:          TaskModeWebView,
		TemplateID:    "tpl_webview_auto",
		LinkedOfferID: linkedID,
		Enabled:       true,
		ResetHour:     resetHour,
		WebViewConfig: &WebViewCheckinConfig{
			LoginURL:         normURL,
			CheckinURL:       normURL,
			Visible:          false,
			WaitMs:           3200,
			AutoClickTexts:   append([]string(nil), defaultAutoClickKws...),
			AlreadyKeywords:  []string{"今日已签到", "今日已签", "已领取", "已签到"},
			LoginURLKeywords: append([]string(nil), defaultLoginMarkers...),
			TimeoutSec:       40,
		},
	}, "webview"
}

type newAPIStatusInfo struct {
	SystemName   string
	QuotaPerUnit float64
}

func (rt *Runtime) probeNewAPIStatus(ctx context.Context, origin string) (newAPIStatusInfo, bool) {
	client, err := rt.buildHTTPClientForProxy(ctx, "", 4*time.Second)
	if err != nil {
		return newAPIStatusInfo{}, false
	}
	reqCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, origin+"/api/status", nil)
	if err != nil {
		return newAPIStatusInfo{}, false
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("User-Agent", "Mote-FreebiesProbe/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return newAPIStatusInfo{}, false
	}
	raw, readErr := readHTTPResponseBody(resp)
	_ = resp.Body.Close()
	if readErr != nil || resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return newAPIStatusInfo{}, false
	}
	var doc map[string]any
	if json.Unmarshal(raw, &doc) != nil {
		return newAPIStatusInfo{}, false
	}
	dataObj, ok := doc["data"].(map[string]any)
	if !ok {
		return newAPIStatusInfo{}, false
	}
	_, hasQuota := dataObj["quota_per_unit"]
	_, hasSysName := dataObj["system_name"]
	_, hasStart := dataObj["start_time"]
	if !hasQuota && !hasSysName && !hasStart {
		return newAPIStatusInfo{}, false
	}
	info := newAPIStatusInfo{}
	if s, okS := dataObj["system_name"].(string); okS {
		info.SystemName = strings.TrimSpace(s)
	}
	if q, okQ := asFloat64(dataObj["quota_per_unit"]); okQ && q > 0 {
		info.QuotaPerUnit = q
	}
	return info, true
}

func (rt *Runtime) fetchHTMLTitle(ctx context.Context, targetURL string) string {
	client, err := rt.buildHTTPClientForProxy(ctx, "", 3500*time.Millisecond)
	if err != nil {
		return ""
	}
	reqCtx, cancel := context.WithTimeout(ctx, 3500*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		return ""
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/131.0.0.0 Safari/537.36")
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ""
	}
	buf, _ := io.ReadAll(io.LimitReader(resp.Body, 48*1024))
	m := htmlTitleRe.FindSubmatch(buf)
	if len(m) < 2 {
		return ""
	}
	title := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(string(m[1]), "\n", " "), "\r", " "))
	if len([]rune(title)) > 28 {
		title = string([]rune(title)[:28])
	}
	return title
}

func isLoginSessionReady(task CheckinTask, snap contract.FreebiesCapturedSession) bool {
	if rawUser := strings.TrimSpace(snap.LocalStorage["user"]); rawUser != "" && strings.Contains(rawUser, "id") {
		return true
	}
	for _, k := range []string{"access_token", "token", "auth_token"} {
		if strings.TrimSpace(snap.LocalStorage[k]) != "" && !snap.HasLoginForm {
			return true
		}
	}
	if snap.HasLoginForm {
		return false
	}
	curLow := strings.ToLower(strings.TrimSpace(snap.CurrentURL))
	if curLow == "" || curLow == "about:blank" {
		return false
	}
	markers := defaultLoginMarkers
	if task.WebViewConfig != nil && len(task.WebViewConfig.LoginURLKeywords) > 0 {
		markers = task.WebViewConfig.LoginURLKeywords
	}
	for _, m := range markers {
		c := strings.ToLower(strings.TrimSpace(m))
		if c != "" && strings.Contains(curLow, c) {
			return false
		}
	}
	for _, ck := range snap.Cookies {
		n := strings.ToLower(strings.TrimSpace(ck.Name))
		if ck.HTTPOnly || strings.Contains(n, "session") || strings.Contains(n, "token") ||
			strings.Contains(n, "auth") || strings.Contains(n, "sid") || strings.Contains(n, "uid") ||
			strings.Contains(n, "login") || strings.Contains(n, "jwt") {
			return true
		}
	}
	return len(snap.Cookies) >= 2 && task.Mode == TaskModeWebView
}

func looksLikeCurlCommand(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	low := strings.ToLower(trimmed)
	return strings.HasPrefix(low, "curl ") || strings.HasPrefix(low, "curl.exe ") ||
		(strings.Contains(low, "http") && (strings.Contains(trimmed, " -H ") || strings.Contains(trimmed, " --header ")))
}

func normalizeSiteURL(raw string) (string, *url.URL, error) {
	s := strings.TrimSpace(raw)
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	parsed, err := url.Parse(s)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || !strings.Contains(parsed.Hostname(), ".") {
		return "", nil, fmt.Errorf("请输入有效的网站地址（例如 https://example.com）或 cURL 命令")
	}
	return s, parsed, nil
}

func extractHostLower(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	return strings.ToLower(strings.TrimPrefix(parsed.Hostname(), "www."))
}

func nextDefaultAccountLabel(taskID string, all []AccountRecord) string {
	count := 0
	for _, a := range all {
		if a.TaskID == taskID {
			count++
		}
	}
	if count == 0 {
		return "主号"
	}
	return fmt.Sprintf("账号 %d", count+1)
}

func resolveLoginStartURL(task CheckinTask) string {
	if task.WebViewConfig != nil {
		if u := firstNonEmpty(task.WebViewConfig.LoginURL, task.WebViewConfig.CheckinURL); u != "" {
			return u
		}
	}
	if task.SiteURL != "" {
		if isNewAPILikeTask(task) {
			return strings.TrimRight(task.SiteURL, "/") + "/login"
		}
		return task.SiteURL
	}
	if task.HTTPConfig != nil {
		return task.HTTPConfig.URL
	}
	return ""
}

func isNewAPILikeTask(task CheckinTask) bool {
	if task.TemplateID == "tpl_newapi_standard" {
		return true
	}
	if task.HTTPConfig != nil {
		low := strings.ToLower(task.HTTPConfig.URL)
		if strings.Contains(low, "/api/user/checkin") || strings.Contains(low, "/api/user/sign") {
			return true
		}
	}
	return false
}

func inferCurlTemplateID(cfg HTTPCheckinConfig) string {
	low := strings.ToLower(cfg.URL)
	if strings.Contains(low, "/api/user/checkin") || strings.Contains(low, "/api/user/sign") {
		return "tpl_newapi_standard"
	}
	return "tpl_http_custom"
}

func inferResetHour(text string) int {
	if strings.Contains(text, "5点") || strings.Contains(text, "05:00") {
		return 5
	}
	if strings.Contains(text, "8点") || strings.Contains(text, "08:00") || strings.Contains(strings.ToLower(text), "utc") {
		return 8
	}
	if strings.Contains(text, "10点") || strings.Contains(text, "10:00") {
		return 10
	}
	return 0
}
