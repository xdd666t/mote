package aihub

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/core/persistence"
)

const (
	agOfficialPricingURL = "https://aistudio.google.com/docs/pricing"
	agPartnerPricingURL  = "https://cloud.google.com/model-garden/partner-models/pricing"
	agPricingVerifiedAt  = "2026-11-19"
	agFxCacheTTL         = 24 * time.Hour
	agDefaultCNYRate     = 6.7
)

type agCurrencyMeta struct {
	Code     string
	Symbol   string
	Decimals int
	Fallback float64
	Min      float64
	Max      float64
}

var agCurrencyCatalog = map[string]agCurrencyMeta{
	"USD": {Code: "USD", Symbol: "$", Decimals: 2, Fallback: 1.0, Min: 1.0, Max: 1.0},
	"CNY": {Code: "CNY", Symbol: "¥", Decimals: 2, Fallback: agDefaultCNYRate, Min: 3.0, Max: 15.0},
	"HKD": {Code: "HKD", Symbol: "HK$", Decimals: 2, Fallback: 7.8, Min: 4.0, Max: 16.0},
	"TWD": {Code: "TWD", Symbol: "NT$", Decimals: 2, Fallback: 32.5, Min: 15.0, Max: 65.0},
	"EUR": {Code: "EUR", Symbol: "€", Decimals: 2, Fallback: 0.92, Min: 0.4, Max: 2.5},
	"GBP": {Code: "GBP", Symbol: "£", Decimals: 2, Fallback: 0.79, Min: 0.35, Max: 2.0},
	"JPY": {Code: "JPY", Symbol: "¥", Decimals: 0, Fallback: 150.0, Min: 50.0, Max: 400.0},
	"KRW": {Code: "KRW", Symbol: "₩", Decimals: 0, Fallback: 1380.0, Min: 600.0, Max: 3500.0},
	"SGD": {Code: "SGD", Symbol: "S$", Decimals: 2, Fallback: 1.34, Min: 0.6, Max: 3.0},
}

var agFxSources = []string{
	"https://open.er-api.com/v6/latest/USD",
	"https://api.frankfurter.app/latest?from=USD&to=CNY,HKD,EUR,GBP,JPY,KRW,SGD",
}

func defaultAGPricingRates() []AGPricingRate {
	return []AGPricingRate{
		{
			Model: "gemini-4-carbon", Input: 2.0, Cache: 0.1, Output: 10.0,
			Until: "2026-12-01", NextInput: 4.0, NextCache: 0.2, NextOutput: 20.0,
			Source: agOfficialPricingURL, VerifiedAt: agPricingVerifiedAt,
		},
		{
			Model: "gemini-4-argon", Input: 2.0, Cache: 0.1, Output: 10.0,
			Until: "2026-12-01", NextInput: 4.0, NextCache: 0.2, NextOutput: 20.0,
			Source: agOfficialPricingURL, VerifiedAt: agPricingVerifiedAt,
		},
		{
			Model: "gemini-4-neon", Input: 3.0, Cache: 0.15, Output: 15.0,
			Source: agOfficialPricingURL, VerifiedAt: agPricingVerifiedAt,
		},
		{
			Model: "gemini-4-hydrogen", Input: 1.5, Cache: 0.075, Output: 7.5,
			Source: agOfficialPricingURL, VerifiedAt: agPricingVerifiedAt,
		},
		{
			Model: "claude-opus-5-5", Input: 4.0, Cache: 0.2, Output: 20.0,
			CacheWrite: 5.0, CacheWriteTTL: "5m",
			Source: agPartnerPricingURL, VerifiedAt: agPricingVerifiedAt,
		},
		{
			Model: "claude-sonnet-5-5", Input: 2.0, Cache: 0.1, Output: 10.0,
			CacheWrite: 2.5, CacheWriteTTL: "5m",
			Source: agPartnerPricingURL, VerifiedAt: agPricingVerifiedAt,
		},
		{
			Model: "claude-opus-4-6", Input: 5.0, Cache: 0.5, Output: 25.0,
			CacheWrite: 6.25, CacheWriteTTL: "5m",
			Source: agPartnerPricingURL, VerifiedAt: agPricingVerifiedAt,
		},
		{
			Model: "claude-sonnet-4-6", Input: 3.0, Cache: 0.3, Output: 15.0,
			CacheWrite: 3.75, CacheWriteTTL: "5m",
			Source: agPartnerPricingURL, VerifiedAt: agPricingVerifiedAt,
		},
	}
}

