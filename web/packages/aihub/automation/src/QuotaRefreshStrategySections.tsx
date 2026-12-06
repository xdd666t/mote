import React from "react";
import { Gauge, Info, ShieldCheck } from "lucide-react";
import { MoteInput, MoteSwitch } from "@mote/core-design-system";
import type {
  AIPlatformId,
  AntigravitySmartRefreshSettings,
  QuotaRefreshStrategySettings,
} from "@mote/aihub-core";
import { NumberFieldCard, PillRow, ToggleRow } from "./QuotaRefreshLocalSection";
import { SmartRefreshSettingsCard } from "./SmartRefreshSettingsCard";

export interface PlatformRefreshProfileMeta {
  readonly id: AIPlatformId;
  readonly label: string;
  readonly tags: readonly string[];
  readonly transportDesc: string;
  readonly skipRuleDesc: string;
}

export const AllPlatformRefreshProfiles: readonly PlatformRefreshProfileMeta[] = [
  {
    id: "antigravity",
    label: "Antigravity",
    tags: ["本地推算", "消费触发", "agy CLI"],
    transportDesc: "优先走官方 agy CLI 查额（后台永不回退裸 HTTP），结合本地会话数据库实时外推 5h / 周余量与消费达标主动校验。",
    skipRuleDesc: "自动跳过禁用、风控退避（429 / VALIDATION_REQUIRED）与待授权账号；静默时段仅暂停远端拉取，保留本地外推。",
  },
  {
    id: "codex",
    label: "Codex",
    tags: ["本地推算", "消费触发", "套餐过滤"],
    transportDesc: "通过官方用量接口拉取 5h / 7d 配额，解析本地 .codex/sessions 实时扣减余量，并支持消费跌幅达标自动核验。",
    skipRuleDesc: "自动跳过 API Key 模式、需重登与设备受限账号；可按套餐范围（PRO / PLUS / TEAM / FREE）过滤后台巡检。",
  },
  {
    id: "workbuddy",
    label: "WorkBuddy",
    tags: ["积分包直查", "全局定时"],
    transportDesc: "通过远端接口直查各积分包（套餐基础 / 赠额 / 加油包）剩余额度与 24h 临期状态，遵循全局前台、定时与静默策略。",
    skipRuleDesc: "后台自动跳过明确需重登的账号；每日错峰自动签到请在「联动、路径与签到设置」中配置。",
  },
  {
    id: "trae",
    label: "Trae",
    tags: ["云端账单", "CN/Global"],
    transportDesc: "按 CN / Global 区域直查周期额度并同步云端账单，遵循全局前台、定时与静默时段策略。",
    skipRuleDesc: "后台自动跳过需重登账号；单账号与批量刷新走单飞去重与串行抖动保护。",
  },
  {
    id: "qoder",
    label: "Qoder",
    tags: ["周期配额", "多渠道"],
    transportDesc: "按个人 / 企业渠道直查周期配额与重置日期，遵循全局前台、定时与静默时段策略。",
    skipRuleDesc: "后台自动跳过需重登账号；手动刷新不受分平台关闭开关或静默时段限制。",
  },
  {
    id: "kiro",
    label: "Kiro",
    tags: ["Credits 账本", "封禁跳过"],
    transportDesc: "远端直查 Prompt Credits 与 Bonus 余额并自动记录增量扣减账本，遵循全局前台、定时与静默时段策略。",
    skipRuleDesc: "后台与批量巡检自动跳过已封禁（Banned）与需重登账号，避免无意义重试。",
  },
  {
    id: "cursor",
    label: "Cursor",
    tags: ["云端用量", "月度账单"],
    transportDesc: "远端直查月度订阅额度并同步云端请求与账单汇总，遵循全局前台、定时与静默时段策略。",
    skipRuleDesc: "后台自动跳过需重登账号；所有定时拉取均受 429 风控退避与随机错峰抖动保护。",
  },
];

