package codebuddy

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
)

const (
	wxideAPIEndpoint       = "https://copilot.tencent.com"
	envWxideQRAppID        = "MOTE_WXIDE_QR_APP_ID"
	wxideQRAppIDCacheKey   = "wxide_qr_appid_v1"
	wxideDevtoolsRedirect  = "https://mp.weixin.qq.com/debug/cgi-bin/webdebugger/qrcode"
	wxideServiceWechat     = "https://servicewechat.com"
	wxidePluginID          = "undefined"
	wxideDevtoolsClientVer = "2022611272"
	wxideMaxQRImageBytes   = 512 * 1024
)

var (
	reWxideQRAppID      = regexp.MustCompile(`^wx[0-9a-f]{16}$`)
	reWxideQRConnectURL = regexp.MustCompile(`open\.weixin\.qq\.com/connect/qrconnect[^"'\s<>]*?appid=(wx[0-9a-f]{16})`)
)

func normalizeWxideQRAppID(raw string) string {
	v := strings.ToLower(strings.TrimSpace(raw))
	if reWxideQRAppID.MatchString(v) {
		return v
	}
	return ""
}

func probeLocalWeChatDevtoolsQRAppID(host spi.HostServices) string {
	var roots []string
	switch runtime.GOOS {
	case "darwin":
		roots = []string{"/Applications/wechatwebdevtools.app/Contents/Resources/package.nw"}
	case "windows":
		if host != nil && host.LocalAppDir() != "" {
			roots = append(roots, filepath.Join(host.LocalAppDir(), "微信开发者工具"))
		}
		if host == nil || !host.IsolatedHost() {
			for _, envKey := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
				if base := strings.TrimSpace(os.Getenv(envKey)); base != "" {
					roots = append(roots,
						filepath.Join(base, "Tencent", "微信web开发者工具", "code", "package.nw"),
						filepath.Join(base, "Tencent", "微信开发者工具", "code", "package.nw"),
					)
				}
			}
		}
	}
	for _, root := range roots {
		if id := scanDirForWxideQRAppID(root, 0); id != "" {
			return id
		}
	}
	return ""
}

