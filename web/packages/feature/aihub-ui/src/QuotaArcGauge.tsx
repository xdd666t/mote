import React from "react";

export interface ProviderBrandMeta {
  readonly label: string;
  readonly color: string;
  readonly softBg: string;
  readonly shortCode: string;
}

export const ProviderBrands: Record<string, ProviderBrandMeta> = {
  anthropic: { label: "Claude", color: "#D97757", softBg: "rgba(217, 119, 87, 0.13)", shortCode: "CL" },
  openai: { label: "Codex / OpenAI", color: "#10A37F", softBg: "rgba(16, 163, 127, 0.13)", shortCode: "CX" },
  google: { label: "Gemini", color: "#4285F4", softBg: "rgba(66, 133, 244, 0.13)", shortCode: "GM" },
  deepseek: { label: "DeepSeek", color: "#4F46E5", softBg: "rgba(79, 70, 229, 0.13)", shortCode: "DS" },
  openrouter: { label: "OpenRouter", color: "#8B5CF6", softBg: "rgba(139, 92, 246, 0.13)", shortCode: "OR" },
  custom: { label: "自定义", color: "#0EA5E9", softBg: "rgba(14, 165, 233, 0.13)", shortCode: "AI" },
};

export function getProviderBrand(provider: string): ProviderBrandMeta {
  return ProviderBrands[provider.toLowerCase()] ?? ProviderBrands.custom!;
}

export function quotaSemanticColor(pct: number): string {
  if (pct <= 18) return "#F43F5E";
  if (pct <= 45) return "#F59E0B";
  return "#10B981";
}

/**
 * 旗舰级 SVG 双同心圆弧额度仪表盘：外环 5 小时滑动窗口，内环 7 天周窗口，圆心锐利等宽数字。
 */
export const QuotaArcGauge: React.FC<{
  readonly outerPct: number;
  readonly innerPct?: number;
  readonly centerLabel: string;
  readonly centerSub?: string;
  readonly size?: number;
}> = ({ outerPct, innerPct, centerLabel, centerSub, size = 86 }) => {
  const cx = size / 2;
  const cy = size / 2;
  const outerR = size * 0.42;
  const innerR = size * 0.305;
  const outerStroke = 5.5;
  const innerStroke = 4.2;

  const outerCirc = 2 * Math.PI * outerR;
  const innerCirc = 2 * Math.PI * innerR;
  const clampedOuter = Math.max(0, Math.min(100, outerPct));
  const clampedInner = innerPct !== undefined ? Math.max(0, Math.min(100, innerPct)) : null;

  const outerColor = quotaSemanticColor(clampedOuter);
  const innerColor = clampedInner !== null ? quotaSemanticColor(clampedInner) : outerColor;

  return (
    <div
      className="relative flex shrink-0 items-center justify-center"
      style={{ width: size, height: size }}
    >
      <svg width={size} height={size} viewBox={`0 0 ${size} ${size}`} className="-rotate-90">
        {/* 外环底轨 */}
        <circle
          cx={cx}
          cy={cy}
          r={outerR}
          fill="none"
          stroke="var(--mote-border)"
          strokeWidth={outerStroke}
          opacity={0.7}
        />
        {/* 外环进度 */}
        <circle
          cx={cx}
          cy={cy}
          r={outerR}
          fill="none"
          stroke={outerColor}
          strokeWidth={outerStroke}
          strokeLinecap="round"
          strokeDasharray={outerCirc}
          strokeDashoffset={outerCirc * (1 - clampedOuter / 100)}
          style={{ transition: "stroke-dashoffset 480ms cubic-bezier(0.2, 0.8, 0.2, 1), stroke 300ms" }}
        />

        {/* 内环（周额度） */}
        {clampedInner !== null && (
          <>
            <circle
              cx={cx}
              cy={cy}
              r={innerR}
              fill="none"
              stroke="var(--mote-border)"
              strokeWidth={innerStroke}
              opacity={0.45}
            />
            <circle
              cx={cx}
              cy={cy}
              r={innerR}
              fill="none"
              stroke={innerColor}
              strokeWidth={innerStroke}
              strokeLinecap="round"
              strokeDasharray={innerCirc}
              strokeDashoffset={innerCirc * (1 - clampedInner / 100)}
              opacity={0.85}
              style={{ transition: "stroke-dashoffset 520ms cubic-bezier(0.2, 0.8, 0.2, 1), stroke 300ms" }}
            />
          </>
        )}
      </svg>

      <div className="pointer-events-none absolute inset-0 flex flex-col items-center justify-center">
        <span
          className="font-mono text-[15px] font-bold leading-none tabular-nums"
          style={{ color: "var(--mote-text-primary)" }}
        >
          {centerLabel}
        </span>
        {centerSub && (
          <span
            className="mt-0.5 text-[9px] font-medium uppercase tracking-wider"
            style={{ color: "var(--mote-text-tertiary)" }}
          >
            {centerSub}
          </span>
        )}
      </div>
    </div>
  );
};
