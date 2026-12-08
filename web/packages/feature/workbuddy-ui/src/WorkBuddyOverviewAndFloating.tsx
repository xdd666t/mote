import React, { useEffect, useRef, useState } from "react";
import { CalendarCheck2, Loader2 } from "lucide-react";
import { MoteBadge, MoteButton, MoteSwitch, showMoteToast } from "@mote/core-design-system";
import {
  formatCredits,
  maskIdentity,
  planBadgeTone,
  useAIStore,
  type PlatformAutoGuardRenderContext,
  type PlatformImportTabExtraContext,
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
  PlatformCheckinAllButton,
  RegionFilterPill,
  type RegionFilterValue,
} from "@mote/ai-workbench";
import {
  isWorkBuddyCN,
  WORKBUDDY_PARTITION_OPTIONS,
  type WorkBuddyAlertConfig,
  type WorkBuddyPayload,
  type WorkBuddyQuota,
  type WorkBuddySettings,
} from "./types";

export const ActiveWorkBuddySummary: React.FC<{
  readonly ctx: PlatformOverviewBodyContext<WorkBuddyPayload, WorkBuddyQuota>;
}> = ({ ctx }) => {
  const { account, privacyMode } = ctx;
  const p = account.payload ?? {};
  const q = account.quota;
  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-center justify-between gap-2">
        <span
          className="truncate text-[13px] font-semibold"
          style={{ color: "var(--mote-text-primary)" }}
        >
          {maskIdentity(p.nickname || account.identity || p.uid, privacyMode)}
        </span>
        <MoteBadge tone={planBadgeTone(q?.planBadge)}>{q?.planLabel || "待刷新"}</MoteBadge>
      </div>
      <div className="flex items-baseline justify-between gap-2">
        <span
          className="font-mono text-[18px] font-bold tabular-nums"
          style={{ color: "var(--mote-text-primary)" }}
        >
          {q?.unlimited ? "无限制" : q?.hasTotalLeft ? formatCredits(q.totalLeft) : "--"}
          {!q?.unlimited && q?.hasTotalLeft && (
            <span
              className="ml-1 text-[11px] font-normal"
              style={{ color: "var(--mote-text-tertiary)" }}
            >
              积分
            </span>
          )}
        </span>
        <div className="flex items-center gap-1.5">
          {q && (q.expiring24h ?? 0) > 0 && (
            <MoteBadge tone="warning">24h到期 {formatCredits(q.expiring24h)}</MoteBadge>
          )}
          {p.checkin?.checkedInToday && <MoteBadge tone="success">今日已签</MoteBadge>}
        </div>
      </div>
    </div>
  );
};

export const FloatingWorkBuddyBody: React.FC<{
  readonly ctx: PlatformOverviewBodyContext<WorkBuddyPayload, WorkBuddyQuota>;
}> = ({ ctx }) => {
  const { account, privacyMode, refreshing } = ctx;
  const p = account.payload ?? {};
  const q = account.quota;
  return (
    <>
      <div className="flex items-center justify-between gap-2">
        <div className="flex min-w-0 items-center gap-1.5">
          <span className="truncate text-xs font-semibold">
            {maskIdentity(p.nickname || account.identity || p.uid, privacyMode)}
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
        <MoteBadge tone={planBadgeTone(q?.planBadge)}>{q?.planLabel || "待刷新"}</MoteBadge>
      </div>
      <div className="flex items-baseline justify-between gap-2">
        <span className="font-mono text-[16px] font-bold tabular-nums">
          {q?.unlimited ? "无限制" : q?.hasTotalLeft ? `${formatCredits(q.totalLeft)} 积分` : "--"}
        </span>
        {q && (q.expiring24h ?? 0) > 0 && (
          <MoteBadge tone="warning">24h到期 {formatCredits(q.expiring24h)}</MoteBadge>
        )}
      </div>
    </>
  );
};

