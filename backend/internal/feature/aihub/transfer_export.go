package aihub

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"mote/backend/internal/core/persistence"
)

// ExportDataInput 描述导出的参数：支持 cockpit-tools 兼容 JSON、Mote 原生最优 JSON、gzip 主密码加密备份与零凭据脱敏清单。
type ExportDataInput struct {
	Mode              string   `json:"mode"`                        // "cockpit_json" | "mote_json" | "encrypted" | "sanitized"
	Platform          string   `json:"platform,omitempty"`          // "all" | "codex" | "antigravity" | "workbuddy"
	AccountIDs        []string `json:"accountIds,omitempty"`        // 可选勾选子集（单账号或批量）
	Passphrase        string   `json:"passphrase,omitempty"`        // encrypted 模式必填
	SavePath          string   `json:"savePath,omitempty"`          // 非空时原子落盘
	StripPersonalMeta bool     `json:"stripPersonalMeta,omitempty"` // 剥离个人分组、标签、备注、排序与使用时间戳（单账号分享自动开启）
}

// ExportDataResult 描述导出回执。
type ExportDataResult struct {
	Mode         string `json:"mode"`
	SavedPath    string `json:"savedPath,omitempty"`
	Content      string `json:"content,omitempty"`
	FileName     string `json:"fileName"`
	SizeBytes    int    `json:"sizeBytes"`
	AccountCount int    `json:"accountCount"`
}

// ExportAccounts 保持兼容旧接口：导出脱敏 JSON。
func (r *Runtime) ExportAccounts(platformID string) (string, error) {
	res, err := r.ExportData(ExportDataInput{Mode: "sanitized", Platform: platformID})
	if err != nil {
		return "", err
	}
	return res.Content, nil
}

