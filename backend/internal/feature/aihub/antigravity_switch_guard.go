package aihub

import (
	"encoding/base64"
	"errors"
	"strings"
)

const (
	agRequiredAICodeScope     = "https://www.googleapis.com/auth/aicode"
	agWinCredMaxPayloadBytes  = 2560
	agWinCredTooLargeErrCode  = "ANTIGRAVITY_WINDOWS_CREDENTIAL_TOO_LARGE"
	agAuthContextSentinelKey  = "authStateWithContextSentinelKey"
	agUserStatusSentinelKey   = "userStatusSentinelKey"
	agOAuthTokenSentinelKey   = "oauthTokenInfoSentinelKey"
)

// checkAntigravityOAuthScope 检查已记录的 OAuth Scope 是否包含 Antigravity 2.35+ 必需的 aicode 权限。
// 若未记录历史 scope（空字符串），不误报；一旦记录了 scope 却缺少 aicode，给出明确提示。
func checkAntigravityOAuthScope(scope string) (missingAICode bool, warning string) {
	trimmed := strings.TrimSpace(scope)
	if trimmed == "" {
		return false, ""
	}
	for _, token := range strings.Fields(trimmed) {
		if strings.EqualFold(token, agRequiredAICodeScope) {
			return false, ""
		}
	}
	return true, "当前 OAuth 授权缺少 aicode 权限，Antigravity 2.35+ 切号后可能被自动登出，请重新授权"
}

// sanitizeAntigravityProjectMetadata 清理无效或消费者占位 project_id 遗留的脏 is_gcp_tos 标记，防止误路由至 prod 触发 403。
func sanitizeAntigravityProjectMetadata(acc *storedAntigravityAccount) bool {
	if acc == nil {
		return false
	}
	changed := false
	lower := strings.ToLower(strings.TrimSpace(acc.Email))
	isConsumerGmail := strings.HasSuffix(lower, "@gmail.com") || strings.HasSuffix(lower, "@googlemail.com")
	if validAGProjectID(acc.ProjectID) == "" || isConsumerGmail {
		if acc.IsGCPTos {
			acc.IsGCPTos = false
			changed = true
		}
	}
	if strings.TrimSpace(acc.ProjectID) == "aicode-consumers" {
		acc.ProjectID = ""
		changed = true
	}
	return changed
}

// validateAntigravitySwitchPreconditions 切号前阻断明显不可用账号，避免先杀掉客户端再写入失效凭据。
func validateAntigravitySwitchPreconditions(acc storedAntigravityAccount, refreshToken string) error {
	if acc.PendingOAuth && strings.TrimSpace(refreshToken) == "" {
		return errors.New("该账号处于待授权状态，请先完成 OAuth 授权后再切换")
	}
	if strings.TrimSpace(refreshToken) == "" {
		return errors.New("该 Antigravity 账号缺少有效 refresh_token，请重新授权后再切换")
	}
	if strings.EqualFold(strings.TrimSpace(acc.ErrorReason), "INVALID_GRANT") {
		return errors.New("该账号授权已失效 (invalid_grant)，请重新 OAuth 授权后再切换")
	}
	return nil
}

// agExtractUserStatusEmail 从 state.vscdb 现有的 antigravityUnifiedStateSync.userStatus 主题中提取已缓存邮箱。
// 用于对齐 cockpit-tools/db.rs：同邮箱切号保留现有 userStatus（含模型/功能缓存），不同邮箱或解码失败才重写。
func agExtractUserStatusEmail(topicBytes []byte) string {
	offset := 0
	for offset < len(topicBytes) {
		tag, nextOff, err := pbReadVarint(topicBytes, offset)
		if err != nil {
			return ""
		}
		wireType := uint8(tag & 7)
		fieldNum := uint32(tag >> 3)
		if fieldNum == 1 && wireType == 2 {
			l, cStart, err := pbReadVarint(topicBytes, nextOff)
			if err != nil || cStart+int(l) > len(topicBytes) {
				return ""
			}
			entry := topicBytes[cStart : cStart+int(l)]
			if email := agExtractEmailFromUserStatusEntry(entry); email != "" {
				return email
			}
		}
		offset, err = pbSkipField(topicBytes, nextOff, wireType)
		if err != nil {
			return ""
		}
	}
	return ""
}

func agExtractEmailFromUserStatusEntry(entry []byte) string {
	key, ok := pbExtractStringField(entry, 1)
	if !ok || key != agUserStatusSentinelKey {
		return ""
	}
	rowStr, ok := pbExtractStringField(entry, 2)
	if !ok {
		return ""
	}
	payloadB64, ok := pbExtractStringField([]byte(rowStr), 1)
	if !ok {
		return ""
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(payloadB64))
	if err != nil {
		return ""
	}
	// userStatus 中邮箱位于字段 7（部分版本也在字段 3）
	for _, fieldNum := range []uint32{7, 3} {
		if candidate, found := pbExtractStringField(raw, fieldNum); found {
			trimmed := strings.TrimSpace(candidate)
			if strings.Contains(trimmed, "@") {
				return strings.ToLower(trimmed)
			}
		}
	}
	return ""
}

// agPrepareWinCredPayload 检查并校验写入 Windows Credential Manager 的载荷上限。
// 对齐 cockpit-tools/antigravity_credential.rs：不再静默删掉 id_token 造成 WinCred 与回退文件撕裂；超 2560B 时显式报错。
func agPrepareWinCredPayload(payloadBytes []byte) ([]byte, error) {
	if len(payloadBytes) > agWinCredMaxPayloadBytes {
		return nil, errors.New(agWinCredTooLargeErrCode + ": Antigravity 凭据超过 Windows 凭据管理器 2560B 上限，已中止写入以防双端不一致")
	}
	return payloadBytes, nil
}