export function isPlatformAutoEnabled(strategy: QuotaRefreshStrategySettings, id: AIPlatformId): boolean {
  const v = strategy.platformAutoRefresh?.[id];
  return v === undefined ? true : v;
}

export const GlobalRemoteSection: React.FC<{
  readonly strategy: QuotaRefreshStrategySettings;
  readonly activeInterval: number;
  readonly autoInterval: number;
  readonly disabled?: boolean;
  readonly onPatchStrategy: (patch: Partial<QuotaRefreshStrategySettings>) => void;
  readonly onTogglePlatformAuto: (platform: AIPlatformId, enabled: boolean) => void;
  readonly onInspectPlatform: (platform: AIPlatformId) => void;
  readonly onChangeActiveInterval: (v: number) => void;
  readonly onChangeAutoInterval: (v: number) => void;
}> = ({
  strategy,
  activeInterval,
  autoInterval,
  disabled = false,
  onPatchStrategy,
  onTogglePlatformAuto,
  onInspectPlatform,
  onChangeActiveInterval,
  onChangeAutoInterval,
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
        value={activeInterval}
        disabled={disabled}
        testIdPrefix="qrs-active-interval"
        onChange={onChangeActiveInterval}
      />
      <PillRow
        title="全量账号池后台串行巡检（全平台）"
        desc="严格单线程串行 + 随机抖动，自动跳过禁用与风控账号，推荐 30m 或关闭"
        ariaLabel="后台定时自动刷新间隔"
        options={[
          { val: 0, label: "关闭" },
          { val: 30, label: "30m" },
          { val: 60, label: "60m" },
          { val: 120, label: "120m" },
        ]}
        value={autoInterval}
        disabled={disabled}
        testIdPrefix="qrs-auto-interval"
        onChange={onChangeAutoInterval}
      />
      <ToggleRow
        borderTop
        title="窗口重置到期自动远端核验"
        desc="当 Antigravity / Codex 已消耗的 5h / 7d 窗口跨过 ResetAt 满 20s 后，自动向远端核验一次"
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

    {/* 七平台参与自动刷新矩阵 */}
    <div
      data-testid="qrs-platform-matrix"
      className="flex flex-col gap-2.5 rounded-[12px] p-3.5"
      style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
    >
      <div>
        <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
          全平台后台自动刷新参与范围（7 平台统一管理）
        </div>
        <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
          关闭某平台仅暂停该平台的前台/定时/消费自动刷新，随时仍可手动刷新；点击「细项」进入平台差异化配置
        </div>
      </div>
      <div className="grid grid-cols-2 gap-2">
        {AllPlatformRefreshProfiles.map((p) => {
          const enabled = isPlatformAutoEnabled(strategy, p.id);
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
                    {p.label}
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
                  {p.tags.map((tag) => (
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
                ariaLabel={`启用 ${p.label} 自动刷新`}
              />
            </div>
          );
        })}
      </div>
    </div>
  </div>
);

export const PlatformSpecificSection: React.FC<{
  readonly selectedPlatform: AIPlatformId;
  readonly onSelectPlatform: (p: AIPlatformId) => void;
  readonly strategy: QuotaRefreshStrategySettings;
  readonly liveMaster: boolean;
  readonly agSmart: AntigravitySmartRefreshSettings;
  readonly agStrictCli: boolean;
  readonly codexPlanFilter: readonly string[];
  readonly disabled?: boolean;
  readonly onTogglePlatformAuto: (platform: AIPlatformId, enabled: boolean) => void;
  readonly onPatchStrategy: (patch: Partial<QuotaRefreshStrategySettings>) => void;
  readonly onChangeAgSmart: (next: AntigravitySmartRefreshSettings) => void;
  readonly onChangeAgStrictCli: (v: boolean) => void;
  readonly onToggleCodexPlan: (plan: string) => void;
}> = ({
  selectedPlatform,
  onSelectPlatform,
  strategy,
  liveMaster,
  agSmart,
  agStrictCli,
  codexPlanFilter,
  disabled = false,
  onTogglePlatformAuto,
  onPatchStrategy,
  onChangeAgSmart,
  onChangeAgStrictCli,
  onToggleCodexPlan,
}) => {
  const profile =
    AllPlatformRefreshProfiles.find((p) => p.id === selectedPlatform) ?? AllPlatformRefreshProfiles[0]!;
  const autoEnabled = isPlatformAutoEnabled(strategy, selectedPlatform);

  return (
    <div className="flex flex-col gap-3" data-testid="qrs-tab-platforms">
      <div className="flex flex-wrap items-center gap-1.5">
        {AllPlatformRefreshProfiles.map((p) => {
          const active = selectedPlatform === p.id;
          const platOn = isPlatformAutoEnabled(strategy, p.id);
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
              <span>{p.label}</span>
            </button>
          );
        })}
      </div>

      <div
        data-testid={`qrs-platform-panel-${selectedPlatform}`}
        className="flex flex-col gap-3 rounded-[12px] p-3.5"
        style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
      >
        <ToggleRow
          title={`${profile.label} 参与前台与后台自动刷新`}
          desc="关闭后仅暂停该平台的自动刷新与定时巡检，手动点击刷新仍随时可用"
          checked={autoEnabled}
          disabled={disabled}
          onChange={(v) => onTogglePlatformAuto(selectedPlatform, v)}
          ariaLabel={`${profile.label} 参与自动刷新`}
        />
        <div
          className="flex items-start gap-2 rounded-[9px] px-3 py-2 text-[11px] leading-relaxed"
          style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)", color: "var(--mote-text-secondary)" }}
        >
          <Info size={13} className="mt-0.5 shrink-0" style={{ color: "var(--mote-accent)" }} />
          <div className="flex flex-col gap-1">
            <span>{profile.transportDesc}</span>
            <span style={{ color: "var(--mote-text-tertiary)" }}>{profile.skipRuleDesc}</span>
          </div>
        </div>

        {selectedPlatform === "antigravity" && (
          <>
            <ToggleRow
              borderTop
              title="Antigravity 仅使用官方 agy CLI 查额（严格模式）"
              desc="默认后台永不回退 HTTP；开启后连手动单刷也严格仅走 agy CLI"
              checked={agStrictCli}
              disabled={disabled}
              onChange={onChangeAgStrictCli}
              ariaLabel="Antigravity 仅使用官方 agy CLI 查额"
            />
            <ToggleRow
              borderTop
              title="Antigravity 本地消费实时推算余量"
              desc="结合本地会话数据库实时扣减 Gemini / Claude 5h 与周窗口余量（受「本地计算与日志」总开关控制）"
              checked={strategy.localProjectAntigravity}
              disabled={disabled || !liveMaster}
              onChange={(v) => onPatchStrategy({ localProjectAntigravity: v })}
              ariaLabel="启用 Antigravity 本地实时推算"
            />
          </>
        )}

        {selectedPlatform === "codex" && (
          <>
            <div
              className="flex flex-wrap items-center justify-between gap-2 pt-2"
              style={{ borderTop: "1px solid var(--mote-border)" }}
            >
              <div>
                <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                  Codex 后台巡检套餐范围
                </div>
                <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                  留空则巡检全部套餐；可仅勾选付费套餐跳过 Free 节省请求
                </div>
              </div>
              <div className="flex items-center gap-1">
                {["PRO", "PLUS", "TEAM", "FREE"].map((plan) => {
                  const active = codexPlanFilter.includes(plan);
                  return (
                    <button
                      key={plan}
                      type="button"
                      disabled={disabled}
                      data-testid={`qrs-plan-${plan}`}
                      onClick={() => onToggleCodexPlan(plan)}
                      className={`h-6 rounded-full px-2 font-mono text-[10px] font-medium ${disabled ? "cursor-not-allowed opacity-60" : "cursor-pointer"}`}
                      style={{
                        backgroundColor: active ? "var(--mote-accent-soft)" : "var(--mote-surface)",
                        color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                        border: active ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
                      }}
                    >
                      {plan}
                    </button>
                  );
                })}
              </div>
            </div>
            <ToggleRow
              borderTop
              title="Codex 本地消费实时推算余量"
              desc="解析 .codex/sessions 增量实时扣减 5h / 7d 窗口余量（受「本地计算与日志」总开关控制）"
              checked={strategy.localProjectCodex}
              disabled={disabled || !liveMaster}
              onChange={(v) => onPatchStrategy({ localProjectCodex: v })}
              ariaLabel="启用 Codex 本地实时推算"
            />
          </>
        )}
      </div>

      {selectedPlatform === "antigravity" && (
        <SmartRefreshSettingsCard value={agSmart} disabled={disabled} onChange={onChangeAgSmart} />
      )}

      {selectedPlatform === "codex" && (
        <div
          data-testid="codex-smart-refresh-card"
          className="flex flex-col gap-3 rounded-[12px] p-3.5"
          style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
        >
          <div className="flex items-center justify-between gap-3">
            <div className="flex items-start gap-2">
              <Gauge size={14} className="mt-0.5 shrink-0" style={{ color: "var(--mote-accent)" }} />
              <div>
                <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                  Codex 消费驱动主动刷新
                </div>
                <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                  监测本地 .codex/sessions 消费增量，估算跌幅达到阈值时自动刷新当前活跃 Codex 账号（无消费零请求）
                </div>
              </div>
            </div>
            <MoteSwitch
              checked={strategy.codexSmartRefreshEnabled}
              disabled={disabled}
              onChange={(v) => onPatchStrategy({ codexSmartRefreshEnabled: v })}
              ariaLabel="启用 Codex 消费驱动主动刷新"
            />
          </div>

          {strategy.codexSmartRefreshEnabled && (
            <div
              className="grid grid-cols-2 gap-2 pt-2 text-[11px]"
              style={{ borderTop: "1px solid var(--mote-border)" }}
            >
              <NumberFieldCard
                label="5h 窗口跌幅触发阈值（2~50%）"
                suffix="%"
                min={2}
                max={50}
                step={1}
                disabled={disabled}
                testId="qrs-codex-drop-5h"
                value={strategy.codexDrop5hPct}
                onChange={(v) => onPatchStrategy({ codexDrop5hPct: Math.min(50, Math.max(2, v)) })}
              />
              <NumberFieldCard
                label="7d 周窗口跌幅触发阈值（1~30%）"
                suffix="%"
                min={1}
                max={30}
                step={0.5}
                disabled={disabled}
                testId="qrs-codex-drop-weekly"
                value={strategy.codexDropWeeklyPct}
                onChange={(v) => onPatchStrategy({ codexDropWeeklyPct: Math.min(30, Math.max(1, v)) })}
              />
              <NumberFieldCard
                label="安全硬冷却下限（≥90 秒）"
                suffix="秒"
                min={90}
                max={3600}
                step={15}
                disabled={disabled}
                testId="qrs-codex-cooldown"
                value={strategy.codexMinCooldownSeconds}
                onChange={(v) => onPatchStrategy({ codexMinCooldownSeconds: Math.min(3600, Math.max(90, Math.round(v))) })}
              />
              <NumberFieldCard
                label="每小时最高触发上限（4~30 次）"
                suffix="次/h"
                min={4}
                max={30}
                step={1}
                disabled={disabled}
                testId="qrs-codex-max-hourly"
                value={strategy.codexMaxHourlyRefreshes}
                onChange={(v) => onPatchStrategy({ codexMaxHourlyRefreshes: Math.min(30, Math.max(4, Math.round(v))) })}
              />
            </div>
          )}
        </div>
      )}

      {(selectedPlatform === "antigravity" || selectedPlatform === "codex") && (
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
