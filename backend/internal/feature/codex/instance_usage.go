package codex

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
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
	events := p.scanner.ScanWithBoundRoots(ctx, roots, p.boundInstanceRoots(ctx), req.ForceReparseAll)
	singleFallback := ""
	if p.svc.Store != nil {
		if accs, err := p.svc.Store.ListAccounts(ctx); err == nil && len(accs) == 1 {
			singleFallback = p.UsageAccountKey(accs[0])
		}
	}
	var manualMap map[string]string
	var lookupTimeline func(int64) string
	if p.svc.Events != nil {
		manualMap = p.svc.Events.ListManualAttributions(PlatformID)
		lookupTimeline = p.svc.Events.LookupUsageTimelineBatch(PlatformID)
	}
	for i := range events {
		if events[i].AccountEmail == "" {
			if len(manualMap) > 0 {
				if manual := manualMap[events[i].ConversationID]; manual != "" {
					events[i].AccountEmail = manual
				}
			}
			if events[i].AccountEmail == "" && lookupTimeline != nil {
				events[i].AccountEmail = lookupTimeline(events[i].TimestampMs)
			}
			if events[i].AccountEmail == "" && singleFallback != "" {
				events[i].AccountEmail = singleFallback
			}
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
		CacheHitPercent: st.CacheHitPercent, CostUsd: st.CostUsd, ObservedCostUsd: st.CostUsd, EstimatedTotalCostUsd: st.CostUsd,
		CacheSavingsUsd: st.CacheSavingsUsd,
		MetricMode: "usd_budget", PeriodLabel: "周额", SyncStatus: "ready",
	}

	if q != nil && p.calibrator != nil {
		anchorAt := q.UpdatedAt
		if anchorAt <= 0 || anchorAt > nowMs {
			anchorAt = acc.LastRefreshedAt
		}
		if anchorAt <= 0 || anchorAt > nowMs {
			anchorAt = nowMs
		}
		matchAcc := func(ev spi.UsageEvent) bool { return strings.EqualFold(ev.AccountEmail, key) }
		if q.HourlyPresent {
			winMs := int64(5 * 3600 * 1000)
			if q.HourlyWindowMinutes > 0 {
				winMs = q.HourlyWindowMinutes * 60 * 1000
			}
			cycStart := anchorAt - winMs
			if q.HourlyResetAt > anchorAt {
				cycStart = q.HourlyResetAt - winMs
			}
			cCost, cTok, cReqs, cUnp := usage.SumEventsWindow(events, matchAcc, nil, cycStart, anchorAt, rates, pricingMode)
			histTrunc := usage.HasUnattributedEventsWindow(events, nil, cycStart, anchorAt)
			rPct := codexRemoteAnchorPct(q.HourlyPercentage, q.HourlyRemotePercentage, q.HourlyLive)
			crossBud5h, crossSrc5h := resolveCodexCrossWindow(p.calibrator, key, pl.PlanType, "5h")
			b := p.calibrator.EstimateOnly(usage.QuotaBucketInput{
				HistoryID: "codex:5h:" + key, TierPoolKey: codexTierPoolKey(pl.PlanType, "5h"),
				BucketKey: "5h", PoolKey: "codex", Period: "5h", Label: "5 小时窗口",
				RemainingFraction: float64(rPct) / 100.0, ResetTimeMs: q.HourlyResetAt, WindowMs: winMs,
				PriorBudgetUsd: codexPriorBudgetUsd(pl.PlanType, "5h"), HistoryTruncated: histTrunc,
				CrossCheckBudgetUsd: crossBud5h, CrossCheckSource: crossSrc5h,
			}, cCost, cTok, cReqs, cUnp, anchorAt)
			if anchorAt < nowMs {
				nowStart := nowMs - winMs
				if q.HourlyResetAt > nowMs {
					nowStart = q.HourlyResetAt - winMs
				}
				nCost, nTok, nReqs, _ := usage.SumEventsWindow(events, matchAcc, nil, nowStart, nowMs, rates, pricingMode)
				b.ObservedCostUsd = math.Round(nCost*10000) / 10000
				b.ObservedTokens = nTok
				b.ObservedRequests = nReqs
				b.EstimatedTotalCostUsd = math.Round((nCost+b.EstimatedGapCostUsd)*100) / 100
			}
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
			cycStart := anchorAt - winMs
			if q.WeeklyResetAt > anchorAt {
				cycStart = q.WeeklyResetAt - winMs
			}
			cCost, cTok, cReqs, cUnp := usage.SumEventsWindow(events, matchAcc, nil, cycStart, anchorAt, rates, pricingMode)
			histTrunc := usage.HasUnattributedEventsWindow(events, nil, cycStart, anchorAt)
			rPct := codexRemoteAnchorPct(q.WeeklyPercentage, q.WeeklyRemotePercentage, q.WeeklyLive)
			crossBud7d, crossSrc7d := resolveCodexCrossWindow(p.calibrator, key, pl.PlanType, "weekly")
			b := p.calibrator.EstimateOnly(usage.QuotaBucketInput{
				HistoryID: "codex:7d:" + key, TierPoolKey: codexTierPoolKey(pl.PlanType, "weekly"),
				BucketKey: "7d", PoolKey: "codex", Period: "weekly", Label: "7 天窗口",
				RemainingFraction: float64(rPct) / 100.0, ResetTimeMs: q.WeeklyResetAt, WindowMs: winMs,
				PriorBudgetUsd: codexPriorBudgetUsd(pl.PlanType, "weekly"), HistoryTruncated: histTrunc,
				CrossCheckBudgetUsd: crossBud7d, CrossCheckSource: crossSrc7d,
			}, cCost, cTok, cReqs, cUnp, anchorAt)
			if anchorAt < nowMs {
				nowStart := nowMs - winMs
				if q.WeeklyResetAt > nowMs {
					nowStart = q.WeeklyResetAt - winMs
				}
				nCost, nTok, nReqs, _ := usage.SumEventsWindow(events, matchAcc, nil, nowStart, nowMs, rates, pricingMode)
				b.ObservedCostUsd = math.Round(nCost*10000) / 10000
				b.ObservedTokens = nTok
				b.ObservedRequests = nReqs
				b.EstimatedTotalCostUsd = math.Round((nCost+b.EstimatedGapCostUsd)*100) / 100
			}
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
			sum.BudgetScopeLabel = "7 天周额"
			sum.CalibrationNote = usage.FormatBucketCalibrationNote(b)
			if b.EstimatedGapCostUsd > 0 {
				sum.EstimatedGapCostUsd = b.EstimatedGapCostUsd
				sum.EstimatedTotalCostUsd = math.Round((st.CostUsd+b.EstimatedGapCostUsd)*100) / 100
				if sum.EstimatedTotalCostUsd > 0 {
					sum.GapRatioPct = math.Round((b.EstimatedGapCostUsd/sum.EstimatedTotalCostUsd*100)*10) / 10
				}
			}
			sum.HasRemoteGap = b.HasRemoteGap || b.EstimatedGapCostUsd > 0
		}
	}
	return sum
}

func (p *Plugin) CreditsLedger(_ context.Context, _ string) []spi.CreditsDeltaEntry { return nil }
