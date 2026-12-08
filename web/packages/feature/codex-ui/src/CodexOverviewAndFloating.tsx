import React, { useEffect, useRef, useState } from "react";
import { Clock, FolderOpen, KeyRound, Loader2 } from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import {
  MoteBadge,
  MoteButton,
  MoteInput,
  MoteProgressBar,
  MoteSwitch,
  showMoteToast,
} from "@mote/core-design-system";
import {
  formatLiveQuotaTooltip,
  maskIdentity,
  planBadgeTone,
  quotaTone,
  useAIStore,
  type PlatformAutoGuardRenderContext,
  type PlatformImportRenderContext,
  type PlatformMetaEditorContext,
  type PlatformOverviewBodyContext,
  type PlatformSettingsRenderContext,
} from "@mote/ai-sdk";
import {
  AutoGuardNumberField,
  AutoGuardScopeSelector,
  AutoGuardSettingCard,
  AutoGuardStrategySelector,
  AutoGuardToggleRow,
} from "@mote/ai-workbench";
import { codexPlanLabel, getCodexSubscriptionInfo, getEffectiveCodexQuota } from "./codexHelpers";
import type { CodexAutoSwitchConfig, CodexPayload, CodexQuota, CodexSettings } from "./types";

const MiniQuotaCell: React.FC<{
  readonly label: string;
  readonly pct: number;
  readonly hint: string;
  readonly tooltip?: string;
  readonly compact?: boolean;
}> = ({ label, pct, hint, tooltip, compact = false }) => {
  const tone = quotaTone(pct);
  const color =
    tone === "danger"
      ? "var(--mote-danger)"
      : tone === "warning"
        ? "var(--mote-warning)"
        : "var(--mote-text-primary)";
  return (
    <div
      title={tooltip}
      className={
        compact
          ? "flex flex-col gap-1 rounded-[7px] px-2 py-1"
          : "flex flex-col gap-1 rounded-[8px] px-2.5 py-1.5"
      }
      style={{
        backgroundColor: compact ? "var(--mote-surface-subtle)" : "var(--mote-surface)",
      }}
    >
      <div
        className={`flex items-center justify-between gap-1 ${compact ? "text-[10px]" : "text-[11px]"}`}
      >
        <span className="truncate" style={{ color: "var(--mote-text-secondary)" }}>
          {label}
        </span>
        <span className="font-mono font-bold tabular-nums" style={{ color }}>
          {pct}%
        </span>
      </div>
      <MoteProgressBar percent={pct} tone={tone} height={3} />
      <div
        className={`flex items-center gap-0.5 truncate font-mono ${compact ? "text-[9px]" : "text-[10px]"}`}
        style={{ color: "var(--mote-text-tertiary)" }}
      >
        <Clock size={compact ? 8 : 9} className="shrink-0 opacity-75" />
        <span className="truncate">{hint}</span>
      </div>
    </div>
  );
};

