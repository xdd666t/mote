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
)

const (
	agYellowBandMarginPct   = 10
	agDirectMaxAnchorAgeMs  = 30 * 60 * 1000
	agDirectMaxDriftPct     = 2.0
	agPrewarmTokenLeadSec   = 10 * 60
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
	for _, eb := range effList {
		b := eb.Bucket
		th, ok := resolveAGBucketGuardThreshold(b, cfg)
		if !ok {
			continue
		}
		// 估算消耗速率与距离触发阈值的 ETA
		if b.Live != nil && b.Live.Projected && b.Live.AnchorAtMs > 0 && nowMs > b.Live.AnchorAtMs {
			elapsedMin := float64(nowMs-b.Live.AnchorAtMs) / 60_000.0
			dropPct := float64(b.Live.AnchorPercentage - eb.Percentage)
			if elapsedMin >= 0.25 && dropPct > 0.2 {
				rate := dropPct / elapsedMin
				if rate > res.BurnRatePctPerMin {
					res.BurnRatePctPerMin = math.Round(rate*100) / 100
				}
				remToTh := float64(eb.Percentage - th)
				if remToTh > 0 {
					eta := int(math.Round((remToTh / rate) * 60.0))
					if eta > 0 && (res.EtaSeconds == 0 || eta < res.EtaSeconds) {
						res.EtaSeconds = eta
					}
				}
			}
		}

		// 黄区预警带：距离阈值 <= 10% 或预计 <= 3 分钟触阈
		if eb.Percentage <= th+agYellowBandMarginPct || (res.EtaSeconds > 0 && res.EtaSeconds <= 180) {
			res.InYellowBand = true
		}

		if b.Live == nil || !b.Live.Projected || eb.Percentage > th {
			continue
		}
		rPct, _ := remoteBucketAnchor(b)
		if rPct > th && eb.Percentage <= th {
			res.Needed = true
			if res.Reason == "" {
				res.Reason = fmt.Sprintf("%s 实时推算余量 %d%% ≤ 阈值 %d%%", spi.NonEmptyOr(b.Label, b.Key), eb.Percentage, th)
			}
			if eb.Percentage <= 0 {
				res.Urgent = true
			}
			// 高置信度判定：校准态 high、锚点 < 30m 且最近一次远端对账误差 <= 2% -> 允许 0-RTT 直接切号！
			if cfg.AutoSwitchEnabled &&
				strings.EqualFold(b.Live.BudgetConfidence, "high") &&
				b.Live.AnchorAtMs > 0 && nowMs-b.Live.AnchorAtMs <= agDirectMaxAnchorAgeMs {
				driftOK := true
				if rec := p.lastReconcile(acctKey + "::" + b.Key); rec != nil && math.Abs(rec.CorrectionDeltaPct) > agDirectMaxDriftPct {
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
