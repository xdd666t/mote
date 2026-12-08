package usage

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/persistence"
)

const (
	standardPricingDate = "2026-12-01"
	fxRefreshURL        = "https://open.er-api.com/v6/latest/USD"
	fxFallbackURL       = "https://api.frankfurter.app/latest?from=USD&to=CNY,HKD,EUR,GBP,JPY,KRW,SGD"
)

var (
	reParenStrip     = regexp.MustCompile(`\s*\([^)]*\)`)
	reMultiSpace     = regexp.MustCompile(`[\s/]+`)
	reTrailingEffort = regexp.MustCompile(`-(?:high|medium|low|minimal|xhigh)$`)
	reDateSuffix     = regexp.MustCompile(`-(?:20\d{2}[-]?\d{2}[-]?\d{2}|\d{8})$`)
	reClaudeVerDot   = regexp.MustCompile(`(\d+)\.(\d+)`)

	normModelCache      sync.Map
	normModelCacheCount atomic.Int32
)

const maxNormModelCacheEntries = 4096

// ResolvedRate 表示经模型归一化与促销期解析后的单次计费费率（USD / 1M tokens）。
type ResolvedRate struct {
	Input  float64
	Cache  float64
	Output float64
}

// DefaultStandardLLMRates 提供跨供应商通用的参考模型单价表（USD / 1M tokens），零平台硬编码。
func DefaultStandardLLMRates() []spi.PricingRate {
	return []spi.PricingRate{
		{Model: "gpt-5.4", Input: 2.50, Cache: 0.25, Output: 15.00, Source: "reference", VerifiedAt: standardPricingDate},
		{Model: "gpt-5", Input: 1.25, Cache: 0.125, Output: 10.00, Source: "reference", VerifiedAt: standardPricingDate},
		{Model: "gpt-5-mini", Input: 0.25, Cache: 0.025, Output: 2.00, Source: "reference", VerifiedAt: standardPricingDate},
		{Model: "gpt-5-nano", Input: 0.05, Cache: 0.005, Output: 0.40, Source: "reference", VerifiedAt: standardPricingDate},
		{Model: "o3", Input: 2.00, Cache: 0.50, Output: 8.00, Source: "reference", VerifiedAt: standardPricingDate},
		{Model: "o4-mini", Input: 1.10, Cache: 0.275, Output: 4.40, Source: "reference", VerifiedAt: standardPricingDate},
		{Model: "gpt-4.1", Input: 2.00, Cache: 0.50, Output: 8.00, Source: "reference", VerifiedAt: standardPricingDate},
		{Model: "gpt-4.1-mini", Input: 0.40, Cache: 0.10, Output: 1.60, Source: "reference", VerifiedAt: standardPricingDate},
		{Model: "gpt-4o", Input: 2.50, Cache: 1.25, Output: 10.00, Source: "reference", VerifiedAt: standardPricingDate},

		{Model: "claude-opus-4-6", Input: 5.00, Cache: 0.50, Output: 25.00, CacheWrite: 6.25, CacheWriteTTL: "5m", Source: "reference", VerifiedAt: standardPricingDate},
		{Model: "claude-sonnet-4-6", Input: 3.00, Cache: 0.30, Output: 15.00, CacheWrite: 3.75, CacheWriteTTL: "5m", Source: "reference", VerifiedAt: standardPricingDate},
		{Model: "claude-opus-4-5", Input: 5.00, Cache: 0.50, Output: 25.00, CacheWrite: 6.25, CacheWriteTTL: "5m", Source: "reference", VerifiedAt: standardPricingDate},
		{Model: "claude-sonnet-4-5", Input: 3.00, Cache: 0.30, Output: 15.00, CacheWrite: 3.75, CacheWriteTTL: "5m", Source: "reference", VerifiedAt: standardPricingDate},
		{Model: "claude-opus-4", Input: 15.00, Cache: 1.50, Output: 75.00, CacheWrite: 18.75, CacheWriteTTL: "5m", Source: "reference", VerifiedAt: standardPricingDate},
		{Model: "claude-sonnet-4", Input: 3.00, Cache: 0.30, Output: 15.00, CacheWrite: 3.75, CacheWriteTTL: "5m", Source: "reference", VerifiedAt: standardPricingDate},
		{Model: "claude-haiku-4-5", Input: 1.00, Cache: 0.10, Output: 5.00, CacheWrite: 1.25, CacheWriteTTL: "5m", Source: "reference", VerifiedAt: standardPricingDate},
		{Model: "claude-3-7-sonnet", Input: 3.00, Cache: 0.30, Output: 15.00, Source: "reference", VerifiedAt: standardPricingDate},
		{Model: "claude-3-5-sonnet", Input: 3.00, Cache: 0.30, Output: 15.00, Source: "reference", VerifiedAt: standardPricingDate},

		{Model: "gemini-3-pro", Input: 2.00, Cache: 0.20, Output: 12.00, Source: "reference", VerifiedAt: standardPricingDate},
		{Model: "gemini-2.5-pro", Input: 1.25, Cache: 0.31, Output: 10.00, Source: "reference", VerifiedAt: standardPricingDate},
		{Model: "gemini-2.5-flash", Input: 0.30, Cache: 0.075, Output: 2.50, Source: "reference", VerifiedAt: standardPricingDate},

		{Model: "deepseek-v4", Input: 0.40, Cache: 0.04, Output: 1.60, Source: "reference", VerifiedAt: standardPricingDate},
		{Model: "deepseek-v3", Input: 0.28, Cache: 0.028, Output: 0.42, Source: "reference", VerifiedAt: standardPricingDate},
		{Model: "deepseek-r1", Input: 0.55, Cache: 0.14, Output: 2.19, Source: "reference", VerifiedAt: standardPricingDate},
		{Model: "deepseek-chat", Input: 0.28, Cache: 0.028, Output: 0.42, Source: "reference", VerifiedAt: standardPricingDate},
		{Model: "deepseek-reasoner", Input: 0.55, Cache: 0.14, Output: 2.19, Source: "reference", VerifiedAt: standardPricingDate},
		{Model: "qwen3-coder", Input: 0.30, Cache: 0.06, Output: 1.20, Source: "reference", VerifiedAt: standardPricingDate},
		{Model: "qwen3-max", Input: 0.80, Cache: 0.16, Output: 3.20, Source: "reference", VerifiedAt: standardPricingDate},
		{Model: "qwen-max", Input: 0.80, Cache: 0.16, Output: 3.20, Source: "reference", VerifiedAt: standardPricingDate},
		{Model: "qwen-plus", Input: 0.25, Cache: 0.05, Output: 0.75, Source: "reference", VerifiedAt: standardPricingDate},
		{Model: "glm-5", Input: 0.60, Cache: 0.12, Output: 2.40, Source: "reference", VerifiedAt: standardPricingDate},
		{Model: "glm-4.7", Input: 0.40, Cache: 0.08, Output: 1.60, Source: "reference", VerifiedAt: standardPricingDate},
		{Model: "glm-4.5", Input: 0.35, Cache: 0.07, Output: 1.40, Source: "reference", VerifiedAt: standardPricingDate},
		{Model: "kimi-k2", Input: 0.60, Cache: 0.15, Output: 2.50, Source: "reference", VerifiedAt: standardPricingDate},
		{Model: "minimax-m2", Input: 0.30, Cache: 0.03, Output: 1.20, Source: "reference", VerifiedAt: standardPricingDate},
		{Model: "doubao-seed-code", Input: 0.30, Cache: 0.06, Output: 1.20, Source: "reference", VerifiedAt: standardPricingDate},
		{Model: "hunyuan-t1", Input: 0.35, Cache: 0.07, Output: 1.40, Source: "reference", VerifiedAt: standardPricingDate},
		{Model: "hunyuan-turbos", Input: 0.25, Cache: 0.05, Output: 0.90, Source: "reference", VerifiedAt: standardPricingDate},
		{Model: "auto", Input: 1.50, Cache: 0.15, Output: 7.50, Source: "weighted-estimate", VerifiedAt: standardPricingDate},
	}
}

