import React, { useState } from "react";
import { Upload } from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { MoteBadge, MoteButton, MoteProgressBar, showMoteToast } from "@mote/core-design-system";
import type {
  PlatformCardRenderContext,
  PlatformImportRenderContext,
  PublicAccountEnvelope,
} from "@mote/ai-sdk";
import { AccountCardFrame } from "@mote/ai-workbench";
import type { CursorPayload, CursorQuota } from "./types";

function centsText(cents?: number): string {
  if (typeof cents !== "number") return "-";
  return `$${(cents / 100).toFixed(2)}`;
}

export const CursorAccountCard: React.FC<{
  readonly ctx: PlatformCardRenderContext<CursorPayload, CursorQuota>;
}> = ({ ctx }) => {
  const { account } = ctx;
  const q = account.quota;

  return (
    <AccountCardFrame
      ctx={ctx}
      body={
        <div className="flex flex-col gap-1.5 text-xs">
          <div className="flex items-center justify-between gap-2">
            <MoteBadge tone="neutral">{q?.unifiedBilling ? "Unified 计费" : q?.allowancePeriod || "订阅周期"}</MoteBadge>
            <span className="font-mono font-semibold">
              {q?.isUnlimited ? "无限" : q?.hasUsage ? `${q.remainingPercent}%` : "待刷新"}
            </span>
          </div>
          {q?.hasUsage && !q.isUnlimited && (
            <MoteProgressBar
              percent={q.remainingPercent}
              tone={q.remainingPercent < 20 ? "danger" : q.remainingPercent < 45 ? "warning" : "success"}
            />
          )}
          {q?.credits && typeof q.credits.balanceCents === "number" && (
            <div className="flex items-center justify-between text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
              <span>钱包余额</span>
              <span className="font-mono font-medium">{centsText(q.credits.balanceCents)}</span>
            </div>
          )}
        </div>
      }
    />
  );
};

export const CursorDetailSections: React.FC<{
  readonly account: PublicAccountEnvelope<CursorPayload, CursorQuota>;
}> = ({ account }) => {
  const q = account.quota;
  if (!q) return null;
  return (
    <div
      className="grid grid-cols-2 gap-2 rounded-[12px] p-3 text-xs sm:grid-cols-3"
      style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
    >
      {typeof q.autoPercentUsed === "number" && (
        <div>
          <div style={{ color: "var(--mote-text-tertiary)" }}>Auto 已用</div>
          <div className="mt-0.5 font-mono font-medium">{q.autoPercentUsed.toFixed(1)}%</div>
        </div>
      )}
      {typeof q.apiPercentUsed === "number" && (
        <div>
          <div style={{ color: "var(--mote-text-tertiary)" }}>API 已用</div>
          <div className="mt-0.5 font-mono font-medium">{q.apiPercentUsed.toFixed(1)}%</div>
        </div>
      )}
      {typeof q.credits?.balanceCents === "number" && (
        <div>
          <div style={{ color: "var(--mote-text-tertiary)" }}>钱包余额</div>
          <div className="mt-0.5 font-mono font-medium">{centsText(q.credits.balanceCents)}</div>
        </div>
      )}
      {typeof q.onDemandUsedCents === "number" && (
        <div>
          <div style={{ color: "var(--mote-text-tertiary)" }}>按量已耗</div>
          <div className="mt-0.5 font-mono font-medium">{centsText(q.onDemandUsedCents)}</div>
        </div>
      )}
    </div>
  );
};

export const CursorTokenImportTab: React.FC<{ readonly ctx: PlatformImportRenderContext }> = ({ ctx }) => {
  const env = useAppEnvironment();
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);

  const handleImport = async () => {
    if (!text.trim()) return;
    setBusy(true);
    try {
      const res = await env.backend.call("cursor.importTokens", { text: text.trim() });
      showMoteToast(`Cursor 凭据导入完成：新增 ${res.added}，更新 ${res.updated}`);
      ctx.onDone();
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "导入失败");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="flex flex-col gap-3 text-xs" data-testid="cursor-token-import-tab">
      <textarea
        rows={5}
        value={text}
        onChange={(e) => setText(e.target.value)}
        placeholder="粘贴 WorkosCursorSessionToken Cookie、JWT accessToken 或 JSON 对象/数组（自动拒绝 DPoP 绑定 session_rt_）..."
        className="w-full rounded-[12px] p-3 font-mono text-xs outline-none"
        style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)", color: "var(--mote-text-primary)" }}
      />
      <div className="flex justify-end">
        <MoteButton size="sm" variant="primary" disabled={busy || !text.trim()} icon={<Upload size={12} />} onClick={() => void handleImport()}>
          {busy ? "导入中..." : "导入 Cursor 凭据"}
        </MoteButton>
      </div>
    </div>
  );
};
