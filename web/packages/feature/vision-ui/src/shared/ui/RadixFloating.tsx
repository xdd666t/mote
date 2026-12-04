import React, { useEffect, useMemo, useRef } from 'react';
import * as Dialog from '@radix-ui/react-dialog';
import * as Popover from '@radix-ui/react-popover';
import { cn } from '../utils/cn';
import { useThrottledBackdropClose } from './useThrottledBackdropClose';
import {
  isTopmostOverlayLayer,
  OVERLAY_RANK,
  OVERLAY_Z,
  trapFocusOnTabKeyDown,
  useRetainedValue,
} from './overlayLayers';

export type FloatingAnchor =
  | DOMRect
  | { x: number; y: number }
  | { left: number; top: number; width?: number; height?: number }
  | HTMLElement
  | null;

function isNonZeroRect(rect: DOMRect | null): rect is DOMRect {
  return Boolean(
    rect && (rect.width > 0 || rect.height > 0 || rect.left !== 0 || rect.top !== 0)
  );
}

export function createPointRect(x: number, y: number, width = 0, height = 0): DOMRect {
  return {
    x,
    y,
    left: x,
    top: y,
    right: x + width,
    bottom: y + height,
    width,
    height,
    toJSON: () => ({ x, y, left: x, top: y, right: x + width, bottom: y + height, width, height }),
  };
}

export function useWindowEscapeBridge(
  open: boolean,
  onClose: (event: KeyboardEvent) => void,
  enabled = true
): void {
  const onCloseRef = useRef(onClose);
  onCloseRef.current = onClose;

  useEffect(() => {
    if (!open || !enabled || typeof window === 'undefined') return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key !== 'Escape' || e.defaultPrevented) return;
      onCloseRef.current?.(e);
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [open, enabled]);
}