// MergePricingRates 合并平台自定义费率与通用默认费率（平台声明优先）。
func MergePricingRates(primary, fallback []spi.PricingRate) []spi.PricingRate {
	out := make([]spi.PricingRate, 0, len(primary)+len(fallback))
	seen := make(map[string]struct{}, len(primary)+len(fallback))
	for _, r := range primary {
		k := strings.ToLower(strings.TrimSpace(r.Model))
		if k == "" {
			continue
		}
		if _, dup := seen[k]; !dup {
			seen[k] = struct{}{}
			out = append(out, r)
		}
	}
	for _, r := range fallback {
		k := strings.ToLower(strings.TrimSpace(r.Model))
		if k == "" {
			continue
		}
		if _, dup := seen[k]; !dup {
			seen[k] = struct{}{}
			out = append(out, r)
		}
	}
	return out
}

// NormalizeModelID 将不同渠道或命名规范的模型名称归一化为标准聚合键（内置有界并发缓存，避免热路径反复跑正则）。
func NormalizeModelID(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if cached, ok := normModelCache.Load(s); ok {
		return cached.(string)
	}
	orig := s
	if idx := strings.IndexByte(s, '/'); idx > 0 && idx < len(s)-1 {
		s = s[idx+1:]
	}
	s = reParenStrip.ReplaceAllString(s, "")
	s = strings.TrimSpace(strings.ToLower(s))
	s = strings.ReplaceAll(s, "_", "-")
	s = reMultiSpace.ReplaceAllString(s, "-")
	s = reTrailingEffort.ReplaceAllString(s, "")
	s = reDateSuffix.ReplaceAllString(s, "")
	s = strings.TrimSuffix(s, "-thinking")
	s = strings.TrimSuffix(s, "-max")
	s = strings.TrimSuffix(s, "-latest")
	if strings.HasPrefix(s, "claude-") {
		s = reClaudeVerDot.ReplaceAllString(s, "$1-$2")
		s = normalizeClaudeAltOrder(s)
	}
	if normModelCacheCount.Load() < maxNormModelCacheEntries {
		if _, loaded := normModelCache.LoadOrStore(orig, s); !loaded {
			normModelCacheCount.Add(1)
		}
	}
	return s
}

