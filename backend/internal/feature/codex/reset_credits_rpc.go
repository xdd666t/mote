package codex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
)

const (
	resetCreditsURL = "https://chatgpt.com/backend-api/wham/rate-limit-reset-credits"
	resetCreditTTL  = 15 * time.Minute
)

type resetCreditResult struct {
	AvailableCount int               `json:"availableCount"`
	Credits        []ResetCreditTime `json:"credits"`
	CheckedAt      int64             `json:"checkedAt"`
	Confirmation   string            `json:"confirmation,omitempty"`
	creditID       string
}

type resetCreditEntry struct {
	result              resetCreditResult
	err                 error
	until               time.Time
	recordedAt          int64
	refreshedAt         int64
	quotaUpdatedAt      int64
	creds               string
	consumedPendingSync bool
	unknownReset        bool
	prevAvailableCount  int
}

func quotaUpdatedAtMs(acc spi.StoredAccount) int64 {
	if q := decodeQuota(acc); q != nil {
		return q.UpdatedAt
	}
	return 0
}

func newResetCreditErrorEntry(acc spi.StoredAccount, err error, until time.Time, now time.Time) resetCreditEntry {
	return resetCreditEntry{
		err:            err,
		until:          until,
		recordedAt:     now.UnixMilli(),
		refreshedAt:    acc.LastRefreshedAt,
		quotaUpdatedAt: quotaUpdatedAtMs(acc),
		creds:          acc.CredentialsSealed,
	}
}

func (e resetCreditEntry) isValidFor(acc spi.StoredAccount, now time.Time) bool {
	if !now.Before(e.until) {
		return false
	}
	if e.err == nil {
		return e.result.matches(acc, now)
	}
	if e.consumedPendingSync {
		return quotaUpdatedAtMs(acc) <= e.recordedAt
	}
	if e.unknownReset {
		if q := decodeQuota(acc); q != nil && q.UpdatedAt > e.recordedAt && q.ResetCreditsAvailable < e.prevAvailableCount {
			return false
		}
		return true
	}
	return acc.LastRefreshedAt == e.refreshedAt &&
		quotaUpdatedAtMs(acc) == e.quotaUpdatedAt &&
		acc.CredentialsSealed == e.creds
}

func formatResetWait(d time.Duration) string {
	secs := max(1, int(math.Ceil(d.Seconds())))
	if secs < 60 {
		return fmt.Sprintf("%d秒", secs)
	}
	if secs < 3600 {
		mins := secs / 60
		rem := secs % 60
		if rem == 0 {
			return fmt.Sprintf("%d分钟", mins)
		}
		return fmt.Sprintf("%d分%d秒", mins, rem)
	}
	hours := secs / 3600
	mins := (secs % 3600) / 60
	if mins == 0 {
		return fmt.Sprintf("%d小时", hours)
	}
	return fmt.Sprintf("%d小时%d分钟", hours, mins)
}

func (c *resetCreditCache) checkRateLimit(host spi.HostServices, id string, now time.Time) error {
	if now.Before(c.backoffUntil) {
		return fmt.Errorf("Codex 正在限流，请约 %s 后再试", formatResetWait(c.backoffUntil.Sub(now)))
	}
	if env, ok := host.(*hostenv.Env); ok && env != nil && env.RiskGuard != nil {
		if rem, _ := env.RiskGuard.AccountBackoffRemaining(PlatformID, id, now); rem > 0 {
			return fmt.Errorf("该账号刚触发限流，请约 %s 后再试", formatResetWait(rem))
		}
	}
	return nil
}

type resetCreditCache struct {
	// 只允许一个人工查询在途，忙时立即返回，不排队补发。
	mu           sync.Mutex
	entries      map[[3]string]resetCreditEntry
	backoffUntil time.Time
}

