package aihub

import (
	"bufio"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type DailyUsagePoint struct {
	Date     string  `json:"date"`
	Tokens   int64   `json:"tokens"`
	CostUSD  float64 `json:"costUsd"`
	Requests int     `json:"requests"`
}

type ModelUsageSummary struct {
	Model           string  `json:"model"`
	Source          string  `json:"source"`
	InputTokens     int64   `json:"inputTokens"`
	OutputTokens    int64   `json:"outputTokens"`
	CacheReadTokens int64   `json:"cacheReadTokens"`
	TotalTokens     int64   `json:"totalTokens"`
	CostUSD         float64 `json:"costUsd"`
	Requests        int     `json:"requests"`
}

type SourceUsageSummary struct {
	Source   string  `json:"source"`
	Tokens   int64   `json:"tokens"`
	CostUSD  float64 `json:"costUsd"`
	Requests int     `json:"requests"`
}

type LocalUsageReport struct {
	Window5hTokens   int64                `json:"window5hTokens"`
	Window5hCostUSD  float64              `json:"window5hCostUsd"`
	Window5hRequests int                  `json:"window5hRequests"`
	Last7dTokens     int64                `json:"last7dTokens"`
	Last7dCostUSD    float64              `json:"last7dCostUsd"`
	Last30dTokens    int64                `json:"last30dTokens"`
	Last30dCostUSD   float64              `json:"last30dCostUsd"`
	DailySeries      []DailyUsagePoint    `json:"dailySeries"`
	ByModel          []ModelUsageSummary  `json:"byModel"`
	BySource         []SourceUsageSummary `json:"bySource"`
	ScannedFiles     int                  `json:"scannedFiles"`
	ScannedAt        int64                `json:"scannedAt"`
}

type usageEvent struct {
	Timestamp       time.Time
	Source          string
	Model           string
	InputTokens     int64
	OutputTokens    int64
	CacheReadTokens int64
}

type cachedLogEntry struct {
	modTime int64
	size    int64
	events  []usageEvent
}

var (
	usageCacheMu sync.Mutex
	usageCache   = map[string]cachedLogEntry{}
)

// ScanLocalUsage 真实扫描本机 Claude Code / Codex CLI / Gemini CLI 会话日志，统计 5h/7d/30d Token 与成本。
func (r *Runtime) ScanLocalUsage() LocalUsageReport {
	now := time.Now()
	cutoff30d := now.AddDate(0, 0, -30)
	cutoff7d := now.AddDate(0, 0, -7)
	cutoff5h := now.Add(-5 * time.Hour)

	var allEvents []usageEvent
	scanned := 0

	// 1. Claude Code: ~/.claude/projects/**/*.jsonl
	scanned += scanTree(filepath.Join(r.homeDir, ".claude", "projects"), ".jsonl", cutoff30d, parseClaudeJSONL, &allEvents)
	// 2. Codex CLI: ~/.codex/sessions/**/*.jsonl
	scanned += scanTree(filepath.Join(r.homeDir, ".codex", "sessions"), ".jsonl", cutoff30d, parseCodexJSONL, &allEvents)
	// 3. Gemini CLI: ~/.gemini/tmp/**/chats/*.json
	scanned += scanTree(filepath.Join(r.homeDir, ".gemini", "tmp"), ".json", cutoff30d, parseGeminiChatJSON, &allEvents)

	report := LocalUsageReport{
		DailySeries:  make([]DailyUsagePoint, 0, 14),
		ByModel:      make([]ModelUsageSummary, 0),
		BySource:     make([]SourceUsageSummary, 0),
		ScannedFiles: scanned,
		ScannedAt:    now.UnixMilli(),
	}

	dailyMap := make(map[string]*DailyUsagePoint, 14)
	for i := 13; i >= 0; i-- {
		d := now.AddDate(0, 0, -i).Format("2006-01-02")
		dailyMap[d] = &DailyUsagePoint{Date: d}
	}
	modelMap := make(map[string]*ModelUsageSummary)
	sourceMap := make(map[string]*SourceUsageSummary)

	for _, ev := range allEvents {
		if ev.Timestamp.Before(cutoff30d) {
			continue
		}
		totalTok := ev.InputTokens + ev.OutputTokens + ev.CacheReadTokens
		if totalTok <= 0 {
			continue
		}
		cost := estimateCostUSD(ev.Model, ev.InputTokens, ev.OutputTokens, ev.CacheReadTokens)

		report.Last30dTokens += totalTok
		report.Last30dCostUSD += cost
		if !ev.Timestamp.Before(cutoff7d) {
			report.Last7dTokens += totalTok
			report.Last7dCostUSD += cost
		}
		if !ev.Timestamp.Before(cutoff5h) {
			report.Window5hTokens += totalTok
			report.Window5hCostUSD += cost
			report.Window5hRequests++
		}

		dayKey := ev.Timestamp.Local().Format("2006-01-02")
		if dp, ok := dailyMap[dayKey]; ok {
			dp.Tokens += totalTok
			dp.CostUSD += cost
			dp.Requests++
		}

		mKey := ev.Source + "::" + ev.Model
		ms, ok := modelMap[mKey]
		if !ok {
			ms = &ModelUsageSummary{Model: ev.Model, Source: ev.Source}
			modelMap[mKey] = ms
		}
		ms.InputTokens += ev.InputTokens
		ms.OutputTokens += ev.OutputTokens
		ms.CacheReadTokens += ev.CacheReadTokens
		ms.TotalTokens += totalTok
		ms.CostUSD += cost
		ms.Requests++

		ss, ok := sourceMap[ev.Source]
		if !ok {
			ss = &SourceUsageSummary{Source: ev.Source}
			sourceMap[ev.Source] = ss
		}
		ss.Tokens += totalTok
		ss.CostUSD += cost
		ss.Requests++
	}

	for i := 13; i >= 0; i-- {
		d := now.AddDate(0, 0, -i).Format("2006-01-02")
		report.DailySeries = append(report.DailySeries, *dailyMap[d])
	}
	for _, ms := range modelMap {
		report.ByModel = append(report.ByModel, *ms)
	}
	sort.Slice(report.ByModel, func(i, j int) bool {
		return report.ByModel[i].TotalTokens > report.ByModel[j].TotalTokens
	})
	for _, ss := range sourceMap {
		report.BySource = append(report.BySource, *ss)
	}
	sort.Slice(report.BySource, func(i, j int) bool {
		return report.BySource[i].Tokens > report.BySource[j].Tokens
	})

	return report
}

func scanTree(root, suffix string, cutoff time.Time, parser func(string) []usageEvent, out *[]usageEvent) int {
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return 0
	}
	count := 0
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(d.Name()), suffix) {
			return nil
		}
		fi, statErr := d.Info()
		if statErr != nil || fi.ModTime().Before(cutoff) || fi.Size() == 0 || fi.Size() > 40*1024*1024 {
			return nil
		}
		count++
		mod := fi.ModTime().UnixNano()
		sz := fi.Size()

		usageCacheMu.Lock()
		cached, ok := usageCache[p]
		usageCacheMu.Unlock()
		if ok && cached.modTime == mod && cached.size == sz {
			*out = append(*out, cached.events...)
			return nil
		}

		events := parser(p)
		usageCacheMu.Lock()
		if len(usageCache) > 2000 {
			usageCache = map[string]cachedLogEntry{}
		}
		usageCache[p] = cachedLogEntry{modTime: mod, size: sz, events: events}
		usageCacheMu.Unlock()
		*out = append(*out, events...)
		return nil
	})
	return count
}

