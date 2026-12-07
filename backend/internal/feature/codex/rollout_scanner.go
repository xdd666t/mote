package codex

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/persistence"
)

type boundRolloutRoot struct {
	Dir        string
	AccountKey string
}

type tokTuple struct{ Input, Cached, Output, Reasoning, Total int64 }

type cachedRolloutFile struct {
	Stamp      string           `json:"stamp"`
	LastOffset int64            `json:"lastOffset,omitempty"`
	LastSize   int64            `json:"lastSize,omitempty"`
	PrevTotal  tokTuple         `json:"prevTotal,omitempty"`
	HasPrev    bool             `json:"hasPrev,omitempty"`
	StepIdx    int              `json:"stepIdx,omitempty"`
	LineNo     int              `json:"lineNo,omitempty"`
	ConvID     string           `json:"convId,omitempty"`
	ProjPath   string           `json:"projPath,omitempty"`
	ProjName   string           `json:"projName,omitempty"`
	Src        string           `json:"src,omitempty"`
	CurModel   string           `json:"curModel,omitempty"`
	Events     []spi.UsageEvent `json:"events"`
}

type rolloutScanner struct {
	mu        sync.Mutex
	cachePath string
	files     map[string]cachedRolloutFile
}

func newRolloutScanner(cacheDir string) *rolloutScanner {
	s := &rolloutScanner{files: make(map[string]cachedRolloutFile)}
	if strings.TrimSpace(cacheDir) != "" {
		s.cachePath = filepath.Join(cacheDir, "codex_rollout_cache_v1.json")
		if raw, err := os.ReadFile(s.cachePath); err == nil && len(raw) > 0 {
			var loaded map[string]cachedRolloutFile
			if json.Unmarshal(raw, &loaded) == nil && loaded != nil {
				s.files = loaded
			}
		}
	}
	return s
}

func (s *rolloutScanner) saveCacheLocked() {
	if s.cachePath == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(s.cachePath), 0o700)
	if raw, err := json.Marshal(s.files); err == nil {
		_ = persistence.AtomicWriteFile(s.cachePath, raw, 0o600)
	}
}

func (s *rolloutScanner) Scan(ctx context.Context, roots []string, force bool) []spi.UsageEvent {
	return s.ScanWithBoundRoots(ctx, roots, nil, force)
}

func (s *rolloutScanner) ScanWithBoundRoots(ctx context.Context, roots []string, boundRoots []boundRolloutRoot, force bool) []spi.UsageEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	unique := make(map[string]spi.UsageEvent)
	seenKeys := make(map[string]struct{})
	dirty := false

	sources := make([]boundRolloutRoot, 0, len(roots)+len(boundRoots))
	seenDirs := map[string]bool{}
	for _, b := range boundRoots {
		cl := filepath.Clean(b.Dir)
		lk := strings.ToLower(cl)
		if cl != "" && !seenDirs[lk] {
			seenDirs[lk] = true
			sources = append(sources, boundRolloutRoot{Dir: cl, AccountKey: b.AccountKey})
		}
	}
	for _, r := range roots {
		if strings.TrimSpace(r) == "" {
			continue
		}
		cl := filepath.Clean(r)
		lk := strings.ToLower(cl)
		if !seenDirs[lk] {
			seenDirs[lk] = true
			sources = append(sources, boundRolloutRoot{Dir: cl})
		}
	}

	for _, src := range sources {
		for _, sub := range []string{"sessions", "archived_sessions"} {
			dir := filepath.Join(src.Dir, sub)
			_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
				if ctx != nil && ctx.Err() != nil {
					return fs.SkipAll
				}
				if err != nil || d.IsDir() || !strings.HasSuffix(strings.ToLower(d.Name()), ".jsonl") {
					return nil
				}
				info, iErr := d.Info()
				if iErr != nil {
					return nil
				}
				stamp := fmt.Sprintf("%d:%d", info.Size(), info.ModTime().UnixNano())
				key := strings.ToLower(filepath.ToSlash(path))
				seenKeys[key] = struct{}{}
				c, ok := s.files[key]
				var evs []spi.UsageEvent
				if ok && !force && c.Stamp == stamp {
					evs = c.Events
				} else if ok && !force && c.LastOffset > 0 && c.LastSize > 0 && info.Size() >= c.LastSize && info.Size() > c.LastOffset {
					next := parseRolloutIncremental(path, stamp, info.Size(), &c)
					s.files[key] = next
					evs = next.Events
					dirty = true
				} else {
					next := parseRolloutIncremental(path, stamp, info.Size(), nil)
					s.files[key] = next
					evs = next.Events
					dirty = true
				}
				for _, ev := range evs {
					if src.AccountKey != "" {
						ev.AccountEmail = src.AccountKey
					}
					unique[ev.ID] = ev
				}
				return nil
			})
		}
	}
	for k := range s.files {
		if _, ok := seenKeys[k]; !ok {
			delete(s.files, k)
			dirty = true
		}
	}
	if dirty {
		s.saveCacheLocked()
	}
	out := make([]spi.UsageEvent, 0, len(unique))
	for _, ev := range unique {
		out = append(out, ev)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].TimestampMs > out[j].TimestampMs })
	return out
}

