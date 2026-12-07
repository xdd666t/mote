package freebies

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

func (r *repository) upsertCustomOffer(ctx context.Context, it OfferItem) (OfferItem, error) {
	now := time.Now().UnixMilli()
	if strings.TrimSpace(it.ID) == "" {
		it.ID = randomID("offer")
	}
	it.FeedID = "manual"
	it.Category = normalizeCategory(it.Category)
	if it.FirstSeenAt == 0 {
		it.FirstSeenAt = now
	}
	it.LastSeenAt = now
	if it.Fingerprint == "" {
		it.Fingerprint = offerFingerprint(it)
	}
	thBytes, _ := json.Marshal(it.Thresholds)
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO freebies_offers
			(id, feed_id, fingerprint, category, title, provider, value_text, cny_value, how_to_claim, usable_models,
			 thresholds_json, validity_text, deadline_at, deadline_text, verified_at_text, claim_url, diff_status,
			 first_seen_at, last_seen_at, removed_at)
		VALUES (?, 'manual', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', ?, ?, 0)
		ON CONFLICT(id) DO UPDATE SET
			fingerprint=excluded.fingerprint, category=excluded.category, title=excluded.title, provider=excluded.provider,
			value_text=excluded.value_text, cny_value=excluded.cny_value, how_to_claim=excluded.how_to_claim,
			usable_models=excluded.usable_models, thresholds_json=excluded.thresholds_json, validity_text=excluded.validity_text,
			deadline_at=excluded.deadline_at, deadline_text=excluded.deadline_text, verified_at_text=excluded.verified_at_text,
			claim_url=excluded.claim_url, last_seen_at=excluded.last_seen_at, removed_at=0`,
		it.ID, it.Fingerprint, it.Category, it.Title, it.Provider, it.ValueText, it.CNYValue, it.HowToClaim, it.UsableModels,
		string(thBytes), it.ValidityText, it.DeadlineAt, it.DeadlineText, it.VerifiedAtText, it.ClaimURL, it.FirstSeenAt, it.LastSeenAt,
	)
	return it, err
}

func (r *repository) deleteCustomOffer(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM freebies_offers WHERE id = ? AND feed_id = 'manual'`, id)
	return err
}

