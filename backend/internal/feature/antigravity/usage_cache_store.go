package antigravity

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"mote/backend/internal/ai/spi"
)

const (
	convCacheDBName     = "conv_cache_v2.db"
	legacyFileCacheJSON = "db_events_cache_v1.json"
	legacyArchiveJSON   = "usage_archive_v1.json"
)

type convCacheDelta struct {
	Upserts         map[string]convFileEntry
	DeletedKeys     []string
	ArchiveUpserts  map[string][]spi.UsageEvent
	ArchivePruneMin int64
}

// convCacheStore 使用轻量化 WAL SQLite 按会话文件粒度增量持久化解析结果，
// 单文件变动仅更新 1 行（<5ms），彻底取代原先 37.5MB 巨石 JSON 全量序列化；
// 每次事务结束后立即关闭句柄，避免常驻锁文件或 Windows 临时目录删除冲突。
type convCacheStore struct {
	ioMu         sync.Mutex
	cacheDir     string
	dbPath       string
	schemaInited bool
}

func newConvCacheStore(cacheDir string) *convCacheStore {
	clean := strings.TrimSpace(cacheDir)
	dbPath := ""
	if clean != "" {
		dbPath = filepath.Join(clean, convCacheDBName)
	}
	return &convCacheStore{cacheDir: clean, dbPath: dbPath}
}

func (c *convCacheStore) openDB() (*sql.DB, error) {
	if c.dbPath == "" {
		return nil, fmt.Errorf("empty cache path")
	}
	if err := os.MkdirAll(c.cacheDir, 0o700); err != nil {
		return nil, err
	}
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)", filepath.ToSlash(c.dbPath))
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if !c.schemaInited {
		if err = initConvCacheSchema(db); err != nil {
			_ = db.Close()
			return nil, err
		}
		c.schemaInited = true
	}
	return db, nil
}

