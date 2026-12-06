package transfer

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"

	"mote/backend/internal/core/persistence"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/store"
)

func isZipMagic(data []byte) bool {
	return len(data) >= 4 && data[0] == 'P' && data[1] == 'K' && (data[2] == 3 || data[2] == 5 || data[2] == 7)
}

func parseCockpitZipIntoBundle(data []byte, vault *persistence.SecretVault, bundle *pendingImportBundle) error {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return fmt.Errorf("ZIP 压缩包无效或已损坏: %w", err)
	}
	if len(zr.File) > maxZipEntries {
		return fmt.Errorf("ZIP 文件条目数量超出安全上限 (%d > %d)", len(zr.File), maxZipEntries)
	}
	var totalRead int64
	entries := make(map[string][]byte, len(zr.File))
	for _, f := range zr.File {
		name := filepath.ToSlash(filepath.Clean(f.Name))
		if strings.HasPrefix(name, "/") || strings.HasPrefix(name, "..") || strings.Contains(name, "../") {
			return fmt.Errorf("拦截到不安全的 ZIP 路径穿越条目: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			continue
		}
		if f.UncompressedSize64 > maxZipEntryBytes {
			return fmt.Errorf("ZIP 条目 %s 超过 32 MB 单文件上限", name)
		}
		rc, openErr := f.Open()
		if openErr != nil {
			return fmt.Errorf("解压 ZIP 条目 %s 失败: %w", name, openErr)
		}
		raw, readErr := io.ReadAll(io.LimitReader(rc, maxZipEntryBytes+1))
		_ = rc.Close()
		if readErr != nil {
			return fmt.Errorf("读取 ZIP 条目 %s 失败: %w", name, readErr)
		}
		if int64(len(raw)) > maxZipEntryBytes {
			return fmt.Errorf("ZIP 条目 %s 解压后超出 32 MB 上限", name)
		}
		totalRead += int64(len(raw))
		if totalRead > maxZipTotalBytes {
			return errors.New("ZIP 总解压体积超出 64 MB 安全上限")
		}
		entries[strings.ToLower(name)] = raw
	}

	bundle.DetectedFormat = "cockpit-tools.auto-backup-archive"
	if backupRaw, ok := entries["backup.json"]; ok {
		if _, parseErr := parseJSONOrTextIntoBundle(string(backupRaw), "", "", vault, bundle); parseErr == nil {
			bundle.DetectedFormat = "cockpit-tools.auto-backup-archive"
			return nil
		}
	}
	platformFiles := map[string]string{
		"accounts/codex.json":           model.PlatformCodex,
		"accounts/antigravity.json":     model.PlatformAntigravity,
		"accounts/antigravity_ide.json": model.PlatformAntigravity,
		"accounts/workbuddy.json":       model.PlatformWorkBuddy,
		"accounts/trae.json":            model.TraeVariantGlobal,
		"accounts/trae_cn.json":         model.TraeVariantCN,
		"accounts/trae_solo.json":       model.TraeVariantSolo,
		"accounts/trae_solo_cn.json":    model.TraeVariantSoloCN,
		"accounts/qoder.json":           model.QoderChannelGlobal,
		"accounts/qoder_cn.json":        model.QoderChannelCN,
		"accounts/kiro.json":            model.PlatformKiro,
		"accounts/cursor.json":          model.PlatformCursor,
	}
	for path, raw := range entries {
		if !strings.HasPrefix(path, "accounts/") || !strings.HasSuffix(path, ".json") {
			continue
		}
		if plat, ok := platformFiles[path]; ok {
			_, _ = parseJSONOrTextIntoBundle(string(raw), plat, "", vault, bundle)
		} else {
			var arr []any
			if json.Unmarshal(raw, &arr) == nil && len(arr) > 0 {
				other := strings.TrimSuffix(strings.TrimPrefix(path, "accounts/"), ".json")
				bundle.SkippedPlatforms = append(bundle.SkippedPlatforms, model.ImportSkippedPlatform{Platform: other, Count: len(arr)})
			}
		}
	}
	return nil
}

