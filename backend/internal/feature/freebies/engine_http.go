package freebies

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type checkinExecOutcome struct {
	Status          string // ok | already | needs_human | auth_expired | failed
	RewardText      string
	BalanceText     string
	HTTPStatus      int
	Message         string
	HumanReason     string
	HumanWindowOpen bool
	RetryAfterSec   int
	DurationMs      int64
}

func (rt *Runtime) executeHTTPCheckin(ctx context.Context, task CheckinTask, acc AccountRecord) checkinExecOutcome {
	start := time.Now()
	cfg := task.HTTPConfig
	if cfg == nil || strings.TrimSpace(cfg.URL) == "" {
		return checkinExecOutcome{Status: StatusFailed, Message: "HTTP 签到配置缺少目标地址", DurationMs: time.Since(start).Milliseconds()}
	}
	parsedURL, err := url.Parse(strings.TrimSpace(cfg.URL))
	if err != nil || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") || parsedURL.Host == "" {
		return checkinExecOutcome{Status: StatusFailed, Message: "HTTP 签到地址仅支持 http:// 或 https://", DurationMs: time.Since(start).Milliseconds()}
	}

	creds, err := openCredentials(rt.vault, acc.CredSealed)
	if err != nil {
		return checkinExecOutcome{Status: StatusFailed, Message: "解密账号凭据失败: " + err.Error(), DurationMs: time.Since(start).Milliseconds()}
	}

	timeout := time.Duration(cfg.TimeoutSec) * time.Second
	if timeout <= 0 || timeout > 45*time.Second {
		timeout = 20 * time.Second
	}
	client, err := rt.buildHTTPClientForProxy(ctx, acc.ProxyID, timeout)
	if err != nil {
		return checkinExecOutcome{Status: StatusFailed, Message: err.Error(), DurationMs: time.Since(start).Milliseconds()}
	}

	method := strings.ToUpper(strings.TrimSpace(cfg.Method))
	if method == "" {
		method = http.MethodPost
	}
	reqURL := renderTemplateString(cfg.URL, creds, task.ResetHour)
	reqBodyStr := renderTemplateString(cfg.Body, creds, task.ResetHour)

	var bodyReader io.Reader
	if reqBodyStr != "" && method != http.MethodGet && method != http.MethodHead {
		bodyReader = bytes.NewBufferString(reqBodyStr)
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, method, reqURL, bodyReader)
	if err != nil {
		return checkinExecOutcome{Status: StatusFailed, Message: err.Error(), DurationMs: time.Since(start).Milliseconds()}
	}
	applyCheckinHeaders(req, cfg, creds, task.ResetHour)

	resp, err := client.Do(req)
	if err != nil {
		return checkinExecOutcome{Status: StatusFailed, Message: "网络请求失败: " + err.Error(), DurationMs: time.Since(start).Milliseconds()}
	}
	rawBody, readErr := readHTTPResponseBody(resp)
	_ = resp.Body.Close()
	if readErr != nil {
		return checkinExecOutcome{Status: StatusFailed, HTTPStatus: resp.StatusCode, Message: "读取响应失败: " + readErr.Error(), DurationMs: time.Since(start).Milliseconds()}
	}

	outcome := evaluateHTTPResponse(resp.StatusCode, resp.Header, rawBody, *cfg)
	outcome.DurationMs = time.Since(start).Milliseconds()

	if (outcome.Status == StatusOK || outcome.Status == StatusAlready) && strings.TrimSpace(cfg.BalanceURL) != "" {
		if bal, bErr := fetchHTTPBalance(ctx, client, *cfg, creds, task.ResetHour); bErr == nil && bal != "" {
			outcome.BalanceText = bal
		}
	}
	return outcome
}

