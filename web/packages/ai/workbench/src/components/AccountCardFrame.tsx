import React from "react";
import {
  AlertTriangle,
  ArrowRightLeft,
  CalendarCheck2,
  Check,
  Info,
  Loader2,
  Play,
  RefreshCw,
  Tag,
  Trash2,
} from "lucide-react";
import { MoteBadge, MoteButton, MoteProgressBar } from "@mote/core-design-system";
import {
  formatRelativeTime,
  healthLabel,
  healthTone,
  maskEmailOrIdentity,
  type PlatformCardRenderContext,
} from "@mote/ai-sdk";
import { PlatformUsageStrip } from "@mote/ai-usage";

export interface AccountCardFrameProps<TPayload = Record<string, unknown>, TQuota = Record<string, unknown>> {
  readonly ctx: PlatformCardRenderContext<TPayload, TQuota>;
  readonly accentColor?: string;
  readonly currency?: string;
  readonly fxRate?: number;
  readonly headerExtra?: React.ReactNode;
  readonly body?: React.ReactNode;
  readonly footerExtra?: React.ReactNode;
  readonly usageStripOverride?: React.ReactNode;
}

/**
 * 通用可组合账号卡片外壳：提供激活态视觉边框、隐私打码、选中框、状态告警、用量条与高频动作栏。
 * 各平台 Tab 卡片既可直接复用并传入专属 body，也可完全自绘卡片。
 */