func parseJSONOrTextIntoBundle(text, platformHint, passphrase string, vault *persistence.SecretVault, bundle *pendingImportBundle) (bool, error) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return false, nil
	}
	if strings.HasPrefix(trimmed, "{") {
		var root map[string]any
		if err := json.Unmarshal([]byte(trimmed), &root); err != nil {
			return false, fmt.Errorf("JSON 对象格式无效: %w", err)
		}
		if firstString(root, "format") == moteVaultBackupFmt {
			if vault == nil {
				return false, errors.New("缺少本机密钥库，无法解密本机加密备份")
			}
			var env vaultAIHubEnvelope
			if err := json.Unmarshal([]byte(trimmed), &env); err != nil || strings.TrimSpace(env.Ciphertext) == "" {
				return false, errors.New("本机加密备份结构无效")
			}
			plain, err := vault.Open(env.Ciphertext)
			if err != nil {
				return false, errors.New("本机加密备份解密失败（可能来自其他设备或密钥已变更）")
			}
			_, err = parseJSONOrTextIntoBundle(plain, platformHint, "", vault, bundle)
			bundle.DetectedFormat = moteVaultBackupFmt
			return false, err
		}
		if firstString(root, "format") == moteEncExportFmt {
			if strings.TrimSpace(passphrase) == "" {
				return true, nil
			}
			var env encryptedAIHubEnvelope
			if err := json.Unmarshal([]byte(trimmed), &env); err != nil {
				return false, errors.New("加密备份信封结构无效")
			}
			plain, err := persistence.DecryptWithPassphrase(passphrase, env.Salt, env.Nonce, env.Ciphertext, env.Iterations)
			if err != nil {
				return false, errors.New("主密码错误或加密数据已损坏")
			}
			if env.Compression == "gzip" {
				plain, err = persistence.GzipDecompress(plain, maxZipTotalBytes)
				if err != nil {
					return false, fmt.Errorf("解压加密备份失败: %w", err)
				}
			}
			_, err = parseJSONOrTextIntoBundle(string(plain), platformHint, "", vault, bundle)
			bundle.DetectedFormat = moteEncExportFmt
			return false, err
		}
		schema := firstString(root, "schema")
		if schema == motePortableSchemaV1 {
			parseMotePortableBundleIntoPending(root, bundle)
			return false, nil
		}
		if schema == "cockpit-tools.data-transfer" {
			bundle.DetectedFormat = schema
			bundle.ExportedAt = firstString(root, "exported_at")
			if accs, ok := root["accounts"].(map[string]any); ok {
				parseCockpitPlatformsMap(accs["platforms"], bundle)
			}
			if cfg, ok := root["config"].(map[string]any); ok {
				parseCockpitConfigGroups(cfg, bundle)
			}
			return false, nil
		}
		if schema == "cockpit-tools.account-transfer" || root["platforms"] != nil {
			bundle.DetectedFormat = model.NonEmptyOr(schema, "cockpit-tools.account-transfer")
			bundle.ExportedAt = firstString(root, "exported_at")
			parseCockpitPlatformsMap(root["platforms"], bundle)
			return false, nil
		}
		if arr, ok := root["accounts"].([]any); ok && root["auth"] == nil && root["tokens"] == nil {
			for _, el := range arr {
				if m, ok := el.(map[string]any); ok {
					classifyAndAppendItem(m, platformHint, bundle)
				}
			}
			return false, nil
		}
		classifyAndAppendItem(root, platformHint, bundle)
		return false, nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var list []map[string]any
		if err := json.Unmarshal([]byte(trimmed), &list); err != nil {
			return false, fmt.Errorf("JSON 数组格式无效: %w", err)
		}
		for _, item := range list {
			classifyAndAppendItem(item, platformHint, bundle)
		}
		return false, nil
	}
	bundle.DetectedFormat = "raw_tokens"
	hint := strings.ToLower(strings.TrimSpace(platformHint))
	for _, line := range strings.Split(trimmed, "\n") {
		tok := strings.TrimSpace(line)
		if tok == "" {
			continue
		}
		switch {
		case hint == model.PlatformAntigravity || strings.HasPrefix(tok, "1//"):
			bundle.AntigravityItems = append(bundle.AntigravityItems, map[string]any{"refresh_token": tok})
		case hint == model.PlatformWorkBuddy:
			bundle.WorkBuddyItems = append(bundle.WorkBuddyItems, map[string]any{"access_token": tok})
		case hint == model.PlatformTrae || hint == model.TraeVariantCN || hint == model.TraeVariantSolo || hint == model.TraeVariantSoloCN:
			bundle.TraeItems = append(bundle.TraeItems, map[string]any{"access_token": tok, "_mote_variant": hint})
		case hint == model.PlatformQoder || hint == model.QoderChannelCN:
			bundle.QoderItems = append(bundle.QoderItems, map[string]any{"access_token": tok, "_mote_channel": hint})
		case hint == model.PlatformKiro:
			bundle.KiroItems = append(bundle.KiroItems, map[string]any{"refresh_token": tok})
		case hint == model.PlatformCursor || strings.Contains(tok, "WorkosCursorSessionToken=") || strings.Contains(tok, "::"):
			bundle.CursorItems = append(bundle.CursorItems, map[string]any{"access_token": tok})
		case hint == model.PlatformCodex || strings.HasPrefix(tok, "sk-"):
			if strings.HasPrefix(tok, "sk-") {
				bundle.CodexItems = append(bundle.CodexItems, map[string]any{"auth_mode": "apikey", "OPENAI_API_KEY": tok})
			} else if decodeJWTPayload(tok) != nil {
				bundle.CodexItems = append(bundle.CodexItems, map[string]any{"access_token": tok})
			} else {
				bundle.CodexItems = append(bundle.CodexItems, map[string]any{"refresh_token": tok})
			}
		default:
			if decodeJWTPayload(tok) != nil {
				bundle.CodexItems = append(bundle.CodexItems, map[string]any{"access_token": tok})
			} else {
				bundle.AntigravityItems = append(bundle.AntigravityItems, map[string]any{"refresh_token": tok})
			}
		}
	}
	return false, nil
}

