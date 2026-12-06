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

export const ActiveCodexSummary: React.FC<{
  readonly account: CodexAccountRecord;
  readonly privacyMode: boolean;
  readonly nowMs: number;
}> = ({ account, privacyMode, nowMs }) => {
  const isApiKey = account.authMode === "apikey";
  const plan = (account.planType || (isApiKey ? "API KEY" : "CHATGPT")).toUpperCase();
  const eff = getEffectiveCodexQuota(account.quota, nowMs);

  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-center justify-between gap-2">
        <span className="truncate text-[13px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
          {maskIdentity(account.displayName || account.email, privacyMode)}
        </span>
        <MoteBadge tone={planBadgeTone(plan)}>{plan}</MoteBadge>
      </div>
      {isApiKey ? (
        <div className="font-mono text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
          API Key · {account.apiKeyMasked || "sk-••••"}
        </div>
      ) : eff ? (
        <div className="grid grid-cols-2 gap-2">
          {eff.hourly && (
            <MiniQuotaCell
              label="5h 主窗口"
              pct={eff.hourly.percentage}
              hint={eff.hourly.resetLabel}
              tooltip={formatLiveQuotaTooltip(eff.hourly.live)}
            />
          )}
          {eff.weekly && (
            <MiniQuotaCell
              label="7d 周窗口"
              pct={eff.weekly.percentage}
              hint={eff.weekly.resetLabel}
              tooltip={formatLiveQuotaTooltip(eff.weekly.live)}
            />
          )}
        </div>
      ) : (
        <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
          尚未拉取配额，点击右上角刷新
        </div>
      )}
    </div>
  );
};

export const ActiveAntigravitySummary: React.FC<{
  readonly account: AntigravityAccountRecord;
  readonly privacyMode: boolean;
  readonly nowMs: number;
}> = ({ account, privacyMode, nowMs }) => {
  const tier = formatAntigravityTier(account.quota?.subscriptionTier);
  const eff = getEffectiveAntigravityQuota(account.quota?.buckets, nowMs);

  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-center justify-between gap-2">
        <span className="truncate text-[13px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
          {maskIdentity(account.email || account.displayName, privacyMode)}
        </span>
        <MoteBadge tone={planBadgeTone(tier)}>{tier}</MoteBadge>
      </div>
      {eff.buckets.length > 0 ? (
        <div className="grid grid-cols-2 gap-2">
          {eff.buckets.slice(0, 4).map(({ bucket, effective }) => (
            <MiniQuotaCell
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
          {account.quota?.isForbidden ? "账号受限，需验证" : "尚未拉取模型配额"}
        </div>
      )}
    </div>
  );
};

export const ActiveWorkBuddySummary: React.FC<{
  readonly account: WorkBuddyAccountRecord;
  readonly privacyMode: boolean;
}> = ({ account, privacyMode }) => {
  const q = account.quota;
  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-center justify-between gap-2">
        <span className="truncate text-[13px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
          {maskIdentity(account.nickname || account.email || account.uid, privacyMode)}
        </span>
        <MoteBadge tone={planBadgeTone(q?.planBadge)}>{q?.planLabel || "待刷新"}</MoteBadge>
      </div>
      <div className="flex items-baseline justify-between gap-2">
        <span className="font-mono text-[18px] font-bold tabular-nums" style={{ color: "var(--mote-text-primary)" }}>
          {q?.unlimited ? "无限制" : q?.hasTotalLeft ? formatCredits(q.totalLeft) : "--"}
          {!q?.unlimited && q?.hasTotalLeft && (
            <span className="ml-1 text-[11px] font-normal" style={{ color: "var(--mote-text-tertiary)" }}>
              积分
            </span>
          )}
        </span>
        <div className="flex items-center gap-1.5">
          {q && q.expiring24h > 0 && <MoteBadge tone="warning">24h到期 {formatCredits(q.expiring24h)}</MoteBadge>}
          {account.checkin?.checkedInToday && <MoteBadge tone="success">今日已签</MoteBadge>}
        </div>
      </div>
    </div>
  );
};

export const ActiveTraeSummary: React.FC<{
  readonly account: TraeAccountRecord;
  readonly privacyMode: boolean;
  readonly nowMs: number;
}> = ({ account, privacyMode, nowMs }) => {
  const q = account.quota;
  const vLabel = formatTraeVariantLabel(account.variant);
  const plan = (q?.planLabel || account.planType || "FREE").toUpperCase();
  const pct = q?.creditsUnlimited ? 100 : q?.hasUsage ? q.remainingPercent : 0;
  const resetAt = q?.resetAt || q?.nextBillingAt;
  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-center justify-between gap-2">
        <span className="truncate text-[13px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
          {maskIdentity(account.nickname || account.email || account.userId, privacyMode)}
        </span>
        <div className="flex shrink-0 items-center gap-1">
          <MoteBadge tone="neutral">{vLabel}</MoteBadge>
          <MoteBadge tone={planBadgeTone(plan)}>{plan}</MoteBadge>
        </div>
      </div>
      {q?.hasUsage || q?.creditsUnlimited ? (
        <MiniQuotaCell
          label={q.creditsUnlimited ? "无限积分" : "剩余配额"}
          pct={pct}
          hint={resetAt && resetAt > nowMs ? `${formatRemainingDuration(resetAt, nowMs)}后重置` : account.checkin?.checkedInToday ? "今日已签" : "正常"}
        />
      ) : (
        <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>尚未拉取配额，点击右上角刷新</div>
      )}
    </div>
  );
};