func (r *repository) listTasks(ctx context.Context) ([]CheckinTask, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, name, site_url, category, mode, template_id, linked_offer_id, enabled, reset_hour,
		       schedule_window_start, schedule_window_end, http_config_json, webview_config_json, created_at, updated_at
		FROM freebies_tasks
		ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]CheckinTask, 0)
	for rows.Next() {
		var t CheckinTask
		var en int
		var httpJSON, wvJSON string
		if err = rows.Scan(
			&t.ID, &t.Name, &t.SiteURL, &t.Category, &t.Mode, &t.TemplateID, &t.LinkedOfferID, &en, &t.ResetHour,
			&t.ScheduleWindowStart, &t.ScheduleWindowEnd, &httpJSON, &wvJSON, &t.CreatedAt, &t.UpdatedAt,
		); err != nil {
			return nil, err
		}
		t.Enabled = en != 0
		if strings.TrimSpace(httpJSON) != "" {
			var hc HTTPCheckinConfig
			if json.Unmarshal([]byte(httpJSON), &hc) == nil {
				t.HTTPConfig = &hc
			}
		}
		if strings.TrimSpace(wvJSON) != "" {
			var wc WebViewCheckinConfig
			if json.Unmarshal([]byte(wvJSON), &wc) == nil {
				t.WebViewConfig = &wc
			}
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *repository) getTask(ctx context.Context, id string) (CheckinTask, bool, error) {
	list, err := r.listTasks(ctx)
	if err != nil {
		return CheckinTask{}, false, err
	}
	for _, t := range list {
		if t.ID == id {
			return t, true, nil
		}
	}
	return CheckinTask{}, false, nil
}

func (r *repository) upsertTask(ctx context.Context, t CheckinTask) (CheckinTask, error) {
	now := time.Now().UnixMilli()
	if strings.TrimSpace(t.ID) == "" {
		t.ID = randomID("task")
	}
	if t.CreatedAt == 0 {
		t.CreatedAt = now
	}
	t.UpdatedAt = now
	if t.Mode != TaskModeWebView {
		t.Mode = TaskModeHTTP
	}
	t.Category = normalizeCategory(t.Category)
	if t.Category == OfferCatOther {
		t.Category = OfferCatDaily
	}
	if t.ResetHour < 0 || t.ResetHour > 23 {
		t.ResetHour = 0
	}
	var httpJSON, wvJSON string
	if t.HTTPConfig != nil {
		b, _ := json.Marshal(t.HTTPConfig)
		httpJSON = string(b)
	}
	if t.WebViewConfig != nil {
		b, _ := json.Marshal(t.WebViewConfig)
		wvJSON = string(b)
	}
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO freebies_tasks
			(id, name, site_url, category, mode, template_id, linked_offer_id, enabled, reset_hour,
			 schedule_window_start, schedule_window_end, http_config_json, webview_config_json, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name=excluded.name, site_url=excluded.site_url, category=excluded.category, mode=excluded.mode,
			template_id=excluded.template_id, linked_offer_id=excluded.linked_offer_id, enabled=excluded.enabled,
			reset_hour=excluded.reset_hour, schedule_window_start=excluded.schedule_window_start,
			schedule_window_end=excluded.schedule_window_end, http_config_json=excluded.http_config_json,
			webview_config_json=excluded.webview_config_json, updated_at=excluded.updated_at`,
		t.ID, strings.TrimSpace(t.Name), strings.TrimSpace(t.SiteURL), t.Category, t.Mode, t.TemplateID, t.LinkedOfferID,
		boolToInt(t.Enabled), t.ResetHour, t.ScheduleWindowStart, t.ScheduleWindowEnd, httpJSON, wvJSON, t.CreatedAt, t.UpdatedAt,
	)
	return t, err
}

func (r *repository) deleteTask(ctx context.Context, id string) ([]string, error) {
	accs, err := r.listAccounts(ctx)
	if err != nil {
		return nil, err
	}
	var sessions []string
	for _, a := range accs {
		if a.TaskID == id && a.SessionName != "" {
			sessions = append(sessions, a.SessionName)
		}
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx, `DELETE FROM freebies_accounts WHERE task_id = ?`, id); err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM freebies_tasks WHERE id = ?`, id); err != nil {
		return nil, err
	}
	return sessions, tx.Commit()
}

func (r *repository) listAccounts(ctx context.Context) ([]AccountRecord, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, task_id, label, identity, enabled, proxy_id, session_name, cred_sealed, cred_summary,
		       status, consecutive_auth_failures, circuit_open, circuit_reason, streak_days, last_checkin_date,
		       last_checkin_at, last_reward_text, last_balance_text, last_message, next_run_at, created_at, updated_at
		FROM freebies_accounts
		ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]AccountRecord, 0)
	for rows.Next() {
		var a AccountRecord
		var en, circ int
		if err = rows.Scan(
			&a.ID, &a.TaskID, &a.Label, &a.Identity, &en, &a.ProxyID, &a.SessionName, &a.CredSealed, &a.CredSummary,
			&a.Status, &a.ConsecutiveAuthFailures, &circ, &a.CircuitReason, &a.StreakDays, &a.LastCheckinDate,
			&a.LastCheckinAt, &a.LastRewardText, &a.LastBalanceText, &a.LastMessage, &a.NextRunAt, &a.CreatedAt, &a.UpdatedAt,
		); err != nil {
			return nil, err
		}
		a.Enabled = en != 0
		a.CircuitOpen = circ != 0
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *repository) getAccount(ctx context.Context, id string) (AccountRecord, bool, error) {
	var a AccountRecord
	var en, circ int
	err := r.db.QueryRowContext(ctx, `
		SELECT id, task_id, label, identity, enabled, proxy_id, session_name, cred_sealed, cred_summary,
		       status, consecutive_auth_failures, circuit_open, circuit_reason, streak_days, last_checkin_date,
		       last_checkin_at, last_reward_text, last_balance_text, last_message, next_run_at, created_at, updated_at
		FROM freebies_accounts WHERE id = ?`, id).Scan(
		&a.ID, &a.TaskID, &a.Label, &a.Identity, &en, &a.ProxyID, &a.SessionName, &a.CredSealed, &a.CredSummary,
		&a.Status, &a.ConsecutiveAuthFailures, &circ, &a.CircuitReason, &a.StreakDays, &a.LastCheckinDate,
		&a.LastCheckinAt, &a.LastRewardText, &a.LastBalanceText, &a.LastMessage, &a.NextRunAt, &a.CreatedAt, &a.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return a, false, nil
	}
	if err != nil {
		return a, false, err
	}
	a.Enabled = en != 0
	a.CircuitOpen = circ != 0
	return a, true, nil
}

