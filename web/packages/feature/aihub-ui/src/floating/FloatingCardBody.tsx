import React from "react";
import { Clock } from "lucide-react";
import {
  formatCentsUSD,
  formatQoderChannelLabel,
  formatTraeVariantLabel,
  type AntigravityAccountRecord,
  type CodexAccountRecord,
  type CursorAccountRecord,
  type KiroAccountRecord,
  type QoderAccountRecord,
  type TraeAccountRecord,
  type WorkBuddyAccountRecord,
} from "@mote/aihub-core";
import { MoteBadge, MoteProgressBar } from "@mote/core-design-system";
import {
  formatAntigravityTier,
  formatCredits,
  formatRemainingDuration,
  maskIdentity,
  planBadgeTone,
  quotaTone,
} from "@mote/aihub-core";
import { formatLiveQuotaTooltip, getEffectiveAntigravityQuota, getEffectiveCodexQuota } from "@mote/aihub-core";

export const EmptyFloatingBody: React.FC<{ readonly label: string }> = ({ label }) => (
  <div className="py-3 text-center text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
    {label}
  </div>
);

export const FloatingCodexBody: React.FC<{
  readonly account: CodexAccountRecord;
  readonly privacy: boolean;
  readonly nowMs: number;
}> = ({ account, privacy, nowMs }) => {
  const eff = getEffectiveCodexQuota(account.quota, nowMs);
  const plan = (account.planType || (account.authMode === "apikey" ? "API KEY" : "CHATGPT")).toUpperCase();
  return (
    <>
      <div className="flex items-center justify-between gap-2">
        <span className="truncate text-xs font-semibold">{maskIdentity(account.displayName || account.email, privacy)}</span>
        <MoteBadge tone={planBadgeTone(plan)}>{plan}</MoteBadge>
      </div>
      {eff ? (
        <div className="grid grid-cols-2 gap-1.5">
          {eff.hourly && (
            <FloatingMeter
              label="5h"
              pct={eff.hourly.percentage}
              hint={eff.hourly.resetLabel}
              tooltip={formatLiveQuotaTooltip(eff.hourly.live)}
            />
          )}
          {eff.weekly && (
            <FloatingMeter
              label="7d"
              pct={eff.weekly.percentage}
              hint={eff.weekly.resetLabel}
              tooltip={formatLiveQuotaTooltip(eff.weekly.live)}
            />
          )}
        </div>
      ) : (
        <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
          {account.authMode === "apikey" ? `API Key ${account.apiKeyMasked || ""}` : "待刷新配额"}
        </div>
      )}
    </>
  );
};

export const FloatingAGBody: React.FC<{
  readonly account: AntigravityAccountRecord;
  readonly privacy: boolean;
  readonly nowMs: number;
}> = ({ account, privacy, nowMs }) => {
  const eff = getEffectiveAntigravityQuota(account.quota?.buckets, nowMs);
  const tier = formatAntigravityTier(account.quota?.subscriptionTier);
  return (
    <>
      <div className="flex items-center justify-between gap-2">
        <span className="truncate text-xs font-semibold">{maskIdentity(account.email || account.displayName, privacy)}</span>
        <MoteBadge tone={planBadgeTone(tier)}>{tier}</MoteBadge>
      </div>
      {eff.buckets.length > 0 ? (
        <div className="grid grid-cols-2 gap-1.5">
          {eff.buckets.slice(0, 4).map(({ bucket, effective }) => (
            <FloatingMeter
              key={bucket.key}
              label={bucket.label}
              pct={effective.percentage}
              hint={effective.resetLabel}
              tooltip={formatLiveQuotaTooltip(effective.live)}
            />
          ))}
        </div>
      ) : (
        <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
          待刷新模型配额
        </div>
      )}
    </>
  );
};

export const FloatingWBBody: React.FC<{
  readonly account: WorkBuddyAccountRecord;
  readonly privacy: boolean;
}> = ({ account, privacy }) => {
  const q = account.quota;
  return (
    <>
      <div className="flex items-center justify-between gap-2">
        <span className="truncate text-xs font-semibold">
          {maskIdentity(account.nickname || account.email || account.uid, privacy)}
        </span>
        <MoteBadge tone={planBadgeTone(q?.planBadge)}>{q?.planLabel || "待刷新"}</MoteBadge>
      </div>
      <div className="flex items-baseline justify-between gap-2">
        <span className="font-mono text-[16px] font-bold tabular-nums">
          {q?.unlimited ? "无限制" : q?.hasTotalLeft ? `${formatCredits(q.totalLeft)} 积分` : "--"}
        </span>
        {q && q.expiring24h > 0 && <MoteBadge tone="warning">24h到期 {formatCredits(q.expiring24h)}</MoteBadge>}
      </div>
    </>
  );
};

export const FloatingTraeBody: React.FC<{
  readonly account: TraeAccountRecord;
  readonly privacy: boolean;
  readonly nowMs: number;
}> = ({ account, privacy, nowMs }) => {
  const q = account.quota;
  const plan = (q?.planLabel || account.planType || formatTraeVariantLabel(account.variant)).toUpperCase();
  const pct = q?.creditsUnlimited ? 100 : q?.hasUsage ? q.remainingPercent : 0;
  const resetAt = q?.resetAt || q?.nextBillingAt;
  return (
    <>
      <div className="flex items-center justify-between gap-2">
        <span className="truncate text-xs font-semibold">
          {maskIdentity(account.nickname || account.email || account.userId, privacy)}
        </span>
        <MoteBadge tone={planBadgeTone(plan)}>{plan}</MoteBadge>
      </div>
      {q?.hasUsage || q?.creditsUnlimited ? (
        <FloatingMeter
          label={formatTraeVariantLabel(account.variant)}
          pct={pct}
          hint={resetAt && resetAt > nowMs ? `${formatRemainingDuration(resetAt, nowMs)}后重置` : "正常"}
        />
      ) : (
        <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>待刷新配额</div>
      )}
    </>
  );
};