var (
	reParenStrip      = regexp.MustCompile(`\([^)]*\)`)
	reMultiSpace      = regexp.MustCompile(`\s+`)
	reClaudeVerDot    = regexp.MustCompile(`(claude-(?:opus|sonnet|haiku)-\d+)\.(\d+)`)
	reOrchClaude      = regexp.MustCompile(`(?i)claude[\s-]*(opus|sonnet|haiku)[\s-]*(\d+)[.-](\d+)`)
	reOrchGeminiFlash = regexp.MustCompile(`(?i)gemini[\s-]*(\d+(?:\.\d+)?)[\s-]*flash`)
	reModelEffort     = regexp.MustCompile(`(?i)\((low|medium|high|xhigh|extra\s+high|max|minimal|thinking)\)|[-_\s](low|medium|high|xhigh|extra\s+high|max|minimal)$`)
	reOrchModel       = regexp.MustCompile(`(?i)^orchestrator(?:\s*\(([^)]+)\)|\s+(.+))?$`)
	reGemini4Variant  = regexp.MustCompile(`(?i)(?:gemini[\s-]*4[\s-]*)?(neon|carbon|argon|hydrogen)$`)
	reTrailingEffort  = regexp.MustCompile(`-(low|medium|high|xhigh|extra-high|max|minimal)$`)
	reOfficialModelID = regexp.MustCompile(`(?i)id="(gemini-[^"]+)"`)
	rePriceDollar     = regexp.MustCompile(`\$([\d.]+)`)
	reFutureStart     = regexp.MustCompile(`(?i)starting ([A-Z][a-z]+ \d{1,2}, \d{4})`)
)

func agModelKey(label string) string {
	s := strings.ToLower(strings.TrimSpace(label))
	s = reParenStrip.ReplaceAllString(s, "")
	s = strings.TrimSpace(s)
	s = reMultiSpace.ReplaceAllString(s, "-")
	s = reClaudeVerDot.ReplaceAllString(s, "$1-$2")
	return s
}

func agModelIdentity(label string) string {
	raw := strings.TrimSpace(label)
	if raw == "" {
		return ""
	}
	if m := reOrchModel.FindStringSubmatch(raw); len(m) == 3 {
		tail := m[1]
		if tail == "" {
			tail = m[2]
		}
		tail = reParenStrip.ReplaceAllString(tail, "")
		tail = strings.TrimSpace(reModelEffort.ReplaceAllString(tail, ""))
		lowerTail := strings.ToLower(tail)
		if strings.Contains(lowerTail, "claude") {
			norm := reMultiSpace.ReplaceAllString(lowerTail, "-")
			norm = reClaudeVerDot.ReplaceAllString(norm, "$1-$2")
			return "orchestrator-" + norm
		}
		variant := ""
		if g4 := reGemini4Variant.FindStringSubmatch(lowerTail); len(g4) == 2 {
			variant = g4[1]
		} else {
			variant = reMultiSpace.ReplaceAllString(lowerTail, "-")
		}
		if variant == "" || variant == "carbon" {
			return "gemini-pro-orchestrator"
		}
		return "gemini-pro-orchestrator-" + variant
	}
	id := agModelKey(raw)
	id = reTrailingEffort.ReplaceAllString(id, "")
	return id
}

func agPricingKey(ev AGUsageEvent) string {
	raw := strings.TrimSpace(ev.Model)
	lower := strings.ToLower(raw)
	if strings.Contains(lower, "orchestrator") {
		if ev.Role == "execution" && strings.HasPrefix(lower, "orchestrator") {
			return "gemini-4-hydrogen"
		}
		if m := reOrchClaude.FindStringSubmatch(raw); len(m) == 4 {
			return fmt.Sprintf("claude-%s-%s-%s", strings.ToLower(m[1]), m[2], m[3])
		}
		if m := reOrchGeminiFlash.FindStringSubmatch(raw); len(m) == 2 {
			return fmt.Sprintf("gemini-%s-flash", m[1])
		}
		switch {
		case strings.Contains(lower, "hydrogen"):
			return "gemini-4-hydrogen"
		case strings.Contains(lower, "neon"):
			return "gemini-4-neon"
		case strings.Contains(lower, "argon"):
			return "gemini-4-argon"
		case strings.Contains(lower, "carbon"):
			return "gemini-4-carbon"
		case ev.Role == "execution":
			return "gemini-4-hydrogen"
		default:
			return "gemini-4-carbon"
		}
	}
	return agModelKey(raw)
}

