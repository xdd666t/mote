package model

import (
	"strconv"
	"strings"
	"time"
)

// QuotaRefreshStrategySettings 统一管理远端刷新调度、静默时段、本地消费实时推算口径、调试日志与 Codex 消费驱动触发策略。
type QuotaRefreshStrategySettings struct {
	Mode                     string  `json:"mode"`                     // "hybrid" | "local_first" | "remote_first" | "manual_only" | "custom"
	ForegroundRefreshEnabled bool    `json:"foregroundRefreshEnabled"` // 切回前台自动安全刷新当前活跃号，默认 true
	QuietHoursEnabled        bool    `json:"quietHoursEnabled"`        // 后台远端刷新静默时段（支持跨午夜），默认 false
	QuietHoursStart          string  `json:"quietHoursStart"`          // "HH:MM"，默认 "00:00"
	QuietHoursEnd            string  `json:"quietHoursEnd"`            // "HH:MM"，默认 "07:00"
	ResetDueAutoVerify       bool    `json:"resetDueAutoVerify"`       // 窗口跨过 ResetAt 后自动向远端核验，默认 true
	LocalProjectAntigravity  bool    `json:"localProjectAntigravity"`  // Antigravity 本地实时外推开关，默认 true
	LocalProjectCodex        bool    `json:"localProjectCodex"`        // Codex 本地实时外推开关，默认 true
	LocalPollSeconds         int     `json:"localPollSeconds"`         // 本地消费扫描间隔 10~120s，默认 20
	BudgetSourceMode         string  `json:"budgetSourceMode"`         // "auto" | "ewma_prior" | "prior_only"，默认 "auto"
	FloorClampPct            int     `json:"floorClampPct"`            // 本地推算最低封底百分比 0~10，默认 1
	CrossResetVirtualAnchor  bool    `json:"crossResetVirtualAnchor"`  // 跨过 ResetAt 后从 100% 虚拟满血续算，默认 true
	RemoteGapAntiPollution   bool    `json:"remoteGapAntiPollution"`   // 识别跨端消耗并阻断污染 EWMA 记忆，默认 true
	LowQuotaPreGuardVerify   bool    `json:"lowQuotaPreGuardVerify"`   // 推算跌破 AutoGuard 阈值时提前远端核验，默认 true
	LocalCalcDebugLog        bool            `json:"localCalcDebugLog"`             // 本地消费推算与远端校验调试日志开关（写 JSONL + 日志抽屉），默认 false
	PlatformAutoRefresh      map[string]bool `json:"platformAutoRefresh,omitempty"` // 七平台独立自动刷新开关（未显式设 false 默认启用）
	CodexSmartRefreshEnabled bool            `json:"codexSmartRefreshEnabled"`      // Codex 消费驱动主动刷新开关，默认 false
	CodexDrop5hPct           float64 `json:"codexDrop5hPct"`           // Codex 5h 估算跌幅触发阈值，默认 10
	CodexDropWeeklyPct       float64 `json:"codexDropWeeklyPct"`       // Codex 7d 估算跌幅触发阈值，默认 3
	CodexMinCooldownSeconds  int     `json:"codexMinCooldownSeconds"`  // Codex 消费/预检硬冷却 >=90s，默认 120
	CodexMaxHourlyRefreshes  int     `json:"codexMaxHourlyRefreshes"`  // Codex 每小时上限 4~30，默认 12
}

func DefaultQuotaRefreshStrategySettings() QuotaRefreshStrategySettings {
	return QuotaRefreshStrategySettings{
		Mode:                     "hybrid",
		ForegroundRefreshEnabled: true,
		QuietHoursEnabled:        false,
		QuietHoursStart:          "00:00",
		QuietHoursEnd:            "07:00",
		ResetDueAutoVerify:       true,
		LocalProjectAntigravity:  true,
		LocalProjectCodex:        true,
		LocalPollSeconds:         20,
		BudgetSourceMode:         "auto",
		FloorClampPct:            1,
		CrossResetVirtualAnchor:  true,
		RemoteGapAntiPollution:   true,
		LowQuotaPreGuardVerify:   true,
		LocalCalcDebugLog:        false,
		PlatformAutoRefresh:      DefaultPlatformAutoRefreshMap(),
		CodexSmartRefreshEnabled: false,
		CodexDrop5hPct:           10,
		CodexDropWeeklyPct:       3,
		CodexMinCooldownSeconds:  120,
		CodexMaxHourlyRefreshes:  12,
	}
}

