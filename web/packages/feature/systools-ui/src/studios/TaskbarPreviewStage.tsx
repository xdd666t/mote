import React from "react";
import { ArrowDown, ArrowUp, Moon, Palette, Sun, Volume2, Wifi } from "lucide-react";
import { formatSpeed } from "../formatters";
import type {
  SystemMetricsSample,
  TaskbarAIPlatformQuota,
  TaskbarAIQuotaSnapshot,
  TaskbarMonitorConfig,
} from "../types";

export type PreviewBackdropTone = "warm" | "cool" | "dark";

interface TaskbarPreviewStageProps {
  readonly config: TaskbarMonitorConfig;
  readonly sample: SystemMetricsSample;
  readonly aiQuota: TaskbarAIQuotaSnapshot;
  readonly backdrop: PreviewBackdropTone;
  readonly onChangeBackdrop: (tone: PreviewBackdropTone) => void;
}

const DEMO_AI_QUOTA: TaskbarAIPlatformQuota = {
  platform: "codex",
  shortName: "Codex",
  accountId: "demo",
  accountLabel: "demo",
  planBadge: "PLUS",
  primaryLabel: "5h",
  primaryPct: 86,
  primaryText: "86%",
  secondaryLabel: "7d",
  secondaryPct: 64,
  secondaryText: "64%",
  unlimited: false,
  accountCount: 3,
  hasAlert: false,
};

const PLATFORM_MICRO_CODE: Record<string, string> = {
  codex: "CX",
  antigravity: "AG",
  workbuddy: "WB",
  cursor: "CR",
  trae: "TR",
  qoder: "QD",
  kiro: "KR",
};

const PLATFORM_BRAND_DOT: Record<string, { light: string; dark: string }> = {
  codex: { light: "#109470", dark: "#34D399" },
  antigravity: { light: "#4F62E0", dark: "#818CF8" },
  workbuddy: { light: "#D97706", dark: "#FBBF24" },
  cursor: { light: "#0891B2", dark: "#38BDF8" },
  trae: { light: "#DB2777", dark: "#F472B6" },
  qoder: { light: "#7C3AED", dark: "#A78BFA" },
  kiro: { light: "#9333EA", dark: "#C084FC" },
};

const splitSpeedText = (formatted: string): readonly [string, string] => {
  const idx = formatted.indexOf(" ");
  if (idx < 0) return [formatted, ""];
  return [formatted.slice(0, idx), formatted.slice(idx + 1)];
};

function resolvePreviewPlatforms(
  config: TaskbarMonitorConfig,
  snap: TaskbarAIQuotaSnapshot,
): readonly TaskbarAIPlatformQuota[] {
  const showAi = config.showAiQuota ?? config.style === "trio";
  if (!showAi) return [];
  const all = snap.platforms ?? [];
  if (all.length === 0) return [DEMO_AI_QUOTA];
  const pinned = config.aiPlatforms ?? [];
  if (pinned.length > 0) {
    const map = new Map(all.map((p) => [p.platform, p]));
    const picked = pinned.map((id) => map.get(id)).filter((x): x is TaskbarAIPlatformQuota => Boolean(x));
    if (picked.length > 0) return picked.slice(0, 2);
  }
  return [all[0]];
}

const PlatformGlyphSVG: React.FC<{ readonly platform: string; readonly color: string }> = ({ platform, color }) => {
  switch (platform) {
    case "codex":
      return (
        <g stroke={color} fill="none" strokeWidth={1.2} strokeLinejoin="round">
          <polygon points="10,5.6 13.8,7.8 13.8,12.2 10,14.4 6.2,12.2 6.2,7.8" />
          <circle cx={10} cy={10} r={1.2} fill={color} stroke="none" />
        </g>
      );
    case "antigravity":
      return <polygon points="10,5.5 13.8,13.6 10,11.1 6.2,13.6" fill={color} />;
    case "workbuddy":
      return (
        <polyline
          points="6.2,7.6 8.1,12.8 10,9.1 11.9,12.8 13.8,7.6"
          fill="none"
          stroke={color}
          strokeWidth={1.3}
          strokeLinecap="round"
          strokeLinejoin="round"
        />
      );
    case "cursor":
      return <polygon points="7.2,6.2 13.8,10.2 10.5,10.8 9.2,13.9" fill={color} />;
    case "trae":
      return <polygon points="10,5.4 11.2,8.8 14.6,10 11.2,11.2 10,14.6 8.8,11.2 5.4,10 8.8,8.8" fill={color} />;
    case "qoder":
      return (
        <g stroke={color} fill="none" strokeWidth={1.25} strokeLinecap="round">
          <circle cx={9.7} cy={9.7} r={2.8} />
          <line x1={11.4} y1={11.4} x2={13.7} y2={13.7} />
        </g>
      );
    case "kiro":
      return (
        <g stroke={color} fill="none" strokeWidth={1.2} strokeLinejoin="round">
          <polygon points="10,5.6 14.2,10 10,14.4 5.8,10" />
          <circle cx={10} cy={10} r={1.15} fill={color} stroke="none" />
        </g>
      );
    default:
      return <circle cx={10} cy={10} r={2.2} fill={color} />;
  }
};