func parseCockpitPlatformsMap(raw any, bundle *pendingImportBundle) {
	pm, ok := raw.(map[string]any)
	if !ok {
		return
	}
	keys := make([]string, 0, len(pm))
	for k := range pm {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		section, ok := pm[k].(map[string]any)
		if !ok {
			continue
		}
		arr, _ := section["exported_data"].([]any)
		if len(arr) == 0 {
			arr, _ = section["data"].([]any)
		}
		if len(arr) == 0 {
			continue
		}
		switch strings.ToLower(k) {
		case "codex":
			for _, el := range arr {
				if m, ok := el.(map[string]any); ok {
					bundle.CodexItems = append(bundle.CodexItems, m)
				}
			}
		case "antigravity", "antigravity_ide":
			for _, el := range arr {
				if m, ok := el.(map[string]any); ok {
					bundle.AntigravityItems = append(bundle.AntigravityItems, m)
				}
			}
		case "workbuddy":
			for _, el := range arr {
				if m, ok := el.(map[string]any); ok {
					bundle.WorkBuddyItems = append(bundle.WorkBuddyItems, m)
				}
			}
		case "trae", "trae_cn", "trae_solo", "trae_solo_cn":
			v := strings.ToLower(k)
			for _, el := range arr {
				if m, ok := el.(map[string]any); ok {
					m["_mote_variant"] = v
					bundle.TraeItems = append(bundle.TraeItems, m)
				}
			}
		case "qoder", "qoder_cn":
			ch := strings.ToLower(k)
			for _, el := range arr {
				if m, ok := el.(map[string]any); ok {
					m["_mote_channel"] = ch
					bundle.QoderItems = append(bundle.QoderItems, m)
				}
			}
		case "kiro":
			for _, el := range arr {
				if m, ok := el.(map[string]any); ok {
					bundle.KiroItems = append(bundle.KiroItems, m)
				}
			}
		case "cursor":
			for _, el := range arr {
				if m, ok := el.(map[string]any); ok {
					bundle.CursorItems = append(bundle.CursorItems, m)
				}
			}
		default:
			bundle.SkippedPlatforms = append(bundle.SkippedPlatforms, model.ImportSkippedPlatform{Platform: k, Count: len(arr)})
		}
	}
}

func parseCockpitConfigGroups(cfg map[string]any, bundle *pendingImportBundle) {
	extractGroupList := func(platformID string, raw any) {
		arr, ok := raw.([]any)
		if !ok {
			return
		}
		for _, el := range arr {
			gm, ok := el.(map[string]any)
			if !ok {
				continue
			}
			name := firstString(gm, "name")
			if name == "" {
				continue
			}
			var keys []string
			if refs, ok := gm["accountRefs"].([]any); ok {
				for _, rEl := range refs {
					rm, ok := rEl.(map[string]any)
					if !ok {
						continue
					}
					if k := model.NonEmptyOr(firstString(rm, "email"), model.NonEmptyOr(firstString(rm, "uid"), firstString(rm, "accountId"))); k != "" {
						keys = append(keys, strings.ToLower(k))
					}
				}
			}
			bundle.Groups = append(bundle.Groups, parsedImportGroup{
				Platform:   platformID,
				Name:       name,
				MemberKeys: keys,
			})
		}
	}
	extractGroupList(model.PlatformAntigravity, cfg["account_groups"])
	extractGroupList(model.PlatformCodex, cfg["codex_account_groups"])
	if pGroups, ok := cfg["platform_account_groups"].(map[string]any); ok {
		extractGroupList(model.PlatformWorkBuddy, pGroups["workbuddy"])
		extractGroupList(model.PlatformCodex, pGroups["codex"])
		extractGroupList(model.PlatformAntigravity, pGroups["antigravity"])
		extractGroupList(model.PlatformTrae, pGroups["trae"])
		extractGroupList(model.PlatformTrae, pGroups["trae_cn"])
		extractGroupList(model.PlatformTrae, pGroups["trae_solo"])
		extractGroupList(model.PlatformTrae, pGroups["trae_solo_cn"])
		extractGroupList(model.PlatformQoder, pGroups["qoder"])
		extractGroupList(model.PlatformQoder, pGroups["qoder_cn"])
		extractGroupList(model.PlatformKiro, pGroups["kiro"])
		extractGroupList(model.PlatformCursor, pGroups["cursor"])
	}
}