func parseClaudeJSONL(path string) []usageEvent {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()

	var events []usageEvent
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.Contains(line, `"usage"`) {
			continue
		}
		var rec struct {
			Timestamp string `json:"timestamp"`
			Message   struct {
				Model string `json:"model"`
				Usage struct {
					InputTokens              int64 `json:"input_tokens"`
					OutputTokens             int64 `json:"output_tokens"`
					CacheCreationInputTokens int64 `json:"cache_creation_input_tokens"`
					CacheReadInputTokens     int64 `json:"cache_read_input_tokens"`
				} `json:"usage"`
			} `json:"message"`
		}
		if json.Unmarshal([]byte(line), &rec) != nil {
			continue
		}
		u := rec.Message.Usage
		if u.InputTokens+u.OutputTokens+u.CacheReadInputTokens+u.CacheCreationInputTokens == 0 {
			continue
		}
		ts := parseFlexTime(rec.Timestamp)
		model := rec.Message.Model
		if model == "" {
			model = "claude-unknown"
		}
		events = append(events, usageEvent{
			Timestamp:       ts,
			Source:          "claude",
			Model:           model,
			InputTokens:     u.InputTokens + u.CacheCreationInputTokens,
			OutputTokens:    u.OutputTokens,
			CacheReadTokens: u.CacheReadInputTokens,
		})
	}
	return events
}

