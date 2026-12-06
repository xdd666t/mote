import React from "react";
import { createPortal } from "react-dom";
import { ArrowRight, FileUp, Loader2, ShieldCheck, X } from "lucide-react";
import { formatBytes, type LocalFileRef } from "@mote/core-foundation";
import { analyzeDroppedFiles, useFeatureRegistryRevision, type DropActionSuggestion } from "@mote/core-navigation";
import { MoteBadge, MoteButton } from "@mote/core-design-system";

export const GlobalDropOverlay: React.FC<{
  readonly dragActive: boolean;
  readonly staging: boolean;
  readonly droppedFiles: readonly LocalFileRef[];
  readonly onClear: () => void;
  readonly onPickAction: (action: DropActionSuggestion, files: readonly LocalFileRef[]) => void;
}> = ({ dragActive, staging, droppedFiles, onClear, onPickAction }) => {
  useFeatureRegistryRevision();
  if (typeof document === "undefined") return null;
  if (!dragActive && !staging && droppedFiles.length === 0) return null;

  if (dragActive || staging) {
    return createPortal(
      <div
        data-testid="global-drag-overlay"
        className="pointer-events-none fixed inset-0 z-[950] flex items-center justify-center p-6"
        style={{ backgroundColor: "rgba(14, 18, 27, 0.56)", backdropFilter: "blur(6px)" }}
      >
        <div
          className="mote-animate-panel flex flex-col items-center gap-3 rounded-[16px] px-12 py-10 text-center"
          style={{
            backgroundColor: "var(--mote-surface)",
            border: "2px dashed var(--mote-accent)",
          }}
        >
          <div
            className="flex h-14 w-14 items-center justify-center rounded-2xl"
            style={{ backgroundColor: "var(--mote-accent-soft)", color: "var(--mote-accent)" }}
          >
            {staging ? <Loader2 size={28} className="animate-spin" /> : <FileUp size={28} strokeWidth={1.8} />}
          </div>
          <div className="text-[16px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
            {staging ? "正在安全暂存到本地文件总线..." : "松手即投入 Mote 万能本地处理台"}
          </div>
          <div className="flex items-center gap-1.5 text-xs" style={{ color: "var(--mote-text-secondary)" }}>
            <ShieldCheck size={14} />
            100% 本机磁盘流式暂存并自动装入目标工坊队列，绝不上传云端
          </div>
        </div>
      </div>,
      document.body,
    );
  }

  const analysis = analyzeDroppedFiles(droppedFiles.map((f) => f.name));
  const totalBytes = droppedFiles.reduce((acc, f) => acc + f.sizeBytes, 0);

  return createPortal(
    <div
      role="dialog"
      aria-modal="true"
      aria-label="万能文件投递路由"
      className="mote-animate-fade fixed inset-0 z-[950] flex items-center justify-center p-4"
      style={{ backgroundColor: "rgba(14, 18, 27, 0.52)" }}
      onMouseDown={onClear}
    >
      <div
        className="mote-animate-panel w-full max-w-[560px] overflow-hidden rounded-[12px] shadow-2xl"
        style={{
          backgroundColor: "var(--mote-surface)",
          border: "1px solid var(--mote-border)",
        }}
        onMouseDown={(e) => e.stopPropagation()}
      >
        <div
          className="flex items-center justify-between px-5 py-3.5"
          style={{ borderBottom: "1px solid var(--mote-border)" }}
        >
          <div className="min-w-0">
            <div className="flex items-center gap-2 text-[15px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
              <span>已装载 {analysis.summary}</span>
              <span className="font-mono text-xs font-normal" style={{ color: "var(--mote-text-tertiary)" }}>
                {formatBytes(totalBytes)}
              </span>
            </div>
            <div className="mt-0.5 truncate text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
              {droppedFiles.slice(0, 3).map((f) => f.name).join("、")}
              {droppedFiles.length > 3 ? ` 等 ${droppedFiles.length} 项` : ""}
            </div>
          </div>
          <button
            type="button"
            aria-label="关闭投递面板"
            onClick={onClear}
            className="inline-flex h-8 w-8 items-center justify-center rounded-[8px] cursor-pointer hover:bg-[var(--mote-surface-subtle)]"
            style={{ color: "var(--mote-text-secondary)" }}
          >
            <X size={16} />
          </button>
        </div>

        <div className="flex flex-col gap-2 p-4">
          {analysis.suggestions.map((item) => (
            <button
              key={item.id}
              type="button"
              onClick={() => onPickAction(item, droppedFiles)}
              className="mote-focus-ring group flex w-full items-center justify-between gap-3 rounded-[10px] px-3.5 py-3 text-left cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
              style={{ border: "1px solid var(--mote-border)" }}
            >
              <div className="min-w-0 flex-1">
                <div className="flex items-center gap-2">
                  <span className="truncate text-[13px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                    {item.title}
                  </span>
                  <MoteBadge tone="accent">{item.badge}</MoteBadge>
                </div>
                <div className="mt-1 truncate text-xs" style={{ color: "var(--mote-text-secondary)" }}>
                  {item.subtitle}
                </div>
              </div>
              <ArrowRight
                size={15}
                className="shrink-0 transition-transform group-hover:translate-x-0.5"
                style={{ color: "var(--mote-text-tertiary)" }}
              />
            </button>
          ))}
        </div>

        <div
          className="flex items-center justify-between px-5 py-2.5 text-xs"
          style={{
            borderTop: "1px solid var(--mote-border)",
            backgroundColor: "var(--mote-app-bg)",
            color: "var(--mote-text-tertiary)",
          }}
        >
          <span>文件已同步加入左侧「文件暂存箱」，随时可跨工坊接力</span>
          <MoteButton size="sm" variant="ghost" onClick={onClear}>
            仅留在暂存箱
          </MoteButton>
        </div>
      </div>
    </div>,
    document.body,
  );
};
