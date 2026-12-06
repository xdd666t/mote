import React from "react";
import { Gauge } from "lucide-react";
import { MoteSwitch } from "@mote/core-design-system";
import type { AntigravitySmartRefreshSettings, SmartRefreshProfile } from "@mote/aihub-core";

export interface SmartRefreshSettingsCardProps {
  readonly value: AntigravitySmartRefreshSettings;
  readonly disabled?: boolean;
  readonly onChange: (next: AntigravitySmartRefreshSettings) => void;
}

const ProfilePresets: Readonly<
  Record<Exclude<SmartRefreshProfile, "custom">, Partial<AntigravitySmartRefreshSettings>>
> = {
  balanced: {
    profile: "balanced",
    minCooldownSeconds: 90,
    maxHourlyRefreshes: 20,
    ultraLite5hDropPct: 5,
    ultraLiteWeeklyDropPct: 1,
    ultra5hDropPct: 3,
    ultraWeeklyDropPct: 1,
    pro5hDropPct: 10,
    proWeeklyDropPct: 3,
    free5hDropPct: 15,
    freeWeeklyDropPct: 5,
  },
  sensitive: {
    profile: "sensitive",
    minCooldownSeconds: 60,
    maxHourlyRefreshes: 24,
    ultraLite5hDropPct: 5,
    ultraLiteWeeklyDropPct: 1,
    ultra5hDropPct: 2,
    ultraWeeklyDropPct: 1,
    pro5hDropPct: 6,
    proWeeklyDropPct: 2,
    free5hDropPct: 10,
    freeWeeklyDropPct: 3,
  },
  conservative: {
    profile: "conservative",
    minCooldownSeconds: 180,
    maxHourlyRefreshes: 12,
    ultraLite5hDropPct: 8,
    ultraLiteWeeklyDropPct: 2,
    ultra5hDropPct: 5,
    ultraWeeklyDropPct: 2,
    pro5hDropPct: 15,
    proWeeklyDropPct: 5,
    free5hDropPct: 20,
    freeWeeklyDropPct: 8,
  },
};

export const SmartRefreshSettingsCard: React.FC<SmartRefreshSettingsCardProps> = ({ value, disabled = false, onChange }) => {
  const selectProfile = (profile: SmartRefreshProfile) => {
    if (disabled) return;
    if (profile === "custom") {
      onChange({ ...value, profile: "custom" });
      return;
    }
    onChange({ ...value, ...ProfilePresets[profile] });
  };

  const patchCustom = (patch: Partial<AntigravitySmartRefreshSettings>) => {
    if (disabled) return;
    onChange({ ...value, ...patch, profile: "custom" });
  };

  return (
    <div
      data-testid="smart-refresh-settings-card"
      className="flex flex-col gap-3 rounded-[12px] p-3.5"
      style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
    >
      <div className="flex items-center justify-between gap-3">
        <div className="flex items-start gap-2">
          <Gauge size={14} className="mt-0.5 shrink-0" style={{ color: "var(--mote-accent)" }} />
          <div>
            <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
              Antigravity 消费驱动智能主动刷新
            </div>
            <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
              只读监测本地会话消耗，达标时自动走官方 agy CLI 刷新当前活跃号（无消费零请求）
            </div>
          </div>
        </div>
        <MoteSwitch
          checked={value.enabled}
          disabled={disabled}
          onChange={(enabled) => onChange({ ...value, enabled })}
          ariaLabel="启用 Antigravity 消费驱动智能刷新"
        />
      </div>

      {value.enabled && (
        <>
          <div className="flex flex-wrap items-center justify-between gap-2 pt-2" style={{ borderTop: "1px solid var(--mote-border)" }}>
            <span className="text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>
              触发灵敏度档位
            </span>
            <div
              role="radiogroup"
              aria-label="智能刷新灵敏度档位"
              className="inline-flex items-center gap-0.5 rounded-full p-0.5"
              style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
            >
              {(
                [
                  { id: "balanced", label: "均衡 (推荐)" },
                  { id: "sensitive", label: "灵敏" },
                  { id: "conservative", label: "保守" },
                  { id: "custom", label: "自定义" },
                ] as const
              ).map((opt) => (
                <button
                  key={opt.id}
                  type="button"
                  role="radio"
                  disabled={disabled}
                  aria-checked={value.profile === opt.id}
                  data-testid={`smart-refresh-profile-${opt.id}`}
                  onClick={() => selectProfile(opt.id)}
                  className={`mote-focus-ring h-6 rounded-full px-2.5 text-[11px] font-medium transition-colors ${disabled ? "cursor-not-allowed opacity-60" : "cursor-pointer"}`}
                  style={{
                    backgroundColor: value.profile === opt.id ? "var(--mote-accent-soft)" : "transparent",
                    color: value.profile === opt.id ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                  }}
                >
                  {opt.label}
                </button>
              ))}
            </div>
          </div>

          {/* 套餐触发阈值矩阵 */}
          <div className="grid grid-cols-2 gap-2 text-[11px]">
            <ThresholdPair
              label="5X ULTRA"
              fiveH={value.ultraLite5hDropPct}
              weekly={value.ultraLiteWeeklyDropPct}
              disabled={disabled}
              onChangeFiveH={(v) => patchCustom({ ultraLite5hDropPct: v })}
              onChangeWeekly={(v) => patchCustom({ ultraLiteWeeklyDropPct: v })}
            />
            <ThresholdPair
              label="PRO"
              fiveH={value.pro5hDropPct}
              weekly={value.proWeeklyDropPct}
              disabled={disabled}
              onChangeFiveH={(v) => patchCustom({ pro5hDropPct: v })}
              onChangeWeekly={(v) => patchCustom({ proWeeklyDropPct: v })}
            />
            <ThresholdPair
              label="20X ULTRA"
              fiveH={value.ultra5hDropPct}
              weekly={value.ultraWeeklyDropPct}
              disabled={disabled}
              onChangeFiveH={(v) => patchCustom({ ultra5hDropPct: v })}
              onChangeWeekly={(v) => patchCustom({ ultraWeeklyDropPct: v })}
            />
            <div
              className="flex flex-col justify-between gap-1.5 rounded-[9px] px-2.5 py-2"
              style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
            >
              <span className="font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                安全硬冷却（≥ 60 秒）
              </span>
              <div className="flex items-center gap-1.5">
                <input
                  type="number"
                  min={60}
                  max={3600}
                  step={15}
                  disabled={disabled}
                  value={value.minCooldownSeconds}
                  onChange={(e) => patchCustom({ minCooldownSeconds: Math.max(60, Number(e.target.value) || 90) })}
                  className="h-6 w-16 rounded-[6px] px-2 font-mono text-[11px] outline-none disabled:cursor-not-allowed disabled:opacity-60"
                  style={{
                    backgroundColor: "var(--mote-surface-subtle)",
                    color: "var(--mote-text-primary)",
                    border: "1px solid var(--mote-border)",
                  }}
                />
                <span style={{ color: "var(--mote-text-tertiary)" }}>秒 · 低额自动加速</span>
                <MoteSwitch
                  checked={value.lowQuotaAccelerate}
                  disabled={disabled}
                  onChange={(lowQuotaAccelerate) => onChange({ ...value, lowQuotaAccelerate })}
                  ariaLabel="低额自动加速触发"
                />
              </div>
            </div>
          </div>
        </>
      )}
    </div>
  );
};

