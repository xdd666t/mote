import React from "react";
import { AlertTriangle, Clock, Copy, Edit3, ExternalLink } from "lucide-react";
import type {
  AntigravityAccountRecord,
  CodexAccountRecord,
  CursorAccountRecord,
  KiroAccountRecord,
  QoderAccountRecord,
  TraeAccountRecord,
  WorkBuddyAccountRecord,
} from "../types";
import { MoteBadge, MoteButton, MoteDialogFrame, MoteProgressBar } from "@mote/core-design-system";
import {
  formatAntigravityTier,
  formatCredits,
  formatRemainingDuration,
  formatShortDateTime,
  maskIdentity,
  planBadgeTone,
  quotaTone,
} from "../platformMeta";
import { detectAntigravityCloudCodeRestriction, getAntigravityForbiddenHint } from "../cards/antigravityErrorAction";
import { formatLiveQuotaTooltip, getEffectiveAntigravityQuota, getEffectiveCodexQuota } from "../quotaEffective";
import {
  CursorDetailBody,
  KiroDetailBody,
  QoderDetailBody,
  TraeDetailBody,
} from "./PlatformDetailSections";

export type ResolvedDetailAccount =
  | { readonly platform: "codex"; readonly record: CodexAccountRecord }
  | { readonly platform: "antigravity"; readonly record: AntigravityAccountRecord }
  | { readonly platform: "workbuddy"; readonly record: WorkBuddyAccountRecord }
  | { readonly platform: "trae"; readonly record: TraeAccountRecord }
  | { readonly platform: "qoder"; readonly record: QoderAccountRecord }
  | { readonly platform: "kiro"; readonly record: KiroAccountRecord }
  | { readonly platform: "cursor"; readonly record: CursorAccountRecord };

const WBGroupKindLabel: Record<string, string> = {
  planBase: "套餐基础",
  planBonus: "套餐赠送",
  benefit: "奖励权益",
  addon: "加量包",
};

export const AccountDetailDialog: React.FC<{
  readonly detail: ResolvedDetailAccount | null;
  readonly section?: "all" | "models";
  readonly groupName?: string;
  readonly privacyMode: boolean;
  readonly nowMs: number;
  readonly onClose: () => void;
  readonly onCopyText: (text: string, label?: string) => void;
  readonly onOpenExternal: (url: string) => void;
  readonly onOpenEdit: () => void;
}> = ({ detail, section = "all", groupName, privacyMode, nowMs, onClose, onCopyText, onOpenExternal, onOpenEdit }) => {
  const title = detail
    ? detail.platform === "codex"
      ? "Codex 账号详情"
      : detail.platform === "antigravity"
        ? section === "models"
          ? "Antigravity 模型配额列表"
          : "Antigravity 全量模型与配额详情"
        : detail.platform === "workbuddy"
          ? "WorkBuddy 积分包与签到详情"
          : detail.platform === "trae"
            ? "Trae 账号与配额详情"
            : detail.platform === "qoder"
              ? "Qoder 渠道隔离与配额详情"
              : detail.platform === "kiro"
                ? "Kiro Credits 与 AWS 授权详情"
                : "Cursor 订阅与计费钱包详情"
    : "账号详情";

  const identity = detail
    ? detail.platform === "workbuddy"
      ? detail.record.nickname || detail.record.email || detail.record.uid || detail.record.id
      : detail.platform === "trae"
        ? detail.record.nickname || detail.record.email || detail.record.userId || detail.record.id
        : detail.platform === "qoder"
          ? detail.record.displayName || detail.record.email || detail.record.userId || detail.record.id
          : detail.platform === "kiro"
            ? detail.record.email || detail.record.userId || detail.record.id
            : detail.platform === "cursor"
              ? detail.record.email || detail.record.name || detail.record.authId || detail.record.id
              : detail.record.email || detail.record.displayName || detail.record.id
    : "";

  return (
    <MoteDialogFrame
      open={Boolean(detail)}
      onClose={onClose}
      title={title}
      subtitle={detail ? `${maskIdentity(identity, privacyMode)}${groupName ? ` · ${groupName}` : ""}` : undefined}
      size="md"
      fixedHeight="520px"
      footer={
        <>
          <MoteButton variant="secondary" icon={<Copy size={13} />} onClick={() => onCopyText(identity, "账号标识")}>
            复制账号
          </MoteButton>
          <MoteButton variant="primary" icon={<Edit3 size={13} />} onClick={onOpenEdit}>
            编辑资料
          </MoteButton>
        </>
      }
    >
      {detail?.platform === "codex" && <CodexDetailBody rec={detail.record} nowMs={nowMs} />}
      {detail?.platform === "antigravity" && (
        <AntigravityDetailBody
          rec={detail.record}
          modelsOnly={section === "models"}
          nowMs={nowMs}
          onOpenExternal={onOpenExternal}
          onCopyText={onCopyText}
        />
      )}
      {detail?.platform === "workbuddy" && <WorkBuddyDetailBody rec={detail.record} nowMs={nowMs} />}
      {detail?.platform === "trae" && <TraeDetailBody rec={detail.record} nowMs={nowMs} />}
      {detail?.platform === "qoder" && (
        <QoderDetailBody rec={detail.record} nowMs={nowMs} onOpenExternal={onOpenExternal} />
      )}
      {detail?.platform === "kiro" && <KiroDetailBody rec={detail.record} nowMs={nowMs} />}
      {detail?.platform === "cursor" && <CursorDetailBody rec={detail.record} nowMs={nowMs} />}
    </MoteDialogFrame>
  );
};

