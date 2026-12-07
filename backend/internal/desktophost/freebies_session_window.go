package desktophost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"mote/backend/internal/core/contract"
)

var (
	freebiesSessionKeyCleanRe = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)
	defaultLoginPathMarkers   = []string{"/login", "/signin", "/sign-in", "/passport", "/oauth", "/auth/login", "/account/login"}
)

// FreebiesSessionManager 基于 mygo.NewSession 管理外部站点独立隔离 WebView2 会话窗口。
// 所有第三方页面强制启用 Untrusted 沙盒，阻断 window.mygo 与危险协议，遇人机验证立即交还人工操作。
type FreebiesSessionManager struct {
	mu          sync.Mutex
	visitMu     sync.Mutex
	headlessSim bool
	windows     map[string]*mygo.Window
	sessions    map[string]*mygo.Session
}

var _ contract.FreebiesSessionHost = (*FreebiesSessionManager)(nil)

func NewFreebiesSessionManager(headlessSim bool) *FreebiesSessionManager {
	return &FreebiesSessionManager{
		headlessSim: headlessSim,
		windows:     make(map[string]*mygo.Window),
		sessions:    make(map[string]*mygo.Session),
	}
}

func sanitizeFreebiesSessionName(raw string) string {
	clean := freebiesSessionKeyCleanRe.ReplaceAllString(strings.TrimSpace(raw), "_")
	clean = strings.Trim(clean, "_-")
	if clean == "" {
		clean = "default"
	}
	if !strings.HasPrefix(clean, "freebies_") {
		clean = "freebies_" + clean
	}
	if len(clean) > 80 {
		clean = clean[:80]
	}
	return clean
}

func isAllowedExternalNavURL(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "about:blank" {
		return true
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return false
	}
	switch strings.ToLower(parsed.Scheme) {
	case "https", "http":
		return strings.TrimSpace(parsed.Host) != ""
	default:
		return false
	}
}

func buildCookieHeader(list []contract.FreebiesCookie) string {
	if len(list) == 0 {
		return ""
	}
	byName := make(map[string]contract.FreebiesCookie, len(list))
	for _, c := range list {
		name := strings.TrimSpace(c.Name)
		if name == "" {
			continue
		}
		prev, exists := byName[name]
		if !exists || len(c.Path) >= len(prev.Path) {
			byName[name] = c
		}
	}
	names := make([]string, 0, len(byName))
	for n := range byName {
		names = append(names, n)
	}
	sort.Strings(names)
	parts := make([]string, 0, len(names))
	for _, n := range names {
		parts = append(parts, n+"="+byName[n].Value)
	}
	return strings.Join(parts, "; ")
}

func (m *FreebiesSessionManager) getOrCreateSessionLocked(sessionName string) *mygo.Session {
	if s, ok := m.sessions[sessionName]; ok && s != nil {
		return s
	}
	s := mygo.NewSession(sessionName)
	m.sessions[sessionName] = s
	return s
}

func (m *FreebiesSessionManager) attachSandboxGuards(page *mygo.Page, sess *mygo.Session) {
	if page == nil {
		return
	}
	page.OnWillNavigate(func(e *mygo.NavigateEvent) {
		if !isAllowedExternalNavURL(e.URL) {
			e.PreventDefault()
		}
	})
	page.SetWindowOpenHandler(func(req mygo.WindowOpenRequest) *mygo.WindowOptions {
		if !isAllowedExternalNavURL(req.URL) {
			return nil
		}
		if !req.UserInitiated {
			return nil
		}
		return &mygo.WindowOptions{
			Title:     "Mote 隔离授权窗口",
			Width:     960,
			Height:    720,
			MinWidth:  540,
			MinHeight: 420,
			Page: mygo.PageOptions{
				Session:   sess,
				Untrusted: true,
			},
		}
	})
}

