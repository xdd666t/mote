import React, { useState } from "react";
import { MoteBadge, MoteButton, MoteInput, MoteProgressBar, MoteSwitch } from "@mote/core-design-system";
import type {
  PlatformAutoGuardRenderContext,
  PlatformCardRenderContext,
  PlatformSettingsRenderContext,
  PublicAccountEnvelope,
} from "@mote/ai-sdk";
import { AccountCardFrame } from "@mote/ai-workbench";
import type { WorkBuddyPayload, WorkBuddyQuota, WorkBuddySettings } from "./types";

export const WorkBuddyAccountCard: React.FC<{
  readonly ctx: PlatformCardRenderContext<WorkBuddyPayload, WorkBuddyQuota>;
}> = ({ ctx }) => {
  const { account } = ctx;
  const quota = account.quota;
  const checkin = account.payload?.checkin;

  return (
    <AccountCardFrame
      ctx={ctx}
      body={
        <div className="flex flex-col gap-1.5 text-xs">
          <div className="flex items-center justify-between">
            <span style={{ color: "var(--mote-text-secondary)" }}>可用积分</span>
            <span className="font-mono text-sm font-semibold">
              {quota?.unlimited ? "无限积分" : `${Math.round(quota?.totalLeft ?? 0).toLocaleString()} Cr`}
            </span>
          </div>
          {(quota?.expiring24h ?? 0) > 0 && (
            <MoteBadge tone="warning">24h 内即将过期 {Math.round(quota?.expiring24h ?? 0)} Cr</MoteBadge>
          )}
          {checkin && (
            <div className="flex items-center justify-between text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
              <span>{checkin.checkedInToday ? `今日已签 · 连签 ${checkin.streakDays} 天` : "今日未签到"}</span>
              {checkin.todayCredit ? <span>+{checkin.todayCredit} Cr</span> : null}
            </div>
          )}
          {(quota?.groups ?? []).slice(0, 2).map((g) => (
            <div key={g.kind} className="flex flex-col gap-0.5">
              <div className="flex items-center justify-between text-[11px]">
                <span style={{ color: "var(--mote-text-tertiary)" }}>{g.label}</span>
                <span className="font-mono">{g.unlimited ? "无限" : `${Math.round(g.left)} / ${Math.round(g.total)}`}</span>
              </div>
              {!g.unlimited && <MoteProgressBar percent={g.remainPct} tone={g.expiring ? "warning" : "accent"} />}
            </div>
          ))}
        </div>
      }
    />
  );
};

export const WorkBuddyDetailSections: React.FC<{
  readonly account: PublicAccountEnvelope<WorkBuddyPayload, WorkBuddyQuota>;
}> = ({ account }) => {
  const groups = account.quota?.groups ?? [];
  if (groups.length === 0) return null;
  return (
    <div className="flex flex-col gap-2 text-xs">
      <h4 className="font-semibold" style={{ color: "var(--mote-text-secondary)" }}>积分包明细</h4>
      <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
        {groups.map((g) => (
          <div key={g.kind} className="rounded-[10px] p-2.5" style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}>
            <div className="flex justify-between font-medium">
              <span>{g.label}</span>
              <span className="font-mono">{g.unlimited ? "无限" : `${Math.round(g.left)} Cr`}</span>
            </div>
            {!g.unlimited && <MoteProgressBar percent={g.remainPct} tone={g.expiring ? "warning" : "accent"} />}
          </div>
        ))}
      </div>
    </div>
  );
};

export const WorkBuddyAutoGuardSection: React.FC<{
  readonly ctx: PlatformAutoGuardRenderContext<WorkBuddySettings>;
}> = ({ ctx }) => {
  const [alert, setAlert] = useState(
    ctx.settings?.alert ?? {
      alertEnabled: true,
      autoSwitchEnabled: false,
      creditLeftThreshold: 50,
      expiryWarningHours: 24,
      scopeMode: "all" as const,
      restartOnAutoSwitch: true,
    },
  );
  const [checkin, setCheckin] = useState(
    ctx.settings?.autoCheckin ?? { enabled: false, startTime: "08:30", endTime: "10:30" },
  );

  return (
    <section
      className="flex flex-col gap-3 rounded-[14px] p-4 text-xs"
      style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
    >
      <div className="flex items-center justify-between">
        <div>
          <h3 className="text-sm font-semibold">WorkBuddy 积分预警与错峰自动签到</h3>
          <p style={{ color: "var(--mote-text-tertiary)" }}>配置低积分自动切号阈值与每日随机错峰签到窗口。</p>
        </div>
        <MoteButton size="sm" variant="primary" disabled={ctx.saving} onClick={() => void ctx.onSave({ alert, autoCheckin: checkin })}>
          {ctx.saving ? "保存中..." : "保存策略"}
        </MoteButton>
      </div>
      <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
        <label className="flex items-center justify-between rounded-[10px] px-3 py-2" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
          <span>积分低额自动切号</span>
          <MoteSwitch checked={alert.autoSwitchEnabled} onChange={(v) => setAlert({ ...alert, autoSwitchEnabled: v })} ariaLabel="积分低额自动切号" />
        </label>
        <div className="flex items-center justify-between rounded-[10px] px-3 py-2" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
          <span>最低剩余积分阈值</span>
          <div className="w-24">
            <MoteInput type="number" min={0} value={alert.creditLeftThreshold} onChange={(e) => setAlert({ ...alert, creditLeftThreshold: Number(e.target.value) || 0 })} />
          </div>
        </div>
        <label className="flex items-center justify-between rounded-[10px] px-3 py-2" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
          <span>每日错峰自动签到</span>
          <MoteSwitch checked={checkin.enabled} onChange={(v) => setCheckin({ ...checkin, enabled: v })} ariaLabel="每日错峰自动签到" />
        </label>
        <div className="flex items-center gap-2 rounded-[10px] px-3 py-2" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
          <span>窗口</span>
          <MoteInput value={checkin.startTime} onChange={(e) => setCheckin({ ...checkin, startTime: e.target.value })} />
          <span>-</span>
          <MoteInput value={checkin.endTime} onChange={(e) => setCheckin({ ...checkin, endTime: e.target.value })} />
        </div>
      </div>
    </section>
  );
};

export const WorkBuddySettingsSection: React.FC<{
  readonly ctx: PlatformSettingsRenderContext<WorkBuddySettings>;
}> = ({ ctx }) => {
  const checkin = ctx.settings.autoCheckin ?? { enabled: false, startTime: "08:30", endTime: "10:30" };
  return (
    <div className="flex flex-col gap-2 text-xs">
      <label className="flex items-center justify-between">
        <span>启用每日自动签到</span>
        <MoteSwitch
          checked={checkin.enabled}
          onChange={(v) => ctx.onChange({ ...ctx.settings, autoCheckin: { ...checkin, enabled: v } })}
          ariaLabel="启用每日自动签到"
        />
      </label>
    </div>
  );
};
