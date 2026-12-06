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
import type { TraePayload, TraeQuota, TraeSettings, TraeVariant } from "./types";

const VARIANT_LABELS: Record<TraeVariant, string> = {
  trae_cn: "国内版 (CN)",
  trae: "国际版",
  trae_solo_cn: "SOLO 国内",
  trae_solo: "SOLO 国际",
};

export const TraeAccountCard: React.FC<{
  readonly ctx: PlatformCardRenderContext<TraePayload, TraeQuota>;
}> = ({ ctx }) => {
  const { account } = ctx;
  const q = account.quota;
  const variant = account.payload?.variant ?? "trae_cn";
  const isCN = variant === "trae_cn" || variant === "trae_solo_cn";

  return (
    <AccountCardFrame
      ctx={isCN ? ctx : { ...ctx, onCheckin: undefined }}
      body={
        <div className="flex flex-col gap-1.5 text-xs">
          <div className="flex items-center justify-between">
            <MoteBadge tone="neutral">{VARIANT_LABELS[variant] ?? variant}</MoteBadge>
            {q?.hasUsage ? (
              <span className="font-mono font-semibold">
                {q.creditsUnlimited
                  ? "无限"
                  : q.usageModel === "usd" && q.totalUsd
                    ? `$${(q.totalUsd - (q.spentUsd ?? 0)).toFixed(2)} 剩`
                    : `${q.remainingPercent}%`}
              </span>
            ) : (
              <span style={{ color: "var(--mote-text-tertiary)" }}>待刷新</span>
            )}
          </div>
          {q?.hasUsage && !q.creditsUnlimited && (
            <MoteProgressBar
              percent={q.remainingPercent}
              tone={q.remainingPercent < 20 ? "danger" : q.remainingPercent < 45 ? "warning" : "success"}
            />
          )}
          {isCN && account.payload?.checkin && (
            <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
              {account.payload.checkin.checkedInToday ? "CN 今日已签到" : "CN 今日待签到"}
            </div>
          )}
        </div>
      }
    />
  );
};

export const TraeTokenImportTab: React.FC<{ readonly ctx: PlatformImportRenderContext }> = ({ ctx }) => {
  const env = useAppEnvironment();
  const [variant, setVariant] = useState<TraeVariant>("trae_cn");
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);

  const handleImport = async () => {
    if (!text.trim()) return;
    setBusy(true);
    try {
      const res = await env.backend.call("trae.importTokens", { text: text.trim(), variant });
      showMoteToast(`Trae 凭据导入完成：新增 ${res.added}，更新 ${res.updated}`);
      ctx.onDone();
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "导入失败");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="flex flex-col gap-3 text-xs" data-testid="trae-token-import-tab">
      <div className="flex items-center justify-between gap-2">
        <span className="font-medium">目标变体</span>
        <div className="w-40">
          <MoteSelect
            value={variant}
            options={Object.entries(VARIANT_LABELS).map(([value, label]) => ({ value, label }))}
            onValueChange={(v) => setVariant(v as TraeVariant)}
          />
        </div>
      </div>
      <textarea
        rows={5}
        value={text}
        onChange={(e) => setText(e.target.value)}
        placeholder="粘贴 Trae storage.json 凭据、token / refresh_token 或 JSON 数组..."
        className="w-full rounded-[12px] p-3 font-mono text-xs outline-none"
        style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)", color: "var(--mote-text-primary)" }}
      />
      <div className="flex justify-end">
        <MoteButton size="sm" variant="primary" disabled={busy || !text.trim()} icon={<Upload size={12} />} onClick={() => void handleImport()}>
          {busy ? "导入中..." : "导入 Trae 凭据"}
        </MoteButton>
      </div>
    </div>
  );
};

export const TraeSettingsSection: React.FC<{
  readonly ctx: PlatformSettingsRenderContext<TraeSettings>;
}> = ({ ctx }) => {
  const checkin = ctx.settings.autoCheckin ?? { enabled: false, startTime: "08:30", endTime: "10:30" };
  return (
    <div className="flex flex-col gap-2 text-xs">
      <label className="flex items-center justify-between">
        <span>Trae CN 每日自动错峰签到</span>
        <MoteSwitch
          checked={checkin.enabled}
          onChange={(v) => ctx.onChange({ ...ctx.settings, autoCheckin: { ...checkin, enabled: v } })}
          ariaLabel="Trae CN 每日自动错峰签到"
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
