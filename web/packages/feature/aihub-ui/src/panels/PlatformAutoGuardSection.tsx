import React from "react";
import { CalendarCheck2, ShieldAlert } from "lucide-react";
import {
  DefaultPercentAutoSwitchConfig,
  type AIHubSettings,
  type AIPlatformId,
  type AccountGroup,
  type AutoGuardSettings,
  type PercentAutoSwitchConfig,
} from "../types";
import { MoteButton, MoteInput, MoteSwitch } from "@mote/core-design-system";
import { PlatformMetaMap } from "../platformMeta";

export interface PlatformAutoGuardSectionProps {
  readonly platform: AIPlatformId;
  readonly guard: AutoGuardSettings;
  readonly settings: AIHubSettings;
  readonly scopedGroups: readonly AccountGroup[];
  readonly onUpdateImmediate: (updater: (prev: AutoGuardSettings) => AutoGuardSettings) => void;
  readonly onUpdateDebounced: (updater: (prev: AutoGuardSettings) => AutoGuardSettings) => void;
  readonly onOpenSettings: () => void;
}

type PercentGuardPlatform = "trae" | "qoder" | "kiro" | "cursor";

function isPercentGuardPlatform(p: AIPlatformId): p is PercentGuardPlatform {
  return p === "trae" || p === "qoder" || p === "kiro" || p === "cursor";
}

