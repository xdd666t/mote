package aihub

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// minAutoAccountRefreshInterval 为自动后台巡检的单账号硬底线最小刷新间隔，防止多入口叠加高频打爆风控。
	minAutoAccountRefreshInterval = 5 * time.Minute
	// minForegroundActiveRefreshInterval 为窗口从后台切回前台时刷新当前活跃账号的最小冷却间隔，防止高频 Alt-Tab 连续触发。
	minForegroundActiveRefreshInterval = 60 * time.Second
	// codexAccountCheckCacheTTL 为 accounts/check 订阅元数据最小缓存时长（24 小时），避免每次刷配额双倍打请求。
	codexAccountCheckCacheTTL = 24 * time.Hour
	// maxRiskBackoffDuration 429 / 连续风控退避上限。
	maxRiskBackoffDuration = 30 * time.Minute
	// codexDeviceRestrictedMsg 与 cockpit-tools 一致的明确暂停提示。
	codexDeviceRestrictedMsg = "检测到设备限制（Device limit reached），已自动暂停该账号后台刷新与自动切号以保护账号安全"
)

type riskCooldownEntry struct {
	Until       time.Time
	Consecutive int
	Reason      string
}

type riskGuardState struct {
	mu                sync.Mutex
	accountCooldown   map[string]riskCooldownEntry
	platformBackoff   map[string]riskCooldownEntry
	lastAutoRefresh   map[string]time.Time
	lastForegroundRef map[string]time.Time
}

func newRiskGuardState() *riskGuardState {
	return &riskGuardState{
		accountCooldown:   make(map[string]riskCooldownEntry),
		platformBackoff:   make(map[string]riskCooldownEntry),
		lastAutoRefresh:   make(map[string]time.Time),
		lastForegroundRef: make(map[string]time.Time),
	}
}

func (g *riskGuardState) accountKey(platformID, accountID string) string {
	return strings.ToLower(strings.TrimSpace(platformID)) + ":" + strings.TrimSpace(accountID)
}

// canAutoRefreshAccount 判断某账号在后台自动巡检中是否允许发起网络刷新（检查平台冷却、账号冷却及 120s 最小间隔）。
func (g *riskGuardState) canAutoRefreshAccount(platformID, accountID string, now time.Time) (bool, string) {
	if g == nil {
		return true, ""
	}
	plat := strings.ToLower(strings.TrimSpace(platformID))
	key := g.accountKey(plat, accountID)
	g.mu.Lock()
	defer g.mu.Unlock()

	if p, ok := g.platformBackoff[plat]; ok && now.Before(p.Until) {
		return false, p.Reason
	}
	if a, ok := g.accountCooldown[key]; ok && now.Before(a.Until) {
		return false, a.Reason
	}
	if last, ok := g.lastAutoRefresh[key]; ok && now.Sub(last) < minAutoAccountRefreshInterval {
		return false, "min_interval"
	}
	return true, ""
}

func (g *riskGuardState) markAutoRefreshAttempt(platformID, accountID string, now time.Time) {
	if g == nil {
		return
	}
	key := g.accountKey(platformID, accountID)
	g.mu.Lock()
	g.lastAutoRefresh[key] = now
	g.mu.Unlock()
}

// canForegroundRefreshAccount 判断窗口从后台切回前台时是否允许刷新当前活跃账号（强制尊重平台/账号退避及 60s 前台冷却）。
func (g *riskGuardState) canForegroundRefreshAccount(platformID, accountID string, now time.Time) (bool, string) {
	if g == nil {
		return true, ""
	}
	plat := strings.ToLower(strings.TrimSpace(platformID))
	key := g.accountKey(plat, accountID)
	g.mu.Lock()
	defer g.mu.Unlock()

	if p, ok := g.platformBackoff[plat]; ok && now.Before(p.Until) {
		return false, p.Reason
	}
	if a, ok := g.accountCooldown[key]; ok && now.Before(a.Until) {
		return false, a.Reason
	}
	if last, ok := g.lastForegroundRef[key]; ok && now.Sub(last) < minForegroundActiveRefreshInterval {
		return false, "foreground_cooldown"
	}
	return true, ""
}

func (g *riskGuardState) markForegroundRefreshAttempt(platformID, accountID string, now time.Time) {
	if g == nil {
		return
	}
	key := g.accountKey(platformID, accountID)
	g.mu.Lock()
	g.lastForegroundRef[key] = now
	g.mu.Unlock()
}

// recordRateLimitOrRisk 在收到 429 或连续风控拒绝后设置指数退避冷却，避免持续撞线触发封号。
func (g *riskGuardState) recordRateLimitOrRisk(platformID, accountID string, retryAfter time.Duration, reason string, platformWide bool) time.Duration {
	if g == nil {
		return 0
	}
	plat := strings.ToLower(strings.TrimSpace(platformID))
	key := g.accountKey(plat, accountID)
	now := time.Now()

	g.mu.Lock()
	defer g.mu.Unlock()

	cur := g.accountCooldown[key]
	cur.Consecutive++
	backoff := calcExponentialBackoff(cur.Consecutive, retryAfter)
	cur.Until = now.Add(backoff)
	cur.Reason = nonEmptyOr(reason, "rate_limited")
	g.accountCooldown[key] = cur

	if platformWide {
		pCur := g.platformBackoff[plat]
		pCur.Consecutive++
		pDur := calcExponentialBackoff(pCur.Consecutive, retryAfter)
		pCur.Until = now.Add(pDur)
		pCur.Reason = cur.Reason
		g.platformBackoff[plat] = pCur
	}
	return backoff
}

