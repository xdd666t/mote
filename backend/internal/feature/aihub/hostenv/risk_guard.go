package hostenv

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// MinAutoAccountRefreshInterval 为自动后台巡检的单账号硬底线最小刷新间隔，防止多入口叠加高频打爆风控。
	MinAutoAccountRefreshInterval = 5 * time.Minute
	// MinForegroundActiveRefreshInterval 为窗口从后台切回前台时刷新当前活跃账号的最小冷却间隔。
	MinForegroundActiveRefreshInterval = 60 * time.Second
	// CodexAccountCheckCacheTTL 为 accounts/check 订阅元数据最小缓存时长（24 小时）。
	CodexAccountCheckCacheTTL = 24 * time.Hour
	// MaxRiskBackoffDuration 429 / 连续风控退避上限。
	MaxRiskBackoffDuration = 30 * time.Minute
	// CodexDeviceRestrictedMsg 与 cockpit-tools 一致的明确暂停提示。
	CodexDeviceRestrictedMsg = "检测到设备限制（Device limit reached），已自动暂停该账号后台刷新与自动切号以保护账号安全"
)

type RiskCooldownEntry struct {
	Until       time.Time
	Consecutive int
	Reason      string
}

type RiskGuardState struct {
	mu                sync.Mutex
	accountCooldown   map[string]RiskCooldownEntry
	platformBackoff   map[string]RiskCooldownEntry
	lastAutoRefresh   map[string]time.Time
	lastForegroundRef map[string]time.Time
}

func NewRiskGuardState() *RiskGuardState {
	return &RiskGuardState{
		accountCooldown:   make(map[string]RiskCooldownEntry),
		platformBackoff:   make(map[string]RiskCooldownEntry),
		lastAutoRefresh:   make(map[string]time.Time),
		lastForegroundRef: make(map[string]time.Time),
	}
}

func (g *RiskGuardState) accountKey(platformID, accountID string) string {
	return strings.ToLower(strings.TrimSpace(platformID)) + ":" + strings.TrimSpace(accountID)
}

func (g *RiskGuardState) CanAutoRefreshAccount(platformID, accountID string, now time.Time) (bool, string) {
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
	if last, ok := g.lastAutoRefresh[key]; ok && now.Sub(last) < MinAutoAccountRefreshInterval {
		return false, "min_interval"
	}
	return true, ""
}

func (g *RiskGuardState) MarkAutoRefreshAttempt(platformID, accountID string, now time.Time) {
	if g == nil {
		return
	}
	key := g.accountKey(platformID, accountID)
	g.mu.Lock()
	g.lastAutoRefresh[key] = now
	g.mu.Unlock()
}

func (g *RiskGuardState) CanForegroundRefreshAccount(platformID, accountID string, now time.Time) (bool, string) {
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
	if last, ok := g.lastForegroundRef[key]; ok && now.Sub(last) < MinForegroundActiveRefreshInterval {
		return false, "foreground_cooldown"
	}
	return true, ""
}

func (g *RiskGuardState) MarkForegroundRefreshAttempt(platformID, accountID string, now time.Time) {
	if g == nil {
		return
	}
	key := g.accountKey(platformID, accountID)
	g.mu.Lock()
	g.lastForegroundRef[key] = now
	g.mu.Unlock()
}

func (g *RiskGuardState) RecordRateLimitOrRisk(platformID, accountID string, retryAfter time.Duration, reason string, platformWide bool) time.Duration {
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
	backoff := CalcExponentialBackoff(cur.Consecutive, retryAfter)
	cur.Until = now.Add(backoff)
	if strings.TrimSpace(reason) == "" {
		cur.Reason = "rate_limited"
	} else {
		cur.Reason = strings.TrimSpace(reason)
	}
	g.accountCooldown[key] = cur

	if platformWide {
		pCur := g.platformBackoff[plat]
		pCur.Consecutive++
		pDur := CalcExponentialBackoff(pCur.Consecutive, retryAfter)
		pCur.Until = now.Add(pDur)
		pCur.Reason = cur.Reason
		g.platformBackoff[plat] = pCur
	}
	return backoff
}

func (g *RiskGuardState) ClearAccountBackoff(platformID, accountID string) {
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

func CalcExponentialBackoff(consecutive int, retryAfter time.Duration) time.Duration {
	base := 2 * time.Minute
	switch {
	case consecutive <= 1:
		base = 2 * time.Minute
	case consecutive == 2:
		base = 5 * time.Minute
	case consecutive == 3:
		base = 15 * time.Minute
	default:
		base = MaxRiskBackoffDuration
	}
	if retryAfter > base {
		base = retryAfter
	}
	if base > MaxRiskBackoffDuration {
		base = MaxRiskBackoffDuration
	}
	return base
}

func ParseRetryAfterDuration(h http.Header) time.Duration {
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

func CryptoRandIntn(n int) int {
	if n <= 1 {
		return 0
	}
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return int(time.Now().UnixNano() % int64(n))
	}
	return int(binary.LittleEndian.Uint64(buf[:]) % uint64(n))
}

func SleepWithJitter(ctx context.Context, isolatedHost bool, minMs, maxMs int) bool {
	if isolatedHost || maxMs <= 0 {
		return true
	}
	if minMs < 0 {
		minMs = 0
	}
	delayMs := minMs
	if maxMs > minMs {
		delayMs += CryptoRandIntn(maxMs - minMs + 1)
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

func IsExplicitCodexDeviceLimitMessage(body []byte) bool {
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
