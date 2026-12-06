import React from "react";
import { ExternalLink } from "lucide-react";
import {
  formatCredits,
  formatQoderChannelLabel,
  formatRemainingDuration,
  formatShortDateTime,
  isQoderCNChannel,
  quotaTone,
  type QoderAccountRecord,
} from "@mote/aihub-core";
import { DetailMetaRow, registerPlatformDetailRenderer } from "@mote/aihub-workbench";
import { MoteBadge, MoteButton, MoteProgressBar } from "@mote/core-design-system";

export const QoderDetailBody: React.FC<{
  readonly rec: QoderAccountRecord;
  readonly nowMs: number;
  readonly onOpenExternal: (url: string) => void;
}> = ({ rec, nowMs, onOpenExternal }) => {
  const q = rec.quota;
  return (
    <div className="flex flex-col gap-3">
      <div
        className="flex flex-col gap-1.5 rounded-[11px] p-3"
        style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
      >
        <DetailMetaRow label="隔离渠道" value={`${formatQoderChannelLabel(rec.channel)} (${rec.channel})`} />
        <DetailMetaRow label="套餐标签" value={(q?.planTag || rec.planType || "--").toUpperCase()} />
        <DetailMetaRow label="用户类型" value={q?.userType} />
        <DetailMetaRow label="企业托管" value={q?.isEnterpriseManaged ? "是" : "否"} />
        <DetailMetaRow label="User ID" value={rec.userId} />
        <DetailMetaRow label="最近刷新" value={formatShortDateTime(rec.lastRefreshedAt)} />
        <DetailMetaRow label="最近切号" value={formatShortDateTime(rec.lastSwitchedAt)} />
      </div>

      {q && q.hasUsage && (
        <div
          className="flex flex-col gap-2 rounded-[11px] p-3"
          style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
        >
          <div className="flex items-center justify-between text-xs font-semibold">
            <span>综合剩余配额</span>
            <span className="font-mono tabular-nums">{q.remainingPercent}%</span>
          </div>
          <MoteProgressBar percent={q.remainingPercent} tone={quotaTone(q.remainingPercent)} height={5} />
          {q.userQuota.present && (
            <DetailMetaRow
              label="套餐积分桶"
              value={`剩 ${formatCredits(q.userQuota.remaining)} / ${formatCredits(q.userQuota.total)} (已用 ${q.userQuota.percentage}%)`}
            />
          )}
          {q.addOnQuota.present && (
            <DetailMetaRow
              label="加量包积分桶"
              value={`剩 ${formatCredits(q.addOnQuota.remaining)} / ${formatCredits(q.addOnQuota.total)} (已用 ${q.addOnQuota.percentage}%)`}
            />
          )}
          {q.sharedCreditPackageUsed ? (
            <DetailMetaRow label="共享积分包已用" value={formatCredits(q.sharedCreditPackageUsed)} />
          ) : null}
          {q.expiresAt && q.expiresAt > nowMs ? (
            <DetailMetaRow
              label="配额到期"
              value={`${formatShortDateTime(q.expiresAt)} (${formatRemainingDuration(q.expiresAt, nowMs)})`}
            />
          ) : null}
        </div>
      )}

      {isQoderCNChannel(rec.channel) && rec.checkin && (
        <div
          className="flex flex-col gap-1.5 rounded-[11px] p-3"
          style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
        >
          <div className="flex items-center justify-between text-xs font-semibold">
            <span>Qoder CN 活动签到</span>
            <MoteBadge tone={rec.checkin.checkedInToday ? "success" : "neutral"}>
              {rec.checkin.checkedInToday ? "今日已签" : "待签到"}
            </MoteBadge>
          </div>
          {rec.checkin.amount ? (
            <DetailMetaRow label="单次奖励" value={`${formatCredits(rec.checkin.amount)} Credits`} />
          ) : null}
          <DetailMetaRow label="最近签到" value={formatShortDateTime(rec.checkin.lastCheckinAt)} />
          <DetailMetaRow label="状态说明" value={rec.checkin.lastMessage} />
        </div>
      )}

      {(q?.detailUrl || q?.upgradeUrl || q?.addCreditsUrl) && (
        <div className="flex flex-wrap gap-2">
          {q.detailUrl && (
            <MoteButton
              size="sm"
              variant="secondary"
              icon={<ExternalLink size={12} />}
              onClick={() => onOpenExternal(q.detailUrl!)}
            >
              配额详情页
            </MoteButton>
          )}
          {q.upgradeUrl && (
            <MoteButton
              size="sm"
              variant="ghost"
              icon={<ExternalLink size={12} />}
              onClick={() => onOpenExternal(q.upgradeUrl!)}
            >
              升级套餐
            </MoteButton>
          )}
          {q.addCreditsUrl && (
            <MoteButton
              size="sm"
              variant="ghost"
              icon={<ExternalLink size={12} />}
              onClick={() => onOpenExternal(q.addCreditsUrl!)}
            >
              购买加量包
            </MoteButton>
          )}
        </div>
      )}
    </div>
  );
};

registerPlatformDetailRenderer("qoder", {
  getTitle: () => "Qoder 渠道隔离与配额详情",
  getIdentity: (rec) => rec.displayName || rec.email || rec.userId || rec.id,
  renderBody: ({ record, nowMs, onOpenExternal }) => (
    <QoderDetailBody rec={record} nowMs={nowMs} onOpenExternal={onOpenExternal} />
  ),
});
