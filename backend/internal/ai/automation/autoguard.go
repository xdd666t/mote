package automation

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"mote/backend/internal/ai/spi"
)

const autoSwitchCooldownMs = 180_000

// EvaluateAutoGuard 评估指定平台的自动切号守卫（支持平台自定义 AutoGuardCapable，否则走通用百分比+严格分区隔离评估器）。
func (c *Coordinator) EvaluateAutoGuard(ctx context.Context, platformID string) {
	if c == nil || c.host == nil || c.repo == nil {
		return
	}
	plat := strings.ToLower(strings.TrimSpace(platformID))
	plug, ok := c.host.Plugin(plat)
	if !ok {
		return
	}
	if !c.canTriggerAutoSwitch(plat) {
		return
	}
	accs, err := c.repo.ListAccounts(ctx, plat)
	if err != nil || len(accs) < 2 {
		return
	}
	activeID := c.repo.GetActiveAccountID(ctx, plat)
	if activeID == "" {
		return
	}
	nowMs := time.Now().UnixMilli()

	var dec spi.AutoSwitchDecision
	if custom, ok := plug.(spi.AutoGuardCapable); ok {
		dec = custom.EvaluateAutoGuard(ctx, accs, activeID, nowMs)
	} else {
		var cfg spi.PercentAutoSwitchConfig
		if raw := c.repo.GetPlatformSettings(ctx, plat); len(raw) > 0 {
			var wrapper struct {
				AutoSwitch *spi.PercentAutoSwitchConfig `json:"autoSwitch"`
			}
			if json.Unmarshal(raw, &wrapper) == nil && wrapper.AutoSwitch != nil {
				cfg = *wrapper.AutoSwitch
			}
		}
		if cfg.AutoSwitchEnabled {
			projs := make([]spi.AccountProjection, len(accs))
			for i, a := range accs {
				projs[i] = plug.ProjectAccount(a, nowMs)
			}
			dec = EvaluatePercentGuard(cfg, accs, projs, activeID)
		}
	}
	if !dec.ShouldSwitch || strings.TrimSpace(dec.CandidateID) == "" || dec.CandidateID == activeID {
		return
	}

	c.markAutoSwitch(plat)
	restart := dec.Restart
	opts := spi.SwitchOptions{
		Platform:      plat,
		AccountID:     dec.CandidateID,
		Trigger:       "auto",
		AutoReason:    dec.Reason,
		RestartClient: &restart,
	}
	if _, swErr := c.host.SwitchAccount(ctx, plat, dec.CandidateID, opts); swErr != nil {
		if c.env != nil && c.env.Log != nil {
			c.env.Log.Warn("ai.autoguard", "自动切号失败 platform=%s candidate=%s err=%v", plat, dec.CandidateID, swErr)
		}
		return
	}
	if c.env != nil && c.env.Log != nil {
		c.env.Log.Info("ai.autoguard", "触发自动切号 platform=%s candidate=%s reason=%s", plat, dec.CandidateID, dec.Reason)
	}
}

// EvaluatePercentGuard 是全平台通用的自动切号守卫评估纯函数，强制执行 PartitionKey 渠道隔离。
func EvaluatePercentGuard(cfg spi.PercentAutoSwitchConfig, accs []spi.StoredAccount, projs []spi.AccountProjection, activeID string) spi.AutoSwitchDecision {
	if !cfg.AutoSwitchEnabled || len(accs) != len(projs) || len(accs) < 2 {
		return spi.AutoSwitchDecision{}
	}
	threshold := cfg.Threshold
	if threshold <= 0 {
		threshold = 10
	}

	activeIdx := -1
	for i := range accs {
		if accs[i].ID == activeID {
			activeIdx = i
			break
		}
	}
	if activeIdx < 0 {
		return spi.AutoSwitchDecision{}
	}
	cur := projs[activeIdx]
	if cur.Unlimited || cur.RemainingPct == nil {
		return spi.AutoSwitchDecision{}
	}
	if *cur.RemainingPct > threshold {
		return spi.AutoSwitchDecision{}
	}

	activePart := strings.ToLower(strings.TrimSpace(cur.PartitionKey))
	bestIdx := -1
	for i := range accs {
		if i == activeIdx {
			continue
		}
		p := projs[i]
		if !p.CanSwitch || !p.EligibleForAuto || p.Health == "reauth" || p.Health == "abnormal" {
			continue
		}
		if activePart != "" && strings.ToLower(strings.TrimSpace(p.PartitionKey)) != activePart {
			continue
		}
		if !MatchPercentScope(accs[i], cfg) {
			continue
		}
		if !p.Unlimited {
			if p.RemainingPct == nil || *p.RemainingPct <= threshold || *p.RemainingPct <= *cur.RemainingPct {
				continue
			}
		}
		if bestIdx < 0 || p.Score > projs[bestIdx].Score {
			bestIdx = i
		}
	}
	if bestIdx < 0 {
		return spi.AutoSwitchDecision{}
	}
	return spi.AutoSwitchDecision{
		ShouldSwitch: true,
		CandidateID:  accs[bestIdx].ID,
		Reason:       fmt.Sprintf("剩余额度 %d%% ≤ 阈值 %d%%", *cur.RemainingPct, threshold),
		Restart:      cfg.RestartOnAutoSwitch,
	}
}

// MatchPercentScope 检查账号是否符合自动切号候选池作用域（all / group / selected）。
func MatchPercentScope(acc spi.StoredAccount, cfg spi.PercentAutoSwitchConfig) bool {
	switch strings.ToLower(strings.TrimSpace(cfg.ScopeMode)) {
	case "group":
		return strings.TrimSpace(cfg.CandidateGroupID) != "" && strings.TrimSpace(acc.GroupID) == strings.TrimSpace(cfg.CandidateGroupID)
	case "selected":
		for _, id := range cfg.CandidateAccountIDs {
			if strings.TrimSpace(id) == acc.ID {
				return true
			}
		}
		return false
	default:
		return true
	}
}

// MatchAccountScope 检查账号是否符合分组与标签筛选条件（供通用与平台自定义守卫复用）。
func MatchAccountScope(groupID string, tags []string, targetGroup string, targetTags []string) bool {
	if tg := strings.TrimSpace(targetGroup); tg != "" && strings.TrimSpace(groupID) != tg {
		return false
	}
	if len(targetTags) == 0 {
		return true
	}
	have := make(map[string]struct{}, len(tags))
	for _, t := range tags {
		have[strings.ToLower(strings.TrimSpace(t))] = struct{}{}
	}
	for _, req := range targetTags {
		if _, ok := have[strings.ToLower(strings.TrimSpace(req))]; ok {
			return true
		}
	}
	return false
}

func (c *Coordinator) canTriggerAutoSwitch(platformID string) bool {
	c.autoGuardMu.Lock()
	defer c.autoGuardMu.Unlock()
	last := c.autoSwitchLast[platformID]
	return time.Now().UnixMilli()-last >= autoSwitchCooldownMs
}

func (c *Coordinator) markAutoSwitch(platformID string) {
	c.autoGuardMu.Lock()
	c.autoSwitchLast[platformID] = time.Now().UnixMilli()
	c.autoGuardMu.Unlock()
}
