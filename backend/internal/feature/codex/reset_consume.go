package codex

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/core/contract"
)

func (p *Plugin) doCreditRequest(req *http.Request, accountID, token string) (*http.Response, error) {
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("ChatGPT-Account-Id", accountID)
	p.applyAuthHeaders(req.Context(), req)
	client := *p.svc.Host.HTTPClient()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return client.Do(req)
}

// 兑换仅绑定本次只读查询中最早到期的一张。真实 ID 不下发、不写入配额快照。
func (r *resetCreditResult) prepareReset(raw json.RawMessage) {
	if len(r.Credits) == 0 || len(r.Credits) != r.AvailableCount {
		return
	}
	first := r.Credits[0]
	if first.ExpiresAt <= r.CheckedAt {
		return
	}
	var records []struct {
		ID         string `json:"id"`
		Status     string `json:"status"`
		Type       string `json:"reset_type"`
		Expires    any    `json:"expires_at"`
		Granted    any    `json:"granted_at"`
		Applicable *bool  `json:"applicable"`
	}
	if json.Unmarshal(raw, &records) != nil {
		return
	}
	for _, item := range records {
		if item.Status != "available" || hostenv.ParseTimestampMs(item.Expires) != first.ExpiresAt || hostenv.ParseTimestampMs(item.Granted) != first.GrantedAt {
			continue
		}
		if item.ID == "" || strings.TrimSpace(item.ID) != item.ID || (item.Type != "" && item.Type != "codex_rate_limits") || (item.Applicable != nil && !*item.Applicable) || first.GrantedAt > r.CheckedAt {
			return
		}
		var b [16]byte
		rand.Read(b[:])
		b[6] = b[6]&15 | 64
		b[8] = b[8]&63 | 128
		r.Confirmation = fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
		r.creditID = item.ID
		return
	}
}

var errResetUnknown = errors.New("重置结果未确认，请先在 Codex 核对，勿重复操作")

func (p *Plugin) consumeResetCredit(ctx context.Context, raw json.RawMessage) (any, error) {
	in, err := contract.DecodeParams[struct {
		AccountID    string `json:"accountId"`
		Confirmation string `json:"confirmation"`
	}](raw)
	if err != nil || in.AccountID == "" || in.Confirmation == "" {
		return nil, errors.New("请先查询并确认重置次数")
	}
	id := in.AccountID
	c := &p.resetCredits
	if !c.mu.TryLock() {
		return nil, errors.New("已有操作进行中，请勿重复提交")
	}
	defer c.mu.Unlock()
	lock := p.svc.Host.LockForAccount(PlatformID, id)
	if !lock.TryLock() {
		return nil, errors.New("账号正在同步，请稍后再试")
	}
	defer lock.Unlock()
	acc, ok, err := p.svc.Store.GetAccount(ctx, id)
	pl := decodePayload(acc)
	if err != nil || !ok || acc.ID != id || acc.Platform != PlatformID || !resetAllowed(acc, pl) {
		return nil, errors.New("账号状态异常，无法重置")
	}
	key := [3]string{id, pl.AccountID, pl.UserID}
	entry := c.entries[key]
	r := entry.result
	now := time.Now()
	if r.Confirmation != in.Confirmation || r.creditID == "" || !now.Before(entry.until) || r.Credits[0].ExpiresAt <= now.UnixMilli() {
		return nil, errors.New("重置明细已失效，请重新查询")
	}
	if !r.matches(acc, now) {
		return nil, errors.New("可用次数已变化，请稍后再查")
	}
	if err := c.checkRateLimit(p.svc.Host, id, now); err != nil {
		return nil, err
	}
	ident, token, err := p.resetIdentity(acc, pl)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	if p.svc.Proxy != nil {
		ctx = p.svc.Proxy.WithAccountProxy(ctx, PlatformID, id)
	}
	body, _ := json.Marshal(map[string]string{"credit_id": r.creditID, "redeem_request_id": r.Confirmation})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, resetCreditsURL+"/consume", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	// 发送前作废确认，超时也不能用原确认再提交。
	if err := p.svc.Store.PutRawDocument(ctx, creditDocKey(key), "null"); err != nil {
		return nil, err
	}
	pendingEntry := newResetCreditErrorEntry(acc, errResetUnknown, now.Add(resetCreditTTL), now)
	pendingEntry.unknownReset = true
	pendingEntry.prevAvailableCount = r.AvailableCount
	c.entries[key] = pendingEntry
	err = p.postReset(req, id, ident.AccountID, token, r.creditID)
	doneNow := time.Now()
	if err != nil {
		failedEntry := newResetCreditErrorEntry(acc, err, doneNow.Add(resetCreditTTL), doneNow)
		failedEntry.unknownReset = errors.Is(err, errResetUnknown)
		failedEntry.prevAvailableCount = r.AvailableCount
		c.entries[key] = failedEntry
		return nil, err
	}
	okEntry := newResetCreditErrorEntry(acc, errors.New("已重置，请等待额度同步"), doneNow.Add(resetCreditTTL), doneNow)
	okEntry.consumedPendingSync = true
	c.entries[key] = okEntry
	return map[string]bool{"reset": true}, nil
}

func (p *Plugin) postReset(req *http.Request, id, accountID, token, creditID string) error {
	resp, err := p.doCreditRequest(req, accountID, token)
	if err != nil {
		return errResetUnknown
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		wait := hostenv.ParseRetryAfterDuration(resp.Header)
		cooldown := p.svc.Host.RecordRateLimit(PlatformID, id, wait, "codex_reset_429", true)
		p.resetCredits.backoffUntil = time.Now().Add(max(wait, cooldown, resetCreditTTL))
		return errors.New("Codex 已限流，已暂停重置")
	}
	if resp.StatusCode != http.StatusOK {
		return errResetUnknown
	}
	var receipt struct {
		Code   string `json:"code"`
		Credit struct {
			ID string `json:"id"`
		} `json:"credit"`
		Windows *int `json:"windows_reset"`
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 65537))
	if err != nil || len(data) > 65536 || json.Unmarshal(data, &receipt) != nil {
		return errResetUnknown
	}
	switch receipt.Code {
	case "reset":
		if receipt.Credit.ID != "" && receipt.Credit.ID != creditID || receipt.Windows != nil && *receipt.Windows <= 0 {
			return errResetUnknown
		}
		return nil
	case "nothing_to_reset":
		return errors.New("当前额度无需重置")
	case "no_credit":
		return errors.New("已无可用重置次数，请同步额度")
	case "already_redeemed":
		return errors.New("该次重置已使用，请同步额度")
	}
	return errResetUnknown
}
