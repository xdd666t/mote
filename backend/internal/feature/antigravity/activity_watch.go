package antigravity

import (
	"context"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"time"

	"mote/backend/internal/ai/hostenv"
	"mote/backend/internal/ai/spi"
	"mote/backend/internal/ai/usage"
)

const (
	agYellowBandMarginPct      = 10
	agDirectMaxAnchorAgeMs     = 30 * 60 * 1000
	agDirectMaxDriftPct        = 2.0
	agPrewarmTokenLeadSec      = 20 * 60
	agShortBurnWindowMs        = 3 * 60 * 1000
	agUrgentRawRemainingPct    = 5.0
	agUrgentEtaToZeroSeconds   = 90
	agFastBurnThresholdPctMin  = 1.5
	agMaxDynamicCushionPct     = 10
)

// WatchTargets 声明 Antigravity 本地会话目录，供 OS 内核文件监听器零轮询监听。
func (p *Plugin) WatchTargets(ctx context.Context) []spi.WatchDirSpec {
	if p.scanner == nil {
		return nil
	}
	var out []spi.WatchDirSpec
	seen := make(map[string]struct{})
	addDir := func(base string) {
		convDir := filepath.Join(filepath.Clean(base), "conversations")
		k := strings.ToLower(convDir)
		if _, dup := seen[k]; dup {
			return
		}
		seen[k] = struct{}{}
		out = append(out, spi.WatchDirSpec{
			Dir:       convDir,
			Recursive: false,
			Suffixes:  []string{".db", ".db-wal"},
		})
	}
	for _, b := range p.boundInstanceScanDirs(ctx) {
		addDir(b.Dir)
	}
	for _, d := range p.scanner.dataDirs() {
		addDir(d)
	}
	return out
}

// OnLocalActivity 响应 OS 内核事件：仅对变更的 1-2 个活跃会话库执行 WHERE idx > ? 增量读取，并嗅探 429 与回合边界。
func (p *Plugin) OnLocalActivity(_ context.Context, changedPaths []string, nowMs int64) spi.LocalActivitySignal {
	sig := spi.LocalActivitySignal{ObservedAtMs: nowMs}
	if p.scanner == nil || len(changedPaths) == 0 {
		return sig
	}
	newEvs, turnActive, turnCompleted, errMsgs := p.scanner.IngestChangedPaths(changedPaths, nowMs)
	sig.UsageChanged = len(newEvs) > 0
	sig.TurnInProgress = turnActive
	sig.TurnCompleted = turnCompleted
	if sig.UsageChanged {
		p.liveCache.mu.Lock()
		p.liveCache.lastBuiltAt = time.Time{}
		p.liveCache.mu.Unlock()
		p.liveCache.bumpEpoch()
	}
	for _, m := range errMsgs {
		if !sig.RateLimitHit && spi.ContainsRateLimitSignal(m) {
			sig.RateLimitHit = true
			sig.RateLimitMsg = m
		}
		if !sig.AuthErrorHit && spi.ContainsAuthFailureSignal(m) {
			sig.AuthErrorHit = true
			sig.AuthErrorMsg = m
		}
	}
	return sig
}

// PrewarmCandidate 在黄区预警带提前刷新顺位备用号的临期 Google OAuth AccessToken，消除切号关键路径网络 RTT。
func (p *Plugin) PrewarmCandidate(ctx context.Context, acc spi.StoredAccount, nowMs int64) (spi.AccountMutation, bool, error) {
	pl := decodePayload(acc)
	creds := p.openCredentials(acc)
	if strings.TrimSpace(creds.RefreshToken) == "" {
		return spi.AccountMutation{}, false, fmt.Errorf("候选账号缺少 refresh_token")
	}
	nowSec := nowMs / 1000
	if strings.TrimSpace(creds.AccessToken) != "" && pl.TokenExpirySec > nowSec+agPrewarmTokenLeadSec {
		return spi.AccountMutation{}, false, nil
	}
	access, refresh, idTok, expSec, err := p.ensureFreshToken(ctx, acc, pl, creds)
	if err != nil {
		return spi.AccountMutation{}, false, err
	}
	pl.TokenExpirySec = expSec
	creds.AccessToken = access
	creds.RefreshToken = refresh
	if idTok != "" {
		creds.IDToken = idTok
	}
	sealed := p.sealCredentials(creds)
	return spi.AccountMutation{
		CredentialsSealed: &sealed,
		Payload:           hostenv.MustMarshalJSON(pl),
	}, true, nil
}