export const WorkBuddyAutoGuardSection: React.FC<{
  readonly ctx: PlatformAutoGuardRenderContext<WorkBuddySettings>;
}> = ({ ctx }) => {
  const openDialog = useAIStore((s) => s.openDialog);
  const chk = ctx.settings.autoCheckin;
  const alertCfg: WorkBuddyAlertConfig = {
    alertEnabled: true,
    autoSwitchEnabled: false,
    creditLeftThreshold: 50,
    expiryWarningHours: 24,
    scopeMode: "all",
    selectionStrategy: "fefo",
    restartOnAutoSwitch: true,
    ...(ctx.settings.alert ?? {}),
  };

  const [draft, setDraft] = useState<WorkBuddyAlertConfig>(alertCfg);
  const debounceRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const latestSettingsRef = useRef(ctx.settings);
  latestSettingsRef.current = ctx.settings;

  useEffect(() => {
    setDraft(alertCfg);
  }, [
    alertCfg.autoSwitchEnabled,
    alertCfg.creditLeftThreshold,
    alertCfg.scopeMode,
    alertCfg.candidateGroupId,
    alertCfg.candidateAccountIds,
    alertCfg.selectionStrategy,
    alertCfg.restartOnAutoSwitch,
  ]);

  useEffect(
    () => () => {
      if (debounceRef.current !== null) clearTimeout(debounceRef.current);
    },
    [],
  );

  const patchImmediate = (next: Partial<WorkBuddyAlertConfig>) => {
    if (debounceRef.current !== null) {
      clearTimeout(debounceRef.current);
      debounceRef.current = null;
    }
    const merged = { ...draft, ...next };
    setDraft(merged);
    void ctx.onSave({ ...latestSettingsRef.current, alert: merged });
  };

  const patchDebounced = (next: Partial<WorkBuddyAlertConfig>) => {
    const merged = { ...draft, ...next };
    setDraft(merged);
    if (debounceRef.current !== null) clearTimeout(debounceRef.current);
    debounceRef.current = setTimeout(() => {
      debounceRef.current = null;
      void ctx.onSave({ ...latestSettingsRef.current, alert: merged });
    }, 450);
  };

  return (
    <div className="grid gap-3 lg:grid-cols-2">
      <AutoGuardSettingCard>
        <AutoGuardToggleRow
          title="积分低额时自动切换同渠道最优备用号"
          desc="严格隔离国内版与国际版，按选号策略挑选健康备用号并支持失败顺位接管"
          checked={draft.autoSwitchEnabled}
          onChange={(v) => patchImmediate({ autoSwitchEnabled: v })}
        />
        <AutoGuardToggleRow
          title="自动切号时安全重启 WorkBuddy"
          desc="切号写入本机凭据后关闭并重新拉起客户端"
          checked={draft.restartOnAutoSwitch}
          onChange={(v) => patchImmediate({ restartOnAutoSwitch: v })}
        />
        <div
          className="flex items-center justify-between gap-2 pt-2 text-xs"
          style={{ borderTop: "1px solid var(--mote-border)" }}
        >
          <span
            className="inline-flex items-center gap-1.5"
            style={{ color: "var(--mote-text-secondary)" }}
          >
            <CalendarCheck2 size={13} />
            错峰自动签到：
            {chk?.enabled ? `${chk.startTime || "08:30"} - ${chk.endTime || "10:30"}` : "未开启"}
          </span>
          <MoteButton
            size="sm"
            variant="secondary"
            onClick={() =>
              openDialog({ kind: "settings", platform: "workbuddy", initialTab: "checkin" })
            }
          >
            配置签到窗口
          </MoteButton>
        </div>
      </AutoGuardSettingCard>

      <AutoGuardSettingCard>
        <AutoGuardNumberField
          label="剩余积分触发阈值"
          value={draft.creditLeftThreshold}
          min={0}
          max={100000}
          onChange={(v) => patchDebounced({ creditLeftThreshold: v })}
        />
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

export const WorkBuddyToolbarExtra: React.FC<{
  readonly ctx: PlatformToolbarRenderContext<
    WorkBuddyPayload,
    WorkBuddyQuota,
    WorkBuddySettings
  >;
}> = ({ ctx }) => {
  const batchBusy = useAIStore((s) => s.batchBusy);
  const performCheckinAll = useAIStore((s) => s.performCheckinAll);
  const cnCount = ctx.snapshot.accounts.filter((a) =>
    isWorkBuddyCN(a.payload?.partition || a.partitionKey, a.payload?.domain),
  ).length;
  if (cnCount === 0) return null;
  return (
    <PlatformCheckinAllButton
      context={{
        busy: batchBusy,
        label: "一键签到",
        testId: "wb-checkin-all-btn",
        onCheckinAll: () =>
          void performCheckinAll("workbuddy", "manual")
            .then((log) =>
              showMoteToast(
                `WorkBuddy 批量签到完成：新签 ${log.successCount} · 已签 ${log.alreadyCheckedCount} · 失败 ${log.failedCount}`,
              ),
            )
            .catch((e) => showMoteToast(e instanceof Error ? e.message : "批量签到失败")),
      }}
    />
  );
};

export const WorkBuddyRegionFilterExtra: React.FC<{
  readonly ctx: PlatformToolbarRenderContext<
    WorkBuddyPayload,
    WorkBuddyQuota,
    WorkBuddySettings
  >;
}> = ({ ctx }) => {
  const subTab = useAIStore((s) => s.platformSubTabs.workbuddy ?? "accounts");
  if (subTab !== "accounts") return null;
  const accounts = ctx.snapshot.accounts;
  const cnCount = accounts.filter((a) =>
    isWorkBuddyCN(a.payload?.partition || a.partitionKey, a.payload?.domain),
  ).length;
  const globalCount = accounts.length - cnCount;
  if (globalCount === 0 && ctx.partitionKey !== "global") return null;
  const val: RegionFilterValue =
    ctx.partitionKey === "cn" || ctx.partitionKey === "global" ? ctx.partitionKey : "all";
  return (
    <RegionFilterPill
      context={{
        value: val,
        cnCount,
        globalCount,
        onChange: (next) => ctx.onChangePartitionKey?.(next),
      }}
    />
  );
};

export const WorkBuddyPartitionPickerExtra: React.FC<{
  readonly ctx: PlatformImportTabExtraContext;
}> = ({ ctx }) => {
  const cur = ctx.partitionKey === "workbuddy_ai" ? "workbuddy_ai" : "cn";
  return (
    <div className="flex flex-wrap items-center gap-1.5">
      <span className="text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>
        WorkBuddy 版本（国内 / 国际隔离）：
      </span>
      {WORKBUDDY_PARTITION_OPTIONS.map((opt) => {
        const active = cur === opt.id;
        return (
          <button
            key={opt.id}
            type="button"
            onClick={() => ctx.onChangePartitionKey(opt.id)}
            className="h-6 rounded-full px-2.5 text-[11px] font-medium cursor-pointer transition-colors"
            style={{
              backgroundColor: active ? "var(--mote-accent-soft)" : "var(--mote-surface)",
              color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
              border: active ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
            }}
          >
            {opt.label}
          </button>
        );
      })}
    </div>
  );
};

export const WorkBuddyLinkageSection: React.FC<{
  readonly ctx: PlatformSettingsRenderContext<WorkBuddySettings>;
}> = ({ ctx }) => {
  const s = ctx.settings;
  return (
    <div
      className="flex items-center justify-between gap-3 rounded-[12px] p-3.5"
      style={{
        backgroundColor: "var(--mote-surface-subtle)",
        border: "1px solid var(--mote-border)",
      }}
    >
      <div>
        <div className="text-xs font-medium" style={{ color: "var(--mote-text-primary)" }}>
          切号时共享本地历史会话
        </div>
        <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
          切号前自动备份并迁移本地 workbuddy.db 会话索引、置顶任务与历史正文至新账号
        </div>
      </div>
      <MoteSwitch
        checked={Boolean(s.shareSessionsOnSwitch)}
        onChange={(v) => ctx.onChange({ ...s, shareSessionsOnSwitch: v })}
        ariaLabel="WorkBuddy 切号时共享本地历史会话"
      />
    </div>
  );
};
