package hostenv

import (
	"fmt"

	"mote/backend/internal/ai/spi"
)

// EvaluatePercentAutoGuard 按剩余百分比阈值评估低额自动切号（完全平台无关）。
func EvaluatePercentAutoGuard(
	cfg spi.PercentAutoSwitchConfig,
	accs []spi.StoredAccount,
	activeID string,
	project func(spi.StoredAccount) spi.AccountProjection,
	platformLabel string,
) spi.AutoSwitchDecision {
	if !cfg.AutoSwitchEnabled || len(accs) < 2 || activeID == "" {
		return spi.AutoSwitchDecision{}
	}
	threshold := cfg.Threshold
	if threshold <= 0 || threshold > 100 {
		threshold = 15
	}
	var activeAcc *spi.StoredAccount
	for i := range accs {
		if accs[i].ID == activeID {
			activeAcc = &accs[i]
			break
		}
	}
	if activeAcc == nil {
		return spi.AutoSwitchDecision{}
	}
	curProj := project(*activeAcc)
	if curProj.Unlimited || curProj.RemainingPct == nil || *curProj.RemainingPct > threshold {
		return spi.AutoSwitchDecision{}
	}

	bestID := ""
	bestPct := -1
	for _, a := range accs {
		if a.ID == activeID {
			continue
		}
		// 分区隔离：若当前账号带 PartitionKey，仅在同分区候选池中切换
		if curProj.PartitionKey != "" && a.PartitionKey != "" && a.PartitionKey != curProj.PartitionKey {
			continue
		}
		proj := project(a)
		if !proj.EligibleForAuto || !proj.CanSwitch {
			continue
		}
		if cfg.ScopeMode == "group" && (cfg.CandidateGroupID == "" || a.GroupID != cfg.CandidateGroupID) {
			continue
		}
		if cfg.ScopeMode == "selected" {
			matched := false
			for _, id := range cfg.CandidateAccountIDs {
				if id == a.ID {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		candPct := -1
		if proj.Unlimited {
			candPct = 101
		} else if proj.RemainingPct != nil {
			candPct = *proj.RemainingPct
		}
		if candPct > threshold && candPct > *curProj.RemainingPct && candPct > bestPct {
			bestPct = candPct
			bestID = a.ID
		}
	}
	if bestID == "" {
		return spi.AutoSwitchDecision{}
	}
	return spi.AutoSwitchDecision{
		ShouldSwitch: true,
		CandidateID:  bestID,
		Reason:       fmt.Sprintf("%s 剩余配额 %d%% ≤ 阈值 %d%%", platformLabel, *curProj.RemainingPct, threshold),
		Restart:      cfg.RestartOnAutoSwitch,
	}
}