export function AccountCardFrame<TPayload = Record<string, unknown>, TQuota = Record<string, unknown>>({
  ctx,
  accentColor,
  currency = "USD",
  fxRate = 1,
  headerExtra,
  body,
  footerExtra,
  usageStripOverride,
}: AccountCardFrameProps<TPayload, TQuota>) {
  const {
    account,
    isActive,
    isRecommended,
    isSelected,
    isBusy,
    privacyMode,
    groupName,
    proxyLabel,
    usageSummary,
  } = ctx;
  const proj = account.projection;
  const displayTitle = maskEmailOrIdentity(proj.title || account.identity, privacyMode);
  const displaySub =
    proj.subtitle && proj.subtitle !== proj.title
      ? maskEmailOrIdentity(proj.subtitle, privacyMode)
      : "";

  return (
    <article
      data-testid={`ai-account-card-${account.id}`}
      className="group relative flex flex-col justify-between gap-3 rounded-[14px] p-3.5 transition-all"
      style={{
        backgroundColor: "var(--mote-surface)",
        border: isActive
          ? `1.5px solid ${accentColor || "var(--mote-accent)"}`
          : isSelected
            ? "1.5px solid var(--mote-accent)"
            : "1px solid var(--mote-border)",
        boxShadow: isActive ? "0 4px 18px rgba(0,0,0,0.06)" : undefined,
      }}
    >
      {/* 头部：勾选框 + 标题 + 套餐/健康/分区徽章 */}
      <div className="flex items-start justify-between gap-2">
        <div className="flex min-w-0 items-start gap-2">
          <button
            type="button"
            onPointerDown={(e) => e.stopPropagation()}
            onClick={(e) => {
              e.stopPropagation();
              ctx.onToggleSelect();
            }}
            aria-label={isSelected ? "取消选择账号" : "选择账号"}
            className="mt-0.5 flex h-4 w-4 shrink-0 items-center justify-center rounded-[5px] border transition-colors cursor-pointer"
            style={{
              backgroundColor: isSelected ? "var(--mote-accent)" : "transparent",
              borderColor: isSelected ? "var(--mote-accent)" : "var(--mote-border-strong)",
              color: "#fff",
            }}
          >
            {isSelected && <Check size={11} strokeWidth={3} />}
          </button>
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-1.5">
              <span
                className="truncate text-[13px] font-semibold"
                style={{ color: "var(--mote-text-primary)" }}
                title={displayTitle}
              >
                {displayTitle}
              </span>
              {isActive && <MoteBadge tone="accent">当前使用</MoteBadge>}
              {!isActive && isRecommended && <MoteBadge tone="success">推荐切换</MoteBadge>}
            </div>
            {displaySub && (
              <div className="truncate text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                {displaySub}
              </div>
            )}
          </div>
        </div>

        <div className="flex shrink-0 flex-wrap items-center justify-end gap-1">
          {proj.partitionLabel && <MoteBadge tone="neutral">{proj.partitionLabel}</MoteBadge>}
          <MoteBadge tone="neutral">{proj.planLabel}</MoteBadge>
          {proj.health !== "healthy" && (
            <MoteBadge tone={healthTone(proj.health)}>{healthLabel(proj.health)}</MoteBadge>
          )}
          {headerExtra}
        </div>
      </div>

      {/* 主体：平台自定义体 或 通用 Projection Chips 渲染 */}
      <div className="flex flex-col gap-2">
        {body ? (
          body
        ) : proj.quotaChips && proj.quotaChips.length > 0 ? (
          <div className="flex flex-col gap-2">
            {proj.quotaChips.map((chip, idx) => (
              <div key={chip.key || idx} className="flex flex-col gap-1">
                <div className="flex items-center justify-between gap-2 text-[11px]">
                  <span style={{ color: "var(--mote-text-secondary)" }}>{chip.label}</span>
                  <span className="font-mono font-medium tabular-nums" style={{ color: "var(--mote-text-primary)" }}>
                    {chip.valueText || `${chip.percentage}%`}
                    {chip.resetHint ? ` · ${chip.resetHint}` : ""}
                  </span>
                </div>
                {chip.percentage >= 0 && <MoteProgressBar percent={chip.percentage} />}
              </div>
            ))}
          </div>
        ) : (
          <div className="text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
            暂无配额快照，点击刷新拉取最新状态
          </div>
        )}

        {proj.statusWarning && (
          <div
            className="flex items-start gap-1.5 rounded-[9px] px-2.5 py-1.5 text-[11px] leading-4"
            style={{
              backgroundColor: "var(--mote-danger-soft)",
              color: "var(--mote-danger)",
            }}
          >
            <AlertTriangle size={12} className="mt-0.5 shrink-0" />
            <span className="line-clamp-2">{proj.statusWarning}</span>
          </div>
        )}

        {/* 标签与元数据 */}
        {(groupName || proxyLabel || (account.tags && account.tags.length > 0)) && (
          <div className="flex flex-wrap items-center gap-1 text-[10.5px]">
            {groupName && <MoteBadge tone="neutral">{groupName}</MoteBadge>}
            {proxyLabel && <MoteBadge tone="neutral">代理: {proxyLabel}</MoteBadge>}
            {(account.tags ?? []).map((t) => (
              <span
                key={t}
                className="rounded-full px-1.5 py-0.5"
                style={{
                  backgroundColor: "var(--mote-surface-subtle)",
                  color: "var(--mote-text-secondary)",
                }}
              >
                #{t}
              </span>
            ))}
          </div>
        )}

        {/* 用量条槽位 */}
        {usageStripOverride ??
          (ctx.onOpenUsage ? (
            <PlatformUsageStrip
              platform={account.platform}
              accountId={account.id}
              summary={usageSummary}
              currency={currency}
              fxRate={fxRate}
              onOpenUsage={ctx.onOpenUsage}
            />
          ) : null)}
      </div>

      {/* 底部操作栏 */}
      <div
        className="flex items-center justify-between gap-2 pt-2"
        style={{ borderTop: "1px solid var(--mote-border)" }}
      >
        <div className="flex items-center gap-1.5">
          <MoteButton
            size="sm"
            variant={isActive ? "secondary" : "primary"}
            disabled={isBusy || !proj.canSwitch}
            icon={isBusy ? <Loader2 size={12} className="animate-spin" /> : <ArrowRightLeft size={12} />}
            onClick={ctx.onSwitch}
          >
            {isActive ? "重新写入" : "切换"}
          </MoteButton>
          {proj.canCheckin && ctx.onCheckin && (
            <MoteButton
              size="sm"
              variant="secondary"
              disabled={isBusy}
              icon={<CalendarCheck2 size={12} />}
              onClick={ctx.onCheckin}
            >
              {proj.checkedInToday ? "已签" : "签到"}
            </MoteButton>
          )}
          {footerExtra}
        </div>

        <div className="flex items-center gap-0.5">
          <span className="mr-1 hidden text-[10px] sm:inline" style={{ color: "var(--mote-text-tertiary)" }}>
            {formatRelativeTime(account.lastRefreshedAt)}
          </span>
          <MoteButton
            size="sm"
            variant="ghost"
            disabled={isBusy}
            title="刷新配额"
            icon={<RefreshCw size={12} className={isBusy ? "animate-spin" : ""} />}
            onClick={ctx.onRefresh}
          />
          <MoteButton
            size="sm"
            variant="ghost"
            title="多开与启动"
            icon={<Play size={12} />}
            onClick={ctx.onOpenLaunch}
          />
          <MoteButton
            size="sm"
            variant="ghost"
            title="分组、标签与绑定"
            icon={<Tag size={12} />}
            onClick={ctx.onOpenMeta}
          />
          <MoteButton
            size="sm"
            variant="ghost"
            title="账号详情"
            icon={<Info size={12} />}
            onClick={ctx.onOpenDetail}
          />
          <MoteButton
            size="sm"
            variant="ghost"
            title="移入回收站"
            icon={<Trash2 size={12} />}
            onClick={ctx.onDelete}
          />
        </div>
      </div>
    </article>
  );
}
