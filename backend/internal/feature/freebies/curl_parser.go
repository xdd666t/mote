package freebies

import (
	"fmt"
	"net/url"
	"sort"
	"strings"
)

// ParseCurlCommand 解析浏览器 DevTools 复制的 cURL 命令（兼容 bash 与 Windows cmd 转义），
// 自动分离「可复用的非敏感 HTTP 签到模板」与「需经 DPAPI 密封的账号凭据」。
func ParseCurlCommand(raw string) (CurlParseResult, error) {
	text := normalizeCurlInput(raw)
	tokens := tokenizeShellArgs(text)
	if len(tokens) == 0 {
		return CurlParseResult{}, fmt.Errorf("请输入有效的 cURL 命令")
	}

	start := 0
	if strings.EqualFold(tokens[0], "curl") || strings.EqualFold(tokens[0], "curl.exe") {
		start = 1
	}

	cfg := HTTPCheckinConfig{
		Method:           "",
		Headers:          make(map[string]string),
		SuccessKeywords:  []string{"success", "成功", "ok", "已签到"},
		AlreadyKeywords:  []string{"已签到", "already", "重复签到", "今日已领"},
		AuthFailKeywords: []string{"未登录", "unauthorized", "登录过期", "invalid token", "请先登录"},
		TimeoutSec:       20,
	}
	secrets := AccountCredentials{
		Headers: make(map[string]string),
	}
	var detectedSecrets []string
	var bodyParts []string
	var warnings []string
	var targetURL string

	addSecretName := func(name string) {
		for _, s := range detectedSecrets {
			if strings.EqualFold(s, name) {
				return
			}
		}
		detectedSecrets = append(detectedSecrets, name)
	}

	for i := start; i < len(tokens); i++ {
		tok := tokens[i]
		nextVal := func() (string, bool) {
			if i+1 < len(tokens) {
				i++
				return tokens[i], true
			}
			return "", false
		}

		switch tok {
		case "-X", "--request":
			if v, ok := nextVal(); ok {
				cfg.Method = strings.ToUpper(strings.TrimSpace(v))
			}
		case "-H", "--header":
			if v, ok := nextVal(); ok {
				idx := strings.IndexByte(v, ':')
				if idx <= 0 {
					continue
				}
				k := strings.TrimSpace(v[:idx])
				val := strings.TrimSpace(v[idx+1:])
				low := strings.ToLower(k)
				if low == "content-length" || low == "accept-encoding" || low == "host" || low == "connection" {
					continue
				}
				if low == "content-type" {
					cfg.ContentType = val
				}
				if low == "cookie" {
					secrets.Cookie = val
					addSecretName("Cookie")
				} else if low == "authorization" {
					secrets.Authorization = val
					addSecretName("Authorization")
				} else if low == "new-api-user" || low == "rix-api-user" || low == "veloera-user" {
					secrets.UserID = val
					cfg.Headers[k] = "{{userId}}"
					addSecretName(k)
				} else if isSensitiveHeaderName(k) {
					secrets.Headers[k] = val
					cfg.Headers[k] = "{{header:" + k + "}}"
					addSecretName(k)
				} else {
					cfg.Headers[k] = val
				}
			}
		case "-b", "--cookie":
			if v, ok := nextVal(); ok {
				secrets.Cookie = strings.TrimSpace(v)
				addSecretName("Cookie")
			}
		case "-d", "--data", "--data-raw", "--data-binary", "--data-urlencode":
			if v, ok := nextVal(); ok {
				bodyParts = append(bodyParts, v)
				if cfg.Method == "" {
					cfg.Method = "POST"
				}
			}
		case "--url":
			if v, ok := nextVal(); ok {
				targetURL = strings.TrimSpace(v)
			}
		case "-A", "--user-agent":
			if v, ok := nextVal(); ok {
				cfg.Headers["User-Agent"] = v
			}
		case "-e", "--referer":
			if v, ok := nextVal(); ok {
				cfg.Headers["Referer"] = v
			}
		case "-u", "--user":
			if _, ok := nextVal(); ok {
				warnings = append(warnings, "检测到 Basic Auth 参数 (-u)，建议改用 Authorization 加密凭据")
			}
		case "--compressed", "-s", "--silent", "-S", "--show-error", "-L", "--location", "-i", "--include", "-k", "--insecure", "-v", "--verbose":
			// 忽略无关开关
		default:
			if strings.HasPrefix(tok, "-") {
				continue
			}
			if targetURL == "" && (strings.HasPrefix(tok, "http://") || strings.HasPrefix(tok, "https://")) {
				targetURL = strings.TrimSpace(tok)
			}
		}
	}

	if targetURL == "" {
		return CurlParseResult{}, fmt.Errorf("未在 cURL 中识别到 http:// 或 https:// 请求地址")
	}
	parsed, err := url.Parse(targetURL)
	if err != nil || parsed.Host == "" {
		return CurlParseResult{}, fmt.Errorf("cURL 中的请求地址无效: %s", targetURL)
	}
	if cfg.Method == "" {
		cfg.Method = "GET"
	}
	cfg.URL = targetURL
	if len(bodyParts) > 0 {
		cfg.Body = strings.Join(bodyParts, "&")
	}

	// 自动识别 NewAPI / OneAPI 签到路径并预填充余额接口与 JSONPath 断言
	lowerPath := strings.ToLower(parsed.Path)
	if strings.Contains(lowerPath, "/api/user/checkin") || strings.Contains(lowerPath, "/api/user/sign") {
		cfg.SuccessJSONPath = "success"
		cfg.SuccessExpected = "true"
		cfg.BalanceURL = parsed.Scheme + "://" + parsed.Host + "/api/user/self"
		cfg.BalanceMethod = "GET"
		cfg.BalanceJSONPath = "data.quota"
		cfg.BalanceDivisor = 500000
		cfg.BalanceUnit = "$"
	}

	sort.Strings(detectedSecrets)
	siteURL := parsed.Scheme + "://" + parsed.Host
	if len(secrets.Headers) == 0 {
		secrets.Headers = nil
	}
	if len(detectedSecrets) == 0 {
		warnings = append(warnings, "未在 cURL 中发现 Cookie 或 Authorization 头，如目标站需登录请通过隔离窗口捕获或手动填写凭据")
	}

	return CurlParseResult{
		SiteURL:             siteURL,
		SuggestedName:       parsed.Host + " 每日签到",
		HTTPConfig:          cfg,
		ExtractedSecrets:    secrets,
		DetectedSecretNames: detectedSecrets,
		Warnings:            warnings,
	}, nil
}

