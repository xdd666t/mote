package antigravity

import (
	"database/sql"
	"path/filepath"
	"strings"
	"time"

	"mote/backend/internal/ai/spi"
)

const (
	convROConnIdleTTL   = 15 * time.Second
	convROConnMaxOpen   = 4
	convDeltaFlushDelay = 2500 * time.Millisecond
)

func (s *convDBScanner) acquireROConn(dbPath string) (*sql.DB, error) {
	key := strings.ToLower(filepath.ToSlash(dbPath))
	now := time.Now()
	s.roMu.Lock()
	if s.roConns == nil {
		s.roConns = make(map[string]*roSQLiteHandle)
	}
	if h, ok := s.roConns[key]; ok && h != nil && h.db != nil {
		h.lastUsed = now
		db := h.db
		s.scheduleROSweepLocked()
		s.roMu.Unlock()
		return db, nil
	}
	s.roMu.Unlock()

	dsn := "file:" + filepath.ToSlash(dbPath) + "?mode=ro&_pragma=busy_timeout(300)&_pragma=query_only(ON)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if err = db.Ping(); err != nil {
		_ = db.Close()
		return nil, err
	}

	s.roMu.Lock()
	if prev, ok := s.roConns[key]; ok && prev != nil && prev.db != nil {
		_ = db.Close()
		prev.lastUsed = now
		res := prev.db
		s.scheduleROSweepLocked()
		s.roMu.Unlock()
		return res, nil
	}
	if len(s.roConns) >= convROConnMaxOpen {
		var oldestKey string
		var oldestAt time.Time
		for k, h := range s.roConns {
			if oldestKey == "" || h.lastUsed.Before(oldestAt) {
				oldestKey = k
				oldestAt = h.lastUsed
			}
		}
		if oldestKey != "" {
			if old := s.roConns[oldestKey]; old != nil && old.db != nil {
				_ = old.db.Close()
			}
			delete(s.roConns, oldestKey)
		}
	}
	s.roConns[key] = &roSQLiteHandle{db: db, lastUsed: now}
	s.scheduleROSweepLocked()
	s.roMu.Unlock()
	return db, nil
}

func (s *convDBScanner) evictROConn(dbPath string) {
	if s == nil {
		return
	}
	key := strings.ToLower(filepath.ToSlash(dbPath))
	s.roMu.Lock()
	if h, ok := s.roConns[key]; ok {
		delete(s.roConns, key)
		if h != nil && h.db != nil {
			_ = h.db.Close()
		}
	}
	s.roMu.Unlock()
}

// CloseAllROConns 立即释放全部活跃会话的只读 SQLite 句柄（切号停启客户端前调用，杜绝 Windows 文件锁冲突）。
func (s *convDBScanner) CloseAllROConns() {
	if s == nil {
		return
	}
	s.roMu.Lock()
	if s.roSweepTimer != nil {
		s.roSweepTimer.Stop()
		s.roSweepTimer = nil
	}
	for k, h := range s.roConns {
		if h != nil && h.db != nil {
			_ = h.db.Close()
		}
		delete(s.roConns, k)
	}
	s.roMu.Unlock()
}

func (s *convDBScanner) scheduleROSweepLocked() {
	if s.roSweepTimer != nil {
		return
	}
	s.roSweepTimer = time.AfterFunc(convROConnIdleTTL, func() {
		now := time.Now()
		s.roMu.Lock()
		s.roSweepTimer = nil
		for k, h := range s.roConns {
			if h == nil || h.db == nil || now.Sub(h.lastUsed) >= convROConnIdleTTL {
				if h != nil && h.db != nil {
					_ = h.db.Close()
				}
				delete(s.roConns, k)
			}
		}
		if len(s.roConns) > 0 {
			s.scheduleROSweepLocked()
		}
		s.roMu.Unlock()
	})
}

func (s *convDBScanner) scheduleSaveDelta(delta convCacheDelta) {
	if s == nil || s.store == nil || len(delta.Upserts) == 0 {
		return
	}
	s.flushMu.Lock()
	if s.pendingDelta == nil {
		s.pendingDelta = &convCacheDelta{
			Upserts:         make(map[string]convFileEntry, len(delta.Upserts)),
			ArchiveUpserts:  make(map[string][]spi.UsageEvent),
			ArchivePruneMin: delta.ArchivePruneMin,
		}
	}
	for k, v := range delta.Upserts {
		s.pendingDelta.Upserts[k] = v
	}
	if delta.ArchivePruneMin > s.pendingDelta.ArchivePruneMin {
		s.pendingDelta.ArchivePruneMin = delta.ArchivePruneMin
	}
	if s.flushTimer == nil {
		s.flushTimer = time.AfterFunc(convDeltaFlushDelay, func() {
			s.FlushPendingDelta()
		})
	}
	s.flushMu.Unlock()
}

// FlushPendingDelta 立即落盘合并后的增量缓存（异步冷路径或停机前调用）。
func (s *convDBScanner) FlushPendingDelta() {
	if s == nil || s.store == nil {
		return
	}
	s.flushMu.Lock()
	if s.flushTimer != nil {
		s.flushTimer.Stop()
		s.flushTimer = nil
	}
	d := s.pendingDelta
	s.pendingDelta = nil
	s.flushMu.Unlock()
	if d != nil && len(d.Upserts) > 0 {
		s.store.SaveDelta(*d)
	}
}
