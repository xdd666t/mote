import React from "react";
import {
  Activity,
  ArrowRight,
  ArrowRightLeft,
  CalendarCheck2,
  Download,
  Plus,
  RefreshCw,
  Sparkles,
} from "lucide-react";
import { MoteBadge, MoteButton, MoteProgressBar } from "@mote/core-design-system";
import {
  PlatformBrandIcon,
  healthLabel,
  healthTone,
  maskEmailOrIdentity,
  type OverviewPlatformCard,
  type OverviewSnapshot,
} from "@mote/ai-sdk";

export interface DashboardOverviewSectionProps {
  readonly overview: OverviewSnapshot;
  readonly privacyMode: boolean;
  readonly busyAccountIds?: Readonly<Record<string, boolean>>;
  readonly hideSummaryBar?: boolean;
  readonly onSelectPlatform: (platformId: string) => void;
  readonly onSwitchAccount: (platformId: string, accountId: string) => void;
  readonly onRefreshPlatform: (platformId: string) => void;
  readonly onImportLocal: (platformId: string) => void;
  readonly onOpenImport: (platformId: string) => void;
  readonly onCheckinPlatform?: (platformId: string) => void;
  readonly onOpenUsage?: (platformId: string) => void;
}

function clientStatusBadge(card: OverviewPlatformCard): {
  readonly text: string;
  readonly tone: "success" | "warning" | "neutral";
} {
  const c = card.client;
  if (c.syncWarning) return { text: "需同步", tone: "warning" };
  if (c.running) return { text: c.installKind === "msix" ? "MSIX 运行中" : "运行中", tone: "success" };
  if (c.diskMatched || c.detected) return { text: "已就绪", tone: "success" };
  return { text: "未检出", tone: "neutral" };
}

/**
 * 100% 数据驱动的 AI 多平台总览矩阵：
 * 严禁硬编码任何平台 ID，直接遍历 OverviewSnapshot.platforms + AccountProjection + PlatformBrandIcon。
 */