func scanDirForWxideQRAppID(dir string, depth int) string {
	if depth > 4 || strings.TrimSpace(dir) == "" {
		return ""
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		full := filepath.Join(dir, e.Name())
		if e.IsDir() {
			name := strings.ToLower(e.Name())
			if name == "node_modules" || name == ".git" {
				continue
			}
			if found := scanDirForWxideQRAppID(full, depth+1); found != "" {
				return found
			}
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if ext != ".js" && ext != ".mjs" && ext != ".cjs" && ext != ".json" && ext != ".html" {
			continue
		}
		info, sErr := e.Info()
		if sErr != nil || info.Size() <= 0 || info.Size() > 8*1024*1024 {
			continue
		}
		raw, rErr := os.ReadFile(full)
		if rErr != nil {
			continue
		}
		if m := reWxideQRConnectURL.FindSubmatch(raw); len(m) == 2 {
			if id := normalizeWxideQRAppID(string(m[1])); id != "" {
				return id
			}
		}
	}
	return ""
}

// resolveWxideQRAppID 从环境变量、外部配置文件、本地缓存或本机微信开发者工具安装目录动态发现扫码 AppID（源码零硬编码）。
func (p *Plugin) resolveWxideQRAppID(ctx context.Context) (string, error) {
	if id := normalizeWxideQRAppID(os.Getenv(envWxideQRAppID)); id != "" {
		return id, nil
	}
	if p.svc.Host != nil && strings.TrimSpace(p.svc.Host.Paths().DataDir) != "" {
		cfgPath := filepath.Join(p.svc.Host.Paths().DataDir, "wxide_oauth.json")
		if raw, err := os.ReadFile(cfgPath); err == nil {
			var cfg map[string]any
			if json.Unmarshal(raw, &cfg) == nil {
				if id := normalizeWxideQRAppID(hostenv.FirstString(cfg, "qrAppId", "qr_app_id", "appId", "appid")); id != "" {
					return id, nil
				}
			}
		}
	}
	if p.svc.Store != nil {
		if cached, ok, _ := p.svc.Store.GetRawDocument(ctx, wxideQRAppIDCacheKey); ok {
			if id := normalizeWxideQRAppID(cached); id != "" {
				return id, nil
			}
		}
	}
	if id := probeLocalWeChatDevtoolsQRAppID(p.svc.Host); id != "" {
		if p.svc.Store != nil {
			_ = p.svc.Store.PutRawDocument(ctx, wxideQRAppIDCacheKey, id)
		}
		return id, nil
	}
	return "", errors.New("未发现微信开发者工具扫码 AppID：请安装微信开发者工具，或设置环境变量 MOTE_WXIDE_QR_APP_ID，或在数据目录放置 wxide_oauth.json（{\"qrAppId\":\"...\"}）；也可直接使用 CodeBuddy CN 标准 OAuth 登录")
}

func wxideQRConnectPageURL(appID string) string {
	q := url.Values{}
	q.Set("appid", appID)
	q.Set("redirect_uri", wxideDevtoolsRedirect)
	q.Set("response_type", "code")
	q.Set("state", "login")
	q.Set("scope", "snsapi_login")
	return "https://open.weixin.qq.com/connect/qrconnect?" + q.Encode()
}

func extractWxLoginUUID(pageHTML string) string {
	const marker = "uuid="
	idx := strings.Index(pageHTML, marker)
	if idx < 0 {
		return ""
	}
	rest := pageHTML[idx+len(marker):]
	var sb strings.Builder
	for i := 0; i < len(rest); i++ {
		c := rest[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-' {
			sb.WriteByte(c)
		} else {
			break
		}
	}
	if sb.Len() < 6 {
		return ""
	}
	return sb.String()
}

func parseWxLoginPoll(body string) (errCode int64, wxCode string) {
	if _, after, ok := strings.Cut(body, "wx_errcode="); ok {
		var digits strings.Builder
		for i := 0; i < len(after); i++ {
			if after[i] >= '0' && after[i] <= '9' {
				digits.WriteByte(after[i])
			} else {
				break
			}
		}
		if v, err := strconv.ParseInt(digits.String(), 10, 64); err == nil {
			errCode = v
		}
	}
	if _, after, ok := strings.Cut(body, "wx_code='"); ok {
		if code, _, ok2 := strings.Cut(after, "'"); ok2 {
			wxCode = code
		}
	}
	return errCode, wxCode
}

func resolveWxAppID(sandbox, member map[string]any) (string, error) {
	if sandbox != nil {
		if id := strings.TrimSpace(hostenv.FirstString(sandbox, "appid")); id != "" {
			return id, nil
		}
	}
	if member != nil {
		if list, ok := member["appinfo_list"].([]any); ok {
			for _, it := range list {
				if m, ok := it.(map[string]any); ok {
					if id := strings.TrimSpace(hostenv.FirstString(m, "appid")); id != "" {
						return id, nil
					}
				}
			}
		}
	}
	return "", errors.New("该微信名下没有可用的开发者工具 appid（getsandbox 与 getweappmember 均为空）")
}

func extractWxTmpCode(body map[string]any) (string, error) {
	ret := int64(-1)
	if baseResp, ok := body["base_resp"].(map[string]any); ok {
		if v, ok2 := hostenv.JSONInt64Field(baseResp, "ret"); ok2 {
			ret = v
		}
	}
	if ret != 0 {
		return "", fmt.Errorf("gitgentmpcode 失败 (ret=%d)", ret)
	}
	tc := strings.TrimSpace(hostenv.FirstString(body, "tmpcode"))
	if tc == "" {
		return "", fmt.Errorf("gitgentmpcode 响应缺少 tmpcode (ret=%d)", ret)
	}
	return tc, nil
}

func extractWxExchangeData(body map[string]any) (map[string]any, error) {
	code := int64(-1)
	if v, ok := hostenv.JSONInt64Field(body, "code"); ok {
		code = v
	}
	if code != 0 && code != 200 {
		return nil, fmt.Errorf("兑换微信扫码匿名号 token 失败 (code=%d)", code)
	}
	data, ok := body["data"].(map[string]any)
	if !ok || data == nil {
		return nil, fmt.Errorf("兑换响应缺少 data (code=%d)", code)
	}
	return data, nil
}

func (p *Plugin) startWxIDEOAuth(ctx context.Context, req spi.StartOAuthReq) (spi.OAuthSessionView, error) {
	uuid, dataURL, err := p.fetchWxQRSession(ctx)
	if err != nil {
		return spi.OAuthSessionView{}, err
	}
	loginID := "cb_wxqr_" + spi.RandomHex(6)
	expiresAt := time.Now().Add(10 * time.Minute).UnixMilli()
	view := spi.OAuthSessionView{
		Platform:        PlatformID,
		Mode:            "qr",
		LoginID:         loginID,
		AuthURL:         dataURL,
		CallbackHint:    "请使用微信扫描上方二维码完成 CodeBuddy CN（微信开发者工具通道）登录授权。",
		ReauthAccountID: strings.TrimSpace(req.ReauthAccountID),
		Status:          "pending",
		ExpiresAt:       expiresAt,
	}
	sessCtx := p.svc.OAuth.Begin(p.svc.Events.BackgroundContext(), view)
	pend := &pendingOAuth{
		LoginID:         loginID,
		Partition:       PartitionCN,
		State:           uuid,
		ReauthAccountID: strings.TrimSpace(req.ReauthAccountID),
		ExpiresAt:       expiresAt,
	}
	p.oauthMu.Lock()
	p.pending = pend
	p.oauthMu.Unlock()

	p.svc.Events.BackgroundWG().Add(1)
	go func() {
		defer p.svc.Events.BackgroundWG().Done()
		p.pollWxIDEOAuth(sessCtx, pend)
	}()
	return view, nil
}

func (p *Plugin) fetchWxQRSession(ctx context.Context) (string, string, error) {
	qrAppID, err := p.resolveWxideQRAppID(ctx)
	if err != nil {
		return "", "", err
	}
	pageReq, err := http.NewRequestWithContext(ctx, http.MethodGet, wxideQRConnectPageURL(qrAppID), nil)
	if err != nil {
		return "", "", err
	}
	pageReq.Header.Set("User-Agent", codebuddyBrowserUA)
	pageResp, err := p.httpClient().Do(pageReq)
	if err != nil {
		return "", "", fmt.Errorf("请求微信开发者工具登录页失败: %w", err)
	}
	defer pageResp.Body.Close()
	if pageResp.StatusCode < 200 || pageResp.StatusCode >= 300 {
		return "", "", fmt.Errorf("请求微信开发者工具登录页失败 (HTTP %d)", pageResp.StatusCode)
	}
	pageBody, _ := io.ReadAll(io.LimitReader(pageResp.Body, 512*1024))
	uuid := extractWxLoginUUID(string(pageBody))
	if uuid == "" {
		return "", "", errors.New("微信开发者工具登录页缺少二维码 uuid")
	}

	imgReq, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://open.weixin.qq.com/connect/qrcode/"+url.PathEscape(uuid), nil)
	if err != nil {
		return "", "", err
	}
	imgReq.Header.Set("User-Agent", codebuddyBrowserUA)
	imgResp, err := p.httpClient().Do(imgReq)
	if err != nil {
		return "", "", fmt.Errorf("请求微信登录二维码图片失败: %w", err)
	}
	defer imgResp.Body.Close()
	if imgResp.StatusCode < 200 || imgResp.StatusCode >= 300 {
		return "", "", fmt.Errorf("请求微信登录二维码图片失败 (HTTP %d)", imgResp.StatusCode)
	}
	imgBytes, err := io.ReadAll(io.LimitReader(imgResp.Body, wxideMaxQRImageBytes+1))
	if err != nil {
		return "", "", err
	}
	if len(imgBytes) > wxideMaxQRImageBytes {
		return "", "", errors.New("微信登录二维码图片超过 512KB 限制")
	}
	mime := ""
	switch {
	case bytes.HasPrefix(imgBytes, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}):
		mime = "image/png"
	case bytes.HasPrefix(imgBytes, []byte{0xFF, 0xD8, 0xFF}):
		mime = "image/jpeg"
	case bytes.HasPrefix(imgBytes, []byte("GIF87a")) || bytes.HasPrefix(imgBytes, []byte("GIF89a")):
		mime = "image/gif"
	default:
		return "", "", errors.New("微信登录二维码图片格式无效")
	}
	return uuid, "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(imgBytes), nil
}

