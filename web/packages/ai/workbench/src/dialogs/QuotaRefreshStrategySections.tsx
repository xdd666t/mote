import React from "react";
import { Calculator, Cloud, Info, Layers, ShieldCheck, X } from "lucide-react";
import { MoteInput, MoteSegmentedTabs, MoteSwitch } from "@mote/core-design-system";
import {
  getAIPlatformPlugin,
  type PlatformDescriptor,
  type QuotaRefreshStrategySettings,
} from "@mote/ai-sdk";
import { isPlatformLiveEnabled, PillRow, ToggleRow } from "../panels/QuotaRefreshLocalSection";
import {
  ModeMeta,
  type QuotaRefreshMode,
  type QuotaRefreshStrategyTab,
} from "./quotaRefreshStrategyMeta";

export const QuotaRefreshStrategyHeader: React.FC<{
  readonly tab: QuotaRefreshStrategyTab;
  readonly selectedMode: QuotaRefreshMode;
  readonly activeHint: string;
  readonly onChangeTab: (next: QuotaRefreshStrategyTab) => void;
  readonly onSelectMode: (next: QuotaRefreshMode) => void;
  readonly onClose: () => void;
}> = ({ tab, selectedMode, activeHint, onChangeTab, onSelectMode, onClose }) => (
  <div
    data-testid="qrs-dialog-header"
    className="flex flex-wrap items-center justify-between gap-3 px-5 py-3"
    style={{ borderBottom: "1px solid var(--mote-border)" }}
  >
    <MoteSegmentedTabs
      variant="subtle"
      value={tab}
      onChange={onChangeTab}
      items={[
        { id: "global", label: "全局调度", icon: <Cloud size={13} /> },
        { id: "platforms", label: "分平台配置", icon: <Layers size={13} /> },
        { id: "local", label: "本地计算与日志", icon: <Calculator size={13} /> },
      ]}
    />
    <div className="ml-auto flex shrink-0 items-center gap-1.5">
      <div
        role="radiogroup"
        aria-label="刷新与推算综合策略模式"
        title={activeHint}
        className="inline-flex items-center gap-0.5 rounded-full p-0.5"
        style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
      >
        {ModeMeta.map((m) => (
          <button
            key={m.id}
            type="button"
            role="radio"
            title={m.hint}
            aria-checked={selectedMode === m.id}
            data-testid={`qrs-mode-${m.id}`}
            onClick={() => onSelectMode(m.id)}
            className="mote-focus-ring h-6 rounded-full px-2 text-[11px] font-medium cursor-pointer transition-colors"
            style={{
              backgroundColor: selectedMode === m.id ? "var(--mote-accent-soft)" : "transparent",
              color: selectedMode === m.id ? "var(--mote-accent)" : "var(--mote-text-secondary)",
            }}
          >
            {m.shortLabel}
          </button>
        ))}
      </div>
      <button
        type="button"
        aria-label="关闭弹窗"
        onClick={onClose}
        className="mote-focus-ring inline-flex h-8 w-8 shrink-0 cursor-pointer items-center justify-center rounded-[8px] transition-colors hover:bg-[var(--mote-surface-subtle)]"
        style={{ color: "var(--mote-text-secondary)" }}
      >
        <X size={16} />
      </button>
    </div>
  </div>
);

export function isPlatformAutoEnabled(
  strategy: QuotaRefreshStrategySettings,
  target: string | PlatformDescriptor,
): boolean {
  if (strategy.mode === "manual_only") return false;
  if (typeof target === "string") {
    const v = strategy.platformAutoRefresh?.[target];
    return v === undefined ? true : v;
  }
  if (
    target.defaultAutoRefreshDisabled &&
    (strategy.mode === "hybrid" || strategy.mode === "local_first")
  ) {
    return false;
  }
  const v = strategy.platformAutoRefresh?.[target.id];
  return v === undefined ? !target.defaultAutoRefreshDisabled : v;
}