// RateMatcher 预构建费率表哈希与前缀索引，避免聚合数万条事件时逐条线性扫描费率切片。
type RateMatcher struct {
	exact    map[string]*spi.PricingRate
	prefixes []ratePrefixEntry
	autoRate *spi.PricingRate
	resolved sync.Map // map[string]*spi.PricingRate (nil stored as (*spi.PricingRate)(nil))
}

type ratePrefixEntry struct {
	lower string
	rate  *spi.PricingRate
}

func NewRateMatcher(rates []spi.PricingRate) *RateMatcher {
	rm := &RateMatcher{
		exact:    make(map[string]*spi.PricingRate, len(rates)),
		prefixes: make([]ratePrefixEntry, 0, len(rates)),
	}
	cp := append([]spi.PricingRate(nil), rates...)
	for i := range cp {
		low := strings.ToLower(cp[i].Model)
		if low == "" {
			continue
		}
		if _, dup := rm.exact[low]; !dup {
			rm.exact[low] = &cp[i]
		}
		if low == "auto" {
			if rm.autoRate == nil {
				rm.autoRate = &cp[i]
			}
			continue
		}
		rm.prefixes = append(rm.prefixes, ratePrefixEntry{lower: low, rate: &cp[i]})
	}
	return rm
}

func (m *RateMatcher) matchModel(rawModel string) *spi.PricingRate {
	if m == nil {
		return nil
	}
	key := NormalizeModelID(rawModel)
	if key == "" {
		return nil
	}
	if cached, ok := m.resolved.Load(key); ok {
		return cached.(*spi.PricingRate)
	}
	candidates := []string{key}
	if strings.Contains(key, ".") {
		candidates = append(candidates, strings.ReplaceAll(key, ".", "-"))
	} else if !strings.HasPrefix(key, "claude-") {
		parts := strings.Split(key, "-")
		if len(parts) >= 3 && isDigits(parts[1]) && isDigits(parts[2]) {
			dot := parts[0] + "-" + parts[1] + "." + parts[2]
			if len(parts) > 3 {
				dot += "-" + strings.Join(parts[3:], "-")
			}
			candidates = append(candidates, dot)
		}
	}
	var matched *spi.PricingRate
	for _, cand := range candidates {
		if r, ok := m.exact[cand]; ok {
			matched = r
			break
		}
	}
	if matched == nil {
		for _, cand := range candidates {
			for _, p := range m.prefixes {
				if strings.HasPrefix(cand, p.lower+"-") || (strings.HasPrefix(cand, p.lower) && len(p.lower) >= 5) {
					if matched == nil || len(p.lower) > len(matched.Model) {
						matched = p.rate
					}
				}
			}
		}
	}
	if matched == nil && (key == "auto" || strings.HasPrefix(key, "auto-") || key == "default" || key == "composer") {
		matched = m.autoRate
	}
	m.resolved.Store(key, matched)
	return matched
}

