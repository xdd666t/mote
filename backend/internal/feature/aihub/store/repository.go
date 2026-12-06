package store

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/core/logging"
	"mote/backend/internal/core/persistence"
	"mote/backend/internal/feature/aihub/model"
)

// Repository 统一托管 AIHub 持久化状态（hub_state_v4）与读写锁，
// 避免上百个文件直接加锁访问全局大结构体导致锁序漂移或未落库漏写。
type Repository struct {
	mu     sync.RWMutex
	state  model.PersistedHubStateV4
	db     *persistence.Store
	logger *logging.Logger
}

// NewRepository 创建独立拥有互斥锁与状态实体的仓储实例。
func NewRepository(db *persistence.Store, logger *logging.Logger) *Repository {
	return &Repository{
		state:  model.DefaultStateV4(),
		db:     db,
		logger: logger,
	}
}

func (r *Repository) RLock()                                 { r.mu.RLock() }
func (r *Repository) RUnlock()                               { r.mu.RUnlock() }
func (r *Repository) Lock()                                  { r.mu.Lock() }
func (r *Repository) Unlock()                                { r.mu.Unlock() }
func (r *Repository) StateLocked() *model.PersistedHubStateV4 { return &r.state }

func (r *Repository) SetActiveAccount(ctx context.Context, platformID, accountID string) {
	r.Lock()
	if r.state.ActiveAccountIDs == nil {
		r.state.ActiveAccountIDs = make(map[string]string)
	}
	r.state.ActiveAccountIDs[platformID] = accountID
	_ = r.SaveLocked(ctx)
	r.Unlock()
}

func (r *Repository) TouchLastSwitched(ctx context.Context, platformID, accountID string) {
	now := time.Now().UnixMilli()
	r.Lock()
	switch platformID {
	case model.PlatformCodex:
		for i := range r.state.CodexAccounts {
			if r.state.CodexAccounts[i].ID == accountID {
				r.state.CodexAccounts[i].LastSwitchedAt = now
				r.state.CodexAccounts[i].LastUsedAt = now
				break
			}
		}
	case model.PlatformAntigravity:
		for i := range r.state.AntigravityAccounts {
			if r.state.AntigravityAccounts[i].ID == accountID {
				r.state.AntigravityAccounts[i].LastSwitchedAt = now
				break
			}
		}
	case model.PlatformWorkBuddy:
		for i := range r.state.WorkBuddyAccounts {
			if r.state.WorkBuddyAccounts[i].ID == accountID {
				r.state.WorkBuddyAccounts[i].LastSwitchedAt = now
				break
			}
		}
	}
	_ = r.SaveLocked(ctx)
	r.Unlock()
}

func (r *Repository) GetRawDocument(ctx context.Context, key string) (string, bool, error) {
	if r == nil || r.db == nil {
		return "", false, nil
	}
	return r.db.GetDocument(ctx, model.AIHubNamespace, key)
}

func (r *Repository) PutRawDocument(ctx context.Context, key, val string) error {
	if r == nil || r.db == nil {
		return nil
	}
	return r.db.PutDocument(ctx, model.AIHubNamespace, key, val, time.Now().UnixMilli())
}

// Read 在读锁保护下安全访问当前持久化状态（严禁在回调内修改切片或映射内容）。
func (r *Repository) Read(fn func(s *model.PersistedHubStateV4)) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	fn(&r.state)
}

// Mutate 在写锁保护下执行状态变更；若回调返回 persist=true 且 err==nil，立即原子落盘。
func (r *Repository) Mutate(ctx context.Context, fn func(s *model.PersistedHubStateV4) (persist bool, err error)) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	persist, err := fn(&r.state)
	if err != nil {
		return err
	}
	if persist {
		return r.SaveLocked(ctx)
	}
	return nil
}

