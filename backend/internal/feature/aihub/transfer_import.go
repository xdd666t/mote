package aihub

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	maxZipEntries     = 256
	maxZipEntryBytes  = 32 * 1024 * 1024
	maxZipTotalBytes  = 64 * 1024 * 1024
	maxPreviewCache   = 8
	previewTTL        = 15 * time.Minute
	moteEncExportFmt  = "mote-aihub-encrypted-v1"
)

type parsedImportGroup struct {
	Platform    string
	Name        string
	MemberKeys  []string // lowercased email / uid / accountId
}

type pendingImportBundle struct {
	ID               string
	CreatedAt        time.Time
	DetectedFormat   string
	SourceLabel      string
	ExportedAt       string
	CodexItems       []map[string]any
	AntigravityItems []map[string]any
	WorkBuddyItems   []map[string]any
	TraeItems        []map[string]any
	QoderItems       []map[string]any
	KiroItems        []map[string]any
	CursorItems      []map[string]any
	Groups           []parsedImportGroup
	SkippedPlatforms []ImportSkippedPlatform
	Warnings         []string
}

type encryptedAIHubEnvelope struct {
	Format      string `json:"format"`
	KDF         string `json:"kdf"`
	Cipher      string `json:"cipher"`
	Compression string `json:"compression,omitempty"`
	Iterations  int    `json:"iterations"`
	Salt        string `json:"salt"`
	Nonce       string `json:"nonce"`
	Ciphertext  string `json:"ciphertext"`
	ExportedAt  string `json:"exportedAt"`
}

// PreviewImport 解析一个或多个本地文件（.zip / .json）或原始粘贴文本，返回预览统计而不写库。
func (r *Runtime) PreviewImport(filePaths []string, rawText, platformHint, passphrase string) (ImportPreviewResult, error) {
	bundle := &pendingImportBundle{
		ID:        "imp_" + randomHex(8),
		CreatedAt: time.Now(),
	}
	var labelParts []string
	for _, rawPath := range filePaths {
		clean := filepath.Clean(strings.TrimSpace(rawPath))
		if clean == "" {
			continue
		}
		info, err := os.Stat(clean)
		if err != nil || info.IsDir() {
			return ImportPreviewResult{}, fmt.Errorf("无法读取导入文件: %s", clean)
		}
		if info.Size() > maxZipTotalBytes {
			return ImportPreviewResult{}, fmt.Errorf("导入文件超过安全上限 (64 MB): %s", filepath.Base(clean))
		}
		data, err := os.ReadFile(clean)
		if err != nil {
			return ImportPreviewResult{}, fmt.Errorf("读取文件失败 (%s): %w", filepath.Base(clean), err)
		}
		labelParts = append(labelParts, filepath.Base(clean))
		if strings.HasSuffix(strings.ToLower(clean), ".zip") || isZipMagic(data) {
			if err := parseCockpitZipIntoBundle(data, r.vault, bundle); err != nil {
				return ImportPreviewResult{}, err
			}
			continue
		}
		needsPass, err := parseJSONOrTextIntoBundle(string(data), platformHint, passphrase, r.vault, bundle)
		if needsPass {
			return ImportPreviewResult{
				DetectedFormat:  moteEncExportFmt,
				SourceLabel:     filepath.Base(clean),
				Encrypted:       true,
				NeedsPassphrase: true,
			}, nil
		}
		if err != nil {
			return ImportPreviewResult{}, fmt.Errorf("解析文件 %s 失败: %w", filepath.Base(clean), err)
		}
	}

	if trimmed := strings.TrimSpace(rawText); trimmed != "" {
		labelParts = append(labelParts, "粘贴文本")
		needsPass, err := parseJSONOrTextIntoBundle(trimmed, platformHint, passphrase, r.vault, bundle)
		if needsPass {
			return ImportPreviewResult{
				DetectedFormat:  moteEncExportFmt,
				SourceLabel:     "加密备份内容",
				Encrypted:       true,
				NeedsPassphrase: true,
			}, nil
		}
		if err != nil {
			return ImportPreviewResult{}, err
		}
	}

	dedupeAntigravityImportItems(bundle)
	total := len(bundle.CodexItems) + len(bundle.AntigravityItems) + len(bundle.WorkBuddyItems) +
		len(bundle.TraeItems) + len(bundle.QoderItems) + len(bundle.KiroItems) + len(bundle.CursorItems)
	if total == 0 {
		return ImportPreviewResult{}, errors.New("未识别到有效的 AIHub 平台账号数据")
	}
	bundle.SourceLabel = strings.Join(labelParts, ", ")
	if bundle.DetectedFormat == "" {
		bundle.DetectedFormat = "auto"
	}

	res := r.buildImportPreviewResult(bundle)
	r.storePendingPreview(bundle)
	return res, nil
}