type agResolvedRate struct {
	Input  float64
	Cache  float64
	Output float64
}

func resolveAGActiveRate(ev AGUsageEvent, rates []AGPricingRate, pricingMode string) (agResolvedRate, bool) {
	if len(rates) == 0 {
		return agResolvedRate{}, false
	}
	key := agPricingKey(ev)
	if key == "" {
		return agResolvedRate{}, false
	}
	var matched *AGPricingRate
	for i := range rates {
		if rates[i].Model == key {
			matched = &rates[i]
			break
		}
	}
	if matched == nil {
		for i := range rates {
			cand := rates[i].Model
			if strings.HasPrefix(key, cand+"-") && (matched == nil || len(cand) > len(matched.Model)) {
				matched = &rates[i]
			}
		}
	}
	if matched == nil {
		return agResolvedRate{}, false
	}
	hasScheduled := matched.Until != "" && (matched.NextInput > 0 || matched.NextOutput > 0)
	if pricingMode == "standard" && hasScheduled {
		return agResolvedRate{Input: matched.NextInput, Cache: matched.NextCache, Output: matched.NextOutput}, true
	}
	if hasScheduled {
		day := time.Now().UTC().Format("2006-01-02")
		if ev.TimestampMs > 0 {
			day = time.UnixMilli(ev.TimestampMs).UTC().Format("2006-01-02")
		}
		if day >= matched.Until {
			return agResolvedRate{Input: matched.NextInput, Cache: matched.NextCache, Output: matched.NextOutput}, true
		}
	}
	return agResolvedRate{Input: matched.Input, Cache: matched.Cache, Output: matched.Output}, true
}

func estimateAGEventCost(ev AGUsageEvent, rates []AGPricingRate, pricingMode string) (float64, bool) {
	rate, ok := resolveAGActiveRate(ev, rates, pricingMode)
	if !ok {
		return 0, false
	}
	cost := (float64(ev.InputTokens)*rate.Input + float64(ev.CacheReadTokens)*rate.Cache + float64(ev.OutputTokens)*rate.Output) / 1e6
	if math.IsNaN(cost) || math.IsInf(cost, 0) || cost < 0 {
		return 0, false
	}
	return cost, true
}

func estimateAGCacheSavings(events []AGUsageEvent, rates []AGPricingRate, pricingMode string) float64 {
	var total float64
	for _, ev := range events {
		if ev.CacheReadTokens <= 0 {
			continue
		}
		rate, ok := resolveAGActiveRate(ev, rates, pricingMode)
		if !ok {
			continue
		}
		delta := rate.Input - rate.Cache
		if delta > 0 {
			total += float64(ev.CacheReadTokens) * delta / 1e6
		}
	}
	return total
}

type agPricingDiskRecord struct {
	Rates     []AGPricingRate `json:"rates"`
	CheckedAt string          `json:"checkedAt"`
	Source    string          `json:"source"`
	Status    string          `json:"status"`
}

type agFxDiskRecord struct {
	Rates     map[string]float64 `json:"rates"`
	UpdatedAt int64              `json:"updatedAt"`
	Source    string             `json:"source"`
}

type agPricingStore struct {
	mu          sync.RWMutex
	dir         string
	rates       []AGPricingRate
	checkedAt   string
	source      string
	status      string
	fxRates     map[string]float64
	fxUpdatedAt int64
	fxSource    string
}

func newAGPricingStore(dir string) *agPricingStore {
	s := &agPricingStore{
		dir:       dir,
		rates:     defaultAGPricingRates(),
		checkedAt: agPricingVerifiedAt,
		source:    agOfficialPricingURL,
		status:    "snapshot",
		fxRates:   defaultAGFxRates(),
		fxSource:  "fallback",
	}
	s.loadFromDisk()
	return s
}

func defaultAGFxRates() map[string]float64 {
	out := make(map[string]float64, len(agCurrencyCatalog))
	for code, meta := range agCurrencyCatalog {
		out[code] = meta.Fallback
	}
	return out
}

func isValidAGFxRate(code string, val float64) bool {
	meta, ok := agCurrencyCatalog[code]
	if !ok {
		return false
	}
	return !math.IsNaN(val) && !math.IsInf(val, 0) && val > 0 && val >= meta.Min && val <= meta.Max
}

