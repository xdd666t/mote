import React from "react";
import { CalendarCheck2, ShieldAlert } from "lucide-react";
import { MoteButton, MoteInput, MoteSwitch } from "@mote/core-design-system";
import {
  getAIPlatformPlugin,
  type AccountGroup,
  type PercentAutoSwitchConfig,
} from "@mote/ai-sdk";

export const DefaultPercentAutoSwitchConfig: PercentAutoSwitchConfig = {
  alertEnabled: false,
  autoSwitchEnabled: false,
  threshold: 10,
  scopeMode: "all",
  candidateGroupId: "",
  candidateAccountIds: [],
  restartOnAutoSwitch: true,
};

export interface AutoCheckinBrief {
  readonly enabled: boolean;
  readonly startTime: string;
  readonly endTime: string;
}

export interface PlatformAutoGuardSectionProps {
  readonly platform: string;
  readonly config: PercentAutoSwitchConfig;
  readonly autoCheckin?: AutoCheckinBrief;
  readonly scopedGroups: readonly AccountGroup[];
  readonly onPatchImmediate: (patch: Partial<PercentAutoSwitchConfig>) => void;
  readonly onPatchDebounced: (patch: Partial<PercentAutoSwitchConfig>) => void;
  readonly onOpenSettings: () => void;
}

export const PlatformAutoGuardSection: React.FC<PlatformAutoGuardSectionProps> = ({
  platform,
  config,
  autoCheckin,
  scopedGroups,
  onPatchImmediate,
  onPatchDebounced,
  onOpenSettings,
}) => {
  const plugin = getAIPlatformPlugin(platform);
  const label = plugin?.displayName ?? platform;
  const switchDesc =
    plugin?.autoGuardSwitchDesc ??
    "自动跳过封禁/需重登账号，挑选剩余配额最高账号接管";
  const checkinLabel = plugin?.checkinTabLabel ?? label;

  return (
    <div className="grid gap-3 md:grid-cols-2">
      <AutoGuardSettingCard>
        <AutoGuardToggleRow
          title={`低额时自动切换最优 ${label} 备用号`}
          desc={switchDesc}
          checked={config.autoSwitchEnabled}
          onChange={(v) => onPatchImmediate({ autoSwitchEnabled: v })}
        />
        <AutoGuardToggleRow
          title={`自动切号时安全重启 ${label}`}
          desc="切号写入本机凭据后关闭并重新拉起客户端"
          checked={config.restartOnAutoSwitch}
          onChange={(v) => onPatchImmediate({ restartOnAutoSwitch: v })}
        />
      </AutoGuardSettingCard>

      <AutoGuardSettingCard>
        <AutoGuardNumberField
          label="剩余配额触发阈值 (%)"
          value={config.threshold}
          min={1}
          max={90}
          onChange={(v) => onPatchDebounced({ threshold: v })}
        />
        <AutoGuardScopeSelector
          scopeMode={config.scopeMode}
          groupId={config.candidateGroupId ?? ""}
          groups={scopedGroups}
          onChange={(scopeMode, candidateGroupId) =>
            onPatchImmediate({ scopeMode, candidateGroupId })
          }
        />
        {autoCheckin && (
          <div
            className="flex items-center justify-between gap-2 pt-2 text-xs"
            style={{ borderTop: "1px solid var(--mote-border)" }}
          >
            <span className="inline-flex items-center gap-1.5" style={{ color: "var(--mote-text-secondary)" }}>
              <CalendarCheck2 size={13} />
              {checkinLabel} 错峰签到：
              {autoCheckin.enabled ? `${autoCheckin.startTime} - ${autoCheckin.endTime}` : "未开启"}
            </span>
            <MoteButton size="sm" variant="secondary" onClick={onOpenSettings}>
              配置签到窗口
            </MoteButton>
          </div>
        )}
      </AutoGuardSettingCard>
    </div>
  );
};

export const AutoGuardSettingCard: React.FC<{ readonly children: React.ReactNode }> = ({ children }) => (
  <div
    className="flex flex-col gap-2.5 rounded-[11px] p-3"
    style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
  >
    {children}
  </div>
);

export const AutoGuardToggleRow: React.FC<{
  readonly title: string;
  readonly desc: string;
  readonly checked: boolean;
  readonly onChange: (v: boolean) => void;
}> = ({ title, desc, checked, onChange }) => (
  <div className="flex items-center justify-between gap-3">
    <div className="min-w-0">
      <div className="text-xs font-medium" style={{ color: "var(--mote-text-primary)" }}>
        {title}
      </div>
      <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
        {desc}
      </div>
    </div>
    <MoteSwitch checked={checked} onChange={onChange} ariaLabel={title} />
  </div>
);

export const AutoGuardNumberField: React.FC<{
  readonly label: string;
  readonly value: number;
  readonly min: number;
  readonly max: number;
  readonly onChange: (v: number) => void;
}> = ({ label, value, min, max, onChange }) => (
  <label className="flex flex-col gap-1 text-xs">
    <span className="font-medium" style={{ color: "var(--mote-text-secondary)" }}>
      {label}
    </span>
    <MoteInput
      type="number"
      min={min}
      max={max}
      value={String(value)}
      onChange={(e) => {
        const parsed = Number(e.target.value);
        if (Number.isFinite(parsed)) {
          onChange(Math.max(min, Math.min(max, parsed)));
        }
      }}
    />
  </label>
);

export const AutoGuardScopeSelector: React.FC<{
  readonly scopeMode: "all" | "group" | "selected";
  readonly groupId: string;
  readonly groups: readonly AccountGroup[];
  readonly onChange: (mode: "all" | "group", groupId: string) => void;
}> = ({ scopeMode, groupId, groups, onChange }) => (
  <div className="flex flex-col gap-1.5 text-xs">
    <span className="inline-flex items-center gap-1 font-medium" style={{ color: "var(--mote-text-secondary)" }}>
      <ShieldAlert size={12} />
      自动切换候选范围
    </span>
    <div className="flex items-center gap-1.5">
      <select
        value={scopeMode === "group" ? "group" : "all"}
        onChange={(e) => onChange(e.target.value === "group" ? "group" : "all", groupId)}
        className="h-8 flex-1 rounded-[8px] px-2 text-xs outline-none"
        style={{
          backgroundColor: "var(--mote-surface)",
          color: "var(--mote-text-primary)",
          border: "1px solid var(--mote-border)",
        }}
      >
        <option value="all">全部可用健康账号</option>
        <option value="group" disabled={groups.length === 0}>
          仅限指定分组
        </option>
      </select>
      {scopeMode === "group" && groups.length > 0 && (
        <select
          value={groupId}
          onChange={(e) => onChange("group", e.target.value)}
          className="h-8 flex-1 rounded-[8px] px-2 text-xs outline-none"
          style={{
            backgroundColor: "var(--mote-surface)",
            color: "var(--mote-text-primary)",
            border: "1px solid var(--mote-border)",
          }}
        >
          <option value="">选择分组...</option>
          {groups.map((g) => (
            <option key={g.id} value={g.id}>
              {g.name}
            </option>
          ))}
        </select>
      )}
    </div>
  </div>
);