// ExportData 按所选格式（cockpit_json / mote_json / encrypted / sanitized）执行单账号、批量或全量导出。
func (r *Runtime) ExportData(in ExportDataInput) (ExportDataResult, error) {
	mode := strings.ToLower(strings.TrimSpace(in.Mode))
	if mode == "" {
		mode = "sanitized"
	}
	if mode == "cockpit_zip" {
		return ExportDataResult{}, errors.New("已移除明文 ZIP 导出，请使用 cockpit-tools 兼容 JSON (cockpit_json)、Mote 最优结构 (mote_json) 或主密码加密导出 (encrypted)")
	}
	platFilter := strings.ToLower(strings.TrimSpace(in.Platform))
	if platFilter == "" {
		platFilter = "all"
	}
	idSet := makeIDSet(in.AccountIDs)
	stripPersonal := in.StripPersonalMeta || len(in.AccountIDs) == 1
	stamp := time.Now().Format("2006-01-02_15-04-05")

	if mode == "sanitized" {
		snap := r.Snapshot()
		payload, cnt := filterSanitizedExport(snap, platFilter, idSet, stripPersonal)
		if cnt == 0 {
			return ExportDataResult{}, errors.New("当前筛选范围内没有可导出的账号")
		}
		encoded, err := json.MarshalIndent(payload, "", "  ")
		if err != nil {
			return ExportDataResult{}, err
		}
		fileName := fmt.Sprintf("mote_aihub_sanitized_%s.json", stamp)
		if strings.TrimSpace(in.SavePath) != "" {
			if err = persistence.AtomicWriteFile(in.SavePath, append(encoded, '\n'), 0o600); err != nil {
				return ExportDataResult{}, err
			}
		}
		return ExportDataResult{
			Mode:         mode,
			SavedPath:    strings.TrimSpace(in.SavePath),
			Content:      string(encoded),
			FileName:     fileName,
			SizeBytes:    len(encoded),
			AccountCount: cnt,
		}, nil
	}

	switch mode {
	case "cockpit_json":
		codexItems, agItems, wbItems, groups := r.collectCockpitExportData(platFilter, idSet)
		traeItems, qoderItems, kiroItems, cursorItems := r.collectNewPlatformCockpitItems(platFilter, idSet)
		if stripPersonal {
			stripCockpitPersonalMeta(codexItems, false)
			stripCockpitPersonalMeta(agItems, false)
			stripCockpitPersonalMeta(wbItems, true)
			stripCockpitPersonalMeta(traeItems, false)
			stripCockpitPersonalMeta(qoderItems, false)
			stripCockpitPersonalMeta(kiroItems, false)
			stripCockpitPersonalMeta(cursorItems, false)
			groups = nil
		}
		totalCnt := len(codexItems) + len(agItems) + len(wbItems) + len(traeItems) + len(qoderItems) + len(kiroItems) + len(cursorItems)
		if totalCnt == 0 {
			return ExportDataResult{}, errors.New("当前筛选范围内没有可导出的账号")
		}
		var payload any
		switch platFilter {
		case PlatformCodex:
			payload = codexItems
		case PlatformAntigravity:
			payload = agItems
		case PlatformWorkBuddy:
			payload = wbItems
		case PlatformTrae:
			payload = traeItems
		case PlatformQoder:
			payload = qoderItems
		case PlatformKiro:
			payload = kiroItems
		case PlatformCursor:
			payload = cursorItems
		default:
			payload = r.buildCockpitDataTransferBundleAll(codexItems, agItems, wbItems, traeItems, qoderItems, kiroItems, cursorItems, groups)
		}
		encoded, err := json.MarshalIndent(payload, "", "  ")
		if err != nil {
			return ExportDataResult{}, err
		}
		fileName := fmt.Sprintf("cockpit_%s_%s.json", platFilter, stamp)
		if strings.TrimSpace(in.SavePath) != "" {
			if err = persistence.AtomicWriteFile(in.SavePath, append(encoded, '\n'), 0o600); err != nil {
				return ExportDataResult{}, err
			}
		}
		return ExportDataResult{
			Mode:         mode,
			SavedPath:    strings.TrimSpace(in.SavePath),
			Content:      string(encoded),
			FileName:     fileName,
			SizeBytes:    len(encoded),
			AccountCount: totalCnt,
		}, nil

	case "mote_json":
		bundle, totalCnt := r.buildMotePortableBundle(platFilter, idSet, stripPersonal)
		if totalCnt == 0 {
			return ExportDataResult{}, errors.New("当前筛选范围内没有可导出的账号")
		}
		encoded, err := json.MarshalIndent(bundle, "", "  ")
		if err != nil {
			return ExportDataResult{}, err
		}
		fileName := fmt.Sprintf("mote_aihub_%s_%s.json", platFilter, stamp)
		if strings.TrimSpace(in.SavePath) != "" {
			if err = persistence.AtomicWriteFile(in.SavePath, append(encoded, '\n'), 0o600); err != nil {
				return ExportDataResult{}, err
			}
		}
		return ExportDataResult{
			Mode:         mode,
			SavedPath:    strings.TrimSpace(in.SavePath),
			Content:      string(encoded),
			FileName:     fileName,
			SizeBytes:    len(encoded),
			AccountCount: totalCnt,
		}, nil

	case "encrypted":
		if strings.TrimSpace(in.Passphrase) == "" {
			return ExportDataResult{}, errors.New("口令加密导出必须设置主密码")
		}
		bundle, totalCnt := r.buildMotePortableBundle(platFilter, idSet, stripPersonal)
		if totalCnt == 0 {
			return ExportDataResult{}, errors.New("当前筛选范围内没有可导出的账号")
		}
		plain, err := json.Marshal(bundle)
		if err != nil {
			return ExportDataResult{}, err
		}
		compressed, err := persistence.GzipCompress(plain)
		if err != nil {
			return ExportDataResult{}, err
		}
		salt, nonce, ct, iters, err := persistence.EncryptWithPassphrase(in.Passphrase, compressed)
		if err != nil {
			return ExportDataResult{}, err
		}
		env := encryptedAIHubEnvelope{
			Format:      moteEncExportFmt,
			KDF:         "PBKDF2-SHA256",
			Cipher:      "AES-256-GCM",
			Compression: "gzip",
			Iterations:  iters,
			Salt:        salt,
			Nonce:       nonce,
			Ciphertext:  ct,
			ExportedAt:  time.Now().UTC().Format(time.RFC3339),
		}
		encoded, err := json.Marshal(env)
		if err != nil {
			return ExportDataResult{}, err
		}
		fileName := fmt.Sprintf("mote_aihub_encrypted_%s.json", stamp)
		if strings.TrimSpace(in.SavePath) != "" {
			if err = persistence.AtomicWriteFile(in.SavePath, append(encoded, '\n'), 0o600); err != nil {
				return ExportDataResult{}, err
			}
		}
		return ExportDataResult{
			Mode:         mode,
			SavedPath:    strings.TrimSpace(in.SavePath),
			Content:      string(encoded),
			FileName:     fileName,
			SizeBytes:    len(encoded),
			AccountCount: totalCnt,
		}, nil

	default:
		return ExportDataResult{}, fmt.Errorf("不支持的导出模式: %s", mode)
	}
}