// PreviewImportBytes 支持前端拖拽二进制文件（如 .zip / .json）直接内存解析预览。
func (r *Runtime) PreviewImportBytes(fileName string, data []byte, platformHint, passphrase string) (ImportPreviewResult, error) {
	if len(data) == 0 {
		return ImportPreviewResult{}, errors.New("上传的导入文件内容为空")
	}
	if int64(len(data)) > maxZipTotalBytes {
		return ImportPreviewResult{}, errors.New("导入文件超过安全上限 (64 MB)")
	}
	bundle := &pendingImportBundle{
		ID:        "imp_" + randomHex(8),
		CreatedAt: time.Now(),
	}
	cleanName := nonEmptyOr(filepath.Base(strings.TrimSpace(fileName)), "upload")
	if strings.HasSuffix(strings.ToLower(cleanName), ".zip") || isZipMagic(data) {
		if err := parseCockpitZipIntoBundle(data, r.vault, bundle); err != nil {
			return ImportPreviewResult{}, err
		}
	} else {
		needsPass, err := parseJSONOrTextIntoBundle(string(data), platformHint, passphrase, r.vault, bundle)
		if needsPass {
			return ImportPreviewResult{
				DetectedFormat:  moteEncExportFmt,
				SourceLabel:     cleanName,
				Encrypted:       true,
				NeedsPassphrase: true,
			}, nil
		}
		if err != nil {
			return ImportPreviewResult{}, err
		}
	}
	dedupeAntigravityImportItems(bundle)
	if len(bundle.CodexItems)+len(bundle.AntigravityItems)+len(bundle.WorkBuddyItems)+
		len(bundle.TraeItems)+len(bundle.QoderItems)+len(bundle.KiroItems)+len(bundle.CursorItems) == 0 {
		return ImportPreviewResult{}, errors.New("未识别到有效的 AIHub 平台账号数据")
	}
	bundle.SourceLabel = cleanName
	if bundle.DetectedFormat == "" {
		bundle.DetectedFormat = "auto"
	}
	res := r.buildImportPreviewResult(bundle)
	r.storePendingPreview(bundle)
	return res, nil
}

