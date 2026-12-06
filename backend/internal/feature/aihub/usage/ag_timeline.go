package usage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/core/persistence"

	"mote/backend/internal/feature/aihub/model"
)

const agMaxTimelineEntries = 256

// agAccountTimelineEntry 表示某个时间点起本机 Antigravity 激活的账号。
type agAccountTimelineEntry struct {
	Email   string `json:"email"`
	SinceMs int64  `json:"sinceMs"`
}

// agAccountTimeline 维护 Antigravity 多账号切换归属时间线（持久化于 Mote 数据目录，冷启动可选只读参考 agy-powertools）。
type agAccountTimeline struct {
	mu           sync.RWMutex
	path         string
	homeDir      string
	isolatedHost bool
	entries      []agAccountTimelineEntry
	bootstrapped bool
}

func newAGAccountTimeline(cacheDir, homeDir string, isolatedHost bool) *agAccountTimeline {
	p := ""
	if cacheDir != "" {
		p = filepath.Join(cacheDir, "account_timeline_v1.json")
	}
	t := &agAccountTimeline{
		path:         p,
		homeDir:      homeDir,
		isolatedHost: isolatedHost,
	}
	t.loadFromDisk()
	return t
}

func normalizeAGEmail(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

func collapseAGTimeline(raw []agAccountTimelineEntry) []agAccountTimelineEntry {
	valid := make([]agAccountTimelineEntry, 0, len(raw))
	for _, e := range raw {
		email := normalizeAGEmail(e.Email)
		if email == "" || e.SinceMs < 0 {
			continue
		}
		valid = append(valid, agAccountTimelineEntry{Email: email, SinceMs: e.SinceMs})
	}
	sort.SliceStable(valid, func(i, j int) bool {
		return valid[i].SinceMs < valid[j].SinceMs
	})
	out := make([]agAccountTimelineEntry, 0, len(valid))
	for _, e := range valid {
		if len(out) == 0 || out[len(out)-1].Email != e.Email {
			out = append(out, e)
		}
	}
	if len(out) > agMaxTimelineEntries {
		out = out[len(out)-agMaxTimelineEntries:]
	}
	return out
}

func (t *agAccountTimeline) loadFromDisk() {
	if t.path == "" {
		return
	}
	raw, err := readFileLimited(t.path, 256*1024)
	if err != nil {
		return
	}
	var loaded []agAccountTimelineEntry
	if json.Unmarshal(raw, &loaded) == nil {
		t.entries = collapseAGTimeline(loaded)
	}
}

func (t *agAccountTimeline) saveLocked() {
	if t.path == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(t.path), 0o700)
	if b, err := json.Marshal(t.entries); err == nil {
		_ = persistence.AtomicWriteFile(t.path, b, 0o600)
	}
}

// Bootstrap 冷启动回填：合并 Mote 历史切号记录，以及（仅非隔离宿主环境下）只读参考 agy-powertools/account-timeline.json。
func (t *agAccountTimeline) Bootstrap(switchHistory []model.SwitchHistoryEntry, activeEmail string, knownCount int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.bootstrapped {
		return
	}
	t.bootstrapped = true

	var merged []agAccountTimelineEntry
	merged = append(merged, t.entries...)

	// 1. 仅非隔离宿主环境下只读参考本机 agy-powertools 的历史时间线（零写入、零依赖）
	if !t.isolatedHost && strings.TrimSpace(t.homeDir) != "" {
		ptPath := filepath.Join(t.homeDir, ".gemini", "antigravity", "plugin_data", "agy-powertools", "account-timeline.json")
		if raw, err := readFileLimited(ptPath, 256*1024); err == nil {
			var ptEntries []agAccountTimelineEntry
			if json.Unmarshal(raw, &ptEntries) == nil {
				merged = append(merged, ptEntries...)
			}
		}
	}

	// 2. 合并 Mote 自身保存的 Antigravity 切号历史
	for _, h := range switchHistory {
		if !strings.EqualFold(h.Platform, model.PlatformAntigravity) || h.SwitchedAt <= 0 {
			continue
		}
		if email := normalizeAGEmail(h.AccountLabel); email != "" && strings.Contains(email, "@") {
			merged = append(merged, agAccountTimelineEntry{Email: email, SinceMs: h.SwitchedAt})
		}
	}

	next := collapseAGTimeline(merged)
	if len(next) == 0 {
		if act := normalizeAGEmail(activeEmail); act != "" {
			since := int64(0)
			if knownCount > 1 {
				since = time.Now().UnixMilli()
			}
			next = []agAccountTimelineEntry{{Email: act, SinceMs: since}}
		}
	}
	changed := len(next) != len(t.entries)
	if !changed {
		for i := range next {
			if next[i] != t.entries[i] {
				changed = true
				break
			}
		}
	}
	if changed {
		t.entries = next
		t.saveLocked()
	}
}

// RecordAccount 记录某时刻起激活的 Antigravity 账号；与末尾相同时幂等跳过。
func (t *agAccountTimeline) RecordAccount(email string, nowMs int64, knownAccountCount int) {
	norm := normalizeAGEmail(email)
	if norm == "" || strings.HasSuffix(norm, "@pending.local") {
		return
	}
	if nowMs <= 0 {
		nowMs = time.Now().UnixMilli()
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.entries) == 0 {
		since := int64(0)
		if knownAccountCount > 1 {
			since = nowMs
		}
		t.entries = []agAccountTimelineEntry{{Email: norm, SinceMs: since}}
		t.saveLocked()
		return
	}
	last := t.entries[len(t.entries)-1]
	if last.Email == norm {
		return
	}
	since := nowMs
	if since <= last.SinceMs {
		since = last.SinceMs + 1
	}
	t.entries = append(t.entries, agAccountTimelineEntry{Email: norm, SinceMs: since})
	if len(t.entries) > agMaxTimelineEntries {
		t.entries = t.entries[len(t.entries)-agMaxTimelineEntries:]
	}
	t.saveLocked()
}

// EmailAt 根据事件时间戳反查该时刻激活的账号邮箱。
func (t *agAccountTimeline) EmailAt(timestampMs int64) string {
	if timestampMs <= 0 {
		return ""
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	for i := len(t.entries) - 1; i >= 0; i-- {
		if timestampMs >= t.entries[i].SinceMs {
			return t.entries[i].Email
		}
	}
	return ""
}

// Accounts 返回时间线中按最近活跃排序的去重邮箱列表。
func (t *agAccountTimeline) Accounts() []string {
	t.mu.RLock()
	defer t.mu.RUnlock()
	seen := make(map[string]struct{}, len(t.entries))
	out := make([]string, 0, len(t.entries))
	for i := len(t.entries) - 1; i >= 0; i-- {
		email := t.entries[i].Email
		if email == "" {
			continue
		}
		if _, dup := seen[email]; !dup {
			seen[email] = struct{}{}
			out = append(out, email)
		}
	}
	return out
}

func (t *agAccountTimeline) Snapshot() []agAccountTimelineEntry {
	t.mu.RLock()
	defer t.mu.RUnlock()
	out := make([]agAccountTimelineEntry, len(t.entries))
	copy(out, t.entries)
	return out
}