func NormalizeQuotaRefreshStrategySettings(cfg *QuotaRefreshStrategySettings) {
	if cfg == nil {
		return
	}
	if strings.TrimSpace(cfg.Mode) == "" && cfg.LocalPollSeconds == 0 && cfg.CodexMinCooldownSeconds == 0 {
		*cfg = DefaultQuotaRefreshStrategySettings()
		return
	}
	m := strings.ToLower(strings.TrimSpace(cfg.Mode))
	switch m {
	case "hybrid", "local_first", "remote_first", "manual_only", "custom":
		cfg.Mode = m
	default:
		cfg.Mode = "hybrid"
	}
	if _, ok := ParseHHMMMinutes(cfg.QuietHoursStart); !ok {
		cfg.QuietHoursStart = "00:00"
	}
	if _, ok := ParseHHMMMinutes(cfg.QuietHoursEnd); !ok {
		cfg.QuietHoursEnd = "07:00"
	}
	if cfg.LocalPollSeconds <= 0 {
		cfg.LocalPollSeconds = 20
	} else if cfg.LocalPollSeconds < 10 {
		cfg.LocalPollSeconds = 10
	} else if cfg.LocalPollSeconds > 120 {
		cfg.LocalPollSeconds = 120
	}
	bm := strings.ToLower(strings.TrimSpace(cfg.BudgetSourceMode))
	switch bm {
	case "auto", "ewma_prior", "prior_only":
		cfg.BudgetSourceMode = bm
	default:
		cfg.BudgetSourceMode = "auto"
	}
	if cfg.FloorClampPct < 0 {
		cfg.FloorClampPct = 0
	} else if cfg.FloorClampPct > 10 {
		cfg.FloorClampPct = 10
	}
	if cfg.CodexDrop5hPct <= 0 {
		cfg.CodexDrop5hPct = 10
	} else if cfg.CodexDrop5hPct < 2 {
		cfg.CodexDrop5hPct = 2
	} else if cfg.CodexDrop5hPct > 50 {
		cfg.CodexDrop5hPct = 50
	}
	if cfg.CodexDropWeeklyPct <= 0 {
		cfg.CodexDropWeeklyPct = 3
	} else if cfg.CodexDropWeeklyPct < 1 {
		cfg.CodexDropWeeklyPct = 1
	} else if cfg.CodexDropWeeklyPct > 30 {
		cfg.CodexDropWeeklyPct = 30
	}
	if cfg.CodexMinCooldownSeconds <= 0 {
		cfg.CodexMinCooldownSeconds = 120
	} else if cfg.CodexMinCooldownSeconds < 90 {
		cfg.CodexMinCooldownSeconds = 90
	} else if cfg.CodexMinCooldownSeconds > 3600 {
		cfg.CodexMinCooldownSeconds = 3600
	}
	if cfg.CodexMaxHourlyRefreshes <= 0 {
		cfg.CodexMaxHourlyRefreshes = 12
	} else if cfg.CodexMaxHourlyRefreshes < 4 {
		cfg.CodexMaxHourlyRefreshes = 4
	} else if cfg.CodexMaxHourlyRefreshes > 30 {
		cfg.CodexMaxHourlyRefreshes = 30
	}
	cfg.PlatformAutoRefresh = NormalizePlatformAutoRefreshMap(cfg.PlatformAutoRefresh)
}

var AllAIHubRefreshPlatforms = []string{
	PlatformAntigravity,
	PlatformCodex,
	PlatformWorkBuddy,
	PlatformTrae,
	PlatformQoder,
	PlatformKiro,
	PlatformCursor,
}

func DefaultPlatformAutoRefreshMap() map[string]bool {
	m := make(map[string]bool, len(AllAIHubRefreshPlatforms))
	for _, p := range AllAIHubRefreshPlatforms {
		m[p] = true
	}
	return m
}

func NormalizePlatformAutoRefreshMap(raw map[string]bool) map[string]bool {
	out := DefaultPlatformAutoRefreshMap()
	for k, v := range raw {
		norm := strings.ToLower(strings.TrimSpace(k))
		if _, known := out[norm]; known {
			out[norm] = v
		}
	}
	return out
}

func IsPlatformAutoRefreshEnabled(cfg QuotaRefreshStrategySettings, platformID string) bool {
	if len(cfg.PlatformAutoRefresh) == 0 {
		return true
	}
	v, ok := cfg.PlatformAutoRefresh[strings.ToLower(strings.TrimSpace(platformID))]
	if !ok {
		return true
	}
	return v
}