func (m *FreebiesSessionManager) OpenLoginWindow(req contract.FreebiesLoginSessionReq) error {
	startURL := strings.TrimSpace(req.StartURL)
	if !isAllowedExternalNavURL(startURL) || startURL == "" || startURL == "about:blank" {
		return errors.New("仅允许打开 http:// 或 https:// 外部站点地址")
	}
	sessName := sanitizeFreebiesSessionName(req.SessionName)
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = "Mote 隔离登录捕获窗口"
	}

	m.mu.Lock()
	if m.headlessSim {
		m.mu.Unlock()
		return nil
	}
	if existing, ok := m.windows[sessName]; ok && existing != nil && !existing.IsDestroyed() {
		m.mu.Unlock()
		existing.SetTitle(title)
		if p := existing.Page(); p != nil {
			_ = p.LoadURL(startURL)
		}
		existing.Show()
		existing.Focus()
		return nil
	}

	sess := m.getOrCreateSessionLocked(sessName)
	opts := mygo.WindowOptions{
		Title:     title,
		URL:       startURL,
		Width:     1080,
		Height:    760,
		MinWidth:  720,
		MinHeight: 520,
		Page: mygo.PageOptions{
			Session:   sess,
			Untrusted: true,
			UserAgent: strings.TrimSpace(req.UserAgent),
		},
	}
	win := mygo.NewWindow(opts)
	m.attachSandboxGuards(win.Page(), sess)
	win.OnClosed(func() {
		m.mu.Lock()
		if m.windows[sessName] == win {
			delete(m.windows, sessName)
		}
		m.mu.Unlock()
	})
	m.windows[sessName] = win
	m.mu.Unlock()

	win.Show()
	win.Focus()
	return nil
}

func (m *FreebiesSessionManager) InspectLoginSession(ctx context.Context, req contract.FreebiesCaptureReq) (contract.FreebiesCapturedSession, error) {
	req.CloseAfter = false
	return m.CaptureSession(ctx, req)
}

func (m *FreebiesSessionManager) CaptureSession(ctx context.Context, req contract.FreebiesCaptureReq) (contract.FreebiesCapturedSession, error) {
	sessName := sanitizeFreebiesSessionName(req.SessionName)
	targetURL := strings.TrimSpace(req.TargetURL)

	m.mu.Lock()
	if m.headlessSim {
		m.mu.Unlock()
		return contract.FreebiesCapturedSession{
			CurrentURL: targetURL,
			PageTitle:  "Headless Session",
			WindowOpen: true,
		}, nil
	}
	sess := m.getOrCreateSessionLocked(sessName)
	win := m.windows[sessName]
	m.mu.Unlock()

	out := contract.FreebiesCapturedSession{
		CurrentURL: targetURL,
		WindowOpen: win != nil && !win.IsDestroyed(),
	}

	if win != nil && !win.IsDestroyed() {
		if page := win.Page(); page != nil {
			if cur := strings.TrimSpace(page.URL()); cur != "" {
				out.CurrentURL = cur
			}
			if snap, err := readPageStorageSnapshot(ctx, page, req.LocalStorageKeys, req.SessionStoreKeys); err == nil {
				if snap.Title != "" {
					out.PageTitle = snap.Title
				}
				if snap.URL != "" {
					out.CurrentURL = snap.URL
				}
				out.HasLoginForm = snap.HasLoginForm
				out.LocalStorage = snap.LocalStorage
				out.SessionStore = snap.SessionStorage
			}
		}
	}

	filterURL := targetURL
	if filterURL == "" {
		filterURL = out.CurrentURL
	}
	cookies, err := listCookiesForTarget(sess, filterURL)
	if err != nil {
		return out, fmt.Errorf("读取隔离会话 Cookie 失败: %w", err)
	}
	out.Cookies = cookies
	out.CookieHeader = buildCookieHeader(cookies)

	if req.CloseAfter && win != nil && !win.IsDestroyed() {
		win.Close()
		out.WindowOpen = false
	}
	return out, nil
}

