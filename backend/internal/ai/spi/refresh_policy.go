package spi

import (
	"context"
	"strings"
)

const (
	RefreshSourceBackground  = "background"
	RefreshSourceActiveOnly  = "active_only"
	RefreshSourceForeground  = "foreground"
	RefreshSourceSmart       = "smart"
	RefreshSourceManualAll   = "manual_all"
	RefreshSourceManualBatch = "manual_batch"
)

type quotaOnlyRefreshCtxKey struct{}

// WithQuotaOnlyRefresh 标记当前刷新仅用于同步权威配额桶（后台巡检、前台切回、消费驱动、批量/全部刷新等），
// 禁止附带耗时或高风险的附加会话查询（如 ACP session/new 模型探测或额外提示词查询）。
func WithQuotaOnlyRefresh(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, quotaOnlyRefreshCtxKey{}, true)
}

// IsQuotaOnlyRefresh 判断当前刷新是否限定仅拉取基础配额，不执行附加元数据/模型列表探测。
func IsQuotaOnlyRefresh(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	v, _ := ctx.Value(quotaOnlyRefreshCtxKey{}).(bool)
	return v
}

type autoRefreshSourceCtxKey struct{}

// WithAutoRefreshSource 在刷新上下文中标注触发来源（background/active_only/foreground/manual_all 等），
// 供平台 RefreshFilterCapable 实现差异化防风控放行策略（零微内核平台硬编码）。
func WithAutoRefreshSource(ctx context.Context, source string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, autoRefreshSourceCtxKey{}, strings.ToLower(strings.TrimSpace(source)))
}

// AutoRefreshSource 提取当前上下文中的刷新来源标识。
func AutoRefreshSource(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	v, _ := ctx.Value(autoRefreshSourceCtxKey{}).(string)
	return v
}

// IsPlatformAutoRefreshEnabledForDescriptor 按平台描述符默认值与全局策略判定后台/前台自动刷新是否启用。
// 在 hybrid 与 local_first 保守/混合预设下，DefaultAutoRefreshDisabled 为 true 的平台强制默认关闭巡检，
// 仅在用户切至 remote_first 或 custom 显式开启时放行。
func IsPlatformAutoRefreshEnabledForDescriptor(cfg QuotaRefreshStrategySettings, desc PlatformDescriptor) bool {
	mode := strings.ToLower(strings.TrimSpace(cfg.Mode))
	if mode == "manual_only" {
		return false
	}
	if desc.DefaultAutoRefreshDisabled && (mode == "" || mode == "hybrid" || mode == "local_first") {
		return false
	}
	plat := strings.ToLower(strings.TrimSpace(desc.ID))
	if len(cfg.PlatformAutoRefresh) > 0 {
		if v, ok := cfg.PlatformAutoRefresh[plat]; ok {
			return v
		}
	}
	return !desc.DefaultAutoRefreshDisabled
}