export const PlatformAutoGuardSection: React.FC<PlatformAutoGuardSectionProps> = ({
  platform,
  guard,
  settings,
  scopedGroups,
  onUpdateImmediate,
  onUpdateDebounced,
  onOpenSettings,
}) => {
  if (platform === "codex") {
    return (
      <div className="grid gap-3 md:grid-cols-2">
        <SettingCard>
          <ToggleRow
            title="开启低额桌面预警通知"
            desc="默认关闭；开启后 5h 或 7d 窗口跌破阈值时弹出 Windows 系统通知"
            checked={guard.codex.alertEnabled}
            onChange={(v) => onUpdateImmediate((g) => ({ ...g, codex: { ...g.codex, alertEnabled: v } }))}
          />
          <ToggleRow
            title="低额时自动切换最优备用号"
            desc="默认关闭；开启后自动从候选池挑选余量最高且健康的 Codex 账号接管"
            checked={guard.codex.autoSwitchEnabled}
            onChange={(v) => onUpdateImmediate((g) => ({ ...g, codex: { ...g.codex, autoSwitchEnabled: v } }))}
          />
          <ToggleRow
            title="自动切号时安全重启 Codex"
            desc="先结束进程树再经 MSIX/EXE 重新拉起，防止旧会话异常"
            checked={guard.codex.restartOnAutoSwitch}
            onChange={(v) => onUpdateImmediate((g) => ({ ...g, codex: { ...g.codex, restartOnAutoSwitch: v } }))}
          />
        </SettingCard>

        <SettingCard>
          <NumberField
            label="5h 主窗口触发阈值 (%)"
            value={guard.codex.primaryThreshold}
            min={1}
            max={90}
            onChange={(v) => onUpdateDebounced((g) => ({ ...g, codex: { ...g.codex, primaryThreshold: v } }))}
          />
          <NumberField
            label="7d 周窗口触发阈值 (%)"
            value={guard.codex.secondaryThreshold}
            min={1}
            max={90}
            onChange={(v) => onUpdateDebounced((g) => ({ ...g, codex: { ...g.codex, secondaryThreshold: v } }))}
          />
          <ScopeSelector
            scopeMode={guard.codex.scopeMode}
            groupId={guard.codex.candidateGroupId ?? ""}
            groups={scopedGroups}
            onChange={(scopeMode, candidateGroupId) =>
              onUpdateImmediate((g) => ({ ...g, codex: { ...g.codex, scopeMode, candidateGroupId } }))
            }
          />
        </SettingCard>
      </div>
    );
  }

  if (platform === "antigravity") {
    return (
      <div className="grid gap-3 md:grid-cols-2">
        <SettingCard>
          <ToggleRow
            title="开启低额桌面预警通知"
            desc="默认关闭；开启后监测 Claude / Gemini 模型族与 5h / Weekly 窗口"
            checked={guard.antigravity.alertEnabled}
            onChange={(v) => onUpdateImmediate((g) => ({ ...g, antigravity: { ...g.antigravity, alertEnabled: v } }))}
          />
          <ToggleRow
            title="低额时自动切换最优备用号"
            desc="默认关闭；开启后自动写入 Desktop / IDE / CLI 三端并记录切前快照"
            checked={guard.antigravity.autoSwitchEnabled}
            onChange={(v) => onUpdateImmediate((g) => ({ ...g, antigravity: { ...g.antigravity, autoSwitchEnabled: v } }))}
          />
          <ToggleRow
            title="监测 Claude 模型族"
            desc="默认关闭；低于下方阈值时触发预警或自动切换"
            checked={guard.antigravity.claudeEnabled}
            onChange={(v) => onUpdateImmediate((g) => ({ ...g, antigravity: { ...g.antigravity, claudeEnabled: v } }))}
          />
          <ToggleRow
            title="监测 Gemini 模型族"
            desc="默认关闭；低于下方阈值时触发预警或自动切换"
            checked={guard.antigravity.geminiEnabled}
            onChange={(v) => onUpdateImmediate((g) => ({ ...g, antigravity: { ...g.antigravity, geminiEnabled: v } }))}
          />
          <ToggleRow
            title="自动切号时重启 Antigravity"
            desc="关闭旧客户端进程并重新拉起以立即生效"
            checked={guard.antigravity.restartOnAutoSwitch}
            onChange={(v) => onUpdateImmediate((g) => ({ ...g, antigravity: { ...g.antigravity, restartOnAutoSwitch: v } }))}
          />
        </SettingCard>

        <SettingCard>
          <div className="grid grid-cols-2 gap-2.5">
            <NumberField
              label="Claude 阈值 (%)"
              value={guard.antigravity.claudeThreshold}
              min={1}
              max={90}
              onChange={(v) => onUpdateDebounced((g) => ({ ...g, antigravity: { ...g.antigravity, claudeThreshold: v } }))}
            />
            <NumberField
              label="Gemini 阈值 (%)"
              value={guard.antigravity.geminiThreshold}
              min={1}
              max={90}
              onChange={(v) => onUpdateDebounced((g) => ({ ...g, antigravity: { ...g.antigravity, geminiThreshold: v } }))}
            />
            <NumberField
              label="5h 窗口阈值 (%)"
              value={guard.antigravity.fiveHourThreshold}
              min={1}
              max={90}
              onChange={(v) => onUpdateDebounced((g) => ({ ...g, antigravity: { ...g.antigravity, fiveHourThreshold: v } }))}
            />
            <NumberField
              label="Weekly 阈值 (%)"
              value={guard.antigravity.weeklyThreshold}
              min={1}
              max={90}
              onChange={(v) => onUpdateDebounced((g) => ({ ...g, antigravity: { ...g.antigravity, weeklyThreshold: v } }))}
            />
          </div>
          <ScopeSelector
            scopeMode={guard.antigravity.scopeMode}
            groupId={guard.antigravity.candidateGroupId ?? ""}
            groups={scopedGroups}
            onChange={(scopeMode, candidateGroupId) =>
              onUpdateImmediate((g) => ({ ...g, antigravity: { ...g.antigravity, scopeMode, candidateGroupId } }))
            }
          />
        </SettingCard>
      </div>
    );
  }

  if (platform === "workbuddy") {
    return (
      <div className="grid gap-3 md:grid-cols-2">
        <SettingCard>
          <ToggleRow
            title="开启 WorkBuddy 低积分与临期提醒"
            desc="默认关闭；开启后当剩余积分低于阈值或 24 小时内有积分过期时推送通知"
            checked={guard.workbuddy.alertEnabled}
            onChange={(v) => onUpdateImmediate((g) => ({ ...g, workbuddy: { ...g.workbuddy, alertEnabled: v } }))}
          />
          <ToggleRow
            title="24 小时临期积分预警"
            desc="及时提醒优先消耗即将过期的奖励包积分"
            checked={guard.workbuddy.expiring24hAlert}
            onChange={(v) => onUpdateImmediate((g) => ({ ...g, workbuddy: { ...g.workbuddy, expiring24hAlert: v } }))}
          />
        </SettingCard>

        <SettingCard>
          <NumberField
            label="低积分预警阈值（积分）"
            value={guard.workbuddy.minCreditsThreshold}
            min={0}
            max={10000}
            onChange={(v) => onUpdateDebounced((g) => ({ ...g, workbuddy: { ...g.workbuddy, minCreditsThreshold: v } }))}
          />
          <div className="flex items-center justify-between gap-2 pt-2 text-xs" style={{ borderTop: "1px solid var(--mote-border)" }}>
            <span className="inline-flex items-center gap-1.5" style={{ color: "var(--mote-text-secondary)" }}>
              <CalendarCheck2 size={13} />
              错峰自动签到：{settings.workbuddyAutoCheckin.enabled ? `${settings.workbuddyAutoCheckin.startTime} - ${settings.workbuddyAutoCheckin.endTime}` : "未开启"}
            </span>
            <MoteButton size="sm" variant="secondary" onClick={onOpenSettings}>
              配置签到窗口
            </MoteButton>
          </div>
        </SettingCard>
      </div>
    );
  }

  if (!isPercentGuardPlatform(platform)) return null;
  const meta = PlatformMetaMap[platform];
  const cfg: PercentAutoSwitchConfig = guard[platform] ?? DefaultPercentAutoSwitchConfig;
  const patchPlatform = (next: Partial<PercentAutoSwitchConfig>, immediate: boolean) => {
    const fn = immediate ? onUpdateImmediate : onUpdateDebounced;
    fn((g) => ({ ...g, [platform]: { ...(g[platform] ?? DefaultPercentAutoSwitchConfig), ...next } }));
  };

  const checkinCfg =
    platform === "trae"
      ? settings.traeAutoCheckin
      : platform === "qoder"
        ? settings.qoderAutoCheckin
        : undefined;

  return (
    <div className="grid gap-3 md:grid-cols-2">
      <SettingCard>
        <ToggleRow
          title={`开启 ${meta.label} 低额桌面预警通知`}
          desc="默认关闭；当前生效账号剩余配额百分比低于阈值时弹出系统通知"
          checked={cfg.alertEnabled}
          onChange={(v) => patchPlatform({ alertEnabled: v }, true)}
        />
        <ToggleRow
          title={`低额时自动切换最优 ${meta.label} 备用号`}
          desc={
            platform === "qoder"
              ? "自动遵守国内/国际严格渠道隔离，仅从同渠道健康账号池择优接管"
              : platform === "trae"
                ? "自动按同变体优先从健康账号池择优切换"
                : "自动跳过封禁/需重登账号，挑选剩余配额最高账号接管"
          }
          checked={cfg.autoSwitchEnabled}
          onChange={(v) => patchPlatform({ autoSwitchEnabled: v }, true)}
        />
        <ToggleRow
          title={`自动切号时安全重启 ${meta.label}`}
          desc="切号写入本机凭据后关闭并重新拉起客户端"
          checked={cfg.restartOnAutoSwitch}
          onChange={(v) => patchPlatform({ restartOnAutoSwitch: v }, true)}
        />
      </SettingCard>

      <SettingCard>
        <NumberField
          label="剩余配额触发阈值 (%)"
          value={cfg.threshold}
          min={1}
          max={90}
          onChange={(v) => patchPlatform({ threshold: v }, false)}
        />
        <ScopeSelector
          scopeMode={cfg.scopeMode}
          groupId={cfg.candidateGroupId ?? ""}
          groups={scopedGroups}
          onChange={(scopeMode, candidateGroupId) => patchPlatform({ scopeMode, candidateGroupId }, true)}
        />
        {checkinCfg && (
          <div className="flex items-center justify-between gap-2 pt-2 text-xs" style={{ borderTop: "1px solid var(--mote-border)" }}>
            <span className="inline-flex items-center gap-1.5" style={{ color: "var(--mote-text-secondary)" }}>
              <CalendarCheck2 size={13} />
              {platform === "trae" ? "Trae CN" : "Qoder CN"} 错峰签到：
              {checkinCfg.enabled ? `${checkinCfg.startTime} - ${checkinCfg.endTime}` : "未开启"}
            </span>
            <MoteButton size="sm" variant="secondary" onClick={onOpenSettings}>
              配置签到窗口
            </MoteButton>
          </div>
        )}
      </SettingCard>
    </div>
  );
};

const SettingCard: React.FC<{ readonly children: React.ReactNode }> = ({ children }) => (
  <div
    className="flex flex-col gap-2.5 rounded-[11px] p-3"
    style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
  >
    {children}
  </div>
);

const ToggleRow: React.FC<{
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

const NumberField: React.FC<{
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

const ScopeSelector: React.FC<{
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
