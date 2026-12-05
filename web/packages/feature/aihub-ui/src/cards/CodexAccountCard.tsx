import React from "react";
import {
  AlertTriangle,
  Check,
  ChevronDown,
  Clock,
  Download,
  Edit3,
  Info,
  KeyRound,
  Loader2,
  Play,
  RefreshCw,
  Trash2,
} from "lucide-react";
import type { CodexAccountRecord } from "../types";
import { MoteBadge, MoteButton, MoteIconButton, MoteProgressBar } from "@mote/core-design-system";
import {
  maskIdentity,
  planBadgeTone,
  quotaTone,
} from "../platformMeta";
import { getEffectiveCodexQuota, type EffectiveWindowQuota } from "../quotaEffective";
import { AccountCardHeader } from "./AccountCardHeader";
import { SortableCardShell } from "./SortableCardShell";

const CodexWindowTile: React.FC<{
  readonly label: string;
  readonly window: EffectiveWindowQuota;
}> = ({ label, window: win }) => {
  const clamped = win.percentage;
  const tone = quotaTone(clamped);
  const danger = tone === "danger";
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
        className="flex items-center gap-1 truncate font-mono text-[10px] leading-3.5 tabular-nums"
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
  const subtitle = [account.accountName || "Codex", isApiKey ? "API Key" : "ChatGPT OAuth", expiryShort ? `到期 ${expiryShort}` : "", account.notes]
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
            {eff.hourly && <CodexWindowTile label="5h 主窗口" window={eff.hourly} />}
            {eff.weekly && <CodexWindowTile label="7d 周窗口" window={eff.weekly} />}
          </div>
          {(Boolean(q.resetCreditsAvailable) || q.codeReviewPresent) && (
            <div className="flex flex-wrap items-center gap-1.5 text-[10px] font-mono tabular-nums">
              {Boolean(q.resetCreditsAvailable) && (
                <span className="rounded px-1.5 py-0.5" style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-secondary)" }}>
                  可重置次数 {q.resetCreditsAvailable}
                </span>
              )}
              {q.codeReviewPresent && (
                <span className="rounded px-1.5 py-0.5" style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-secondary)" }}>
                  Code Review {q.codeReviewPercentage}%
                </span>
              )}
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

      {/* 底栏动作 */}
      <div
        className="flex items-center justify-between gap-2 pt-2"
        style={{ borderTop: "1px solid var(--mote-border)" }}
        onPointerDown={(e) => e.stopPropagation()}
      >
        <div className="flex items-center gap-1">
          <MoteButton
            size="sm"
            variant={isActive ? "soft" : "primary"}
            title={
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
            disabled={isSwitching || (!isApiKey && Boolean(account.deviceRestricted || account.tokenRevoked || account.requiresReauth))}
            icon={isSwitching ? <Loader2 size={12} className="animate-spin" /> : isActive ? <Check size={12} /> : <Play size={12} />}
            onClick={onSwitch}
          >
            切号
          </MoteButton>
          {onOpenLaunchOptions && (
            <MoteIconButton
              size="sm"
              title="切号与启动选项"
              aria-label="切号与启动选项"
              disabled={isSwitching}
              onClick={onOpenLaunchOptions}
            >
              <ChevronDown size={13} />
            </MoteIconButton>
          )}
        </div>
        <div className="flex items-center gap-1">
          {onExport && (
            <MoteIconButton
              size="sm"
              data-testid={`codex-export-${account.id}`}
              title="导出此账号（cockpit-tools / Mote 格式）"
              aria-label="导出账号"
              onClick={onExport}
            >
              <Download size={13} />
            </MoteIconButton>
          )}
          <MoteIconButton size="sm" title="查看账号详情" aria-label="查看账号详情" onClick={onOpenDetail}>
            <Info size={13} />
          </MoteIconButton>
          {!isApiKey && (
            <MoteIconButton size="sm" title="刷新配额" aria-label="刷新配额" disabled={isRefreshing} onClick={onRefresh}>
              <RefreshCw size={13} className={isRefreshing ? "animate-spin" : ""} />
            </MoteIconButton>
          )}
          <MoteIconButton size="sm" title="编辑备注、标签与分组" aria-label="编辑备注与配置" onClick={onEdit}>
            <Edit3 size={13} />
          </MoteIconButton>
          <MoteIconButton size="sm" variant="danger" title="移入回收站" aria-label="移入回收站" onClick={onDelete}>
            <Trash2 size={13} />
          </MoteIconButton>
        </div>
      </div>
    </SortableCardShell>
  );
};
