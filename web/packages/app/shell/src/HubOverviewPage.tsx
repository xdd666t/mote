import React, { useMemo, useRef, useState } from "react";
import {
  Activity,
  ArrowRight,
  ArrowUpRight,
  ClipboardPaste,
  Copy,
  Cpu,
  FileText,
  Film,
  Image as ImageIcon,
  Inbox,
  Layers,
  Sparkles,
  Terminal,
  Trash2,
  Upload,
} from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import {
  formatBytes,
  sniffSmartText,
  type LocalFileRef,
  type SmartSniffHit,
} from "@mote/core-foundation";
import { MainRouteIds, MoteRoutes, type FileRelayPayload, type MainRouteId } from "@mote/core-navigation";
import type { EngineHubSnapshot, QuotaSummary } from "@mote/domain";
import { MoteBadge, MoteButton, MoteCard, showMoteToast } from "@mote/core-design-system";

interface WorkshopVisualMeta {
  readonly icon: React.ReactNode;
  readonly tint: string;
  readonly fg: string;
  readonly tags: readonly string[];
}

const WorkshopVisualMap: Record<MainRouteId, WorkshopVisualMeta> = {
  hub: { icon: <Layers size={18} strokeWidth={1.8} />, tint: "var(--mote-accent-soft)", fg: "var(--mote-accent)", tags: [] },
  aihub: { icon: <Sparkles size={18} strokeWidth={1.8} />, tint: "var(--mote-accent-soft)", fg: "var(--mote-accent)", tags: ["Codex", "Antigravity", "WorkBuddy 积分"] },
  vision: { icon: <ImageIcon size={18} strokeWidth={1.8} />, tint: "var(--mote-purple-soft)", fg: "var(--mote-purple)", tags: ["WASM 压缩竞技", "WebGL2 / Konva", "GPU 超分 · 搜图"] },
  doc: { icon: <FileText size={18} strokeWidth={1.8} />, tint: "var(--mote-success-soft)", fg: "var(--mote-success)", tags: ["缩略图编排", "中文骑缝章", "Word/Excel/PPT"] },
  media: { icon: <Film size={18} strokeWidth={1.8} />, tint: "var(--mote-warning-soft)", fg: "var(--mote-warning)", tags: ["时间轴快剪", "GPU 硬编", "yt-dlp / ASR"] },
  sysgeek: { icon: <Terminal size={18} strokeWidth={1.8} />, tint: "rgba(13, 148, 136, 0.12)", fg: "#0d9488", tags: ["7zz / rg", "Hosts / PATH", "CodeMirror 6"] },
  engines: { icon: <Cpu size={18} strokeWidth={1.8} />, tint: "rgba(79, 70, 229, 0.12)", fg: "#4f46e5", tags: ["SHA-256 校验", "模型托管", "PATH 复用"] },
  settings: { icon: <Activity size={18} strokeWidth={1.8} />, tint: "var(--mote-surface-subtle)", fg: "var(--mote-text-secondary)", tags: [] },
};