func normalizeCurlInput(raw string) string {
	s := strings.ReplaceAll(raw, "\r\n", "\n")
	// 合并 bash 续行符 \ + newline
	s = strings.ReplaceAll(s, "\\\n", " ")
	// 合并 Windows cmd 续行符 ^ + newline 并还原常见 ^ 转义
	s = strings.ReplaceAll(s, "^\n", " ")
	if strings.Contains(s, `^"`) || strings.Contains(s, `^&`) {
		repl := strings.NewReplacer(`^"`, `"`, `^&`, `&`, `^|`, `|`, `^<`, `<`, `^>`, `>`, `^^`, `^`, `^%`, `%`)
		s = repl.Replace(s)
	}
	return strings.TrimSpace(s)
}

func tokenizeShellArgs(input string) []string {
	var out []string
	var cur strings.Builder
	inSingle := false
	inDouble := false
	inDollarSingle := false
	hasToken := false

	flush := func() {
		if hasToken {
			out = append(out, cur.String())
			cur.Reset()
			hasToken = false
		}
	}

	runes := []rune(input)
	for i := 0; i < len(runes); i++ {
		ch := runes[i]
		if inSingle {
			if ch == '\'' {
				inSingle = false
			} else {
				cur.WriteRune(ch)
			}
			continue
		}
		if inDollarSingle {
			if ch == '\\' && i+1 < len(runes) {
				i++
				cur.WriteRune(runes[i])
			} else if ch == '\'' {
				inDollarSingle = false
			} else {
				cur.WriteRune(ch)
			}
			continue
		}
		if inDouble {
			if ch == '\\' && i+1 < len(runes) {
				next := runes[i+1]
				if next == '"' || next == '\\' || next == '$' || next == '`' {
					i++
					cur.WriteRune(next)
					continue
				}
			}
			if ch == '"' {
				inDouble = false
			} else {
				cur.WriteRune(ch)
			}
			continue
		}

		switch ch {
		case ' ', '\t', '\n':
			flush()
		case '$':
			if i+1 < len(runes) && runes[i+1] == '\'' {
				inDollarSingle = true
				hasToken = true
				i++
			} else {
				cur.WriteRune(ch)
				hasToken = true
			}
		case '\'':
			inSingle = true
			hasToken = true
		case '"':
			inDouble = true
			hasToken = true
		case '\\':
			if i+1 < len(runes) {
				i++
				cur.WriteRune(runes[i])
				hasToken = true
			}
		default:
			cur.WriteRune(ch)
			hasToken = true
		}
	}
	flush()
	return out
}