func (r *repository) saveAccount(ctx context.Context, a AccountRecord) (AccountRecord, error) {
	now := time.Now().UnixMilli()
	if strings.TrimSpace(a.ID) == "" {
		a.ID = randomID("acc")
	}
	if strings.TrimSpace(a.SessionName) == "" {
		a.SessionName = "freebies_" + a.ID
	}
	if a.CreatedAt == 0 {
		a.CreatedAt = now
	}
	if strings.TrimSpace(a.Status) == "" {
		a.Status = StatusIdle
	}
	a.UpdatedAt = now
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO freebies_accounts
			(id, task_id, label, identity, enabled, proxy_id, session_name, cred_sealed, cred_summary,
			 status, consecutive_auth_failures, circuit_open, circuit_reason, streak_days, last_checkin_date,
			 last_checkin_at, last_reward_text, last_balance_text, last_message, next_run_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			task_id=excluded.task_id, label=excluded.label, identity=excluded.identity, enabled=excluded.enabled,
			proxy_id=excluded.proxy_id, session_name=excluded.session_name, cred_sealed=excluded.cred_sealed,
			cred_summary=excluded.cred_summary, status=excluded.status,
			consecutive_auth_failures=excluded.consecutive_auth_failures, circuit_open=excluded.circuit_open,
			circuit_reason=excluded.circuit_reason, streak_days=excluded.streak_days,
			last_checkin_date=excluded.last_checkin_date, last_checkin_at=excluded.last_checkin_at,
			last_reward_text=excluded.last_reward_text, last_balance_text=excluded.last_balance_text,
			last_message=excluded.last_message, next_run_at=excluded.next_run_at, updated_at=excluded.updated_at`,
		a.ID, a.TaskID, strings.TrimSpace(a.Label), strings.TrimSpace(a.Identity), boolToInt(a.Enabled), a.ProxyID,
		a.SessionName, a.CredSealed, a.CredSummary, a.Status, a.ConsecutiveAuthFailures, boolToInt(a.CircuitOpen),
		a.CircuitReason, a.StreakDays, a.LastCheckinDate, a.LastCheckinAt, a.LastRewardText, a.LastBalanceText,
		a.LastMessage, a.NextRunAt, a.CreatedAt, a.UpdatedAt,
	)
	return a, err
}

func (r *repository) deleteAccount(ctx context.Context, id string) (string, error) {
	acc, ok, err := r.getAccount(ctx, id)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", nil
	}
	_, err = r.db.ExecContext(ctx, `DELETE FROM freebies_accounts WHERE id = ?`, id)
	return acc.SessionName, err
}

func (r *repository) appendLog(ctx context.Context, entry CheckinLogEntry, retention int) error {
	if strings.TrimSpace(entry.ID) == "" {
		entry.ID = randomID("log")
	}
	if entry.CreatedAt == 0 {
		entry.CreatedAt = time.Now().UnixMilli()
	}
	if retention < 50 {
		retention = 500
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `
		INSERT INTO freebies_checkin_logs
			(id, task_id, account_id, task_name, account_label, mode, trigger, status, reward_text, balance_text, http_status, message, duration_ms, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		entry.ID, entry.TaskID, entry.AccountID, entry.TaskName, entry.AccountLabel, entry.Mode, entry.Trigger,
		entry.Status, entry.RewardText, entry.BalanceText, entry.HTTPStatus, scrubLogMessage(entry.Message), entry.DurationMs, entry.CreatedAt,
	)
	if err != nil {
		return err
	}
	_, _ = tx.ExecContext(ctx, `
		DELETE FROM freebies_checkin_logs WHERE id NOT IN (
			SELECT id FROM freebies_checkin_logs ORDER BY created_at DESC LIMIT ?
		)`, retention)
	return tx.Commit()
}

func (r *repository) listLogs(ctx context.Context, limit int) ([]CheckinLogEntry, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, task_id, account_id, task_name, account_label, mode, trigger, status,
		       reward_text, balance_text, http_status, message, duration_ms, created_at
		FROM freebies_checkin_logs
		ORDER BY created_at DESC
		LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]CheckinLogEntry, 0)
	for rows.Next() {
		var e CheckinLogEntry
		if err = rows.Scan(
			&e.ID, &e.TaskID, &e.AccountID, &e.TaskName, &e.AccountLabel, &e.Mode, &e.Trigger, &e.Status,
			&e.RewardText, &e.BalanceText, &e.HTTPStatus, &e.Message, &e.DurationMs, &e.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (r *repository) clearLogs(ctx context.Context) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM freebies_checkin_logs`)
	return err
}

func (r *repository) listVaultKeys(ctx context.Context) ([]VaultKeyRecord, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, name, provider, api_style, base_url, key_sealed, key_mask, free_models_json,
		       daily_limit_text, expires_at, proxy_id, linked_offer_id, probe_url, status,
		       last_probe_at, last_latency_ms, last_balance_text, last_models_count, last_error, notes, created_at, updated_at
		FROM freebies_vault_keys
		ORDER BY updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]VaultKeyRecord, 0)
	for rows.Next() {
		var k VaultKeyRecord
		var modelsJSON string
		if err = rows.Scan(
			&k.ID, &k.Name, &k.Provider, &k.APIStyle, &k.BaseURL, &k.KeySealed, &k.KeyMask, &modelsJSON,
			&k.DailyLimitText, &k.ExpiresAt, &k.ProxyID, &k.LinkedOfferID, &k.ProbeURL, &k.Status,
			&k.LastProbeAt, &k.LastLatencyMs, &k.LastBalanceText, &k.LastModelsCount, &k.LastError, &k.Notes, &k.CreatedAt, &k.UpdatedAt,
		); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(modelsJSON), &k.FreeModels)
		if k.FreeModels == nil {
			k.FreeModels = []string{}
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

func (r *repository) getVaultKey(ctx context.Context, id string) (VaultKeyRecord, bool, error) {
	list, err := r.listVaultKeys(ctx)
	if err != nil {
		return VaultKeyRecord{}, false, err
	}
	for _, k := range list {
		if k.ID == id {
			return k, true, nil
		}
	}
	return VaultKeyRecord{}, false, nil
}

func (r *repository) saveVaultKey(ctx context.Context, k VaultKeyRecord) (VaultKeyRecord, error) {
	now := time.Now().UnixMilli()
	if strings.TrimSpace(k.ID) == "" {
		k.ID = randomID("vkey")
	}
	if k.CreatedAt == 0 {
		k.CreatedAt = now
	}
	if strings.TrimSpace(k.APIStyle) == "" {
		k.APIStyle = "openai"
	}
	if strings.TrimSpace(k.Status) == "" {
		k.Status = "unknown"
	}
	k.UpdatedAt = now
	modelsBytes, _ := json.Marshal(k.FreeModels)
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO freebies_vault_keys
			(id, name, provider, api_style, base_url, key_sealed, key_mask, free_models_json,
			 daily_limit_text, expires_at, proxy_id, linked_offer_id, probe_url, status,
			 last_probe_at, last_latency_ms, last_balance_text, last_models_count, last_error, notes, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name=excluded.name, provider=excluded.provider, api_style=excluded.api_style, base_url=excluded.base_url,
			key_sealed=excluded.key_sealed, key_mask=excluded.key_mask, free_models_json=excluded.free_models_json,
			daily_limit_text=excluded.daily_limit_text, expires_at=excluded.expires_at, proxy_id=excluded.proxy_id,
			linked_offer_id=excluded.linked_offer_id, probe_url=excluded.probe_url, status=excluded.status,
			last_probe_at=excluded.last_probe_at, last_latency_ms=excluded.last_latency_ms,
			last_balance_text=excluded.last_balance_text, last_models_count=excluded.last_models_count,
			last_error=excluded.last_error, notes=excluded.notes, updated_at=excluded.updated_at`,
		k.ID, strings.TrimSpace(k.Name), strings.TrimSpace(k.Provider), k.APIStyle, strings.TrimSpace(k.BaseURL),
		k.KeySealed, k.KeyMask, string(modelsBytes), k.DailyLimitText, k.ExpiresAt, k.ProxyID, k.LinkedOfferID,
		strings.TrimSpace(k.ProbeURL), k.Status, k.LastProbeAt, k.LastLatencyMs, k.LastBalanceText, k.LastModelsCount,
		k.LastError, k.Notes, k.CreatedAt, k.UpdatedAt,
	)
	return k, err
}