func parseCodexJSONL(path string) []usageEvent {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()

	var events []usageEvent
	currentModel := "codex-unknown"
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var raw map[string]any
		if json.Unmarshal([]byte(line), &raw) != nil {
			continue
		}
		if payload, ok := raw["payload"].(map[string]any); ok {
			if m, ok := payload["model"].(string); ok && m != "" {
				currentModel = m
			}
			if info, ok := payload["info"].(map[string]any); ok {
				if last, ok := info["last_token_usage"].(map[string]any); ok {
					inTok := int64FromAny(last["input_tokens"])
					outTok := int64FromAny(last["output_tokens"])
					cacheTok := int64FromAny(last["cached_input_tokens"])
					if inTok+outTok+cacheTok > 0 {
						tsStr, _ := raw["timestamp"].(string)
						events = append(events, usageEvent{
							Timestamp:       parseFlexTime(tsStr),
							Source:          "codex",
							Model:           currentModel,
							InputTokens:     inTok,
							OutputTokens:    outTok,
							CacheReadTokens: cacheTok,
						})
					}
				}
			}
		}
	}
	return events
}

func parseGeminiChatJSON(path string) []usageEvent {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var doc struct {
		Messages []struct {
			Timestamp string `json:"timestamp"`
			Model     string `json:"model"`
			Tokens    struct {
				Input  int64 `json:"input"`
				Output int64 `json:"output"`
				Cached int64 `json:"cached"`
			} `json:"tokens"`
		} `json:"messages"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return nil
	}
	var events []usageEvent
	for _, m := range doc.Messages {
		if m.Tokens.Input+m.Tokens.Output+m.Tokens.Cached == 0 {
			continue
		}
		model := m.Model
		if model == "" {
			model = "gemini-2.5-pro"
		}
		events = append(events, usageEvent{
			Timestamp:       parseFlexTime(m.Timestamp),
			Source:          "gemini",
			Model:           model,
			InputTokens:     m.Tokens.Input,
			OutputTokens:    m.Tokens.Output,
			CacheReadTokens: m.Tokens.Cached,
		})
	}
	return events
}

func parseFlexTime(raw string) time.Time {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Now()
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t
	}
	return time.Now()
}

func int64FromAny(v any) int64 {
	switch n := v.(type) {
	case float64:
		return int64(n)
	case int64:
		return n
	default:
		return 0
	}
}

func estimateCostUSD(model string, input, output, cacheRead int64) float64 {
	m := strings.ToLower(model)
	inPrice, outPrice, cachePrice := 3.0, 15.0, 0.3 // default Claude Sonnet tier ($/1M)
	switch {
	case strings.Contains(m, "opus"):
		inPrice, outPrice, cachePrice = 15.0, 75.0, 1.5
	case strings.Contains(m, "haiku"):
		inPrice, outPrice, cachePrice = 0.8, 4.0, 0.08
	case strings.Contains(m, "gpt-5") || strings.Contains(m, "codex"):
		inPrice, outPrice, cachePrice = 2.0, 8.0, 0.5
	case strings.Contains(m, "o3") || strings.Contains(m, "o4"):
		inPrice, outPrice, cachePrice = 2.0, 8.0, 0.5
	case strings.Contains(m, "gemini-2.5-pro"):
		inPrice, outPrice, cachePrice = 1.25, 10.0, 0.31
	case strings.Contains(m, "flash"):
		inPrice, outPrice, cachePrice = 0.15, 0.6, 0.04
	case strings.Contains(m, "deepseek"):
		inPrice, outPrice, cachePrice = 0.27, 1.1, 0.07
	}
	return (float64(input)*inPrice + float64(output)*outPrice + float64(cacheRead)*cachePrice) / 1_000_000.0
}