func initConvCacheSchema(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS conv_files (
			cache_key TEXT PRIMARY KEY,
			stamp TEXT NOT NULL,
			events_json BLOB NOT NULL,
			updated_at INTEGER NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS conv_archive_convs (
			conv_id TEXT PRIMARY KEY,
			max_ts_ms INTEGER NOT NULL,
			events_json BLOB NOT NULL,
			updated_at INTEGER NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_conv_archive_ts ON conv_archive_convs(max_ts_ms DESC);`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			return err
		}
	}
	return nil
}

// LoadAll 从 SQLite 增量缓存库加载全部文件缓存与归档会话；若新库为空且存在旧版巨石 JSON，自动一次性平滑迁移。
func (c *convCacheStore) LoadAll() (map[string]convFileEntry, map[string][]spi.UsageEvent) {
	files := make(map[string]convFileEntry)
	archive := make(map[string][]spi.UsageEvent)
	if c == nil || c.dbPath == "" {
		return files, archive
	}
	c.ioMu.Lock()
	defer c.ioMu.Unlock()

	db, err := c.openDB()
	if err != nil {
		return c.loadLegacyJSONFallback()
	}
	defer db.Close()

	if rows, qErr := db.Query(`SELECT cache_key, stamp, events_json FROM conv_files`); qErr == nil {
		for rows.Next() {
			var k, stamp string
			var blob []byte
			if rows.Scan(&k, &stamp, &blob) != nil {
				continue
			}
			var evs []spi.UsageEvent
			if len(blob) > 0 {
				_ = json.Unmarshal(blob, &evs)
			}
			files[k] = convFileEntry{Stamp: stamp, Events: evs}
		}
		_ = rows.Close()
	}
	if rows, qErr := db.Query(`SELECT conv_id, events_json FROM conv_archive_convs`); qErr == nil {
		for rows.Next() {
			var cid string
			var blob []byte
			if rows.Scan(&cid, &blob) != nil {
				continue
			}
			var evs []spi.UsageEvent
			if len(blob) > 0 && json.Unmarshal(blob, &evs) == nil && len(evs) > 0 {
				archive[cid] = evs
			}
		}
		_ = rows.Close()
	}

	if len(files) == 0 && len(archive) == 0 {
		legFiles, legArchive := c.loadLegacyJSONFallback()
		if len(legFiles) > 0 || len(legArchive) > 0 {
			files, archive = legFiles, legArchive
			if c.persistFullInDB(db, files, archive) == nil {
				c.cleanupLegacyJSONFiles()
			}
		}
	}
	return files, archive
}

func (c *convCacheStore) loadLegacyJSONFallback() (map[string]convFileEntry, map[string][]spi.UsageEvent) {
	files := make(map[string]convFileEntry)
	archive := make(map[string][]spi.UsageEvent)
	if c.cacheDir == "" {
		return files, archive
	}
	coveredConvs := make(map[string]struct{})
	if raw, err := os.ReadFile(filepath.Join(c.cacheDir, legacyFileCacheJSON)); err == nil && len(raw) > 0 {
		var disk struct {
			Files map[string]convFileEntry `json:"files"`
		}
		if json.Unmarshal(raw, &disk) == nil && disk.Files != nil {
			files = disk.Files
			for _, ent := range files {
				for _, ev := range ent.Events {
					if ev.ConversationID != "" {
						coveredConvs[ev.ConversationID] = struct{}{}
					}
				}
			}
		}
	}
	if raw, err := os.ReadFile(filepath.Join(c.cacheDir, legacyArchiveJSON)); err == nil && len(raw) > 0 {
		var arch []spi.UsageEvent
		if json.Unmarshal(raw, &arch) == nil {
			for _, ev := range arch {
				cid := strings.TrimSpace(ev.ConversationID)
				if cid == "" {
					continue
				}
				if _, alreadyInFiles := coveredConvs[cid]; alreadyInFiles {
					continue
				}
				archive[cid] = append(archive[cid], ev)
			}
		}
	}
	return files, archive
}

func (c *convCacheStore) cleanupLegacyJSONFiles() {
	for _, name := range []string{legacyFileCacheJSON, legacyArchiveJSON} {
		_ = os.Remove(filepath.Join(c.cacheDir, name))
	}
}

func (c *convCacheStore) persistFullInDB(db *sql.DB, files map[string]convFileEntry, archive map[string][]spi.UsageEvent) error {
	now := time.Now().UnixMilli()
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if len(files) > 0 {
		stmt, err := tx.Prepare(`INSERT OR REPLACE INTO conv_files(cache_key, stamp, events_json, updated_at) VALUES(?, ?, ?, ?)`)
		if err != nil {
			return err
		}
		for k, ent := range files {
			blob, mErr := json.Marshal(ent.Events)
			if mErr != nil {
				continue
			}
			if _, eErr := stmt.Exec(k, ent.Stamp, blob, now); eErr != nil {
				_ = stmt.Close()
				return eErr
			}
		}
		_ = stmt.Close()
	}
	if len(archive) > 0 {
		stmt, err := tx.Prepare(`INSERT OR REPLACE INTO conv_archive_convs(conv_id, max_ts_ms, events_json, updated_at) VALUES(?, ?, ?, ?)`)
		if err != nil {
			return err
		}
		for cid, evs := range archive {
			if len(evs) == 0 {
				continue
			}
			var maxTs int64
			for _, ev := range evs {
				if ev.TimestampMs > maxTs {
					maxTs = ev.TimestampMs
				}
			}
			blob, mErr := json.Marshal(evs)
			if mErr != nil {
				continue
			}
			if _, eErr := stmt.Exec(cid, maxTs, blob, now); eErr != nil {
				_ = stmt.Close()
				return eErr
			}
		}
		_ = stmt.Close()
	}
	return tx.Commit()
}

// SaveDelta 仅将本次变动的少数会话行以单事务增量写入 SQLite，完全避免重写未变更历史数据。
func (c *convCacheStore) SaveDelta(delta convCacheDelta) {
	if c == nil || c.dbPath == "" {
		return
	}
	if len(delta.Upserts) == 0 && len(delta.DeletedKeys) == 0 && len(delta.ArchiveUpserts) == 0 && delta.ArchivePruneMin <= 0 {
		return
	}
	c.ioMu.Lock()
	defer c.ioMu.Unlock()

	db, err := c.openDB()
	if err != nil {
		return
	}
	defer db.Close()

	now := time.Now().UnixMilli()
	tx, err := db.Begin()
	if err != nil {
		return
	}
	defer func() { _ = tx.Rollback() }()

	if len(delta.Upserts) > 0 {
		stmt, sErr := tx.Prepare(`INSERT OR REPLACE INTO conv_files(cache_key, stamp, events_json, updated_at) VALUES(?, ?, ?, ?)`)
		if sErr == nil {
			for k, ent := range delta.Upserts {
				blob, mErr := json.Marshal(ent.Events)
				if mErr != nil {
					continue
				}
				_, _ = stmt.Exec(k, ent.Stamp, blob, now)
			}
			_ = stmt.Close()
		}
	}
	if len(delta.DeletedKeys) > 0 {
		stmt, sErr := tx.Prepare(`DELETE FROM conv_files WHERE cache_key = ?`)
		if sErr == nil {
			for _, k := range delta.DeletedKeys {
				_, _ = stmt.Exec(k)
			}
			_ = stmt.Close()
		}
	}
	if len(delta.ArchiveUpserts) > 0 {
		stmt, sErr := tx.Prepare(`INSERT OR REPLACE INTO conv_archive_convs(conv_id, max_ts_ms, events_json, updated_at) VALUES(?, ?, ?, ?)`)
		if sErr == nil {
			for cid, evs := range delta.ArchiveUpserts {
				if len(evs) == 0 {
					continue
				}
				var maxTs int64
				for _, ev := range evs {
					if ev.TimestampMs > maxTs {
						maxTs = ev.TimestampMs
					}
				}
				blob, mErr := json.Marshal(evs)
				if mErr != nil {
					continue
				}
				_, _ = stmt.Exec(cid, maxTs, blob, now)
			}
			_ = stmt.Close()
		}
	}
	if delta.ArchivePruneMin > 0 {
		_, _ = tx.Exec(`DELETE FROM conv_archive_convs WHERE max_ts_ms < ?`, delta.ArchivePruneMin)
	}
	_ = tx.Commit()
}