export const ActiveCodexSummary: React.FC<{
  readonly ctx: PlatformOverviewBodyContext<CodexPayload, CodexQuota>;
}> = ({ ctx }) => {
  const { account, privacyMode, nowMs } = ctx;
  const p = account.payload ?? {};
  const isApiKey = p.authMode === "apikey";
  const plan = codexPlanLabel(account);
  const eff = getEffectiveCodexQuota(account.quota, nowMs);
  const subInfo = !isApiKey ? getCodexSubscriptionInfo(p.subscriptionActiveUntil, nowMs) : null;
  const subBadgeTone =
    subInfo?.tone === "expired"
      ? "danger"
      : subInfo?.tone === "warning"
        ? "warning"
        : "success";

  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-center justify-between gap-2">
        <span
          className="truncate text-[13px] font-semibold"
          style={{ color: "var(--mote-text-primary)" }}
        >
          {maskIdentity(account.identity || account.displayName, privacyMode)}
        </span>
        <div className="flex shrink-0 items-center gap-1">
          {subInfo && (
            <span title={`订阅有效至 ${subInfo.dateText}`}>
              <MoteBadge tone={subBadgeTone}>{subInfo.badgeLabel}</MoteBadge>
            </span>
          )}
          <MoteBadge tone={planBadgeTone(plan)}>{plan}</MoteBadge>
        </div>
      </div>
      {isApiKey ? (
        <div className="font-mono text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
          API Key · {p.apiKeyMasked || "sk-••••"}
        </div>
      ) : eff ? (
        <div className="grid grid-cols-2 gap-2">
          {eff.hourly && (
            <MiniQuotaCell
              label="5h 主窗口"
              pct={eff.hourly.percentage}
              hint={eff.hourly.resetLabel}
              tooltip={formatLiveQuotaTooltip(eff.hourly.live)}
            />
          )}
          {eff.weekly && (
            <MiniQuotaCell
              label="7d 周窗口"
              pct={eff.weekly.percentage}
              hint={eff.weekly.resetLabel}
              tooltip={formatLiveQuotaTooltip(eff.weekly.live)}
            />
          )}
        </div>
      ) : (
        <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
          尚未拉取配额，点击右上角刷新
        </div>
      )}
    </div>
  );
};

export const FloatingCodexBody: React.FC<{
  readonly ctx: PlatformOverviewBodyContext<CodexPayload, CodexQuota>;
}> = ({ ctx }) => {
  const { account, privacyMode, nowMs, refreshing } = ctx;
  const p = account.payload ?? {};
  const eff = getEffectiveCodexQuota(account.quota, nowMs);
  const plan = codexPlanLabel(account);
  const subInfo =
    p.authMode !== "apikey" ? getCodexSubscriptionInfo(p.subscriptionActiveUntil, nowMs) : null;
  const subBadgeTone =
    subInfo?.tone === "expired"
      ? "danger"
      : subInfo?.tone === "warning"
        ? "warning"
        : "success";

  return (
    <>
      <div className="flex items-center justify-between gap-2">
        <div className="flex min-w-0 items-center gap-1.5">
          <span className="truncate text-xs font-semibold">
            {maskIdentity(account.identity || account.displayName, privacyMode)}
          </span>
          {refreshing && (
            <span
              role="status"
              title="正在刷新配额"
              aria-label="正在刷新配额"
              data-testid="popover-active-refresh-spinner"
              className="inline-flex shrink-0 items-center"
            >
              <Loader2 size={12} className="animate-spin" style={{ color: "var(--mote-accent)" }} />
            </span>
          )}
        </div>
        <div className="flex shrink-0 items-center gap-1">
          {subInfo && (
            <span title={`订阅有效至 ${subInfo.dateText}`}>
              <MoteBadge tone={subBadgeTone}>{subInfo.badgeLabel}</MoteBadge>
            </span>
          )}
          <MoteBadge tone={planBadgeTone(plan)}>{plan}</MoteBadge>
        </div>
      </div>
      {eff ? (
        <div className="grid grid-cols-2 gap-1.5">
          {eff.hourly && (
            <MiniQuotaCell
              label="5h"
              pct={eff.hourly.percentage}
              hint={eff.hourly.resetLabel}
              tooltip={formatLiveQuotaTooltip(eff.hourly.live)}
              compact
            />
          )}
          {eff.weekly && (
            <MiniQuotaCell
              label="7d"
              pct={eff.weekly.percentage}
              hint={eff.weekly.resetLabel}
              tooltip={formatLiveQuotaTooltip(eff.weekly.live)}
              compact
            />
          )}
        </div>
      ) : (
        <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
          {p.authMode === "apikey" ? `API Key ${p.apiKeyMasked || ""}` : "待刷新配额"}
        </div>
      )}
    </>
  );
};

