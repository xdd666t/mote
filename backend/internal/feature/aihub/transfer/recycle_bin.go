package transfer

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"mote/backend/internal/core/persistence"
	"mote/backend/internal/feature/aihub/model"
)

// ListRecycled 返回全部或指定平台的回收站账号摘要（按删除时间倒序）。
func (s *Service) ListRecycled(platformID string) []model.RecycledAccountView {
	filter := strings.ToLower(strings.TrimSpace(platformID))
	s.repo.RLock()
	out := make([]model.RecycledAccountView, 0, len(s.repo.StateLocked().RecycledAccounts))
	for _, rec := range s.repo.StateLocked().RecycledAccounts {
		if filter != "" && filter != "all" && rec.Platform != filter {
			continue
		}
		out = append(out, rec.ToView())
	}
	s.repo.RUnlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].DeletedAt != out[j].DeletedAt {
			return out[i].DeletedAt > out[j].DeletedAt
		}
		return out[i].RecycleID < out[j].RecycleID
	})
	return out
}

// RestoreRecycled 从加密回收站原子恢复一个账号，若存在同身份活跃号则拒绝覆盖并保留回收站副本。
func (s *Service) RestoreRecycled(ctx context.Context, recycleID string) (model.HubSnapshot, error) {
	rid := strings.TrimSpace(recycleID)
	s.repo.Lock()
	idx := -1
	for i := range s.repo.StateLocked().RecycledAccounts {
		if s.repo.StateLocked().RecycledAccounts[i].RecycleID == rid {
			idx = i
			break
		}
	}
	if idx < 0 {
		s.repo.Unlock()
		return s.host.Snapshot(), fmt.Errorf("回收站中未找到该账号快照: %s", rid)
	}
	entry := s.repo.StateLocked().RecycledAccounts[idx]
	switch entry.Platform {
	case model.PlatformCodex:
		if entry.Codex == nil {
			s.repo.Unlock()
			return s.host.Snapshot(), fmt.Errorf("回收站 Codex 快照损坏")
		}
		for _, cur := range s.repo.StateLocked().CodexAccounts {
			if cur.ID == entry.Codex.ID || (cur.AuthMode == "oauth" && entry.Codex.AuthMode == "oauth" && strings.EqualFold(cur.Email, entry.Codex.Email) && cur.AccountID == entry.Codex.AccountID) {
				s.repo.Unlock()
				return s.host.Snapshot(), fmt.Errorf("该 Codex 账号已存在于活跃列表中，回收站副本已保留")
			}
		}
		rec := *entry.Codex
		rec.Priority = len(s.repo.StateLocked().CodexAccounts)
		s.repo.StateLocked().CodexAccounts = append(s.repo.StateLocked().CodexAccounts, rec)
	case model.PlatformAntigravity:
		if entry.Antigravity == nil {
			s.repo.Unlock()
			return s.host.Snapshot(), fmt.Errorf("回收站 Antigravity 快照损坏")
		}
		for _, cur := range s.repo.StateLocked().AntigravityAccounts {
			if cur.ID == entry.Antigravity.ID || strings.EqualFold(cur.Email, entry.Antigravity.Email) {
				s.repo.Unlock()
				return s.host.Snapshot(), fmt.Errorf("该 Antigravity 账号已存在于活跃列表中，回收站副本已保留")
			}
		}
		rec := *entry.Antigravity
		rec.Priority = len(s.repo.StateLocked().AntigravityAccounts)
		s.repo.StateLocked().AntigravityAccounts = append(s.repo.StateLocked().AntigravityAccounts, rec)
	case model.PlatformWorkBuddy:
		if entry.WorkBuddy == nil {
			s.repo.Unlock()
			return s.host.Snapshot(), fmt.Errorf("回收站 WorkBuddy 快照损坏")
		}
		for _, cur := range s.repo.StateLocked().WorkBuddyAccounts {
			if cur.ID == entry.WorkBuddy.ID || (entry.WorkBuddy.UID != "" && strings.EqualFold(cur.UID, entry.WorkBuddy.UID)) {
				s.repo.Unlock()
				return s.host.Snapshot(), fmt.Errorf("该 WorkBuddy 账号已存在于活跃列表中，回收站副本已保留")
			}
		}
		rec := *entry.WorkBuddy
		rec.Priority = len(s.repo.StateLocked().WorkBuddyAccounts)
		s.repo.StateLocked().WorkBuddyAccounts = append(s.repo.StateLocked().WorkBuddyAccounts, rec)
	case model.PlatformTrae:
		if entry.Trae == nil {
			s.repo.Unlock()
			return s.host.Snapshot(), fmt.Errorf("回收站 Trae 快照损坏")
		}
		for _, cur := range s.repo.StateLocked().TraeAccounts {
			if cur.ID == entry.Trae.ID || (entry.Trae.UserID != "" && strings.EqualFold(cur.UserID, entry.Trae.UserID) && model.NormalizeTraeVariant(cur.Variant) == model.NormalizeTraeVariant(entry.Trae.Variant)) {
				s.repo.Unlock()
				return s.host.Snapshot(), fmt.Errorf("该 Trae 账号已存在于活跃列表中，回收站副本已保留")
			}
		}
		rec := *entry.Trae
		rec.Priority = len(s.repo.StateLocked().TraeAccounts)
		s.repo.StateLocked().TraeAccounts = append(s.repo.StateLocked().TraeAccounts, rec)
	case model.PlatformQoder:
		if entry.Qoder == nil {
			s.repo.Unlock()
			return s.host.Snapshot(), fmt.Errorf("回收站 Qoder 快照损坏")
		}
		for _, cur := range s.repo.StateLocked().QoderAccounts {
			if cur.ID == entry.Qoder.ID || (entry.Qoder.UserID != "" && strings.EqualFold(cur.UserID, entry.Qoder.UserID) && model.NormalizeQoderChannel(cur.Channel) == model.NormalizeQoderChannel(entry.Qoder.Channel)) {
				s.repo.Unlock()
				return s.host.Snapshot(), fmt.Errorf("该 Qoder 账号已存在于活跃列表中，回收站副本已保留")
			}
		}
		rec := *entry.Qoder
		rec.Priority = len(s.repo.StateLocked().QoderAccounts)
		s.repo.StateLocked().QoderAccounts = append(s.repo.StateLocked().QoderAccounts, rec)
	case model.PlatformKiro:
		if entry.Kiro == nil {
			s.repo.Unlock()
			return s.host.Snapshot(), fmt.Errorf("回收站 Kiro 快照损坏")
		}
		for _, cur := range s.repo.StateLocked().KiroAccounts {
			if cur.ID == entry.Kiro.ID || (entry.Kiro.UserID != "" && strings.EqualFold(cur.UserID, entry.Kiro.UserID)) {
				s.repo.Unlock()
				return s.host.Snapshot(), fmt.Errorf("该 Kiro 账号已存在于活跃列表中，回收站副本已保留")
			}
		}
		rec := *entry.Kiro
		rec.Priority = len(s.repo.StateLocked().KiroAccounts)
		s.repo.StateLocked().KiroAccounts = append(s.repo.StateLocked().KiroAccounts, rec)
	case model.PlatformCursor:
		if entry.Cursor == nil {
			s.repo.Unlock()
			return s.host.Snapshot(), fmt.Errorf("回收站 Cursor 快照损坏")
		}
		for _, cur := range s.repo.StateLocked().CursorAccounts {
			if cur.ID == entry.Cursor.ID || (entry.Cursor.AuthID != "" && strings.EqualFold(cur.AuthID, entry.Cursor.AuthID)) {
				s.repo.Unlock()
				return s.host.Snapshot(), fmt.Errorf("该 Cursor 账号已存在于活跃列表中，回收站副本已保留")
			}
		}
		rec := *entry.Cursor
		rec.Priority = len(s.repo.StateLocked().CursorAccounts)
		s.repo.StateLocked().CursorAccounts = append(s.repo.StateLocked().CursorAccounts, rec)
	default:
		s.repo.Unlock()
		return s.host.Snapshot(), fmt.Errorf("不支持的回收站平台: %s", entry.Platform)
	}

	s.repo.StateLocked().RecycledAccounts = append(s.repo.StateLocked().RecycledAccounts[:idx], s.repo.StateLocked().RecycledAccounts[idx+1:]...)
	err := s.repo.SaveLocked(ctx)
	s.repo.Unlock()
	if err != nil {
		return s.host.Snapshot(), err
	}
	s.host.InvalidateReconcileCache()
	snap := s.host.Snapshot()
	s.host.BroadcastSnapshotWith(snap)
	return snap, nil
}

