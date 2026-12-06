import React from "react";
import {
  formatLiveQuotaTooltip,
  formatShortDateTime,
  getEffectiveCodexQuota,
  quotaTone,
  type CodexAccountRecord,
} from "@mote/aihub-core";
import { DetailMetaRow, registerPlatformDetailRenderer } from "@mote/aihub-workbench";
import { MoteProgressBar } from "@mote/core-design-system";

export const CodexDetailBody: React.FC<{
  readonly rec: CodexAccountRecord;
  readonly nowMs: number;
}> = ({ rec, nowMs }) => {
  const q = rec.quota;
  const eff = getEffectiveCodexQuota(q, nowMs);
  return (
    <div className="flex flex-col gap-3">
      <div
        className="flex flex-col gap-1.5 rounded-[11px] p-3"
        style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
      >
        <DetailMetaRow label="认证模式" value={rec.authMode === "apikey" ? "API Key" : "ChatGPT OAuth"} />
        <DetailMetaRow label="套餐类型" value={(rec.planType || "--").toUpperCase()} />
        <DetailMetaRow label="工作区名称" value={rec.accountName} />
        <DetailMetaRow label="账号结构" value={rec.accountStructure} />
        <DetailMetaRow label="订阅到期" value={rec.subscriptionActiveUntil?.slice(0, 19)} />
        <DetailMetaRow label="Account ID" value={rec.accountId} />
        <DetailMetaRow label="Organization ID" value={rec.organizationId} />
        <DetailMetaRow label="API Base URL" value={rec.apiBaseUrl} />
        <DetailMetaRow label="默认模型" value={rec.apiModel} />
        <DetailMetaRow label="Token 代数" value={rec.tokenGeneration ? `v${rec.tokenGeneration}` : undefined} />
        <DetailMetaRow label="最近刷新" value={formatShortDateTime(rec.lastRefreshedAt)} />
        <DetailMetaRow label="最近切号" value={formatShortDateTime(rec.lastSwitchedAt)} />
      </div>

      {q && eff && (
        <div className="grid grid-cols-2 gap-2.5">
          {eff.hourly && (
            <div className="rounded-[10px] p-3" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
              <div className="flex justify-between text-xs font-semibold">
                <span>5h 主窗口</span>
                <span className="font-mono tabular-nums">{eff.hourly.percentage}%</span>
              </div>
              <div className="my-1.5">
                <MoteProgressBar percent={eff.hourly.percentage} tone={quotaTone(eff.hourly.percentage)} height={5} />
              </div>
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
              <div className="my-1.5">
                <MoteProgressBar percent={eff.weekly.percentage} tone={quotaTone(eff.weekly.percentage)} height={5} />
              </div>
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

registerPlatformDetailRenderer("codex", {
  getTitle: () => "Codex 账号详情",
  getIdentity: (rec) => rec.email || rec.displayName || rec.id,
  renderBody: ({ record, nowMs }) => <CodexDetailBody rec={record} nowMs={nowMs} />,
});