func NormalizeQuotaRefreshStrategyState(s *PersistedHubStateV4) {
	if s == nil {
		return
	}
	if !s.QuotaRefreshStrategyMigrated {
		s.Settings.QuotaRefreshStrategy = DefaultQuotaRefreshStrategySettings()
		s.QuotaRefreshStrategyMigrated = true
		return
	}
	NormalizeQuotaRefreshStrategySettings(&s.Settings.QuotaRefreshStrategy)
	if s.Settings.QuotaRefreshCustomProfile != nil {
		NormalizeQuotaRefreshCustomProfile(s.Settings.QuotaRefreshCustomProfile)
	} else if s.Settings.QuotaRefreshStrategy.Mode == "custom" {
		s.Settings.QuotaRefreshCustomProfile = CustomProfileFromSettings(s.Settings)
	}
}

func NormalizeRefreshIntervals(activeMinutes, autoMinutes *int) {
	if activeMinutes != nil {
		m := *activeMinutes
		if m <= 0 {
			m = 0
		} else if m < 15 {
			m = 15
		} else if m > 60 {
			m = 60
		}
		*activeMinutes = m
	}
	if autoMinutes != nil {
		m := *autoMinutes
		if m <= 0 {
			m = 0
		} else if m < 30 {
			m = 30
		} else if m > 120 {
			m = 120
		}
		*autoMinutes = m
	}
}

func NormalizePlanFilterList(raw []string) []string {
	cleaned := make([]string, 0, len(raw))
	for _, item := range raw {
		if t := strings.ToUpper(strings.TrimSpace(item)); t != "" {
			cleaned = append(cleaned, t)
		}
	}
	return cleaned
}

func NormalizeQuotaRefreshCustomProfile(p *QuotaRefreshCustomProfile) {
	if p == nil {
		return
	}
	NormalizeRefreshIntervals(&p.ActiveRefreshMinutes, &p.AutoRefreshMinutes)
	p.CodexRefreshPlanFilter = NormalizePlanFilterList(p.CodexRefreshPlanFilter)
	NormalizeAntigravitySmartRefreshSettings(&p.AntigravitySmartRefresh)
	NormalizeQuotaRefreshStrategySettings(&p.QuotaRefreshStrategy)
	p.QuotaRefreshStrategy.Mode = "custom"
}

func CloneQuotaRefreshCustomProfile(src *QuotaRefreshCustomProfile) *QuotaRefreshCustomProfile {
	if src == nil {
		return nil
	}
	cp := *src
	if src.CodexRefreshPlanFilter != nil {
		cp.CodexRefreshPlanFilter = append([]string(nil), src.CodexRefreshPlanFilter...)
	}
	cp.QuotaRefreshStrategy.PlatformAutoRefresh = NormalizePlatformAutoRefreshMap(src.QuotaRefreshStrategy.PlatformAutoRefresh)
	NormalizeQuotaRefreshCustomProfile(&cp)
	return &cp
}

func CustomProfileFromSettings(s AIHubSettings) *QuotaRefreshCustomProfile {
	p := &QuotaRefreshCustomProfile{
		ActiveRefreshMinutes:       s.ActiveRefreshMinutes,
		AutoRefreshMinutes:         s.AutoRefreshMinutes,
		CodexRefreshPlanFilter:     append([]string(nil), s.CodexRefreshPlanFilter...),
		AntigravityStrictCLIMode:   s.AntigravityStrictCLIMode,
		AntigravitySmartRefresh:    s.AntigravitySmartRefresh,
		LiveQuotaProjectionEnabled: s.LiveQuotaProjectionEnabled,
		QuotaRefreshStrategy:       s.QuotaRefreshStrategy,
	}
	NormalizeQuotaRefreshCustomProfile(p)
	return p
}

func ParseHHMMMinutes(raw string) (int, bool) {
	parts := strings.Split(strings.TrimSpace(raw), ":")
	if len(parts) != 2 {
		return 0, false
	}
	h, errH := strconv.Atoi(parts[0])
	m, errM := strconv.Atoi(parts[1])
	if errH != nil || errM != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}

// IsTimeInQuietHours 判断给定时刻是否处于用户配置的后台远端刷新静默时段（支持跨午夜如 23:30~07:00）。
func IsTimeInQuietHours(cfg QuotaRefreshStrategySettings, now time.Time) bool {
	if !cfg.QuietHoursEnabled {
		return false
	}
	startMin, okS := ParseHHMMMinutes(cfg.QuietHoursStart)
	endMin, okE := ParseHHMMMinutes(cfg.QuietHoursEnd)
	if !okS || !okE || startMin == endMin {
		return false
	}
	curMin := now.Hour()*60 + now.Minute()
	if startMin < endMin {
		return curMin >= startMin && curMin < endMin
	}
	return curMin >= startMin || curMin < endMin
}

