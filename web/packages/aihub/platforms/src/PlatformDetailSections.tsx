import React from "react";
import { Ban, ExternalLink } from "lucide-react";
import {
  formatCentsUSD,
  formatQoderChannelLabel,
  formatTraeVariantLabel,
  formatUSD,
  isQoderCNChannel,
  isTraeCNVariant,
  type CursorAccountRecord,
  type KiroAccountRecord,
  type QoderAccountRecord,
  type TraeAccountRecord,
} from "@mote/aihub-core";
import { MoteBadge, MoteButton, MoteProgressBar } from "@mote/core-design-system";
import {
  formatCredits,
  formatRemainingDuration,
  formatShortDateTime,
  planBadgeTone,
  quotaTone,
} from "@mote/aihub-core";

const MetaRow: React.FC<{ readonly label: string; readonly value?: string }> = ({ label, value }) => {
  if (!value) return null;
  return (
    <div className="flex items-center justify-between gap-2 text-xs">
      <span className="shrink-0" style={{ color: "var(--mote-text-tertiary)" }}>
        {label}
      </span>
      <span className="truncate font-mono text-[11px]" style={{ color: "var(--mote-text-primary)" }}>
        {value}
      </span>
    </div>
  );
};

export const TraeDetailBody: React.FC<{ readonly rec: TraeAccountRecord; readonly nowMs: number }> = ({ rec, nowMs }) => {
  const q = rec.quota;
  const resetAt = q?.resetAt || q?.nextBillingAt || rec.planResetAt;
  const pct = q?.creditsUnlimited ? 100 : q?.hasUsage ? q.remainingPercent : 0;
  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-col gap-1.5 rounded-[11px] p-3" style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}>
        <MetaRow label="变体渠道" value={`${formatTraeVariantLabel(rec.variant)} (${rec.variant})`} />
        <MetaRow label="区域" value={rec.region} />
        <MetaRow label="套餐" value={(q?.planLabel || rec.planType || "--").toUpperCase()} />
        <MetaRow label="计费模型" value={q?.usageModel} />
        <MetaRow label="User ID" value={rec.userId} />
        <MetaRow label="最近刷新" value={formatShortDateTime(rec.lastRefreshedAt)} />
        <MetaRow label="最近切号" value={formatShortDateTime(rec.lastSwitchedAt)} />
      </div>

      {q && (q.hasUsage || q.creditsUnlimited) && (
        <div className="flex flex-col gap-2 rounded-[11px] p-3" style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}>
          <div className="flex items-center justify-between text-xs font-semibold">
            <span>{q.creditsUnlimited ? "无限积分套餐" : "剩余配额"}</span>
            <span className="font-mono tabular-nums">{pct}%</span>
          </div>
          <MoteProgressBar percent={pct} tone={q.creditsUnlimited ? "success" : quotaTone(pct)} height={5} />
          <div className="flex flex-col gap-1 pt-1">
            {q.usageModel === "credits" && (
              <MetaRow label="积分明细" value={`剩余 ${formatCredits(q.creditsRemaining)} / 总额 ${formatCredits(q.creditsLimit)} (已用 ${formatCredits(q.creditsUsed)})`} />
            )}
            {q.usageModel === "fast_request" && (
              <MetaRow label="Fast 请求" value={`剩余 ${formatCredits(q.fastRequestAvailable)} / 总额 ${formatCredits(q.fastRequestLimit)} (已用 ${formatCredits(q.fastRequestUsed)})`} />
            )}
            {q.usageModel === "usd" && (
              <>
                <MetaRow label="USD 总额度" value={`已用 ${formatUSD(q.spentUsd)} / 总额 ${formatUSD(q.totalUsd)}`} />
                {(q.basicQuota ?? 0) > 0 && <MetaRow label="基础配额" value={`${formatUSD(q.basicUsage)} / ${formatUSD(q.basicQuota)}`} />}
                {(q.bonusQuota ?? 0) > 0 && <MetaRow label="赠送配额" value={`${formatUSD(q.bonusUsage)} / ${formatUSD(q.bonusQuota)}`} />}
                {q.payAsYouGoOpen && <MetaRow label="按量付费" value={`已开启 · ${formatUSD(q.payAsYouGoUsd)}`} />}
              </>
            )}
            {resetAt && resetAt > nowMs ? <MetaRow label="下次重置" value={`${formatShortDateTime(resetAt)} (${formatRemainingDuration(resetAt, nowMs)})`} /> : null}
          </div>
        </div>
      )}

      {isTraeCNVariant(rec.variant) && rec.checkin && (
        <div className="flex flex-col gap-1.5 rounded-[11px] p-3" style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}>
          <div className="flex items-center justify-between text-xs font-semibold">
            <span>Trae CN 每日签到</span>
            <MoteBadge tone={rec.checkin.checkedInToday ? "success" : "neutral"}>
              {rec.checkin.checkedInToday ? "今日已签" : "待签到"}
            </MoteBadge>
          </div>
          {rec.checkin.totalCredits !== undefined && <MetaRow label="累计签到积分" value={formatCredits(rec.checkin.totalCredits)} />}
          <MetaRow label="最近签到" value={formatShortDateTime(rec.checkin.lastCheckinAt)} />
          <MetaRow label="状态说明" value={rec.checkin.lastMessage} />
        </div>
      )}
    </div>
  );
};