// InspectPreGuardState 输出黄区预警带、高置信红区 0-RTT 直切判定、归零紧急核验与当前消耗速率 ETA。
func (p *Plugin) InspectPreGuardState(ctx context.Context, acc spi.StoredAccount, nowMs int64) spi.PreGuardCheckResult {
	var res spi.PreGuardCheckResult
	cfg := p.loadSettings(ctx).AutoSwitch
	if !cfg.AutoSwitchEnabled && !cfg.AlertEnabled {
		return res
	}
	q := decodeQuota(acc)
	if q == nil || q.IsForbidden {
		return res
	}

	effList := computeEffectiveAntigravityBuckets(q, nowMs, false)
	acctKey := p.UsageAccountKey(acc)
	_, pricingMode := p.globalStrategyAndPricing(ctx)
	var acctDescEvents []spi.UsageEvent
	var rateMatcher *usage.RateMatcher
	if p.scanner != nil {
		idx, m := p.getLiveQuotaIndex(ctx, pricingMode)
		if idx != nil {
			acctDescEvents = idx.ByAccountDESC[normalizeAGAccountKey(acctKey)]
		}
		rateMatcher = m
	}

	for _, eb := range effList {
		b := eb.Bucket
		th, ok := resolveAGBucketGuardThreshold(b, cfg)
		if !ok {
			continue
		}
		// 1. 还原未经 FloorClampPct 钳制的真实预测余量，彻底修复 FloorClampPct=1% 导致 <=0% 紧急分支死代码（B2）。
		rawPct := float64(eb.Percentage)
		if b.Live != nil && b.Live.Projected {
			rawPct = math.Max(0, b.Live.AnchorFraction*100.0-b.Live.EstimatedDropPct)
		}

		// 2. 3 分钟滑窗短时燃速（消除长空闲锚点对平均燃速的稀释，B4），并取与锚点均速的较大值。
		var bucketRate float64
		if b.Live != nil && b.Live.Projected && b.Live.BudgetUsd > 0 && len(acctDescEvents) > 0 && rateMatcher != nil {
			pool := bucketPoolKey(b.Group, b.Key)
			if pool != "" {
				winStart := nowMs - agShortBurnWindowMs
				if b.Live.AnchorAtMs > winStart {
					winStart = b.Live.AnchorAtMs
				}
				if nowMs-winStart >= 15_000 {
					c3m, _, r3m, _ := p.measurePoolWindowDESC(acctDescEvents, pool, winStart, nowMs, rateMatcher, pricingMode)
					if r3m > 0 && c3m > 0 {
						spanMin := math.Max(0.5, float64(nowMs-winStart)/60_000.0)
						shortRate := ((c3m / b.Live.BudgetUsd) * 100.0) / spanMin
						if shortRate > bucketRate {
							bucketRate = shortRate
						}
					}
				}
			}
		}
		if b.Live != nil && b.Live.Projected && b.Live.AnchorAtMs > 0 && nowMs > b.Live.AnchorAtMs {
			elapsedMin := float64(nowMs-b.Live.AnchorAtMs) / 60_000.0
			dropPct := math.Max(0, b.Live.AnchorFraction*100.0-rawPct)
			if elapsedMin >= 0.25 && dropPct > 0.2 {
				avgRate := dropPct / elapsedMin
				if avgRate > bucketRate {
					bucketRate = avgRate
				}
			}
		}
		etaToZeroSec := 0
		if bucketRate > 0 {
			if bucketRate > res.BurnRatePctPerMin {
				res.BurnRatePctPerMin = math.Round(bucketRate*100) / 100
			}
			remToTh := rawPct - float64(th)
			if remToTh > 0 {
				eta := int(math.Round((remToTh / bucketRate) * 60.0))
				if eta > 0 && (res.EtaSeconds == 0 || eta < res.EtaSeconds) {
					res.EtaSeconds = eta
				}
			}
			if rawPct > 0 {
				etaToZeroSec = int(math.Round((rawPct / bucketRate) * 60.0))
			}
		}

		// 3. 高速消耗期动态预测安全垫：高速跑任务（>=1.5%/min）时提前留出约 1 分钟燃速余量，确保在撞 0% 前切号以保留原生续跑！
		dynCushion := 0
		if bucketRate >= agFastBurnThresholdPctMin {
			dynCushion = int(math.Ceil(bucketRate))
			if dynCushion > agMaxDynamicCushionPct {
				dynCushion = agMaxDynamicCushionPct
			}
		}
		effectiveTh := th + dynCushion
		if effectiveTh > 50 && th <= 50 {
			effectiveTh = 50
		}

		// 黄区预警带：距离动态触发线 <= 10% 或预计 <= 3 分钟触阈
		if rawPct <= float64(effectiveTh+agYellowBandMarginPct) || (res.EtaSeconds > 0 && res.EtaSeconds <= 180) {
			res.InYellowBand = true
		}

		if b.Live == nil || !b.Live.Projected || rawPct > float64(effectiveTh) {
			continue
		}
		rPct, _ := remoteBucketAnchor(b)
		if rPct > th && rawPct <= float64(effectiveTh) {
			res.Needed = true
			if res.Reason == "" {
				if dynCushion > 0 && rawPct > float64(th) {
					res.Reason = fmt.Sprintf("%s 高速消耗 %.1f%%/min，余量 %.0f%% 触及预测安全垫 %d%%（阈值 %d%%）",
						spi.NonEmptyOr(b.Label, b.Key), bucketRate, rawPct, effectiveTh, th)
				} else {
					res.Reason = fmt.Sprintf("%s 实时推算余量 %d%% ≤ 阈值 %d%%", spi.NonEmptyOr(b.Label, b.Key), eb.Percentage, th)
				}
			}
			if b.Live.FloorClamped || rawPct <= agUrgentRawRemainingPct || (etaToZeroSec > 0 && etaToZeroSec <= agUrgentEtaToZeroSeconds) {
				res.Urgent = true
			}
			// 高置信度判定：校准态 high、锚点 < 30m 且最近一次远端对账误差 <= 2% -> 允许 0-RTT 直接切号！
			// 修复 B1：与 live_quota.go 写入键 acc.ID+"::"+b.Key 严格对齐。
			if cfg.AutoSwitchEnabled &&
				strings.EqualFold(b.Live.BudgetConfidence, "high") &&
				b.Live.AnchorAtMs > 0 && nowMs-b.Live.AnchorAtMs <= agDirectMaxAnchorAgeMs {
				driftOK := true
				if rec := p.lastReconcile(acc.ID + "::" + b.Key); rec != nil && math.Abs(rec.CorrectionDeltaPct) > agDirectMaxDriftPct {
					driftOK = false
				}
				if driftOK {
					res.HighConfidenceDirect = true
				}
			}
		}
	}
	return res
}
