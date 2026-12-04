import React, { useLayoutEffect, useRef } from 'react';
import * as Dialog from '@radix-ui/react-dialog';
import { X } from 'lucide-react';
import {
  OVERLAY_THROTTLE_MS,
  useOverlayCloseShield,
  useThrottledCallback,
} from '../hooks/useThrottledCallback';
import { cn } from '../utils/cn';
import { useEscapeStackLayer } from './escapeStack';
import { OverlayDismissShield } from './OverlayDismissShield';
import { OVERLAY_RANK, OVERLAY_Z, trapFocusOnTabKeyDown } from './overlayLayers';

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
  xl: 'h-[min(540px,86vh)]',
  auto: 'max-h-[88vh]',
};

export interface ModalPortalProps {
  open: boolean;
  onClose: () => void;
  title: string;
  containerClassName?: string;
  backdropClassName?: string;
  onOpenAutoFocus?: React.ComponentProps<typeof Dialog.Content>['onOpenAutoFocus'];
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
  onKeyDown,
  children,
}) => {
  const dialogRef = useRef<HTMLDivElement>(null);
  const startedInsideDialogRef = useRef(false);
  const closeShield = useOverlayCloseShield(open, OVERLAY_THROTTLE_MS);
  const handleBackdropClose = useThrottledCallback(() => {
    closeShield.activate();
    onClose();
  }, OVERLAY_THROTTLE_MS);
  useEscapeStackLayer(open, onClose);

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
    <>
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
              e.preventDefault();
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
              if (!startedInside && !isInsideSurface(e.target)) handleBackdropClose();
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
              'om-overlay-layer fixed inset-0 flex items-center justify-center p-3 outline-none sm:p-5',
              OVERLAY_Z.modal,
              containerClassName
            )}
          >
            <div
              aria-hidden="true"
              data-modal-backdrop="true"
              className={cn(
                'om-overlay-backdrop pointer-events-none fixed inset-0 bg-slate-950/45 dark:bg-black/60',
                backdropClassName
              )}
            />
            <Dialog.Title className="sr-only">{title}</Dialog.Title>
            {children}
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>
      {closeShield.active && <OverlayDismissShield />}
    </>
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
        'om-overlay-card relative z-[1] flex w-full flex-col overflow-hidden rounded-2xl border border-line bg-surface text-ink shadow-modal',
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
            className="om-icon-btn h-7 w-7 shrink-0"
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
          scrollable ? 'om-scroll-stable overflow-y-auto' : 'flex flex-col overflow-hidden',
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
}

export const ModalShell: React.FC<ModalShellProps> = ({ open, onClose, title, ...surfaceProps }) => (
  <ModalPortal open={open} onClose={onClose} title={title}>
    <ModalSurface onClose={onClose} title={title} {...surfaceProps} />
  </ModalPortal>
);