function handleMenuKeyboardNavigation(e: React.KeyboardEvent<HTMLDivElement>): void {
  if (!['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(e.key)) return;
  const items = Array.from(
    e.currentTarget.querySelectorAll<HTMLElement>(
      '[role="menuitem"]:not([disabled]), button:not([disabled])'
    )
  ).filter((el) => !el.hidden && el.getAttribute('aria-hidden') !== 'true' && !el.closest('[hidden]'));
  if (items.length === 0) return;

  const activeIdx = items.indexOf(document.activeElement as HTMLElement);
  let nextIdx = 0;
  if (e.key === 'ArrowDown') nextIdx = activeIdx >= 0 ? (activeIdx + 1) % items.length : 0;
  else if (e.key === 'ArrowUp') nextIdx = activeIdx >= 0 ? (activeIdx - 1 + items.length) % items.length : items.length - 1;
  else if (e.key === 'End') nextIdx = items.length - 1;

  e.preventDefault();
  items[nextIdx]?.focus();
}

export interface RadixPopoverProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  trigger: React.ReactNode;
  children: React.ReactNode;
  side?: 'top' | 'right' | 'bottom' | 'left';
  align?: 'start' | 'center' | 'end';
  sideOffset?: number;
  collisionPadding?: number;
  role?: 'dialog' | 'menu';
  ariaLabel?: string;
  contentClassName?: string;
  contentStyle?: React.CSSProperties;
  autoFocusContent?: boolean;
  ignoreOutsideSelector?: string;
  onEscapeClose?: () => void;
}

export const RadixPopover: React.FC<RadixPopoverProps> = ({
  open,
  onOpenChange,
  trigger,
  children,
  side = 'bottom',
  align = 'start',
  sideOffset = 6,
  collisionPadding = 8,
  role = 'dialog',
  ariaLabel,
  contentClassName,
  contentStyle,
  autoFocusContent = false,
  ignoreOutsideSelector,
  onEscapeClose,
}) => {
  useWindowEscapeBridge(open, () => {
    onEscapeClose?.();
    onOpenChange(false);
  });

  return (
    <Popover.Root open={open} onOpenChange={onOpenChange}>
      <Popover.Trigger asChild>{trigger}</Popover.Trigger>
      <Popover.Portal>
        <Popover.Content
          side={side}
          align={align}
          sideOffset={sideOffset}
          collisionPadding={collisionPadding}
          avoidCollisions
          role={role}
          aria-label={ariaLabel}
          style={contentStyle}
          onOpenAutoFocus={(e) => {
            if (!autoFocusContent) e.preventDefault();
          }}
          onEscapeKeyDown={() => onEscapeClose?.()}
          onInteractOutside={(e) => {
            if (ignoreOutsideSelector && e.target instanceof Element && e.target.closest(ignoreOutsideSelector)) {
              e.preventDefault();
            }
          }}
          onKeyDown={role === 'menu' ? handleMenuKeyboardNavigation : undefined}
          data-popover-surface="true"
          className={cn(OVERLAY_Z.popover, 'nm-popover-surface outline-none', contentClassName)}
        >
          {children}
        </Popover.Content>
      </Popover.Portal>
    </Popover.Root>
  );
};

export interface RadixAnchoredSurfaceProps {
  open: boolean;
  anchor: FloatingAnchor;
  onClose: () => void;
  children: React.ReactNode;
  side?: 'top' | 'right' | 'bottom' | 'left';
  align?: 'start' | 'center' | 'end';
  sideOffset?: number;
  collisionPadding?: number;
  role?: 'dialog' | 'menu';
  ariaLabel?: string;
  className?: string;
  style?: React.CSSProperties;
  autoFocusContent?: boolean;
  ignoreOutsideRefs?: ReadonlyArray<React.RefObject<HTMLElement | null>>;
  ignoreOutsideSelector?: string;
}

function resolveAnchorRectSnapshot(anchor: FloatingAnchor): DOMRect {
  if (anchor && typeof HTMLElement !== 'undefined' && anchor instanceof HTMLElement) {
    if (anchor.isConnected) {
      const rect = anchor.getBoundingClientRect();
      if (isNonZeroRect(rect)) return rect;
    }
    return createPointRect(0, 0, 0, 0);
  }
  if (anchor && 'left' in anchor && 'top' in anchor) {
    return createPointRect(anchor.left, anchor.top, anchor.width ?? 0, anchor.height ?? 0);
  }
  if (anchor && 'x' in anchor && 'y' in anchor) {
    return createPointRect(anchor.x, anchor.y, 0, 0);
  }
  return createPointRect(0, 0, 0, 0);
}

function useSyncedAnchorSpan(open: boolean, anchor: FloatingAnchor) {
  const spanRef = useRef<HTMLSpanElement | null>(null);
  const lastValidRef = useRef<DOMRect | null>(null);

  const measured = useMemo(() => {
    if (!open || !anchor) {
      lastValidRef.current = null;
      return createPointRect(0, 0, 0, 0);
    }
    const rect = resolveAnchorRectSnapshot(anchor);
    if (isNonZeroRect(rect)) {
      lastValidRef.current = rect;
      return rect;
    }
    return lastValidRef.current ?? rect;
  }, [open, anchor]);

  useEffect(() => {
    if (!open || !anchor || typeof HTMLElement === 'undefined' || !(anchor instanceof HTMLElement)) {
      return;
    }
    const syncPosition = () => {
      const span = spanRef.current;
      if (!span || !anchor.isConnected) return;
      const rect = anchor.getBoundingClientRect();
      if (!isNonZeroRect(rect)) return;
      lastValidRef.current = rect;
      span.style.left = `${rect.left}px`;
      span.style.top = `${rect.top}px`;
      span.style.width = `${rect.width}px`;
      span.style.height = `${rect.height}px`;
    };
    window.addEventListener('scroll', syncPosition, true);
    window.addEventListener('resize', syncPosition);
    return () => {
      window.removeEventListener('scroll', syncPosition, true);
      window.removeEventListener('resize', syncPosition);
    };
  }, [open, anchor]);

  const anchorKey = `${Math.round(measured.left)}:${Math.round(measured.top)}:${Math.round(measured.width)}:${Math.round(measured.height)}`;
  return { spanRef, initialRect: measured, anchorKey };
}

export const RadixAnchoredSurface: React.FC<RadixAnchoredSurfaceProps> = ({
  open,
  anchor,
  onClose,
  children,
  side = 'bottom',
  align = 'start',
  sideOffset = 6,
  collisionPadding = 8,
  role = 'menu',
  ariaLabel,
  className,
  style,
  autoFocusContent = false,
  ignoreOutsideRefs,
  ignoreOutsideSelector,
}) => {
  const { spanRef, initialRect, anchorKey } = useSyncedAnchorSpan(open, anchor);
  useWindowEscapeBridge(open && Boolean(anchor), onClose);

  if (!open || !anchor) return null;

  return (
    <Popover.Root open onOpenChange={(next) => { if (!next) onClose(); }}>
      <Popover.Anchor asChild>
        <span
          key={anchorKey}
          ref={spanRef}
          aria-hidden="true"
          style={{
            position: 'fixed',
            left: initialRect.left,
            top: initialRect.top,
            width: initialRect.width,
            height: initialRect.height,
            pointerEvents: 'none',
            visibility: 'hidden',
          }}
        />
      </Popover.Anchor>
      <Popover.Portal>
        <Popover.Content
          side={side}
          align={align}
          sideOffset={sideOffset}
          collisionPadding={collisionPadding}
          avoidCollisions
          role={role}
          aria-label={ariaLabel}
          style={style}
          onOpenAutoFocus={(e) => { if (!autoFocusContent) e.preventDefault(); }}
          onPointerDownOutside={(e) => {
            const target = e.target as Node | null;
            if (anchor instanceof HTMLElement && anchor.contains(target)) {
              e.preventDefault();
              return;
            }
            if (ignoreOutsideRefs?.some((ref) => ref.current?.contains(target))) {
              e.preventDefault();
              return;
            }
            if (ignoreOutsideSelector && target instanceof Element && target.closest(ignoreOutsideSelector)) {
              e.preventDefault();
            }
          }}
          onKeyDown={role === 'menu' ? handleMenuKeyboardNavigation : undefined}
          data-popover-surface="true"
          className={cn(OVERLAY_Z.popover, 'nm-popover-surface outline-none', className)}
        >
          {children}
        </Popover.Content>
      </Popover.Portal>
    </Popover.Root>
  );
};

export interface RadixLightboxDialogProps {
  open: boolean;
  onClose: () => void;
  ariaLabel: string;
  overlayClassName?: string;
  backdropClassName?: string;
  children: React.ReactNode;
}

export const RadixLightboxDialog: React.FC<RadixLightboxDialogProps> = ({
  open,
  onClose,
  ariaLabel,
  overlayClassName,
  backdropClassName,
  children,
}) => {
  const contentRef = useRef<HTMLDivElement>(null);
  const stageRef = useRef<HTMLDivElement>(null);
  const startedInsideRef = useRef(false);
  const handleBackdropClose = useThrottledBackdropClose(open, onClose);
  const retainedChildren = useRetainedValue(children, open);

  useWindowEscapeBridge(open, () => {
    if (!isTopmostOverlayLayer(contentRef.current)) return;
    onClose();
  });

  const isWithinLayer = (target: EventTarget | null): boolean => {
    const content = contentRef.current;
    return Boolean(content && target instanceof Node && content.contains(target));
  };

  const isBackdropTarget = (target: EventTarget | null): boolean =>
    target === contentRef.current || target === stageRef.current;

  return (
    <Dialog.Root modal={false} open={open} onOpenChange={(next) => { if (!next) onClose(); }}>
      <Dialog.Portal>
        <Dialog.Content
          ref={contentRef}
          data-overlay-layer="lightbox"
          data-overlay-rank={String(OVERLAY_RANK.lightbox)}
          aria-modal="true"
          aria-label={ariaLabel}
          aria-describedby={undefined}
          onPointerDownOutside={(e) => e.preventDefault()}
          onFocusOutside={(e) => e.preventDefault()}
          onInteractOutside={(e) => e.preventDefault()}
          onEscapeKeyDown={(e) => {
            if (!isTopmostOverlayLayer(contentRef.current)) {
              e.preventDefault();
            }
          }}
          onMouseDown={(e) => {
            if (!isWithinLayer(e.target)) return;
            e.stopPropagation();
            startedInsideRef.current = !isBackdropTarget(e.target);
          }}
          onClick={(e) => {
            if (!isWithinLayer(e.target)) return;
            e.stopPropagation();
            const startedInside = startedInsideRef.current;
            startedInsideRef.current = false;
            if (!startedInside && isBackdropTarget(e.target)) handleBackdropClose(e);
          }}
          onKeyDown={(e) => {
            if (!isWithinLayer(e.target)) return;
            e.stopPropagation();
            trapFocusOnTabKeyDown(e, contentRef.current);
          }}
          className={cn(
            'nm-overlay-layer fixed inset-0 flex flex-col items-center justify-center p-6 outline-none',
            OVERLAY_Z.lightbox,
            overlayClassName
          )}
        >
          <div
            aria-hidden="true"
            data-modal-backdrop="true"
            className={cn(
              'nm-overlay-backdrop pointer-events-none fixed inset-0 -z-[1] bg-black/80',
              backdropClassName
            )}
          />
          <Dialog.Title className="sr-only">{ariaLabel}</Dialog.Title>
          <div
            ref={stageRef}
            data-lightbox-stage="true"
            className="nm-overlay-lightbox flex h-full w-full flex-col items-center justify-center"
          >
            {retainedChildren}
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
};