function buildTagsForPlatform(desc: PlatformDescriptor): readonly string[] {
  const plugin = getAIPlatformPlugin(desc.id);
  if (plugin?.refreshProfileTags && plugin.refreshProfileTags.length > 0) {
    return plugin.refreshProfileTags;
  }
  const tags: string[] = [];
  if (desc.supportsLive) tags.push("本地推算");
  if (desc.supportsUsage) tags.push("用量统计");
  if (desc.supportsCheckin) tags.push("支持签到");
  if (tags.length === 0) tags.push("全局定时");
  return tags;
}

export const GlobalRemoteSection: React.FC<{
  readonly catalog: readonly PlatformDescriptor[];
  readonly strategy: QuotaRefreshStrategySettings;
  readonly disabled?: boolean;
  readonly onPatchStrategy: (patch: Partial<QuotaRefreshStrategySettings>) => void;
  readonly onTogglePlatformAuto: (platform: string, enabled: boolean) => void;
  readonly onInspectPlatform: (platform: string) => void;
}> = ({
  catalog,
  strategy,
  disabled = false,
  onPatchStrategy,
  onTogglePlatformAuto,
  onInspectPlatform,
}) => (
  <div className="flex flex-col gap-3" data-testid="qrs-tab-global">
    <div
      className="flex flex-col gap-3 rounded-[12px] p-3.5"
      style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
    >
      <ToggleRow
        title="切回前台自动刷新当前活跃号（全平台）"
        desc="窗口从后台切回前台可见时安全拉取一次已启用平台的当前激活号（走 60s 冷却 + 单飞去重）"
        checked={strategy.foregroundRefreshEnabled}
        disabled={disabled}
        onChange={(v) => onPatchStrategy({ foregroundRefreshEnabled: v })}
        ariaLabel="切回前台自动刷新当前活跃号"
      />
      <PillRow
        title="当前活跃账号定时刷新（全平台）"
        desc="定时刷新各已启用平台当前生效的 1 个账号；默认关闭以降低风控，如需定时可设 ≥15m"
        ariaLabel="活跃账号高频刷新间隔"
        options={[
          { val: 0, label: "关闭" },
          { val: 15, label: "15m" },
          { val: 30, label: "30m" },
          { val: 60, label: "60m" },
        ]}
        value={strategy.activeRefreshMinutes}
        disabled={disabled}
        testIdPrefix="qrs-active-interval"
        onChange={(v) => onPatchStrategy({ activeRefreshMinutes: v })}
      />
      <PillRow
        title="全量账号池后台串行巡检（全平台）"
        desc="严格单线程串行 + 随机抖动，自动跳过禁用与风控账号；默认关闭以降低风控，如需定时可设 ≥30m"
        ariaLabel="后台定时自动刷新间隔"
        options={[
          { val: 0, label: "关闭" },
          { val: 30, label: "30m" },
          { val: 60, label: "60m" },
          { val: 120, label: "120m" },
        ]}
        value={strategy.autoRefreshMinutes}
        disabled={disabled}
        testIdPrefix="qrs-auto-interval"
        onChange={(v) => onPatchStrategy({ autoRefreshMinutes: v })}
      />
      <ToggleRow
        borderTop
        title="窗口重置到期自动远端核验"
        desc="当支持本地推算的平台已消耗窗口跨过 ResetAt 满 20s 后，自动向远端核验一次"
        checked={strategy.resetDueAutoVerify}
        disabled={disabled}
        onChange={(v) => onPatchStrategy({ resetDueAutoVerify: v })}
        ariaLabel="窗口重置到期自动远端核验"
      />
      <div className="flex flex-col gap-2 pt-2" style={{ borderTop: "1px solid var(--mote-border)" }}>
        <ToggleRow
          title="后台远端刷新静默时段（免打扰）"
          desc="静默期间暂停全平台一切后台自动远端请求（支持跨午夜如 23:30~07:00）；本地推算与手动刷新不受影响"
          checked={strategy.quietHoursEnabled}
          disabled={disabled}
          onChange={(v) => onPatchStrategy({ quietHoursEnabled: v })}
          ariaLabel="启用后台远端刷新静默时段"
        />
        {strategy.quietHoursEnabled && (
          <div className="flex flex-wrap items-center gap-2 pl-0.5 text-xs">
            <span style={{ color: "var(--mote-text-secondary)" }}>静默时间：</span>
            <div className="w-[104px]">
              <MoteInput
                type="time"
                disabled={disabled}
                data-testid="qrs-quiet-start"
                value={strategy.quietHoursStart}
                onChange={(e) => onPatchStrategy({ quietHoursStart: e.target.value })}
              />
            </div>
            <span style={{ color: "var(--mote-text-tertiary)" }}>至</span>
            <div className="w-[104px]">
              <MoteInput
                type="time"
                disabled={disabled}
                data-testid="qrs-quiet-end"
                value={strategy.quietHoursEnd}
                onChange={(e) => onPatchStrategy({ quietHoursEnd: e.target.value })}
              />
            </div>
          </div>
        )}
      </div>
    </div>

    {/* 全平台参与自动刷新矩阵 */}
    <div
      data-testid="qrs-platform-matrix"
      className="flex flex-col gap-2.5 rounded-[12px] p-3.5"
      style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
    >
      <div>
        <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
          全平台后台自动刷新参与范围（{catalog.length} 平台统一管理）
        </div>
        <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
          关闭某平台仅暂停该平台的前台/定时/消费自动刷新，随时仍可手动刷新；点击「细项」进入平台差异化配置
        </div>
      </div>
      <div className="grid grid-cols-2 gap-2">
        {catalog.map((p) => {
          const enabled = isPlatformAutoEnabled(strategy, p);
          const tags = buildTagsForPlatform(p);
          return (
            <div
              key={p.id}
              data-testid={`qrs-matrix-${p.id}`}
              className="flex items-center justify-between gap-2 rounded-[9px] px-2.5 py-2"
              style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
            >
              <div className="min-w-0 flex-1">
                <div className="flex items-center gap-1.5">
                  <span className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                    {p.displayName}
                  </span>
                  <button
                    type="button"
                    data-testid={`qrs-matrix-detail-${p.id}`}
                    onClick={() => onInspectPlatform(p.id)}
                    className="text-[10px] font-medium cursor-pointer hover:underline"
                    style={{ color: "var(--mote-accent)" }}
                  >
                    细项
                  </button>
                </div>
                <div className="mt-0.5 flex flex-wrap gap-1">
                  {tags.map((tag) => (
                    <span
                      key={tag}
                      className="rounded px-1 py-[1px] text-[9px]"
                      style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-tertiary)" }}
                    >
                      {tag}
                    </span>
                  ))}
                </div>
              </div>
              <MoteSwitch
                checked={enabled}
                disabled={disabled}
                onChange={(v) => onTogglePlatformAuto(p.id, v)}
                ariaLabel={`启用 ${p.displayName} 自动刷新`}
              />
            </div>
          );
        })}
      </div>
    </div>
  </div>
);

