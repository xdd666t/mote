package codex

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"mote/backend/internal/ai/fingerprint"
	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/ai/usage"
	"mote/backend/internal/core/persistence"
)

// --- spi.InstanceCapable 实现 ---

func (p *Plugin) HostDataRoots() []string {
	roots := []string{p.codexHomeDir()}
	if p.svc.Host != nil && p.svc.Host.AppDataDir() != "" {
		roots = append(roots, filepath.Join(p.svc.Host.AppDataDir(), "Codex"))
	}
	return roots
}

func (p *Plugin) HostExtensionsDirs() []string { return nil }

func (p *Plugin) IsInstanceLocalStateReady(profileDir string) bool {
	return hostenv.FileExistsRegular(filepath.Join(profileDir, "auth.json"))
}

func (p *Plugin) PreflightInstance(_ context.Context, inst spi.ManagedInstance, acc *spi.StoredAccount) []spi.InstancePreflightCheck {
	var checks []spi.InstancePreflightCheck
	if acc != nil {
		pl := decodePayload(*acc)
		if err := validateSwitchPreconditions(*acc, pl); err != nil {
			checks = append(checks, spi.InstancePreflightCheck{Key: "codex_auth", Label: "Codex 账号状态", Status: "block", Message: err.Error()})
		}
	}
	return checks
}

func (p *Plugin) PrepareInstanceLaunch(_ context.Context, req spi.InstanceLaunchPrepReq) (spi.InstanceLaunchSpec, error) {
	p.syncSharedAssets(req.Instance.ProfileDir)
	if req.BoundAccount != nil && !req.UnboundBootstrap {
		pl := decodePayload(*req.BoundAccount)
		creds := p.openCredentials(*req.BoundAccount)
		payload, err := buildAuthPayload(pl, creds)
		if err != nil {
			return spi.InstanceLaunchSpec{}, err
		}
		authPath := filepath.Join(req.Instance.ProfileDir, "auth.json")
		merged := mergeAuthJSON(authPath, payload)
		enc, _ := json.MarshalIndent(merged, "", "  ")
		if err = persistence.AtomicWriteFile(authPath, append(enc, '\n'), 0o600); err != nil {
			return spi.InstanceLaunchSpec{}, err
		}
		if pl.AuthMode == "apikey" && (pl.APIBaseURL != "" || pl.APIModel != "") {
			_ = patchConfigTOML(filepath.Join(req.Instance.ProfileDir, "config.toml"), pl.APIBaseURL, pl.APIModel)
		}
	}

	env := append([]string{"CODEX_HOME=" + req.Instance.ProfileDir}, req.ProxyEnv...)
	if req.Instance.LaunchMode == "cli" {
		cmd := "codex"
		if len(req.ExtraArgs) > 0 {
			cmd += " " + strings.Join(req.ExtraArgs, " ")
		}
		return spi.InstanceLaunchSpec{
			UseTerminal:        true,
			TerminalCommand:    cmd,
			WorkDir:            req.Instance.WorkDir,
			ExtraEnv:           env,
			RemoveEnv:          req.ProxyRemoveEnv,
			SkipEditorPrefSync: true,
		}, nil
	}

	target := p.ResolveExecutable(req.CustomPaths)
	if target.ExePath == "" {
		return spi.InstanceLaunchSpec{}, errors.New("未找到 Codex Desktop 可执行文件，请在设置中配置路径或改用 CLI 启动模式")
	}
	appDataDir := filepath.Join(req.Instance.ProfileDir, "codex-app-data")
	_ = os.MkdirAll(appDataDir, 0o700)
	args := []string{"--user-data-dir=" + appDataDir}
	args = append(args, req.ProxyFlags...)
	args = append(args, req.ExtraArgs...)
	_ = fingerprint.ApplyInstanceEnvProxyFile(req.Instance.ProfileDir, req.EffectiveProxyURL, req.EffectiveProxy.BypassList, req.EffectiveProxy.Mode)
	return spi.InstanceLaunchSpec{
		ExePath:              target.ExePath,
		Args:                 args,
		WorkDir:              req.Instance.WorkDir,
		ExtraEnv:             env,
		RemoveEnv:            req.ProxyRemoveEnv,
		FingerprintTargetDir: appDataDir,
		SkipEditorPrefSync:   true,
	}, nil
}