func (p *Plugin) pollWxIDEOAuth(ctx context.Context, pend *pendingOAuth) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	var wxCode string
	for wxCode == "" {
		if time.Now().UnixMilli() >= pend.ExpiresAt {
			p.svc.OAuth.Finish(pend.LoginID, "expired", "微信扫码二维码已过期，请重新发起")
			p.ClearPendingOAuth()
			return
		}
		select {
		case <-ctx.Done():
			p.ClearPendingOAuth()
			return
		case <-ticker.C:
		}
		pollURL := "https://lp.open.weixin.qq.com/connect/l/qrconnect?uuid=" + url.QueryEscape(pend.State)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, pollURL, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", codebuddyBrowserUA)
		req.Header.Set("Referer", "https://open.weixin.qq.com/")
		resp, err := p.httpClient().Do(req)
		if err != nil {
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		_ = resp.Body.Close()
		errCode, code := parseWxLoginPoll(string(body))
		if errCode == 405 && code != "" {
			wxCode = code
		} else if errCode == 402 || errCode == 403 {
			p.svc.OAuth.Finish(pend.LoginID, "expired", "微信二维码已取消或过期，请重新扫码")
			p.ClearPendingOAuth()
			return
		}
	}

	if err := p.completeWxIDEExchange(ctx, pend, wxCode); err != nil {
		p.svc.OAuth.Finish(pend.LoginID, "failed", err.Error())
	} else {
		p.svc.OAuth.Finish(pend.LoginID, "completed", "")
		p.svc.Events.NotifyPlatformChanged(PlatformID)
	}
	p.ClearPendingOAuth()
}