func stripCockpitPersonalMeta(items []any, zeroTimestamps bool) {
	for _, el := range items {
		m, ok := el.(map[string]any)
		if !ok {
			continue
		}
		delete(m, "tags")
		delete(m, "notes")
		delete(m, "account_note")
		delete(m, "last_switched_at")
		if zeroTimestamps {
			if _, ok := m["created_at"]; ok {
				m["created_at"] = int64(0)
			}
			if _, ok := m["last_used"]; ok {
				m["last_used"] = int64(0)
			}
		} else {
			delete(m, "created_at")
			delete(m, "last_used")
		}
	}
}

func filterSanitizedExport(snap HubSnapshot, plat string, idSet map[string]struct{}, stripPersonal bool) (any, int) {
	match := func(id string) bool {
		if len(idSet) == 0 {
			return true
		}
		_, ok := idSet[id]
		return ok
	}
	var codex []CodexAccountRecord
	if plat == "all" || plat == PlatformCodex {
		for _, a := range snap.CodexAccounts {
			if match(a.ID) {
				if stripPersonal {
					a.GroupID = ""
					a.Tags = nil
					a.Notes = ""
					a.Priority = 0
					a.LastSwitchedAt = 0
				}
				codex = append(codex, a)
			}
		}
	}
	var ag []AntigravityAccountRecord
	if plat == "all" || plat == PlatformAntigravity {
		for _, a := range snap.AntigravityAccounts {
			if match(a.ID) {
				if stripPersonal {
					a.GroupID = ""
					a.Tags = nil
					a.Notes = ""
					a.Priority = 0
					a.LastSwitchedAt = 0
				}
				ag = append(ag, a)
			}
		}
	}
	var wb []WorkBuddyAccountRecord
	if plat == "all" || plat == PlatformWorkBuddy {
		for _, a := range snap.WorkBuddyAccounts {
			if match(a.ID) {
				if stripPersonal {
					a.GroupID = ""
					a.Tags = nil
					a.Notes = ""
					a.Priority = 0
					a.LastSwitchedAt = 0
				}
				wb = append(wb, a)
			}
		}
	}
	trae, qoder, kiro, cursor := filterSanitizedNewPlatforms(snap, plat, idSet, stripPersonal)
	total := len(codex) + len(ag) + len(wb) + len(trae) + len(qoder) + len(kiro) + len(cursor)
	switch plat {
	case PlatformCodex:
		return codex, total
	case PlatformAntigravity:
		return ag, total
	case PlatformWorkBuddy:
		return wb, total
	case PlatformTrae:
		return trae, total
	case PlatformQoder:
		return qoder, total
	case PlatformKiro:
		return kiro, total
	case PlatformCursor:
		return cursor, total
	default:
		out := map[string]any{
			"version":             4,
			"sanitized":           true,
			"exportedAt":          time.Now().UTC().Format(time.RFC3339),
			"codexAccounts":       codex,
			"antigravityAccounts": ag,
			"workBuddyAccounts":   wb,
			"traeAccounts":        trae,
			"qoderAccounts":       qoder,
			"kiroAccounts":        kiro,
			"cursorAccounts":      cursor,
		}
		if !stripPersonal {
			out["groups"] = snap.Groups
		}
		return out, total
	}
}