export const CodexAutoGuardSection: React.FC<{
  readonly ctx: PlatformAutoGuardRenderContext<CodexSettings>;
}> = ({ ctx }) => {
  const autoSwitch: CodexAutoSwitchConfig = {
    alertEnabled: true,
    autoSwitchEnabled: false,
    primaryThreshold: 15,
    secondaryThreshold: 10,
    scopeMode: "all",
    selectionStrategy: "fefo",
    restartOnAutoSwitch: true,
    ...(ctx.settings.autoSwitch ?? {}),
  };

  const [draft, setDraft] = useState<CodexAutoSwitchConfig>(autoSwitch);
  const debounceRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const latestSettingsRef = useRef(ctx.settings);
  latestSettingsRef.current = ctx.settings;

  useEffect(() => {
    setDraft(autoSwitch);
  }, [
    autoSwitch.autoSwitchEnabled,
    autoSwitch.primaryThreshold,
    autoSwitch.secondaryThreshold,
    autoSwitch.scopeMode,
    autoSwitch.candidateGroupId,
    autoSwitch.candidateAccountIds,
    autoSwitch.selectionStrategy,
    autoSwitch.restartOnAutoSwitch,
  ]);

  useEffect(
    () => () => {
      if (debounceRef.current !== null) clearTimeout(debounceRef.current);
    },
    [],
  );

  const patchImmediate = (next: Partial<CodexAutoSwitchConfig>) => {
    if (debounceRef.current !== null) {
      clearTimeout(debounceRef.current);
      debounceRef.current = null;
    }
    const merged = { ...draft, ...next };
    setDraft(merged);
    void ctx.onSave({ ...latestSettingsRef.current, autoSwitch: merged });
  };

  const patchDebounced = (next: Partial<CodexAutoSwitchConfig>) => {
    const merged = { ...draft, ...next };
    setDraft(merged);
    if (debounceRef.current !== null) clearTimeout(debounceRef.current);
    debounceRef.current = setTimeout(() => {
      debounceRef.current = null;
      void ctx.onSave({ ...latestSettingsRef.current, autoSwitch: merged });
    }, 450);
  };

  return (
    <div className="grid gap-3 lg:grid-cols-2">
      <AutoGuardSettingCard>
        <AutoGuardToggleRow
          title="低额时自动切换最优备用号"
          desc="默认关闭；开启后按选号策略自动从候选池挑选健康 Codex 账号接管，失败自动顺位切换"
          checked={draft.autoSwitchEnabled}
          onChange={(v) => patchImmediate({ autoSwitchEnabled: v })}
        />
        <AutoGuardToggleRow
          title="自动切号时安全重启 Codex"
          desc="先结束进程树再经 MSIX/EXE 重新拉起，防止旧会话异常"
          checked={draft.restartOnAutoSwitch}
          onChange={(v) => patchImmediate({ restartOnAutoSwitch: v })}
        />
        <AutoGuardStrategySelector
          value={draft.selectionStrategy ?? "fefo"}
          onChange={(selectionStrategy) => patchImmediate({ selectionStrategy })}
        />
      </AutoGuardSettingCard>

      <AutoGuardSettingCard>
        <div className="grid grid-cols-2 gap-2.5">
          <AutoGuardNumberField
            label="5h 主窗口触发阈值 (%)"
            value={draft.primaryThreshold}
            min={1}
            max={90}
            onChange={(v) => patchDebounced({ primaryThreshold: v })}
          />
          <AutoGuardNumberField
            label="7d 周窗口触发阈值 (%)"
            value={draft.secondaryThreshold}
            min={1}
            max={90}
            onChange={(v) => patchDebounced({ secondaryThreshold: v })}
          />
        </div>
        <AutoGuardScopeSelector
          scopeMode={draft.scopeMode}
          groupId={draft.candidateGroupId ?? ""}
          selectedAccountIds={draft.candidateAccountIds ?? []}
          groups={ctx.groups}
          accounts={ctx.accounts}
          onChange={(scopeMode, candidateGroupId, candidateAccountIds) =>
            patchImmediate({
              scopeMode,
              candidateGroupId,
              ...(candidateAccountIds ? { candidateAccountIds } : {}),
            })
          }
        />
      </AutoGuardSettingCard>
    </div>
  );
};

