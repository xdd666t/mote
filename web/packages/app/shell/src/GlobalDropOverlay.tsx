import React from "react";
import { createPortal } from "react-dom";
import { ArrowRight, FileUp, ShieldCheck, X } from "lucide-react";
import { analyzeDroppedFiles, type DropActionSuggestion } from "@mote/core-navigation";
import { MoteBadge, MoteButton } from "@mote/core-design-system";

export const GlobalDropOverlay: React.FC<{
  readonly dragActive: boolean;
  readonly droppedFiles: readonly string[];
  readonly onClear: () => void;
  readonly onPickAction: (action: DropActionSuggestion) => void;
}> = ({ dragActive, droppedFiles, onClear, onPickAction }) => {
  if (typeof document === "undefined") return null;
  if (!dragActive && droppedFiles.length === 0) return null;

  if (dragActive) {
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
            <FileUp size={28} strokeWidth={1.8} />
          </div>
          <div className="text-[16px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
            松手即投入 Mote 万能本地处理台
          </div>
          <div className="flex items-center gap-1.5 text-xs" style={{ color: "var(--mote-text-secondary)" }}>
            <ShieldCheck size={14} />
            100% 本地开源引擎处理，文件绝不上传至任何第三方服务器
          </div>
        </div>
      </div>,
      document.body,
    );
  }

  const analysis = analyzeDroppedFiles(droppedFiles);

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
        className="mote-animate-panel w-full max-w-[540px] overflow-hidden rounded-[12px] shadow-2xl"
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
            <div className="text-[15px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
              已识别 {analysis.summary}
            </div>
            <div className="mt-0.5 truncate text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
              {droppedFiles.slice(0, 3).join("、")}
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
              onClick={() => onPickAction(item)}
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
          <span>所有文件仅在本机内存中处理</span>
          <MoteButton size="sm" variant="ghost" onClick={onClear}>
            取消
          </MoteButton>
        </div>
      </div>
    </div>,
    document.body,
  );
};
