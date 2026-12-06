import React, { useState } from "react";
import { Upload } from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import {
  MoteBadge,
  MoteButton,
  MoteInput,
  MoteProgressBar,
  MoteSelect,
  MoteSwitch,
  showMoteToast,
} from "@mote/core-design-system";
import type {
  PlatformCardRenderContext,
  PlatformImportRenderContext,
  PlatformSettingsRenderContext,
} from "@mote/ai-sdk";
import { AccountCardFrame } from "@mote/ai-workbench";
import type { QoderChannel, QoderPayload, QoderQuota, QoderSettings } from "./types";

export const QoderAccountCard: React.FC<{
  readonly ctx: PlatformCardRenderContext<QoderPayload, QoderQuota>;
}> = ({ ctx }) => {
  const { account } = ctx;
  const q = account.quota;
  const channel = account.payload?.channel ?? "qoder_cn";
  const isCN = channel === "qoder_cn";

  return (
    <AccountCardFrame
      ctx={isCN ? ctx : { ...ctx, onCheckin: undefined }}
      body={
        <div className="flex flex-col gap-1.5 text-xs">
          <div className="flex items-center justify-between">
            <MoteBadge tone={isCN ? "accent" : "neutral"}>{isCN ? "国内版 (CN)" : "国际版 (Global)"}</MoteBadge>
            <span className="font-mono font-semibold">{q?.hasUsage ? `${q.remainingPercent}%` : "待刷新"}</span>
          </div>
          {q?.userQuota?.present && (
            <div className="flex flex-col gap-0.5">
              <div className="flex justify-between text-[11px]">
                <span style={{ color: "var(--mote-text-tertiary)" }}>基础配额</span>
                <span className="font-mono">{Math.round(q.userQuota.remaining)} / {Math.round(q.userQuota.total)}</span>
              </div>
              <MoteProgressBar percent={100 - q.userQuota.percentage} tone="accent" />
            </div>
          )}
          {q?.addOnQuota?.present && (
            <div className="flex justify-between text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
              <span>加油包剩余</span>
              <span className="font-mono">{Math.round(q.addOnQuota.remaining)}</span>
            </div>
          )}
        </div>
      }
    />
  );
};

export const QoderTokenImportTab: React.FC<{ readonly ctx: PlatformImportRenderContext }> = ({ ctx }) => {
  const env = useAppEnvironment();
  const [channel, setChannel] = useState<QoderChannel>("qoder_cn");
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);

  const handleImport = async () => {
    if (!text.trim()) return;
    setBusy(true);
    try {
      const res = await env.backend.call("qoder.importTokens", { text: text.trim(), channel });
      showMoteToast(`Qoder (${channel}) 导入完成：新增 ${res.added}，更新 ${res.updated}`);
      ctx.onDone();
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "导入失败");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="flex flex-col gap-3 text-xs" data-testid="qoder-token-import-tab">
      <div className="flex items-center justify-between gap-2">
        <span className="font-medium">严格隔离渠道</span>
        <div className="w-44">
          <MoteSelect
            value={channel}
            options={[
              { value: "qoder_cn", label: "国内版 (qoder_cn)" },
              { value: "qoder", label: "国际版 (qoder)" },
            ]}
            onValueChange={(v) => setChannel(v as QoderChannel)}
          />
        </div>
      </div>
      <textarea
        rows={5}
        value={text}
        onChange={(e) => setText(e.target.value)}
        placeholder="粘贴 Qoder token / refresh_token 或 JSON 数组（将按严格渠道标记校验隔离）..."
        className="w-full rounded-[12px] p-3 font-mono text-xs outline-none"
        style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)", color: "var(--mote-text-primary)" }}
      />
      <div className="flex justify-end">
        <MoteButton size="sm" variant="primary" disabled={busy || !text.trim()} icon={<Upload size={12} />} onClick={() => void handleImport()}>
          {busy ? "导入中..." : "导入 Qoder 凭据"}
        </MoteButton>
      </div>
    </div>
  );
};

export const QoderSettingsSection: React.FC<{
  readonly ctx: PlatformSettingsRenderContext<QoderSettings>;
}> = ({ ctx }) => {
  const checkin = ctx.settings.autoCheckin ?? { enabled: false, startTime: "08:30", endTime: "10:30" };
  return (
    <div className="flex flex-col gap-2 text-xs">
      <label className="flex items-center justify-between">
        <span>Qoder CN 每日自动错峰签到</span>
        <MoteSwitch
          checked={checkin.enabled}
          onChange={(v) => ctx.onChange({ ...ctx.settings, autoCheckin: { ...checkin, enabled: v } })}
          ariaLabel="Qoder CN 每日自动错峰签到"
        />
      </label>
      {checkin.enabled && (
        <div className="flex items-center gap-2">
          <MoteInput value={checkin.startTime} onChange={(e) => ctx.onChange({ ...ctx.settings, autoCheckin: { ...checkin, startTime: e.target.value } })} />
          <span>-</span>
          <MoteInput value={checkin.endTime} onChange={(e) => ctx.onChange({ ...ctx.settings, autoCheckin: { ...checkin, endTime: e.target.value } })} />
        </div>
      )}
    </div>
  );
};
