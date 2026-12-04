import React from 'react';
import { createPortal } from 'react-dom';
import { AlertCircle, AlertTriangle, CheckCircle2, Info, X } from 'lucide-react';
import { cn } from '../utils/cn';
import { OVERLAY_Z } from './overlayLayers';

export interface ToastAction {
  label: string;
  onClick: () => void;
}

export interface ToastItem {
  id: string;
  type: 'info' | 'success' | 'warning' | 'error';
  text: string;
  action?: ToastAction;
}

export interface ToastViewportProps {
  toasts: readonly ToastItem[];
  onDismiss: (id: string) => void;
}

export const ToastViewport: React.FC<ToastViewportProps> = ({ toasts, onDismiss }) => {
  if (toasts.length === 0) return null;

  const viewport = (
    <div
      role="status"
      aria-live="polite"
      data-testid="toast-viewport"
      className={cn(
        'pointer-events-none fixed left-1/2 top-[58px] flex max-w-[min(92vw,520px)] -translate-x-1/2 flex-col items-center gap-2',
        OVERLAY_Z.toast
      )}
    >
      {toasts.map((toast) => (
        <div
          key={toast.id}
          className={cn(
            'nm-animate-modal pointer-events-auto flex max-w-full items-center gap-2 rounded-xl border bg-surface px-3.5 py-2.5 text-xs font-medium shadow-popover',
            toast.type === 'error'
              ? 'border-danger/30 text-danger'
              : toast.type === 'warning'
                ? 'border-amber-400/40 text-amber-700 dark:text-amber-300'
                : toast.type === 'success'
                  ? 'border-emerald-400/40 text-ink'
                  : 'border-line text-ink'
          )}
        >
          {toast.type === 'success' && (
            <CheckCircle2 className="h-4 w-4 shrink-0 text-emerald-600 dark:text-emerald-400" />
          )}
          {toast.type === 'error' && <AlertCircle className="h-4 w-4 shrink-0 text-danger" />}
          {toast.type === 'warning' && <AlertTriangle className="h-4 w-4 shrink-0 text-warning" />}
          {toast.type === 'info' && <Info className="h-4 w-4 shrink-0 text-accent-ink" />}
          <span className="min-w-0 [overflow-wrap:anywhere] line-clamp-2">{toast.text}</span>
          {toast.action && (
            <button
              type="button"
              data-testid="toast-action-btn"
              onClick={() => {
                toast.action?.onClick();
                onDismiss(toast.id);
              }}
              className="ml-1 shrink-0 whitespace-nowrap rounded-md bg-accent px-2 py-0.5 text-2xs font-semibold text-accent-contrast transition hover:brightness-110 active:scale-95"
            >
              {toast.action.label}
            </button>
          )}
          <button
            type="button"
            onClick={() => onDismiss(toast.id)}
            aria-label="关闭提示"
            className="ml-1 shrink-0 text-ink-subtle hover:text-ink"
          >
            <X className="h-3.5 w-3.5" />
          </button>
        </div>
      ))}
    </div>
  );

  if (typeof document === 'undefined' || !document.body) return viewport;
  return createPortal(viewport, document.body);
};