func extractTokTuple(raw map[string]any) (tokTuple, bool) {
	if raw == nil {
		return tokTuple{}, false
	}
	inT, okI := hostenv.AnyFloat(raw["input_tokens"])
	caT, _ := hostenv.AnyFloat(raw["cached_input_tokens"])
	if caT == 0 {
		caT, _ = hostenv.AnyFloat(raw["cache_read_input_tokens"])
	}
	outT, okO := hostenv.AnyFloat(raw["output_tokens"])
	reaT, _ := hostenv.AnyFloat(raw["reasoning_output_tokens"])
	totT, okT := hostenv.AnyFloat(raw["total_tokens"])
	if !okI && !okO && !okT {
		return tokTuple{}, false
	}
	return tokTuple{max(0, int64(inT)), max(0, int64(caT)), max(0, int64(outT)), max(0, int64(reaT)), max(0, int64(totT))}, true
}

func parseRolloutJSONL(path string) []spi.UsageEvent {
	return parseRolloutIncremental(path, "", 0, nil).Events
}

// parseRolloutIncremental 支持从上次完整换行符字节偏移处增量续读，避免活跃 JSONL 重复全量扫描。
func parseRolloutIncremental(path, stamp string, size int64, prev *cachedRolloutFile) cachedRolloutFile {
	state := cachedRolloutFile{
		Stamp:    stamp,
		LastSize: size,
		ConvID:   strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)),
	}
	var startOff int64
	if prev != nil {
		state = *prev
		state.Stamp = stamp
		state.LastSize = size
		state.Events = append([]spi.UsageEvent(nil), prev.Events...)
		startOff = prev.LastOffset
	}
	f, err := os.Open(path)
	if err != nil {
		return state
	}
	defer f.Close()
	if startOff > 0 {
		if _, sErr := f.Seek(startOff, io.SeekStart); sErr != nil {
			startOff = 0
			state.Events = nil
			state.PrevTotal, state.HasPrev, state.StepIdx, state.LineNo = tokTuple{}, false, 0, 0
		}
	}
	offset := startOff
	r := bufio.NewReaderSize(f, 64*1024)
	for {
		line, consumed, hasNewline, rErr := readBoundedLineWithLen(r, 8<<20)
		if hasNewline {
			offset += int64(consumed)
		}
		if len(line) > 0 && (hasNewline || rErr == io.EOF) {
			state.LineNo++
			trimmed := bytes.TrimSpace(line)
			if len(trimmed) > 0 && trimmed[0] == '{' {
				var doc map[string]any
				if json.Unmarshal(trimmed, &doc) == nil {
					if !hasNewline {
						offset += int64(consumed)
					}
					applyRolloutDoc(&state, doc)
				}
			}
		}
		if rErr == io.EOF || rErr != nil {
			break
		}
	}
	state.LastOffset = offset
	return state
}

