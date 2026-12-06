import React, { useState } from "react";
import { KeyRound } from "lucide-react";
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
import {
  formatResetTimeHint,
  type PlatformAutoGuardRenderContext,
  type PlatformCardRenderContext,
  type PlatformImportRenderContext,
  type PlatformSettingsRenderContext,
  type PublicAccountEnvelope,
} from "@mote/ai-sdk";
import { AccountCardFrame } from "@mote/ai-workbench";
import type { CodexAutoSwitchConfig, CodexPayload, CodexQuota, CodexSettings } from "./types";

function pctTone(pct: number): "success" | "warning" | "danger" {
  if (pct < 20) return "danger";
  if (pct < 45) return "warning";
  return "success";
}

export const CodexAccountCard: React.FC<{
  readonly ctx: PlatformCardRenderContext<CodexPayload, CodexQuota>;
}> = ({ ctx }) => {
  const { account } = ctx;
  const payload = account.payload;
  const quota = account.quota;
  const isApiKey = payload?.authMode === "apikey";

  return (
    <AccountCardFrame
      ctx={ctx}
      body={
        isApiKey ? (
          <div
            className="flex flex-col gap-1 rounded-[10px] px-2.5 py-2 text-[11px]"
            style={{ backgroundColor: "var(--mote-surface-subtle)" }}
          >
            <div className="flex items-center justify-between gap-2">
              <span className="font-medium">API Key 模式</span>
              <MoteBadge tone="accent">{payload?.apiModel || "默认模型"}</MoteBadge>
            </div>
            <div className="truncate font-mono" style={{ color: "var(--mote-text-tertiary)" }}>
              {payload?.apiBaseUrl || "https://api.openai.com/v1"}
            </div>
          </div>
        ) : (
          <div className="flex flex-col gap-1.5">
            {quota?.hourlyPresent && (
              <div className="flex flex-col gap-0.5">
                <div className="flex items-center justify-between text-[11px]">
                  <span style={{ color: "var(--mote-text-secondary)" }}>
                    5h 窗口 {quota.hourlyLive?.projected ? "· 实时" : ""}
                  </span>
                  <span className="font-mono font-semibold">
                    {quota.hourlyPercentage}%
                    {quota.hourlyResetAt ? ` · ${formatResetTimeHint(quota.hourlyResetAt)}` : ""}
                  </span>
                </div>
                <MoteProgressBar percent={quota.hourlyPercentage} tone={pctTone(quota.hourlyPercentage)} />
              </div>
            )}
            {quota?.weeklyPresent && (
              <div className="flex flex-col gap-0.5">
                <div className="flex items-center justify-between text-[11px]">
                  <span style={{ color: "var(--mote-text-secondary)" }}>
                    7d 周窗口 {quota.weeklyLive?.projected ? "· 实时" : ""}
                  </span>
                  <span className="font-mono font-semibold">
                    {quota.weeklyPercentage}%
                    {quota.weeklyResetAt ? ` · ${formatResetTimeHint(quota.weeklyResetAt)}` : ""}
                  </span>
                </div>
                <MoteProgressBar percent={quota.weeklyPercentage} tone={pctTone(quota.weeklyPercentage)} />
              </div>
            )}
            {quota?.codeReviewPresent && (
              <div className="flex items-center justify-between text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                <span>Code Review</span>
                <span className="font-mono">{quota.codeReviewPercentage ?? 0}%</span>
              </div>
            )}
          </div>
        )
      }
    />
  );
};

export const CodexApiKeyImportTab: React.FC<{ readonly ctx: PlatformImportRenderContext }> = ({ ctx }) => {
  const env = useAppEnvironment();
  const [name, setName] = useState("");
  const [apiKey, setApiKey] = useState("");
  const [baseUrl, setBaseUrl] = useState("");
  const [model, setModel] = useState("");
  const [busy, setBusy] = useState(false);

  const handleSubmit = async () => {
    if (!apiKey.trim()) {
      showMoteToast("请填写 API Key");
      return;
    }
    setBusy(true);
    try {
      await env.backend.call("codex.upsertApiKey", {
        name: name.trim() || undefined,
        apiKey: apiKey.trim(),
        baseUrl: baseUrl.trim() || undefined,
        model: model.trim() || undefined,
      });
      showMoteToast("Codex API Key 账号已添加");
      ctx.onDone();
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "添加 API Key 失败");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="flex flex-col gap-3 text-xs" data-testid="codex-apikey-import-tab">
      <div className="flex flex-col gap-1">
        <label className="font-medium">显示名称（可选）</label>
        <MoteInput value={name} onChange={(e) => setName(e.target.value)} placeholder="如：公司中转 Key" />
      </div>
      <div className="flex flex-col gap-1">
        <label className="font-medium">API Key *</label>
        <MoteInput type="password" value={apiKey} onChange={(e) => setApiKey(e.target.value)} placeholder="sk-..." />
      </div>
      <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
        <div className="flex flex-col gap-1">
          <label className="font-medium">自定义 Base URL（可选）</label>
          <MoteInput value={baseUrl} onChange={(e) => setBaseUrl(e.target.value)} placeholder="https://api.openai.com/v1" />
        </div>
        <div className="flex flex-col gap-1">
          <label className="font-medium">默认模型（可选）</label>
          <MoteInput value={model} onChange={(e) => setModel(e.target.value)} placeholder="gpt-5-codex" />
        </div>
      </div>
      <div className="flex justify-end">
        <MoteButton size="sm" variant="primary" disabled={busy || !apiKey.trim()} icon={<KeyRound size={12} />} onClick={() => void handleSubmit()}>
          {busy ? "保存中..." : "保存 API Key 账号"}
        </MoteButton>
      </div>
    </div>
  );
};

