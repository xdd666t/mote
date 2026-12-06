import React from "react";
import {
  AlertTriangle,
  Clock,
  Coins,
} from "lucide-react";
import type { WorkBuddyAccountRecord } from "@mote/aihub-core";
import { MoteBadge, MoteProgressBar } from "@mote/core-design-system";
import {
  formatCredits,
  formatRemainingDuration,
  maskIdentity,
  planBadgeTone,
  quotaTone,
} from "@mote/aihub-core";
import { AccountCardFooter } from "../shared/AccountCardFooter";
import { AccountCardHeader } from "../shared/AccountCardHeader";
import { SortableCardShell } from "../shared/SortableCardShell";
import { PlatformUsageStrip } from "@mote/aihub-usage";
import type { PlatformAccountUsageSummary } from "@mote/aihub-core";

export interface WorkBuddyAccountCardProps {
  readonly account: WorkBuddyAccountRecord;
  readonly groupName?: string;
  readonly isActive: boolean;
  readonly selected: boolean;
  readonly isRefreshing: boolean;
  readonly isSwitching: boolean;
  readonly isCheckingIn: boolean;
  readonly privacyMode: boolean;
  readonly restartOnSwitch?: boolean;
  readonly sortable: boolean;
  readonly nowMs: number;
  readonly usageSummary?: PlatformAccountUsageSummary;
  readonly usageCurrency?: string;
  readonly usageFxRate?: number;
  readonly onOpenUsage?: () => void;
  readonly onToggleSelect: () => void;
  readonly onCopyIdentity: () => void;
  readonly onOpenDetail: () => void;
  readonly onSwitch: () => void;
  readonly onOpenLaunchOptions?: () => void;
  readonly onRefresh: () => void;
  readonly onCheckin: () => void;
  readonly onReauth: () => void;
  readonly onExport?: () => void;
  readonly onEdit: () => void;
  readonly onDelete: () => void;
}

