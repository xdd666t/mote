import React from "react";
import {
  AlertTriangle,
  Clock,
  Copy,
  ExternalLink,
} from "lucide-react";
import type { AntigravityAccountRecord } from "@mote/aihub-core";
import { MoteBadge, MoteProgressBar } from "@mote/core-design-system";
import {
  formatAntigravityTier,
  maskIdentity,
  planBadgeTone,
  quotaTone,
} from "@mote/aihub-core";
import { formatLiveQuotaTooltip, getEffectiveAntigravityQuota } from "@mote/aihub-core";
import { AccountCardFooter } from "../shared/AccountCardFooter";
import { AccountCardHeader } from "../shared/AccountCardHeader";
import { AntigravityCliActionButton } from "./AntigravityCliActionButton";
import { getAntigravityForbiddenHint, resolveAntigravityAlertAction } from "@mote/aihub-core";
import { SortableCardShell } from "../shared/SortableCardShell";
import type { AGAccountUsageSummary } from "@mote/aihub-core";
import { AntigravityUsageStrip } from "@mote/aihub-usage";

export interface AntigravityAccountCardProps {
  readonly account: AntigravityAccountRecord;
  readonly groupName?: string;
  readonly isActive: boolean;
  readonly selected: boolean;
  readonly isRefreshing: boolean;
  readonly isSwitching: boolean;
  readonly privacyMode: boolean;
  readonly restartOnSwitch?: boolean;
  readonly sortable: boolean;
  readonly nowMs: number;
  readonly agyCliInstalling?: boolean;
  readonly agyCliReady?: boolean;
  readonly usageSummary?: AGAccountUsageSummary;
  readonly usageCurrency?: string;
  readonly usageFxRate?: number;
  readonly onOpenUsage?: () => void;
  readonly onToggleSelect: () => void;
  readonly onCopyIdentity: () => void;
  readonly onOpenDetail: () => void;
  readonly onOpenModels: () => void;
  readonly onSwitch: () => void;
  readonly onOpenLaunchOptions?: () => void;
  readonly onRefresh: () => void;
  readonly onReauth: () => void;
  readonly onInstallAgyCli?: () => void;
  readonly onOpenValidation: (url: string) => void;
  readonly onCopyValidation?: (url: string) => void;
  readonly onExport?: () => void;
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
  restartOnSwitch = true,
  sortable,
  nowMs,
  agyCliInstalling = false,
  agyCliReady = false,
  usageSummary,
  usageCurrency = "USD",
  usageFxRate = 1,
  onOpenUsage,
  onToggleSelect,
  onCopyIdentity,
  onOpenDetail,
  onOpenModels,
  onSwitch,
  onOpenLaunchOptions,
  onRefresh,
  onReauth,
  onInstallAgyCli,
  onOpenValidation,
  onCopyValidation,
  onExport,
  onEdit,
  onDelete,
}) => {
  const q = account.quota;
  const tier = formatAntigravityTier(q?.subscriptionTier);
  const eff = getEffectiveAntigravityQuota(q?.buckets, nowMs);
  const models = q?.models ?? [];
  const credits = q?.credits ?? [];
  const title = maskIdentity(account.email || account.displayName, privacyMode);
  const subtitle = [credits.length > 0 ? `AI Credits ${credits[0]?.amount}` : "", account.notes]
    .filter(Boolean)
    .join(" · ");
  const alertAction = resolveAntigravityAlertAction(account, {
    agyCliReady,
    agyCliInstalling,
    hasInstallHandler: Boolean(onInstallAgyCli),
  });

  return (
    <SortableCardShell id={account.id} sortable={sortable} isActive={isActive} selected={selected} testId={`ag-card-${account.id}`}>
      <AccountCardHeader
        platform="antigravity"
        title={title}
        subtitle={subtitle}
        copyLabel="复制邮箱"
        selected={selected}
        groupName={groupName}
        tags={account.tags}
        onToggleSelect={onToggleSelect}
        onCopyIdentity={onCopyIdentity}
        badges={
          <>
            {account.pendingOAuth && <MoteBadge tone="warning">待授权</MoteBadge>}
            {account.disabled && <MoteBadge tone="danger">已失效</MoteBadge>}
            <MoteBadge tone={planBadgeTone(tier)}>{tier}</MoteBadge>
            {isActive && <MoteBadge tone="success" dot>当前</MoteBadge>}
          </>
        }
      />

      {/* 分组配额桶（Gemini / Claude · 5h / Weekly） */}
      {eff.buckets.length > 0 ? (
        <div className="grid grid-cols-2 gap-2">
          {eff.buckets.map(({ bucket: b, effective }) => {
            const pct = effective.percentage;
            const tone = quotaTone(pct);
            const danger = tone === "danger";
            const liveTip = formatLiveQuotaTooltip(effective.live, usageCurrency, usageFxRate);
            return (
              <div
                key={b.key}
                title={liveTip}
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
                    style={{
                      color: danger
                        ? "var(--mote-danger)"
                        : tone === "warning"
                          ? "var(--mote-warning)"
                          : effective.predictedRestored
                            ? "var(--mote-success)"
                            : "var(--mote-text-primary)",
                    }}
                  >
                    {pct}%
                  </span>
                </div>
                <MoteProgressBar percent={pct} tone={tone} height={4} />
                <div
                  className="flex items-center gap-1 truncate font-mono text-[10px] leading-[14px] tabular-nums"
                  style={{ color: effective.expiredReset ? "var(--mote-success)" : "var(--mote-text-tertiary)" }}
                >
                  <Clock size={10} className="shrink-0 opacity-75" />
                  <span className="truncate">{effective.resetLabel}</span>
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
              ? getAntigravityForbiddenHint(account)
              : "尚未拉取分组配额，点击刷新获取 Gemini / Claude 余量。"}
        </div>
      )}

      {/* 缺少 aicode Scope 预警条 */}
      {account.scopeWarning && !(account.requiresReauth || account.disabled || q?.isForbidden || account.pendingOAuth || account.quotaError) && (
        <div
          data-testid={`ag-scope-warn-${account.id}`}
          className="flex items-center justify-between gap-2 rounded-[9px] px-2.5 py-1.5 text-[11px]"
          style={{ backgroundColor: "var(--mote-warning-soft)", color: "var(--mote-warning)" }}
        >
          <span className="flex min-w-0 items-center gap-1.5 truncate">
            <AlertTriangle size={12} className="shrink-0" />
            <span className="truncate">{account.scopeWarning}</span>
          </span>
          <button
            type="button"
            onPointerDown={(e) => e.stopPropagation()}
            onClick={onReauth}
            className="shrink-0 font-semibold underline cursor-pointer"
          >
            重新授权
          </button>
        </div>
      )}

      {/* 403 验证 / CLI 缺失 / 失效告警条 */}
      {(account.requiresReauth || account.disabled || q?.isForbidden || account.pendingOAuth || account.quotaError) && (
        <div
          className="flex items-center justify-between gap-2 rounded-[9px] px-2.5 py-1.5 text-[11px]"
          style={{ backgroundColor: "var(--mote-danger-soft)", color: "var(--mote-danger)" }}
        >
          <span className="flex min-w-0 items-center gap-1.5 truncate">
            <AlertTriangle size={12} className="shrink-0" />
            <span className="truncate">
              {account.disabledReason ||
                account.quotaError ||
                account.reauthReason ||
                (account.pendingOAuth ? "该账号尚未绑定 OAuth 凭据" : "账号需重新验证或授权")}
            </span>
          </span>
          <div className="flex shrink-0 items-center gap-2">
            {account.validationUrl && (
              <>
                {onCopyValidation && (
                  <button
                    type="button"
                    data-testid={`ag-copy-validation-${account.id}`}
                    title="复制验证链接，可粘贴到其他浏览器打开"
                    onPointerDown={(e) => e.stopPropagation()}
                    onClick={() => onCopyValidation(account.validationUrl!)}
                    className="inline-flex items-center gap-0.5 font-semibold underline cursor-pointer"
                  >
                    <Copy size={10} />
                    复制链接
                  </button>
                )}
                <button
                  type="button"
                  onPointerDown={(e) => e.stopPropagation()}
                  onClick={() => onOpenValidation(account.validationUrl!)}
                  className="inline-flex items-center gap-0.5 font-semibold underline cursor-pointer"
                >
                  去验证
                  <ExternalLink size={10} />
                </button>
              </>
            )}
            {(alertAction?.kind === "install_cli" || alertAction?.kind === "refresh") && (
              <AntigravityCliActionButton
                action={alertAction}
                testIdPrefix="ag"
                accountId={account.id}
                isRefreshing={isRefreshing}
                onInstall={onInstallAgyCli}
                onRefresh={onRefresh}
              />
            )}
            {alertAction?.kind === "reauth" && (
              <button
                type="button"
                data-testid={`ag-reauth-${account.id}`}
                onPointerDown={(e) => e.stopPropagation()}
                onClick={onReauth}
                className="font-semibold underline cursor-pointer"
              >
                {alertAction.label}
              </button>
            )}
          </div>
        </div>
      )}

      {/* 本轮周用量与预测周额度摘要行（点击打开统计浮窗） */}
      <AntigravityUsageStrip
        accountId={account.id}
        tier={tier}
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
        switchDisabled={isSwitching || Boolean(account.pendingOAuth && !account.hasRefreshToken)}
        onSwitch={onSwitch}
        launchOptionsTitle="选择 Desktop / IDE / CLI 启动方式"
        launchOptionsAriaLabel="切号与启动选项"
        onOpenLaunchOptions={onOpenLaunchOptions}
        exportTestId={`ag-export-${account.id}`}
        onExport={onExport}
        onRefresh={onRefresh}
        moreButtonTestId={`ag-more-${account.id}`}
        modelsCount={models.length}
        modelsTestId={`ag-models-${account.id}`}
        onOpenModels={onOpenModels}
        onOpenDetail={onOpenDetail}
        onEdit={onEdit}
        onDelete={onDelete}
      />
    </SortableCardShell>
  );
};