func applyRolloutDoc(st *cachedRolloutFile, doc map[string]any) {
	typ := hostenv.FirstString(doc, "type")
	tsMs := hostenv.ParseTimestampMs(doc["timestamp"])
	pl, _ := doc["payload"].(map[string]any)
	if pl == nil {
		pl = doc
	}
	switch typ {
	case "session_meta":
		st.ConvID = spi.NonEmptyOr(hostenv.FirstString(pl, "id", "session_id"), st.ConvID)
		if cwd := hostenv.FirstString(pl, "cwd", "workspace"); cwd != "" {
			st.ProjPath, st.ProjName = cwd, filepath.Base(filepath.Clean(cwd))
		}
		st.Src = spi.NonEmptyOr(hostenv.FirstString(pl, "source", "originator"), st.Src)
		st.CurModel = spi.NonEmptyOr(hostenv.FirstString(pl, "model"), st.CurModel)
	case "turn_context":
		st.CurModel = spi.NonEmptyOr(hostenv.FirstString(pl, "model"), st.CurModel)
	case "event_msg":
		pType := hostenv.FirstString(pl, "type")
		if pType == "token_count" {
			info, _ := pl["info"].(map[string]any)
			if info == nil {
				return
			}
			st.CurModel = spi.NonEmptyOr(hostenv.FirstString(info, "model"), st.CurModel)
			lastM, _ := info["last_token_usage"].(map[string]any)
			totM, _ := info["total_token_usage"].(map[string]any)
			lastT, hasLast := extractTokTuple(lastM)
			totT, hasTot := extractTokTuple(totM)
			var delta tokTuple
			okDelta := false
			if hasTot {
				if st.HasPrev {
					if totT == st.PrevTotal {
						return
					}
					if totT.Input >= st.PrevTotal.Input && totT.Output >= st.PrevTotal.Output {
						delta = tokTuple{
							Input:     totT.Input - st.PrevTotal.Input,
							Cached:    max(0, totT.Cached-st.PrevTotal.Cached),
							Output:    totT.Output - st.PrevTotal.Output,
							Reasoning: max(0, totT.Reasoning-st.PrevTotal.Reasoning),
						}
						okDelta = true
					} else if hasLast {
						delta, okDelta = lastT, true
					}
				} else {
					delta, okDelta = totT, true
					if hasLast && lastT.Input <= totT.Input && (totT.Input == lastT.Input || totT.Input == 0) {
						delta = lastT
					}
				}
				st.PrevTotal, st.HasPrev = totT, true
			} else if hasLast {
				delta, okDelta = lastT, true
			}
			if !okDelta || (delta.Input == 0 && delta.Cached == 0 && delta.Output == 0) {
				return
			}
			uncached := max(0, delta.Input-delta.Cached)
			totIn := uncached + delta.Cached
			var hit *float64
			if totIn > 0 {
				v := round1(float64(delta.Cached) / float64(totIn) * 100.0)
				hit = &v
			}
			st.StepIdx++
			st.Events = append(st.Events, spi.UsageEvent{
				ID: fmt.Sprintf("codex:%s:%d:%d", st.ConvID, tsMs, st.LineNo), ConversationID: st.ConvID, StepIndex: st.StepIdx,
				ProjectName: st.ProjName, ProjectPath: st.ProjPath, TimestampMs: tsMs, Model: spi.NonEmptyOr(st.CurModel, "gpt-5-codex"),
				Role: st.Src, Kind: st.Src, InputTokens: uncached, CacheReadTokens: delta.Cached, OutputTokens: delta.Output,
				ThinkingTokens: delta.Reasoning, CacheHitPercent: hit, Status: "success",
			})
		} else if pType == "error" || pType == "turn_aborted" {
			if msg := hostenv.FirstString(pl, "message", "error", "reason"); msg != "" {
				st.StepIdx++
				st.Events = append(st.Events, spi.UsageEvent{
					ID: fmt.Sprintf("codex:err:%s:%d:%d", st.ConvID, tsMs, st.LineNo), ConversationID: st.ConvID, StepIndex: st.StepIdx,
					ProjectName: st.ProjName, ProjectPath: st.ProjPath, TimestampMs: tsMs, Model: spi.NonEmptyOr(st.CurModel, "gpt-5-codex"),
					Role: st.Src, Kind: pType, Status: "error", Error: msg,
				})
			}
		}
	}
}

func readBoundedLineWithLen(r *bufio.Reader, maxBytes int) ([]byte, int, bool, error) {
	var buf []byte
	consumed := 0
	over := false
	for {
		frag, err := r.ReadSlice('\n')
		consumed += len(frag)
		hasNL := len(frag) > 0 && frag[len(frag)-1] == '\n'
		if !over {
			if len(buf)+len(frag) > maxBytes {
				over, buf = true, nil
			} else {
				buf = append(buf, frag...)
			}
		}
		if err == bufio.ErrBufferFull {
			continue
		}
		if over {
			return nil, consumed, hasNL, err
		}
		return bytes.TrimRight(buf, "\r\n"), consumed, hasNL, err
	}
}