func (s *agPricingStore) loadFromDisk() {
	if s.dir == "" {
		return
	}
	if raw, err := readFileLimited(filepath.Join(s.dir, "pricing_v1.json"), 512*1024); err == nil {
		var rec agPricingDiskRecord
		if json.Unmarshal(raw, &rec) == nil && len(rec.Rates) > 0 {
			s.rates = mergeAGPricingWithDefaults(rec.Rates)
			if rec.CheckedAt != "" {
				s.checkedAt = rec.CheckedAt
			}
			if rec.Source != "" {
				s.source = rec.Source
			}
			if rec.Status != "" {
				s.status = rec.Status
			}
		}
	}
	if raw, err := readFileLimited(filepath.Join(s.dir, "fx_rates_v1.json"), 64*1024); err == nil {
		var rec agFxDiskRecord
		if json.Unmarshal(raw, &rec) == nil && len(rec.Rates) > 0 {
			for code, val := range rec.Rates {
				if isValidAGFxRate(code, val) {
					s.fxRates[code] = val
				}
			}
			s.fxUpdatedAt = rec.UpdatedAt
			if rec.Source != "" {
				s.fxSource = rec.Source
			}
		}
	}
}

func mergeAGPricingWithDefaults(loaded []AGPricingRate) []AGPricingRate {
	seen := make(map[string]struct{}, len(loaded))
	out := make([]AGPricingRate, 0, len(loaded)+8)
	for _, r := range loaded {
		if strings.TrimSpace(r.Model) == "" {
			continue
		}
		seen[r.Model] = struct{}{}
		out = append(out, r)
	}
	for _, def := range defaultAGPricingRates() {
		if _, ok := seen[def.Model]; !ok {
			out = append(out, def)
		}
	}
	return out
}

func (s *agPricingStore) snapshot(currency, pricingMode string) AGPricingState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rates := append([]AGPricingRate(nil), s.rates...)
	fx := make(map[string]float64, len(s.fxRates))
	for k, v := range s.fxRates {
		fx[k] = v
	}
	return AGPricingState{
		Rates:       rates,
		CheckedAt:   s.checkedAt,
		Source:      s.source,
		Status:      s.status,
		Currency:    currency,
		PricingMode: pricingMode,
		FxRates:     fx,
		FxUpdatedAt: s.fxUpdatedAt,
		FxSource:    s.fxSource,
	}
}

func (s *agPricingStore) ratesCopy() []AGPricingRate {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]AGPricingRate(nil), s.rates...)
}

func (s *agPricingStore) fxRateFor(currency string) float64 {
	code := strings.ToUpper(strings.TrimSpace(currency))
	if code == "" || code == "USD" {
		return 1.0
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if val, ok := s.fxRates[code]; ok && isValidAGFxRate(code, val) {
		return val
	}
	if meta, ok := agCurrencyCatalog[code]; ok {
		return meta.Fallback
	}
	return 1.0
}

func (s *agPricingStore) refresh(ctx context.Context, client *http.Client, isolated bool) error {
	if isolated || client == nil {
		return nil
	}
	var firstErr error
	// 1. 尝试拉取官方 Gemini 定价 Markdown
	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, agOfficialPricingURL, nil)
	if err == nil {
		req.Header.Set("Accept", "text/markdown")
		resp, doErr := client.Do(req)
		if doErr == nil {
			raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
			resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				if parsed := parseOfficialAGPricingMarkdown(string(raw), time.Now().UTC().Format("2006-01-02")); len(parsed) > 0 {
					merged := mergeAGPricingWithDefaults(parsed)
					s.mu.Lock()
					s.rates = merged
					s.checkedAt = time.Now().UTC().Format(time.RFC3339)
					s.source = agOfficialPricingURL
					s.status = "live"
					rec := agPricingDiskRecord{Rates: merged, CheckedAt: s.checkedAt, Source: s.source, Status: s.status}
					s.mu.Unlock()
					if s.dir != "" {
						if b, mErr := json.Marshal(rec); mErr == nil {
							_ = persistence.AtomicWriteFile(filepath.Join(s.dir, "pricing_v1.json"), b, 0o600)
						}
					}
				}
			} else {
				firstErr = fmt.Errorf("官方价格拉取返回 HTTP %d", resp.StatusCode)
			}
		} else {
			firstErr = doErr
		}
	}
	cancel()

	// 2. 尝试刷新多币种实时汇率（失败不影响价格基准）
	for _, src := range agFxSources {
		fxCtx, fxCancel := context.WithTimeout(ctx, 6*time.Second)
		fReq, fErr := http.NewRequestWithContext(fxCtx, http.MethodGet, src, nil)
		if fErr != nil {
			fxCancel()
			continue
		}
		fReq.Header.Set("Accept", "application/json")
		resp, doErr := client.Do(fReq)
		if doErr != nil {
			fxCancel()
			continue
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
		resp.Body.Close()
		fxCancel()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			continue
		}
		var doc struct {
			Result string             `json:"result"`
			Rates  map[string]float64 `json:"rates"`
		}
		if json.Unmarshal(raw, &doc) != nil || len(doc.Rates) == 0 {
			continue
		}
		if doc.Result != "" && doc.Result != "success" {
			continue
		}
		updated := false
		s.mu.Lock()
		for code := range agCurrencyCatalog {
			if code == "USD" {
				s.fxRates[code] = 1.0
				continue
			}
			if val, ok := doc.Rates[code]; ok && isValidAGFxRate(code, val) {
				s.fxRates[code] = val
				updated = true
			}
		}
		if updated {
			s.fxUpdatedAt = time.Now().UnixMilli()
			s.fxSource = src
			rec := agFxDiskRecord{Rates: s.fxRates, UpdatedAt: s.fxUpdatedAt, Source: src}
			if s.dir != "" {
				if b, mErr := json.Marshal(rec); mErr == nil {
					_ = persistence.AtomicWriteFile(filepath.Join(s.dir, "fx_rates_v1.json"), b, 0o600)
				}
			}
		}
		s.mu.Unlock()
		if updated {
			firstErr = nil
			break
		}
	}
	return firstErr
}