func (p *Plugin) ReconcileInstanceWriteback(ctx context.Context, profileDir string, acc spi.StoredAccount) bool {
	pl := decodePayload(acc)
	if pl.AuthMode == "apikey" {
		return false
	}
	raw, err := os.ReadFile(filepath.Join(profileDir, "auth.json"))
	if err != nil || len(raw) == 0 {
		return false
	}
	var af authFile
	if json.Unmarshal(raw, &af) != nil || af.Tokens == nil || strings.TrimSpace(af.Tokens.AccessToken) == "" {
		return false
	}
	creds := p.openCredentials(acc)
	if !rawMatchesAccount(raw, acc, pl, creds) {
		return false
	}
	localAcc := strings.TrimSpace(af.Tokens.AccessToken)
	localRef := strings.TrimSpace(af.Tokens.RefreshToken)
	localID := strings.TrimSpace(af.Tokens.IDToken)
	if !shouldAdoptLocalSnapshot(localAcc, localRef, hostenv.ParseTimestampMs(af.LastRefresh)/1000, creds.AccessToken, creds.RefreshToken, pl.TokenUpdatedAt) {
		return false
	}
	creds.AccessToken = localAcc
	if localRef != "" {
		creds.RefreshToken = localRef
	}
	if localID != "" {
		creds.IDToken = localID
	}
	pl.TokenGeneration++
	pl.TokenUpdatedAt = time.Now().Unix()
	sealed := p.sealCredentials(creds)
	_, err = p.svc.Store.ApplyAccountMutation(ctx, acc.ID, spi.AccountMutation{
		CredentialsSealed: &sealed, Payload: hostenv.MustMarshalJSON(pl),
	})
	return err == nil
}

func (p *Plugin) syncSharedAssets(profileDir string) {
	defHome := p.codexHomeDir()
	if strings.EqualFold(filepath.Clean(defHome), filepath.Clean(profileDir)) {
		return
	}
	for _, sub := range []string{"skills", "rules"} {
		src := filepath.Join(defHome, sub)
		if st, err := os.Stat(src); err == nil && st.IsDir() {
			_ = hostenv.CopyDirIfMissing(src, filepath.Join(profileDir, sub))
		}
	}
	agentsSrc := filepath.Join(defHome, "AGENTS.md")
	agentsDst := filepath.Join(profileDir, "AGENTS.md")
	if hostenv.FileExistsRegular(agentsSrc) && !hostenv.FileExistsRegular(agentsDst) {
		_ = hostenv.CopyFileSimple(agentsSrc, agentsDst)
	}
}

// --- spi.UsageCapable 实现（增量 rollout JSONL 扫描器 + 5h/7d EWMA 校准）---

func (p *Plugin) UsageCapabilities() spi.UsageCapabilities {
	return spi.UsageCapabilities{
		Platform:            PlatformID,
		Mode:                "token_full",
		SourceKind:          "local",
		SourceLabel:         "本机 ~/.codex/sessions & WSL JSONL",
		HasCacheMetrics:     true,
		HasLatencyMetrics:   false,
		HasErrorEvents:      true,
		HasBucketPrediction: true,
		HasPricingTable:     true,
		HasSmartRefresh:     true,
		CanManualSync:       true,
		DataSourceHint:      "自动解析本机及 WSL 的 Codex rollout-*.jsonl，并按切号时间线精确归因多账号。",
	}
}

func (p *Plugin) PricingRates() []spi.PricingRate {
	return []spi.PricingRate{
		{Model: "gpt-5.3-codex", Input: 2.00, Cache: 0.20, Output: 12.00, Source: "openai", VerifiedAt: "2026-12-01"},
		{Model: "gpt-5.2-codex", Input: 1.75, Cache: 0.175, Output: 14.00, Source: "openai", VerifiedAt: "2026-12-01"},
		{Model: "gpt-5.1-codex", Input: 1.50, Cache: 0.15, Output: 10.00, Source: "openai", VerifiedAt: "2026-12-01"},
		{Model: "gpt-5-codex", Input: 1.25, Cache: 0.125, Output: 10.00, Source: "openai", VerifiedAt: "2026-12-01"},
		{Model: "codex-mini-latest", Input: 1.50, Cache: 0.375, Output: 6.00, Source: "openai", VerifiedAt: "2026-12-01"},
	}
}

func (p *Plugin) UsageAccountKey(acc spi.StoredAccount) string {
	pl := decodePayload(acc)
	return strings.ToLower(strings.TrimSpace(spi.NonEmptyOr(acc.Identity, spi.NonEmptyOr(pl.AccountID, acc.ID))))
}