const MiniQuotaRingSVG: React.FC<{
  readonly quota: TaskbarAIPlatformQuota;
  readonly isLight: boolean;
}> = ({ quota, isLight }) => {
  const r = 8.4;
  const circ = 2 * Math.PI * r;
  const ratio = quota.unlimited ? 1 : quota.primaryPct < 0 ? 0 : Math.min(1, Math.max(0, quota.primaryPct / 100));
  const strokeColor = quota.unlimited
    ? isLight
      ? "#0067C0"
      : "#60CDFF"
    : quota.hasAlert || (quota.primaryPct >= 0 && quota.primaryPct < 20)
      ? isLight
        ? "#CA2E20"
        : "#FF7B72"
      : quota.primaryPct >= 0 && quota.primaryPct < 45
        ? isLight
          ? "#CA7A00"
          : "#FBBF24"
        : isLight
          ? "#0D946A"
          : "#34D399";
  const brand = PLATFORM_BRAND_DOT[quota.platform]?.[isLight ? "light" : "dark"] ?? (isLight ? "#0067C0" : "#60CDFF");

  return (
    <svg width={20} height={20} viewBox="0 0 20 20" className="shrink-0">
      <circle
        cx={10}
        cy={10}
        r={r}
        fill="none"
        stroke={isLight ? "rgba(0,0,0,0.11)" : "rgba(255,255,255,0.15)"}
        strokeWidth={1.8}
      />
      {ratio > 0 && (
        <circle
          cx={10}
          cy={10}
          r={r}
          fill="none"
          stroke={strokeColor}
          strokeWidth={1.8}
          strokeLinecap="round"
          strokeDasharray={`${circ * ratio} ${circ}`}
          transform="rotate(-90 10 10)"
        />
      )}
      <PlatformGlyphSVG platform={quota.platform} color={brand} />
    </svg>
  );
};

