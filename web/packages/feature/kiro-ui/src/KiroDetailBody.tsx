import React from "react";
import { Ban } from "lucide-react";
import {
  formatCredits,
  formatRemainingDuration,
  formatShortDateTime,
  quotaTone,
  type KiroAccountRecord,
} from "@mote/aihub-core";
import { DetailMetaRow, registerPlatformDetailRenderer } from "@mote/aihub-workbench";
import { MoteProgressBar } from "@mote/core-design-system";

export const KiroDetailBody: React.FC<{
  readonly rec: KiroAccountRecord;
  readonly nowMs: number;
}> = ({ rec, nowMs }) => {
  const q = rec.quota;
  return (
    <div className="flex flex-col gap-3">
      {rec.isBanned && (
        <div
          className="flex items-center gap-2 rounded-[10px] px-3 py-2 text-xs font-medium"
          style={{ backgroundColor: "var(--mote-danger-soft)", color: "var(--mote-danger)" }}
        >
          <Ban size={14} className="shrink-0" />
          <span>{rec.statusReason || "账号已被暂停 (TemporarilySuspended)，批量刷新与自动切号已自动跳过"}</span>
        </div>
      )}
      <div
        className="flex flex-col gap-1.5 rounded-[11px] p-3"
        style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
      >
        <DetailMetaRow label="登录方式" value={`${rec.loginProvider || "--"} (${rec.authMethod || "--"})`} />
        <DetailMetaRow label="套餐" value={q?.planName || q?.planTier || "--"} />
        <DetailMetaRow label="AWS Region" value={rec.idcRegion} />
        <DetailMetaRow label="Issuer / Start URL" value={rec.issuerUrl} />
        <DetailMetaRow label="Client ID" value={rec.clientId} />
        <DetailMetaRow label="User ID" value={rec.userId} />
        <DetailMetaRow label="最近刷新" value={formatShortDateTime(rec.lastRefreshedAt)} />
        <DetailMetaRow label="最近切号" value={formatShortDateTime(rec.lastSwitchedAt)} />
      </div>

      {q && q.hasCredits && (
        <div
          className="flex flex-col gap-2 rounded-[11px] p-3"
          style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
        >
          <div className="flex items-center justify-between text-xs font-semibold">
            <span>Prompt Credits</span>
            <span className="font-mono tabular-nums">
              {formatCredits(q.creditsRemaining)} / {formatCredits(q.creditsTotal)} ({q.remainingPercent}%)
            </span>
          </div>
          <MoteProgressBar percent={q.remainingPercent} tone={quotaTone(q.remainingPercent)} height={5} />
          {q.hasBonus && (
            <DetailMetaRow
              label="Bonus / Trial"
              value={`剩 ${formatCredits(q.bonusRemaining)} / ${formatCredits(q.bonusTotal)}${q.bonusExpireDays ? ` (${q.bonusExpireDays}天)` : ""}`}
            />
          )}
          {q.usageResetAt && q.usageResetAt > nowMs ? (
            <DetailMetaRow
              label="下次重置"
              value={`${formatShortDateTime(q.usageResetAt)} (${formatRemainingDuration(q.usageResetAt, nowMs)})`}
            />
          ) : null}
        </div>
      )}
    </div>
  );
};

registerPlatformDetailRenderer("kiro", {
  getTitle: () => "Kiro Credits 与 AWS 授权详情",
  getIdentity: (rec) => rec.email || rec.userId || rec.id,
  renderBody: ({ record, nowMs }) => <KiroDetailBody rec={record} nowMs={nowMs} />,
});