func (p *Plugin) ScanOrFetchEvents(ctx context.Context, req spi.UsageScanReq) (spi.UsageScanResult, error) {
	roots := []string{p.codexHomeDir()}
	if cfg := p.loadSettings(ctx); cfg.SyncWSL && cfg.WSLConfigDir != "" {
		roots = append(roots, cfg.WSLConfigDir)
	}
	if p.scanner == nil {
		p.scanner = newRolloutScanner("")
	}
	events := p.scanner.Scan(ctx, roots, req.ForceReparseAll)
	for i := range events {
		if events[i].AccountEmail == "" && p.svc.Events != nil {
			events[i].AccountEmail = p.svc.Events.LookupUsageTimeline(PlatformID, events[i].TimestampMs)
		}
	}
	return spi.UsageScanResult{Events: events, FoundLocal: len(events) > 0, SyncStatus: "ok"}, nil
}

func (p *Plugin) BuildAccountUsageSummary(_ context.Context, acc spi.StoredAccount, events []spi.UsageEvent, rates []spi.PricingRate, pricingMode string, nowMs int64) spi.AccountUsageSummary {
	key := p.UsageAccountKey(acc)
	pl := decodePayload(acc)
	q := decodeQuota(acc)
	tier := strings.ToUpper(strings.TrimSpace(spi.NonEmptyOr(pl.PlanType, "FREE")))
	if pl.AuthMode == "apikey" {
		winStart := nowMs - 7*24*3600*1000
		st := usage.AggregateEventsForAccount(events, key, winStart, nowMs, rates, pricingMode, nil)
		return spi.AccountUsageSummary{
			AccountID: acc.ID, AccountKey: key, Email: acc.Identity, Tier: "API_KEY",
			WindowStatus: "fallback", WindowStartMs: winStart,
			RequestCount: st.RequestCount, SuccessCount: st.SuccessCount, ErrorCount: st.ErrorCount,
			TotalTokens: st.TotalTokens, InputTokens: st.InputTokens, CacheReadTokens: st.CacheReadTokens, OutputTokens: st.OutputTokens,
			CacheHitPercent: st.CacheHitPercent, CostUsd: st.CostUsd, CacheSavingsUsd: st.CacheSavingsUsd,
			MetricMode: "usd_spent_only", PeriodLabel: "近7天", PredictionSource: "prior", PredictionConfidence: "prior", SyncStatus: "ready",
		}
	}
	winSpan := int64(7 * 24 * 3600 * 1000)
	var resetAt int64
	isFull := false
	if q != nil {
		if q.WeeklyWindowMinutes > 0 {
			winSpan = q.WeeklyWindowMinutes * 60 * 1000
		}
		if q.WeeklyPresent {
			resetAt = q.WeeklyResetAt
			isFull = q.WeeklyPercentage >= 100
		}
	}
	win := usage.ResolveResetWindow(resetAt, winSpan, nowMs, isFull, acc.LastRefreshedAt)
	st := usage.AggregateEventsForAccount(events, key, win.StartMs, nowMs, rates, pricingMode, nil)
	sum := spi.AccountUsageSummary{
		AccountID: acc.ID, AccountKey: key, Email: acc.Identity, Tier: tier,
		WindowStatus: win.Status, WindowStartMs: win.StartMs, WindowResetMs: win.ResetMs,
		RequestCount: st.RequestCount, SuccessCount: st.SuccessCount, ErrorCount: st.ErrorCount,
		TotalTokens: st.TotalTokens, InputTokens: st.InputTokens, CacheReadTokens: st.CacheReadTokens, OutputTokens: st.OutputTokens,
		CacheHitPercent: st.CacheHitPercent, CostUsd: st.CostUsd, CacheSavingsUsd: st.CacheSavingsUsd,
		MetricMode: "usd_budget", PeriodLabel: "周额", SyncStatus: "ready",
	}

	if q != nil && p.calibrator != nil {
		matchAcc := func(ev spi.UsageEvent) bool { return strings.EqualFold(ev.AccountEmail, key) }
		if q.HourlyPresent {
			winMs := int64(5 * 3600 * 1000)
			if q.HourlyWindowMinutes > 0 {
				winMs = q.HourlyWindowMinutes * 60 * 1000
			}
			cycStart := nowMs - winMs
			if q.HourlyResetAt > nowMs {
				cycStart = q.HourlyResetAt - winMs
			}
			cCost, cTok, cReqs, cUnp := usage.SumEventsWindow(events, matchAcc, nil, cycStart, nowMs, rates, pricingMode)
			rPct := codexRemoteAnchorPct(q.HourlyPercentage, q.HourlyRemotePercentage, q.HourlyLive)
			b := p.calibrator.EstimateOnly(usage.QuotaBucketInput{
				HistoryID: "codex:5h:" + key, BucketKey: "5h", PoolKey: "codex", Period: "5h", Label: "5 小时窗口",
				RemainingFraction: float64(rPct) / 100.0, ResetTimeMs: q.HourlyResetAt, WindowMs: winMs,
				PriorBudgetUsd: codexPriorBudgetUsd(pl.PlanType, "5h"),
			}, cCost, cTok, cReqs, cUnp, nowMs)
			b.Live = q.HourlyLive
			if q.HourlyLive != nil && q.HourlyLive.Projected {
				b.RemainingFraction = float64(hostenv.ClampQuotaInt(q.HourlyPercentage)) / 100.0
				b.RemainingUsd = math.Round(b.PredictedTotalUsd*b.RemainingFraction*100) / 100
			}
			sum.Buckets = append(sum.Buckets, b)
			sum.Predicted5hUsd = b.PredictedTotalUsd
		}
		if q.WeeklyPresent {
			winMs := int64(7 * 24 * 3600 * 1000)
			if q.WeeklyWindowMinutes > 0 {
				winMs = q.WeeklyWindowMinutes * 60 * 1000
			}
			cycStart := nowMs - winMs
			if q.WeeklyResetAt > nowMs {
				cycStart = q.WeeklyResetAt - winMs
			}
			cCost, cTok, cReqs, cUnp := usage.SumEventsWindow(events, matchAcc, nil, cycStart, nowMs, rates, pricingMode)
			rPct := codexRemoteAnchorPct(q.WeeklyPercentage, q.WeeklyRemotePercentage, q.WeeklyLive)
			b := p.calibrator.EstimateOnly(usage.QuotaBucketInput{
				HistoryID: "codex:7d:" + key, BucketKey: "7d", PoolKey: "codex", Period: "weekly", Label: "7 天窗口",
				RemainingFraction: float64(rPct) / 100.0, ResetTimeMs: q.WeeklyResetAt, WindowMs: winMs,
				PriorBudgetUsd: codexPriorBudgetUsd(pl.PlanType, "weekly"),
			}, cCost, cTok, cReqs, cUnp, nowMs)
			b.Live = q.WeeklyLive
			if q.WeeklyLive != nil && q.WeeklyLive.Projected {
				b.RemainingFraction = float64(hostenv.ClampQuotaInt(q.WeeklyPercentage)) / 100.0
				b.RemainingUsd = math.Round(b.PredictedTotalUsd*b.RemainingFraction*100) / 100
			}
			sum.Buckets = append(sum.Buckets, b)
			sum.PredictedWeeklyUsd = b.PredictedTotalUsd
			sum.RemainingWeeklyUsd = b.RemainingUsd
			sum.PredictionSource = b.Source
			sum.PredictionConfidence = b.Confidence
		}
	}
	return sum
}