const CapsulePreview: React.FC<{
  readonly config: TaskbarMonitorConfig;
  readonly sample: SystemMetricsSample;
  readonly aiQuota: TaskbarAIQuotaSnapshot;
  readonly isLightSurface: boolean;
}> = ({ config, sample, aiQuota, isLightSurface }) => {
  const [hoveredBody, setHoveredBody] = React.useState(false);
  const [hoveredSlot, setHoveredSlot] = React.useState<number>(-1);
  const [upVal, upUnit] = splitSpeedText(formatSpeed(sample.uploadBps, config.unit));
  const [downVal, downUnit] = splitSpeedText(formatSpeed(sample.downloadBps, config.unit));
  const cpu = Math.min(100, Math.max(0, Math.round(sample.cpuPercent)));
  const mem = Math.min(100, Math.max(0, Math.round(sample.memPercent)));

  const showNet = config.showNet ?? true;
  const showCpuRam = config.showCpuRam ?? config.style === "trio";
  const aiSlots = resolvePreviewPlatforms(config, aiQuota);
  const compactAi = config.aiQuotaMode === "compact";
  const isFloating = config.dock === "floating";
  const isGlass = (config.surface ?? (config.style === "capsule" ? "glass" : "seamless")) === "glass";

  const heatInk = (pct: number) => {
    if (pct >= 88) return isLightSurface ? "#C42B1C" : "#FF7B72";
    if (pct >= 70) return isLightSurface ? "#BE6C00" : "#FCD34D";
    return isLightSurface ? "rgba(18,20,24,0.95)" : "rgba(255,255,255,0.96)";
  };

  const textCol = isLightSurface ? "rgba(18, 20, 24, 0.95)" : "rgba(255, 255, 255, 0.96)";
  const mutedCol = isLightSurface ? "rgba(18, 20, 24, 0.58)" : "rgba(255, 255, 255, 0.61)";
  const divCol = isLightSurface ? "rgba(0, 0, 0, 0.11)" : "rgba(255, 255, 255, 0.13)";

  const outerStyle = (): React.CSSProperties => {
    const hoverWhole = hoveredBody && hoveredSlot < 0;
    if (isFloating) {
      return {
        borderRadius: 8,
        background: isLightSurface
          ? "linear-gradient(180deg, rgba(251,252,254,0.91) 0%, rgba(242,245,250,0.88) 100%)"
          : "linear-gradient(180deg, rgba(32,36,44,0.89) 0%, rgba(24,27,34,0.87) 100%)",
        border: isLightSurface ? "1px solid rgba(0,0,0,0.10)" : "1px solid rgba(255,255,255,0.13)",
        boxShadow: isLightSurface
          ? "inset 0 1px 0 rgba(255,255,255,0.85), 0 2px 8px rgba(0,0,0,0.08)"
          : "inset 0 1px 0 rgba(255,255,255,0.12), 0 3px 10px rgba(0,0,0,0.34)",
        color: textCol,
      };
    }
    if (isGlass) {
      return {
        borderRadius: 6,
        background: isLightSurface
          ? hoverWhole
            ? "linear-gradient(180deg, rgba(255,255,255,0.46) 0%, rgba(255,255,255,0.36) 100%)"
            : "linear-gradient(180deg, rgba(255,255,255,0.35) 0%, rgba(255,255,255,0.24) 100%)"
          : hoverWhole
            ? "linear-gradient(180deg, rgba(255,255,255,0.10) 0%, rgba(255,255,255,0.06) 100%)"
            : "linear-gradient(180deg, rgba(255,255,255,0.08) 0%, rgba(255,255,255,0.05) 100%)",
        border: isLightSurface ? "1px solid rgba(0,0,0,0.07)" : "1px solid rgba(255,255,255,0.10)",
        boxShadow: isLightSurface ? "inset 0 1px 0 rgba(255,255,255,0.58)" : "inset 0 1px 0 rgba(255,255,255,0.14)",
        color: textCol,
      };
    }
    return {
      borderRadius: 5,
      background: hoverWhole
        ? isLightSurface
          ? "linear-gradient(180deg, rgba(255,255,255,0.46) 0%, rgba(255,255,255,0.36) 100%)"
          : "linear-gradient(180deg, rgba(255,255,255,0.09) 0%, rgba(255,255,255,0.06) 100%)"
        : "transparent",
      border: hoverWhole
        ? isLightSurface
          ? "1px solid rgba(0,0,0,0.06)"
          : "1px solid rgba(255,255,255,0.09)"
        : "1px solid transparent",
      color: textCol,
    };
  };

  let hasPrev = false;

  return (
    <div
      data-testid="taskbar-capsule-preview"
      onMouseEnter={() => setHoveredBody(true)}
      onMouseLeave={() => {
        setHoveredBody(false);
        setHoveredSlot(-1);
      }}
      className="inline-flex h-[38px] items-center px-2 transition-all duration-150 select-none"
      style={outerStyle()}
    >
      {showNet && (() => {
        hasPrev = true;
        return (
          <div className="flex flex-col justify-center gap-[1px] leading-[14px] tabular-nums">
            <div className="flex items-center gap-1">
              <ArrowUp size={9.5} strokeWidth={2.4} style={{ color: isLightSurface ? "#4F62D8" : "#8E9AFF" }} />
              <span className="w-[29px] text-right text-[11px] font-semibold">{upVal}</span>
              <span className="w-[24px] text-left text-[9.5px]" style={{ color: mutedCol }}>
                {upUnit}
              </span>
            </div>
            <div className="flex items-center gap-1">
              <ArrowDown size={9.5} strokeWidth={2.4} style={{ color: isLightSurface ? "#0D8A68" : "#34D399" }} />
              <span className="w-[29px] text-right text-[11px] font-semibold">{downVal}</span>
              <span className="w-[24px] text-left text-[9.5px]" style={{ color: mutedCol }}>
                {downUnit}
              </span>
            </div>
          </div>
        );
      })()}

      {showCpuRam && (() => {
        const needDiv = hasPrev;
        hasPrev = true;
        return (
          <>
            {needDiv && <div className="mx-2 h-[18px] w-px shrink-0" style={{ backgroundColor: divCol }} />}
            <div className="flex flex-col justify-center gap-[1px] leading-[14px] tabular-nums">
              <div className="flex items-center justify-between gap-1.5">
                <span className="text-[9.5px]" style={{ color: mutedCol }}>CPU</span>
                <span className="w-[25px] text-right text-[10.5px] font-semibold" style={{ color: heatInk(cpu) }}>
                  {cpu}%
                </span>
              </div>
              <div className="flex items-center justify-between gap-1.5">
                <span className="text-[9.5px]" style={{ color: mutedCol }}>RAM</span>
                <span className="w-[25px] text-right text-[10.5px] font-semibold" style={{ color: heatInk(mem) }}>
                  {mem}%
                </span>
              </div>
            </div>
          </>
        );
      })()}

      {aiSlots.map((slot, idx) => {
        const needDiv = hasPrev || idx > 0;
        hasPrev = true;
        const activeHover = hoveredSlot === idx;
        return (
          <React.Fragment key={`${slot.platform}-${idx}`}>
            {needDiv && <div className="mx-2 h-[18px] w-px shrink-0" style={{ backgroundColor: divCol }} />}
            <div
              onMouseEnter={() => setHoveredSlot(idx)}
              onMouseLeave={() => setHoveredSlot(-1)}
              title="真实任务栏上：单击此处弹出快捷切号浮层，滚轮切换平台"
              className="flex h-[32px] items-center gap-1.5 rounded-[5px] px-1.5 cursor-pointer transition-all duration-150"
              style={{
                backgroundColor: activeHover
                  ? isLightSurface
                    ? "rgba(255,255,255,0.52)"
                    : "rgba(255,255,255,0.12)"
                  : "transparent",
              }}
            >
              {compactAi ? (
                <div className="flex w-[15px] shrink-0 flex-col items-center justify-center gap-[1px] leading-[12px]">
                  <svg width={11} height={11} viewBox="4.5 4.5 11 11" className="shrink-0">
                    <PlatformGlyphSVG
                      platform={slot.platform}
                      color={PLATFORM_BRAND_DOT[slot.platform]?.[isLightSurface ? "light" : "dark"] ?? "#0D946A"}
                    />
                  </svg>
                  <span
                    className="text-[7.5px] font-bold tracking-tight"
                    style={{
                      color: PLATFORM_BRAND_DOT[slot.platform]?.[isLightSurface ? "light" : "dark"] ?? "#0D946A",
                      opacity: 0.88,
                    }}
                  >
                    {PLATFORM_MICRO_CODE[slot.platform] ?? "AI"}
                  </span>
                </div>
              ) : (
                <MiniQuotaRingSVG quota={slot} isLight={isLightSurface} />
              )}
              <div className="flex min-w-[44px] flex-col justify-center gap-[1px] leading-[14px] tabular-nums">
                <div className="flex items-center justify-between gap-1.5">
                  <span className="text-[9.5px]" style={{ color: mutedCol }}>
                    {slot.primaryLabel || slot.shortName}
                  </span>
                  <span
                    className="text-[10.5px] font-semibold"
                    style={{
                      color:
                        slot.hasAlert || (slot.primaryPct >= 0 && slot.primaryPct < 20)
                          ? isLightSurface
                            ? "#CA2E20"
                            : "#FF7B72"
                          : slot.primaryPct >= 0 && slot.primaryPct < 45
                            ? isLightSurface
                              ? "#BE6C00"
                              : "#FCD34D"
                            : textCol,
                    }}
                  >
                    {slot.primaryText}
                  </span>
                </div>
                <div className="flex items-center justify-between gap-1.5">
                  <span className="text-[9.5px]" style={{ color: mutedCol }}>
                    {slot.secondaryLabel || ""}
                  </span>
                  <span
                    className="max-w-[42px] truncate text-[10.5px] font-semibold"
                    style={{
                      color:
                        typeof slot.secondaryPct === "number" && slot.secondaryPct >= 0
                          ? slot.secondaryPct < 20
                            ? isLightSurface
                              ? "#CA2E20"
                              : "#FF7B72"
                            : slot.secondaryPct < 45
                              ? isLightSurface
                                ? "#BE6C00"
                                : "#FCD34D"
                              : textCol
                          : mutedCol,
                      fontWeight: typeof slot.secondaryPct === "number" && slot.secondaryPct >= 0 ? 600 : 400,
                      fontSize: typeof slot.secondaryPct === "number" && slot.secondaryPct >= 0 ? "10.5px" : "9.5px",
                    }}
                  >
                    {slot.secondaryText || slot.accountLabel}
                  </span>
                </div>
              </div>
            </div>
          </React.Fragment>
        );
      })}
    </div>
  );
};