// CommitImport 将已预览的账号与分组毫秒级无损入库，并按需启动后台有界并发配额刷新（实时推送进度）。
func (r *Runtime) CommitImport(ctx context.Context, in ImportCommitInput) (ImportCommitResult, error) {
	bundle, ok := r.takePendingPreview(in.PreviewID)
	if !ok {
		return ImportCommitResult{}, errors.New("导入预览已失效或不存在，请重新选择文件预览")
	}
	allow := map[string]bool{
		PlatformCodex:       true,
		PlatformAntigravity: true,
		PlatformWorkBuddy:   true,
		PlatformTrae:        true,
		PlatformQoder:       true,
		PlatformKiro:        true,
		PlatformCursor:      true,
	}
	if len(in.Platforms) > 0 {
		allow = map[string]bool{}
		for _, p := range in.Platforms {
			allow[strings.ToLower(strings.TrimSpace(p))] = true
		}
	}

	// 1. 先导入分组并建立 memberKey -> groupID 映射
	importedGroups := 0
	groupByMember := map[string]string{} // "platform:key" -> groupID
	if in.ImportGroups && len(bundle.Groups) > 0 {
		for _, g := range bundle.Groups {
			if !allow[g.Platform] || strings.TrimSpace(g.Name) == "" {
				continue
			}
			gid := r.ensureGroupByName(ctx, g.Platform, g.Name)
			if gid != "" {
				importedGroups++
				for _, mk := range g.MemberKeys {
					groupByMember[g.Platform+":"+strings.ToLower(strings.TrimSpace(mk))] = gid
				}
			}
		}
	}

	byPlat := map[string]int{
		PlatformCodex:       0,
		PlatformAntigravity: 0,
		PlatformWorkBuddy:   0,
		PlatformTrae:        0,
		PlatformQoder:       0,
		PlatformKiro:        0,
		PlatformCursor:      0,
	}
	var newCount, updCount int
	var refreshTargets []refreshTarget
	var warnings []string

	if allow[PlatformCodex] {
		for _, item := range bundle.CodexItems {
			key := strings.ToLower(nonEmptyOr(firstString(item, "email"), firstString(item, "account_id", "accountId")))
			gid := groupByMember[PlatformCodex+":"+key]
			id, isNew, err := r.importCodexEntryLocal(ctx, item, gid)
			if err != nil {
				warnings = append(warnings, "Codex 跳过条目: "+err.Error())
				continue
			}
			byPlat[PlatformCodex]++
			if isNew {
				newCount++
			} else {
				updCount++
			}
			refreshTargets = append(refreshTargets, refreshTarget{platform: PlatformCodex, id: id, label: nonEmptyOr(firstString(item, "email"), id)})
		}
	}
	if allow[PlatformAntigravity] {
		for _, item := range bundle.AntigravityItems {
			key := strings.ToLower(firstString(item, "email"))
			gid := groupByMember[PlatformAntigravity+":"+key]
			id, isNew, err := r.importAntigravityEntryLocal(ctx, item, gid)
			if err != nil {
				warnings = append(warnings, "Antigravity 跳过条目: "+err.Error())
				continue
			}
			byPlat[PlatformAntigravity]++
			if isNew {
				newCount++
			} else {
				updCount++
			}
			refreshTargets = append(refreshTargets, refreshTarget{platform: PlatformAntigravity, id: id, label: nonEmptyOr(firstString(item, "email"), id)})
		}
	}
	if allow[PlatformWorkBuddy] {
		for _, item := range bundle.WorkBuddyItems {
			uidKey := strings.ToLower(firstString(item, "uid"))
			emailKey := strings.ToLower(firstString(item, "email"))
			gid := groupByMember[PlatformWorkBuddy+":"+uidKey]
			if gid == "" {
				gid = groupByMember[PlatformWorkBuddy+":"+emailKey]
			}
			id, isNew, err := r.importWorkBuddyEntryLocal(ctx, item, gid)
			if err != nil {
				warnings = append(warnings, "WorkBuddy 跳过条目: "+err.Error())
				continue
			}
			byPlat[PlatformWorkBuddy]++
			if isNew {
				newCount++
			} else {
				updCount++
			}
			refreshTargets = append(refreshTargets, refreshTarget{platform: PlatformWorkBuddy, id: id, label: nonEmptyOr(firstString(item, "nickname", "email"), id)})
		}
	}
	if allow[PlatformTrae] {
		for _, item := range bundle.TraeItems {
			id, isNew, err := r.importTraeEntryLocal(ctx, item, firstString(item, "_mote_variant"))
			if err != nil {
				warnings = append(warnings, "Trae 跳过条目: "+err.Error())
				continue
			}
			byPlat[PlatformTrae]++
			if isNew {
				newCount++
			} else {
				updCount++
			}
			refreshTargets = append(refreshTargets, refreshTarget{platform: PlatformTrae, id: id, label: nonEmptyOr(firstString(item, "nickname", "email"), id)})
		}
	}
	if allow[PlatformQoder] {
		for _, item := range bundle.QoderItems {
			id, isNew, err := r.importQoderEntryLocal(ctx, item, firstString(item, "_mote_channel"))
			if err != nil {
				warnings = append(warnings, "Qoder 跳过条目: "+err.Error())
				continue
			}
			byPlat[PlatformQoder]++
			if isNew {
				newCount++
			} else {
				updCount++
			}
			refreshTargets = append(refreshTargets, refreshTarget{platform: PlatformQoder, id: id, label: nonEmptyOr(firstString(item, "display_name", "email"), id)})
		}
	}
	if allow[PlatformKiro] {
		for _, item := range bundle.KiroItems {
			id, isNew, err := r.importKiroEntryLocal(ctx, item)
			if err != nil {
				warnings = append(warnings, "Kiro 跳过条目: "+err.Error())
				continue
			}
			byPlat[PlatformKiro]++
			if isNew {
				newCount++
			} else {
				updCount++
			}
			refreshTargets = append(refreshTargets, refreshTarget{platform: PlatformKiro, id: id, label: nonEmptyOr(firstString(item, "email"), id)})
		}
	}
	if allow[PlatformCursor] {
		for _, item := range bundle.CursorItems {
			id, isNew, err := r.importCursorEntryLocal(ctx, item)
			if err != nil {
				warnings = append(warnings, "Cursor 跳过条目: "+err.Error())
				continue
			}
			byPlat[PlatformCursor]++
			if isNew {
				newCount++
			} else {
				updCount++
			}
			refreshTargets = append(refreshTargets, refreshTarget{platform: PlatformCursor, id: id, label: nonEmptyOr(firstString(item, "email", "name"), id)})
		}
	}

	r.invalidateReconcileCache()
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)

	var taskID string
	if in.RefreshAfter && len(refreshTargets) > 0 {
		taskID = r.launchAsyncRefreshTargets("import_refresh", refreshTargets, false)
	}
	return ImportCommitResult{
		Snapshot:       snap,
		ImportedCount:  newCount,
		UpdatedCount:   updCount,
		ImportedGroups: importedGroups,
		ByPlatform:     byPlat,
		RefreshTaskID:  taskID,
		Warnings:       warnings,
	}, nil
}