// SaveLocked 要求调用方已持有写锁，同步标签注册表并将 hub_state_v4 原子写入 SQLite。
func (r *Repository) SaveLocked(ctx context.Context) error {
	SyncAccountTagsIntoRegistry(&r.state)
	if r.db == nil {
		return nil
	}
	raw, err := json.Marshal(&r.state)
	if err != nil {
		return err
	}
	return r.db.PutDocument(ctx, model.AIHubNamespace, model.AIHubStateKeyV4, string(raw), time.Now().UnixMilli())
}

// LoadOrMigrate 从 SQLite 加载 hub_state_v4，并在必要时从 v3 / v2 无损平滑迁移。
func (r *Repository) LoadOrMigrate() {
	if r.db == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if raw, ok, err := r.db.GetDocument(context.Background(), model.AIHubNamespace, model.AIHubStateKeyV4); err == nil && ok && strings.TrimSpace(raw) != "" {
		var loaded model.PersistedHubStateV4
		if json.Unmarshal([]byte(raw), &loaded) == nil {
			needSave := !loaded.SwitchRestartMigrated || !loaded.SafetyDefaultsMigrated || !loaded.AntigravityGuardDefaultsMigrated || !loaded.SafeRefreshCadenceMigrated || !loaded.LiveQuotaDefaultMigrated || !loaded.QuotaRefreshStrategyMigrated
			model.NormalizeLoadedStateV4(&loaded)
			if SyncAccountTagsIntoRegistry(&loaded) {
				needSave = true
			}
			r.state = loaded
			if needSave {
				_ = r.SaveLocked(context.Background())
			}
			return
		}
	}
	if v3Raw, ok, err := r.db.GetDocument(context.Background(), model.AIHubNamespace, model.AIHubStateKeyV3); err == nil && ok && strings.TrimSpace(v3Raw) != "" {
		if migrated, good := model.MigrateV3ToV4(v3Raw); good {
			r.state = migrated
			_ = r.SaveLocked(context.Background())
			return
		}
	}
	if v2Raw, ok, err := r.db.GetDocument(context.Background(), model.AIHubNamespace, model.AIHubStateKeyV2); err == nil && ok && strings.TrimSpace(v2Raw) != "" {
		migrated, count := model.MigrateV2ToV4(v2Raw)
		if count > 0 {
			r.state = migrated
			_ = r.SaveLocked(context.Background())
			if r.logger != nil {
				r.logger.Info("aihub", "已从旧版 v2 配置平滑迁移 %d 个 Codex API Key 账号", count)
			}
		}
	}
}

// ReadTrace 读取底层 OperationTrace 键值（供托盘与筛选投影读取）。
func (r *Repository) ReadTrace(key string) string {
	if r == nil || r.db == nil {
		return ""
	}
	return r.db.ReadTrace(key)
}

// ProjectIsolationViewsLocked 在已持有读锁或写锁下投影代理池与设备指纹脱敏视图。
func (r *Repository) ProjectIsolationViewsLocked() (
	[]model.ProxyProfileView,
	[]model.DeviceFingerprintProfile,
	map[string]model.ProxyBindingConfig,
	map[string]string,
	map[string]model.ProxyBindingConfig,
) {
	proxies := make([]model.ProxyProfileView, 0, len(r.state.ProxyProfiles))
	for _, p := range r.state.ProxyProfiles {
		proxies = append(proxies, p.ToView())
	}
	fps := make([]model.DeviceFingerprintProfile, len(r.state.FingerprintProfiles))
	copy(fps, r.state.FingerprintProfiles)
	accProxies := make(map[string]model.ProxyBindingConfig, len(r.state.AccountProxyBindings))
	for k, v := range r.state.AccountProxyBindings {
		accProxies[k] = v.PublicCopy()
	}
	accFPs := make(map[string]string, len(r.state.AccountFingerprintBindings))
	for k, v := range r.state.AccountFingerprintBindings {
		accFPs[k] = v
	}
	platProxies := make(map[string]model.ProxyBindingConfig, len(r.state.PlatformDefaultProxies))
	for k, v := range r.state.PlatformDefaultProxies {
		platProxies[k] = v.PublicCopy()
	}
	return proxies, fps, accProxies, accFPs, platProxies
}