func applyCheckinHeaders(req *http.Request, cfg *HTTPCheckinConfig, creds AccountCredentials, resetHour int) {
	req.Header.Set("Accept-Encoding", "gzip")
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
	}
	if cfg.ContentType != "" {
		req.Header.Set("Content-Type", cfg.ContentType)
	}
	for k, v := range cfg.Headers {
		key := strings.TrimSpace(k)
		if key == "" {
			continue
		}
		rendered := strings.TrimSpace(renderTemplateString(v, creds, resetHour))
		if rendered != "" {
			req.Header.Set(key, rendered)
		}
	}
	for k, v := range creds.Headers {
		key := strings.TrimSpace(k)
		if key != "" && strings.TrimSpace(v) != "" && req.Header.Get(key) == "" {
			req.Header.Set(key, strings.TrimSpace(v))
		}
	}
	if ck := strings.TrimSpace(creds.Cookie); ck != "" && req.Header.Get("Cookie") == "" {
		req.Header.Set("Cookie", ck)
	}
	if auth := strings.TrimSpace(creds.Authorization); auth != "" && req.Header.Get("Authorization") == "" {
		req.Header.Set("Authorization", auth)
	}
}

func renderTemplateString(tpl string, creds AccountCredentials, resetHour int) string {
	if !strings.Contains(tpl, "{{") {
		return tpl
	}
	repl := strings.NewReplacer(
		"{{cookie}}", creds.Cookie,
		"{{token}}", creds.Authorization,
		"{{authorization}}", creds.Authorization,
		"{{userId}}", creds.UserID,
		"{{date}}", logicalCheckinDate(time.Now(), resetHour),
	)
	out := repl.Replace(tpl)
	for k, v := range creds.Headers {
		out = strings.ReplaceAll(out, "{{header:"+k+"}}", v)
	}
	for k, v := range creds.LocalStorage {
		out = strings.ReplaceAll(out, "{{ls:"+k+"}}", v)
	}
	for k, v := range creds.Extra {
		out = strings.ReplaceAll(out, "{{extra:"+k+"}}", v)
	}
	return out
}

func readHTTPResponseBody(resp *http.Response) ([]byte, error) {
	var reader io.Reader = resp.Body
	if strings.EqualFold(resp.Header.Get("Content-Encoding"), "gzip") {
		gz, err := gzip.NewReader(resp.Body)
		if err != nil {
			return nil, err
		}
		defer gz.Close()
		reader = gz
	}
	return io.ReadAll(io.LimitReader(reader, 1024*1024))
}

