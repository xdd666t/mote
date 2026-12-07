package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/logging"
	"mote/backend/internal/core/persistence"
)

const rawDocNamespace = "ai_core"

// Repository 是 AI 微内核的规范化 SQLite 仓储，彻底消除平台硬编码与巨石 JSON 锁竞争。
type Repository struct {
	mu          sync.RWMutex
	db          *sql.DB
	ownsDB      bool
	coreStore   *persistence.Store
	logger      *logging.Logger
	revisions   map[string]int64
	overviewRev int64
}

// NewRepository 基于共享 persistence.Store 初始化规范化表；当 coreStore 为 nil（单测）时自动启用隔离内存 SQLite。
func NewRepository(coreStore *persistence.Store, logger *logging.Logger) (*Repository, error) {
	var (
		db     *sql.DB
		ownsDB bool
		err    error
	)
	if coreStore != nil && coreStore.DB() != nil {
		db = coreStore.DB()
	} else {
		db, err = sql.Open("sqlite", "file:ai_mem_"+spi.RandomHex(6)+"?mode=memory&cache=shared&_pragma=busy_timeout(5000)")
		if err != nil {
			return nil, fmt.Errorf("打开内存 SQLite 失败: %w", err)
		}
		db.SetMaxOpenConns(1)
		db.SetMaxIdleConns(1)
		ownsDB = true
	}
	if err = InitSchema(db); err != nil {
		if ownsDB {
			_ = db.Close()
		}
		return nil, err
	}
	return &Repository{
		db:        db,
		ownsDB:    ownsDB,
		coreStore: coreStore,
		logger:    logger,
		revisions: make(map[string]int64),
	}, nil
}

func (r *Repository) Close() error {
	if r == nil || !r.ownsDB || r.db == nil {
		return nil
	}
	return r.db.Close()
}

func (r *Repository) DB() *sql.DB { return r.db }

func (r *Repository) PlatformRevision(platform string) int64 {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.revisions[normPlatform(platform)]
}

func (r *Repository) OverviewRevision() int64 {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.overviewRev
}

func (r *Repository) bumpRevisionLocked(platform string) int64 {
	p := normPlatform(platform)
	r.overviewRev++
	if p != "" {
		r.revisions[p]++
		return r.revisions[p]
	}
	return r.overviewRev
}

func (r *Repository) ReadTrace(key string) string {
	if r == nil || r.coreStore == nil {
		return ""
	}
	return r.coreStore.ReadTrace(key)
}