const MetaRow: React.FC<{ readonly label: string; readonly value?: string }> = ({ label, value }) => {
  if (!value) return null;
  return (
    <div className="flex items-center justify-between gap-2 text-xs">
      <span className="shrink-0" style={{ color: "var(--mote-text-tertiary)" }}>{label}</span>
      <span className="truncate font-mono text-[11px]" style={{ color: "var(--mote-text-primary)" }}>{value}</span>
    </div>
  );
};

const CodexDetailBody: React.FC<{ readonly rec: CodexAccountRecord; readonly nowMs: number }> = ({ rec, nowMs }) => {
  const q = rec.quota;
  const eff = getEffectiveCodexQuota(q, nowMs);
  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-col gap-1.5 rounded-[11px] p-3" style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}>
        <MetaRow label="认证模式" value={rec.authMode === "apikey" ? "API Key" : "ChatGPT OAuth"} />
        <MetaRow label="套餐类型" value={(rec.planType || "--").toUpperCase()} />
        <MetaRow label="工作区名称" value={rec.accountName} />
        <MetaRow label="账号结构" value={rec.accountStructure} />
        <MetaRow label="订阅到期" value={rec.subscriptionActiveUntil?.slice(0, 19)} />
        <MetaRow label="Account ID" value={rec.accountId} />
        <MetaRow label="Organization ID" value={rec.organizationId} />
        <MetaRow label="API Base URL" value={rec.apiBaseUrl} />
        <MetaRow label="默认模型" value={rec.apiModel} />
        <MetaRow label="Token 代数" value={rec.tokenGeneration ? `v${rec.tokenGeneration}` : undefined} />
        <MetaRow label="最近刷新" value={formatShortDateTime(rec.lastRefreshedAt)} />
        <MetaRow label="最近切号" value={formatShortDateTime(rec.lastSwitchedAt)} />
      </div>

      {q && eff && (
        <div className="grid grid-cols-2 gap-2.5">
          {eff.hourly && (
            <div className="rounded-[10px] p-3" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
              <div className="flex justify-between text-xs font-semibold">
                <span>5h 主窗口</span>
                <span className="font-mono tabular-nums">{eff.hourly.percentage}%</span>
              </div>
              <div className="my-1.5"><MoteProgressBar percent={eff.hourly.percentage} tone={quotaTone(eff.hourly.percentage)} height={5} /></div>
              <div className="font-mono text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                {eff.hourly.resetLabel}
              </div>
              {formatLiveQuotaTooltip(eff.hourly.live) && (
                <div className="mt-1 text-[10px] leading-4" style={{ color: "var(--mote-text-secondary)" }}>
                  {formatLiveQuotaTooltip(eff.hourly.live)}
                </div>
              )}
            </div>
          )}
          {eff.weekly && (
            <div className="rounded-[10px] p-3" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
              <div className="flex justify-between text-xs font-semibold">
                <span>7d 周窗口</span>
                <span className="font-mono tabular-nums">{eff.weekly.percentage}%</span>
              </div>
              <div className="my-1.5"><MoteProgressBar percent={eff.weekly.percentage} tone={quotaTone(eff.weekly.percentage)} height={5} /></div>
              <div className="font-mono text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                {eff.weekly.resetLabel}
              </div>
              {formatLiveQuotaTooltip(eff.weekly.live) && (
                <div className="mt-1 text-[10px] leading-4" style={{ color: "var(--mote-text-secondary)" }}>
                  {formatLiveQuotaTooltip(eff.weekly.live)}
                </div>
              )}
            </div>
          )}
        </div>
      )}
    </div>
  );
};

