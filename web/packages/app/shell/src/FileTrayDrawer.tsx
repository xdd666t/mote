import React, { useEffect, useMemo, useState } from "react";
import { createPortal } from "react-dom";
import {
  ArrowRight,
  FileArchive,
  FileText,
  Film,
  FolderOpen,
  Image as ImageIcon,
  Inbox,
  Plus,
  Trash2,
  X,
} from "lucide-react";
import { classifyFileExt, formatBytes, type LocalFileRef } from "@mote/core-foundation";
import { getFileTrayTargets, type MainRouteId } from "@mote/core-navigation";
import { MoteBadge, MoteButton, MoteIconButton } from "@mote/core-design-system";

function fileKindIcon(ext: string): React.ReactNode {
  const kind = classifyFileExt(ext);
  if (kind === "image") return <ImageIcon size={14} style={{ color: "var(--mote-purple)" }} />;
  if (kind === "pdf" || kind === "office") return <FileText size={14} style={{ color: "var(--mote-success)" }} />;
  if (kind === "video" || kind === "audio") return <Film size={14} style={{ color: "var(--mote-warning)" }} />;
  if (kind === "archive") return <FileArchive size={14} style={{ color: "var(--mote-accent)" }} />;
  return <Inbox size={14} style={{ color: "var(--mote-text-tertiary)" }} />;
}