export const QoderDetailBody: React.FC<{
  readonly rec: QoderAccountRecord;
  readonly nowMs: number;
  readonly onOpenExternal: (url: string) => void;
}> = ({ rec, nowMs, onOpenExternal }) => {
  const q = rec.quota;
  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-col gap-1.5 rounded-[11px] p-3" style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}>
        <MetaRow label="隔离渠道" value={`${formatQoderChannelLabel(rec.channel)} (${rec.channel})`} />
        <MetaRow label="套餐标签" value={(q?.planTag || rec.planType || "--").toUpperCase()} />
        <MetaRow label="用户类型" value={q?.userType} />
        <MetaRow label="企业托管" value={q?.isEnterpriseManaged ? "是" : "否"} />
        <MetaRow label="User ID" value={rec.userId} />
        <MetaRow label="最近刷新" value={formatShortDateTime(rec.lastRefreshedAt)} />
        <MetaRow label="最近切号" value={formatShortDateTime(rec.lastSwitchedAt)} />
      </div>

      {q && q.hasUsage && (
        <div className="flex flex-col gap-2 rounded-[11px] p-3" style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}>
          <div className="flex items-center justify-between text-xs font-semibold">
            <span>综合剩余配额</span>
            <span className="font-mono tabular-nums">{q.remainingPercent}%</span>
          </div>
          <MoteProgressBar percent={q.remainingPercent} tone={quotaTone(q.remainingPercent)} height={5} />
          {q.userQuota.present && (
            <MetaRow label="套餐积分桶" value={`剩 ${formatCredits(q.userQuota.remaining)} / ${formatCredits(q.userQuota.total)} (已用 ${q.userQuota.percentage}%)`} />
          )}
          {q.addOnQuota.present && (
            <MetaRow label="加量包积分桶" value={`剩 ${formatCredits(q.addOnQuota.remaining)} / ${formatCredits(q.addOnQuota.total)} (已用 ${q.addOnQuota.percentage}%)`} />
          )}
          {q.sharedCreditPackageUsed ? <MetaRow label="共享积分包已用" value={formatCredits(q.sharedCreditPackageUsed)} /> : null}
          {q.expiresAt && q.expiresAt > nowMs ? <MetaRow label="配额到期" value={`${formatShortDateTime(q.expiresAt)} (${formatRemainingDuration(q.expiresAt, nowMs)})`} /> : null}
        </div>
      )}

      {isQoderCNChannel(rec.channel) && rec.checkin && (
        <div className="flex flex-col gap-1.5 rounded-[11px] p-3" style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}>
          <div className="flex items-center justify-between text-xs font-semibold">
            <span>Qoder CN 活动签到</span>
            <MoteBadge tone={rec.checkin.checkedInToday ? "success" : "neutral"}>
              {rec.checkin.checkedInToday ? "今日已签" : "待签到"}
            </MoteBadge>
          </div>
          {rec.checkin.amount ? <MetaRow label="单次奖励" value={`${formatCredits(rec.checkin.amount)} Credits`} /> : null}
          <MetaRow label="最近签到" value={formatShortDateTime(rec.checkin.lastCheckinAt)} />
          <MetaRow label="状态说明" value={rec.checkin.lastMessage} />
        </div>
      )}

      {(q?.detailUrl || q?.upgradeUrl || q?.addCreditsUrl) && (
        <div className="flex flex-wrap gap-2">
          {q.detailUrl && (
            <MoteButton size="sm" variant="secondary" icon={<ExternalLink size={12} />} onClick={() => onOpenExternal(q.detailUrl!)}>
              配额详情页
            </MoteButton>
          )}
          {q.upgradeUrl && (
            <MoteButton size="sm" variant="ghost" icon={<ExternalLink size={12} />} onClick={() => onOpenExternal(q.upgradeUrl!)}>
              升级套餐
            </MoteButton>
          )}
          {q.addCreditsUrl && (
            <MoteButton size="sm" variant="ghost" icon={<ExternalLink size={12} />} onClick={() => onOpenExternal(q.addCreditsUrl!)}>
              购买加量包
            </MoteButton>
          )}
        </div>
      )}
    </div>
  );
};