export const WorkBuddyAccountCard: React.FC<WorkBuddyAccountCardProps> = ({
  account,
  groupName,
  isActive,
  selected,
  isRefreshing,
  isSwitching,
  isCheckingIn,
  privacyMode,
  restartOnSwitch = true,
  sortable,
  nowMs,
  usageSummary,
  usageCurrency = "USD",
  usageFxRate = 1,
  onOpenUsage,
  onToggleSelect,
  onCopyIdentity,
  onOpenDetail,
  onSwitch,
  onOpenLaunchOptions,
  onRefresh,
  onCheckin,
  onReauth,
  onExport,
  onEdit,
  onDelete,
}) => {
  const q = account.quota;
  const chk = account.checkin;
  const displayTitle = maskIdentity(account.nickname || account.email || account.uid, privacyMode);
  const groups = q?.groups ?? [];
  const hasExpiring24h = (q?.expiring24h ?? 0) > 0;
  const subtitle = ["WorkBuddy 国内版", account.enterpriseName, account.notes].filter(Boolean).join(" · ");

  return (
    <SortableCardShell id={account.id} sortable={sortable} isActive={isActive} selected={selected} testId={`wb-card-${account.id}`}>
      <AccountCardHeader
        platform="workbuddy"
        title={displayTitle}
        subtitle={subtitle}
        copyLabel="复制账号标识"
        selected={selected}
        groupName={groupName}
        tags={account.tags}
        onToggleSelect={onToggleSelect}
        onCopyIdentity={onCopyIdentity}
        badges={
          <>
            <MoteBadge tone={planBadgeTone(q?.planBadge)}>{q?.planLabel || "待刷新"}</MoteBadge>
            {isActive && <MoteBadge tone="success" dot>当前</MoteBadge>}
          </>
        }
      />

      {/* 总积分主视觉 + 24h 临期预警 */}
      <div
        className="flex items-center justify-between gap-2 rounded-[10px] px-3 py-2"
        style={{ backgroundColor: "var(--mote-surface-subtle)" }}
      >
        <div className="min-w-0">
          <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
            可用总积分
          </div>
          <div className="mt-0.5 flex items-baseline gap-2">
            <span className="font-mono text-[20px] font-bold leading-none tabular-nums" style={{ color: "var(--mote-text-primary)" }}>
              {q?.unlimited ? "无限制" : q?.hasTotalLeft ? formatCredits(q.totalLeft) : "--"}
            </span>
            {q && !q.dosageNormal && q.dosageMessage && (
              <span className="truncate text-[11px] font-medium" style={{ color: "var(--mote-warning)" }}>
                {q.dosageMessage}
              </span>
            )}
          </div>
        </div>
        <div className="flex shrink-0 flex-col items-end gap-1">
          {hasExpiring24h && <MoteBadge tone="warning">24h 到期 {formatCredits(q?.expiring24h)}</MoteBadge>}
          {q?.packages && q.packages.length > 0 && (
            <button
              type="button"
              onPointerDown={(e) => e.stopPropagation()}
              onClick={onOpenDetail}
              className="inline-flex items-center gap-1 text-[11px] font-medium cursor-pointer hover:underline"
              style={{ color: "var(--mote-accent)" }}
            >
              <Coins size={11} />
              查看 {q.packages.length} 个积分包
            </button>
          )}
        </div>
      </div>

      {/* 四分组积分明细条 */}
      {groups.length > 0 && (
        <div className="flex flex-col gap-1.5">
          {groups.map((g) => {
            const tone = g.unlimited ? "success" : quotaTone(g.remainPct);
            return (
              <div key={g.kind} className="flex flex-col gap-1">
                <div className="flex items-center justify-between gap-2 text-[11px]">
                  <span className="flex min-w-0 items-center gap-1.5" style={{ color: "var(--mote-text-secondary)" }}>
                    <span className="font-medium">{g.label}</span>
                    {g.expiring && (
                      <span
                        className="rounded px-1 text-[10px] font-semibold"
                        style={{ backgroundColor: "var(--mote-warning-soft)", color: "var(--mote-warning)" }}
                      >
                        临期
                      </span>
                    )}
                  </span>
                  <div className="flex shrink-0 items-center gap-2 font-mono tabular-nums">
                    <span style={{ color: "var(--mote-text-primary)" }}>
                      {g.unlimited ? "无限" : `${formatCredits(g.left)} / ${formatCredits(g.total)}`}
                    </span>
                    {g.timeMs && g.timeMs > nowMs && (
                      <span className="inline-flex items-center gap-0.5 text-[10px]" style={{ color: g.expiring ? "var(--mote-warning)" : "var(--mote-text-tertiary)" }}>
                        <Clock size={9} />
                        {formatRemainingDuration(g.timeMs, nowMs)}
                      </span>
                    )}
                  </div>
                </div>
                <MoteProgressBar percent={g.unlimited ? 100 : g.remainPct} tone={tone} height={4} />
              </div>
            );
          })}
        </div>
      )}

      {/* 异常 / 重授权提示 */}
      {(account.requiresReauth || account.quotaError) && (
        <div
          className="flex items-center justify-between gap-2 rounded-[9px] px-2.5 py-1.5 text-[11px]"
          style={{ backgroundColor: "var(--mote-danger-soft)", color: "var(--mote-danger)" }}
        >
          <span className="flex min-w-0 items-center gap-1.5 truncate">
            <AlertTriangle size={12} className="shrink-0" />
            <span className="truncate">{account.quotaError || account.reauthReason}</span>
          </span>
          {account.requiresReauth && (
            <button
              type="button"
              onPointerDown={(e) => e.stopPropagation()}
              onClick={onReauth}
              className="shrink-0 font-semibold underline cursor-pointer"
            >
              重新登录
            </button>
          )}
        </div>
      )}

      <PlatformUsageStrip
        platform="workbuddy"
        accountId={account.id}
        tier={q?.planBadge || q?.planLabel || "FREE"}
        summary={usageSummary}
        currency={usageCurrency}
        fxRate={usageFxRate}
        onOpenUsage={onOpenUsage}
      />

      {/* 底栏动作 */}
      <AccountCardFooter
        isActive={isActive}
        isSwitching={isSwitching}
        isRefreshing={isRefreshing}
        switchTitle={
          isActive
            ? restartOnSwitch
              ? "当前已是此账号，点击可再次切号并重启客户端"
              : "当前已是此账号，点击可重新写入凭据"
            : restartOnSwitch
              ? "切到此账号并重启客户端"
              : "切到此账号"
        }
        switchDisabled={isSwitching}
        onSwitch={onSwitch}
        onOpenLaunchOptions={onOpenLaunchOptions}
        exportTestId={`wb-export-${account.id}`}
        onExport={onExport}
        refreshTitle="刷新积分与签到状态"
        refreshAriaLabel="刷新积分与签到状态"
        onRefresh={onRefresh}
        moreButtonTestId={`wb-more-${account.id}`}
        checkin={{
          checkedInToday: Boolean(chk?.checkedInToday),
          busy: isCheckingIn,
          testId: `wb-checkin-${account.id}`,
          onClick: onCheckin,
        }}
        detailLabel="查看详情"
        onOpenDetail={onOpenDetail}
        onEdit={onEdit}
        onDelete={onDelete}
      />
    </SortableCardShell>
  );
};
