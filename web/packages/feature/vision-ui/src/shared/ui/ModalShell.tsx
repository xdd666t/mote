import React, { useLayoutEffect, useRef } from 'react';
import * as Dialog from '@radix-ui/react-dialog';
import { X } from 'lucide-react';
import { useWindowEscapeBridge } from './RadixFloating';
import { useThrottledBackdropClose } from './useThrottledBackdropClose';
import { cn } from '../utils/cn';
import {
  isTopmostOverlayLayer,
  OVERLAY_RANK,
  OVERLAY_Z,
  trapFocusOnTabKeyDown,
} from './overlayLayers';

export type ModalSize = 'sm' | 'md' | 'lg' | 'xl' | 'auto';

const MODAL_SIZE_WIDTH: Record<ModalSize, string> = {
  sm: 'max-w-md',
  md: 'max-w-lg',
  lg: 'max-w-xl',
  xl: 'max-w-2xl',
  auto: 'max-w-2xl',
};

const MODAL_SIZE_HEIGHT: Record<ModalSize, string> = {
  sm: 'h-[min(396px,84vh)]',
  md: 'h-[min(540px,86vh)]',
  lg: 'h-[min(540px,86vh)]',
  xl: 'h-[min(560px,86vh)]',
  auto: 'max-h-[88vh]',
};

export interface ModalPortalProps {
  open: boolean;
  onClose: () => void;
  title: string;
  containerClassName?: string;
  backdropClassName?: string;
  onOpenAutoFocus?: React.ComponentProps<typeof Dialog.Content>['onOpenAutoFocus'];
  onEscapeKeyDown?: (event: KeyboardEvent) => void;
  onKeyDown?: React.KeyboardEventHandler<HTMLDivElement>;
  children: React.ReactNode;
}