func listCookiesForTarget(sess *mygo.Session, targetURL string) ([]contract.FreebiesCookie, error) {
	if sess == nil {
		return nil, nil
	}
	var raw []mygo.Cookie
	var err error
	if isAllowedExternalNavURL(targetURL) && targetURL != "" && targetURL != "about:blank" {
		raw, err = sess.Cookies.List(mygo.CookieFilter{URL: targetURL})
		if err == nil && len(raw) == 0 {
			if parsed, pErr := url.Parse(targetURL); pErr == nil && parsed.Hostname() != "" {
				raw, err = sess.Cookies.List(mygo.CookieFilter{Domain: rootMatchDomain(parsed.Hostname())})
			}
		}
	} else {
		raw, err = sess.Cookies.List(mygo.CookieFilter{})
	}
	if err != nil {
		return nil, err
	}
	out := make([]contract.FreebiesCookie, 0, len(raw))
	for _, c := range raw {
		var exp int64
		if !c.Expires.IsZero() {
			exp = c.Expires.Unix()
		}
		out = append(out, contract.FreebiesCookie{
			Name:     c.Name,
			Value:    c.Value,
			Domain:   c.Domain,
			Path:     c.Path,
			Expires:  exp,
			Secure:   c.Secure,
			HTTPOnly: c.HTTPOnly,
		})
	}
	return out, nil
}

func rootMatchDomain(host string) string {
	parts := strings.Split(strings.ToLower(strings.TrimSpace(host)), ".")
	if len(parts) <= 2 {
		return strings.Join(parts, ".")
	}
	return strings.Join(parts[len(parts)-2:], ".")
}

type pageStorageSnapshot struct {
	URL            string            `json:"url"`
	Title          string            `json:"title"`
	HasLoginForm   bool              `json:"hasLoginForm"`
	LocalStorage   map[string]string `json:"localStorage"`
	SessionStorage map[string]string `json:"sessionStorage"`
}

func readPageStorageSnapshot(ctx context.Context, page *mygo.Page, lsKeys, ssKeys []string) (pageStorageSnapshot, error) {
	var snap pageStorageSnapshot
	if page == nil {
		return snap, nil
	}
	lsJSON, _ := json.Marshal(lsKeys)
	ssJSON, _ := json.Marshal(ssKeys)
	script := fmt.Sprintf(`(() => {
		const pick = (store, keys) => {
			const res = {};
			if (!store || !Array.isArray(keys)) return res;
			for (const k of keys) {
				try {
					const v = store.getItem(k);
					if (v !== null && v !== undefined && String(v).trim() !== "") res[k] = String(v);
				} catch (_) {}
			}
			return res;
		};
		return JSON.stringify({
			url: String(location.href || ""),
			title: String(document.title || ""),
			hasLoginForm: Boolean(document.querySelector('input[type="password"]')),
			localStorage: pick(window.localStorage, %s),
			sessionStorage: pick(window.sessionStorage, %s)
		});
	})()`, string(lsJSON), string(ssJSON))

	evalCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	val, err := page.EvalContext(evalCtx, script)
	if err != nil {
		return snap, err
	}
	rawStr, ok := val.(string)
	if !ok || rawStr == "" {
		return snap, nil
	}
	_ = json.Unmarshal([]byte(rawStr), &snap)
	return snap, nil
}

