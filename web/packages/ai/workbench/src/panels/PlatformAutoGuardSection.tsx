import React from "react";
import { CalendarCheck2, ListOrdered, ShieldAlert, Sliders } from "lucide-react";
import { MoteButton, MoteInput, MoteSwitch } from "@mote/core-design-system";
import {
  getAIPlatformPlugin,
  maskIdentity,
  type AccountGroup,
  type AutoSwitchGuardTunables,
  type AutoSwitchSelectionStrategy,
  type PercentAutoSwitchConfig,
  type PublicAccountEnvelope,
} from "@mote/ai-sdk";

export const DefaultPercentAutoSwitchConfig: PercentAutoSwitchConfig = {
  alertEnabled: false,
  autoSwitchEnabled: false,
  threshold: 15,
  scopeMode: "all",
  candidateGroupId: "",
  candidateAccountIds: [],
  selectionStrategy: "fefo",
  cooldownSeconds: 30,
  urgentBypassCooldown: true,
  minCandidateRemaining: 0,
  failQuarantineMinutes: 5,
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
  readonly accounts?: readonly PublicAccountEnvelope[];
  readonly privacyMode?: boolean;
  readonly onPatchImmediate: (patch: Partial<PercentAutoSwitchConfig>) => void;
  readonly onPatchDebounced: (patch: Partial<PercentAutoSwitchConfig>) => void;
  readonly onOpenSettings: () => void;
}