export const CodexDetailSections: React.FC<{
  readonly account: PublicAccountEnvelope<CodexPayload, CodexQuota>;
}> = ({ account }) => {
  const p = account.payload;
  if (!p) return null;
  return (
    <div
      className="grid grid-cols-2 gap-2 rounded-[12px] p-3 text-xs sm:grid-cols-3"
      style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
    >
      <div>
        <div style={{ color: "var(--mote-text-tertiary)" }}>认证方式</div>
        <div className="mt-0.5 font-medium">{p.authMode === "apikey" ? "API Key" : "ChatGPT OAuth"}</div>
      </div>
      {p.accountStructure && (
        <div>
          <div style={{ color: "var(--mote-text-tertiary)" }}>工作区结构</div>
          <div className="mt-0.5 font-medium">{p.accountStructure}</div>
        </div>
      )}
      {p.subscriptionActiveUntil && (
        <div>
          <div style={{ color: "var(--mote-text-tertiary)" }}>订阅到期</div>
          <div className="mt-0.5 font-mono">{p.subscriptionActiveUntil.slice(0, 10)}</div>
        </div>
      )}
      {p.apiKeyMasked && (
        <div>
          <div style={{ color: "var(--mote-text-tertiary)" }}>密钥掩码</div>
          <div className="mt-0.5 font-mono">{p.apiKeyMasked}</div>
        </div>
      )}
    </div>
  );
};

export const CodexAutoGuardSection: React.FC<{
  readonly ctx: PlatformAutoGuardRenderContext<CodexSettings>;
}> = ({ ctx }) => {
  const cur: CodexAutoSwitchConfig = ctx.settings?.autoSwitch ?? {
    alertEnabled: false,
    autoSwitchEnabled: false,
    primaryThreshold: 15,
    secondaryThreshold: 10,
    scopeMode: "all",
    restartOnAutoSwitch: true,
  };
  const [draft, setDraft] = useState<CodexAutoSwitchConfig>(cur);

  return (
    <section
      className="flex flex-col gap-3 rounded-[14px] p-4 text-xs"
      style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
    >
      <div className="flex items-center justify-between gap-2">
        <div>
          <h3 className="text-sm font-semibold">Codex 5h / 7d 双阈值自动切号守护</h3>
          <p style={{ color: "var(--mote-text-tertiary)" }}>任一窗口跌破阈值时自动从健康候选池切至最优 Codex 账号。</p>
        </div>
        <MoteButton
          size="sm"
          variant="primary"
          disabled={ctx.saving}
          onClick={() => void ctx.onSave({ ...ctx.settings, autoSwitch: draft })}
        >
          {ctx.saving ? "保存中..." : "保存策略"}
        </MoteButton>
      </div>
      <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
        <label className="flex items-center justify-between rounded-[10px] px-3 py-2" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
          <span>低额自动切号</span>
          <MoteSwitch checked={draft.autoSwitchEnabled} onChange={(v) => setDraft({ ...draft, autoSwitchEnabled: v })} ariaLabel="低额自动切号" />
        </label>
        <label className="flex items-center justify-between rounded-[10px] px-3 py-2" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
          <span>切号后重启 Codex 客户端</span>
          <MoteSwitch checked={draft.restartOnAutoSwitch} onChange={(v) => setDraft({ ...draft, restartOnAutoSwitch: v })} ariaLabel="切号后重启 Codex 客户端" />
        </label>
        <div className="flex items-center justify-between rounded-[10px] px-3 py-2" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
          <span>5h 主窗口阈值 (%)</span>
          <div className="w-20">
            <MoteInput type="number" min={1} max={90} value={draft.primaryThreshold} onChange={(e) => setDraft({ ...draft, primaryThreshold: Number(e.target.value) || 15 })} />
          </div>
        </div>
        <div className="flex items-center justify-between rounded-[10px] px-3 py-2" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
          <span>7d 周窗口阈值 (%)</span>
          <div className="w-20">
            <MoteInput type="number" min={1} max={90} value={draft.secondaryThreshold} onChange={(e) => setDraft({ ...draft, secondaryThreshold: Number(e.target.value) || 10 })} />
          </div>
        </div>
        <div className="flex items-center justify-between rounded-[10px] px-3 py-2 sm:col-span-2" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
          <span>候选账号范围</span>
          <div className="w-40">
            <MoteSelect
              value={draft.scopeMode}
              options={[
                { value: "all", label: "全部健康账号" },
                { value: "group", label: "仅指定分组" },
              ]}
              onValueChange={(v) => setDraft({ ...draft, scopeMode: v as CodexAutoSwitchConfig["scopeMode"] })}
            />
          </div>
        </div>
      </div>
    </section>
  );
};

export const CodexSettingsSection: React.FC<{
  readonly ctx: PlatformSettingsRenderContext<CodexSettings>;
}> = ({ ctx }) => (
  <div className="flex flex-col gap-2.5 text-xs">
    <label className="flex items-center justify-between">
      <span>切号时同步写入 WSL ~/.codex/auth.json</span>
      <MoteSwitch checked={Boolean(ctx.settings.syncWsl)} onChange={(v) => ctx.onChange({ ...ctx.settings, syncWsl: v })} ariaLabel="同步写入 WSL" />
    </label>
    {ctx.settings.syncWsl && (
      <MoteInput
        value={ctx.settings.wslConfigDir ?? ""}
        onChange={(e) => ctx.onChange({ ...ctx.settings, wslConfigDir: e.target.value })}
        placeholder="WSL .codex 路径（留空自动探测默认发行版）"
      />
    )}
  </div>
);
