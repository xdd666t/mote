package contract

import "context"

// FreebiesCookie 描述从隔离 WebView2 会话捕获的单条 Cookie（完整包含 HttpOnly 认证 Cookie）。
type FreebiesCookie struct {
	Name     string `json:"name"`
	Value    string `json:"value"`
	Domain   string `json:"domain"`
	Path     string `json:"path"`
	Expires  int64  `json:"expires,omitempty"`
	Secure   bool   `json:"secure,omitempty"`
	HTTPOnly bool   `json:"httpOnly,omitempty"`
}

// FreebiesLoginSessionReq 描述打开隔离登录捕获窗口的请求参数。
type FreebiesLoginSessionReq struct {
	SessionName string `json:"sessionName"`
	Title       string `json:"title"`
	StartURL    string `json:"startUrl"`
	UserAgent   string `json:"userAgent,omitempty"`
}

// FreebiesCaptureReq 描述从隔离会话提取 Cookie 与前端存储键的请求参数。
type FreebiesCaptureReq struct {
	SessionName      string   `json:"sessionName"`
	TargetURL        string   `json:"targetUrl"`
	LocalStorageKeys []string `json:"localStorageKeys,omitempty"`
	SessionStoreKeys []string `json:"sessionStoreKeys,omitempty"`
	CloseAfter       bool     `json:"closeAfter,omitempty"`
}

// FreebiesCapturedSession 保存隔离窗口捕获的原始会话快照（仅在 Go 内存传递，严禁明文落盘或直出前端）。
type FreebiesCapturedSession struct {
	CurrentURL   string            `json:"currentUrl"`
	PageTitle    string            `json:"pageTitle"`
	WindowOpen   bool              `json:"windowOpen,omitempty"`
	HasLoginForm bool              `json:"hasLoginForm,omitempty"`
	Cookies      []FreebiesCookie  `json:"cookies"`
	CookieHeader string            `json:"cookieHeader"`
	LocalStorage map[string]string `json:"localStorage,omitempty"`
	SessionStore map[string]string `json:"sessionStore,omitempty"`
}

// FreebiesPageVisitReq 描述隔离 WebView2 受控页面巡检/登录即领任务的参数。
type FreebiesPageVisitReq struct {
	SessionName      string   `json:"sessionName"`
	Title            string   `json:"title"`
	URL              string   `json:"url"`
	Visible          bool     `json:"visible"`
	WaitMs           int      `json:"waitMs"`
	ClickSelector    string   `json:"clickSelector,omitempty"`
	AutoClickTexts   []string `json:"autoClickTexts,omitempty"`
	SuccessKeywords  []string `json:"successKeywords,omitempty"`
	AlreadyKeywords  []string `json:"alreadyKeywords,omitempty"`
	LoginURLKeywords []string `json:"loginUrlKeywords,omitempty"`
	RewardRegex      string   `json:"rewardRegex,omitempty"`
	TimeoutSec       int      `json:"timeoutSec"`
}

// FreebiesPageVisitResult 描述受控页面巡检的执行回执。
// 遇到人机验证（needs_human）或登录失效（auth_expired）时必须保留窗口交由人工接管，绝不绕过验证码。
type FreebiesPageVisitResult struct {
	Status         string `json:"status"` // "ok" | "already" | "needs_human" | "auth_expired" | "failed"
	CurrentURL     string `json:"currentUrl"`
	PageTitle      string `json:"pageTitle"`
	Message        string `json:"message"`
	RewardText     string `json:"rewardText,omitempty"`
	HumanReason    string `json:"humanReason,omitempty"`
	WindowKeptOpen bool   `json:"windowKeptOpen,omitempty"`
}

// FreebiesSessionHost 由 desktophost 基于原生隔离 WebView2 Session 实现，
// 通过 core/contract 倒置接口解耦业务模块与桌面 GUI 框架。
type FreebiesSessionHost interface {
	OpenLoginWindow(req FreebiesLoginSessionReq) error
	InspectLoginSession(ctx context.Context, req FreebiesCaptureReq) (FreebiesCapturedSession, error)
	CaptureSession(ctx context.Context, req FreebiesCaptureReq) (FreebiesCapturedSession, error)
	RunPageVisitCheckin(ctx context.Context, req FreebiesPageVisitReq) (FreebiesPageVisitResult, error)
	ConfirmHumanAction(ctx context.Context, sessionName string, req FreebiesPageVisitReq) (FreebiesPageVisitResult, error)
	CloseSessionWindow(sessionName string) error
	ClearSessionData(sessionName string) error
	CloseAll()
}

// AICheckinPlatformSummary 描述单个支持每日签到的 AI 平台聚合摘要（零平台硬编码）。
type AICheckinPlatformSummary struct {
	PlatformID          string `json:"platformId"`
	DisplayName         string `json:"displayName"`
	ShortName           string `json:"shortName"`
	TotalAccounts       int    `json:"totalAccounts"`
	CheckedInTodayCount int    `json:"checkedInTodayCount"`
	PendingCount        int    `json:"pendingCount"`
	LastCheckinAt       int64  `json:"lastCheckinAt,omitempty"`
	LastMessage         string `json:"lastMessage,omitempty"`
}

// AICheckinSummaryProvider 倒置桥接 AIRuntime 的跨平台每日签到聚合与触发能力。
type AICheckinSummaryProvider interface {
	SummarizeCheckins(ctx context.Context) []AICheckinPlatformSummary
	TriggerPlatformCheckinAll(ctx context.Context, platformID string, trigger string) (AICheckinPlatformSummary, error)
}
