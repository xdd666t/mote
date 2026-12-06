import React from "react";
import {
  AlertTriangle,
  Clock,
  KeyRound,
} from "lucide-react";
import type { CodexAccountRecord } from "@mote/aihub-core";
import { MoteBadge, MoteProgressBar } from "@mote/core-design-system";
import {
  maskIdentity,
  planBadgeTone,
  quotaTone,
} from "@mote/aihub-core";
import { formatLiveQuotaTooltip, getEffectiveCodexQuota, type EffectiveWindowQuota } from "@mote/aihub-core";
import { AccountCardFooter } from "../shared/AccountCardFooter";
import { AccountCardHeader } from "../shared/AccountCardHeader";
import { SortableCardShell } from "../shared/SortableCardShell";
import { PlatformUsageStrip } from "@mote/aihub-usage";
import type { PlatformAccountUsageSummary } from "@mote/aihub-core";

const CodexWindowTile: React.FC<{
  readonly label: string;
  readonly window: EffectiveWindowQuota;
  readonly currency?: string;
  readonly fxRate?: number;
}> = ({ label, window: win, currency, fxRate }) => {
  const clamped = win.percentage;
  const tone = quotaTone(clamped);
  const danger = tone === "danger";
  const liveTip = formatLiveQuotaTooltip(win.live, currency, fxRate);
  const pctColor =
    tone === "danger"
      ? "var(--mote-danger)"
      : tone === "warning"
        ? "var(--mote-warning)"
        : win.predictedRestored
          ? "var(--mote-success)"
          : "var(--mote-text-primary)";

  return (
    <div
      title={liveTip}
      className="flex flex-col gap-1.5 rounded-[10px] px-3 py-2"
      style={{
        backgroundColor: "var(--mote-surface-subtle)",
        border: danger ? "1px solid var(--mote-danger)" : "1px solid transparent",
      }}
    >
      <div className="flex items-center justify-between gap-2">
        <span className="truncate text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>
          {label}
        </span>
        <span className="font-mono text-[13px] font-bold leading-none tabular-nums" style={{ color: pctColor }}>
          {clamped}%
        </span>
      </div>
      <MoteProgressBar percent={clamped} tone={tone} height={4} />
      <div
        className="flex items-center gap-1 truncate font-mono text-[10px] leading-[14px] tabular-nums"
        style={{ color: win.expiredReset ? "var(--mote-success)" : "var(--mote-text-tertiary)" }}
      >
        <Clock size={10} className="shrink-0 opacity-75" />
        <span className="truncate">{win.resetLabel}</span>
      </div>
    </div>
  );
};

export interface CodexAccountCardProps {
  readonly account: CodexAccountRecord;
  readonly groupName?: string;
  readonly isActive: boolean;
  readonly selected: boolean;
  readonly isRefreshing: boolean;
  readonly isSwitching: boolean;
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
  readonly onReauth: () => void;
  readonly onExport?: () => void;
  readonly onEdit: () => void;
  readonly onDelete: () => void;
}

