import React from "react";
import { ArrowDown, ArrowUp, Moon, Sun, Volume2, Wifi } from "lucide-react";
import { formatSpeed } from "../formatters";
import type { SystemMetricsSample, TaskbarMonitorConfig } from "../types";

interface TaskbarPreviewStageProps {
  readonly config: TaskbarMonitorConfig;
  readonly sample: SystemMetricsSample;
  readonly previewLight: boolean;
  readonly onTogglePreviewLight: (light: boolean) => void;
}

const CapsulePreview: React.FC<{
  readonly config: TaskbarMonitorConfig;
  readonly sample: SystemMetricsSample;
  readonly isLightSurface: boolean;
}> = ({ config, sample, isLightSurface }) => {
  const up = formatSpeed(sample.uploadBps, config.unit);
  const down = formatSpeed(sample.downloadBps, config.unit);
  const cpu = Math.min(100, Math.max(0, Math.round(sample.cpuPercent)));
  const mem = Math.min(100, Math.max(0, Math.round(sample.memPercent)));

  const barTone = (pct: number) => {
    if (pct >= 90) return isLightSurface ? "#DC2626" : "#F87171";
    if (pct >= 75) return isLightSurface ? "#D97706" : "#FBBF24";
    return isLightSurface ? "#2563EB" : "#60A5FA";
  };

  const minimal = config.style === "minimal";
  const trio = config.style === "trio";

  const capsuleStyle: React.CSSProperties = minimal
    ? {
        background: "transparent",
        border: "1px solid transparent",
        color: isLightSurface ? "#0F172A" : "#F8FAFC",
      }
    : {
        background: isLightSurface
          ? "linear-gradient(180deg, rgba(255,255,255,0.88) 0%, rgba(244,247,252,0.82) 100%)"
          : "linear-gradient(180deg, rgba(30,38,54,0.86) 0%, rgba(20,26,38,0.84) 100%)",
        border: isLightSurface ? "1px solid rgba(15,23,42,0.12)" : "1px solid rgba(248,250,252,0.14)",
        boxShadow: isLightSurface
          ? "inset 0 1px 0 rgba(255,255,255,0.85), 0 1px 3px rgba(15,23,42,0.06)"
          : "inset 0 1px 0 rgba(255,255,255,0.08), 0 2px 6px rgba(0,0,0,0.28)",
        color: isLightSurface ? "#0F172A" : "#F8FAFC",
      };

  return (
    <div
      data-testid="taskbar-capsule-preview"
      className="inline-flex h-[34px] items-center rounded-[10px] px-2.5 backdrop-blur-md transition-all duration-200 select-none"
      style={capsuleStyle}
    >
      <div className="flex min-w-[84px] flex-col justify-center gap-[1px] text-[10.5px] font-semibold leading-[13px] tabular-nums">
        <div className="flex items-center justify-between gap-2">
          <ArrowUp size={10} strokeWidth={2.6} style={{ color: isLightSurface ? "#4F46E5" : "#818CF8" }} />
          <span>{up}</span>
        </div>
        <div className="flex items-center justify-between gap-2">
          <ArrowDown size={10} strokeWidth={2.6} style={{ color: isLightSurface ? "#059669" : "#34D399" }} />
          <span>{down}</span>
        </div>
      </div>

      {trio && (
        <>
          <div
            className="mx-2.5 h-5 w-px shrink-0"
            style={{ backgroundColor: isLightSurface ? "rgba(15,23,42,0.12)" : "rgba(248,250,252,0.14)" }}
          />
          <div className="flex min-w-[88px] flex-col justify-center gap-[2px] text-[10px] font-semibold leading-[12px] tabular-nums">
            <div className="flex items-center gap-1.5">
              <span className="w-[24px] text-[9.5px]" style={{ color: isLightSurface ? "#64748B" : "#94A3B8" }}>
                CPU
              </span>
              <div
                className="h-[3px] flex-1 overflow-hidden rounded-full"
                style={{ backgroundColor: isLightSurface ? "rgba(15,23,42,0.10)" : "rgba(248,250,252,0.14)" }}
              >
                <div className="h-full rounded-full transition-all duration-300" style={{ width: `${Math.max(4, cpu)}%`, backgroundColor: barTone(cpu) }} />
              </div>
              <span className="w-[26px] text-right">{cpu}%</span>
            </div>
            <div className="flex items-center gap-1.5">
              <span className="w-[24px] text-[9.5px]" style={{ color: isLightSurface ? "#64748B" : "#94A3B8" }}>
                RAM
              </span>
              <div
                className="h-[3px] flex-1 overflow-hidden rounded-full"
                style={{ backgroundColor: isLightSurface ? "rgba(15,23,42,0.10)" : "rgba(248,250,252,0.14)" }}
              >
                <div className="h-full rounded-full transition-all duration-300" style={{ width: `${Math.max(4, mem)}%`, backgroundColor: barTone(mem) }} />
              </div>
              <span className="w-[26px] text-right">{mem}%</span>
            </div>
          </div>
        </>
      )}
    </div>
  );
};