func evaluateHTTPResponse(statusCode int, hdr http.Header, raw []byte, cfg HTTPCheckinConfig) checkinExecOutcome {
	bodyText := strings.TrimSpace(string(raw))
	lowerBody := strings.ToLower(bodyText)

	// 1. 优先识别人机挑战 / Turnstile / CAPTCHA（绝对禁止自动绕过，转 needs_human 交人工）
	if hdr.Get("Cf-Mitigated") == "challenge" ||
		strings.Contains(lowerBody, "challenges.cloudflare.com") ||
		strings.Contains(lowerBody, "cf-turnstile") ||
		strings.Contains(lowerBody, "just a moment") ||
		strings.Contains(lowerBody, "verify you are human") ||
		strings.Contains(lowerBody, "hcaptcha") ||
		strings.Contains(lowerBody, "geetest") {
		return checkinExecOutcome{
			Status:      StatusNeedsHuman,
			HTTPStatus:  statusCode,
			HumanReason: "目标接口触发 Cloudflare/人机挑战",
			Message:     "检测到站点人机验证，已自动暂停并转交人工处理",
		}
	}

	// 2. 限流 429 识别并尊重 Retry-After
	if statusCode == http.StatusTooManyRequests {
		ra := 60
		if v, err := strconv.Atoi(strings.TrimSpace(hdr.Get("Retry-After"))); err == nil && v > 0 && v <= 3600 {
			ra = v
		}
		return checkinExecOutcome{
			Status:        StatusFailed,
			HTTPStatus:    statusCode,
			RetryAfterSec: ra,
			Message:       fmt.Sprintf("触发站点限流 (HTTP 429)，已按退避保护等待 %ds", ra),
		}
	}

	// 3. 鉴权失效识别（推动熔断保护）
	if statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden {
		return checkinExecOutcome{
			Status:     StatusAuthExpired,
			HTTPStatus: statusCode,
			Message:    fmt.Sprintf("凭据失效或无权访问 (HTTP %d)，请重新捕获登录态", statusCode),
		}
	}

	var doc any
	hasJSON := json.Unmarshal(raw, &doc) == nil

	// 提取可读信息与奖励
	var apiMessage string
	if hasJSON {
		if m, ok := extractJSONPathString(doc, "message"); ok && m != "" {
			apiMessage = m
		} else if m, ok := extractJSONPathString(doc, "msg"); ok && m != "" {
			apiMessage = m
		}
	}
	rewardText := extractReward(doc, hasJSON, bodyText, cfg.RewardJSONPath, cfg.RewardRegex)

	// 检查业务级鉴权失败关键词
	authKws := cfg.AuthFailKeywords
	if len(authKws) == 0 {
		authKws = []string{"未登录", "unauthorized", "invalid token", "登录过期", "请先登录", "token expired"}
	}
	for _, kw := range authKws {
		c := strings.ToLower(strings.TrimSpace(kw))
		if c != "" && strings.Contains(lowerBody, c) {
			return checkinExecOutcome{
				Status:     StatusAuthExpired,
				HTTPStatus: statusCode,
				Message:    firstNonEmpty(apiMessage, "登录凭据已失效（匹配："+kw+"）"),
			}
		}
	}

	// 检查「今日已签到」关键词（即使 HTTP 200 且 success=false 如 NewAPI 重复签到也归类为 already）
	for _, kw := range cfg.AlreadyKeywords {
		c := strings.ToLower(strings.TrimSpace(kw))
		if c != "" && strings.Contains(lowerBody, c) {
			return checkinExecOutcome{
				Status:     StatusAlready,
				HTTPStatus: statusCode,
				RewardText: rewardText,
				Message:    firstNonEmpty(apiMessage, "今日已签到"),
			}
		}
	}

	if statusCode < 200 || statusCode >= 300 {
		return checkinExecOutcome{
			Status:     StatusFailed,
			HTTPStatus: statusCode,
			Message:    fmt.Sprintf("HTTP %d: %s", statusCode, firstNonEmpty(apiMessage, truncateSnippet(bodyText, 120))),
		}
	}

	// JSONPath 精确断言
	if strings.TrimSpace(cfg.SuccessJSONPath) != "" && hasJSON {
		val, ok := extractJSONPathString(doc, cfg.SuccessJSONPath)
		exp := strings.TrimSpace(cfg.SuccessExpected)
		if exp == "" {
			exp = "true"
		}
		if ok && strings.EqualFold(strings.TrimSpace(val), exp) {
			return checkinExecOutcome{
				Status:     StatusOK,
				HTTPStatus: statusCode,
				RewardText: rewardText,
				Message:    firstNonEmpty(apiMessage, "签到成功"),
			}
		}
		return checkinExecOutcome{
			Status:     StatusFailed,
			HTTPStatus: statusCode,
			Message:    firstNonEmpty(apiMessage, fmt.Sprintf("断言未通过 (%s=%q, 期望 %q)", cfg.SuccessJSONPath, val, exp)),
		}
	}

	// 关键词断言
	if len(cfg.SuccessKeywords) > 0 {
		for _, kw := range cfg.SuccessKeywords {
			c := strings.ToLower(strings.TrimSpace(kw))
			if c != "" && strings.Contains(lowerBody, c) {
				return checkinExecOutcome{
					Status:     StatusOK,
					HTTPStatus: statusCode,
					RewardText: rewardText,
					Message:    firstNonEmpty(apiMessage, "签到成功"),
				}
			}
		}
		return checkinExecOutcome{
			Status:     StatusFailed,
			HTTPStatus: statusCode,
			Message:    firstNonEmpty(apiMessage, "响应未匹配成功关键词"),
		}
	}

	return checkinExecOutcome{
		Status:     StatusOK,
		HTTPStatus: statusCode,
		RewardText: rewardText,
		Message:    firstNonEmpty(apiMessage, "请求成功 (HTTP 2xx)"),
	}
}