export const DashboardOverviewSection: React.FC<DashboardOverviewSectionProps> = ({
  overview,
  privacyMode,
  busyAccountIds = {},
  hideSummaryBar = false,
  onSelectPlatform,
  onSwitchAccount,
  onRefreshPlatform,
  onImportLocal,
  onOpenImport,
  onCheckinPlatform,
  onOpenUsage,
}) => {
  return (
    <div className="flex flex-col gap-4" data-testid="ai-overview-dashboard">
      {!hideSummaryBar && (
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
          {[
            { label: "托管总账号", value: overview.totalAccounts, tone: "var(--mote-text-primary)" },
            { label: "健康可用", value: overview.healthyAccounts, tone: "var(--mote-success)" },
            { label: "低额预警", value: overview.lowQuotaAccounts, tone: "var(--mote-warning)" },
            { label: "待重登 / 异常", value: overview.needsReauthAccounts, tone: "var(--mote-danger)" },
          ].map((item) => (
            <div
              key={item.label}
              className="flex flex-col gap-1 rounded-[14px] px-4 py-3"
              style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
            >
              <span className="text-[11.5px]" style={{ color: "var(--mote-text-tertiary)" }}>
                {item.label}
              </span>
              <span className="text-2xl font-semibold tabular-nums" style={{ color: item.tone }}>
                {item.value}
              </span>
            </div>
          ))}
        </div>
      )}

      <div className="grid grid-cols-1 gap-3.5 md:grid-cols-2 xl:grid-cols-3">
        {overview.platforms.map((card) => {
          const { descriptor, summary } = card;
          const active = summary.activeAccount;
          const recommended = summary.recommended;
          const badge = clientStatusBadge(card);
          const recDifferent = Boolean(recommended && (!active || recommended.id !== active.id));

          return (
            <article
              key={descriptor.id}
              data-testid={`overview-platform-card-${descriptor.id}`}
              className="flex flex-col justify-between gap-3 rounded-[16px] p-4 transition-shadow"
              style={{
                backgroundColor: "var(--mote-surface)",
                border: "1px solid var(--mote-border)",
                boxShadow: "var(--mote-shadow-card)",
              }}
            >
              {/* 顶部：品牌图标 + 名称 + 状态 + 进入工作台 */}
              <div className="flex items-start justify-between gap-2">
                <button
                  type="button"
                  onClick={() => onSelectPlatform(descriptor.id)}
                  className="flex min-w-0 items-center gap-2.5 text-left cursor-pointer"
                >
                  <div
                    className="flex h-9 w-9 shrink-0 items-center justify-center rounded-[11px]"
                    style={{
                      backgroundColor: "var(--mote-surface-subtle)",
                      color: descriptor.brandColorLight,
                      border: "1px solid var(--mote-border)",
                    }}
                  >
                    <PlatformBrandIcon platformId={descriptor.id} descriptor={descriptor} size={18} />
                  </div>
                  <div className="min-w-0">
                    <div className="flex items-center gap-1.5">
                      <span className="truncate text-sm font-semibold">{descriptor.displayName}</span>
                      <MoteBadge tone={badge.tone}>{badge.text}</MoteBadge>
                    </div>
                    <div className="mt-0.5 text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                      {summary.total} 账号 · {summary.healthy} 正常
                      {summary.lowQuota > 0 ? ` · ${summary.lowQuota} 低额` : ""}
                      {summary.needsReauth > 0 ? ` · ${summary.needsReauth} 需重登` : ""}
                    </div>
                  </div>
                </button>

                <MoteButton
                  size="sm"
                  variant="ghost"
                  icon={<ArrowRight size={13} />}
                  onClick={() => onSelectPlatform(descriptor.id)}
                  title={`进入 ${descriptor.displayName}`}
                />
              </div>

              {/* 中部：当前生效账号投影 */}
              {active ? (
                <div
                  className="flex flex-col gap-2 rounded-[12px] p-3"
                  style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
                >
                  <div className="flex items-center justify-between gap-2 text-xs">
                    <span className="truncate font-semibold">
                      {maskEmailOrIdentity(active.title, privacyMode)}
                    </span>
                    <div className="flex shrink-0 items-center gap-1">
                      <MoteBadge tone="neutral">{active.planLabel}</MoteBadge>
                      <MoteBadge tone={healthTone(active.health)}>{healthLabel(active.health)}</MoteBadge>
                    </div>
                  </div>

                  {active.quotaChips && active.quotaChips.length > 0 ? (
                    <div className="flex flex-col gap-1.5">
                      {active.quotaChips.slice(0, 3).map((chip, idx) => (
                        <div key={chip.key ?? `${chip.label}-${idx}`} className="flex flex-col gap-0.5">
                          <div className="flex items-center justify-between text-[11px]">
                            <span style={{ color: "var(--mote-text-secondary)" }}>{chip.label}</span>
                            <span className="font-mono font-medium">
                              {chip.valueText ?? `${chip.percentage}%`}
                            </span>
                          </div>
                          <MoteProgressBar
                            percent={chip.percentage}
                            tone={!chip.tone || chip.tone === "neutral" ? "accent" : chip.tone}
                          />
                        </div>
                      ))}
                    </div>
                  ) : (
                    <div className="text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                      {active.primaryMetric}
                      {active.secondaryMetric ? ` · ${active.secondaryMetric}` : ""}
                    </div>
                  )}
                </div>
              ) : (
                <div
                  className="flex flex-col items-center justify-center gap-2 rounded-[12px] py-5 text-xs"
                  style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-tertiary)" }}
                >
                  <span>{summary.total > 0 ? "尚未激活账号" : "暂无托管账号"}</span>
                  <div className="flex items-center gap-1.5">
                    <MoteButton
                      size="sm"
                      variant="secondary"
                      icon={<Download size={12} />}
                      onClick={() => onImportLocal(descriptor.id)}
                    >
                      本机导入
                    </MoteButton>
                    <MoteButton
                      size="sm"
                      variant="ghost"
                      icon={<Plus size={12} />}
                      onClick={() => onOpenImport(descriptor.id)}
                    >
                      添加
                    </MoteButton>
                  </div>
                </div>
              )}

              {/* 推荐接棒提示条 */}
              {recDifferent && recommended && (
                <div
                  className="flex items-center justify-between gap-2 rounded-[10px] px-2.5 py-1.5 text-[11px]"
                  style={{ backgroundColor: "var(--mote-accent-soft)", color: "var(--mote-accent)" }}
                >
                  <span className="inline-flex min-w-0 items-center gap-1 truncate">
                    <Sparkles size={12} className="shrink-0" />
                    <span className="truncate">
                      推荐接棒：{maskEmailOrIdentity(recommended.title, privacyMode)} ({recommended.primaryMetric})
                    </span>
                  </span>
                  <MoteButton
                    size="sm"
                    variant="ghost"
                    disabled={Boolean(busyAccountIds[recommended.id])}
                    icon={<ArrowRightLeft size={11} />}
                    onClick={() => onSwitchAccount(descriptor.id, recommended.id)}
                  >
                    切换
                  </MoteButton>
                </div>
              )}

              {/* 底部快捷动作 */}
              <div
                className="flex flex-wrap items-center justify-between gap-1.5 pt-2"
                style={{ borderTop: "1px solid var(--mote-border)" }}
              >
                <div className="flex items-center gap-1">
                  <MoteButton
                    size="sm"
                    variant="ghost"
                    icon={<RefreshCw size={12} />}
                    onClick={() => onRefreshPlatform(descriptor.id)}
                    title="刷新本平台全部配额"
                  >
                    刷新
                  </MoteButton>
                  {descriptor.supportsCheckin && onCheckinPlatform && (
                    <MoteButton
                      size="sm"
                      variant="ghost"
                      icon={<CalendarCheck2 size={12} />}
                      onClick={() => onCheckinPlatform(descriptor.id)}
                    >
                      签到
                    </MoteButton>
                  )}
                  {descriptor.supportsUsage && onOpenUsage && (
                    <MoteButton
                      size="sm"
                      variant="ghost"
                      icon={<Activity size={12} />}
                      onClick={() => onOpenUsage(descriptor.id)}
                    >
                      用量
                    </MoteButton>
                  )}
                </div>

                <MoteButton
                  size="sm"
                  variant="secondary"
                  icon={<Plus size={12} />}
                  onClick={() => onOpenImport(descriptor.id)}
                >
                  添加
                </MoteButton>
              </div>
            </article>
          );
        })}
      </div>
    </div>
  );
};
