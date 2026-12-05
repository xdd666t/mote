import React from "react";
import {
  AlertTriangle,
  Check,
  Clock,
  Copy,
  Edit3,
  Info,
  KeyRound,
  Loader2,
  Play,
  RefreshCw,
  Trash2,
} from "lucide-react";
import type { CodexAccountRecord } from "@mote/domain";
import { MoteBadge, MoteButton, MoteIconButton, MoteProgressBar } from "@mote/core-design-system";
import {
  PlatformLogoIcon,
  PlatformMetaMap,
  formatRemainingDuration,
  maskIdentity,
  planBadgeTone,
  quotaTone,
} from "../platformMeta";
import { SortableCardShell } from "./SortableCardShell";

const CodexWindowTile: React.FC<{
  readonly label: string;
  readonly pct: number;
  readonly resetAt?: number;
  readonly nowMs: number;
}> = ({ label, pct, resetAt, nowMs }) => {
  const clamped = Math.max(0, Math.min(100, Math.round(pct)));
  const tone = quotaTone(clamped);
  const danger = tone === "danger";
  const pctColor =
    tone === "danger"
      ? "var(--mote-danger)"
      : tone === "warning"
        ? "var(--mote-warning)"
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
        style={{ color: "var(--mote-text-tertiary)" }}
      >
        <Clock size={10} className="shrink-0 opacity-75" />
        <span className="truncate">{resetAt && resetAt > nowMs ? `${formatRemainingDuration(resetAt, nowMs)}后重置` : "待刷新"}</span>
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
  readonly sortable: boolean;
  readonly nowMs: number;
  readonly onToggleSelect: () => void;
  readonly onCopyIdentity: () => void;
  readonly onOpenDetail: () => void;
  readonly onSwitch: () => void;
  readonly onRefresh: () => void;
  readonly onReauth: () => void;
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
  sortable,
  nowMs,
  onToggleSelect,
  onCopyIdentity,
  onOpenDetail,
  onSwitch,
  onRefresh,
  onReauth,
  onEdit,
  onDelete,
}) => {
  const brand = PlatformMetaMap.codex;
  const isApiKey = account.authMode === "apikey";
  const primaryTitle = maskIdentity(account.displayName || account.email, privacyMode);
  const planLabel = (account.planType || (isApiKey ? "API KEY" : "CHATGPT")).toUpperCase();
  const q = account.quota;
  const expiryShort = account.subscriptionActiveUntil ? account.subscriptionActiveUntil.slice(0, 10) : "";

  return (
    <SortableCardShell id={account.id} sortable={sortable} isActive={isActive} selected={selected} testId={`codex-card-${account.id}`}>
      {/* 头部 */}
      <div className="flex items-start justify-between gap-2">
        <div className="flex min-w-0 items-center gap-2">
          <input
            type="checkbox"
            checked={selected}
            aria-label={`选择 ${primaryTitle}`}
            onPointerDown={(e) => e.stopPropagation()}
            onChange={onToggleSelect}
            className="h-3.5 w-3.5 shrink-0 cursor-pointer accent-[var(--mote-accent)]"
          />
          <span
            className="flex h-8 w-8 shrink-0 items-center justify-center rounded-[9px]"
            style={{ backgroundColor: brand.softBg, color: brand.accent }}
          >
            <PlatformLogoIcon platform="codex" size={16} />
          </span>
          <div className="min-w-0">
            <div className="flex items-center gap-1">
              <span className="truncate text-[13px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                {primaryTitle}
              </span>
              <button
                type="button"
                title="复制账号"
                aria-label="复制账号"
                onPointerDown={(e) => e.stopPropagation()}
                onClick={onCopyIdentity}
                className="shrink-0 rounded p-0.5 opacity-60 cursor-pointer hover:opacity-100"
                style={{ color: "var(--mote-text-tertiary)" }}
              >
                <Copy size={11} />
              </button>
            </div>
            <div className="mt-0.5 truncate text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
              {[account.accountName || "Codex", isApiKey ? "API Key" : "ChatGPT OAuth", expiryShort ? `到期 ${expiryShort}` : "", account.notes]
                .filter(Boolean)
                .join(" · ")}
            </div>
          </div>
        </div>
        <div className="flex shrink-0 items-center gap-1">
          <MoteBadge tone={planBadgeTone(planLabel)}>{planLabel}</MoteBadge>
          {isActive && <MoteBadge tone="success" dot>当前</MoteBadge>}
        </div>
      </div>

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
      ) : q && (q.hourlyPresent || q.weeklyPresent) ? (
        <div className="flex flex-col gap-1.5">
          <div className="grid grid-cols-2 gap-2">
            {q.hourlyPresent && (
              <CodexWindowTile label="5h 主窗口" pct={q.hourlyPercentage} resetAt={q.hourlyResetAt} nowMs={nowMs} />
            )}
            {q.weeklyPresent && (
              <CodexWindowTile label="7d 周窗口" pct={q.weeklyPercentage} resetAt={q.weeklyResetAt} nowMs={nowMs} />
            )}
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

      {/* 异常 / 失效提示 */}
      {(account.requiresReauth || account.disabled || account.quotaError) && (
        <div
          className="flex items-center justify-between gap-2 rounded-[9px] px-2.5 py-1.5 text-[11px]"
          style={{ backgroundColor: "var(--mote-danger-soft)", color: "var(--mote-danger)" }}
        >
          <span className="flex min-w-0 items-center gap-1.5 truncate">
            <AlertTriangle size={12} className="shrink-0" />
            <span className="truncate">{account.disabledReason || account.reauthReason || account.quotaError}</span>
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

      {/* 分组与标签 */}
      {(groupName || (account.tags && account.tags.length > 0)) && (
        <div className="flex flex-wrap gap-1">
          {groupName && (
            <span
              className="rounded-md px-1.5 py-0.5 text-[10px] font-semibold"
              style={{ backgroundColor: "var(--mote-accent-soft)", color: "var(--mote-accent)" }}
            >
              {groupName}
            </span>
          )}
          {(account.tags ?? []).map((t) => (
            <span
              key={t}
              className="rounded-md px-1.5 py-0.5 text-[10px] font-medium"
              style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-secondary)" }}
            >
              #{t}
            </span>
          ))}
        </div>
      )}

      {/* 底栏动作 */}
      <div
        className="flex items-center justify-between gap-2 pt-2"
        style={{ borderTop: "1px solid var(--mote-border)" }}
        onPointerDown={(e) => e.stopPropagation()}
      >
        <MoteButton
          size="sm"
          variant={isActive ? "soft" : "primary"}
          disabled={isSwitching}
          icon={isSwitching ? <Loader2 size={12} className="animate-spin" /> : isActive ? <Check size={12} /> : <Play size={12} />}
          onClick={onSwitch}
        >
          {isActive ? "重新写入本机" : "切到此账号"}
        </MoteButton>
        <div className="flex items-center gap-1">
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