export const PlatformAutoGuardSection: React.FC<PlatformAutoGuardSectionProps> = ({
  platform,
  config,
  autoCheckin,
  scopedGroups,
  accounts = [],
  privacyMode = false,
  onPatchImmediate,
  onPatchDebounced,
  onOpenSettings,
}) => {
  const plugin = getAIPlatformPlugin(platform);
  const label = plugin?.displayName ?? platform;
  const switchDesc =
    plugin?.autoGuardSwitchDesc ??
    "自动跳过异常/需重登账号，按选号策略挑选最优健康备用号并支持多候选顺位接管";
  const checkinLabel = plugin?.checkinTabLabel ?? label;

  return (
    <div className="grid gap-3 lg:grid-cols-2">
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
        <AutoGuardStrategySelector
          value={config.selectionStrategy ?? "fefo"}
          onChange={(selectionStrategy) => onPatchImmediate({ selectionStrategy })}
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
          selectedAccountIds={config.candidateAccountIds ?? []}
          groups={scopedGroups}
          accounts={accounts}
          privacyMode={privacyMode}
          onChange={(scopeMode, candidateGroupId, candidateAccountIds) =>
            onPatchImmediate({
              scopeMode,
              candidateGroupId,
              ...(candidateAccountIds ? { candidateAccountIds } : {}),
            })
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
  readonly selectedAccountIds?: readonly string[];
  readonly groups: readonly AccountGroup[];
  readonly accounts?: readonly PublicAccountEnvelope[];
  readonly privacyMode?: boolean;
  readonly onChange: (
    mode: "all" | "group" | "selected",
    groupId: string,
    selectedIds?: readonly string[],
  ) => void;
}> = ({
  scopeMode,
  groupId,
  selectedAccountIds = [],
  groups,
  accounts = [],
  privacyMode = false,
  onChange,
}) => {
  const candidateAccounts = accounts.filter((a) => a.projection.canSwitch);
  return (
    <div className="flex flex-col gap-1.5 text-xs">
      <span className="inline-flex items-center gap-1 font-medium" style={{ color: "var(--mote-text-secondary)" }}>
        <ShieldAlert size={12} />
        自动切换候选范围
      </span>
      <div className="flex items-center gap-1.5">
        <select
          data-testid="guard-scope-select"
          aria-label="自动切换候选范围"
          value={scopeMode}
          onChange={(e) => {
            const v = e.target.value;
            if (v === "group" || v === "selected" || v === "all") {
              onChange(v, groupId, selectedAccountIds);
            }
          }}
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
          <option value="selected" disabled={candidateAccounts.length === 0}>
            仅限指定账号池
          </option>
        </select>
        {scopeMode === "group" && groups.length > 0 && (
          <select
            value={groupId}
            onChange={(e) => onChange("group", e.target.value, selectedAccountIds)}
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

      {scopeMode === "selected" && candidateAccounts.length > 0 && (
        <div
          className="flex max-h-[116px] flex-wrap gap-1.5 overflow-y-auto rounded-[8px] p-2"
          style={{
            backgroundColor: "var(--mote-surface)",
            border: "1px solid var(--mote-border)",
          }}
        >
          {candidateAccounts.map((acc) => {
            const checked = selectedAccountIds.includes(acc.id);
            return (
              <button
                key={acc.id}
                type="button"
                aria-pressed={checked}
                onClick={() => {
                  const next = checked
                    ? selectedAccountIds.filter((id) => id !== acc.id)
                    : [...selectedAccountIds, acc.id];
                  onChange("selected", groupId, next);
                }}
                className="inline-flex h-6 max-w-full items-center gap-1 rounded-full px-2 text-[11px] font-medium cursor-pointer transition-colors"
                style={{
                  backgroundColor: checked ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                  color: checked ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                  border: checked ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
                }}
              >
                <span className="max-w-[140px] truncate">
                  {maskIdentity(acc.projection.title || acc.identity, privacyMode)}
                </span>
              </button>
            );
          })}
        </div>
      )}
    </div>
  );
};

const STRATEGY_OPTIONS: readonly {
  readonly id: AutoSwitchSelectionStrategy;
  readonly label: string;
  readonly badge?: string;
  readonly desc: string;
}[] = [
  {
    id: "fefo",
    label: "防浪费优先",
    badge: "推荐",
    desc: "先烧即将重置短窗口与临期订阅",
  },
  {
    id: "max_quota",
    label: "满血续航",
    desc: "始终切向剩余配额最高账号",
  },
  {
    id: "priority",
    label: "列表顺序",
    desc: "严格按账号页拖拽顺序轮转",
  },
];

export const AutoGuardStrategySelector: React.FC<{
  readonly value?: AutoSwitchSelectionStrategy;
  readonly onChange: (strategy: AutoSwitchSelectionStrategy) => void;
}> = ({ value = "fefo", onChange }) => {
  const normalized: AutoSwitchSelectionStrategy =
    value === "max_quota" || value === "priority" ? value : "fefo";
  return (
    <div className="flex flex-col gap-1.5 text-xs" data-testid="guard-strategy-select" role="radiogroup" aria-label="候补选号策略">
      <span
        className="inline-flex items-center gap-1 font-medium"
        style={{ color: "var(--mote-text-secondary)" }}
      >
        <ListOrdered size={12} />
        候补选号策略
      </span>
      <div className="grid gap-1.5 grid-cols-[repeat(auto-fit,minmax(112px,1fr))]">
        {STRATEGY_OPTIONS.map((opt) => {
          const active = normalized === opt.id;
          return (
            <button
              key={opt.id}
              type="button"
              role="radio"
              aria-checked={active}
              data-testid={`guard-strategy-${opt.id}`}
              onClick={() => onChange(opt.id)}
              className="mote-focus-ring flex flex-col items-start gap-0.5 rounded-[9px] px-2.5 py-2 text-left cursor-pointer transition-colors"
              style={{
                backgroundColor: active ? "var(--mote-accent-soft)" : "var(--mote-surface)",
                border: active ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
              }}
            >
              <div className="flex w-full items-center justify-between gap-1.5">
                <span
                  className="whitespace-nowrap text-[11px] font-semibold"
                  style={{ color: active ? "var(--mote-accent)" : "var(--mote-text-primary)" }}
                >
                  {opt.label}
                </span>
                {opt.badge && (
                  <span
                    className="shrink-0 whitespace-nowrap rounded px-1 text-[9px] font-semibold"
                    style={{
                      backgroundColor: active ? "var(--mote-accent)" : "var(--mote-surface-subtle)",
                      color: active ? "#FFFFFF" : "var(--mote-text-tertiary)",
                    }}
                  >
                    {opt.badge}
                  </span>
                )}
              </div>
              <span className="text-[10px] leading-tight" style={{ color: "var(--mote-text-tertiary)" }}>
                {opt.desc}
              </span>
            </button>
          );
        })}
      </div>
    </div>
  );
};

interface PillOption<T extends number> {
  readonly value: T;
  readonly label: string;
}

const COOLDOWN_PRESETS: readonly PillOption<number>[] = [
  { value: 15, label: "15s 极速" },
  { value: 30, label: "30s 推荐" },
  { value: 60, label: "60s 稳健" },
  { value: 180, label: "180s 保守" },
];

const MIN_CANDIDATE_PRESETS: readonly PillOption<number>[] = [
  { value: 0, label: "> 触发阈值" },
  { value: 30, label: "≥ 30%" },
  { value: 50, label: "≥ 50%" },
  { value: 70, label: "≥ 70%" },
];

const QUARANTINE_PRESETS: readonly PillOption<number>[] = [
  { value: 2, label: "2 分钟" },
  { value: 5, label: "5 分钟" },
  { value: 15, label: "15 分钟" },
  { value: 30, label: "30 分钟" },
];

const CompactPillGroup: React.FC<{
  readonly title: string;
  readonly desc: string;
  readonly value: number;
  readonly options: readonly PillOption<number>[];
  readonly testIdPrefix: string;
  readonly onChange: (val: number) => void;
}> = ({ title, desc, value, options, testIdPrefix, onChange }) => (
  <div className="flex flex-col gap-1.5">
    <div>
      <div className="text-xs font-medium" style={{ color: "var(--mote-text-primary)" }}>
        {title}
      </div>
      <div className="text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
        {desc}
      </div>
    </div>
    <div className="flex flex-wrap gap-1.5">
      {options.map((opt) => {
        const active = value === opt.value;
        return (
          <button
            key={opt.value}
            type="button"
            data-testid={`${testIdPrefix}-${opt.value}`}
            aria-pressed={active}
            onClick={() => onChange(opt.value)}
            className="mote-focus-ring inline-flex h-7 items-center rounded-[7px] px-2.5 text-[11px] font-medium cursor-pointer transition-colors"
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
  </div>
);

export const AutoGuardAdvancedSection: React.FC<{
  readonly tunables: AutoSwitchGuardTunables;
  readonly onPatch: (patch: Partial<AutoSwitchGuardTunables>) => void;
}> = ({ tunables, onPatch }) => {
  const cooldown = tunables.cooldownSeconds && tunables.cooldownSeconds > 0 ? tunables.cooldownSeconds : 30;
  const minCand = tunables.minCandidateRemaining && tunables.minCandidateRemaining > 0 ? tunables.minCandidateRemaining : 0;
  const quarantine = tunables.failQuarantineMinutes && tunables.failQuarantineMinutes > 0 ? tunables.failQuarantineMinutes : 5;
  const urgentBypass = tunables.urgentBypassCooldown !== false;

  return (
    <div
      data-testid="guard-advanced-section"
      className="flex flex-col gap-3 rounded-[11px] p-3"
      style={{
        backgroundColor: "var(--mote-surface-subtle)",
        border: "1px solid var(--mote-border)",
      }}
    >
      <div className="flex items-center gap-1.5 text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
        <Sliders size={13} style={{ color: "var(--mote-accent)" }} />
        <span>高级调度引擎护栏</span>
      </div>

      <div className="grid gap-3 lg:grid-cols-2">
        <CompactPillGroup
          title="切号成功后防抖冷却"
          desc="仅在真正切号成功后生效；候选失败时立刻顺位降级不触发冷却"
          value={cooldown}
          options={COOLDOWN_PRESETS}
          testIdPrefix="guard-cooldown"
          onChange={(cooldownSeconds) => onPatch({ cooldownSeconds })}
        />
        <CompactPillGroup
          title="候补最低起跳余量"
          desc="拒绝切入残血备用号，保证每次切换后都拥有充足续航"
          value={minCand}
          options={MIN_CANDIDATE_PRESETS}
          testIdPrefix="guard-min-cand"
          onChange={(minCandidateRemaining) => onPatch({ minCandidateRemaining })}
        />
        <CompactPillGroup
          title="失败候选临时隔离时长"
          desc="某候补写盘或令牌失效时临时移出顺位，避免反复碰撞同一坏号"
          value={quarantine}
          options={QUARANTINE_PRESETS}
          testIdPrefix="guard-quarantine"
          onChange={(failQuarantineMinutes) => onPatch({ failQuarantineMinutes })}
        />
        <div className="flex items-center">
          <AutoGuardToggleRow
            title="配额归零紧急旁路防抖冷却"
            desc="当前账号彻底耗尽 (0%) 时立即无视冷却完成接棒，拒绝干等"
            checked={urgentBypass}
            onChange={(urgentBypassCooldown) => onPatch({ urgentBypassCooldown })}
          />
        </div>
      </div>
    </div>
  );
};