func (m *RateMatcher) Resolve(ev spi.UsageEvent, modelKeyOverride, pricingMode string) (ResolvedRate, bool) {
	rawModel := ev.Model
	if strings.TrimSpace(modelKeyOverride) != "" {
		rawModel = modelKeyOverride
	}
	matched := m.matchModel(rawModel)
	if matched == nil {
		return ResolvedRate{}, false
	}
	return applyPricingSchedule(matched, ev.TimestampMs, pricingMode), true
}

func applyPricingSchedule(matched *spi.PricingRate, tsMs int64, pricingMode string) ResolvedRate {
	hasScheduled := matched.Until != "" && (matched.NextInput > 0 || matched.NextOutput > 0)
	if pricingMode == "standard" && hasScheduled {
		return ResolvedRate{Input: matched.NextInput, Cache: matched.NextCache, Output: matched.NextOutput}
	}
	if hasScheduled {
		day := time.Now().UTC().Format("2006-01-02")
		if tsMs > 0 {
			day = time.UnixMilli(tsMs).UTC().Format("2006-01-02")
		}
		if day >= matched.Until {
			return ResolvedRate{Input: matched.NextInput, Cache: matched.NextCache, Output: matched.NextOutput}
		}
	}
	return ResolvedRate{Input: matched.Input, Cache: matched.Cache, Output: matched.Output}
}

func normalizeClaudeAltOrder(s string) string {
	parts := strings.Split(s, "-")
	if len(parts) == 4 && parts[0] == "claude" && isDigits(parts[1]) && isDigits(parts[2]) &&
		(parts[3] == "sonnet" || parts[3] == "opus" || parts[3] == "haiku") {
		return "claude-" + parts[3] + "-" + parts[1] + "-" + parts[2]
	}
	if len(parts) == 3 && parts[0] == "claude" && strings.Contains(parts[1], ".") &&
		(parts[2] == "sonnet" || parts[2] == "opus" || parts[2] == "haiku") {
		return "claude-" + parts[2] + "-" + strings.ReplaceAll(parts[1], ".", "-")
	}
	return s
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, ch := range s {
		if ch < '0' || ch > '9' {
			return false
		}
	}
	return true
}

func ResolveRate(ev spi.UsageEvent, rates []spi.PricingRate, pricingMode string) (ResolvedRate, bool) {
	return ResolveRateWithKey(ev, "", rates, pricingMode)
}