func (p *Plugin) completeWxIDEExchange(ctx context.Context, pend *pendingOAuth, wxCode string) error {
	// 1. wx_code -> debugger-newticket
	q := url.Values{}
	q.Set("code", wxCode)
	q.Set("state", "login")
	ticketReq, err := http.NewRequestWithContext(ctx, http.MethodGet, wxideDevtoolsRedirect+"?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	ticketReq.Header.Set("User-Agent", codebuddyBrowserUA)
	ticketReq.Header.Set("Referer", "https://open.weixin.qq.com/")
	ticketResp, err := p.httpClient().Do(ticketReq)
	if err != nil {
		return fmt.Errorf("请求微信开发者票据失败: %w", err)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(ticketResp.Body, 64*1024))
	_ = ticketResp.Body.Close()
	ticket := strings.TrimSpace(ticketResp.Header.Get("debugger-newticket"))
	if ticket == "" {
		return errors.New("开发者登录响应缺少 debugger-newticket")
	}

	// 2. newticket -> appid (getsandbox -> getweappmember)
	fetchJSON := func(endpoint string) map[string]any {
		r, e := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if e != nil {
			return nil
		}
		r.Header.Set("User-Agent", codebuddyBrowserUA)
		resp, e := p.httpClient().Do(r)
		if e != nil {
			return nil
		}
		defer resp.Body.Close()
		var obj map[string]any
		_ = json.NewDecoder(io.LimitReader(resp.Body, 256*1024)).Decode(&obj)
		return obj
	}
	escTicket := url.QueryEscape(ticket)
	sandbox := fetchJSON(fmt.Sprintf("%s/wxa-dev-logic/getsandbox?tab=miniprogram&newticket=%s&os=win&clientversion=%s", wxideServiceWechat, escTicket, wxideDevtoolsClientVer))
	var member map[string]any
	if sandbox == nil || strings.TrimSpace(hostenv.FirstString(sandbox, "appid")) == "" {
		member = fetchJSON(fmt.Sprintf("%s/wxa-dev-logic/getweappmember?newticket=%s&os=win&clientversion=%s", wxideServiceWechat, escTicket, wxideDevtoolsClientVer))
	}
	appID, err := resolveWxAppID(sandbox, member)
	if err != nil {
		return err
	}

	// 3. newticket + appid -> tmpcode
	tmpBody := fetchJSON(fmt.Sprintf("%s/wxa-dev-qbase/gitgentmpcode?codetype=6&appid=%s&pluginid=%s&projectid=&os=win&clientversion=%s&newticket=%s",
		wxideServiceWechat, url.QueryEscape(appID), wxidePluginID, wxideDevtoolsClientVer, escTicket))
	if tmpBody == nil {
		return errors.New("请求微信开发者工具 tmpcode 失败")
	}
	tmpCode, err := extractWxTmpCode(tmpBody)
	if err != nil {
		return err
	}

	// 4. tmpcode -> CodeBuddy CN token
	exReq, err := http.NewRequestWithContext(ctx, http.MethodPost, wxideAPIEndpoint+"/v2/auth/token/wxide?tmpCode="+url.QueryEscape(tmpCode), bytes.NewReader([]byte("{}")))
	if err != nil {
		return err
	}
	exReq.Header.Set("User-Agent", codebuddyBrowserUA)
	exReq.Header.Set("X-Domain", "copilot.tencent.com")
	exReq.Header.Set("Content-Type", "application/json")
	exResp, err := p.httpClient().Do(exReq)
	if err != nil {
		return fmt.Errorf("兑换微信扫码 token 失败: %w", err)
	}
	defer exResp.Body.Close()
	var exBody map[string]any
	if err = json.NewDecoder(io.LimitReader(exResp.Body, 256*1024)).Decode(&exBody); err != nil {
		return err
	}
	data, err := extractWxExchangeData(exBody)
	if err != nil {
		return err
	}
	accessTok := strings.TrimSpace(hostenv.FirstString(data, "accessToken", "access_token"))
	if accessTok == "" {
		return errors.New("微信扫码兑换响应缺少 accessToken")
	}
	claims := hostenv.DecodeJWTPayload(accessTok)
	uid := strings.TrimSpace(hostenv.FirstString(claims, "sub"))
	if uid == "" {
		return errors.New("微信扫码 token 缺少账号 ID (sub)")
	}
	nick := strings.TrimSpace(hostenv.FirstString(claims, "nickname"))
	prefUser := strings.TrimSpace(hostenv.FirstString(claims, "preferred_username"))
	identity := spi.NonEmptyOr(nick, spi.NonEmptyOr(prefUser, uid))
	expMs := parseTokenExpiryMs(data)
	if jwtExp := hostenv.JWTExpUnix(accessTok); jwtExp > 0 {
		expMs = jwtExp * 1000
	}
	pl := Payload{
		Partition: PartitionCN,
		UID:       uid,
		Nickname:  nick,
		Email:     identity,
		Domain:    hostenv.FirstString(data, "domain"),
		TokenType: spi.NonEmptyOr(hostenv.FirstString(data, "tokenType", "token_type"), "Bearer"),
		ExpiresAt: expMs,
	}
	creds := Credentials{
		AccessToken:  accessTok,
		RefreshToken: hostenv.FirstString(data, "refreshToken", "refresh_token"),
	}
	var quotaRaw json.RawMessage
	if q, qErr := p.fetchQuota(ctx, pl, accessTok); qErr == nil {
		pl.PlanType = spi.NonEmptyOr(q.Plan, pl.PlanType)
		quotaRaw = hostenv.MustMarshalJSON(q)
	}
	_, _, err = p.svc.Store.UpsertAccount(ctx, spi.UpsertAccountCmd{
		ID:                pend.ReauthAccountID,
		Platform:          PlatformID,
		PartitionKey:      PartitionCN,
		Identity:          identity,
		DisplayName:       spi.NonEmptyOr(nick, identity),
		CredentialsSealed: p.sealCredentials(creds),
		Payload:           hostenv.MustMarshalJSON(pl),
		Quota:             quotaRaw,
		LastRefreshedAt:   time.Now().UnixMilli(),
	})
	return err
}