export const CodexLinkageSection: React.FC<{
  readonly ctx: PlatformSettingsRenderContext<CodexSettings>;
}> = ({ ctx }) => {
  const s = ctx.settings ?? {};
  return (
    <div
      className="flex flex-col gap-2.5 rounded-[12px] p-3.5"
      style={{
        backgroundColor: "var(--mote-surface-subtle)",
        border: "1px solid var(--mote-border)",
      }}
    >
      <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
        Codex WSL 同步与切号指定重启
      </div>
      <div className="flex items-center justify-between gap-3">
        <div>
          <div className="text-xs font-medium" style={{ color: "var(--mote-text-primary)" }}>
            切号同步写入 WSL 配置目录
          </div>
          <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
            例如 \\wsl$\Ubuntu\home\user\.codex
          </div>
        </div>
        <MoteSwitch
          checked={Boolean(s.syncWsl)}
          onChange={(v) => ctx.onChange({ ...s, syncWsl: v })}
          ariaLabel="同步 WSL Codex 配置目录"
        />
      </div>
      <div className="flex items-center gap-1.5">
        <MoteInput
          value={s.wslConfigDir ?? ""}
          onChange={(e) => ctx.onChange({ ...s, wslConfigDir: e.target.value })}
          placeholder="\\wsl$\Ubuntu\home\yourname\.codex"
        />
        {ctx.onPickDirectory && (
          <MoteButton
            size="sm"
            variant="secondary"
            icon={<FolderOpen size={12} />}
            onClick={() =>
              void ctx.onPickDirectory?.("选择 WSL .codex 配置目录").then((p) => {
                if (p) ctx.onChange({ ...s, wslConfigDir: p });
              })
            }
          >
            目录
          </MoteButton>
        )}
      </div>

      <div
        className="flex items-center justify-between gap-3 pt-2"
        style={{ borderTop: "1px solid var(--mote-border)" }}
      >
        <div>
          <div className="text-xs font-medium" style={{ color: "var(--mote-text-primary)" }}>
            切号后重启指定应用
          </div>
          <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
            可指定 VS Code / Cursor / Codex Desktop 的 .exe 路径
          </div>
        </div>
        <MoteSwitch
          checked={Boolean(s.restartAppOnSwitch)}
          onChange={(v) => ctx.onChange({ ...s, restartAppOnSwitch: v })}
          ariaLabel="切号后重启指定应用"
        />
      </div>
      <div className="flex items-center gap-1.5">
        <MoteInput
          value={s.specifiedAppPath ?? ""}
          onChange={(e) => ctx.onChange({ ...s, specifiedAppPath: e.target.value })}
          placeholder="指定切号重启的应用可执行文件路径"
        />
        {ctx.onPickClientExe && (
          <MoteButton
            size="sm"
            variant="secondary"
            icon={<FolderOpen size={12} />}
            onClick={() =>
              void ctx.onPickClientExe?.("Codex 联动应用").then((p) => {
                if (p) ctx.onChange({ ...s, specifiedAppPath: p });
              })
            }
          >
            选择
          </MoteButton>
        )}
      </div>

      <div
        className="flex items-center justify-between gap-3 pt-2"
        style={{ borderTop: "1px solid var(--mote-border)" }}
      >
        <div>
          <div className="text-xs font-medium" style={{ color: "var(--mote-text-primary)" }}>
            切号同步写入 OpenCode (openai)
          </div>
          <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
            自动识别 OpenCode V2 CLI 凭据库，未安装 V2 时回退合并 auth.json
          </div>
        </div>
        <MoteSwitch
          checked={Boolean(s.syncOpenCodeOnSwitch)}
          onChange={(v) => ctx.onChange({ ...s, syncOpenCodeOnSwitch: v })}
          ariaLabel="切号同步写入 OpenCode"
        />
      </div>

      {Boolean(s.syncOpenCodeOnSwitch) && (
        <div className="flex items-center justify-between gap-3 pl-3">
          <div>
            <div className="text-xs font-medium" style={{ color: "var(--mote-text-primary)" }}>
              同步后自动重启 OpenCode 客户端
            </div>
            <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
              切号同步 OpenCode 凭据后重启桌面端使其立即刷新登录态
            </div>
          </div>
          <MoteSwitch
            checked={Boolean(s.restartOpenCodeOnSwitch)}
            onChange={(v) => ctx.onChange({ ...s, restartOpenCodeOnSwitch: v })}
            ariaLabel="同步后自动重启 OpenCode 客户端"
          />
        </div>
      )}

      <div
        className="flex items-center justify-between gap-3 pt-2"
        style={{ borderTop: "1px solid var(--mote-border)" }}
      >
        <div>
          <div className="text-xs font-medium" style={{ color: "var(--mote-text-primary)" }}>
            切号同步写入 OpenClaw (openai-codex)
          </div>
          <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
            原子合并 auth-profiles.json 并自动清理过期 openai-codex:* 配置
          </div>
        </div>
        <MoteSwitch
          checked={Boolean(s.syncOpenClawOnSwitch)}
          onChange={(v) => ctx.onChange({ ...s, syncOpenClawOnSwitch: v })}
          ariaLabel="切号同步写入 OpenClaw"
        />
      </div>

      <div
        className="flex items-center justify-between gap-3 pt-2"
        style={{ borderTop: "1px solid var(--mote-border)" }}
      >
        <div>
          <div className="text-xs font-medium" style={{ color: "var(--mote-text-primary)" }}>
            切号同步写入 Hermes (openai-codex)
          </div>
          <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
            原子合并更新 ~/.hermes/auth.json 的 providers 与 credential_pool
          </div>
        </div>
        <MoteSwitch
          checked={Boolean(s.syncHermesOnSwitch)}
          onChange={(v) => ctx.onChange({ ...s, syncHermesOnSwitch: v })}
          ariaLabel="切号同步写入 Hermes"
        />
      </div>
    </div>
  );
};