func (r *Runtime) collectCockpitExportData(platFilter string, idSet map[string]struct{}) (codexItems, agItems, wbItems []any, groups []AccountGroup) {
	match := func(id string) bool {
		if len(idSet) == 0 {
			return true
		}
		_, ok := idSet[id]
		return ok
	}
	r.mu.RLock()
	codexSrc := append([]storedCodexAccount(nil), r.state.CodexAccounts...)
	agSrc := append([]storedAntigravityAccount(nil), r.state.AntigravityAccounts...)
	wbSrc := append([]storedWorkBuddyAccount(nil), r.state.WorkBuddyAccounts...)
	groups = append([]AccountGroup(nil), r.state.Groups...)
	r.mu.RUnlock()

	if platFilter == "all" || platFilter == PlatformCodex {
		for _, a := range codexSrc {
			if match(a.ID) {
				codexItems = append(codexItems, r.toCodexCockpitExportItem(a))
			}
		}
	}
	if platFilter == "all" || platFilter == PlatformAntigravity {
		for _, a := range agSrc {
			if match(a.ID) {
				agItems = append(agItems, r.toAntigravityCockpitExportItem(a))
			}
		}
	}
	if platFilter == "all" || platFilter == PlatformWorkBuddy {
		for _, a := range wbSrc {
			if match(a.ID) {
				wbItems = append(wbItems, r.toWorkBuddyCockpitExportItem(a))
			}
		}
	}
	return codexItems, agItems, wbItems, groups
}

func (r *Runtime) toCodexCockpitExportItem(a storedCodexAccount) map[string]any {
	item := map[string]any{
		"id":           a.ID,
		"email":        a.Email,
		"auth_mode":    nonEmptyOr(a.AuthMode, "oauth"),
		"plan_type":    a.PlanType,
		"created_at":   a.CreatedAt / 1000,
		"last_used":    a.LastUsedAt / 1000,
	}
	if a.AccountName != "" {
		item["account_name"] = a.AccountName
	}
	if a.AccountStructure != "" {
		item["account_structure"] = a.AccountStructure
	}
	if a.APIProviderMode != "" {
		item["api_provider_mode"] = a.APIProviderMode
	}
	if a.SubscriptionActiveUntil != "" {
		item["subscription_active_until"] = a.SubscriptionActiveUntil
	}
	if a.AccountID != "" {
		item["account_id"] = a.AccountID
	}
	if a.OrganizationID != "" {
		item["organization_id"] = a.OrganizationID
	}
	if a.UserID != "" {
		item["user_id"] = a.UserID
	}
	if a.Notes != "" {
		item["account_note"] = a.Notes
	}
	if len(a.Tags) > 0 {
		item["tags"] = a.Tags
	}
	if a.LastSwitchedAt > 0 {
		item["last_switched_at"] = a.LastSwitchedAt / 1000
	}
	if a.LastRefreshedAt > 0 {
		item["usage_updated_at"] = a.LastRefreshedAt / 1000
	}
	if a.TokenGeneration > 0 {
		item["token_generation"] = a.TokenGeneration
	}
	if a.TokenUpdatedAt > 0 {
		item["token_updated_at"] = a.TokenUpdatedAt
	}
	if a.AuthMode == "apikey" {
		item["openai_api_key"] = r.openSecret(a.APIKeySealed)
		if a.APIBaseURL != "" {
			item["api_base_url"] = a.APIBaseURL
		}
		if a.APIModel != "" {
			item["model"] = a.APIModel
		}
	} else {
		item["tokens"] = map[string]any{
			"id_token":      r.openSecret(a.IDTokenSealed),
			"access_token":  r.openSecret(a.AccessTokenSealed),
			"refresh_token": r.openSecret(a.RefreshTokenSealed),
		}
	}
	if a.Quota != nil {
		item["quota"] = map[string]any{
			"hourly_percentage":       a.Quota.HourlyPercentage,
			"hourly_reset_time":       a.Quota.HourlyResetAt / 1000,
			"hourly_window_minutes":   a.Quota.HourlyWindowMinutes,
			"hourly_window_present":   a.Quota.HourlyPresent,
			"weekly_percentage":       a.Quota.WeeklyPercentage,
			"weekly_reset_time":       a.Quota.WeeklyResetAt / 1000,
			"weekly_window_minutes":   a.Quota.WeeklyWindowMinutes,
			"weekly_window_present":   a.Quota.WeeklyPresent,
			"reset_credits_available": a.Quota.ResetCreditsAvailable,
		}
	}
	return item
}

