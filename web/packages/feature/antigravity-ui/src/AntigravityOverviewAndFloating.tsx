import React, { useEffect, useRef, useState } from "react";
import { Clock, Loader2 } from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { MoteBadge, MoteProgressBar, MoteSwitch, showMoteToast } from "@mote/core-design-system";
import {
  formatLiveQuotaTooltip,
  maskIdentity,
  planBadgeTone,
  quotaTone,
  useAIStore,
  type PlatformAutoGuardRenderContext,
  type PlatformOverviewBodyContext,
  type PlatformSettingsRenderContext,
  type PlatformToolbarRenderContext,
} from "@mote/ai-sdk";
import {
  AutoGuardNumberField,
  AutoGuardScopeSelector,
  AutoGuardSettingCard,
  AutoGuardStrategySelector,
  AutoGuardToggleRow,
} from "@mote/ai-workbench";
import { AntigravityCliFloatingCard } from "./AntigravityCliFloatingCard";
import { formatAntigravityTier, getEffectiveAntigravityQuota } from "./antigravityHelpers";
import type {
  AntigravityAutoSwitchConfig,
  AntigravityPayload,
  AntigravityQuota,
  AntigravitySettings,
} from "./types";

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

export const ActiveAntigravitySummary: React.FC<{
  readonly ctx: PlatformOverviewBodyContext<AntigravityPayload, AntigravityQuota>;
}> = ({ ctx }) => {
  const { account, privacyMode, nowMs } = ctx;
  const tier = formatAntigravityTier(account.quota?.subscriptionTier);
  const eff = getEffectiveAntigravityQuota(account.quota?.buckets, nowMs, {
    isForbidden: account.quota?.isForbidden,
  });

  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-center justify-between gap-2">
        <span
          className="truncate text-[13px] font-semibold"
          style={{ color: "var(--mote-text-primary)" }}
        >
          {maskIdentity(account.identity || account.displayName, privacyMode)}
        </span>
        <MoteBadge tone={planBadgeTone(tier)}>{tier}</MoteBadge>
      </div>
      {eff.buckets.length > 0 ? (
        <div className="grid grid-cols-2 gap-2">
          {eff.buckets.slice(0, 4).map(({ bucket, effective }) => (
            <MiniQuotaCell
              key={bucket.key}
              label={bucket.label}
              pct={effective.percentage}
              hint={effective.resetLabel}
              tooltip={formatLiveQuotaTooltip(effective.live)}
            />
          ))}
        </div>
      ) : (
        <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
          {account.quota?.isForbidden ? "账号受限，需验证" : "尚未拉取模型配额"}
        </div>
      )}
    </div>
  );
};

export const FloatingAntigravityBody: React.FC<{
  readonly ctx: PlatformOverviewBodyContext<AntigravityPayload, AntigravityQuota>;
}> = ({ ctx }) => {
  const { account, privacyMode, nowMs, refreshing } = ctx;
  const eff = getEffectiveAntigravityQuota(account.quota?.buckets, nowMs, {
    isForbidden: account.quota?.isForbidden,
  });
  const tier = formatAntigravityTier(account.quota?.subscriptionTier);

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
        <MoteBadge tone={planBadgeTone(tier)}>{tier}</MoteBadge>
      </div>
      {eff.buckets.length > 0 ? (
        <div className="grid grid-cols-2 gap-1.5">
          {eff.buckets.slice(0, 4).map(({ bucket, effective }) => (
            <MiniQuotaCell
              key={bucket.key}
              label={bucket.label}
              pct={effective.percentage}
              hint={effective.resetLabel}
              tooltip={formatLiveQuotaTooltip(effective.live)}
              compact
            />
          ))}
        </div>
      ) : (
        <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
          待刷新模型配额
        </div>
      )}
    </>
  );
};