export const TaskbarPreviewStage: React.FC<TaskbarPreviewStageProps> = ({
  config,
  sample,
  aiQuota,
  backdrop,
  onChangeBackdrop,
}) => {
  const previewLight = backdrop !== "dark";
  const effectiveCapsuleLight =
    config.theme === "light" ? true : config.theme === "dark" ? false : previewLight;

  const wallpaperBg =
    backdrop === "warm"
      ? "radial-gradient(120% 100% at 18% 0%, #EFE2D5 0%, #E7D8C9 52%, #F3EBE2 100%)"
      : backdrop === "cool"
        ? "radial-gradient(120% 100% at 15% 0%, #E0ECFF 0%, #EFF4FC 48%, #F8FAFC 100%)"
        : "radial-gradient(120% 100% at 15% 0%, #1E293B 0%, #111827 55%, #0B1120 100%)";

  const taskbarBg =
    backdrop === "warm"
      ? "rgba(223, 209, 196, 0.92)"
      : backdrop === "cool"
        ? "rgba(236, 241, 249, 0.90)"
        : "rgba(22, 26, 35, 0.92)";

  const taskbarBorder = previewLight ? "rgba(15, 23, 42, 0.08)" : "rgba(248, 250, 252, 0.10)";
  const previewOffsetPx = Math.min(72, Math.max(8, Math.round(config.offsetX * 0.35)));

  return (
    <div
      className="relative shrink-0 overflow-hidden rounded-[14px] transition-colors duration-200"
      style={{ background: wallpaperBg, border: "1px solid var(--mote-border)" }}
    >
      <div className="flex flex-wrap items-center justify-between gap-2 px-4 pt-3 pb-4">
        <div className="flex flex-col gap-0.5">
          <span className="text-[11px] font-semibold" style={{ color: previewLight ? "#2E2A27" : "#CBD5E1" }}>
            Windows 11 任务栏实时融合预览
          </span>
          <span className="text-[10.5px]" style={{ color: previewLight ? "#6B645E" : "#94A3B8" }}>
            Win32 Owner 零闪烁锚定 · 悬停 AI 额度区体验分区高亮，真实任务栏单击即弹切号浮层
          </span>
        </div>

        <div
          className="inline-flex h-7 items-center gap-0.5 rounded-[8px] p-0.5 text-[11px]"
          style={{
            backgroundColor: previewLight ? "rgba(255,255,255,0.68)" : "rgba(15,23,42,0.55)",
            border: `1px solid ${taskbarBorder}`,
          }}
        >
          {(
            [
              { id: "warm", label: "暖米栏", icon: <Palette size={11} /> },
              { id: "cool", label: "冷浅栏", icon: <Sun size={11} /> },
              { id: "dark", label: "深色栏", icon: <Moon size={11} /> },
            ] as const
          ).map((item) => {
            const active = backdrop === item.id;
            return (
              <button
                key={item.id}
                type="button"
                onClick={() => onChangeBackdrop(item.id)}
                className="inline-flex h-6 items-center gap-1 rounded-[6px] px-2 font-medium cursor-pointer transition-colors"
                style={{
                  backgroundColor: active ? (backdrop === "dark" ? "#1E293B" : "#FFFFFF") : "transparent",
                  color: active ? (backdrop === "dark" ? "#F8FAFC" : "#0F172A") : previewLight ? "#64748B" : "#94A3B8",
                }}
              >
                {item.icon}
                {item.label}
              </button>
            );
          })}
        </div>
      </div>

      {config.dock === "floating" && (
        <div className="flex justify-end px-6 pb-3">
          <CapsulePreview config={config} sample={sample} aiQuota={aiQuota} isLightSurface={effectiveCapsuleLight} />
        </div>
      )}

      <div
        className="relative flex h-[48px] w-full items-center justify-between px-3 backdrop-blur-xl"
        style={{ backgroundColor: taskbarBg, borderTop: `1px solid ${taskbarBorder}` }}
      >
        <div
          className="flex min-w-0 flex-1 items-center"
          style={{ paddingLeft: config.dock === "left" ? `${previewOffsetPx}px` : "0px" }}
        >
          {config.dock === "left" && (
            <CapsulePreview config={config} sample={sample} aiQuota={aiQuota} isLightSurface={effectiveCapsuleLight} />
          )}
        </div>

        <div className="hidden items-center gap-2 md:flex">
          {["#2563EB", "#6366F1", "#0EA5E9", "#10B981"].map((c, idx) => (
            <div
              key={c}
              className="flex h-7 w-7 items-center justify-center rounded-[7px]"
              style={{
                backgroundColor: previewLight ? "rgba(255,255,255,0.58)" : "rgba(255,255,255,0.08)",
                border: `1px solid ${taskbarBorder}`,
              }}
            >
              <span className="h-3.5 w-3.5 rounded-[4px]" style={{ backgroundColor: c, opacity: idx === 0 ? 0.92 : 0.72 }} />
            </div>
          ))}
        </div>

        <div className="flex flex-1 items-center justify-end gap-2.5">
          {config.dock === "tray-left" && (
            <div style={{ marginRight: `${Math.min(24, Math.round(config.offsetX * 0.25))}px` }}>
              <CapsulePreview config={config} sample={sample} aiQuota={aiQuota} isLightSurface={effectiveCapsuleLight} />
            </div>
          )}
          <div className="flex items-center gap-2 text-[10.5px] tabular-nums" style={{ color: previewLight ? "#2E2A27" : "#CBD5E1" }}>
            <Wifi size={12} />
            <Volume2 size={12} />
            <div className="flex flex-col items-end leading-[12px]">
              <span className="font-medium">22:30</span>
              <span className="text-[9.5px] opacity-75">2026/12/6</span>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
};

interface ThroughputSparklineProps {
  readonly history: readonly SystemMetricsSample[];
}

export const ThroughputSparkline: React.FC<ThroughputSparklineProps> = ({ history }) => {
  const width = 480;
  const height = 84;
  const points = history.length > 1 ? history : [...history, ...history];
  const maxVal = Math.max(64 * 1024, ...points.map((p) => Math.max(p.uploadBps || 0, p.downloadBps || 0)));

  const buildPath = (selector: (s: SystemMetricsSample) => number) => {
    if (points.length === 0) return { line: "", area: "" };
    const step = width / Math.max(1, points.length - 1);
    const coords = points.map((p, idx) => {
      const x = idx * step;
      const ratio = Math.min(1, Math.max(0, selector(p) / maxVal));
      const y = height - 6 - ratio * (height - 14);
      return [x, y] as const;
    });
    const line = coords.map(([x, y], i) => `${i === 0 ? "M" : "L"}${x.toFixed(1)},${y.toFixed(1)}`).join(" ");
    return { line, area: `${line} L${width},${height} L0,${height} Z` };
  };

  const down = buildPath((s) => s.downloadBps || 0);
  const up = buildPath((s) => s.uploadBps || 0);

  return (
    <svg viewBox={`0 0 ${width} ${height}`} className="h-[84px] w-full overflow-visible" preserveAspectRatio="none" aria-label="实时网络吞吐波形">
      <defs>
        <linearGradient id="mote-down-grad" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="#10B981" stopOpacity="0.28" />
          <stop offset="100%" stopColor="#10B981" stopOpacity="0.01" />
        </linearGradient>
        <linearGradient id="mote-up-grad" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="#6366F1" stopOpacity="0.24" />
          <stop offset="100%" stopColor="#6366F1" stopOpacity="0.01" />
        </linearGradient>
      </defs>
      {[0.25, 0.5, 0.75].map((r) => (
        <line key={r} x1={0} x2={width} y1={height * r} y2={height * r} stroke="var(--mote-border)" strokeDasharray="3 4" strokeWidth="1" />
      ))}
      {down.area && <path d={down.area} fill="url(#mote-down-grad)" />}
      {up.area && <path d={up.area} fill="url(#mote-up-grad)" />}
      {down.line && <path d={down.line} fill="none" stroke="#10B981" strokeWidth="1.8" strokeLinejoin="round" />}
      {up.line && <path d={up.line} fill="none" stroke="#6366F1" strokeWidth="1.6" strokeLinejoin="round" />}
    </svg>
  );
};
