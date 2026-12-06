import React from "react";
import {
  formatCredits,
  formatRemainingDuration,
  formatShortDateTime,
  formatTraeVariantLabel,
  formatUSD,
  isTraeCNVariant,
  quotaTone,
  type TraeAccountRecord,
} from "@mote/aihub-core";
import { DetailMetaRow, registerPlatformDetailRenderer } from "@mote/aihub-workbench";
import { MoteBadge, MoteProgressBar } from "@mote/core-design-system";

export const TraeDetailBody: React.FC<{
  readonly rec: TraeAccountRecord;
  readonly nowMs: number;
}> = ({ rec, nowMs }) => {
  const q = rec.quota;
  const resetAt = q?.resetAt || q?.nextBillingAt || rec.planResetAt;
  const pct = q?.creditsUnlimited ? 100 : q?.hasUsage ? q.remainingPercent : 0;
  return (
    <div className="flex flex-col gap-3">
      <div
        className="flex flex-col gap-1.5 rounded-[11px] p-3"
        style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
      >
        <DetailMetaRow label="变体渠道" value={`${formatTraeVariantLabel(rec.variant)} (${rec.variant})`} />
        <DetailMetaRow label="区域" value={rec.region} />
        <DetailMetaRow label="套餐" value={(q?.planLabel || rec.planType || "--").toUpperCase()} />
        <DetailMetaRow label="计费模型" value={q?.usageModel} />
        <DetailMetaRow label="User ID" value={rec.userId} />
        <DetailMetaRow label="最近刷新" value={formatShortDateTime(rec.lastRefreshedAt)} />
        <DetailMetaRow label="最近切号" value={formatShortDateTime(rec.lastSwitchedAt)} />
      </div>

      {q && (q.hasUsage || q.creditsUnlimited) && (
        <div
          className="flex flex-col gap-2 rounded-[11px] p-3"
          style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
        >
          <div className="flex items-center justify-between text-xs font-semibold">
            <span>{q.creditsUnlimited ? "无限积分套餐" : "剩余配额"}</span>
            <span className="font-mono tabular-nums">{pct}%</span>
          </div>
          <MoteProgressBar percent={pct} tone={q.creditsUnlimited ? "success" : quotaTone(pct)} height={5} />
          <div className="flex flex-col gap-1 pt-1">
            {q.usageModel === "credits" && (
              <DetailMetaRow
                label="积分明细"
                value={`剩余 ${formatCredits(q.creditsRemaining)} / 总额 ${formatCredits(q.creditsLimit)} (已用 ${formatCredits(q.creditsUsed)})`}
              />
            )}
            {q.usageModel === "fast_request" && (
              <DetailMetaRow
                label="Fast 请求"
                value={`剩余 ${formatCredits(q.fastRequestAvailable)} / 总额 ${formatCredits(q.fastRequestLimit)} (已用 ${formatCredits(q.fastRequestUsed)})`}
              />
            )}
            {q.usageModel === "usd" && (
              <>
                <DetailMetaRow label="USD 总额度" value={`已用 ${formatUSD(q.spentUsd)} / 总额 ${formatUSD(q.totalUsd)}`} />
                {(q.basicQuota ?? 0) > 0 && (
                  <DetailMetaRow label="基础配额" value={`${formatUSD(q.basicUsage)} / ${formatUSD(q.basicQuota)}`} />
                )}
                {(q.bonusQuota ?? 0) > 0 && (
                  <DetailMetaRow label="赠送配额" value={`${formatUSD(q.bonusUsage)} / ${formatUSD(q.bonusQuota)}`} />
                )}
                {q.payAsYouGoOpen && (
                  <DetailMetaRow label="按量付费" value={`已开启 · ${formatUSD(q.payAsYouGoUsd)}`} />
                )}
              </>
            )}
            {resetAt && resetAt > nowMs ? (
              <DetailMetaRow
                label="下次重置"
                value={`${formatShortDateTime(resetAt)} (${formatRemainingDuration(resetAt, nowMs)})`}
              />
            ) : null}
          </div>
        </div>
      )}

      {isTraeCNVariant(rec.variant) && rec.checkin && (
        <div
          className="flex flex-col gap-1.5 rounded-[11px] p-3"
          style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
        >
          <div className="flex items-center justify-between text-xs font-semibold">
            <span>Trae CN 每日签到</span>
            <MoteBadge tone={rec.checkin.checkedInToday ? "success" : "neutral"}>
              {rec.checkin.checkedInToday ? "今日已签" : "待签到"}
            </MoteBadge>
          </div>
          {rec.checkin.totalCredits !== undefined && (
            <DetailMetaRow label="累计签到积分" value={formatCredits(rec.checkin.totalCredits)} />
          )}
          <DetailMetaRow label="最近签到" value={formatShortDateTime(rec.checkin.lastCheckinAt)} />
          <DetailMetaRow label="状态说明" value={rec.checkin.lastMessage} />
        </div>
      )}
    </div>
  );
};

registerPlatformDetailRenderer("trae", {
  getTitle: () => "Trae 账号与配额详情",
  getIdentity: (rec) => rec.nickname || rec.email || rec.userId || rec.id,
  renderBody: ({ record, nowMs }) => <TraeDetailBody rec={record} nowMs={nowMs} />,
});