func (g *riskGuardState) clearAccountBackoff(platformID, accountID string) {
	if g == nil {
		return
	}
	plat := strings.ToLower(strings.TrimSpace(platformID))
	key := g.accountKey(plat, accountID)
	g.mu.Lock()
	delete(g.accountCooldown, key)
	delete(g.platformBackoff, plat)
	g.mu.Unlock()
}

func calcExponentialBackoff(consecutive int, retryAfter time.Duration) time.Duration {
	base := 2 * time.Minute
	switch {
	case consecutive <= 1:
		base = 2 * time.Minute
	case consecutive == 2:
		base = 5 * time.Minute
	case consecutive == 3:
		base = 15 * time.Minute
	default:
		base = maxRiskBackoffDuration
	}
	if retryAfter > base {
		base = retryAfter
	}
	if base > maxRiskBackoffDuration {
		base = maxRiskBackoffDuration
	}
	return base
}

// parseRetryAfterDuration 解析 HTTP Retry-After 头（支持秒数与 HTTP-date）。
func parseRetryAfterDuration(h http.Header) time.Duration {
	if h == nil {
		return 0
	}
	raw := strings.TrimSpace(h.Get("Retry-After"))
	if raw == "" {
		return 0
	}
	if secs, err := strconv.Atoi(raw); err == nil && secs > 0 {
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(raw); err == nil {
		if d := time.Until(t); d > 0 {
			return d
		}
	}
	return 0
}

// sleepWithJitter 在非隔离宿主的真实网络批量/后台巡检中插入随机错峰抖动，隔离单测下跳过以免拖慢单测。
func (r *Runtime) sleepWithJitter(ctx context.Context, minMs, maxMs int) bool {
	if r.isolatedHost || maxMs <= 0 {
		return true
	}
	if minMs < 0 {
		minMs = 0
	}
	delayMs := minMs
	if maxMs > minMs {
		delayMs += cryptoRandIntn(maxMs - minMs + 1)
	}
	if delayMs <= 0 {
		return true
	}
	timer := time.NewTimer(time.Duration(delayMs) * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// isExplicitCodexDeviceLimitMessage 严格对齐 cockpit-tools/codex_device_restrictions.rs：
// 仅识别官方明确文案 "Device limit reached"，不做宽泛模糊匹配以免误判。
func isExplicitCodexDeviceLimitMessage(body []byte) bool {
	text := strings.TrimSpace(string(body))
	if text == "" || len(text) > 8192 {
		return false
	}
	if strings.EqualFold(text, "Device limit reached") || strings.EqualFold(text, "Device limit reached.") {
		return true
	}
	var doc map[string]any
	if json.Unmarshal(body, &doc) != nil {
		return false
	}
	checkField := func(v any) bool {
		s, ok := v.(string)
		if !ok {
			return false
		}
		trimmed := strings.TrimSpace(s)
		return strings.EqualFold(trimmed, "Device limit reached") || strings.EqualFold(trimmed, "Device limit reached.")
	}
	if checkField(doc["error_description"]) || checkField(doc["message"]) {
		return true
	}
	if errObj, ok := doc["error"].(map[string]any); ok {
		if checkField(errObj["message"]) || checkField(errObj["error_description"]) {
			return true
		}
	}
	if detail, ok := doc["detail"].(map[string]any); ok {
		if checkField(detail["message"]) {
			return true
		}
	}
	return false
}

// shouldSkipCodexBackgroundRefresh 后台自动巡检与定时唤醒跳过已失效/需重授权/已撤销/设备受限账号，避免反复触碰风控。
func shouldSkipCodexBackgroundRefresh(a storedCodexAccount) bool {
	return a.AuthMode == "apikey" || a.Disabled || a.RequiresReauth || a.TokenRevoked || a.DeviceRestricted
}

// shouldSkipAntigravityBackgroundRefresh 后台自动巡检跳过禁用/待授权/明确受限(403/VALIDATION_REQUIRED/ACCOUNT_DISABLED)/需重授权账号。
func shouldSkipAntigravityBackgroundRefresh(a storedAntigravityAccount) bool {
	if a.PendingOAuth || a.Disabled || a.RequiresReauth {
		return true
	}
	if a.Quota != nil && a.Quota.IsForbidden {
		return true
	}
	switch strings.ToUpper(strings.TrimSpace(a.ErrorReason)) {
	case "VALIDATION_REQUIRED", "SUBSCRIPTION_REQUIRED", "INVALID_GRANT", "ACCOUNT_DISABLED", "AUTH_FAILED", "AGY_CLI_ISOLATION_MISMATCH":
		return true
	}
	return false
}

// shouldSkipWorkBuddyBackgroundRefresh 后台自动巡检跳过明确需重登的 WorkBuddy 账号。
func shouldSkipWorkBuddyBackgroundRefresh(a storedWorkBuddyAccount) bool {
	return a.RequiresReauth
}