export const ModalPortal: React.FC<ModalPortalProps> = ({
  open,
  onClose,
  title,
  containerClassName,
  backdropClassName,
  onOpenAutoFocus,
  onEscapeKeyDown,
  onKeyDown,
  children,
}) => {
  const dialogRef = useRef<HTMLDivElement>(null);
  const startedInsideDialogRef = useRef(false);
  const handledEscapeEventRef = useRef<KeyboardEvent | null>(null);
  const handleBackdropClose = useThrottledBackdropClose(open, onClose);

  useWindowEscapeBridge(open, (event) => {
    if (handledEscapeEventRef.current === event) return;
    if (!isTopmostOverlayLayer(dialogRef.current)) return;
    handledEscapeEventRef.current = event;
    onEscapeKeyDown?.(event);
    if (!event.defaultPrevented) onClose();
  });

  const isWithinLayer = (target: EventTarget | null): boolean => {
    const dialog = dialogRef.current;
    return Boolean(dialog && target instanceof Node && dialog.contains(target));
  };

  const isInsideSurface = (target: EventTarget | null): boolean => {
    const dialog = dialogRef.current;
    if (!dialog || !(target instanceof Node)) return false;
    const surface = dialog.querySelector('[data-modal-surface="true"]');
    return Boolean(surface && surface.contains(target));
  };

  return (
    <Dialog.Root
      modal={false}
      open={open}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
    >
      <Dialog.Portal>
        <Dialog.Content
          ref={dialogRef}
          data-overlay-layer="modal"
          data-overlay-rank={String(OVERLAY_RANK.modal)}
          aria-modal="true"
          aria-label={title}
          aria-describedby={undefined}
          onOpenAutoFocus={onOpenAutoFocus}
          onEscapeKeyDown={(e) => {
            if (!isTopmostOverlayLayer(dialogRef.current)) {
              e.preventDefault();
              return;
            }
            if (handledEscapeEventRef.current === e) return;
            handledEscapeEventRef.current = e;
            onEscapeKeyDown?.(e);
          }}
          onPointerDownOutside={(e) => e.preventDefault()}
          onFocusOutside={(e) => e.preventDefault()}
          onInteractOutside={(e) => e.preventDefault()}
          onMouseDown={(e) => {
            if (!isWithinLayer(e.target)) return;
            e.stopPropagation();
            startedInsideDialogRef.current = isInsideSurface(e.target);
          }}
          onClick={(e) => {
            if (!isWithinLayer(e.target)) return;
            e.stopPropagation();
            const startedInside = startedInsideDialogRef.current;
            startedInsideDialogRef.current = false;
            if (!startedInside && !isInsideSurface(e.target)) {
              handleBackdropClose(e);
            }
          }}
          onKeyDown={(e) => {
            if (!isWithinLayer(e.target)) return;
            e.stopPropagation();
            onKeyDown?.(e);
            if (!e.defaultPrevented) {
              trapFocusOnTabKeyDown(e, dialogRef.current);
            }
          }}
          className={cn(
            'nm-overlay-layer fixed inset-0 flex items-center justify-center p-3 outline-none sm:p-5',
            OVERLAY_Z.modal,
            containerClassName
          )}
        >
          <div
            aria-hidden="true"
            data-modal-backdrop="true"
            className={cn(
              'nm-overlay-backdrop pointer-events-none fixed inset-0 bg-slate-950/45 dark:bg-black/60',
              backdropClassName
            )}
          />
          <Dialog.Title className="sr-only">{title}</Dialog.Title>
          {children}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
};

export interface ModalSurfaceProps {
  onClose: () => void;
  title: string;
  subtitle?: string;
  icon?: React.ReactNode;
  size?: ModalSize;
  maxWidthClass?: string;
  heightClass?: string;
  dialogClassName?: string;
  customHeader?: React.ReactNode;
  scrollable?: boolean;
  scrollResetKey?: string | number;
  bodyClassName?: string;
  footer?: React.ReactNode;
  children: React.ReactNode;
}

export const ModalSurface: React.FC<ModalSurfaceProps> = ({
  onClose,
  title,
  subtitle,
  icon,
  size = 'auto',
  maxWidthClass,
  heightClass,
  dialogClassName,
  customHeader,
  scrollable = true,
  scrollResetKey,
  bodyClassName,
  footer,
  children,
}) => {
  const bodyRef = useRef<HTMLDivElement>(null);

  useLayoutEffect(() => {
    if (bodyRef.current) {
      bodyRef.current.scrollTop = 0;
    }
  }, [scrollResetKey]);

  const resolvedMaxWidth = maxWidthClass ?? MODAL_SIZE_WIDTH[size];
  const resolvedHeight = heightClass ?? MODAL_SIZE_HEIGHT[size];

  return (
    <div
      data-modal-surface="true"
      className={cn(
        'nm-overlay-card relative z-[1] flex w-full flex-col overflow-hidden rounded-2xl border border-line bg-surface text-ink shadow-modal',
        resolvedMaxWidth,
        resolvedHeight,
        dialogClassName
      )}
    >
      {customHeader ? (
        <div className="shrink-0">{customHeader}</div>
      ) : (
        <div className="flex shrink-0 items-center justify-between gap-3 border-b border-line/85 px-5 py-3.5">
          <div className="flex min-w-0 items-center gap-2.5">
            {icon && (
              <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-accent-soft text-accent-ink">
                {icon}
              </div>
            )}
            <div className="min-w-0">
              <h2 className="truncate text-sm font-bold text-ink">{title}</h2>
              {subtitle && <p className="truncate text-2xs text-ink-muted">{subtitle}</p>}
            </div>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="upm-icon-btn h-7 w-7 shrink-0"
            aria-label="关闭弹窗"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
      )}

      <div
        ref={bodyRef}
        data-modal-body="true"
        className={cn(
          'min-h-0 flex-1 px-5 py-4',
          scrollable ? 'nm-scroll-stable overflow-y-auto' : 'flex flex-col overflow-hidden',
          bodyClassName
        )}
      >
        {children}
      </div>

      {footer && (
        <div className="flex shrink-0 items-center justify-end gap-2 border-t border-line/80 bg-sidebar/55 px-5 py-3">
          {footer}
        </div>
      )}
    </div>
  );
};

export interface ModalShellProps extends ModalSurfaceProps {
  open: boolean;
  onEscapeKeyDown?: (event: KeyboardEvent) => void;
}

export const ModalShell: React.FC<ModalShellProps> = ({
  open,
  onClose,
  title,
  onEscapeKeyDown,
  ...surfaceProps
}) => (
  <ModalPortal open={open} onClose={onClose} title={title} onEscapeKeyDown={onEscapeKeyDown}>
    <ModalSurface onClose={onClose} title={title} {...surfaceProps} />
  </ModalPortal>
);