export const PlatformSpecificSection: React.FC<{
  readonly catalog: readonly PlatformDescriptor[];
  readonly selectedPlatform: string;
  readonly onSelectPlatform: (p: string) => void;
  readonly strategy: QuotaRefreshStrategySettings;
  readonly platformSettings: Record<string, unknown>;
  readonly disabled?: boolean;
  readonly onTogglePlatformAuto: (platform: string, enabled: boolean) => void;
  readonly onTogglePlatformLive: (platform: string, enabled: boolean) => void;
  readonly onChangePlatformSettings: (platform: string, next: Record<string, unknown>) => void;
}> = ({
  catalog,
  selectedPlatform,
  onSelectPlatform,
  strategy,
  platformSettings,
  disabled = false,
  onTogglePlatformAuto,
  onTogglePlatformLive,
  onChangePlatformSettings,
}) => {
  const desc = catalog.find((p) => p.id === selectedPlatform) ?? catalog[0];
  if (!desc) return null;
  const plugin = getAIPlatformPlugin(desc.id);
  const autoEnabled = isPlatformAutoEnabled(strategy, desc);
  const liveEnabled = isPlatformLiveEnabled(strategy, desc.id);
  const transportDesc =
    plugin?.refreshTransportDesc ??
    `${desc.displayName} 遵循全局前台、定时与静默时段策略进行受控配额同步。`;
  const skipRuleDesc =
    plugin?.refreshSkipRuleDesc ??
    "后台自动跳过禁用与需重登账号；手动刷新随时不受分平台开关或静默时段限制。";

  return (
    <div className="flex flex-col gap-3" data-testid="qrs-tab-platforms">
      <div className="flex flex-wrap items-center gap-1.5">
        {catalog.map((p) => {
          const active = desc.id === p.id;
          const platOn = isPlatformAutoEnabled(strategy, p);
          return (
            <button
              key={p.id}
              type="button"
              data-testid={`qrs-plat-tab-${p.id}`}
              onClick={() => onSelectPlatform(p.id)}
              className="inline-flex h-7 items-center gap-1.5 rounded-full px-2.5 text-xs font-medium cursor-pointer transition-colors"
              style={{
                backgroundColor: active ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                border: active ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
              }}
            >
              <span
                className="h-1.5 w-1.5 rounded-full"
                style={{ backgroundColor: platOn ? "var(--mote-success)" : "var(--mote-text-tertiary)" }}
              />
              <span>{p.displayName}</span>
            </button>
          );
        })}
      </div>

      <div
        data-testid={`qrs-platform-panel-${desc.id}`}
        className="flex flex-col gap-3 rounded-[12px] p-3.5"
        style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
      >
        <ToggleRow
          title={`${desc.displayName} 参与前台与后台自动刷新`}
          desc="关闭后仅暂停该平台的自动刷新与定时巡检，手动点击刷新仍随时可用"
          checked={autoEnabled}
          disabled={disabled}
          onChange={(v) => onTogglePlatformAuto(desc.id, v)}
          ariaLabel={`${desc.displayName} 参与自动刷新`}
        />
        <div
          className="flex items-start gap-2 rounded-[9px] px-3 py-2 text-[11px] leading-relaxed"
          style={{
            backgroundColor: "var(--mote-surface)",
            border: "1px solid var(--mote-border)",
            color: "var(--mote-text-secondary)",
          }}
        >
          <Info size={13} className="mt-0.5 shrink-0" style={{ color: "var(--mote-accent)" }} />
          <div className="flex flex-col gap-1">
            <span>{transportDesc}</span>
            <span style={{ color: "var(--mote-text-tertiary)" }}>{skipRuleDesc}</span>
          </div>
        </div>

        {desc.supportsLive && (
          <ToggleRow
            borderTop
            title={`${desc.displayName} 本地消费实时推算余量`}
            desc="结合本地消费增量实时扣减窗口余量（无消费零远端请求）"
            checked={liveEnabled}
            disabled={disabled}
            onChange={(v) => onTogglePlatformLive(desc.id, v)}
            ariaLabel={`启用 ${desc.displayName} 本地实时推算`}
          />
        )}
      </div>

      {plugin?.renderRefreshStrategyExtra?.({
        platform: desc.id,
        settings: platformSettings,
        disabled,
        onChange: (next) => onChangePlatformSettings(desc.id, next as Record<string, unknown>),
      })}

      {desc.supportsLive && (
        <div
          className="flex items-start gap-2 rounded-[10px] px-3 py-2 text-[11px]"
          style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-tertiary)" }}
        >
          <ShieldCheck size={13} className="mt-0.5 shrink-0" style={{ color: "var(--mote-accent)" }} />
          <span>
            消费驱动触发均自动受分平台开关、静默时段、硬冷却、小时次数上限、防漂移退避倍率（1.5x→3x）与 429 风控熔断共同保护。
          </span>
        </div>
      )}
    </div>
  );
};
