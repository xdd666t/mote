import React, { useState } from "react";
import { MoteBadge, MoteButton, MoteInput, MoteProgressBar, MoteSwitch } from "@mote/core-design-system";
import {
  formatResetTimeHint,
  type PlatformAutoGuardRenderContext,
  type PlatformCardRenderContext,
  type PlatformSettingsRenderContext,
  type PublicAccountEnvelope,
} from "@mote/ai-sdk";
import { AccountCardFrame } from "@mote/ai-workbench";
import { AntigravitySmartRefreshCard } from "./AntigravitySmartRefreshCard";
import {
  DefaultAntigravitySmartRefreshSettings,
  type AntigravityPayload,
  type AntigravityQuota,
  type AntigravitySettings,
} from "./types";

function bucketTone(pct: number): "success" | "warning" | "danger" {
  if (pct < 20) return "danger";
  if (pct < 45) return "warning";
  return "success";
}

export const AntigravityAccountCard: React.FC<{
  readonly ctx: PlatformCardRenderContext<AntigravityPayload, AntigravityQuota>;
}> = ({ ctx }) => {
  const { account } = ctx;
  const buckets = account.quota?.buckets ?? [];

  return (
    <AccountCardFrame
      ctx={ctx}
      body={
        <div className="flex flex-col gap-1.5">
          {buckets.length > 0 ? (
            buckets.slice(0, 4).map((b) => (
              <div key={b.key} className="flex flex-col gap-0.5">
                <div className="flex items-center justify-between text-[11px]">
                  <span className="truncate" style={{ color: "var(--mote-text-secondary)" }}>
                    {b.label} {b.live?.projected ? "· 实时" : ""}
                  </span>
                  <span className="shrink-0 font-mono font-semibold">
                    {b.percentage}%
                    {b.resetAt ? ` · ${formatResetTimeHint(b.resetAt)}` : ""}
                  </span>
                </div>
                <MoteProgressBar percent={b.percentage} tone={bucketTone(b.percentage)} />
              </div>
            ))
          ) : (
            <div className="text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
              {account.quota?.isForbidden ? "账号无 Cloud Code 权限" : "待刷新多模型配额"}
            </div>
          )}
        </div>
      }
    />
  );
};

export const AntigravityDetailSections: React.FC<{
  readonly account: PublicAccountEnvelope<AntigravityPayload, AntigravityQuota>;
}> = ({ account }) => {
  const models = account.quota?.models ?? [];
  return (
    <div className="flex flex-col gap-2 text-xs">
      {account.payload?.projectId && (
        <div className="flex items-center gap-2">
          <span style={{ color: "var(--mote-text-tertiary)" }}>Cloud Project ID:</span>
          <span className="font-mono">{account.payload.projectId}</span>
          {account.payload.isGcpTos && <MoteBadge tone="neutral">GCP TOS</MoteBadge>}
        </div>
      )}
      {models.length > 0 && (
        <div className="grid grid-cols-2 gap-1.5 sm:grid-cols-3">
          {models.map((m) => (
            <div
              key={m.name}
              className="flex items-center justify-between rounded-[8px] px-2.5 py-1.5"
              style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
            >
              <span className="truncate">{m.displayName || m.name}</span>
              <span className="font-mono font-semibold">{m.percentage}%</span>
            </div>
          ))}
        </div>
      )}
    </div>
  );
};

export const AntigravityAutoGuardSection: React.FC<{
  readonly ctx: PlatformAutoGuardRenderContext<AntigravitySettings>;
}> = ({ ctx }) => {
  const [guard, setGuard] = useState(
    ctx.settings?.autoSwitch ?? {
      alertEnabled: false,
      autoSwitchEnabled: false,
      geminiThreshold: 15,
      claudeThreshold: 15,
      scopeMode: "all" as const,
      restartOnAutoSwitch: true,
    },
  );

  return (
    <section
      className="flex flex-col gap-3 rounded-[14px] p-4 text-xs"
      style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
    >
      <div className="flex items-center justify-between">
        <div>
          <h3 className="text-sm font-semibold">Antigravity 多模型池自动切号守护</h3>
          <p style={{ color: "var(--mote-text-tertiary)" }}>分别守护 Gemini 与 Claude 配额池，触发后同步写入 Desktop / IDE / CLI。</p>
        </div>
        <MoteButton size="sm" variant="primary" disabled={ctx.saving} onClick={() => void ctx.onSave({ ...ctx.settings, autoSwitch: guard })}>
          {ctx.saving ? "保存中..." : "保存策略"}
        </MoteButton>
      </div>
      <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
        <label className="flex items-center justify-between rounded-[10px] px-3 py-2" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
          <span>低额自动切号</span>
          <MoteSwitch checked={guard.autoSwitchEnabled} onChange={(v) => setGuard({ ...guard, autoSwitchEnabled: v })} ariaLabel="低额自动切号" />
        </label>
        <label className="flex items-center justify-between rounded-[10px] px-3 py-2" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
          <span>切号后重启 Antigravity</span>
          <MoteSwitch checked={guard.restartOnAutoSwitch} onChange={(v) => setGuard({ ...guard, restartOnAutoSwitch: v })} ariaLabel="切号后重启 Antigravity" />
        </label>
        <div className="flex items-center justify-between rounded-[10px] px-3 py-2" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
          <span>Gemini 阈值 (%)</span>
          <div className="w-20">
            <MoteInput type="number" min={1} max={90} value={guard.geminiThreshold} onChange={(e) => setGuard({ ...guard, geminiThreshold: Number(e.target.value) || 15 })} />
          </div>
        </div>
        <div className="flex items-center justify-between rounded-[10px] px-3 py-2" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
          <span>Claude 阈值 (%)</span>
          <div className="w-20">
            <MoteInput type="number" min={1} max={90} value={guard.claudeThreshold} onChange={(e) => setGuard({ ...guard, claudeThreshold: Number(e.target.value) || 15 })} />
          </div>
        </div>
      </div>
    </section>
  );
};

export const AntigravitySettingsSection: React.FC<{
  readonly ctx: PlatformSettingsRenderContext<AntigravitySettings>;
}> = ({ ctx }) => {
  const sr = {
    ...DefaultAntigravitySmartRefreshSettings,
    ...(ctx.settings.smartRefresh ?? {}),
  };
  return (
    <div className="flex flex-col gap-2.5 text-xs">
      <label className="flex items-center justify-between">
        <span>切号同步写入 IDE (state.vscdb)</span>
        <MoteSwitch checked={ctx.settings.syncIde ?? true} onChange={(v) => ctx.onChange({ ...ctx.settings, syncIde: v })} ariaLabel="同步写入 IDE" />
      </label>
      <label className="flex items-center justify-between">
        <span>切号同步写入 agy CLI 会话</span>
        <MoteSwitch checked={ctx.settings.syncCli ?? true} onChange={(v) => ctx.onChange({ ...ctx.settings, syncCli: v })} ariaLabel="同步写入 agy CLI 会话" />
      </label>
      <AntigravitySmartRefreshCard
        value={sr}
        onChange={(smartRefresh) => ctx.onChange({ ...ctx.settings, smartRefresh })}
      />
    </div>
  );
};
