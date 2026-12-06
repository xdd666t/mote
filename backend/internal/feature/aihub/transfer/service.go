package transfer

import (
	"context"
	"encoding/json"
	"strings"
	"sync"

	"mote/backend/internal/feature/aihub/hostenv"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/store"
)

const (
	MotePortableSchemaV1 = motePortableSchemaV1
	MoteVaultBackupFmt   = moteVaultBackupFmt
	MoteEncExportFmt     = moteEncExportFmt
)

// HostPort 隔离 aihub/transfer 对外部运行时与 7 平台账号 upsert/刷新的极简倒置接口。
type HostPort interface {
	Snapshot() model.HubSnapshot
	BroadcastLatestSnapshot()
	BroadcastSnapshotWith(snap model.HubSnapshot)
	InvalidateReconcileCache()
	LaunchAsyncRefreshTargets(kind string, targets []model.RefreshTarget, force bool) string
	UpsertCodexAPIKeyAccount(ctx context.Context, in model.CodexAPIKeyInput) (model.StoredCodexAccount, error)
	UpsertTraeAccount(ctx context.Context, in model.TraeUpsertInput) (model.StoredTraeAccount, error)
	UpsertQoderAccount(ctx context.Context, in model.QoderUpsertInput) (model.StoredQoderAccount, error)
	UpsertKiroAccount(ctx context.Context, in model.KiroUpsertInput) (model.StoredKiroAccount, error)
	UpsertCursorAccount(ctx context.Context, in model.CursorUpsertInput) (model.StoredCursorAccount, error)
	ExtractCodexIdentity(idToken, accessToken string) model.CodexIdentity
	BuildWorkBuddyQuotaFromRaw(quotaRaw, profileMap map[string]any, paymentType string, nowMs int64) *model.WorkBuddyQuota
	DetectTraeVariantFromMaps(hint string, maps ...map[string]any) string
	DetectQoderChannelFromMaps(hint string, info, plan map[string]any) string
	ValidateQoderChannelMarker(info, plan map[string]any, expectedChannel string) error
}

// Service 统一管理 AIHub 的导入预览/提交、多格式导出、回收站、自动定时备份以及 WebDAV 云同步快照差异与合并。
type Service struct {
	repo *store.Repository
	env  *hostenv.Env
	host HostPort

	previewMu      sync.Mutex
	importPreviews map[string]*pendingImportBundle

	bgCtx      context.Context
	bgWG       *sync.WaitGroup
	backupWake chan struct{}
}

func NewService(repo *store.Repository, env *hostenv.Env, host HostPort, bgCtx context.Context, bgWG *sync.WaitGroup) *Service {
	return &Service{
		repo:           repo,
		env:            env,
		host:           host,
		importPreviews: make(map[string]*pendingImportBundle),
		bgCtx:          bgCtx,
		bgWG:           bgWG,
		backupWake:     make(chan struct{}, 1),
	}
}

// WakeAutoBackup 通知后台自动备份协程立即重算周期。
func (s *Service) WakeAutoBackup() {
	if s == nil || s.backupWake == nil {
		return
	}
	select {
	case s.backupWake <- struct{}{}:
	default:
	}
}

// StartAutoBackupLoop 启动受管自动定时备份后台协程。
func (s *Service) StartAutoBackupLoop() {
	s.startAutoBackupLoop()
}

func (s *Service) unsealJSONMap(sealed string) map[string]any {
	raw := strings.TrimSpace(s.env.OpenSecret(sealed))
	if raw == "" {
		return nil
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil
	}
	return out
}

func (s *Service) ImportCodexEntryLocal(ctx context.Context, m map[string]any, groupID string) (string, bool, error) {
	return s.importCodexEntryLocal(ctx, m, groupID)
}

func (s *Service) ImportAntigravityEntryLocal(ctx context.Context, m map[string]any, groupID string) (string, bool, error) {
	return s.importAntigravityEntryLocal(ctx, m, groupID)
}

func (s *Service) ImportWorkBuddyEntryLocal(ctx context.Context, m map[string]any, groupID string) (string, bool, error) {
	return s.importWorkBuddyEntryLocal(ctx, m, groupID)
}

func (s *Service) ImportTraeEntryLocal(ctx context.Context, m map[string]any, hint string) (string, bool, error) {
	return s.importTraeEntryLocal(ctx, m, hint)
}

func (s *Service) ImportQoderEntryLocal(ctx context.Context, m map[string]any, hint string) (string, bool, error) {
	return s.importQoderEntryLocal(ctx, m, hint)
}

func (s *Service) ImportKiroEntryLocal(ctx context.Context, m map[string]any) (string, bool, error) {
	return s.importKiroEntryLocal(ctx, m)
}

func (s *Service) ImportCursorEntryLocal(ctx context.Context, m map[string]any) (string, bool, error) {
	return s.importCursorEntryLocal(ctx, m)
}

func (s *Service) ToCodexCockpitExportItem(a model.StoredCodexAccount) map[string]any {
	return s.toCodexCockpitExportItem(a)
}

func (s *Service) ToAntigravityCockpitExportItem(a model.StoredAntigravityAccount) map[string]any {
	return s.toAntigravityCockpitExportItem(a)
}

func (s *Service) ToWorkBuddyCockpitExportItem(a model.StoredWorkBuddyAccount) map[string]any {
	return s.toWorkBuddyCockpitExportItem(a)
}

func (s *Service) ToTraeCockpitExportItem(a model.StoredTraeAccount) map[string]any {
	return s.toTraeCockpitExportItem(a)
}

func (s *Service) ToQoderCockpitExportItem(a model.StoredQoderAccount) map[string]any {
	return s.toQoderCockpitExportItem(a)
}

func (s *Service) ToKiroCockpitExportItem(a model.StoredKiroAccount) map[string]any {
	return s.toKiroCockpitExportItem(a)
}

func (s *Service) ToCursorCockpitExportItem(a model.StoredCursorAccount) map[string]any {
	return s.toCursorCockpitExportItem(a)
}
