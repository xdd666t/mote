import React from "react";
import { MoteBadge, MoteProgressBar } from "@mote/core-design-system";
import {
  formatShortDateTime,
  maskIdentity,
  planBadgeTone,
  quotaTone,
  type PlatformDetailRenderContext,
} from "@mote/ai-sdk";
import type { GrokPayload, GrokQuota } from "./types";

function formatCents(cents?: number): string {
  return `$${((cents ?? 0) / 100).toFixed(2)}`;
}

export const GrokDetailBody: React.FC<{
  readonly ctx: PlatformDetailRenderContext<GrokPayload, GrokQuota>;
}> = ({ ctx }) => {
  const { account, privacyMode } = ctx;
  const p = account.payload ?? {};
  const q = account.quota;
  const isApiKey = p.authMode === "api_key";
  const plan = isApiKey ? "API KEY" : (account.projection?.planLabel || q?.plan || p.planType || "FREE").toUpperCase();

  return (
    <div className="flex flex-col gap-3 text-xs">
      <div className="grid grid-cols-2 gap-2">
        <div className="rounded-[9px] p-2.5" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
          <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
            账号 / 标识
          </div>
          <div className="mt-0.5 truncate font-semibold">
            {maskIdentity(account.displayName || p.email || account.identity, privacyMode)}
          </div>
        </div>
        <div className="rounded-[9px] p-2.5" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
          <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
            认证模式 / 套餐
          </div>
          <div className="mt-0.5 flex items-center gap-1.5">
            <MoteBadge tone={isApiKey ? "neutral" : planBadgeTone(plan)}>{plan}</MoteBadge>
            <MoteBadge tone="neutral">{isApiKey ? "API Key" : "OIDC"}</MoteBadge>
          </div>
        </div>
      </div>

      {isApiKey ? (
        <div className="flex flex-col gap-1.5 rounded-[10px] p-3 text-[11px]" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
          <div>API Base URL：{p.apiBaseUrl || "xAI 官方默认端点"}</div>
          <div>模型 ID：{p.apiModel || "默认模型"}</div>
          <div style={{ color: "var(--mote-text-tertiary)" }}>
            安全策略：API Key 仅加密存储于 Mote 密钥库，多开或启动终端时通过 XAI_API_KEY 环境变量注入，不写入明文配置文件。
          </div>
        </div>
      ) : (
        <>
          {q?.hasUsage ? (
            <div className="flex flex-col gap-1.5 rounded-[10px] p-3" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
              <div className="flex items-center justify-between text-[11px]">
                <span className="font-semibold">周期剩余额度</span>
                <span className="font-mono font-semibold tabular-nums">{q.remainingPercent}%</span>
              </div>
              <MoteProgressBar percent={q.remainingPercent} tone={quotaTone(q.remainingPercent)} height={6} />
              <div className="grid grid-cols-2 gap-2 pt-1 text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                <div>预付余额：{q.prepaidBalanceCents !== undefined ? formatCents(q.prepaidBalanceCents) : "--"}</div>
                <div>
                  按需消耗：
                  {q.onDemandUsedCents !== undefined
                    ? `${formatCents(q.onDemandUsedCents)} / ${formatCents(q.onDemandCapCents)}`
                    : "--"}
                </div>
                <div>高频任务：{q.frequentLimit ? `${q.frequentUsage ?? 0} / ${q.frequentLimit}` : "--"}</div>
                <div>周期重置：{q.periodEndMs ? formatShortDateTime(q.periodEndMs) : "--"}</div>
              </div>
            </div>
          ) : null}
          <div className="grid grid-cols-2 gap-2 text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
            <div>Principal ID：{p.principalId || "--"}</div>
            <div>User ID：{p.userId || "--"}</div>
          </div>
        </>
      )}
    </div>
  );
};