func (p *Plugin) getResetCreditTimes(ctx context.Context, id string) (resetCreditResult, error) {
	var empty resetCreditResult
	if id == "" || p.svc.Store == nil || p.svc.Host == nil {
		return empty, errors.New("无法读取账号")
	}
	acc, found, err := p.svc.Store.GetAccount(ctx, id)
	if err != nil || !found || acc.Platform != PlatformID || acc.ID != id {
		return empty, errors.New("找不到对应的 Codex 账号")
	}
	pl := decodePayload(acc)
	if !resetAllowed(acc, pl) {
		return empty, errors.New("账号状态异常，已暂停查询有效期")
	}

	c := &p.resetCredits
	if !c.mu.TryLock() {
		return empty, errors.New("正在查询有效期，请稍后再试")
	}
	defer c.mu.Unlock()
	now := time.Now()
	key := [3]string{id, pl.AccountID, pl.UserID}
	if entry, ok := c.entries[key]; ok && entry.isValidFor(acc, now) {
		result := entry.result
		result.Credits = slices.Clone(result.Credits)
		return result, entry.err
	}
	if err := c.checkRateLimit(p.svc.Host, id, now); err != nil {
		return empty, err
	}
	delete(c.entries, key)
	if !c.reserveSpace(now) {
		return empty, errors.New("查询次数过多，请稍后再试")
	}
	result, wait, err := p.requestResetCreditTimes(ctx, acc, pl)
	now = time.Now()
	if wait > 0 {
		c.backoffUntil = now.Add(wait)
	}
	if err == nil {
		snapshot := result
		snapshot.Confirmation = ""
		raw, e := json.Marshal(snapshot)
		if e != nil {
			return empty, e
		}
		if e = p.svc.Store.PutRawDocument(ctx, creditDocKey(key), string(raw)); e != nil {
			return empty, e
		}
		c.entries[key] = resetCreditEntry{result: result, until: now.Add(resetCreditTTL)}
	} else {
		c.entries[key] = newResetCreditErrorEntry(acc, err, now.Add(5*time.Minute), now)
	}
	result.Credits = slices.Clone(result.Credits)
	return result, err
}

func (c *resetCreditCache) reserveSpace(now time.Time) bool {
	if c.entries == nil {
		c.entries = make(map[[3]string]resetCreditEntry)
	}
	for k, entry := range c.entries {
		if !now.Before(entry.until) {
			delete(c.entries, k)
		}
	}
	return len(c.entries) < 128
}

func resetAllowed(acc spi.StoredAccount, pl Payload) bool {
	return pl.AuthMode == "oauth" && !acc.RequiresReauth && !pl.DeviceRestricted && !pl.TokenRevoked &&
		acc.Status != "disabled" && acc.Status != "banned" && acc.QuotaError == ""
}

func (p *Plugin) resetIdentity(acc spi.StoredAccount, pl Payload) (Identity, string, error) {
	creds := p.openCredentials(acc)
	if creds.AccessToken == "" || isJWTExpired(creds.AccessToken) {
		return Identity{}, "", errors.New("登录凭据已过期，请等待账号同步")
	}
	ident := ExtractIdentity(creds.IDToken, creds.AccessToken)
	accountID := spi.NonEmptyOr(pl.AccountID, ident.AccountID)
	if accountID == "" || identityMismatch(ident.AccountID, pl.AccountID) || identityMismatch(ident.UserID, pl.UserID) {
		return Identity{}, "", errors.New("无法确认账号身份，已停止操作")
	}
	return Identity{AccountID: accountID, UserID: spi.NonEmptyOr(pl.UserID, ident.UserID)}, creds.AccessToken, nil
}

func identityMismatch(a, b string) bool {
	return a != "" && b != "" && !strings.EqualFold(a, b)
}

func (p *Plugin) requestResetCreditTimes(ctx context.Context, acc spi.StoredAccount, pl Payload) (resetCreditResult, time.Duration, error) {
	var empty resetCreditResult
	ident, token, err := p.resetIdentity(acc, pl)
	if err != nil {
		return empty, 0, err
	}
	id, accountID, userID := acc.ID, ident.AccountID, ident.UserID
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if p.svc.Proxy != nil {
		ctx = p.svc.Proxy.WithAccountProxy(ctx, PlatformID, id)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, resetCreditsURL, nil)
	if err != nil {
		return empty, 0, err
	}
	resp, err := p.doCreditRequest(req, accountID, token)
	if err != nil {
		return empty, 0, errors.New("查询有效期失败，请稍后再试")
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		wait := hostenv.ParseRetryAfterDuration(resp.Header)
		cooldown := p.svc.Host.RecordRateLimit(PlatformID, id, wait, "codex_reset_credits_429", true)
		return empty, max(wait, cooldown, resetCreditTTL), errors.New("Codex 正在限流，已暂停查询")
	}
	if resp.StatusCode != http.StatusOK {
		return empty, 0, errors.New("Codex 未返回有效期，请稍后再试")
	}
	const limit = 128 * 1024
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	var payload struct {
		resetCreditSummary
		AccountID string `json:"account_id"`
		UserID    string `json:"user_id"`
	}
	if err != nil || len(body) > limit || json.Unmarshal(body, &payload) != nil ||
		payload.AvailableCount == nil || *payload.AvailableCount < 0 ||
		identityMismatch(payload.AccountID, accountID) || identityMismatch(payload.UserID, userID) {
		return empty, 0, errors.New("无法核实该账号的重置明细")
	}
	count, credits := payload.available()
	if credits == nil {
		credits = []ResetCreditTime{}
	}
	result := resetCreditResult{AvailableCount: count, Credits: credits, CheckedAt: time.Now().UnixMilli()}
	result.prepareReset(payload.Credits)
	return result, 0, nil
}