func classifyAndAppendItem(m map[string]any, platformHint string, bundle *pendingImportBundle) {
	hint := strings.ToLower(strings.TrimSpace(platformHint))
	switch hint {
	case model.PlatformCodex:
		bundle.CodexItems = append(bundle.CodexItems, m)
		return
	case model.PlatformAntigravity:
		bundle.AntigravityItems = append(bundle.AntigravityItems, m)
		return
	case model.PlatformWorkBuddy:
		bundle.WorkBuddyItems = append(bundle.WorkBuddyItems, m)
		return
	case model.PlatformTrae, model.TraeVariantCN, model.TraeVariantSolo, model.TraeVariantSoloCN:
		m["_mote_variant"] = hint
		bundle.TraeItems = append(bundle.TraeItems, m)
		return
	case model.PlatformQoder, model.QoderChannelCN:
		m["_mote_channel"] = hint
		bundle.QoderItems = append(bundle.QoderItems, m)
		return
	case model.PlatformKiro:
		bundle.KiroItems = append(bundle.KiroItems, m)
		return
	case model.PlatformCursor:
		bundle.CursorItems = append(bundle.CursorItems, m)
		return
	}
	if m["trae_auth_raw"] != nil || m["trae_usage_raw"] != nil || m["trae_entitlement_raw"] != nil || m["trae_server_raw"] != nil {
		bundle.TraeItems = append(bundle.TraeItems, m)
		return
	}
	if m["auth_user_info_raw"] != nil || m["auth_credit_usage_raw"] != nil || m["auth_user_plan_raw"] != nil {
		bundle.QoderItems = append(bundle.QoderItems, m)
		return
	}
	if m["kiro_auth_token_raw"] != nil || m["kiro_usage_raw"] != nil || m["idc_region"] != nil || m["client_id_hash"] != nil {
		bundle.KiroItems = append(bundle.KiroItems, m)
		return
	}
	if m["cursor_auth_raw"] != nil || m["cursor_usage_raw"] != nil || m["membership_type"] != nil || m["sand_usage"] != nil {
		bundle.CursorItems = append(bundle.CursorItems, m)
		return
	}
	if m["quota_raw"] != nil || m["profile_raw"] != nil || m["auth_raw"] != nil || m["dosage_notify_code"] != nil || m["checkin_streak"] != nil || m["allAccounts"] != nil {
		bundle.WorkBuddyItems = append(bundle.WorkBuddyItems, m)
		return
	}
	if m["tokens"] != nil || m["OPENAI_API_KEY"] != nil || m["auth_mode"] != nil || m["organization_id"] != nil || m["plan_type"] != nil {
		bundle.CodexItems = append(bundle.CodexItems, m)
		return
	}
	if extractRefreshTokenFromMap(m) != "" || parseJSONBool(m, "pending_oauth", "pendingOAuth", false) {
		bundle.AntigravityItems = append(bundle.AntigravityItems, m)
	}
}

func dedupeAntigravityImportItems(bundle *pendingImportBundle) {
	if len(bundle.AntigravityItems) <= 1 {
		return
	}
	seen := make(map[string]int, len(bundle.AntigravityItems))
	out := make([]map[string]any, 0, len(bundle.AntigravityItems))
	for _, item := range bundle.AntigravityItems {
		key := strings.ToLower(model.NonEmptyOr(firstString(item, "email"), extractRefreshTokenFromMap(item)))
		if key == "" {
			continue
		}
		if idx, dup := seen[key]; dup {
			mergedTags := store.NormalizeTags(append(extractStringSliceField(out[idx], "tags"), extractStringSliceField(item, "tags")...))
			if len(mergedTags) > 0 {
				anyTags := make([]any, len(mergedTags))
				for i, t := range mergedTags {
					anyTags[i] = t
				}
				out[idx]["tags"] = anyTags
			}
			continue
		}
		seen[key] = len(out)
		out = append(out, item)
	}
	bundle.AntigravityItems = out
}