func (r *Repository) GetRawDocument(ctx context.Context, key string) (string, bool, error) {
	if r == nil {
		return "", false, nil
	}
	if r.coreStore != nil {
		return r.coreStore.GetDocument(ctx, rawDocNamespace, key)
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	var payload string
	err := r.db.QueryRowContext(ctx, `SELECT settings_json FROM ai_platform_settings WHERE platform = ?`, "_doc:"+key).Scan(&payload)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	return payload, err == nil, err
}

func (r *Repository) PutRawDocument(ctx context.Context, key, val string) error {
	if r == nil {
		return nil
	}
	if r.coreStore != nil {
		return r.coreStore.PutDocument(ctx, rawDocNamespace, key, val, time.Now().UnixMilli())
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	_, err := r.db.ExecContext(
		ctx,
		`INSERT INTO ai_platform_settings(platform, settings_json, updated_at) VALUES(?, ?, ?) ON CONFLICT(platform) DO UPDATE SET settings_json=excluded.settings_json, updated_at=excluded.updated_at`,
		"_doc:"+key, val, time.Now().UnixMilli(),
	)
	return err
}

func (r *Repository) GetGlobalSettings(ctx context.Context) spi.GlobalAISettings {
	def := spi.DefaultGlobalAISettings()
	raw := r.GetPlatformSettings(ctx, spi.GlobalSettingsPlatformKey)
	if len(raw) == 0 {
		return def
	}
	if err := json.Unmarshal(raw, &def); err != nil {
		def = spi.DefaultGlobalAISettings()
	}
	spi.NormalizeGlobalAISettings(&def)
	return def
}

func (r *Repository) SaveGlobalSettings(ctx context.Context, settings spi.GlobalAISettings) error {
	spi.NormalizeGlobalAISettings(&settings)
	raw, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	return r.SavePlatformSettings(ctx, spi.GlobalSettingsPlatformKey, raw)
}

func (r *Repository) GetPlatformSettings(ctx context.Context, platform string) json.RawMessage {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var raw string
	err := r.db.QueryRowContext(ctx, `SELECT settings_json FROM ai_platform_settings WHERE platform = ?`, normPlatform(platform)).Scan(&raw)
	if err != nil || strings.TrimSpace(raw) == "" {
		return nil
	}
	return json.RawMessage(raw)
}

func (r *Repository) SavePlatformSettings(ctx context.Context, platform string, raw json.RawMessage) error {
	if len(raw) == 0 {
		raw = json.RawMessage(`{}`)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	p := normPlatform(platform)
	_, err := r.db.ExecContext(
		ctx,
		`INSERT INTO ai_platform_settings(platform, settings_json, updated_at) VALUES(?, ?, ?) ON CONFLICT(platform) DO UPDATE SET settings_json=excluded.settings_json, updated_at=excluded.updated_at`,
		p, string(raw), time.Now().UnixMilli(),
	)
	if err == nil {
		if p == spi.GlobalSettingsPlatformKey {
			r.overviewRev++
			for k := range r.revisions {
				r.revisions[k]++
			}
		} else {
			r.bumpRevisionLocked(p)
		}
	}
	return err
}

func (r *Repository) ListAllPlatformSettings(ctx context.Context) map[string]json.RawMessage {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make(map[string]json.RawMessage)
	rows, err := r.db.QueryContext(ctx, `SELECT platform, settings_json FROM ai_platform_settings`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var p, raw string
		if rows.Scan(&p, &raw) == nil {
			if p == spi.GlobalSettingsPlatformKey || strings.HasPrefix(p, "_doc:") {
				continue
			}
			out[p] = json.RawMessage(raw)
		}
	}
	return out
}

// ForPlatform 返回严格限定在单个平台分区内的 spi.PlatformStore 视图，防止插件越权读写他平台数据。
func (r *Repository) ForPlatform(platform string) spi.PlatformStore {
	return &scopedPlatformStore{
		repo:     r,
		platform: normPlatform(platform),
	}
}

type scopedPlatformStore struct {
	repo     *Repository
	platform string
}

func (s *scopedPlatformStore) ListAccounts(ctx context.Context) ([]spi.StoredAccount, error) {
	return s.repo.ListAccounts(ctx, s.platform)
}
func (s *scopedPlatformStore) GetAccount(ctx context.Context, id string) (spi.StoredAccount, bool, error) {
	return s.repo.GetAccount(ctx, s.platform, id)
}
func (s *scopedPlatformStore) UpsertAccount(ctx context.Context, cmd spi.UpsertAccountCmd) (spi.StoredAccount, bool, error) {
	cmd.Platform = s.platform
	return s.repo.UpsertAccount(ctx, cmd)
}
func (s *scopedPlatformStore) ApplyAccountMutation(ctx context.Context, id string, m spi.AccountMutation) (spi.StoredAccount, error) {
	return s.repo.ApplyAccountMutation(ctx, s.platform, id, m)
}
func (s *scopedPlatformStore) GetActiveAccountID(ctx context.Context) string {
	return s.repo.GetActiveAccountID(ctx, s.platform)
}
func (s *scopedPlatformStore) SetActiveAccountID(ctx context.Context, accountID string) error {
	return s.repo.SetActiveAccountID(ctx, s.platform, accountID)
}
func (s *scopedPlatformStore) GetPlatformSettings(ctx context.Context) json.RawMessage {
	return s.repo.GetPlatformSettings(ctx, s.platform)
}
func (s *scopedPlatformStore) SavePlatformSettings(ctx context.Context, raw json.RawMessage) error {
	return s.repo.SavePlatformSettings(ctx, s.platform, raw)
}
func (s *scopedPlatformStore) GetGlobalSettings(ctx context.Context) spi.GlobalAISettings {
	return s.repo.GetGlobalSettings(ctx)
}
func (s *scopedPlatformStore) ListCheckinLogs(ctx context.Context) ([]spi.CheckinLogRecord, error) {
	return s.repo.ListCheckinLogs(ctx, s.platform)
}
func (s *scopedPlatformStore) AppendCheckinLog(ctx context.Context, rec spi.CheckinLogRecord) error {
	rec.Platform = s.platform
	return s.repo.AppendCheckinLog(ctx, rec)
}
func (s *scopedPlatformStore) ClearCheckinLogs(ctx context.Context) error {
	return s.repo.ClearCheckinLogs(ctx, s.platform)
}
func (s *scopedPlatformStore) GetCheckinSchedule(ctx context.Context) (json.RawMessage, error) {
	return s.repo.GetCheckinSchedule(ctx, s.platform)
}
func (s *scopedPlatformStore) SaveCheckinSchedule(ctx context.Context, raw json.RawMessage) error {
	return s.repo.SaveCheckinSchedule(ctx, s.platform, raw)
}
func (s *scopedPlatformStore) ListInstances(ctx context.Context) ([]spi.ManagedInstance, error) {
	return s.repo.ListInstances(ctx, s.platform)
}
func (s *scopedPlatformStore) GetRawDocument(ctx context.Context, key string) (string, bool, error) {
	return s.repo.GetRawDocument(ctx, s.platform+":"+key)
}
func (s *scopedPlatformStore) PutRawDocument(ctx context.Context, key, val string) error {
	return s.repo.PutRawDocument(ctx, s.platform+":"+key, val)
}

func normPlatform(p string) string {
	return strings.ToLower(strings.TrimSpace(p))
}

func NormalizeTags(raw []string) []string {
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		t := strings.TrimSpace(item)
		if t == "" {
			continue
		}
		k := strings.ToLower(t)
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, t)
	}
	return out
}
