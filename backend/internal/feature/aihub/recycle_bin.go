package aihub

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"mote/backend/internal/core/persistence"
)

// ListRecycled 返回全部或指定平台的回收站账号摘要（按删除时间倒序）。
func (r *Runtime) ListRecycled(platformID string) []RecycledAccountView {
	filter := strings.ToLower(strings.TrimSpace(platformID))
	r.mu.RLock()
	out := make([]RecycledAccountView, 0, len(r.state.RecycledAccounts))
	for _, rec := range r.state.RecycledAccounts {
		if filter != "" && filter != "all" && rec.Platform != filter {
			continue
		}
		out = append(out, rec.toView())
	}
	r.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].DeletedAt != out[j].DeletedAt {
			return out[i].DeletedAt > out[j].DeletedAt
		}
		return out[i].RecycleID < out[j].RecycleID
	})
	return out
}

// RestoreRecycled 从加密回收站原子恢复一个账号，若存在同身份活跃号则拒绝覆盖并保留回收站副本。
func (r *Runtime) RestoreRecycled(ctx context.Context, recycleID string) (HubSnapshot, error) {
	rid := strings.TrimSpace(recycleID)
	r.mu.Lock()
	idx := -1
	for i := range r.state.RecycledAccounts {
		if r.state.RecycledAccounts[i].RecycleID == rid {
			idx = i
			break
		}
	}
	if idx < 0 {
		r.mu.Unlock()
		return r.Snapshot(), fmt.Errorf("回收站中未找到该账号快照: %s", rid)
	}
	entry := r.state.RecycledAccounts[idx]
	switch entry.Platform {
	case PlatformCodex:
		if entry.Codex == nil {
			r.mu.Unlock()
			return r.Snapshot(), fmt.Errorf("回收站 Codex 快照损坏")
		}
		for _, cur := range r.state.CodexAccounts {
			if cur.ID == entry.Codex.ID || (cur.AuthMode == "oauth" && entry.Codex.AuthMode == "oauth" && strings.EqualFold(cur.Email, entry.Codex.Email) && cur.AccountID == entry.Codex.AccountID) {
				r.mu.Unlock()
				return r.Snapshot(), fmt.Errorf("该 Codex 账号已存在于活跃列表中，回收站副本已保留")
			}
		}
		rec := *entry.Codex
		rec.Priority = len(r.state.CodexAccounts)
		r.state.CodexAccounts = append(r.state.CodexAccounts, rec)
	case PlatformAntigravity:
		if entry.Antigravity == nil {
			r.mu.Unlock()
			return r.Snapshot(), fmt.Errorf("回收站 Antigravity 快照损坏")
		}
		for _, cur := range r.state.AntigravityAccounts {
			if cur.ID == entry.Antigravity.ID || strings.EqualFold(cur.Email, entry.Antigravity.Email) {
				r.mu.Unlock()
				return r.Snapshot(), fmt.Errorf("该 Antigravity 账号已存在于活跃列表中，回收站副本已保留")
			}
		}
		rec := *entry.Antigravity
		rec.Priority = len(r.state.AntigravityAccounts)
		r.state.AntigravityAccounts = append(r.state.AntigravityAccounts, rec)
	case PlatformWorkBuddy:
		if entry.WorkBuddy == nil {
			r.mu.Unlock()
			return r.Snapshot(), fmt.Errorf("回收站 WorkBuddy 快照损坏")
		}
		for _, cur := range r.state.WorkBuddyAccounts {
			if cur.ID == entry.WorkBuddy.ID || (entry.WorkBuddy.UID != "" && strings.EqualFold(cur.UID, entry.WorkBuddy.UID)) {
				r.mu.Unlock()
				return r.Snapshot(), fmt.Errorf("该 WorkBuddy 账号已存在于活跃列表中，回收站副本已保留")
			}
		}
		rec := *entry.WorkBuddy
		rec.Priority = len(r.state.WorkBuddyAccounts)
		r.state.WorkBuddyAccounts = append(r.state.WorkBuddyAccounts, rec)
	case PlatformTrae:
		if entry.Trae == nil {
			r.mu.Unlock()
			return r.Snapshot(), fmt.Errorf("回收站 Trae 快照损坏")
		}
		for _, cur := range r.state.TraeAccounts {
			if cur.ID == entry.Trae.ID || (entry.Trae.UserID != "" && strings.EqualFold(cur.UserID, entry.Trae.UserID) && normalizeTraeVariant(cur.Variant) == normalizeTraeVariant(entry.Trae.Variant)) {
				r.mu.Unlock()
				return r.Snapshot(), fmt.Errorf("该 Trae 账号已存在于活跃列表中，回收站副本已保留")
			}
		}
		rec := *entry.Trae
		rec.Priority = len(r.state.TraeAccounts)
		r.state.TraeAccounts = append(r.state.TraeAccounts, rec)
	case PlatformQoder:
		if entry.Qoder == nil {
			r.mu.Unlock()
			return r.Snapshot(), fmt.Errorf("回收站 Qoder 快照损坏")
		}
		for _, cur := range r.state.QoderAccounts {
			if cur.ID == entry.Qoder.ID || (entry.Qoder.UserID != "" && strings.EqualFold(cur.UserID, entry.Qoder.UserID) && normalizeQoderChannel(cur.Channel) == normalizeQoderChannel(entry.Qoder.Channel)) {
				r.mu.Unlock()
				return r.Snapshot(), fmt.Errorf("该 Qoder 账号已存在于活跃列表中，回收站副本已保留")
			}
		}
		rec := *entry.Qoder
		rec.Priority = len(r.state.QoderAccounts)
		r.state.QoderAccounts = append(r.state.QoderAccounts, rec)
	case PlatformKiro:
		if entry.Kiro == nil {
			r.mu.Unlock()
			return r.Snapshot(), fmt.Errorf("回收站 Kiro 快照损坏")
		}
		for _, cur := range r.state.KiroAccounts {
			if cur.ID == entry.Kiro.ID || (entry.Kiro.UserID != "" && strings.EqualFold(cur.UserID, entry.Kiro.UserID)) {
				r.mu.Unlock()
				return r.Snapshot(), fmt.Errorf("该 Kiro 账号已存在于活跃列表中，回收站副本已保留")
			}
		}
		rec := *entry.Kiro
		rec.Priority = len(r.state.KiroAccounts)
		r.state.KiroAccounts = append(r.state.KiroAccounts, rec)
	case PlatformCursor:
		if entry.Cursor == nil {
			r.mu.Unlock()
			return r.Snapshot(), fmt.Errorf("回收站 Cursor 快照损坏")
		}
		for _, cur := range r.state.CursorAccounts {
			if cur.ID == entry.Cursor.ID || (entry.Cursor.AuthID != "" && strings.EqualFold(cur.AuthID, entry.Cursor.AuthID)) {
				r.mu.Unlock()
				return r.Snapshot(), fmt.Errorf("该 Cursor 账号已存在于活跃列表中，回收站副本已保留")
			}
		}
		rec := *entry.Cursor
		rec.Priority = len(r.state.CursorAccounts)
		r.state.CursorAccounts = append(r.state.CursorAccounts, rec)
	default:
		r.mu.Unlock()
		return r.Snapshot(), fmt.Errorf("不支持的回收站平台: %s", entry.Platform)
	}

	r.state.RecycledAccounts = append(r.state.RecycledAccounts[:idx], r.state.RecycledAccounts[idx+1:]...)
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), err
	}
	r.invalidateReconcileCache()
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, nil
}