export const CodexApiKeyImportForm: React.FC<{
  readonly ctx: PlatformImportRenderContext;
}> = ({ ctx }) => {
  const env = useAppEnvironment();
  const loadPlatform = useAIStore((s) => s.loadPlatform);
  const loadOverview = useAIStore((s) => s.loadOverview);
  const [name, setName] = useState("");
  const [apiKey, setApiKey] = useState("");
  const [baseUrl, setBaseUrl] = useState("");
  const [model, setModel] = useState("");
  const [notes, setNotes] = useState("");
  const [busy, setBusy] = useState(false);

  const handleSubmit = async () => {
    if (!apiKey.trim()) return;
    setBusy(true);
    try {
      await env.backend.call("codex.upsertApiKey", {
        name: name.trim(),
        apiKey: apiKey.trim(),
        baseUrl: baseUrl.trim(),
        model: model.trim(),
        notes: notes.trim(),
      });
      await Promise.all([loadPlatform("codex"), loadOverview()]);
      showMoteToast("Codex API Key 已安全加密保存");
      ctx.onDone();
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "保存 API Key 失败");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div
      className="flex flex-col gap-2.5 rounded-[12px] p-3.5"
      style={{
        backgroundColor: "var(--mote-surface-subtle)",
        border: "1px solid var(--mote-border)",
      }}
    >
      <div className="flex items-center gap-1.5 text-xs font-semibold">
        <KeyRound size={13} style={{ color: "var(--mote-accent)" }} />
        添加 Codex API Key（支持中转站 Base URL 与默认模型）
      </div>
      <div className="grid grid-cols-2 gap-2">
        <MoteInput
          value={name}
          onChange={(e) => setName(e.target.value)}
          placeholder="显示名称（如：公司中转 Key）"
        />
        <MoteInput
          type="password"
          value={apiKey}
          onChange={(e) => setApiKey(e.target.value)}
          placeholder="sk-..."
        />
        <MoteInput
          value={baseUrl}
          onChange={(e) => setBaseUrl(e.target.value)}
          placeholder="Base URL（可选，默认官方）"
        />
        <MoteInput
          value={model}
          onChange={(e) => setModel(e.target.value)}
          placeholder="默认模型（如：gpt-5-codex）"
        />
      </div>
      <MoteInput
        value={notes}
        onChange={(e) => setNotes(e.target.value)}
        placeholder="备注（可选）"
      />
      <div className="flex justify-end">
        <MoteButton
          size="sm"
          variant="primary"
          disabled={busy || !apiKey.trim()}
          icon={<KeyRound size={12} />}
          onClick={() => void handleSubmit()}
        >
          保存 API Key 账号
        </MoteButton>
      </div>
    </div>
  );
};