func ResolveRateWithKey(ev spi.UsageEvent, modelKeyOverride string, rates []spi.PricingRate, pricingMode string) (ResolvedRate, bool) {
	rawModel := ev.Model
	if strings.TrimSpace(modelKeyOverride) != "" {
		rawModel = modelKeyOverride
	}
	key := NormalizeModelID(rawModel)
	if key == "" || len(rates) == 0 {
		return ResolvedRate{}, false
	}
	candidates := []string{key}
	if strings.Contains(key, ".") {
		candidates = append(candidates, strings.ReplaceAll(key, ".", "-"))
	} else if !strings.HasPrefix(key, "claude-") {
		parts := strings.Split(key, "-")
		if len(parts) >= 3 && isDigits(parts[1]) && isDigits(parts[2]) {
			dot := parts[0] + "-" + parts[1] + "." + parts[2]
			if len(parts) > 3 {
				dot += "-" + strings.Join(parts[3:], "-")
			}
			candidates = append(candidates, dot)
		}
	}

	var matched *spi.PricingRate
	for _, cand := range candidates {
		for i := range rates {
			if strings.ToLower(rates[i].Model) == cand {
				matched = &rates[i]
				break
			}
		}
		if matched != nil {
			break
		}
	}
	if matched == nil {
		for _, cand := range candidates {
			for i := range rates {
				rm := strings.ToLower(rates[i].Model)
				if rm == "auto" {
					continue
				}
				if strings.HasPrefix(cand, rm+"-") || (strings.HasPrefix(cand, rm) && len(rm) >= 5) {
					if matched == nil || len(rm) > len(matched.Model) {
						matched = &rates[i]
					}
				}
			}
		}
	}
	if matched == nil && (key == "auto" || strings.HasPrefix(key, "auto-") || key == "default" || key == "composer") {
		for i := range rates {
			if strings.ToLower(rates[i].Model) == "auto" {
				matched = &rates[i]
				break
			}
		}
	}
	if matched == nil {
		return ResolvedRate{}, false
	}
	hasScheduled := matched.Until != "" && (matched.NextInput > 0 || matched.NextOutput > 0)
	if pricingMode == "standard" && hasScheduled {
		return ResolvedRate{Input: matched.NextInput, Cache: matched.NextCache, Output: matched.NextOutput}, true
	}
	if hasScheduled {
		day := time.Now().UTC().Format("2006-01-02")
		if ev.TimestampMs > 0 {
			day = time.UnixMilli(ev.TimestampMs).UTC().Format("2006-01-02")
		}
		if day >= matched.Until {
			return ResolvedRate{Input: matched.NextInput, Cache: matched.NextCache, Output: matched.NextOutput}, true
		}
	}
	return ResolvedRate{Input: matched.Input, Cache: matched.Cache, Output: matched.Output}, true
}

func EstimateEventCost(ev spi.UsageEvent, rates []spi.PricingRate, pricingMode string) (float64, bool) {
	return EstimateEventCostWithKey(ev, "", rates, pricingMode)
}

func EstimateEventCostWithKey(ev spi.UsageEvent, modelKeyOverride string, rates []spi.PricingRate, pricingMode string) (float64, bool) {
	if ev.CostUsd != nil && !math.IsNaN(*ev.CostUsd) && !math.IsInf(*ev.CostUsd, 0) && *ev.CostUsd > 0 {
		return *ev.CostUsd, true
	}
	rate, ok := ResolveRateWithKey(ev, modelKeyOverride, rates, pricingMode)
	if !ok {
		return 0, false
	}
	cost := (float64(ev.InputTokens)*rate.Input + float64(ev.CacheReadTokens)*rate.Cache + float64(ev.OutputTokens)*rate.Output) / 1e6
	if math.IsNaN(cost) || math.IsInf(cost, 0) || cost < 0 {
		return 0, false
	}
	return cost, true
}

func EstimateCacheSavings(events []spi.UsageEvent, rates []spi.PricingRate, pricingMode string) float64 {
	return EstimateCacheSavingsWithKey(events, rates, pricingMode, nil)
}

func EstimateCacheSavingsWithKey(events []spi.UsageEvent, rates []spi.PricingRate, pricingMode string, keyResolver func(spi.UsageEvent) string) float64 {
	if len(events) == 0 || len(rates) == 0 {
		return 0
	}
	matcher := NewRateMatcher(rates)
	var total float64
	for _, ev := range events {
		if ev.CacheReadTokens <= 0 {
			continue
		}
		override := ""
		if keyResolver != nil {
			override = keyResolver(ev)
		}
		rate, ok := matcher.Resolve(ev, override, pricingMode)
		if !ok {
			continue
		}
		if delta := rate.Input - rate.Cache; delta > 0 {
			total += float64(ev.CacheReadTokens) * delta / 1e6
		}
	}
	return total
}