// ExportRecycled 导出选中的回收站条目：提供主密码时输出 PBKDF2+AES-256-GCM 密文，否则仅输出零凭据脱敏清单，绝不输出明文密钥。
func (r *Runtime) ExportRecycled(recycleIDs []string, passphrase string) (string, bool, error) {
	idSet := makeIDSet(recycleIDs)
	r.mu.RLock()
	var (
		codexPub  []CodexAccountRecord
		agPub     []AntigravityAccountRecord
		wbPub     []WorkBuddyAccountRecord
		traePub   []TraeAccountRecord
		qoderPub  []QoderAccountRecord
		kiroPub   []KiroAccountRecord
		cursorPub []CursorAccountRecord
		codexRaw  []any
		agRaw     []any
		wbRaw     []any
		traeRaw   []any
		qoderRaw  []any
		kiroRaw   []any
		cursorRaw []any
	)
	wantEncrypted := strings.TrimSpace(passphrase) != ""
	for _, rec := range r.state.RecycledAccounts {
		if len(idSet) > 0 {
			if _, ok := idSet[rec.RecycleID]; !ok {
				continue
			}
		}
		switch rec.Platform {
		case PlatformCodex:
			if rec.Codex != nil {
				if wantEncrypted {
					codexRaw = append(codexRaw, r.toCodexCockpitExportItem(*rec.Codex))
				} else {
					codexPub = append(codexPub, rec.Codex.toPublic())
				}
			}
		case PlatformAntigravity:
			if rec.Antigravity != nil {
				if wantEncrypted {
					agRaw = append(agRaw, r.toAntigravityCockpitExportItem(*rec.Antigravity))
				} else {
					agPub = append(agPub, rec.Antigravity.toPublic())
				}
			}
		case PlatformWorkBuddy:
			if rec.WorkBuddy != nil {
				if wantEncrypted {
					wbRaw = append(wbRaw, r.toWorkBuddyCockpitExportItem(*rec.WorkBuddy))
				} else {
					wbPub = append(wbPub, rec.WorkBuddy.toPublic())
				}
			}
		case PlatformTrae:
			if rec.Trae != nil {
				if wantEncrypted {
					traeRaw = append(traeRaw, r.toTraeCockpitExportItem(*rec.Trae))
				} else {
					traePub = append(traePub, rec.Trae.toPublic())
				}
			}
		case PlatformQoder:
			if rec.Qoder != nil {
				if wantEncrypted {
					qoderRaw = append(qoderRaw, r.toQoderCockpitExportItem(*rec.Qoder))
				} else {
					qoderPub = append(qoderPub, rec.Qoder.toPublic())
				}
			}
		case PlatformKiro:
			if rec.Kiro != nil {
				if wantEncrypted {
					kiroRaw = append(kiroRaw, r.toKiroCockpitExportItem(*rec.Kiro))
				} else {
					kiroPub = append(kiroPub, rec.Kiro.toPublic())
				}
			}
		case PlatformCursor:
			if rec.Cursor != nil {
				if wantEncrypted {
					cursorRaw = append(cursorRaw, r.toCursorCockpitExportItem(*rec.Cursor))
				} else {
					cursorPub = append(cursorPub, rec.Cursor.toPublic())
				}
			}
		}
	}
	r.mu.RUnlock()

	if wantEncrypted {
		bundle := r.buildCockpitAccountTransferBundleAll(codexRaw, agRaw, wbRaw, traeRaw, qoderRaw, kiroRaw, cursorRaw)
		plain, err := json.Marshal(bundle)
		if err != nil {
			return "", false, err
		}
		salt, nonce, ct, iters, err := persistence.EncryptWithPassphrase(passphrase, plain)
		if err != nil {
			return "", false, err
		}
		env := encryptedAIHubEnvelope{
			Format:     moteEncExportFmt,
			KDF:        "PBKDF2-SHA256",
			Cipher:     "AES-256-GCM",
			Iterations: iters,
			Salt:       salt,
			Nonce:      nonce,
			Ciphertext: ct,
			ExportedAt: time.Now().UTC().Format(time.RFC3339),
		}
		encoded, err := json.MarshalIndent(env, "", "  ")
		if err != nil {
			return "", false, err
		}
		return string(encoded), true, nil
	}

	sanitized := map[string]any{
		"version":             4,
		"sanitized":           true,
		"source":              "recycle_bin",
		"exportedAt":          time.Now().UTC().Format(time.RFC3339),
		"codexAccounts":       codexPub,
		"antigravityAccounts": agPub,
		"workBuddyAccounts":   wbPub,
		"traeAccounts":        traePub,
		"qoderAccounts":       qoderPub,
		"kiroAccounts":        kiroPub,
		"cursorAccounts":      cursorPub,
	}
	encoded, err := json.MarshalIndent(sanitized, "", "  ")
	if err != nil {
		return "", false, err
	}
	return string(encoded), false, nil
}