const AntigravityDetailBody: React.FC<{
  readonly rec: AntigravityAccountRecord;
  readonly modelsOnly?: boolean;
  readonly nowMs: number;
  readonly onOpenExternal: (url: string) => void;
  readonly onCopyText: (text: string, label?: string) => void;
}> = ({ rec, modelsOnly = false, nowMs, onOpenExternal, onCopyText }) => {
  const q = rec.quota;
  const effBuckets = getEffectiveAntigravityQuota(q?.buckets, nowMs).buckets;
  const models = q?.models ?? [];
  const credits = q?.credits ?? [];
  return (
    <div className="flex flex-col gap-3">
      {!modelsOnly && (
        <div className="flex flex-col gap-1.5 rounded-[11px] p-3" style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}>
          <MetaRow label="订阅等级" value={formatAntigravityTier(q?.subscriptionTier)} />
          <MetaRow label="GCP Project ID" value={rec.projectId || q?.projectId} />
          <MetaRow label="GCP Terms of Service" value={rec.isGcpTos ? "是" : "否"} />
          <MetaRow label="Refresh Token" value={rec.hasRefreshToken ? "已加密存储" : "缺失"} />
          <MetaRow label="最近刷新" value={formatShortDateTime(rec.lastRefreshedAt)} />
          <MetaRow label="最近切号" value={formatShortDateTime(rec.lastSwitchedAt)} />
        </div>
      )}

      {rec.validationUrl ? (
        <div className="flex flex-wrap items-center gap-2">
          <MoteButton size="sm" variant="secondary" icon={<ExternalLink size={12} />} onClick={() => onOpenExternal(rec.validationUrl!)}>
            打开 Google 账号验证链接
          </MoteButton>
          <MoteButton
            size="sm"
            variant="ghost"
            data-testid="detail-copy-validation-url"
            icon={<Copy size={12} />}
            onClick={() => onCopyText(rec.validationUrl!, "验证链接（可粘贴到其他浏览器打开）")}
          >
            复制验证链接
          </MoteButton>
        </div>
      ) : detectAntigravityCloudCodeRestriction(rec) ? (
        <div
          className="rounded-[9px] px-3 py-2 text-xs leading-5"
          style={{ backgroundColor: "var(--mote-warning-soft)", color: "var(--mote-warning)" }}
        >
          {getAntigravityForbiddenHint(rec)}
        </div>
      ) : null}

      {credits.length > 0 && (
        <div className="flex flex-wrap gap-2">
          {credits.map((c, idx) => (
            <MoteBadge key={`${c.creditType}-${idx}`} tone="accent">
              {c.creditType}: {c.amount}
            </MoteBadge>
          ))}
        </div>
      )}

      {!modelsOnly && effBuckets.length > 0 && (
        <div className="grid grid-cols-2 gap-2">
          {effBuckets.map(({ bucket, effective }) => {
            const liveLine = formatLiveQuotaTooltip(effective.live);
            return (
              <div key={bucket.key} className="rounded-[10px] p-2.5" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
                <div className="flex items-center justify-between gap-2 text-xs font-semibold">
                  <span className="truncate">{bucket.label}</span>
                  <span className="font-mono tabular-nums">{effective.percentage}%</span>
                </div>
                <div className="my-1.5">
                  <MoteProgressBar percent={effective.percentage} tone={quotaTone(effective.percentage)} height={4} />
                </div>
                <div className="font-mono text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                  {effective.resetLabel}
                </div>
                {liveLine && (
                  <div className="mt-1 text-[10px] leading-4" style={{ color: "var(--mote-text-secondary)" }}>
                    {liveLine}
                  </div>
                )}
              </div>
            );
          })}
        </div>
      )}

      <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
        全部模型配额明细 ({models.length})
      </div>
      {models.length === 0 ? (
        <div className="py-6 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
          尚未拉取模型明细，请先点击刷新。
        </div>
      ) : (
        <div className="flex flex-col gap-1.5">
          {models.map((m) => (
            <div key={m.name} className="flex flex-col gap-1 rounded-[9px] px-3 py-2" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
              <div className="flex items-center justify-between gap-2 text-xs">
                <span className="truncate font-medium" style={{ color: "var(--mote-text-primary)" }}>{m.displayName}</span>
                <span className="font-mono font-semibold tabular-nums">{m.percentage}%</span>
              </div>
              <MoteProgressBar percent={m.percentage} tone={quotaTone(m.percentage)} height={4} />
              <div className="flex items-center justify-between text-[10px] font-mono" style={{ color: "var(--mote-text-tertiary)" }}>
                <span>{m.name}</span>
                <span>{m.resetAt && m.resetAt > nowMs ? `${formatRemainingDuration(m.resetAt, nowMs)}后重置` : "--"}</span>
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  );
};

const WorkBuddyDetailBody: React.FC<{ readonly rec: WorkBuddyAccountRecord; readonly nowMs: number }> = ({ rec, nowMs }) => {
  const q = rec.quota;
  const packages = q?.packages ?? [];
  return (
    <div className="flex flex-col gap-3">
      <div className="flex items-center justify-between rounded-[11px] px-3.5 py-2.5" style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}>
        <div>
          <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>总剩余可用积分（对齐 resourceSummary.Packages）</div>
          <div className="mt-0.5 flex items-center gap-2">
            <span className="font-mono text-xl font-bold tabular-nums" style={{ color: "var(--mote-text-primary)" }}>
              {q?.unlimited ? "无限制" : formatCredits(q?.totalLeft)}
            </span>
            <MoteBadge tone={planBadgeTone(q?.planBadge)}>{q?.planLabel || "国内版"}</MoteBadge>
          </div>
        </div>
        {q && q.expiring24h > 0 && (
          <div className="flex items-center gap-1.5 rounded-[9px] px-2.5 py-1.5 text-xs font-medium" style={{ backgroundColor: "var(--mote-warning-soft)", color: "var(--mote-warning)" }}>
            <AlertTriangle size={13} />
            24h 到期 {formatCredits(q.expiring24h)}
          </div>
        )}
      </div>

      <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
        活跃积分包明细 ({packages.length})
      </div>
      {packages.length === 0 ? (
        <div className="py-6 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
          暂无活跃积分包明细，请先刷新该账号。
        </div>
      ) : (
        <div className="flex flex-col gap-2">
          {packages.map((pkg, idx) => {
            const pct = pkg.unlimited ? 100 : pkg.total > 0 ? Math.round((pkg.left / pkg.total) * 100) : 0;
            const usesExpiry = pkg.groupKind === "benefit" || pkg.groupKind === "addon";
            const timeMs = usesExpiry ? pkg.expireAt : pkg.refreshAt;
            const soon = usesExpiry && Boolean(pkg.expireAt) && (pkg.expireAt ?? 0) - nowMs <= 86_400_000;
            return (
              <div
                key={`${pkg.id}-${idx}`}
                className="flex flex-col gap-1.5 rounded-[10px] px-3 py-2"
                style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
              >
                <div className="flex items-center justify-between gap-2">
                  <div className="flex min-w-0 items-center gap-2">
                    <span className="truncate text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>{pkg.name}</span>
                    <MoteBadge tone={soon ? "warning" : "neutral"}>{WBGroupKindLabel[pkg.groupKind] ?? pkg.groupKind}</MoteBadge>
                  </div>
                  <span className="shrink-0 font-mono text-xs font-semibold tabular-nums" style={{ color: "var(--mote-text-primary)" }}>
                    {pkg.unlimited ? "无限制" : `${formatCredits(pkg.left)} / ${formatCredits(pkg.total)}`}
                  </span>
                </div>
                <MoteProgressBar percent={pct} tone={pkg.unlimited ? "success" : quotaTone(pct)} height={4} />
                <div className="flex items-center justify-between text-[10px]" style={{ color: soon ? "var(--mote-warning)" : "var(--mote-text-tertiary)" }}>
                  <span className="font-mono">{pkg.packageCode}</span>
                  {timeMs && timeMs > 0 ? (
                    <span className="inline-flex items-center gap-1 font-mono tabular-nums">
                      <Clock size={10} />
                      {usesExpiry ? "到期" : "刷新"} {formatShortDateTime(timeMs)} ({formatRemainingDuration(timeMs, nowMs)})
                    </span>
                  ) : (
                    <span>长期有效</span>
                  )}
                </div>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
};