const ThresholdPair: React.FC<{
  readonly label: string;
  readonly fiveH: number;
  readonly weekly: number;
  readonly disabled?: boolean;
  readonly onChangeFiveH: (v: number) => void;
  readonly onChangeWeekly: (v: number) => void;
}> = ({ label, fiveH, weekly, disabled = false, onChangeFiveH, onChangeWeekly }) => (
  <div
    className="flex flex-col gap-1.5 rounded-[9px] px-2.5 py-2"
    style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
  >
    <span className="font-medium" style={{ color: "var(--mote-text-secondary)" }}>
      {label}
    </span>
    <div className="flex items-center gap-2 font-mono text-[11px]">
      <label className="inline-flex items-center gap-1" style={{ color: "var(--mote-text-tertiary)" }}>
        5h
        <input
          type="number"
          min={1}
          max={50}
          step={0.5}
          disabled={disabled}
          value={fiveH}
          onChange={(e) => onChangeFiveH(Math.max(1, Number(e.target.value) || fiveH))}
          className="h-6 w-12 rounded-[6px] px-1.5 text-center outline-none disabled:cursor-not-allowed disabled:opacity-60"
          style={{
            backgroundColor: "var(--mote-surface-subtle)",
            color: "var(--mote-text-primary)",
            border: "1px solid var(--mote-border)",
          }}
        />
        %
      </label>
      <label className="inline-flex items-center gap-1" style={{ color: "var(--mote-text-tertiary)" }}>
        周
        <input
          type="number"
          min={0.5}
          max={30}
          step={0.5}
          disabled={disabled}
          value={weekly}
          onChange={(e) => onChangeWeekly(Math.max(0.5, Number(e.target.value) || weekly))}
          className="h-6 w-12 rounded-[6px] px-1.5 text-center outline-none disabled:cursor-not-allowed disabled:opacity-60"
          style={{
            backgroundColor: "var(--mote-surface-subtle)",
            color: "var(--mote-text-primary)",
            border: "1px solid var(--mote-border)",
          }}
        />
        %
      </label>
    </div>
  </div>
);