export const CodexAccountCard: React.FC<CodexAccountCardProps> = ({
  account,
  groupName,
  isActive,
  selected,
  isRefreshing,
  isSwitching,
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
  onReauth,
  onExport,
  onEdit,
  onDelete,
}) => {
  const isApiKey = account.authMode === "apikey";
  const primaryTitle = maskIdentity(account.displayName || account.email, privacyMode);
  const planLabel = (account.planType || (isApiKey ? "API KEY" : "CHATGPT")).toUpperCase();
  const q = account.quota;
  const eff = getEffectiveCodexQuota(q, nowMs);
  const expiryShort = account.subscriptionActiveUntil ? account.subscriptionActiveUntil.slice(0, 10) : "";
  const subtitle = [account.accountName || "Codex", isApiKey ? "API Key" : "", expiryShort ? `到期 ${expiryShort}` : "", account.notes]
    .filter(Boolean)
    .join(" · ");

  return (
    <SortableCardShell id={account.id} sortable={sortable} isActive={isActive} selected={selected} testId={`codex-card-${account.id}`}>
      <AccountCardHeader
        platform="codex"
        title={primaryTitle}
        subtitle={subtitle}
        copyLabel="复制账号"
        selected={selected}
        groupName={groupName}
        tags={account.tags}
        onToggleSelect={onToggleSelect}
        onCopyIdentity={onCopyIdentity}
        badges={
          <>
            {account.tokenRevoked && <MoteBadge tone="danger">已撤销</MoteBadge>}
            <MoteBadge tone={planBadgeTone(planLabel)}>{planLabel}</MoteBadge>
            {isActive && <MoteBadge tone="success" dot>当前</MoteBadge>}
          </>
        }
        subtitleRight={
          !isApiKey && q && Boolean(q.resetCreditsAvailable) ? (
            <span
              className="rounded-md px-1.5 py-0.5 text-[10px] leading-3 font-mono tabular-nums"
              style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-secondary)" }}
            >
              可重置次数 {q.resetCreditsAvailable}
            </span>
          ) : undefined
        }
      />

      {/* 主体 */}
      {isApiKey ? (
        <div
          className="flex flex-col gap-1.5 rounded-[10px] px-3 py-2.5 text-xs"
          style={{ backgroundColor: "var(--mote-surface-subtle)" }}
        >
          <div className="flex items-center justify-between gap-2">
            <span className="inline-flex items-center gap-1.5" style={{ color: "var(--mote-text-secondary)" }}>
              <KeyRound size={12} />
              密钥指纹
            </span>
            <span className="font-mono text-[11px]" style={{ color: "var(--mote-text-primary)" }}>
              {account.apiKeyMasked || "sk-••••"}
            </span>
          </div>
          {account.apiBaseUrl && (
            <div className="flex items-center justify-between gap-2">
              <span className="shrink-0" style={{ color: "var(--mote-text-tertiary)" }}>接口地址</span>
              <span className="truncate font-mono text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
                {account.apiBaseUrl}
              </span>
            </div>
          )}
          {account.apiModel && (
            <div className="flex items-center justify-between gap-2">
              <span className="shrink-0" style={{ color: "var(--mote-text-tertiary)" }}>默认模型</span>
              <span className="truncate font-mono text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
                {account.apiModel}
              </span>
            </div>
          )}
        </div>
      ) : q && eff ? (
        <div className="flex flex-col gap-1.5">
          <div className="grid grid-cols-2 gap-2">
            {eff.hourly && <CodexWindowTile label="5h 主窗口" window={eff.hourly} currency={usageCurrency} fxRate={usageFxRate} />}
            {eff.weekly && <CodexWindowTile label="7d 周窗口" window={eff.weekly} currency={usageCurrency} fxRate={usageFxRate} />}
          </div>
          {q.codeReviewPresent && (
            <div className="flex flex-wrap items-center gap-1.5 text-[10px] font-mono tabular-nums">
              <span className="rounded px-1.5 py-0.5" style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-secondary)" }}>
                Code Review {q.codeReviewPercentage}%
              </span>
            </div>
          )}
        </div>
      ) : (
        <div
          className="rounded-[10px] px-3 py-2.5 text-xs"
          style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-tertiary)" }}
        >
          尚未拉取真实配额窗口，点击右侧刷新获取 5h / 7d 剩余比例。
        </div>
      )}

      {/* 异常 / 失效 / 设备受限提示 */}
      {(account.requiresReauth || account.disabled || account.deviceRestricted || account.quotaError) && (
        <div
          className="flex items-center justify-between gap-2 rounded-[9px] px-2.5 py-1.5 text-[11px]"
          style={{ backgroundColor: "var(--mote-danger-soft)", color: "var(--mote-danger)" }}
        >
          <span className="flex min-w-0 items-center gap-1.5 truncate">
            <AlertTriangle size={12} className="shrink-0" />
            <span className="truncate">{account.deviceRestrictedReason || account.disabledReason || account.reauthReason || account.quotaError}</span>
          </span>
          {(account.requiresReauth || account.disabled) && !isApiKey && (
            <button
              type="button"
              onPointerDown={(e) => e.stopPropagation()}
              onClick={onReauth}
              className="shrink-0 font-semibold underline cursor-pointer"
            >
              重新授权
            </button>
          )}
        </div>
      )}

      <PlatformUsageStrip
        platform="codex"
        accountId={account.id}
        tier={planLabel}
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
          !isApiKey && (account.deviceRestricted || account.tokenRevoked || account.requiresReauth)
            ? "账号受限或授权已失效，请先重新授权后再切号"
            : isActive
              ? restartOnSwitch
                ? "当前已是此账号，点击可再次切号并重启客户端"
                : "当前已是此账号，点击可重新写入凭据"
              : restartOnSwitch
                ? "切到此账号并重启客户端"
                : "切到此账号"
        }
        switchDisabled={isSwitching || (!isApiKey && Boolean(account.deviceRestricted || account.tokenRevoked || account.requiresReauth))}
        onSwitch={onSwitch}
        launchOptionsTitle="切号与启动选项"
        launchOptionsAriaLabel="切号与启动选项"
        launchOptionsDisabled={isSwitching}
        onOpenLaunchOptions={onOpenLaunchOptions}
        exportTestId={`codex-export-${account.id}`}
        onExport={onExport}
        onRefresh={!isApiKey ? onRefresh : undefined}
        moreButtonTestId={`codex-more-${account.id}`}
        onOpenDetail={onOpenDetail}
        onEdit={onEdit}
        onDelete={onDelete}
      />
    </SortableCardShell>
  );
};