export const KiroDetailBody: React.FC<{ readonly rec: KiroAccountRecord; readonly nowMs: number }> = ({ rec, nowMs }) => {
  const q = rec.quota;
  return (
    <div className="flex flex-col gap-3">
      {rec.isBanned && (
        <div className="flex items-center gap-2 rounded-[10px] px-3 py-2 text-xs font-medium" style={{ backgroundColor: "var(--mote-danger-soft)", color: "var(--mote-danger)" }}>
          <Ban size={14} className="shrink-0" />
          <span>{rec.statusReason || "账号已被暂停 (TemporarilySuspended)，批量刷新与自动切号已自动跳过"}</span>
        </div>
      )}
      <div className="flex flex-col gap-1.5 rounded-[11px] p-3" style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}>
        <MetaRow label="登录方式" value={`${rec.loginProvider || "--"} (${rec.authMethod || "--"})`} />
        <MetaRow label="套餐" value={q?.planName || q?.planTier || "--"} />
        <MetaRow label="AWS Region" value={rec.idcRegion} />
        <MetaRow label="Issuer / Start URL" value={rec.issuerUrl} />
        <MetaRow label="Client ID" value={rec.clientId} />
        <MetaRow label="User ID" value={rec.userId} />
        <MetaRow label="最近刷新" value={formatShortDateTime(rec.lastRefreshedAt)} />
        <MetaRow label="最近切号" value={formatShortDateTime(rec.lastSwitchedAt)} />
      </div>

      {q && q.hasCredits && (
        <div className="flex flex-col gap-2 rounded-[11px] p-3" style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}>
          <div className="flex items-center justify-between text-xs font-semibold">
            <span>Prompt Credits</span>
            <span className="font-mono tabular-nums">
              {formatCredits(q.creditsRemaining)} / {formatCredits(q.creditsTotal)} ({q.remainingPercent}%)
            </span>
          </div>
          <MoteProgressBar percent={q.remainingPercent} tone={quotaTone(q.remainingPercent)} height={5} />
          {q.hasBonus && (
            <MetaRow
              label="Bonus / Trial"
              value={`剩 ${formatCredits(q.bonusRemaining)} / ${formatCredits(q.bonusTotal)}${q.bonusExpireDays ? ` (${q.bonusExpireDays}天)` : ""}`}
            />
          )}
          {q.usageResetAt && q.usageResetAt > nowMs ? (
            <MetaRow label="下次重置" value={`${formatShortDateTime(q.usageResetAt)} (${formatRemainingDuration(q.usageResetAt, nowMs)})`} />
          ) : null}
        </div>
      )}
    </div>
  );
};