func (p *Plugin) CreditsLedger(_ context.Context, _ string) []spi.CreditsDeltaEntry { return nil }

// --- 增量 Rollout JSONL 扫描器 ---

type cachedRolloutFile struct {
	Stamp  string           `json:"stamp"`
	Events []spi.UsageEvent `json:"events"`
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
	if raw, err := json.Marshal(s.files); err == nil {
		_ = persistence.AtomicWriteFile(s.cachePath, raw, 0o600)
	}
}

func (s *rolloutScanner) Scan(ctx context.Context, roots []string, force bool) []spi.UsageEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	unique := make(map[string]spi.UsageEvent)
	seenKeys := make(map[string]struct{})
	dirty := false
	for _, root := range roots {
		if strings.TrimSpace(root) == "" {
			continue
		}
		for _, sub := range []string{"sessions", "archived_sessions"} {
			dir := filepath.Join(root, sub)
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
				var evs []spi.UsageEvent
				if c, ok := s.files[key]; ok && !force && c.Stamp == stamp {
					evs = c.Events
				} else {
					evs = parseRolloutJSONL(path)
					s.files[key] = cachedRolloutFile{Stamp: stamp, Events: evs}
					dirty = true
				}
				for _, ev := range evs {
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

type tokTuple struct{ Input, Cached, Output, Reasoning, Total int64 }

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
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	convID := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	projPath, projName, src, curModel := "", "", "", ""
	var prevTot tokTuple
	hasPrev := false
	stepIdx, lineNo := 0, 0
	var events []spi.UsageEvent
	r := bufio.NewReaderSize(f, 64*1024)
	for {
		line, rErr := readBoundedLine(r, 8<<20)
		if len(line) > 0 {
			lineNo++
			trimmed := bytes.TrimSpace(line)
			if len(trimmed) > 0 && trimmed[0] == '{' {
				var doc map[string]any
				if json.Unmarshal(trimmed, &doc) == nil {
					typ := hostenv.FirstString(doc, "type")
					tsMs := hostenv.ParseTimestampMs(doc["timestamp"])
					pl, _ := doc["payload"].(map[string]any)
					if pl == nil {
						pl = doc
					}
					switch typ {
					case "session_meta":
						convID = spi.NonEmptyOr(hostenv.FirstString(pl, "id", "session_id"), convID)
						if cwd := hostenv.FirstString(pl, "cwd", "workspace"); cwd != "" {
							projPath, projName = cwd, filepath.Base(filepath.Clean(cwd))
						}
						src = spi.NonEmptyOr(hostenv.FirstString(pl, "source", "originator"), src)
						curModel = spi.NonEmptyOr(hostenv.FirstString(pl, "model"), curModel)
					case "turn_context":
						curModel = spi.NonEmptyOr(hostenv.FirstString(pl, "model"), curModel)
					case "event_msg":
						pType := hostenv.FirstString(pl, "type")
						if pType == "token_count" {
							info, _ := pl["info"].(map[string]any)
							if info == nil {
								break
							}
							curModel = spi.NonEmptyOr(hostenv.FirstString(info, "model"), curModel)
							lastM, _ := info["last_token_usage"].(map[string]any)
							totM, _ := info["total_token_usage"].(map[string]any)
							lastT, hasLast := extractTokTuple(lastM)
							totT, hasTot := extractTokTuple(totM)
							var delta tokTuple
							okDelta := false
							if hasTot {
								if hasPrev {
									if totT == prevTot {
										break
									}
									if totT.Input >= prevTot.Input && totT.Output >= prevTot.Output {
										delta = tokTuple{Input: totT.Input - prevTot.Input, Cached: max(0, totT.Cached-prevTot.Cached), Output: totT.Output - prevTot.Output, Reasoning: max(0, totT.Reasoning-prevTot.Reasoning)}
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
								prevTot, hasPrev = totT, true
							} else if hasLast {
								delta, okDelta = lastT, true
							}
							if !okDelta || (delta.Input == 0 && delta.Cached == 0 && delta.Output == 0) {
								break
							}
							uncached := max(0, delta.Input-delta.Cached)
							totIn := uncached + delta.Cached
							var hit *float64
							if totIn > 0 {
								v := round1(float64(delta.Cached) / float64(totIn) * 100.0)
								hit = &v
							}
							stepIdx++
							events = append(events, spi.UsageEvent{
								ID: fmt.Sprintf("codex:%s:%d:%d", convID, tsMs, lineNo), ConversationID: convID, StepIndex: stepIdx,
								ProjectName: projName, ProjectPath: projPath, TimestampMs: tsMs, Model: spi.NonEmptyOr(curModel, "gpt-5-codex"),
								Role: src, Kind: src, InputTokens: uncached, CacheReadTokens: delta.Cached, OutputTokens: delta.Output,
								ThinkingTokens: delta.Reasoning, CacheHitPercent: hit, Status: "success",
							})
						} else if pType == "error" || pType == "turn_aborted" {
							if msg := hostenv.FirstString(pl, "message", "error", "reason"); msg != "" {
								stepIdx++
								events = append(events, spi.UsageEvent{
									ID: fmt.Sprintf("codex:err:%s:%d:%d", convID, tsMs, lineNo), ConversationID: convID, StepIndex: stepIdx,
									ProjectName: projName, ProjectPath: projPath, TimestampMs: tsMs, Model: spi.NonEmptyOr(curModel, "gpt-5-codex"),
									Role: src, Kind: pType, Status: "error", Error: msg,
								})
							}
						}
					}
				}
			}
		}
		if rErr == io.EOF || rErr != nil {
			break
		}
	}
	return events
}

func readBoundedLine(r *bufio.Reader, maxBytes int) ([]byte, error) {
	var buf []byte
	over := false
	for {
		chunk, isPrefix, err := r.ReadLine()
		if !over {
			if len(buf)+len(chunk) > maxBytes {
				over, buf = true, nil
			} else {
				buf = append(buf, chunk...)
			}
		}
		if err != nil {
			if over {
				return nil, err
			}
			return buf, err
		}
		if !isPrefix {
			if over {
				return nil, nil
			}
			return buf, nil
		}
	}
}
