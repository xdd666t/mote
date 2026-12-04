import React, { useEffect, useRef } from "react";
import { createPortal } from "react-dom";
import { SmartDialog } from "fe-smart-dialog/react";
import { X } from "lucide-react";
import { MoteButton } from "./controls";

/**
 * 全局轻提示胶囊，供 SmartDialogProvider.toastBuilder 统一渲染。
 */
export const MoteToast: React.FC<{ readonly message: unknown }> = ({ message }) => {
  const text = typeof message === "string" ? message : message == null ? "" : String(message);
  return (
    <div
      role="status"
      aria-live="polite"
      data-testid="mote-toast"
      className="mote-animate-panel pointer-events-none mx-6 mb-12 max-w-[min(460px,88vw)] rounded-full px-5 py-2.5 text-center text-[13px] font-medium shadow-lg"
      style={{
        backgroundColor: "var(--mote-surface)",
        color: "var(--mote-text-primary)",
        border: "1px solid var(--mote-border-strong)",
      }}
    >
      {text}
    </div>
  );
};

export function showMoteToast(message: string): void {
  void SmartDialog.showToast(message);
}

/**
 * 顶层独立 Portal 弹窗容器：分档定高、240ms 平滑过渡、Esc 退栈、200ms 遮罩点击节流、不波及底页布局。
 */
export const MoteDialogFrame: React.FC<{
  readonly open: boolean;
  readonly onClose: () => void;
  readonly title: string;
  readonly subtitle?: string;
  readonly size?: "sm" | "md" | "lg";
  readonly fixedHeight?: string;
  readonly footer?: React.ReactNode;
  readonly children: React.ReactNode;
}> = ({ open, onClose, title, subtitle, size = "md", fixedHeight, footer, children }) => {
  const layerRef = useRef<HTMLDivElement | null>(null);
  const openedAtRef = useRef<number>(0);

  useEffect(() => {
    if (!open) return;
    openedAtRef.current = Date.now();
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.stopPropagation();
        onClose();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [open, onClose]);

  if (!open || typeof document === "undefined") return null;

  const maxW = size === "sm" ? "440px" : size === "lg" ? "760px" : "580px";

  return createPortal(
    <div
      ref={layerRef}
      role="dialog"
      aria-modal="true"
      aria-label={title}
      className="mote-animate-fade fixed inset-0 z-[900] flex items-center justify-center p-4"
      style={{ backgroundColor: "rgba(14, 18, 27, 0.52)" }}
      onMouseDown={(e) => {
        if (e.target !== layerRef.current) return;
        // 200ms 节流防双击穿透误关
        if (Date.now() - openedAtRef.current < 200) return;
        e.stopPropagation();
        onClose();
      }}
    >
      <div
        className="mote-animate-panel flex w-full flex-col overflow-hidden rounded-[16px]"
        style={{
          maxWidth: `min(${maxW}, 94vw)`,
          height: fixedHeight,
          maxHeight: "min(680px, 88vh)",
          backgroundColor: "var(--mote-surface)",
          border: "1px solid var(--mote-border)",
          boxShadow: "var(--mote-shadow-float)",
        }}
        onMouseDown={(e) => e.stopPropagation()}
      >
        <div
          className="flex items-center justify-between gap-3 px-5 py-3.5 shrink-0"
          style={{ borderBottom: "1px solid var(--mote-border)" }}
        >
          <div className="min-w-0">
            <h2 className="truncate text-[15px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
              {title}
            </h2>
            {subtitle && (
              <p className="mt-0.5 truncate text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
                {subtitle}
              </p>
            )}
          </div>
          <button
            type="button"
            aria-label="关闭弹窗"
            onClick={onClose}
            className="h-8 w-8 inline-flex items-center justify-center rounded-[8px] shrink-0 cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
            style={{ color: "var(--mote-text-secondary)" }}
          >
            <X size={16} />
          </button>
        </div>
        <div className="flex-1 overflow-y-auto px-5 py-4">{children}</div>
        {footer && (
          <div
            className="flex items-center justify-end gap-2 px-5 py-3 shrink-0"
            style={{
              borderTop: "1px solid var(--mote-border)",
              backgroundColor: "var(--mote-app-bg)",
            }}
          >
            {footer}
          </div>
        )}
      </div>
    </div>,
    document.body,
  );
};

export const MoteConfirmDialog: React.FC<{
  readonly open: boolean;
  readonly title: string;
  readonly description: string;
  readonly confirmLabel?: string;
  readonly danger?: boolean;
  readonly onCancel: () => void;
  readonly onConfirm: () => void;
}> = ({ open, title, description, confirmLabel = "确认", danger = false, onCancel, onConfirm }) => (
  <MoteDialogFrame
    open={open}
    onClose={onCancel}
    title={title}
    size="sm"
    footer={
      <>
        <MoteButton variant="secondary" onClick={onCancel}>
          取消
        </MoteButton>
        <MoteButton variant={danger ? "danger" : "primary"} onClick={onConfirm}>
          {confirmLabel}
        </MoteButton>
      </>
    }
  >
    <p className="text-[13px] leading-6" style={{ color: "var(--mote-text-secondary)" }}>
      {description}
    </p>
  </MoteDialogFrame>
);