export const TaskbarPreviewStage: React.FC<TaskbarPreviewStageProps> = ({
  config,
  sample,
  previewLight,
  onTogglePreviewLight,
}) => {
  const effectiveCapsuleLight =
    config.theme === "light" ? true : config.theme === "dark" ? false : previewLight;

  const wallpaperBg = previewLight
    ? "radial-gradient(120% 100% at 15% 0%, #E0ECFF 0%, #EFF4FC 48%, #F8FAFC 100%)"
    : "radial-gradient(120% 100% at 15% 0%, #1E293B 0%, #111827 55%, #0B1120 100%)";

  const taskbarBg = previewLight
    ? "rgba(243, 246, 252, 0.86)"
    : "rgba(17, 23, 35, 0.88)";

  const taskbarBorder = previewLight
    ? "rgba(15, 23, 42, 0.08)"
    : "rgba(248, 250, 252, 0.10)";

  const previewOffsetPx = Math.min(84, Math.max(8, Math.round(config.offsetX * 0.4)));

  return (
    <div
      className="relative shrink-0 overflow-hidden rounded-[14px] transition-colors duration-200"
      style={{
        background: wallpaperBg,
        border: "1px solid var(--mote-border)",
      }}
    >
      {/* 顶部模拟背景条与浅/深任务栏预览切换 */}
      <div className="flex items-center justify-between px-4 pt-3 pb-5">
        <div className="flex flex-col gap-0.5">
          <span
            className="text-[11px] font-semibold"
            style={{ color: previewLight ? "#334155" : "#CBD5E1" }}
          >
            Windows 11 任务栏实时预览
          </span>
          <span
            className="text-[10.5px]"
            style={{ color: previewLight ? "#64748B" : "#94A3B8" }}
          >
            原生独立 Win32 透明层 · 零 Explorer 注入 · 免疫系统更新失效
          </span>
        </div>

        <div
          className="inline-flex h-7 items-center gap-0.5 rounded-[8px] p-0.5 text-[11px]"
          style={{
            backgroundColor: previewLight ? "rgba(255,255,255,0.72)" : "rgba(15,23,42,0.55)",
            border: `1px solid ${taskbarBorder}`,
          }}
        >
          <button
            type="button"
            onClick={() => onTogglePreviewLight(true)}
            className="inline-flex h-6 items-center gap-1 rounded-[6px] px-2 font-medium cursor-pointer transition-colors"
            style={{
              backgroundColor: previewLight ? "#FFFFFF" : "transparent",
              color: previewLight ? "#0F172A" : "#94A3B8",
            }}
          >
            <Sun size={11} />
            浅色栏
          </button>
          <button
            type="button"
            onClick={() => onTogglePreviewLight(false)}
            className="inline-flex h-6 items-center gap-1 rounded-[6px] px-2 font-medium cursor-pointer transition-colors"
            style={{
              backgroundColor: !previewLight ? "#1E293B" : "transparent",
              color: !previewLight ? "#F8FAFC" : "#64748B",
            }}
          >
            <Moon size={11} />
            深色栏
          </button>
        </div>
      </div>

      {/* 自由悬浮模式示意区域 */}
      {config.dock === "floating" && (
        <div className="flex justify-end px-6 pb-3">
          <div className="relative">
            <CapsulePreview config={config} sample={sample} isLightSurface={effectiveCapsuleLight} />
          </div>
        </div>
      )}

      {/* 仿真 Windows 11 底部任务栏 */}
      <div
        className="relative flex h-[48px] w-full items-center justify-between px-3 backdrop-blur-xl"
        style={{
          backgroundColor: taskbarBg,
          borderTop: `1px solid ${taskbarBorder}`,
        }}
      >
        {/* 左侧区（默认左下角停靠） */}
        <div className="flex min-w-0 flex-1 items-center" style={{ paddingLeft: config.dock === "left" ? `${previewOffsetPx}px` : "0px" }}>
          {config.dock === "left" && (
            <CapsulePreview config={config} sample={sample} isLightSurface={effectiveCapsuleLight} />
          )}
        </div>

        {/* 中间居中图标模拟 */}
        <div className="hidden items-center gap-2 sm:flex">
          {["#2563EB", "#6366F1", "#0EA5E9", "#10B981"].map((c, idx) => (
            <div
              key={c}
              className="flex h-7 w-7 items-center justify-center rounded-[7px]"
              style={{
                backgroundColor: previewLight ? "rgba(255,255,255,0.68)" : "rgba(255,255,255,0.08)",
                border: `1px solid ${taskbarBorder}`,
              }}
            >
              <span
                className="h-3.5 w-3.5 rounded-[4px]"
                style={{ backgroundColor: c, opacity: idx === 0 ? 0.92 : 0.72 }}
              />
            </div>
          ))}
        </div>

        {/* 右侧系统托盘模拟 */}
        <div className="flex flex-1 items-center justify-end gap-2.5">
          {config.dock === "tray-left" && (
            <div style={{ marginRight: `${Math.min(28, Math.round(config.offsetX * 0.25))}px` }}>
              <CapsulePreview config={config} sample={sample} isLightSurface={effectiveCapsuleLight} />
            </div>
          )}
          <div
            className="flex items-center gap-2 text-[10.5px] tabular-nums"
            style={{ color: previewLight ? "#334155" : "#CBD5E1" }}
          >
            <Wifi size={12} />
            <Volume2 size={12} />
            <div className="flex flex-col items-end leading-[12px]">
              <span className="font-medium">22:30</span>
              <span className="text-[9.5px] opacity-75">2026/12/5</span>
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
  const maxVal = Math.max(
    64 * 1024,
    ...points.map((p) => Math.max(p.uploadBps || 0, p.downloadBps || 0)),
  );

  const buildPath = (selector: (s: SystemMetricsSample) => number) => {
    if (points.length === 0) return { line: "", area: "" };
    const step = width / Math.max(1, points.length - 1);
    const coords = points.map((p, idx) => {
      const x = idx * step;
      const ratio = Math.min(1, Math.max(0, selector(p) / maxVal));
      const y = height - 6 - ratio * (height - 14);
      return [x, y] as const;
    });
    const line = coords
      .map(([x, y], i) => `${i === 0 ? "M" : "L"}${x.toFixed(1)},${y.toFixed(1)}`)
      .join(" ");
    const area = `${line} L${width},${height} L0,${height} Z`;
    return { line, area };
  };

  const down = buildPath((s) => s.downloadBps || 0);
  const up = buildPath((s) => s.uploadBps || 0);

  return (
    <svg
      viewBox={`0 0 ${width} ${height}`}
      className="h-[84px] w-full overflow-visible"
      preserveAspectRatio="none"
      aria-label="实时网络吞吐波形"
    >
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
        <line
          key={r}
          x1={0}
          x2={width}
          y1={height * r}
          y2={height * r}
          stroke="var(--mote-border)"
          strokeDasharray="3 4"
          strokeWidth="1"
        />
      ))}
      {down.area && <path d={down.area} fill="url(#mote-down-grad)" />}
      {up.area && <path d={up.area} fill="url(#mote-up-grad)" />}
      {down.line && <path d={down.line} fill="none" stroke="#10B981" strokeWidth="1.8" strokeLinejoin="round" />}
      {up.line && <path d={up.line} fill="none" stroke="#6366F1" strokeWidth="1.6" strokeLinejoin="round" />}
    </svg>
  );
};