export const FloatingQoderBody: React.FC<{
  readonly account: QoderAccountRecord;
  readonly privacy: boolean;
  readonly nowMs: number;
}> = ({ account, privacy, nowMs }) => {
  const q = account.quota;
  const plan = (q?.planTag || account.planType || formatQoderChannelLabel(account.channel)).toUpperCase();
  return (
    <>
      <div className="flex items-center justify-between gap-2">
        <span className="truncate text-xs font-semibold">
          {maskIdentity(account.displayName || account.email || account.userId, privacy)}
        </span>
        <MoteBadge tone={planBadgeTone(plan)}>{plan}</MoteBadge>
      </div>
      {q?.hasUsage ? (
        <FloatingMeter
          label={formatQoderChannelLabel(account.channel)}
          pct={q.remainingPercent}
          hint={q.expiresAt && q.expiresAt > nowMs ? `${formatRemainingDuration(q.expiresAt, nowMs)}后到期` : "正常"}
        />
      ) : (
        <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>待刷新配额</div>
      )}
    </>
  );
};

export const FloatingKiroBody: React.FC<{
  readonly account: KiroAccountRecord;
  readonly privacy: boolean;
  readonly nowMs: number;
}> = ({ account, privacy, nowMs }) => {
  const q = account.quota;
  const plan = (q?.planName || q?.planTier || "FREE").toUpperCase();
  return (
    <>
      <div className="flex items-center justify-between gap-2">
        <span className="truncate text-xs font-semibold">{maskIdentity(account.email || account.userId, privacy)}</span>
        <MoteBadge tone={account.isBanned ? "danger" : planBadgeTone(plan)}>{account.isBanned ? "已暂停" : plan}</MoteBadge>
      </div>
      {q?.hasCredits ? (
        <FloatingMeter
          label={`Credits ${formatCredits(q.creditsRemaining)}/${formatCredits(q.creditsTotal)}`}
          pct={q.remainingPercent}
          hint={q.usageResetAt && q.usageResetAt > nowMs ? `${formatRemainingDuration(q.usageResetAt, nowMs)}后重置` : "正常"}
        />
      ) : (
        <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
          {account.isBanned ? "账号已暂停" : "待刷新 Credits"}
        </div>
      )}
    </>
  );
};

export const FloatingCursorBody: React.FC<{
  readonly account: CursorAccountRecord;
  readonly privacy: boolean;
  readonly nowMs: number;
}> = ({ account, privacy, nowMs }) => {
  const q = account.quota;
  const plan = (q?.planLabel || q?.planBadge || account.membershipType || "FREE").toUpperCase();
  const walletHint = q?.credits?.balanceCents !== undefined ? `钱包 ${formatCentsUSD(q.credits.balanceCents)}` : "";
  return (
    <>
      <div className="flex items-center justify-between gap-2">
        <span className="truncate text-xs font-semibold">
          {maskIdentity(account.email || account.name || account.authId, privacy)}
        </span>
        <MoteBadge tone={account.isBanned ? "danger" : planBadgeTone(plan)}>{plan}</MoteBadge>
      </div>
      {q?.hasUsage || q?.isUnlimited ? (
        <FloatingMeter
          label={q.allowancePeriod === "weekly" ? "周窗口" : "月窗口"}
          pct={q.isUnlimited ? 100 : q.remainingPercent}
          hint={
            walletHint ||
            (q.allowanceResetAt && q.allowanceResetAt > nowMs
              ? `${formatRemainingDuration(q.allowanceResetAt, nowMs)}后重置`
              : "正常")
          }
        />
      ) : (
        <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
          {walletHint || "待刷新配额"}
        </div>
      )}
    </>
  );
};

const FloatingMeter: React.FC<{
  readonly label: string;
  readonly pct: number;
  readonly hint: string;
  readonly tooltip?: string;
}> = ({ label, pct, hint, tooltip }) => {
  const tone = quotaTone(pct);
  return (
    <div title={tooltip} className="flex flex-col gap-1 rounded-[7px] px-2 py-1" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
      <div className="flex items-center justify-between gap-1 text-[10px]">
        <span className="truncate" style={{ color: "var(--mote-text-secondary)" }}>
          {label}
        </span>
        <span
          className="font-mono font-bold tabular-nums"
          style={{
            color:
              tone === "danger"
                ? "var(--mote-danger)"
                : tone === "warning"
                  ? "var(--mote-warning)"
                  : "var(--mote-text-primary)",
          }}
        >
          {pct}%
        </span>
      </div>
      <MoteProgressBar percent={pct} tone={tone} height={3} />
      <div className="flex items-center gap-0.5 truncate font-mono text-[9px]" style={{ color: "var(--mote-text-tertiary)" }}>
        <Clock size={8} className="shrink-0 opacity-75" />
        <span className="truncate">{hint}</span>
      </div>
    </div>
  );
};
