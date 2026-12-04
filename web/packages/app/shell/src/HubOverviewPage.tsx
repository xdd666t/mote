import React, { useRef } from "react";
import {
  Activity,
  ArrowUpRight,
  Cpu,
  FileText,
  Film,
  Image as ImageIcon,
  Layers,
  Sparkles,
  Terminal,
  Upload,
} from "lucide-react";
import { formatBytes } from "@mote/core-foundation";
import { MainRouteIds, MoteRoutes, type MainRouteId } from "@mote/core-navigation";
import type { EngineHubSnapshot, QuotaSummary } from "@mote/domain";
import { MoteBadge, MoteToolbar } from "@mote/core-design-system";

interface WorkshopVisualMeta {
  readonly icon: React.ReactNode;
  readonly tint: string;
  readonly fg: string;
  readonly tags: readonly string[];
}

const WorkshopVisualMap: Record<MainRouteId, WorkshopVisualMeta> = {
  hub: {
    icon: <Layers size={18} strokeWidth={1.8} />,
    tint: "var(--mote-accent-soft)",
    fg: "var(--mote-accent)",
    tags: [],
  },
  aihub: {
    icon: <Sparkles size={18} strokeWidth={1.8} />,
    tint: "var(--mote-accent-soft)",
    fg: "var(--mote-accent)",
    tags: ["5h/周配额", "配置秒切", "MCP 同步"],
  },
  vision: {
    icon: <ImageIcon size={18} strokeWidth={1.8} />,
    tint: "var(--mote-purple-soft)",
    fg: "var(--mote-purple)",
    tags: ["批量压图", "GPU 4× 超分", "EXIF 抹除"],
  },
  doc: {
    icon: <FileText size={18} strokeWidth={1.8} />,
    tint: "var(--mote-success-soft)",
    fg: "var(--mote-success)",
    tags: ["PDF 编排", "离线 OCR", "格式互转"],
  },
  media: {
    icon: <Film size={18} strokeWidth={1.8} />,
    tint: "var(--mote-warning-soft)",
    fg: "var(--mote-warning)",
    tags: ["FFmpeg 快剪", "yt-dlp 下载", "离线转写"],
  },
  sysgeek: {
    icon: <Terminal size={18} strokeWidth={1.8} />,
    tint: "rgba(13, 148, 136, 0.12)",
    fg: "#0d9488",
    tags: ["端口透视", "Hosts 秒切", "扫码快传"],
  },
  engines: {
    icon: <Cpu size={18} strokeWidth={1.8} />,
    tint: "rgba(79, 70, 229, 0.12)",
    fg: "#4f46e5",
    tags: ["SHA-256 校验", "PATH 复用", "按需托管"],
  },
  settings: {
    icon: <Activity size={18} strokeWidth={1.8} />,
    tint: "var(--mote-surface-subtle)",
    fg: "var(--mote-text-secondary)",
    tags: [],
  },
};