// PurgeRecycled 永久销毁指定回收站快照。
func (r *Runtime) PurgeRecycled(ctx context.Context, recycleIDs []string) (HubSnapshot, error) {
	idSet := makeIDSet(recycleIDs)
	if len(idSet) == 0 {
		return r.Snapshot(), nil
	}
	r.mu.Lock()
	next := make([]storedRecycledAccount, 0, len(r.state.RecycledAccounts))
	for _, rec := range r.state.RecycledAccounts {
		if _, drop := idSet[rec.RecycleID]; !drop {
			next = append(next, rec)
		}
	}
	r.state.RecycledAccounts = next
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), err
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, nil
}

// EmptyRecycleBin 清空全部或指定平台的回收站。
func (r *Runtime) EmptyRecycleBin(ctx context.Context, platformID string) (HubSnapshot, error) {
	filter := strings.ToLower(strings.TrimSpace(platformID))
	r.mu.Lock()
	if filter == "" || filter == "all" {
		r.state.RecycledAccounts = make([]storedRecycledAccount, 0)
	} else {
		next := make([]storedRecycledAccount, 0, len(r.state.RecycledAccounts))
		for _, rec := range r.state.RecycledAccounts {
			if rec.Platform != filter {
				next = append(next, rec)
			}
		}
		r.state.RecycledAccounts = next
	}
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), err
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, nil
}
