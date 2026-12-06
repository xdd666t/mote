import React from "react";
import { CalendarClock, Coins, Flame, Info } from "lucide-react";
import { MoteSelect } from "@mote/core-design-system";
import {
  formatCycleShort,
  formatUsageDateTime,
  maskIdentity,
  type UsageDashboardResult,
} from "@mote/ai-sdk";
import { UsageSparkline } from "@mote/ai-usage";

export interface KiroCreditsLedgerTabProps {
  readonly dashboard: UsageDashboardResult | null;
  readonly loading?: boolean;
  readonly preset?: string;
  readonly accountKey: string;
  readonly privacyMode?: boolean;
  readonly onChangePreset?: (preset: string) => void;
  readonly onChangeAccount?: (key: string) => void;
}

const KiroPresets: readonly { readonly id: string; readonly label: string }[] = [
  { id: "weeklyQuota", label: "当前计费周期" },
  { id: "week", label: "本周" },
  { id: "30d", label: "近 30 天" },
  { id: "all", label: "全部记录" },
];

export const KiroCreditsLedgerTab: React.FC<KiroCreditsLedgerTabProps> = ({
  dashboard,
  loading = false,
  preset = "weeklyQuota",
  accountKey,
  privacyMode = false,
  onChangePreset,
  onChangeAccount,
}) => {
  if (loading && !dashboard) {
    return (
      <div className="flex flex-col gap-3">
        <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
          {[0, 1, 2].map((i) => (
            <div
              key={i}
              className="h-[118px] animate-pulse rounded-[12px]"
              style={{ backgroundColor: "var(--mote-surface-subtle)" }}
            />
          ))}
        </div>
      </div>
    );
  }

  const ledger = dashboard?.creditsLedger ?? [];
  const accounts = dashboard?.availableAccounts ?? [];
  const usedCr = dashboard?.creditsUsed ?? 0;
  const totalCr = dashboard?.creditsTotal ?? 0;
  const dailyBurn = dashboard?.dailyBurnCredits;
  const estDays = dashboard?.estDaysLeft;
  const normalizedPreset =
    preset === "weeklyQuota" || preset === "week" || preset === "30d" || preset === "all"
      ? preset
      : "weeklyQuota";

  return (
    <div className="flex flex-col gap-4" data-testid="kiro-credits-ledger-view">
      {/* 顶部诚实边界说明 */}
      <div
        className="flex items-start gap-2 rounded-[12px] px-3.5 py-2.5 text-xs"
        style={{
          backgroundColor: "var(--mote-surface-subtle)",
          border: "1px solid var(--usage-card-border, var(--mote-border))",
          color: "var(--mote-text-secondary)",
        }}
      >
        <Info
          size={14}
          className="mt-0.5 shrink-0"
          style={{ color: "var(--usage-primary, var(--mote-accent))" }}
        />
        <span>
          {dashboard?.capabilities?.limitationNotice ||
            "Kiro 官方接口与 IDE 本地存储均未暴露单次请求的真实 Token 与缓存命中率；此处仅记录每次刷新 Get-Usage-Limits 观测到的真实 Prompt Credits 扣减快照。"}
        </span>
      </div>

      {/* 筛选栏 */}
      <div className="flex flex-wrap items-center gap-2.5">
        <MoteSelect
          compact
          aria-label="时间范围"
          value={normalizedPreset}
          onValueChange={(v) => onChangePreset?.(v)}
          className="h-[34px] w-auto min-w-[144px] whitespace-nowrap rounded-full pl-3.5 pr-3 text-[13px] font-normal"
          style={{
            backgroundColor: "var(--usage-card-bg, var(--mote-surface))",
            border: "1px solid var(--usage-card-border, var(--mote-border))",
          }}
        >
          {KiroPresets.map((opt) => (
            <option key={opt.id} value={opt.id}>
              {opt.label}
            </option>
          ))}
        </MoteSelect>

        <MoteSelect
          compact
          aria-label="筛选账号"
          value={accountKey || dashboard?.selectedAccount || "all"}
          onValueChange={(v) => onChangeAccount?.(v)}
          className="h-[34px] w-auto min-w-[144px] max-w-[240px] rounded-full pl-3.5 pr-3 text-[13px] font-normal"
          style={{
            backgroundColor: "var(--usage-card-bg, var(--mote-surface))",
            border: "1px solid var(--usage-card-border, var(--mote-border))",
          }}
        >
          <option value="all">全部 Kiro 账号</option>
          {accounts.map((a) => (
            <option key={a} value={a}>
              {maskIdentity(a, privacyMode)}
            </option>
          ))}
        </MoteSelect>

        {dashboard?.rangeResetMs ? (
          <span
            className="text-[12px] tabular-nums"
            style={{ color: "var(--mote-text-tertiary)" }}
          >
            下次重置：{formatCycleShort(dashboard.rangeResetMs)}
          </span>
        ) : null}
      </div>

      {/* 三张 Credits 核心 KPI 卡 */}
      <div className="grid grid-cols-1 gap-3.5 md:grid-cols-3">
        <div
          className="flex flex-col justify-between gap-2 rounded-[14px] px-4 py-[15px]"
          style={{
            background: "var(--usage-metric-bg, var(--mote-surface))",
            border: "1px solid var(--usage-card-border, var(--mote-border))",
          }}
        >
          <div className="flex items-center justify-between gap-2">
            <span className="text-[12px] font-normal" style={{ color: "var(--mote-text-tertiary)" }}>
              本周期已耗 Credits
            </span>
            <span
              className="inline-flex h-7 w-7 items-center justify-center rounded-[8px]"
              style={{
                backgroundColor: "var(--usage-primary-soft, var(--mote-accent-soft))",
                color: "var(--usage-primary, var(--mote-accent))",
              }}
            >
              <Coins size={14} />
            </span>
          </div>
          <div
            className="text-[26px] font-semibold leading-[1.2] tracking-[-0.025em] tabular-nums"
            style={{ color: "var(--mote-text-primary)" }}
          >
            {usedCr.toFixed(1)}
          </div>
          <div
            className="text-[12px] tabular-nums"
            style={{ color: "var(--mote-text-secondary)" }}
          >
            总配额 {totalCr > 0 ? totalCr.toFixed(0) : "-"} Cr · 剩余{" "}
            {totalCr > 0 ? Math.max(0, totalCr - usedCr).toFixed(1) : "-"} Cr
          </div>
          <UsageSparkline
            values={(dashboard?.series ?? []).map((p) => p.costUsd)}
            idSuffix="kiro-cr"
          />
        </div>

        <div
          className="flex flex-col justify-between gap-2 rounded-[14px] px-4 py-[15px]"
          style={{
            background: "var(--usage-metric-bg, var(--mote-surface))",
            border: "1px solid var(--usage-card-border, var(--mote-border))",
          }}
        >
          <div className="flex items-center justify-between gap-2">
            <span className="text-[12px] font-normal" style={{ color: "var(--mote-text-tertiary)" }}>
              日均燃尽速率
            </span>
            <span
              className="inline-flex h-7 w-7 items-center justify-center rounded-[8px]"
              style={{
                backgroundColor: "var(--usage-primary-soft, var(--mote-accent-soft))",
                color: "var(--usage-primary, var(--mote-accent))",
              }}
            >
              <Flame size={14} />
            </span>
          </div>
          <div
            className="text-[26px] font-semibold leading-[1.2] tracking-[-0.025em] tabular-nums"
            style={{ color: "var(--mote-text-primary)" }}
          >
            {dailyBurn != null && dailyBurn > 0 ? `${dailyBurn.toFixed(1)} Cr` : "-"}
          </div>
          <div
            className="text-[12px] tabular-nums"
            style={{ color: "var(--mote-text-secondary)" }}
          >
            {estDays != null && estDays > 0
              ? `按当前节奏预计可用约 ${Math.round(estDays)} 天`
              : "刷新多次后自动估算日均消耗"}
          </div>
        </div>

        <div
          className="flex flex-col justify-between gap-2 rounded-[14px] px-4 py-[15px]"
          style={{
            background: "var(--usage-metric-bg, var(--mote-surface))",
            border: "1px solid var(--usage-card-border, var(--mote-border))",
          }}
        >
          <div className="flex items-center justify-between gap-2">
            <span className="text-[12px] font-normal" style={{ color: "var(--mote-text-tertiary)" }}>
              快照观测次数
            </span>
            <span
              className="inline-flex h-7 w-7 items-center justify-center rounded-[8px]"
              style={{
                backgroundColor: "var(--usage-primary-soft, var(--mote-accent-soft))",
                color: "var(--usage-primary, var(--mote-accent))",
              }}
            >
              <CalendarClock size={14} />
            </span>
          </div>
          <div
            className="text-[26px] font-semibold leading-[1.2] tracking-[-0.025em] tabular-nums"
            style={{ color: "var(--mote-text-primary)" }}
          >
            {ledger.length}
          </div>
          <div className="text-[12px]" style={{ color: "var(--mote-text-tertiary)" }}>
            每次刷新 Kiro 配额时自动记录扣减增量
          </div>
        </div>
      </div>

      {/* Credits 快照扣减流水表 */}
      <div
        className="overflow-hidden rounded-[14px]"
        style={{
          backgroundColor: "var(--usage-card-bg, var(--mote-surface))",
          border: "1px solid var(--usage-card-border, var(--mote-border))",
        }}
      >
        <div
          className="flex items-center justify-between px-4 py-3"
          style={{ borderBottom: "1px solid var(--usage-card-border, var(--mote-border))" }}
        >
          <span className="text-[14px] font-medium" style={{ color: "var(--mote-text-primary)" }}>
            Credits 刷新变动流水
          </span>
          <span className="text-[11.5px]" style={{ color: "var(--mote-text-tertiary)" }}>
            按时间倒序展示最近 90 天快照
          </span>
        </div>
        {ledger.length === 0 ? (
          <div className="py-8 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
            暂无 Kiro 刷新快照记录，点击账号卡片刷新按钮后会自动开始累积趋势。
          </div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full border-collapse text-left text-[13px] tabular-nums">
              <thead>
                <tr
                  className="h-9 text-[12px]"
                  style={{
                    color: "var(--mote-text-tertiary)",
                    borderBottom: "1px solid var(--usage-card-border, var(--mote-border))",
                  }}
                >
                  <th className="px-4 font-normal">观测时间</th>
                  <th className="px-3 font-normal">账号</th>
                  <th className="px-3 text-right font-normal">本次增量</th>
                  <th className="px-3 text-right font-normal">累计已耗</th>
                  <th className="px-4 text-right font-normal">剩余比例</th>
                </tr>
              </thead>
              <tbody>
                {ledger.map((row) => (
                  <tr
                    key={row.id}
                    className="h-11 border-b transition-colors last:border-b-0 hover:bg-[var(--mote-surface-subtle)]"
                    style={{ borderColor: "var(--usage-card-border, var(--mote-border))" }}
                  >
                    <td
                      className="px-4 text-[12px]"
                      style={{ color: "var(--mote-text-secondary)" }}
                    >
                      {formatUsageDateTime(row.timestampMs)}
                    </td>
                    <td
                      className="px-3 text-[12px]"
                      style={{ color: "var(--mote-text-primary)" }}
                    >
                      {maskIdentity(row.accountLabel, privacyMode)}
                    </td>
                    <td
                      className="px-3 text-right font-medium"
                      style={{
                        color:
                          row.deltaCredits > 0
                            ? "var(--mote-warning)"
                            : "var(--mote-text-tertiary)",
                      }}
                    >
                      {row.deltaCredits > 0 ? `+${row.deltaCredits.toFixed(2)} Cr` : "0"}
                    </td>
                    <td
                      className="px-3 text-right"
                      style={{ color: "var(--mote-text-secondary)" }}
                    >
                      {row.creditsUsed.toFixed(1)} / {row.creditsTotal.toFixed(0)}
                    </td>
                    <td
                      className="px-4 text-right font-medium"
                      style={{ color: "var(--mote-text-primary)" }}
                    >
                      {row.remainingPercent}%
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </div>
  );
};