func (r *repository) deleteVaultKey(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM freebies_vault_keys WHERE id = ?`, id)
	return err
}

func (r *repository) listProxies(ctx context.Context) ([]ProxyRecord, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, name, scheme, host, port, username, auth_sealed, has_password, enabled,
		       last_latency_ms, last_test_at, last_error, created_at, updated_at
		FROM freebies_proxies
		ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ProxyRecord, 0)
	for rows.Next() {
		var p ProxyRecord
		var hp, en int
		if err = rows.Scan(
			&p.ID, &p.Name, &p.Scheme, &p.Host, &p.Port, &p.Username, &p.AuthSealed, &hp, &en,
			&p.LastLatencyMs, &p.LastTestAt, &p.LastError, &p.CreatedAt, &p.UpdatedAt,
		); err != nil {
			return nil, err
		}
		p.HasPassword = hp != 0
		p.Enabled = en != 0
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *repository) getProxy(ctx context.Context, id string) (ProxyRecord, bool, error) {
	list, err := r.listProxies(ctx)
	if err != nil {
		return ProxyRecord{}, false, err
	}
	for _, p := range list {
		if p.ID == id {
			return p, true, nil
		}
	}
	return ProxyRecord{}, false, nil
}

func (r *repository) saveProxy(ctx context.Context, p ProxyRecord) (ProxyRecord, error) {
	now := time.Now().UnixMilli()
	if strings.TrimSpace(p.ID) == "" {
		p.ID = randomID("proxy")
	}
	if p.CreatedAt == 0 {
		p.CreatedAt = now
	}
	p.UpdatedAt = now
	p.Scheme = strings.ToLower(strings.TrimSpace(p.Scheme))
	switch p.Scheme {
	case "http", "https", "socks5", "socks5h":
	default:
		return p, fmt.Errorf("不支持的代理协议: %s", p.Scheme)
	}
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO freebies_proxies
			(id, name, scheme, host, port, username, auth_sealed, has_password, enabled,
			 last_latency_ms, last_test_at, last_error, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name=excluded.name, scheme=excluded.scheme, host=excluded.host, port=excluded.port,
			username=excluded.username, auth_sealed=excluded.auth_sealed, has_password=excluded.has_password,
			enabled=excluded.enabled, last_latency_ms=excluded.last_latency_ms, last_test_at=excluded.last_test_at,
			last_error=excluded.last_error, updated_at=excluded.updated_at`,
		p.ID, strings.TrimSpace(p.Name), p.Scheme, strings.TrimSpace(p.Host), p.Port, strings.TrimSpace(p.Username),
		p.AuthSealed, boolToInt(p.HasPassword), boolToInt(p.Enabled), p.LastLatencyMs, p.LastTestAt, p.LastError, p.CreatedAt, p.UpdatedAt,
	)
	return p, err
}

func (r *repository) deleteProxy(ctx context.Context, id string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	_, _ = tx.ExecContext(ctx, `UPDATE freebies_accounts SET proxy_id = '' WHERE proxy_id = ?`, id)
	_, _ = tx.ExecContext(ctx, `UPDATE freebies_vault_keys SET proxy_id = '' WHERE proxy_id = ?`, id)
	if _, err = tx.ExecContext(ctx, `DELETE FROM freebies_proxies WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}
