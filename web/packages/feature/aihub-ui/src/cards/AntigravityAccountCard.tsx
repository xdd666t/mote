import React from "react";
import {
  AlertTriangle,
  Check,
  Clock,
  Copy,
  Edit3,
  ExternalLink,
  Info,
  Loader2,
  Play,
  RefreshCw,
  Trash2,
} from "lucide-react";
import type { AntigravityAccountRecord } from "@mote/domain";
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

export interface AntigravityAccountCardProps {
  readonly account: AntigravityAccountRecord;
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
  readonly onOpenValidation: (url: string) => void;
  readonly onEdit: () => void;
  readonly onDelete: () => void;
}

export const AntigravityAccountCard: React.FC<AntigravityAccountCardProps> = ({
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
  onOpenValidation,
  onEdit,
  onDelete,
}) => {
  const brand = PlatformMetaMap.antigravity;
  const q = account.quota;
  const tier = (q?.subscriptionTier || "FREE").toUpperCase();
  const buckets = q?.buckets ?? [];
  const models = q?.models ?? [];
  const credits = q?.credits ?? [];
  const title = maskIdentity(account.email || account.displayName, privacyMode);

  return (
    <SortableCardShell id={account.id} sortable={sortable} isActive={isActive} selected={selected} testId={`ag-card-${account.id}`}>
      {/* 头部 */}
      <div className="flex items-start justify-between gap-2">
        <div className="flex min-w-0 items-center gap-2">
          <input
            type="checkbox"
            checked={selected}
            aria-label={`选择 ${title}`}
            onPointerDown={(e) => e.stopPropagation()}
            onChange={onToggleSelect}
            className="h-3.5 w-3.5 shrink-0 cursor-pointer accent-[var(--mote-accent)]"
          />
          <span
            className="flex h-8 w-8 shrink-0 items-center justify-center rounded-[9px]"
            style={{ backgroundColor: brand.softBg, color: brand.accent }}
          >
            <PlatformLogoIcon platform="antigravity" size={16} />
          </span>
          <div className="min-w-0">
            <div className="flex items-center gap-1">
              <span className="truncate text-[13px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                {title}
              </span>
              <button
                type="button"
                title="复制邮箱"
                aria-label="复制邮箱"
                onPointerDown={(e) => e.stopPropagation()}
                onClick={onCopyIdentity}
                className="shrink-0 rounded p-0.5 opacity-60 cursor-pointer hover:opacity-100"
                style={{ color: "var(--mote-text-tertiary)" }}
              >
                <Copy size={11} />
              </button>
            </div>
            <div className="mt-0.5 truncate text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
              {["Antigravity", credits.length > 0 ? `AI Credits ${credits[0]?.amount}` : "", account.notes]
                .filter(Boolean)
                .join(" · ")}
            </div>
          </div>
        </div>
        <div className="flex shrink-0 items-center gap-1">
          {account.pendingOAuth && <MoteBadge tone="warning">待授权</MoteBadge>}
          {account.disabled && <MoteBadge tone="danger">已失效</MoteBadge>}
          <MoteBadge tone={planBadgeTone(tier)}>{tier}</MoteBadge>
          {isActive && <MoteBadge tone="success" dot>当前</MoteBadge>}
        </div>
      </div>

      {/* 分组配额桶（Gemini / Claude · 5h / Weekly） */}
      {buckets.length > 0 ? (
        <div className="grid grid-cols-2 gap-2">
          {buckets.map((b) => {
            const pct = Math.max(0, Math.min(100, Math.round(b.percentage)));
            const tone = quotaTone(pct);
            const danger = tone === "danger";
            return (
              <div
                key={b.key}
                className="flex flex-col gap-1.5 rounded-[10px] px-3 py-2"
                style={{
                  backgroundColor: "var(--mote-surface-subtle)",
                  border: danger ? "1px solid var(--mote-danger)" : "1px solid transparent",
                }}
              >
                <div className="flex items-center justify-between gap-1.5">
                  <span className="truncate text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                    {b.label}
                  </span>
                  <span
                    className="font-mono text-[13px] font-bold leading-none tabular-nums"
                    style={{ color: danger ? "var(--mote-danger)" : tone === "warning" ? "var(--mote-warning)" : "var(--mote-text-primary)" }}
                  >
                    {pct}%
                  </span>
                </div>
                <MoteProgressBar percent={pct} tone={tone} height={4} />
                <div
                  className="flex items-center gap-1 truncate font-mono text-[10px] leading-3.5 tabular-nums"
                  style={{ color: "var(--mote-text-tertiary)" }}
                >
                  <Clock size={10} className="shrink-0 opacity-75" />
                  <span className="truncate">
                    {b.resetAt && b.resetAt > nowMs ? `${formatRemainingDuration(b.resetAt, nowMs)}后重置` : b.exhausted ? "已耗尽" : "正常"}
                  </span>
                </div>
              </div>
            );
          })}
        </div>
      ) : (
        <div
          className="rounded-[10px] px-3 py-2.5 text-xs"
          style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-tertiary)" }}
        >
          {account.pendingOAuth
            ? "该账号为占位导入，尚未绑定 refresh_token，点击下方重新授权。"
            : q?.isForbidden
              ? "账号当前受 Cloud Code 限制，请完成验证后刷新。"
              : "尚未拉取分组配额，点击刷新获取 Gemini / Claude 余量。"}
        </div>
      )}

      {/* 单模型余量紧凑胶囊 */}
      {models.length > 0 && (
        <div className="flex flex-wrap items-center gap-1.5">
          {models.slice(0, 3).map((m) => (
            <span
              key={m.name}
              className="inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-[10px] font-medium"
              style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-secondary)" }}
            >
              <span className="max-w-[104px] truncate">{m.displayName}</span>
              <span className="font-mono font-semibold tabular-nums" style={{ color: "var(--mote-text-primary)" }}>
                {m.percentage}%
              </span>
            </span>
          ))}
          {models.length > 3 && (
            <button
              type="button"
              onPointerDown={(e) => e.stopPropagation()}
              onClick={onOpenDetail}
              className="text-[10px] font-medium cursor-pointer hover:underline"
              style={{ color: "var(--mote-accent)" }}
            >
              +{models.length - 3} 模型
            </button>
          )}
        </div>
      )}

      {/* 403 验证 / 失效告警条 */}
      {(account.requiresReauth || account.disabled || q?.isForbidden || account.quotaError) && (
        <div
          className="flex items-center justify-between gap-2 rounded-[9px] px-2.5 py-1.5 text-[11px]"
          style={{ backgroundColor: "var(--mote-danger-soft)", color: "var(--mote-danger)" }}
        >
          <span className="flex min-w-0 items-center gap-1.5 truncate">
            <AlertTriangle size={12} className="shrink-0" />
            <span className="truncate">{account.disabledReason || account.quotaError || account.reauthReason || "账号需重新验证或授权"}</span>
          </span>
          <div className="flex shrink-0 items-center gap-2">
            {account.validationUrl && (
              <button
                type="button"
                onPointerDown={(e) => e.stopPropagation()}
                onClick={() => onOpenValidation(account.validationUrl!)}
                className="inline-flex items-center gap-0.5 font-semibold underline cursor-pointer"
              >
                去验证
                <ExternalLink size={10} />
              </button>
            )}
            <button
              type="button"
              onPointerDown={(e) => e.stopPropagation()}
              onClick={onReauth}
              className="font-semibold underline cursor-pointer"
            >
              重新授权
            </button>
          </div>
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
          disabled={isSwitching || Boolean(account.pendingOAuth && !account.hasRefreshToken)}
          icon={isSwitching ? <Loader2 size={12} className="animate-spin" /> : isActive ? <Check size={12} /> : <Play size={12} />}
          onClick={onSwitch}
        >
          {isActive ? "重新写入三端" : "切到此账号"}
        </MoteButton>
        <div className="flex items-center gap-1">
          <MoteIconButton size="sm" title="查看全部模型与详情" aria-label="查看详情" onClick={onOpenDetail}>
            <Info size={13} />
          </MoteIconButton>
          <MoteIconButton size="sm" title="刷新配额" aria-label="刷新配额" disabled={isRefreshing} onClick={onRefresh}>
            <RefreshCw size={13} className={isRefreshing ? "animate-spin" : ""} />
          </MoteIconButton>
          <MoteIconButton size="sm" title="编辑备注、标签与分组" aria-label="编辑备注与标签" onClick={onEdit}>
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
