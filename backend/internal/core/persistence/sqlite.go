package persistence

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sync"

	_ "modernc.org/sqlite"
)

// Store 封装纯 Go 嵌入式 SQLite (WAL 模式) 持久化与 OperationTrace 内存投影。
type Store struct {
	mu    sync.RWMutex
	db    *sql.DB
	trace map[string]string
}

// OpenStore 打开并初始化 Mote SQLite 数据库与全部核心表结构。
func OpenStore(dbPath string) (*Store, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(ON)", dbPath)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("打开 SQLite 失败: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	if err = initSchema(db); err != nil {
		_ = db.Close()
		return nil, err
	}

	s := &Store{
		db:    db,
		trace: make(map[string]string, len(DefaultOperationTraceValues)),
	}
	for k, v := range DefaultOperationTraceValues {
		s.trace[k] = v
	}
	if err = s.loadTraceSnapshot(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func initSchema(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS operation_trace (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL,
			updated_at INTEGER NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS kv_documents (
			namespace TEXT NOT NULL,
			key TEXT NOT NULL,
			payload TEXT NOT NULL,
			updated_at INTEGER NOT NULL,
			PRIMARY KEY (namespace, key)
		);`,
		`CREATE TABLE IF NOT EXISTS jobs_history (
			id TEXT PRIMARY KEY,
			kind TEXT NOT NULL,
			title TEXT NOT NULL,
			status TEXT NOT NULL,
			progress INTEGER NOT NULL,
			stage TEXT NOT NULL,
			detail TEXT NOT NULL,
			output_path TEXT NOT NULL,
			error_message TEXT NOT NULL,
			created_at INTEGER NOT NULL,
			updated_at INTEGER NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_jobs_history_created_at ON jobs_history(created_at DESC);`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			return fmt.Errorf("初始化 SQLite 表结构失败: %w", err)
		}
	}
	return nil
}

// DB 暴露底层连接供同仓领域模块在事务内读写专属表。
func (s *Store) DB() *sql.DB {
	return s.db
}

func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return nil
	}
	err := s.db.Close()
	s.db = nil
	return err
}

func (s *Store) loadTraceSnapshot() error {
	rows, err := s.db.Query(`SELECT key, value FROM operation_trace`)
	if err != nil {
		return err
	}
	defer rows.Close()
	legacyAIHub := make(map[string]string)
	for rows.Next() {
		var k, v string
		if scanErr := rows.Scan(&k, &v); scanErr != nil {
			return scanErr
		}
		if _, allowed := DefaultOperationTraceValues[k]; allowed {
			s.trace[k] = v
			continue
		}
		switch k {
		case "aihub.sort_by", "aihub.search_query", "aihub.group_filter", "aihub.tier_filter", "aihub.health_filter", "aihub.tag_filter":
			legacyAIHub[k] = v
		}
	}
	if err = rows.Err(); err != nil {
		return err
	}
	s.migrateLegacyAIHubFiltersLocked(legacyAIHub)
	return nil
}

func (s *Store) migrateLegacyAIHubFiltersLocked(legacy map[string]string) {
	if len(legacy) == 0 {
		return
	}
	scope := s.trace["aihub.active_platform"]
	switch scope {
	case "all", "codex", "antigravity", "workbuddy":
	default:
		scope = "all"
	}
	targetKey := "aihub.tab_filter_" + scope
	if s.trace[targetKey] != "" {
		return
	}
	sortBy := legacy["aihub.sort_by"]
	if sortBy == "" {
		sortBy = "manual"
	}
	health := legacy["aihub.health_filter"]
	if health == "" || (health == "expiring" && scope != "all" && scope != "workbuddy") {
		health = "all"
	}
	payload := struct {
		SortBy       string `json:"sortBy"`
		SearchQuery  string `json:"searchQuery"`
		GroupFilter  string `json:"groupFilter"`
		TierFilter   string `json:"tierFilter"`
		HealthFilter string `json:"healthFilter"`
		TagFilter    string `json:"tagFilter"`
	}{
		SortBy:       sortBy,
		SearchQuery:  legacy["aihub.search_query"],
		GroupFilter:  legacy["aihub.group_filter"],
		TierFilter:   legacy["aihub.tier_filter"],
		HealthFilter: health,
		TagFilter:    legacy["aihub.tag_filter"],
	}
	if payload.SortBy == "manual" &&
		payload.SearchQuery == "" &&
		payload.GroupFilter == "" &&
		payload.TierFilter == "" &&
		payload.HealthFilter == "all" &&
		payload.TagFilter == "" {
		return
	}
	if raw, err := json.Marshal(payload); err == nil {
		s.trace[targetKey] = string(raw)
	}
}

// TraceSnapshot 返回防御性拷贝后的全量现场记忆快照。
func (s *Store) TraceSnapshot() map[string]string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string]string, len(s.trace))
	for k, v := range s.trace {
		out[k] = v
	}
	return out
}

// ReadTrace 读取单项操作轨迹。
func (s *Store) ReadTrace(key string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.trace[key]
}

// WriteTraceBatch 在单个 SQLite 事务中原子写入多项轨迹，仅在 Commit 成功后更新内存投影。
func (s *Store) WriteTraceBatch(ctx context.Context, updates map[string]string, nowUnixMs int64) (map[string]string, error) {
	if len(updates) == 0 {
		return s.TraceSnapshot(), nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return nil, fmt.Errorf("数据库已关闭")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.PrepareContext(ctx, `INSERT INTO operation_trace(key, value, updated_at) VALUES(?, ?, ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at=excluded.updated_at`)
	if err != nil {
		return nil, err
	}
	defer stmt.Close()

	validUpdates := make(map[string]string, len(updates))
	for k, v := range updates {
		if _, ok := DefaultOperationTraceValues[k]; !ok {
			continue
		}
		if _, execErr := stmt.ExecContext(ctx, k, v, nowUnixMs); execErr != nil {
			return nil, execErr
		}
		validUpdates[k] = v
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	for k, v := range validUpdates {
		s.trace[k] = v
	}
	out := make(map[string]string, len(s.trace))
	for k, v := range s.trace {
		out[k] = v
	}
	return out, nil
}

// PutDocument 原子写入命名空间 JSON 文档。
func (s *Store) PutDocument(ctx context.Context, namespace, key, payload string, nowUnixMs int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return fmt.Errorf("数据库已关闭")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(
		ctx,
		`INSERT INTO kv_documents(namespace, key, payload, updated_at) VALUES(?, ?, ?, ?) ON CONFLICT(namespace, key) DO UPDATE SET payload=excluded.payload, updated_at=excluded.updated_at`,
		namespace, key, payload, nowUnixMs,
	)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// GetDocument 读取命名空间 JSON 文档。
func (s *Store) GetDocument(ctx context.Context, namespace, key string) (string, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.db == nil {
		return "", false, fmt.Errorf("数据库已关闭")
	}
	var payload string
	err := s.db.QueryRowContext(ctx, `SELECT payload FROM kv_documents WHERE namespace = ? AND key = ?`, namespace, key).Scan(&payload)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return payload, true, nil
}

// DeleteDocument 原子删除指定命名空间键。
func (s *Store) DeleteDocument(ctx context.Context, namespace, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return fmt.Errorf("数据库已关闭")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx, `DELETE FROM kv_documents WHERE namespace = ? AND key = ?`, namespace, key); err != nil {
		return err
	}
	return tx.Commit()
}

// DocumentEntry 表示 kv_documents 中的单条 JSON 记录。
type DocumentEntry struct {
	Key       string `json:"key"`
	Payload   string `json:"payload"`
	UpdatedAt int64  `json:"updatedAt"`
}

// ListDocuments 按命名空间与可选键前缀列出轻量 JSON 文档。
func (s *Store) ListDocuments(ctx context.Context, namespace, keyPrefix string) ([]DocumentEntry, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.db == nil {
		return nil, fmt.Errorf("数据库已关闭")
	}
	var (
		rows *sql.Rows
		err  error
	)
	if keyPrefix == "" {
		rows, err = s.db.QueryContext(ctx, `SELECT key, payload, updated_at FROM kv_documents WHERE namespace = ? ORDER BY key ASC`, namespace)
	} else {
		rows, err = s.db.QueryContext(ctx, `SELECT key, payload, updated_at FROM kv_documents WHERE namespace = ? AND key LIKE ? ESCAPE '\' ORDER BY key ASC`, namespace, escapeLikePrefix(keyPrefix)+"%")
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]DocumentEntry, 0, 16)
	for rows.Next() {
		var item DocumentEntry
		if scanErr := rows.Scan(&item.Key, &item.Payload, &item.UpdatedAt); scanErr != nil {
			return nil, scanErr
		}
		out = append(out, item)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func escapeLikePrefix(s string) string {
	var b []byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '%' || c == '_' || c == '\\' {
			b = append(b, '\\')
		}
		b = append(b, c)
	}
	return string(b)
}