export const HubOverviewPage: React.FC<{
  readonly enginesSnapshot: EngineHubSnapshot | null;
  readonly quotaSummary: QuotaSummary | null;
  readonly activeJobCount: number;
  readonly onNavigate: (route: MainRouteId) => void;
  readonly onOpenJobs: () => void;
  readonly onFilesPicked: (names: string[]) => void;
}> = ({
  enginesSnapshot,
  quotaSummary,
  activeJobCount,
  onNavigate,
  onOpenJobs,
  onFilesPicked,
}) => {
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const workshops = MoteRoutes.filter(
    (r) => r.id !== MainRouteIds.hub && r.id !== MainRouteIds.settings,
  );

  const countCategoryReady = (cat?: string) => {
    if (!cat || !enginesSnapshot) return { ready: 0, total: 0 };
    const matched = enginesSnapshot.engines.filter((e) => e.spec.category === cat);
    const ready = matched.filter((e) => e.status === "ready" || e.status === "builtin").length;
    return { ready, total: matched.length };
  };

  return (
    <div className="mx-auto flex w-full max-w-[1260px] flex-col gap-4 p-5">
      {/* 单行极简快速投递与态势栏：零营销大横幅，一眼直达核心工作 */}
      <MoteToolbar className="px-3.5 py-2.5">
        <div className="flex min-w-0 flex-1 items-center gap-2.5">
          <input
            ref={fileInputRef}
            type="file"
            multiple
            className="hidden"
            onChange={(e) => {
              const list = Array.from(e.target.files ?? []).map((f) => f.name);
              if (list.length > 0) onFilesPicked(list);
              e.target.value = "";
            }}
          />
          <button
            type="button"
            onClick={() => fileInputRef.current?.click()}
            className="mote-focus-ring inline-flex h-8 shrink-0 items-center gap-1.5 rounded-full px-3.5 text-xs font-medium cursor-pointer transition-all hover:brightness-95 active:scale-[0.985]"
            style={{
              backgroundColor: "var(--mote-accent)",
              color: "var(--mote-on-accent)",
            }}
          >
            <Upload size={13} />
            <span>投递本地文件</span>
          </button>
          <span className="hidden truncate text-xs sm:inline" style={{ color: "var(--mote-text-tertiary)" }}>
            拖入任意图片、PDF、音视频或压缩包至窗口即可匹配对应引擎
          </span>
        </div>

        {/* 右侧浓缩微状态芯片组 */}
        <div className="flex flex-wrap items-center gap-1.5 shrink-0">
          <button
            type="button"
            onClick={() => onNavigate(MainRouteIds.aihub)}
            className="mote-focus-ring inline-flex h-8 items-center gap-1.5 rounded-full px-3 text-xs font-medium cursor-pointer transition-colors hover:bg-[var(--mote-surface-hover)]"
            style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-primary)" }}
          >
            <Sparkles size={12} style={{ color: "var(--mote-accent)" }} />
            <span style={{ color: "var(--mote-text-secondary)" }}>AI 额度</span>
            <span className="font-mono font-semibold tabular-nums">
              {quotaSummary && quotaSummary.totalAccounts > 0
                ? `${Math.round(quotaSummary.avgWindow5hPct)}%`
                : `${quotaSummary?.detectedCliCount ?? 0} CLI`}
            </span>
          </button>

          <button
            type="button"
            onClick={() => onNavigate(MainRouteIds.engines)}
            className="mote-focus-ring inline-flex h-8 items-center gap-1.5 rounded-full px-3 text-xs font-medium cursor-pointer transition-colors hover:bg-[var(--mote-surface-hover)]"
            style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-primary)" }}
          >
            <span className="h-1.5 w-1.5 rounded-full" style={{ backgroundColor: "var(--mote-success)" }} />
            <span style={{ color: "var(--mote-text-secondary)" }}>引擎</span>
            <span className="font-mono font-semibold tabular-nums">
              {enginesSnapshot ? `${enginesSnapshot.readyCount}/${enginesSnapshot.totalCount}` : "--"}
            </span>
          </button>

          <button
            type="button"
            onClick={onOpenJobs}
            className="mote-focus-ring inline-flex h-8 items-center gap-1.5 rounded-full px-3 text-xs font-medium cursor-pointer transition-colors hover:bg-[var(--mote-surface-hover)]"
            style={{
              backgroundColor: activeJobCount > 0 ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
              color: activeJobCount > 0 ? "var(--mote-accent)" : "var(--mote-text-secondary)",
            }}
          >
            <Activity size={12} className={activeJobCount > 0 ? "animate-pulse" : ""} />
            <span>{activeJobCount > 0 ? `${activeJobCount} 运行中` : "队列空闲"}</span>
          </button>
        </div>
      </MoteToolbar>

      {/* 六大核心工坊洁净网格：一屏总览，零冗余废话 */}
      <div
        className="grid gap-3.5"
        style={{ gridTemplateColumns: "repeat(auto-fill, minmax(310px, 1fr))" }}
      >
        {workshops.map((w) => {
          const visual = WorkshopVisualMap[w.id];
          const eng = countCategoryReady(w.engineCategory);

          let statusPill: React.ReactNode = null;
          if (w.id === MainRouteIds.aihub) {
            statusPill = (
              <MoteBadge tone={quotaSummary && quotaSummary.totalAccounts > 0 ? "accent" : "neutral"}>
                {quotaSummary && quotaSummary.totalAccounts > 0
                  ? `${quotaSummary.totalAccounts} 账号`
                  : `${quotaSummary?.detectedCliCount ?? 0} CLI`}
              </MoteBadge>
            );
          } else if (w.id === MainRouteIds.engines && enginesSnapshot) {
            statusPill = (
              <MoteBadge tone="success">
                {enginesSnapshot.readyCount}/{enginesSnapshot.totalCount} · {formatBytes(enginesSnapshot.totalDiskBytes)}
              </MoteBadge>
            );
          } else if (w.engineCategory && eng.total > 0) {
            statusPill = (
              <MoteBadge tone={eng.ready > 0 ? "success" : "neutral"}>
                引擎 {eng.ready}/{eng.total}
              </MoteBadge>
            );
          }

          return (
            <button
              key={w.id}
              type="button"
              onClick={() => onNavigate(w.id)}
              className="mote-focus-ring mote-card-interactive group flex flex-col justify-between gap-4 rounded-[16px] p-5 text-left cursor-pointer"
              style={{
                backgroundColor: "var(--mote-surface)",
                border: "1px solid var(--mote-border)",
              }}
            >
              <div className="flex flex-col gap-3">
                <div className="flex items-start justify-between gap-2">
                  <div className="flex min-w-0 items-center gap-3">
                    <span
                      className="flex h-10 w-10 shrink-0 items-center justify-center rounded-[12px]"
                      style={{ backgroundColor: visual.tint, color: visual.fg }}
                    >
                      {visual.icon}
                    </span>
                    <div className="min-w-0">
                      <div className="truncate text-[15px] font-semibold tracking-tight" style={{ color: "var(--mote-text-primary)" }}>
                        {w.label}
                      </div>
                      <div className="mt-1">{statusPill}</div>
                    </div>
                  </div>
                  <span
                    className="inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-full transition-all group-hover:bg-[var(--mote-accent-soft)]"
                    style={{ color: "var(--mote-text-tertiary)" }}
                  >
                    <ArrowUpRight
                      size={15}
                      className="transition-transform group-hover:translate-x-0.5 group-hover:-translate-y-0.5 group-hover:text-[var(--mote-accent)]"
                    />
                  </span>
                </div>

                <p className="line-clamp-2 text-xs leading-5" style={{ color: "var(--mote-text-secondary)" }}>
                  {w.description}
                </p>
              </div>

              {visual.tags.length > 0 && (
                <div
                  className="flex flex-wrap items-center gap-1.5 pt-3"
                  style={{ borderTop: "1px solid var(--mote-border)" }}
                >
                  {visual.tags.map((tag) => (
                    <span
                      key={tag}
                      className="rounded-[7px] px-2 py-0.5 text-[11px] font-medium"
                      style={{
                        backgroundColor: "var(--mote-surface-subtle)",
                        color: "var(--mote-text-secondary)",
                      }}
                    >
                      {tag}
                    </span>
                  ))}
                </div>
              )}
            </button>
          );
        })}
      </div>
    </div>
  );
};