func (m *FreebiesSessionManager) RunPageVisitCheckin(ctx context.Context, req contract.FreebiesPageVisitReq) (contract.FreebiesPageVisitResult, error) {
	targetURL := strings.TrimSpace(req.URL)
	if !isAllowedExternalNavURL(targetURL) || targetURL == "" || targetURL == "about:blank" {
		return contract.FreebiesPageVisitResult{Status: "failed", Message: "目标地址无效"}, errors.New("仅允许访问 http:// 或 https:// 地址")
	}
	sessName := sanitizeFreebiesSessionName(req.SessionName)

	m.mu.Lock()
	headless := m.headlessSim
	m.mu.Unlock()
	if headless {
		return contract.FreebiesPageVisitResult{
			Status:     "ok",
			CurrentURL: targetURL,
			PageTitle:  req.Title,
			Message:    "无头模拟页面巡检完成",
		}, nil
	}

	m.visitMu.Lock()
	defer m.visitMu.Unlock()

	if err := ctx.Err(); err != nil {
		return contract.FreebiesPageVisitResult{Status: "failed", Message: "任务已取消"}, err
	}

	timeout := time.Duration(req.TimeoutSec) * time.Second
	if timeout <= 0 || timeout > 90*time.Second {
		timeout = 35 * time.Second
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	m.mu.Lock()
	if old, ok := m.windows[sessName]; ok && old != nil && !old.IsDestroyed() {
		old.Close()
		delete(m.windows, sessName)
	}
	sess := m.getOrCreateSessionLocked(sessName)
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = "Mote 羊毛雷达受控巡检"
	}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:     title,
		URL:       targetURL,
		Width:     1040,
		Height:    720,
		MinWidth:  720,
		MinHeight: 500,
		Hidden:    !req.Visible,
		Page: mygo.PageOptions{
			Session:   sess,
			Untrusted: true,
		},
	})
	m.attachSandboxGuards(win.Page(), sess)
	win.OnClosed(func() {
		m.mu.Lock()
		if m.windows[sessName] == win {
			delete(m.windows, sessName)
		}
		m.mu.Unlock()
	})
	m.windows[sessName] = win
	m.mu.Unlock()

	loadedCh := make(chan struct{}, 1)
	if page := win.Page(); page != nil {
		off := page.OnDidFinishLoad(func() {
			select {
			case loadedCh <- struct{}{}:
			default:
			}
		})
		defer off()
	}

	if req.Visible {
		win.Show()
	}

	select {
	case <-loadedCh:
	case <-runCtx.Done():
		win.Close()
		return contract.FreebiesPageVisitResult{Status: "failed", Message: "页面加载超时"}, runCtx.Err()
	}

	waitMs := req.WaitMs
	if waitMs < 600 {
		waitMs = 2200
	} else if waitMs > 15000 {
		waitMs = 15000
	}
	select {
	case <-time.After(time.Duration(waitMs) * time.Millisecond):
	case <-runCtx.Done():
		win.Close()
		return contract.FreebiesPageVisitResult{Status: "failed", Message: "等待页面稳定超时"}, runCtx.Err()
	}

	return m.evaluateVisitWindow(runCtx, win, req)
}

func (m *FreebiesSessionManager) ConfirmHumanAction(ctx context.Context, sessionName string, req contract.FreebiesPageVisitReq) (contract.FreebiesPageVisitResult, error) {
	sessName := sanitizeFreebiesSessionName(sessionName)
	m.mu.Lock()
	if m.headlessSim {
		m.mu.Unlock()
		return contract.FreebiesPageVisitResult{Status: "ok", CurrentURL: req.URL, Message: "人工确认完成（无头模拟）"}, nil
	}
	win := m.windows[sessName]
	m.mu.Unlock()
	if win == nil || win.IsDestroyed() {
		return contract.FreebiesPageVisitResult{Status: "failed", Message: "隔离窗口已关闭，请重新执行巡检"}, errors.New("隔离窗口已关闭")
	}
	runCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	return m.evaluateVisitWindow(runCtx, win, req)
}

func (m *FreebiesSessionManager) CloseSessionWindow(sessionName string) error {
	sessName := sanitizeFreebiesSessionName(sessionName)
	m.mu.Lock()
	win := m.windows[sessName]
	delete(m.windows, sessName)
	headless := m.headlessSim
	m.mu.Unlock()
	if !headless && win != nil && !win.IsDestroyed() {
		win.Close()
	}
	return nil
}

func (m *FreebiesSessionManager) ClearSessionData(sessionName string) error {
	sessName := sanitizeFreebiesSessionName(sessionName)
	m.mu.Lock()
	headless := m.headlessSim
	win := m.windows[sessName]
	delete(m.windows, sessName)
	sess := m.sessions[sessName]
	if !headless && sess == nil {
		sess = mygo.NewSession(sessName)
	}
	delete(m.sessions, sessName)
	m.mu.Unlock()

	if headless {
		return nil
	}
	if win != nil && !win.IsDestroyed() {
		win.Close()
	}
	if sess != nil {
		return sess.ClearData(mygo.SiteDataAll)
	}
	return nil
}

func (m *FreebiesSessionManager) CloseAll() {
	m.mu.Lock()
	headless := m.headlessSim
	wins := make([]*mygo.Window, 0, len(m.windows))
	for k, w := range m.windows {
		if w != nil {
			wins = append(wins, w)
		}
		delete(m.windows, k)
	}
	m.mu.Unlock()
	if headless {
		return
	}
	for _, w := range wins {
		if !w.IsDestroyed() {
			w.Close()
		}
	}
}