export const ActiveQoderSummary: React.FC<{
  readonly account: QoderAccountRecord;
  readonly privacyMode: boolean;
  readonly nowMs: number;
}> = ({ account, privacyMode, nowMs }) => {
  const q = account.quota;
  const chLabel = formatQoderChannelLabel(account.channel);
  const plan = (q?.planTag || account.planType || "FREE").toUpperCase();
  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-center justify-between gap-2">
        <span className="truncate text-[13px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
          {maskIdentity(account.displayName || account.email || account.userId, privacyMode)}
        </span>
        <div className="flex shrink-0 items-center gap-1">
          <MoteBadge tone="neutral">{chLabel}</MoteBadge>
          <MoteBadge tone={planBadgeTone(plan)}>{plan}</MoteBadge>
        </div>
      </div>
      {q?.hasUsage ? (
        <MiniQuotaCell
          label={q.isEnterpriseManaged ? "企业配额" : "综合配额"}
          pct={q.remainingPercent}
          hint={q.expiresAt && q.expiresAt > nowMs ? `${formatRemainingDuration(q.expiresAt, nowMs)}后到期` : account.checkin?.checkedInToday ? "今日已签" : "正常"}
        />
      ) : (
        <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>尚未拉取配额，点击右上角刷新</div>
      )}
    </div>
  );
};

export const ActiveKiroSummary: React.FC<{
  readonly account: KiroAccountRecord;
  readonly privacyMode: boolean;
  readonly nowMs: number;
}> = ({ account, privacyMode, nowMs }) => {
  const q = account.quota;
  const plan = (q?.planName || q?.planTier || "FREE").toUpperCase();
  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-center justify-between gap-2">
        <span className="truncate text-[13px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
          {maskIdentity(account.email || account.userId, privacyMode)}
        </span>
        <MoteBadge tone={account.isBanned ? "danger" : planBadgeTone(plan)}>
          {account.isBanned ? "已暂停" : plan}
        </MoteBadge>
      </div>
      {q?.hasCredits ? (
        <MiniQuotaCell
          label={`Prompt Credits (${formatCredits(q.creditsRemaining)}/${formatCredits(q.creditsTotal)})`}
          pct={q.remainingPercent}
          hint={q.usageResetAt && q.usageResetAt > nowMs ? `${formatRemainingDuration(q.usageResetAt, nowMs)}后重置` : "正常"}
        />
      ) : (
        <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
          {account.isBanned ? account.statusReason || "账号已被暂停" : "尚未拉取 Credits 配额"}
        </div>
      )}
    </div>
  );
};

export const ActiveCursorSummary: React.FC<{
  readonly account: CursorAccountRecord;
  readonly privacyMode: boolean;
  readonly nowMs: number;
}> = ({ account, privacyMode, nowMs }) => {
  const q = account.quota;
  const plan = (q?.planLabel || q?.planBadge || account.membershipType || "FREE").toUpperCase();
  const walletHint = q?.credits?.balanceCents !== undefined ? `钱包 ${formatCentsUSD(q.credits.balanceCents)}` : "";
  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-center justify-between gap-2">
        <span className="truncate text-[13px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
          {maskIdentity(account.email || account.name || account.authId, privacyMode)}
        </span>
        <MoteBadge tone={account.isBanned ? "danger" : planBadgeTone(plan)}>{plan}</MoteBadge>
      </div>
      {q?.hasUsage || q?.isUnlimited ? (
        <MiniQuotaCell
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
          {walletHint || "尚未拉取配额，点击右上角刷新"}
        </div>
      )}
    </div>
  );
};

const MiniQuotaCell: React.FC<{
  readonly label: string;
  readonly pct: number;
  readonly hint: string;
  readonly tooltip?: string;
}> = ({ label, pct, hint, tooltip }) => {
  const tone = quotaTone(pct);
  const color =
    tone === "danger"
      ? "var(--mote-danger)"
      : tone === "warning"
        ? "var(--mote-warning)"
        : "var(--mote-text-primary)";
  return (
    <div title={tooltip} className="flex flex-col gap-1 rounded-[8px] px-2.5 py-1.5" style={{ backgroundColor: "var(--mote-surface)" }}>
      <div className="flex items-center justify-between gap-1 text-[11px]">
        <span className="truncate" style={{ color: "var(--mote-text-secondary)" }}>
          {label}
        </span>
        <span className="font-mono font-bold tabular-nums" style={{ color }}>
          {pct}%
        </span>
      </div>
      <MoteProgressBar percent={pct} tone={tone} height={3} />
      <div className="flex items-center gap-1 truncate font-mono text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
        <Clock size={9} className="shrink-0 opacity-75" />
        <span className="truncate">{hint}</span>
      </div>
    </div>
  );
};