func fetchHTTPBalance(ctx context.Context, client *http.Client, cfg HTTPCheckinConfig, creds AccountCredentials, resetHour int) (string, error) {
	bURL := renderTemplateString(cfg.BalanceURL, creds, resetHour)
	method := strings.ToUpper(strings.TrimSpace(cfg.BalanceMethod))
	if method == "" {
		method = http.MethodGet
	}
	reqCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, method, bURL, nil)
	if err != nil {
		return "", err
	}
	applyCheckinHeaders(req, &cfg, creds, resetHour)
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	raw, err := readHTTPResponseBody(resp)
	_ = resp.Body.Close()
	if err != nil || resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("balance HTTP %d", resp.StatusCode)
	}
	var doc any
	if err = json.Unmarshal(raw, &doc); err != nil {
		return "", err
	}
	path := strings.TrimSpace(cfg.BalanceJSONPath)
	if path == "" {
		path = "data.quota"
	}
	val, ok := extractJSONPathValue(doc, path)
	if !ok {
		return "", fmt.Errorf("missing path %s", path)
	}
	if num, isNum := asFloat64(val); isNum {
		if cfg.BalanceDivisor > 0 {
			num = num / cfg.BalanceDivisor
		}
		unit := strings.TrimSpace(cfg.BalanceUnit)
		if unit == "$" || unit == "¥" {
			return fmt.Sprintf("%s%.2f", unit, num), nil
		}
		if unit != "" {
			return fmt.Sprintf("%.2f %s", num, unit), nil
		}
		return fmt.Sprintf("%.2f", num), nil
	}
	return fmt.Sprintf("%v", val), nil
}

func extractReward(doc any, hasJSON bool, bodyText, jsonPath, regexRaw string) string {
	if strings.TrimSpace(jsonPath) != "" && hasJSON {
		if v, ok := extractJSONPathString(doc, jsonPath); ok && v != "" {
			return truncateSnippet(v, 60)
		}
	}
	if strings.TrimSpace(regexRaw) != "" {
		if re, err := regexp.Compile(regexRaw); err == nil {
			if m := re.FindStringSubmatch(bodyText); len(m) > 1 {
				return strings.TrimSpace(m[1])
			} else if len(m) == 1 {
				return strings.TrimSpace(m[0])
			}
		}
	}
	return ""
}

func extractJSONPathValue(doc any, path string) (any, bool) {
	cur := doc
	for _, seg := range strings.Split(strings.TrimSpace(path), ".") {
		seg = strings.TrimSpace(seg)
		if seg == "" {
			continue
		}
		switch node := cur.(type) {
		case map[string]any:
			next, ok := node[seg]
			if !ok {
				return nil, false
			}
			cur = next
		case []any:
			idx, err := strconv.Atoi(seg)
			if err != nil || idx < 0 || idx >= len(node) {
				return nil, false
			}
			cur = node[idx]
		default:
			return nil, false
		}
	}
	return cur, true
}

func extractJSONPathString(doc any, path string) (string, bool) {
	v, ok := extractJSONPathValue(doc, path)
	if !ok || v == nil {
		return "", false
	}
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t), true
	case bool:
		return strconv.FormatBool(t), true
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10), true
		}
		return strconv.FormatFloat(t, 'f', -1, 64), true
	default:
		return fmt.Sprintf("%v", t), true
	}
}

func asFloat64(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case int:
		return float64(t), true
	case int64:
		return float64(t), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
		return f, err == nil
	default:
		return 0, false
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func truncateSnippet(s string, maxLen int) string {
	clean := strings.TrimSpace(s)
	if len(clean) <= maxLen {
		return clean
	}
	return clean[:maxLen] + "..."
}
