package usage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/core/persistence"

	"mote/backend/internal/feature/aihub/model"
)

type platformTimelineDisk struct {
	Version int                                 `json:"version"`
	Scopes  map[string][]agAccountTimelineEntry `json:"scopes"`
}

// platformAccountTimelines 按平台或渠道（codex / qoder_cn / qoder / workbuddy）分别维护多账号切换时间线。
type platformAccountTimelines struct {
	mu           sync.RWMutex
	path         string
	scopes       map[string][]agAccountTimelineEntry
	bootstrapped map[string]bool
}

func newPlatformAccountTimelines(cacheDir string) *platformAccountTimelines {
	p := ""
	if strings.TrimSpace(cacheDir) != "" {
		p = filepath.Join(cacheDir, "platform_timelines_v1.json")
	}
	t := &platformAccountTimelines{
		path:         p,
		scopes:       make(map[string][]agAccountTimelineEntry),
		bootstrapped: make(map[string]bool),
	}
	t.loadFromDisk()
	return t
}

func normalizePlatformAccountKey(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

func (t *platformAccountTimelines) loadFromDisk() {
	if t.path == "" {
		return
	}
	raw, err := readFileLimited(t.path, 512*1024)
	if err != nil {
		return
	}
	var disk platformTimelineDisk
	if json.Unmarshal(raw, &disk) == nil && disk.Scopes != nil {
		for k, entries := range disk.Scopes {
			t.scopes[k] = collapseAGTimeline(entries)
		}
	}
}

func (t *platformAccountTimelines) saveLocked() {
	if t.path == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(t.path), 0o700)
	if b, err := json.Marshal(platformTimelineDisk{Version: 1, Scopes: t.scopes}); err == nil {
		_ = persistence.AtomicWriteFile(t.path, b, 0o600)
	}
}

// BootstrapScope 冷启动时按作用域从 Mote 切号历史回填时间线。
func (t *platformAccountTimelines) BootstrapScope(
	scope string,
	switchHistory []model.SwitchHistoryEntry,
	activeKey string,
	knownCount int,
	extractKey func(model.SwitchHistoryEntry) (string, bool),
) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.bootstrapped[scope] {
		return
	}
	t.bootstrapped[scope] = true

	var merged []agAccountTimelineEntry
	merged = append(merged, t.scopes[scope]...)
	for _, h := range switchHistory {
		if h.SwitchedAt <= 0 {
			continue
		}
		if key, ok := extractKey(h); ok {
			norm := normalizePlatformAccountKey(key)
			if norm != "" {
				merged = append(merged, agAccountTimelineEntry{Email: norm, SinceMs: h.SwitchedAt})
			}
		}
	}
	next := collapseAGTimeline(merged)
	if len(next) == 0 {
		if act := normalizePlatformAccountKey(activeKey); act != "" {
			since := int64(0)
			if knownCount > 1 {
				since = time.Now().UnixMilli()
			}
			next = []agAccountTimelineEntry{{Email: act, SinceMs: since}}
		}
	}
	prev := t.scopes[scope]
	changed := len(next) != len(prev)
	if !changed {
		for i := range next {
			if next[i] != prev[i] {
				changed = true
				break
			}
		}
	}
	if changed {
		t.scopes[scope] = next
		t.saveLocked()
	}
}

// Record 记录某作用域某时刻起激活的账号键；与末尾相同时幂等跳过。
func (t *platformAccountTimelines) Record(scope, key string, nowMs int64, knownCount int) {
	norm := normalizePlatformAccountKey(key)
	if norm == "" {
		return
	}
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	entries := t.scopes[scope]
	if len(entries) == 0 {
		since := int64(0)
		if knownCount > 1 {
			since = nowMs
		}
		t.scopes[scope] = []agAccountTimelineEntry{{Email: norm, SinceMs: since}}
		t.saveLocked()
		return
	}
	last := entries[len(entries)-1]
	if last.Email == norm {
		return
	}
	since := nowMs
	if since <= last.SinceMs {
		since = last.SinceMs + 1
	}
	entries = append(entries, agAccountTimelineEntry{Email: norm, SinceMs: since})
	if len(entries) > agMaxTimelineEntries {
		entries = entries[len(entries)-agMaxTimelineEntries:]
	}
	t.scopes[scope] = entries
	t.saveLocked()
}

// KeyAt 根据事件时间戳反查该时刻激活的账号键。
func (t *platformAccountTimelines) KeyAt(scope string, timestampMs int64) string {
	if timestampMs <= 0 {
		return ""
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	entries := t.scopes[scope]
	for i := len(entries) - 1; i >= 0; i-- {
		if timestampMs >= entries[i].SinceMs {
			return entries[i].Email
		}
	}
	return ""
}

// Keys 返回指定作用域中按最近活跃排序的去重账号键列表。
func (t *platformAccountTimelines) Keys(scope string) []string {
	t.mu.RLock()
	defer t.mu.RUnlock()
	entries := t.scopes[scope]
	seen := make(map[string]struct{}, len(entries))
	out := make([]string, 0, len(entries))
	for i := len(entries) - 1; i >= 0; i-- {
		k := entries[i].Email
		if k == "" {
			continue
		}
		if _, dup := seen[k]; !dup {
			seen[k] = struct{}{}
			out = append(out, k)
		}
	}
	return out
}
