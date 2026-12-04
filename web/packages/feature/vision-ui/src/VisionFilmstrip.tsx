import React from "react";
import { ClipboardPaste, ImagePlus, Trash2, X } from "lucide-react";
import { formatBytes } from "@mote/core-foundation";
import { MoteButton, MoteIconButton } from "@mote/core-design-system";
import type { VisionImageItem } from "./visionTypes";

/**
 * 多图底片队列条：支持本地多选、拖入、Ctrl+V 剪贴板粘贴与单图快速切换。
 */
export const VisionFilmstrip: React.FC<{
  readonly items: readonly VisionImageItem[];
  readonly activeId: string | null;
  readonly onSelect: (id: string) => void;
  readonly onRemove: (id: string) => void;
  readonly onClear: () => void;
  readonly onPickNative: () => void;
}> = ({ items, activeId, onSelect, onRemove, onClear, onPickNative }) => {
  return (
    <div
      className="flex shrink-0 items-center gap-2 overflow-x-auto px-4 py-2"
      style={{
        backgroundColor: "var(--mote-surface)",
        borderBottom: "1px solid var(--mote-border)",
      }}
    >
      <MoteButton
        variant="primary"
        size="sm"
        icon={<ImagePlus size={13} />}
        onClick={onPickNative}
        className="shrink-0"
      >
        添加图片{items.length > 0 ? ` (${items.length})` : ""}
      </MoteButton>

      {items.length === 0 ? (
        <div className="flex items-center gap-2 text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
          <ClipboardPaste size={13} />
          <span>支持多选本地图片、直接拖拽到窗口，或按 Ctrl+V 粘贴截图立即进入处理</span>
        </div>
      ) : (
        <>
          <div className="flex min-w-0 flex-1 items-center gap-1.5 overflow-x-auto py-0.5">
            {items.map((item) => {
              const active = item.id === activeId;
              return (
                <div
                  key={item.id}
                  onClick={() => onSelect(item.id)}
                  className="group relative flex shrink-0 cursor-pointer items-center gap-2 rounded-[10px] py-1 pl-1.5 pr-6 transition-colors"
                  style={{
                    backgroundColor: active ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                    border: active ? "1px solid var(--mote-accent-ring)" : "1px solid var(--mote-border)",
                  }}
                >
                  <img
                    src={item.previewUrl}
                    alt={item.name}
                    className="h-8 w-8 rounded-[6px] object-cover"
                    style={{ backgroundColor: "var(--mote-app-bg)" }}
                  />
                  <div className="flex max-w-[112px] flex-col">
                    <span className="truncate text-[11px] font-medium" style={{ color: "var(--mote-text-primary)" }}>
                      {item.name}
                    </span>
                    <span className="font-mono text-[10px] tabular-nums" style={{ color: "var(--mote-text-tertiary)" }}>
                      {item.width}×{item.height} · {formatBytes(item.sizeBytes)}
                    </span>
                  </div>
                  <button
                    type="button"
                    aria-label={`移除 ${item.name}`}
                    onClick={(e) => {
                      e.stopPropagation();
                      onRemove(item.id);
                    }}
                    className="absolute right-1 top-1 flex h-4 w-4 items-center justify-center rounded-full opacity-0 transition-opacity group-hover:opacity-100 cursor-pointer"
                    style={{
                      backgroundColor: "var(--mote-surface)",
                      color: "var(--mote-text-secondary)",
                    }}
                  >
                    <X size={10} />
                  </button>
                </div>
              );
            })}
          </div>
          <MoteIconButton size="sm" title="清空队列" aria-label="清空图片队列" onClick={onClear}>
            <Trash2 size={13} />
          </MoteIconButton>
        </>
      )}
    </div>
  );
};