export const CursorDetailBody: React.FC<{ readonly rec: CursorAccountRecord; readonly nowMs: number }> = ({ rec, nowMs }) => {
  const q = rec.quota;
  const pct = q?.isUnlimited ? 100 : q?.hasUsage ? q.remainingPercent : 0;
  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-col gap-1.5 rounded-[11px] p-3" style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}>
        <div className="flex items-center justify-between pb-1">
          <span className="text-xs font-semibold">订阅概况</span>
          <MoteBadge tone={planBadgeTone(q?.planBadge || rec.membershipType)}>{q?.planLabel || rec.membershipType || "FREE"}</MoteBadge>
        </div>
        <MetaRow label="订阅状态" value={rec.subscriptionStatus} />
        <MetaRow label="计费模式" value={q?.unifiedBilling ? "统一计费 (Unified Billing)" : "标准订阅"} />
        <MetaRow label="注册方式" value={rec.signUpType} />
        <MetaRow label="Auth ID" value={rec.authId} />
        <MetaRow label="最近刷新" value={formatShortDateTime(rec.lastRefreshedAt)} />
        <MetaRow label="最近切号" value={formatShortDateTime(rec.lastSwitchedAt)} />
      </div>

      {q && (
        <div className="flex flex-col gap-2 rounded-[11px] p-3" style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}>
          <div className="flex items-center justify-between text-xs font-semibold">
            <span>{q.allowancePeriod === "weekly" ? "周订阅窗口" : "月订阅窗口"}</span>
            <span className="font-mono tabular-nums">{q.isUnlimited ? "无限制" : q.hasUsage ? `剩余 ${pct}%` : "--"}</span>
          </div>
          {(q.hasUsage || q.isUnlimited) && <MoteProgressBar percent={pct} tone={q.isUnlimited ? "success" : quotaTone(pct)} height={5} />}
          {q.planLimitCents !== undefined && <MetaRow label="套餐用量" value={`${formatCentsUSD(q.planUsedCents)} / ${formatCentsUSD(q.planLimitCents)}`} />}
          {q.autoPercentUsed !== undefined && <MetaRow label="Auto 已用" value={`${Math.round(q.autoPercentUsed)}%`} />}
          {q.apiPercentUsed !== undefined && <MetaRow label="API 已用" value={`${Math.round(q.apiPercentUsed)}%`} />}
          {q.onDemandUsedCents !== undefined && (
            <MetaRow
              label="个人 On-Demand"
              value={`${formatCentsUSD(q.onDemandUsedCents)}${q.onDemandLimitCents ? ` / ${formatCentsUSD(q.onDemandLimitCents)}` : ""}`}
            />
          )}
          {q.teamOnDemandUsedCents !== undefined && (
            <MetaRow
              label="团队 On-Demand"
              value={`${formatCentsUSD(q.teamOnDemandUsedCents)}${q.teamOnDemandLimitCents ? ` / ${formatCentsUSD(q.teamOnDemandLimitCents)}` : ""}`}
            />
          )}
          {q.credits?.balanceCents !== undefined && (
            <MetaRow
              label="统一计费钱包余额"
              value={`${formatCentsUSD(q.credits.balanceCents)}${q.credits.monthlyUsedCents !== undefined ? ` · 本月已用 ${formatCentsUSD(q.credits.monthlyUsedCents)}` : ""}`}
            />
          )}
          {q.sandUsage && (
            <MetaRow
              label="Sand 试用额度"
              value={`已用 ${Math.round(q.sandUsage.percentUsed)}%${q.sandUsage.stale ? "（缓存）" : ""}`}
            />
          )}
          {q.allowanceResetAt && q.allowanceResetAt > nowMs ? (
            <MetaRow label="窗口重置" value={`${formatShortDateTime(q.allowanceResetAt)} (${formatRemainingDuration(q.allowanceResetAt, nowMs)})`} />
          ) : null}
        </div>
      )}
    </div>
  );
};