export const HubOverviewPage: React.FC<{
  readonly enginesSnapshot: EngineHubSnapshot | null;
  readonly quotaSummary: QuotaSummary | null;
  readonly activeJobCount: number;
  readonly fileTray: readonly LocalFileRef[];
  readonly onNavigate: (route: MainRouteId) => void;
  readonly onOpenJobs: () => void;
  readonly onOpenFileTray: () => void;
  readonly onPickNativeFiles: () => void;
  readonly onStageBrowserFiles: (files: FileList) => void;
  readonly onRelay: (payload: Omit<FileRelayPayload, "id">) => void;
}> = ({
  enginesSnapshot,
  quotaSummary,
  activeJobCount,
  fileTray,
  onNavigate,
  onOpenJobs,
  onOpenFileTray,
  onPickNativeFiles,
  onStageBrowserFiles,
  onRelay,
}) => {
  const env = useAppEnvironment();
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const [sniffInput, setSniffInput] = useState("");

  const workshops = MoteRoutes.filter((r) => r.id !== MainRouteIds.hub && r.id !== MainRouteIds.settings);
  const sniffHits = useMemo(() => sniffSmartText(sniffInput), [sniffInput]);

  const handleReadClipboard = async () => {
    try {
      let text = "";
      const res = await env.backend.call("host.readClipboard", {}).catch(() => ({ text: "" }));
      text = res.text || "";
      if (!text && navigator.clipboard?.readText) {
        text = await navigator.clipboard.readText().catch(() => "");
      }
      if (!text.trim()) {
        showMoteToast("剪贴板暂无文本内容");
        return;
      }
      setSniffInput(text);
    } catch {
      showMoteToast("请直接在下方输入框 Ctrl+V 粘贴内容");
    }
  };

  const launchHit = async (hit: SmartSniffHit) => {
    if (hit.kind === "path") {
      const refs = await env.backend.registerLocalFiles([sniffInput.trim()]).catch(() => []);
      onRelay({
        targetRoute: hit.targetRoute,
        subTab: hit.targetSubTab,
        files: refs,
        textPayload: sniffInput.trim(),
        sourceLabel: "智能嗅探",
      });
      return;
    }
    onRelay({
      targetRoute: hit.targetRoute,
      subTab: hit.targetSubTab,
      files: [],
      textPayload: sniffInput.trim(),
      sourceLabel: "智能嗅探",
    });
  };

  const countCategoryReady = (cat?: string) => {
    if (!cat || !enginesSnapshot) return { ready: 0, total: 0 };
    const matched = enginesSnapshot.engines.filter((e) => e.spec.category === cat);
    const ready = matched.filter((e) => e.status === "ready" || e.status === "builtin").length;
    return { ready, total: matched.length };
  };

  return (
    <div className="flex h-full w-full flex-col overflow-hidden">
      {/* 顶栏态势与快捷文件投递（全铺满无留白） */}
      <div
        className="flex shrink-0 flex-wrap items-center justify-between gap-2.5 px-4 py-2"
        style={{ backgroundColor: "var(--mote-surface)", borderBottom: "1px solid var(--mote-border)" }}
      >
        <div className="flex items-center gap-2">
          <input
            ref={fileInputRef}
            type="file"
            multiple
            className="hidden"
            onChange={(e) => {
              if (e.target.files?.length) onStageBrowserFiles(e.target.files);
              e.target.value = "";
            }}
          />
          <MoteButton
            variant="primary"
            size="sm"
            icon={<Upload size={13} />}
            onClick={() => {
              if (env.backend.isUsingNativeIPC()) onPickNativeFiles();
              else fileInputRef.current?.click();
            }}
          >
            投递本地文件
          </MoteButton>
          <MoteButton size="sm" variant="secondary" icon={<ClipboardPaste size={13} />} onClick={() => void handleReadClipboard()}>
            嗅探剪贴板
          </MoteButton>
          <MoteButton size="sm" variant="secondary" icon={<Inbox size={13} />} onClick={onOpenFileTray}>
            暂存箱 ({fileTray.length})
          </MoteButton>
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          <button
            type="button"
            onClick={() => onNavigate(MainRouteIds.aihub)}
            className="mote-focus-ring inline-flex h-7 items-center gap-1.5 rounded-full px-2.5 text-xs font-medium cursor-pointer transition-colors hover:bg-[var(--mote-surface-hover)]"
            style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-primary)" }}
          >
            <Sparkles size={12} style={{ color: "var(--mote-accent)" }} />
            <span style={{ color: "var(--mote-text-secondary)" }}>AI</span>
            <span className="font-mono font-semibold tabular-nums">
              {quotaSummary && quotaSummary.totalAccounts > 0
                ? `${quotaSummary.totalAccounts} 账号`
                : `${quotaSummary?.detectedClients ?? 0} 客户端`}
            </span>
          </button>

          <button
            type="button"
            onClick={() => onNavigate(MainRouteIds.engines)}
            className="mote-focus-ring inline-flex h-7 items-center gap-1.5 rounded-full px-2.5 text-xs font-medium cursor-pointer transition-colors hover:bg-[var(--mote-surface-hover)]"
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
            className="mote-focus-ring inline-flex h-7 items-center gap-1.5 rounded-full px-2.5 text-xs font-medium cursor-pointer transition-colors hover:bg-[var(--mote-surface-hover)]"
            style={{
              backgroundColor: activeJobCount > 0 ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
              color: activeJobCount > 0 ? "var(--mote-accent)" : "var(--mote-text-secondary)",
            }}
          >
            <Activity size={12} className={activeJobCount > 0 ? "animate-pulse" : ""} />
            <span>{activeJobCount > 0 ? `${activeJobCount} 运行中` : "队列空闲"}</span>
          </button>
        </div>
      </div>

      {/* 主画布：左/上智能嗅探与暂存文件 + 下/右专业工坊全铺满矩阵 */}
      <div className="min-h-0 flex-1 overflow-y-auto p-4">
        <div className="flex flex-col gap-4">
          <div className="grid gap-3.5 lg:grid-cols-12">
            {/* 智能输入与剪贴板即时嗅探 */}
            <MoteCard className="flex flex-col gap-2.5 p-3.5 lg:col-span-8">
              <div className="flex items-center justify-between gap-2">
                <div className="flex items-center gap-2 text-xs font-semibold">
                  <Sparkles size={14} style={{ color: "var(--mote-accent)" }} />
                  <span>智能内容嗅探台（粘贴链接 / JSON / JWT / Cron / 时间戳 / 本机路径即时直达）</span>
                </div>
                {sniffInput && (
                  <button
                    type="button"
                    onClick={() => setSniffInput("")}
                    className="inline-flex items-center gap-1 text-[11px] cursor-pointer"
                    style={{ color: "var(--mote-text-tertiary)" }}
                  >
                    <Trash2 size={11} /> 清空
                  </button>
                )}
              </div>

              <textarea
                value={sniffInput}
                onChange={(e) => setSniffInput(e.target.value)}
                rows={3}
                placeholder="Ctrl+V 粘贴任意视频链接、JSON、JWT、Cron、Unix 时间戳、Base64 或文件路径，也可直接把任意本地文件拖入窗口..."
                className="mote-focus-ring w-full resize-none rounded-[10px] p-2.5 font-mono text-xs leading-5 outline-none"
                style={{
                  backgroundColor: "var(--mote-surface-subtle)",
                  border: "1px solid var(--mote-border)",
                  color: "var(--mote-text-primary)",
                }}
              />

              {sniffHits.length > 0 && (
                <div className="flex flex-col gap-1.5">
                  {sniffHits.slice(0, 3).map((hit, i) => (
                    <div
                      key={hit.id}
                      className="flex flex-wrap items-center justify-between gap-2 rounded-[10px] px-3 py-2 text-xs"
                      style={{
                        backgroundColor: i === 0 ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                        border: i === 0 ? "1px solid var(--mote-accent-ring)" : "1px solid var(--mote-border)",
                      }}
                    >
                      <div className="min-w-0 flex-1">
                        <div className="flex items-center gap-2">
                          <span className="font-semibold">{hit.label}</span>
                          <MoteBadge tone="accent">{hit.confidence}%</MoteBadge>
                        </div>
                        <div className="mt-0.5 truncate font-mono text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
                          {hit.preview}
                        </div>
                      </div>
                      <div className="flex items-center gap-1.5 shrink-0">
                        {hit.copyValue && (
                          <MoteButton
                            size="sm"
                            variant="secondary"
                            icon={<Copy size={11} />}
                            onClick={() => {
                              void env.backend.call("host.writeClipboard", { text: hit.copyValue! }).catch(() => {
                                void navigator.clipboard?.writeText(hit.copyValue!);
                              });
                              showMoteToast("已复制即时解析结果");
                            }}
                          >
                            复制
                          </MoteButton>
                        )}
                        <MoteButton size="sm" variant="primary" icon={<ArrowRight size={11} />} onClick={() => void launchHit(hit)}>
                          直达工坊
                        </MoteButton>
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </MoteCard>

            {/* 最近文件暂存箱速览 */}
            <MoteCard className="flex flex-col justify-between gap-2.5 p-3.5 lg:col-span-4">
              <div className="flex items-center justify-between">
                <div className="flex items-center gap-1.5 text-xs font-semibold">
                  <Inbox size={14} style={{ color: "var(--mote-accent)" }} />
                  <span>跨工坊暂存箱</span>
                </div>
                <button
                  type="button"
                  onClick={onOpenFileTray}
                  className="text-[11px] font-medium cursor-pointer"
                  style={{ color: "var(--mote-accent)" }}
                >
                  管理全部 ({fileTray.length})
                </button>
              </div>
              {fileTray.length === 0 ? (
                <div
                  className="flex flex-1 flex-col items-center justify-center rounded-[10px] py-5 text-center text-[11px]"
                  style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-tertiary)" }}
                >
                  拖入文件或完成工坊处理后，产物自动汇总至此随时接力
                </div>
              ) : (
                <div className="flex max-h-[116px] flex-col gap-1 overflow-y-auto">
                  {fileTray.slice(0, 5).map((f) => (
                    <div
                      key={f.token}
                      className="flex items-center justify-between gap-2 rounded-[8px] px-2.5 py-1.5 text-xs"
                      style={{ backgroundColor: "var(--mote-surface-subtle)" }}
                    >
                      <span className="truncate font-mono text-[11px]">{f.name}</span>
                      <span className="shrink-0 font-mono text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                        {formatBytes(f.sizeBytes)}
                      </span>
                    </div>
                  ))}
                </div>
              )}
            </MoteCard>
          </div>

          {/* 六大专业工坊全铺满响应式网格 */}
          <div className="grid gap-3" style={{ gridTemplateColumns: "repeat(auto-fill, minmax(280px, 1fr))" }}>
            {workshops.map((w) => {
              const visual = WorkshopVisualMap[w.id];
              const eng = countCategoryReady(w.engineCategory);
              let statusPill: React.ReactNode = null;
              if (w.id === MainRouteIds.aihub) {
                statusPill = (
                  <MoteBadge tone={quotaSummary && quotaSummary.totalAccounts > 0 ? "accent" : "neutral"}>
                    {quotaSummary && quotaSummary.totalAccounts > 0
                      ? `${quotaSummary.totalAccounts} 账号`
                      : `${quotaSummary?.detectedClients ?? 0} 客户端`}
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
                  className="mote-focus-ring mote-card-interactive group flex flex-col justify-between gap-3 rounded-[14px] p-4 text-left cursor-pointer"
                  style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
                >
                  <div className="flex flex-col gap-2">
                    <div className="flex items-start justify-between gap-2">
                      <div className="flex min-w-0 items-center gap-2.5">
                        <span
                          className="flex h-9 w-9 shrink-0 items-center justify-center rounded-[10px]"
                          style={{ backgroundColor: visual.tint, color: visual.fg }}
                        >
                          {visual.icon}
                        </span>
                        <div className="min-w-0">
                          <div className="truncate text-[14px] font-semibold tracking-tight" style={{ color: "var(--mote-text-primary)" }}>
                            {w.label}
                          </div>
                          <div className="mt-0.5">{statusPill}</div>
                        </div>
                      </div>
                      <ArrowUpRight
                        size={14}
                        className="shrink-0 transition-transform group-hover:translate-x-0.5 group-hover:-translate-y-0.5"
                        style={{ color: "var(--mote-text-tertiary)" }}
                      />
                    </div>
                    <p className="line-clamp-2 text-xs leading-5" style={{ color: "var(--mote-text-secondary)" }}>
                      {w.description}
                    </p>
                  </div>
                  {visual.tags.length > 0 && (
                    <div className="flex flex-wrap items-center gap-1.5 pt-2.5" style={{ borderTop: "1px solid var(--mote-border)" }}>
                      {visual.tags.map((tag) => (
                        <span
                          key={tag}
                          className="rounded-[6px] px-2 py-0.5 text-[11px] font-medium"
                          style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-secondary)" }}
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
      </div>
    </div>
  );
};