export const AntigravityAutoGuardSection: React.FC<{
  readonly ctx: PlatformAutoGuardRenderContext<AntigravitySettings>;
}> = ({ ctx }) => {
  const autoSwitch: AntigravityAutoSwitchConfig = {
    alertEnabled: true,
    autoSwitchEnabled: false,
    claudeEnabled: false,
    geminiEnabled: false,
    claudeThreshold: 15,
    geminiThreshold: 15,
    fiveHourThreshold: 15,
    weeklyThreshold: 15,
    scopeMode: "all",
    selectionStrategy: "fefo",
    restartOnAutoSwitch: true,
    ...(ctx.settings.autoSwitch ?? {}),
  };

  const [draft, setDraft] = useState<AntigravityAutoSwitchConfig>(autoSwitch);
  const debounceRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const latestSettingsRef = useRef(ctx.settings);
  latestSettingsRef.current = ctx.settings;

  useEffect(() => {
    setDraft(autoSwitch);
  }, [
    autoSwitch.autoSwitchEnabled,
    autoSwitch.claudeEnabled,
    autoSwitch.geminiEnabled,
    autoSwitch.claudeThreshold,
    autoSwitch.geminiThreshold,
    autoSwitch.fiveHourThreshold,
    autoSwitch.weeklyThreshold,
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

  const patchImmediate = (next: Partial<AntigravityAutoSwitchConfig>) => {
    if (debounceRef.current !== null) {
      clearTimeout(debounceRef.current);
      debounceRef.current = null;
    }
    const merged = { ...draft, ...next };
    setDraft(merged);
    void ctx.onSave({ ...latestSettingsRef.current, autoSwitch: merged });
  };

  const patchDebounced = (next: Partial<AntigravityAutoSwitchConfig>) => {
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
          desc="默认关闭；开启后自动写入 Desktop / IDE / CLI 三端并记录切前快照"
          checked={draft.autoSwitchEnabled}
          onChange={(v) => patchImmediate({ autoSwitchEnabled: v })}
        />
        <AutoGuardToggleRow
          title="监测 Claude 模型族"
          desc="默认关闭；低于下方阈值时触发预警或自动切换"
          checked={Boolean(draft.claudeEnabled)}
          onChange={(v) => patchImmediate({ claudeEnabled: v })}
        />
        <AutoGuardToggleRow
          title="监测 Gemini 模型族"
          desc="默认关闭；低于下方阈值时触发预警或自动切换"
          checked={Boolean(draft.geminiEnabled)}
          onChange={(v) => patchImmediate({ geminiEnabled: v })}
        />
        <AutoGuardToggleRow
          title="自动切号时重启 Antigravity"
          desc="关闭旧客户端进程并重新拉起以立即生效"
          checked={draft.restartOnAutoSwitch}
          onChange={(v) => patchImmediate({ restartOnAutoSwitch: v })}
        />
      </AutoGuardSettingCard>

      <AutoGuardSettingCard>
        <div className="grid grid-cols-2 gap-2.5">
          <AutoGuardNumberField
            label="Claude 阈值 (%)"
            value={draft.claudeThreshold}
            min={1}
            max={90}
            onChange={(v) => patchDebounced({ claudeThreshold: v })}
          />
          <AutoGuardNumberField
            label="Gemini 阈值 (%)"
            value={draft.geminiThreshold}
            min={1}
            max={90}
            onChange={(v) => patchDebounced({ geminiThreshold: v })}
          />
          <AutoGuardNumberField
            label="5h 窗口阈值 (%)"
            value={draft.fiveHourThreshold ?? 15}
            min={1}
            max={90}
            onChange={(v) => patchDebounced({ fiveHourThreshold: v })}
          />
          <AutoGuardNumberField
            label="Weekly 阈值 (%)"
            value={draft.weeklyThreshold ?? 15}
            min={1}
            max={90}
            onChange={(v) => patchDebounced({ weeklyThreshold: v })}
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
        <AutoGuardStrategySelector
          value={draft.selectionStrategy ?? "fefo"}
          onChange={(selectionStrategy) => patchImmediate({ selectionStrategy })}
        />
      </AutoGuardSettingCard>
    </div>
  );
};

export const AntigravityLinkageSection: React.FC<{
  readonly ctx: PlatformSettingsRenderContext<AntigravitySettings>;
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
        Antigravity 三端同步（Desktop + IDE + CLI）
      </div>
      <div className="flex items-center justify-between gap-3">
        <div>
          <div className="text-xs font-medium" style={{ color: "var(--mote-text-primary)" }}>
            同步写入 IDE `state.vscdb`
          </div>
          <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
            使用 SQLite BEGIN IMMEDIATE 排他事务原子更新 Antigravity IDE
          </div>
        </div>
        <MoteSwitch
          checked={s.syncIde !== false}
          onChange={(v) => ctx.onChange({ ...s, syncIde: v })}
          ariaLabel="同步写入 Antigravity IDE"
        />
      </div>
      <div
        className="flex items-center justify-between gap-3 pt-2"
        style={{ borderTop: "1px solid var(--mote-border)" }}
      >
        <div>
          <div className="text-xs font-medium" style={{ color: "var(--mote-text-primary)" }}>
            同步写入 agy CLI 会话文件
          </div>
          <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
            若已初始化 ~/.gemini/antigravity-cli，切号时同步刷新令牌
          </div>
        </div>
        <MoteSwitch
          checked={s.syncCli !== false}
          onChange={(v) => ctx.onChange({ ...s, syncCli: v })}
          ariaLabel="同步写入 agy CLI"
        />
      </div>
    </div>
  );
};

export const AntigravityFloatingHost: React.FC<{
  readonly ctx: PlatformToolbarRenderContext<
    AntigravityPayload,
    AntigravityQuota,
    AntigravitySettings
  >;
}> = ({ ctx }) => {
  const env = useAppEnvironment();
  const updateGlobalSettings = useAIStore((s) => s.updateGlobalSettings);
  const refreshAccount = useAIStore((s) => s.refreshAccount);
  const refreshAll = useAIStore((s) => s.refreshAll);

  return (
    <AntigravityCliFloatingCard
      visible
      onPickManualPath={async () => {
        const res = await env.backend
          .call("host.pickFile", { title: "选择 Antigravity CLI (agy) 可执行文件" })
          .catch(() => null);
        return res?.path ?? null;
      }}
      onSaveManualPath={async (exePath) => {
        const cur = ctx.snapshot.globalSettings;
        await updateGlobalSettings({
          ...cur,
          customClientPaths: {
            ...(cur.customClientPaths ?? {}),
            antigravity_cli: exePath,
          },
        });
      }}
      onCopyText={async (text, label) => {
        await env.backend
          .call("host.writeClipboard", { text })
          .then(() => showMoteToast(`已复制${label}`))
          .catch(() => showMoteToast("复制失败"));
      }}
      onRefreshAfterInstall={async () => {
        const activeId = ctx.snapshot.activeAccountId;
        if (activeId) {
          await refreshAccount("antigravity", activeId, true);
        } else {
          await refreshAll("antigravity");
        }
      }}
    />
  );
};