// ExportRecycled 导出选中的回收站条目：提供主密码时输出 PBKDF2+AES-256-GCM 密文，否则仅输出零凭据脱敏清单，绝不输出明文密钥。
func (s *Service) ExportRecycled(recycleIDs []string, passphrase string) (string, bool, error) {
	idSet := makeIDSet(recycleIDs)
	s.repo.RLock()
	var (
		codexPub  []model.CodexAccountRecord
		agPub     []model.AntigravityAccountRecord
		wbPub     []model.WorkBuddyAccountRecord
		traePub   []model.TraeAccountRecord
		qoderPub  []model.QoderAccountRecord
		kiroPub   []model.KiroAccountRecord
		cursorPub []model.CursorAccountRecord
		codexRaw  []any
		agRaw     []any
		wbRaw     []any
		traeRaw   []any
		qoderRaw  []any
		kiroRaw   []any
		cursorRaw []any
	)
	wantEncrypted := strings.TrimSpace(passphrase) != ""
	for _, rec := range s.repo.StateLocked().RecycledAccounts {
		if len(idSet) > 0 {
			if _, ok := idSet[rec.RecycleID]; !ok {
				continue
			}
		}
		switch rec.Platform {
		case model.PlatformCodex:
			if rec.Codex != nil {
				if wantEncrypted {
					codexRaw = append(codexRaw, s.toCodexCockpitExportItem(*rec.Codex))
				} else {
					codexPub = append(codexPub, rec.Codex.ToPublic())
				}
			}
		case model.PlatformAntigravity:
			if rec.Antigravity != nil {
				if wantEncrypted {
					agRaw = append(agRaw, s.toAntigravityCockpitExportItem(*rec.Antigravity))
				} else {
					agPub = append(agPub, rec.Antigravity.ToPublic())
				}
			}
		case model.PlatformWorkBuddy:
			if rec.WorkBuddy != nil {
				if wantEncrypted {
					wbRaw = append(wbRaw, s.toWorkBuddyCockpitExportItem(*rec.WorkBuddy))
				} else {
					wbPub = append(wbPub, rec.WorkBuddy.ToPublic())
				}
			}
		case model.PlatformTrae:
			if rec.Trae != nil {
				if wantEncrypted {
					traeRaw = append(traeRaw, s.toTraeCockpitExportItem(*rec.Trae))
				} else {
					traePub = append(traePub, rec.Trae.ToPublic())
				}
			}
		case model.PlatformQoder:
			if rec.Qoder != nil {
				if wantEncrypted {
					qoderRaw = append(qoderRaw, s.toQoderCockpitExportItem(*rec.Qoder))
				} else {
					qoderPub = append(qoderPub, rec.Qoder.ToPublic())
				}
			}
		case model.PlatformKiro:
			if rec.Kiro != nil {
				if wantEncrypted {
					kiroRaw = append(kiroRaw, s.toKiroCockpitExportItem(*rec.Kiro))
				} else {
					kiroPub = append(kiroPub, rec.Kiro.ToPublic())
				}
			}
		case model.PlatformCursor:
			if rec.Cursor != nil {
				if wantEncrypted {
					cursorRaw = append(cursorRaw, s.toCursorCockpitExportItem(*rec.Cursor))
				} else {
					cursorPub = append(cursorPub, rec.Cursor.ToPublic())
				}
			}
		}
	}
	s.repo.RUnlock()

	if wantEncrypted {
		bundle := s.buildCockpitAccountTransferBundleAll(codexRaw, agRaw, wbRaw, traeRaw, qoderRaw, kiroRaw, cursorRaw)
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
func (s *Service) PurgeRecycled(ctx context.Context, recycleIDs []string) (model.HubSnapshot, error) {
	idSet := makeIDSet(recycleIDs)
	if len(idSet) == 0 {
		return s.host.Snapshot(), nil
	}
	s.repo.Lock()
	next := make([]model.StoredRecycledAccount, 0, len(s.repo.StateLocked().RecycledAccounts))
	for _, rec := range s.repo.StateLocked().RecycledAccounts {
		if _, drop := idSet[rec.RecycleID]; !drop {
			next = append(next, rec)
		}
	}
	s.repo.StateLocked().RecycledAccounts = next
	err := s.repo.SaveLocked(ctx)
	s.repo.Unlock()
	if err != nil {
		return s.host.Snapshot(), err
	}
	snap := s.host.Snapshot()
	s.host.BroadcastSnapshotWith(snap)
	return snap, nil
}

// EmptyRecycleBin 清空全部或指定平台的回收站。
func (s *Service) EmptyRecycleBin(ctx context.Context, platformID string) (model.HubSnapshot, error) {
	filter := strings.ToLower(strings.TrimSpace(platformID))
	s.repo.Lock()
	if filter == "" || filter == "all" {
		s.repo.StateLocked().RecycledAccounts = make([]model.StoredRecycledAccount, 0)
	} else {
		next := make([]model.StoredRecycledAccount, 0, len(s.repo.StateLocked().RecycledAccounts))
		for _, rec := range s.repo.StateLocked().RecycledAccounts {
			if rec.Platform != filter {
				next = append(next, rec)
			}
		}
		s.repo.StateLocked().RecycledAccounts = next
	}
	err := s.repo.SaveLocked(ctx)
	s.repo.Unlock()
	if err != nil {
		return s.host.Snapshot(), err
	}
	snap := s.host.Snapshot()
	s.host.BroadcastSnapshotWith(snap)
	return snap, nil
}