func parseOfficialAGPricingMarkdown(markdown, verifiedDate string) []AGPricingRate {
	sections := strings.Split(markdown, "\n## ")
	if len(sections) <= 1 {
		return nil
	}
	var out []AGPricingRate
	for _, sec := range sections[1:] {
		mID := reOfficialModelID.FindStringSubmatch(sec)
		if len(mID) < 2 {
			continue
		}
		id := strings.ToLower(strings.TrimSpace(mID[1]))
		if strings.Contains(id, "image") || strings.Contains(id, "live") || strings.Contains(id, "tts") || strings.Contains(id, "embedding") || strings.Contains(id, "robotics") {
			continue
		}
		tabIdx := strings.Index(sec, `tab title="Standard"`)
		if tabIdx < 0 {
			continue
		}
		standard := sec[tabIdx:]
		if endIdx := strings.Index(standard, `{% /tab %}`); endIdx >= 0 {
			standard = standard[:endIdx]
		}
		extractPrices := func(label string) []float64 {
			re := regexp.MustCompile(`(?i)\* ` + regexp.QuoteMeta(label) + `[^\n]*\n`)
			loc := re.FindStringIndex(standard)
			if loc == nil {
				return nil
			}
			chunk := standard[loc[1]:]
			if sep := strings.Index(chunk, "\n---"); sep >= 0 {
				chunk = chunk[:sep]
			}
			matches := rePriceDollar.FindAllStringSubmatch(chunk, -1)
			vals := make([]float64, 0, len(matches))
			for _, m := range matches {
				if v, err := strconv.ParseFloat(m[1], 64); err == nil {
					vals = append(vals, v)
				}
			}
			return vals
		}
		inP := extractPrices("Input price")
		outP := extractPrices("Output price")
		cacheP := extractPrices("Context caching price")
		if len(inP) == 0 || len(outP) == 0 || len(cacheP) == 0 {
			continue
		}
		rate := AGPricingRate{
			Model:      id,
			Input:      inP[0],
			Output:     outP[0],
			Cache:      cacheP[0],
			Source:     agOfficialPricingURL,
			VerifiedAt: verifiedDate,
		}
		if fut := reFutureStart.FindStringSubmatch(standard); len(fut) == 2 && len(inP) > 1 && len(outP) > 1 && len(cacheP) > 1 {
			if t, err := time.Parse("January 2, 2006", fut[1]); err == nil {
				rate.Until = t.UTC().Format("2006-01-02")
				rate.NextInput = inP[1]
				rate.NextOutput = outP[1]
				rate.NextCache = cacheP[1]
			}
		}
		if rate.Until == "" && (len(inP) > 1 || len(outP) > 1 || len(cacheP) > 1) {
			continue
		}
		out = append(out, rate)
	}
	return out
}