export const CodexApiKeyMetaExtra: React.FC<{
  readonly ctx: PlatformMetaEditorContext<CodexPayload, CodexQuota>;
}> = ({ ctx }) => {
  const env = useAppEnvironment();
  const loadPlatform = useAIStore((s) => s.loadPlatform);
  const { account, notes, registerSubmit } = ctx;
  const p = account.payload ?? {};
  const isApiKey = p.authMode === "apikey";

  const [name, setName] = useState(account.displayName || account.identity || "");
  const [apiKey, setApiKey] = useState("");
  const [baseUrl, setBaseUrl] = useState(p.apiBaseUrl || "");
  const [model, setModel] = useState(p.apiModel || "");

  useEffect(() => {
    setName(account.displayName || account.identity || "");
    setApiKey("");
    setBaseUrl(p.apiBaseUrl || "");
    setModel(p.apiModel || "");
  }, [account.id]);

  useEffect(() => {
    if (!isApiKey) {
      registerSubmit(null);
      return;
    }
    registerSubmit(async () => {
      try {
        await env.backend.call("codex.upsertApiKey", {
          id: account.id,
          name: name.trim(),
          apiKey: apiKey.trim(),
          baseUrl: baseUrl.trim(),
          model: model.trim(),
          notes: notes.trim(),
        });
        await loadPlatform("codex");
        return true;
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "保存 Codex API Key 失败");
        return false;
      }
    });
    return () => registerSubmit(null);
  }, [isApiKey, account.id, name, apiKey, baseUrl, model, notes, env.backend, loadPlatform, registerSubmit]);

  if (!isApiKey) return null;

  return (
    <>
      <div>
        <label
          className="mb-1 block text-[11px] font-medium"
          style={{ color: "var(--mote-text-secondary)" }}
        >
          名称
        </label>
        <MoteInput value={name} onChange={(e) => setName(e.target.value)} />
      </div>
      <div>
        <label
          className="mb-1 block text-[11px] font-medium"
          style={{ color: "var(--mote-text-secondary)" }}
        >
          新 API Key（留空保持不变）
        </label>
        <MoteInput
          type="password"
          value={apiKey}
          onChange={(e) => setApiKey(e.target.value)}
          placeholder="留空则沿用原加密密钥"
        />
      </div>
      <div className="grid grid-cols-2 gap-2">
        <div>
          <label
            className="mb-1 block text-[11px] font-medium"
            style={{ color: "var(--mote-text-secondary)" }}
          >
            Base URL
          </label>
          <MoteInput
            value={baseUrl}
            onChange={(e) => setBaseUrl(e.target.value)}
            placeholder="https://api.openai.com/v1"
          />
        </div>
        <div>
          <label
            className="mb-1 block text-[11px] font-medium"
            style={{ color: "var(--mote-text-secondary)" }}
          >
            默认模型
          </label>
          <MoteInput
            value={model}
            onChange={(e) => setModel(e.target.value)}
            placeholder="gpt-5-codex"
          />
        </div>
      </div>
    </>
  );
};