func (r *Runtime) ensureGroupByName(ctx context.Context, platformID, name string) string {
	clean := strings.TrimSpace(name)
	r.mu.Lock()
	for _, g := range r.state.Groups {
		if g.Platform == platformID && strings.EqualFold(g.Name, clean) {
			r.mu.Unlock()
			return g.ID
		}
	}
	order := 0
	for _, g := range r.state.Groups {
		if g.Platform == platformID {
			order++
		}
	}
	g := AccountGroup{
		ID:        "grp_" + randomHex(6),
		Platform:  platformID,
		Name:      clean,
		Order:     order,
		CreatedAt: time.Now().UnixMilli(),
	}
	r.state.Groups = append(r.state.Groups, g)
	_ = r.saveStateLocked(ctx)
	r.mu.Unlock()
	return g.ID
}

func (r *Runtime) buildImportPreviewResult(b *pendingImportBundle) ImportPreviewResult {
	r.mu.RLock()
	codexExist := map[string]bool{}
	for _, a := range r.state.CodexAccounts {
		codexExist[strings.ToLower(a.Email)+"|"+a.AccountID] = true
		codexExist[strings.ToLower(a.Email)] = true
	}
	agExist := map[string]bool{}
	for _, a := range r.state.AntigravityAccounts {
		agExist[strings.ToLower(a.Email)] = true
	}
	wbExist := map[string]bool{}
	for _, a := range r.state.WorkBuddyAccounts {
		if a.UID != "" {
			wbExist[strings.ToLower(a.UID)] = true
		}
		if strings.Contains(a.Email, "@") {
			wbExist[strings.ToLower(a.Email)] = true
		}
	}
	r.mu.RUnlock()

	groupCount := map[string]int{}
	for _, g := range b.Groups {
		groupCount[g.Platform]++
	}
	var plats []ImportPlatformPreview
	if len(b.CodexItems) > 0 {
		upd := 0
		for _, m := range b.CodexItems {
			em := strings.ToLower(firstString(m, "email"))
			aid := firstString(m, "account_id", "accountId")
			if codexExist[em+"|"+aid] || (em != "" && codexExist[em]) {
				upd++
			}
		}
		plats = append(plats, ImportPlatformPreview{
			Platform: PlatformCodex, Total: len(b.CodexItems), NewCount: len(b.CodexItems) - upd, UpdateCount: upd, GroupCount: groupCount[PlatformCodex],
		})
	}
	if len(b.AntigravityItems) > 0 {
		upd := 0
		for _, m := range b.AntigravityItems {
			if em := strings.ToLower(firstString(m, "email")); em != "" && agExist[em] {
				upd++
			}
		}
		plats = append(plats, ImportPlatformPreview{
			Platform: PlatformAntigravity, Total: len(b.AntigravityItems), NewCount: len(b.AntigravityItems) - upd, UpdateCount: upd, GroupCount: groupCount[PlatformAntigravity],
		})
	}
	if len(b.WorkBuddyItems) > 0 {
		upd := 0
		for _, m := range b.WorkBuddyItems {
			uid := strings.ToLower(firstString(m, "uid"))
			em := strings.ToLower(firstString(m, "email"))
			if (uid != "" && wbExist[uid]) || (em != "" && wbExist[em]) {
				upd++
			}
		}
		plats = append(plats, ImportPlatformPreview{
			Platform: PlatformWorkBuddy, Total: len(b.WorkBuddyItems), NewCount: len(b.WorkBuddyItems) - upd, UpdateCount: upd, GroupCount: groupCount[PlatformWorkBuddy],
		})
	}
	if len(b.TraeItems) > 0 {
		plats = append(plats, ImportPlatformPreview{Platform: PlatformTrae, Total: len(b.TraeItems), NewCount: len(b.TraeItems), GroupCount: groupCount[PlatformTrae]})
	}
	if len(b.QoderItems) > 0 {
		plats = append(plats, ImportPlatformPreview{Platform: PlatformQoder, Total: len(b.QoderItems), NewCount: len(b.QoderItems), GroupCount: groupCount[PlatformQoder]})
	}
	if len(b.KiroItems) > 0 {
		plats = append(plats, ImportPlatformPreview{Platform: PlatformKiro, Total: len(b.KiroItems), NewCount: len(b.KiroItems), GroupCount: groupCount[PlatformKiro]})
	}
	if len(b.CursorItems) > 0 {
		plats = append(plats, ImportPlatformPreview{Platform: PlatformCursor, Total: len(b.CursorItems), NewCount: len(b.CursorItems), GroupCount: groupCount[PlatformCursor]})
	}
	return ImportPreviewResult{
		PreviewID:        b.ID,
		DetectedFormat:   b.DetectedFormat,
		SourceLabel:      b.SourceLabel,
		Encrypted:        b.DetectedFormat == moteEncExportFmt || b.DetectedFormat == moteVaultBackupFmt,
		ExportedAt:       b.ExportedAt,
		Platforms:        plats,
		SkippedPlatforms: b.SkippedPlatforms,
		Warnings:         b.Warnings,
		TotalAccounts:    len(b.CodexItems) + len(b.AntigravityItems) + len(b.WorkBuddyItems) + len(b.TraeItems) + len(b.QoderItems) + len(b.KiroItems) + len(b.CursorItems),
		TotalGroups:      len(b.Groups),
	}
}

func (r *Runtime) storePendingPreview(b *pendingImportBundle) {
	r.previewMu.Lock()
	defer r.previewMu.Unlock()
	now := time.Now()
	for id, prev := range r.importPreviews {
		if now.Sub(prev.CreatedAt) > previewTTL {
			delete(r.importPreviews, id)
		}
	}
	for len(r.importPreviews) >= maxPreviewCache {
		var oldestID string
		var oldestTime time.Time
		for id, prev := range r.importPreviews {
			if oldestID == "" || prev.CreatedAt.Before(oldestTime) {
				oldestID = id
				oldestTime = prev.CreatedAt
			}
		}
		if oldestID == "" {
			break
		}
		delete(r.importPreviews, oldestID)
	}
	r.importPreviews[b.ID] = b
}

func (r *Runtime) takePendingPreview(id string) (*pendingImportBundle, bool) {
	r.previewMu.Lock()
	defer r.previewMu.Unlock()
	b, ok := r.importPreviews[strings.TrimSpace(id)]
	if ok {
		delete(r.importPreviews, strings.TrimSpace(id))
	}
	return b, ok
}