// --- 汇率缓存与联网刷新 ---

type fxDiskRecord struct {
	Rates     map[string]float64 `json:"rates"`
	UpdatedAt int64              `json:"updatedAt"`
	Source    string             `json:"source"`
}

type FXStore struct {
	mu        sync.RWMutex
	path      string
	rates     map[string]float64
	updatedAt int64
	source    string
}

func NewFXStore(cacheDir string) *FXStore {
	p := ""
	if strings.TrimSpace(cacheDir) != "" {
		p = filepath.Join(cacheDir, "ai_fx_rates_v1.json")
	}
	s := &FXStore{
		path:   p,
		rates:  defaultFxRates(),
		source: "builtin",
	}
	s.load()
	return s
}

func defaultFxRates() map[string]float64 {
	out := make(map[string]float64, len(spi.CurrencyCatalog))
	for code, meta := range spi.CurrencyCatalog {
		out[code] = meta.Fallback
	}
	return out
}

func (s *FXStore) load() {
	if s.path == "" {
		return
	}
	raw, err := os.ReadFile(s.path)
	if err != nil {
		return
	}
	var rec fxDiskRecord
	if json.Unmarshal(raw, &rec) == nil && len(rec.Rates) > 0 {
		for code, v := range rec.Rates {
			if meta, ok := spi.CurrencyCatalog[code]; ok && v >= meta.Min && v <= meta.Max {
				s.rates[code] = v
			}
		}
		s.updatedAt = rec.UpdatedAt
		s.source = spi.NonEmptyOr(rec.Source, "cache")
	}
}

func (s *FXStore) RateFor(currency string) float64 {
	code := strings.ToUpper(strings.TrimSpace(currency))
	s.mu.RLock()
	defer s.mu.RUnlock()
	if v, ok := s.rates[code]; ok && v > 0 {
		return v
	}
	if meta, ok := spi.CurrencyCatalog[code]; ok {
		return meta.Fallback
	}
	return 1.0
}

func (s *FXStore) Snapshot() (map[string]float64, int64, string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cp := make(map[string]float64, len(s.rates))
	for k, v := range s.rates {
		cp[k] = v
	}
	return cp, s.updatedAt, s.source
}

func (s *FXStore) Refresh(ctx context.Context, client *http.Client) error {
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second}
	}
	sources := []struct {
		url   string
		label string
	}{
		{url: fxRefreshURL, label: "open.er-api.com"},
		{url: fxFallbackURL, label: "api.frankfurter.app"},
	}
	var lastErr error
	for _, src := range sources {
		reqCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, src.url, nil)
		if err != nil {
			cancel()
			lastErr = err
			continue
		}
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			cancel()
			lastErr = err
			continue
		}
		var payload struct {
			Result string             `json:"result"`
			Rates  map[string]float64 `json:"rates"`
		}
		decErr := json.NewDecoder(resp.Body).Decode(&payload)
		_ = resp.Body.Close()
		cancel()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 || decErr != nil || len(payload.Rates) == 0 {
			if decErr != nil {
				lastErr = decErr
			}
			continue
		}
		if payload.Result != "" && payload.Result != "success" {
			continue
		}
		updated := false
		s.mu.Lock()
		for code, meta := range spi.CurrencyCatalog {
			if code == "USD" {
				s.rates[code] = 1.0
				continue
			}
			if v, ok := payload.Rates[code]; ok && v >= meta.Min && v <= meta.Max {
				s.rates[code] = math.Round(v*10000) / 10000
				updated = true
			}
		}
		if updated {
			s.updatedAt = time.Now().UnixMilli()
			s.source = src.label
			if s.path != "" {
				_ = os.MkdirAll(filepath.Dir(s.path), 0o700)
				if b, mErr := json.Marshal(fxDiskRecord{Rates: s.rates, UpdatedAt: s.updatedAt, Source: s.source}); mErr == nil {
					_ = persistence.AtomicWriteFile(s.path, b, 0o600)
				}
			}
		}
		s.mu.Unlock()
		if updated {
			return nil
		}
	}
	return lastErr
}
