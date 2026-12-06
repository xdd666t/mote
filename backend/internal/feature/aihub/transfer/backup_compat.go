package transfer

import (
	"context"
	"encoding/json"
	"strings"

	"mote/backend/internal/feature/aihub/model"
)

// ExportBackupAccounts 返回供 Mote 整机加密备份打包的全平台凭据集合（外层受主密码 AES-256-GCM 保护）。
func (s *Service) ExportBackupAccounts() []any {
	var (
		codex  []model.StoredCodexAccount
		ag     []model.StoredAntigravityAccount
		wb     []model.StoredWorkBuddyAccount
		trae   []model.StoredTraeAccount
		qoder  []model.StoredQoderAccount
		kiro   []model.StoredKiroAccount
		cursor []model.StoredCursorAccount
	)
	s.repo.Read(func(st *model.PersistedHubStateV4) {
		codex = append([]model.StoredCodexAccount(nil), st.CodexAccounts...)
		ag = append([]model.StoredAntigravityAccount(nil), st.AntigravityAccounts...)
		wb = append([]model.StoredWorkBuddyAccount(nil), st.WorkBuddyAccounts...)
		trae = append([]model.StoredTraeAccount(nil), st.TraeAccounts...)
		qoder = append([]model.StoredQoderAccount(nil), st.QoderAccounts...)
		kiro = append([]model.StoredKiroAccount(nil), st.KiroAccounts...)
		cursor = append([]model.StoredCursorAccount(nil), st.CursorAccounts...)
	})

	out := make([]any, 0, len(codex)+len(ag)+len(wb)+len(trae)+len(qoder)+len(kiro)+len(cursor))
	for _, a := range codex {
		out = append(out, map[string]any{"platform": model.PlatformCodex, "record": s.toCodexCockpitExportItem(a)})
	}
	for _, a := range ag {
		out = append(out, map[string]any{"platform": model.PlatformAntigravity, "record": s.toAntigravityCockpitExportItem(a)})
	}
	for _, a := range wb {
		out = append(out, map[string]any{"platform": model.PlatformWorkBuddy, "record": s.toWorkBuddyCockpitExportItem(a)})
	}
	for _, a := range trae {
		out = append(out, map[string]any{"platform": model.PlatformTrae, "record": s.toTraeCockpitExportItem(a)})
	}
	for _, a := range qoder {
		out = append(out, map[string]any{"platform": model.PlatformQoder, "record": s.toQoderCockpitExportItem(a)})
	}
	for _, a := range kiro {
		out = append(out, map[string]any{"platform": model.PlatformKiro, "record": s.toKiroCockpitExportItem(a)})
	}
	for _, a := range cursor {
		out = append(out, map[string]any{"platform": model.PlatformCursor, "record": s.toCursorCockpitExportItem(a)})
	}
	return out
}

// ImportBackupData 兼容 Mote 整机备份恢复，完整解封并合并全平台凭据与元数据。
func (s *Service) ImportBackupData(ctx context.Context, accountsRaw, _ json.RawMessage) (int, int, error) {
	if len(accountsRaw) == 0 {
		return 0, 0, nil
	}
	var items []struct {
		Platform string          `json:"platform"`
		Record   json.RawMessage `json:"record"`
	}
	if err := json.Unmarshal(accountsRaw, &items); err != nil {
		return 0, 0, nil
	}
	added := 0
	for _, it := range items {
		var m map[string]any
		if json.Unmarshal(it.Record, &m) != nil {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(it.Platform)) {
		case model.PlatformCodex:
			if _, _, err := s.importCodexEntryLocal(ctx, m, ""); err == nil {
				added++
			}
		case model.PlatformAntigravity:
			if _, _, err := s.importAntigravityEntryLocal(ctx, m, ""); err == nil {
				added++
			}
		case model.PlatformWorkBuddy:
			if _, _, err := s.importWorkBuddyEntryLocal(ctx, m, ""); err == nil {
				added++
			}
		case model.PlatformTrae, model.TraeVariantCN, model.TraeVariantSolo, model.TraeVariantSoloCN:
			if _, _, err := s.importTraeEntryLocal(ctx, m, strings.ToLower(strings.TrimSpace(it.Platform))); err == nil {
				added++
			}
		case model.PlatformQoder, model.QoderChannelCN:
			if _, _, err := s.importQoderEntryLocal(ctx, m, strings.ToLower(strings.TrimSpace(it.Platform))); err == nil {
				added++
			}
		case model.PlatformKiro:
			if _, _, err := s.importKiroEntryLocal(ctx, m); err == nil {
				added++
			}
		case model.PlatformCursor:
			if _, _, err := s.importCursorEntryLocal(ctx, m); err == nil {
				added++
			}
		}
	}
	if added > 0 {
		s.host.BroadcastLatestSnapshot()
	}
	return added, 0, nil
}