func (r *Runtime) toAntigravityCockpitExportItem(a storedAntigravityAccount) map[string]any {
	item := map[string]any{
		"email": a.Email,
	}
	rt := strings.TrimSpace(r.openSecret(a.RefreshTokenSealed))
	at := strings.TrimSpace(r.openSecret(a.AccessTokenSealed))
	if rt != "" && !a.PendingOAuth {
		item["refresh_token"] = rt
	}
	if at != "" && !a.PendingOAuth {
		tokObj := map[string]any{
			"access_token": at,
		}
		if rt != "" {
			tokObj["refresh_token"] = rt
		}
		if a.TokenExpirySec > 0 {
			tokObj["expiry_timestamp"] = a.TokenExpirySec
		}
		if a.ProjectID != "" {
			tokObj["project_id"] = a.ProjectID
		}
		if a.IsGCPTos {
			tokObj["is_gcp_tos"] = true
		}
		item["token"] = tokObj
	}
	if a.PendingOAuth {
		item["pending_oauth"] = true
	}
	if len(a.Tags) > 0 {
		item["tags"] = a.Tags
	}
	if a.Notes != "" {
		item["notes"] = a.Notes
	}
	if a.ProjectID != "" {
		item["project_id"] = a.ProjectID
	}
	if a.IsGCPTos {
		item["is_gcp_tos"] = true
	}
	return item
}

func (r *Runtime) toWorkBuddyCockpitExportItem(a storedWorkBuddyAccount) map[string]any {
	item := map[string]any{
		"id":           a.ID,
		"email":        a.Email,
		"access_token": r.openSecret(a.AccessTokenSealed),
		"token_type":   nonEmptyOr(a.TokenType, "Bearer"),
		"created_at":   a.CreatedAt / 1000,
		"last_used":    a.LastUsedAt / 1000,
	}
	if a.UID != "" {
		item["uid"] = a.UID
	}
	if a.Nickname != "" {
		item["nickname"] = a.Nickname
	}
	if a.EnterpriseID != "" {
		item["enterprise_id"] = a.EnterpriseID
	}
	if a.EnterpriseName != "" {
		item["enterprise_name"] = a.EnterpriseName
	}
	if rt := r.openSecret(a.RefreshTokenSealed); rt != "" {
		item["refresh_token"] = rt
	}
	if a.ExpiresAt > 0 {
		item["expires_at"] = a.ExpiresAt
	}
	if a.Domain != "" {
		item["domain"] = a.Domain
	}
	if a.PaymentType != "" {
		item["payment_type"] = a.PaymentType
	}
	if a.PlanType != "" {
		item["plan_type"] = a.PlanType
	}
	if len(a.Tags) > 0 {
		item["tags"] = a.Tags
	}
	if a.Notes != "" {
		item["notes"] = a.Notes
	}
	if a.LastSwitchedAt > 0 {
		item["last_switched_at"] = a.LastSwitchedAt / 1000
	}
	if a.LastRefreshedAt > 0 {
		item["usage_updated_at"] = a.LastRefreshedAt / 1000
	}
	if a.Checkin != nil {
		item["checkin_streak"] = a.Checkin.StreakDays
		if a.Checkin.LastCheckinAt > 0 {
			item["last_checkin_time"] = a.Checkin.LastCheckinAt / 1000
		}
		if a.Checkin.TodayCredit > 0 {
			item["checkin_rewards"] = map[string]any{"credit": a.Checkin.TodayCredit}
		}
	}
	if raw := r.openSecret(a.AuthRawSealed); raw != "" {
		var obj any
		if json.Unmarshal([]byte(raw), &obj) == nil {
			item["auth_raw"] = obj
		}
	}
	if raw := r.openSecret(a.ProfileRawSealed); raw != "" {
		var obj any
		if json.Unmarshal([]byte(raw), &obj) == nil {
			item["profile_raw"] = obj
		}
	}
	if raw := r.openSecret(a.QuotaRawSealed); raw != "" {
		var obj any
		if json.Unmarshal([]byte(raw), &obj) == nil {
			item["quota_raw"] = obj
		}
	}
	return item
}