export const FileTrayDrawer: React.FC<{
  readonly open: boolean;
  readonly files: readonly LocalFileRef[];
  readonly onClose: () => void;
  readonly onPickFiles: () => void;
  readonly onRemove: (token: string) => void;
  readonly onClear: () => void;
  readonly onOpenPath: (path: string) => void;
  readonly onRelay: (targetRoute: MainRouteId, files: readonly LocalFileRef[], subTab?: string) => void;
}> = ({ open, files, onClose, onPickFiles, onRemove, onClear, onOpenPath, onRelay }) => {
  const [selectedTokens, setSelectedTokens] = useState<Set<string>>(() => new Set());

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, onClose]);

  const validSelectedCount = useMemo(() => {
    if (selectedTokens.size === 0) return 0;
    let count = 0;
    for (const f of files) {
      if (selectedTokens.has(f.token)) count += 1;
    }
    return count;
  }, [files, selectedTokens]);

  const activeBatch = useMemo(() => {
    if (validSelectedCount === 0) return files;
    return files.filter((f) => selectedTokens.has(f.token));
  }, [files, selectedTokens, validSelectedCount]);

  const targets = useMemo(() => getFileTrayTargets(activeBatch), [activeBatch]);

  if (!open || typeof document === "undefined") return null;

  const toggleSelect = (token: string) => {
    setSelectedTokens((prev) => {
      const next = new Set(prev);
      if (next.has(token)) next.delete(token);
      else next.add(token);
      return next;
    });
  };

  return createPortal(
    <div
      role="dialog"
      aria-modal="true"
      aria-label="跨工坊文件暂存箱"
      className="mote-animate-fade fixed inset-0 z-[940] flex justify-end"
      style={{ backgroundColor: "rgba(14, 18, 27, 0.44)" }}
      onMouseDown={onClose}
    >
      <div
        className="mote-animate-drawer flex h-full w-full max-w-[440px] flex-col"
        style={{
          backgroundColor: "var(--mote-surface)",
          borderLeft: "1px solid var(--mote-border)",
          boxShadow: "var(--mote-shadow-float)",
        }}
        onMouseDown={(e) => e.stopPropagation()}
      >
        <div
          className="flex items-center justify-between px-4 py-3"
          style={{ borderBottom: "1px solid var(--mote-border)" }}
        >
          <div className="flex items-center gap-2">
            <Inbox size={16} style={{ color: "var(--mote-accent)" }} />
            <span className="text-[14px] font-semibold">文件暂存箱 (File Tray)</span>
            <MoteBadge tone="accent">{files.length}</MoteBadge>
          </div>
          <div className="flex items-center gap-1">
            <MoteButton size="sm" variant="secondary" icon={<Plus size={12} />} onClick={onPickFiles}>
              添加
            </MoteButton>
            {files.length > 0 && (
              <MoteIconButton
                size="sm"
                variant="danger"
                title="清空暂存箱"
                onClick={() => {
                  setSelectedTokens(new Set());
                  onClear();
                }}
              >
                <Trash2 size={13} />
              </MoteIconButton>
            )}
            <MoteIconButton size="sm" title="关闭" onClick={onClose}>
              <X size={15} />
            </MoteIconButton>
          </div>
        </div>

        <div className="min-h-0 flex-1 overflow-y-auto p-3">
          {files.length === 0 ? (
            <div
              className="flex h-full flex-col items-center justify-center gap-2.5 rounded-[12px] p-6 text-center"
              style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px dashed var(--mote-border-strong)" }}
            >
              <Inbox size={26} style={{ color: "var(--mote-text-tertiary)" }} />
              <div className="text-xs font-semibold">暂存箱为空</div>
              <p className="max-w-[260px] text-[11px] leading-5" style={{ color: "var(--mote-text-tertiary)" }}>
                拖入任意文件至窗口，或在任意工坊点击「存入暂存箱」，即可跨工坊无缝接力处理。
              </p>
              <MoteButton size="sm" variant="primary" icon={<Plus size={12} />} onClick={onPickFiles}>
                选取本地文件
              </MoteButton>
            </div>
          ) : (
            <div className="flex flex-col gap-1.5">
              {files.map((item) => {
                const checked = selectedTokens.has(item.token);
                return (
                  <div
                    key={item.token}
                    onClick={() => toggleSelect(item.token)}
                    className="flex items-center gap-2.5 rounded-[10px] px-3 py-2 cursor-pointer transition-colors"
                    style={{
                      backgroundColor: checked ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                      border: checked ? "1px solid var(--mote-accent-ring)" : "1px solid transparent",
                    }}
                  >
                    <span className="shrink-0">{fileKindIcon(item.ext || item.name)}</span>
                    <div className="min-w-0 flex-1">
                      <div className="truncate text-xs font-medium" title={item.path}>
                        {item.name}
                      </div>
                      <div className="mt-0.5 flex items-center gap-2 font-mono text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                        <span>{formatBytes(item.sizeBytes)}</span>
                        {item.sourceLabel && <span>· {item.sourceLabel}</span>}
                      </div>
                    </div>
                    <div className="flex items-center gap-0.5 shrink-0" onClick={(e) => e.stopPropagation()}>
                      <MoteIconButton size="sm" variant="ghost" title="定位目录" onClick={() => onOpenPath(item.path)}>
                        <FolderOpen size={12} />
                      </MoteIconButton>
                      <MoteIconButton
                        size="sm"
                        variant="ghost"
                        title="移出暂存箱"
                        onClick={() => {
                          setSelectedTokens((prev) => {
                            if (!prev.has(item.token)) return prev;
                            const next = new Set(prev);
                            next.delete(item.token);
                            return next;
                          });
                          onRemove(item.token);
                        }}
                      >
                        <X size={12} />
                      </MoteIconButton>
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </div>

        {files.length > 0 && (
          <div
            className="flex flex-col gap-2 px-4 py-3"
            style={{ borderTop: "1px solid var(--mote-border)", backgroundColor: "var(--mote-app-bg)" }}
          >
            <div className="flex items-center justify-between text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
              <span>
                {validSelectedCount > 0
                  ? `将已勾选的 ${activeBatch.length} 项接力送往：`
                  : `将全部 ${activeBatch.length} 项接力送往：`}
              </span>
              {validSelectedCount > 0 && (
                <button
                  type="button"
                  onClick={() => setSelectedTokens(new Set())}
                  className="cursor-pointer font-medium"
                  style={{ color: "var(--mote-accent)" }}
                >
                  取消勾选
                </button>
              )}
            </div>
            <div className="flex flex-wrap gap-1.5">
              {targets.map((t) => (
                <MoteButton
                  key={`${t.route}-${t.subTab ?? ""}`}
                  size="sm"
                  variant="primary"
                  icon={<ArrowRight size={12} />}
                  onClick={() => {
                    onRelay(t.route, activeBatch, t.subTab);
                    onClose();
                  }}
                >
                  {t.label}
                </MoteButton>
              ))}
            </div>
          </div>
        )}
      </div>
    </div>,
    document.body,
  );
};
