import React, { useMemo, useRef } from 'react';
import * as Dialog from '@radix-ui/react-dialog';
import * as Popover from '@radix-ui/react-popover';
import {
  OVERLAY_THROTTLE_MS,
  useOverlayCloseShield,
  useThrottledCallback,
} from '../hooks/useThrottledCallback';
import { cn } from '../utils/cn';
import { useEscapeStackLayer } from './escapeStack';
import { OverlayDismissShield } from './OverlayDismissShield';
import { OVERLAY_RANK, OVERLAY_Z, trapFocusOnTabKeyDown, useRetainedValue } from './overlayLayers';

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

export function useWindowEscapeBridge(open: boolean, onClose: () => void, enabled = true): void {
  useEscapeStackLayer(open && enabled, onClose);
}

function getElementFloatingDepth(el: Element | null): number {
  const host = el?.closest<HTMLElement>('[data-floating-depth]');
  if (!host) return -1;
  const parsed = Number(host.dataset.floatingDepth);
  return Number.isFinite(parsed) ? parsed : -1;
}

function isInsideDeeperFloatingSurface(target: Node | null, currentDepth: number): boolean {
  if (!(target instanceof Element)) return false;
  return getElementFloatingDepth(target) > currentDepth;
}

function resolveVirtualAnchorObject(anchor: FloatingAnchor, rect: DOMRect): { getBoundingClientRect: () => DOMRect } {
  if (anchor && typeof HTMLElement !== 'undefined' && anchor instanceof HTMLElement) {
    return anchor;
  }
  return { getBoundingClientRect: () => rect };
}

function useVirtualAnchorRef(open: boolean, anchor: FloatingAnchor) {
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

  const measurable = useMemo(
    () => (open && anchor ? resolveVirtualAnchorObject(anchor, measured) : null),
    [open, anchor, measured.left, measured.top, measured.width, measured.height]
  );

  const virtualRef = useRef<{ getBoundingClientRect: () => DOMRect } | null>(null);
  virtualRef.current = measurable;
  return virtualRef;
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
  else if (e.key === 'ArrowUp') {
    nextIdx = activeIdx >= 0 ? (activeIdx - 1 + items.length) % items.length : items.length - 1;
  } else if (e.key === 'End') {
    nextIdx = items.length - 1;
  }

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
          onEscapeKeyDown={(e) => {
            e.preventDefault();
          }}
          onInteractOutside={(e) => {
            const target = e.target as Node | null;
            if (isInsideDeeperFloatingSurface(target, 0)) {
              e.preventDefault();
              return;
            }
            if (ignoreOutsideSelector && target instanceof Element && target.closest(ignoreOutsideSelector)) {
              e.preventDefault();
            }
          }}
          data-floating-depth={0}
          onKeyDown={role === 'menu' ? handleMenuKeyboardNavigation : undefined}
          data-popover-surface="true"
          className={cn('pointer-events-auto om-popover-surface outline-none', OVERLAY_Z.popover, contentClassName)}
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
  surfaceTag?: string;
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
  surfaceTag,
}) => {
  const virtualRef = useVirtualAnchorRef(open, anchor);
  useWindowEscapeBridge(open && Boolean(anchor), onClose);

  if (!open || !anchor) return null;

  const anchorEl = anchor instanceof HTMLElement ? anchor : null;
  const floatingDepth = getElementFloatingDepth(anchorEl) + 1;
  const enclosingDialog = anchorEl?.closest<HTMLElement>('[role="dialog"][aria-modal="true"]') ?? null;
  const overlayZClass =
    enclosingDialog?.dataset.overlayLayer === 'lightbox'
      ? OVERLAY_Z.lightboxPopover
      : enclosingDialog
        ? OVERLAY_Z.modalPopover
        : floatingDepth > 0
          ? OVERLAY_Z.popoverNested
          : OVERLAY_Z.popover;

  const handleOutsideEvent = (e: { target: EventTarget | null; preventDefault: () => void }) => {
    const target = e.target as Node | null;
    if (anchorEl?.contains(target)) { e.preventDefault(); return; }
    if (ignoreOutsideRefs?.some((ref) => ref.current?.contains(target))) { e.preventDefault(); return; }
    if (isInsideDeeperFloatingSurface(target, floatingDepth)) { e.preventDefault(); return; }
    if (ignoreOutsideSelector && target instanceof Element && target.closest(ignoreOutsideSelector)) {
      e.preventDefault();
    }
  };

  return (
    <Popover.Root open onOpenChange={(next) => { if (!next) onClose(); }}>
      <Popover.Anchor virtualRef={virtualRef} />
      <Popover.Portal>
        <Popover.Content
          side={side}
          align={align}
          sideOffset={sideOffset}
          collisionPadding={collisionPadding}
          avoidCollisions
          role={role}
          aria-label={ariaLabel}
          data-floating-depth={floatingDepth}
          data-floating-surface={surfaceTag}
          style={style}
          onOpenAutoFocus={(e) => { if (!autoFocusContent) e.preventDefault(); }}
          onEscapeKeyDown={(e) => { e.preventDefault(); }}
          onInteractOutside={handleOutsideEvent}
          onKeyDown={role === 'menu' ? handleMenuKeyboardNavigation : undefined}
          data-popover-surface="true"
          className={cn('pointer-events-auto om-popover-surface outline-none', overlayZClass, className)}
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
  const retainedChildren = useRetainedValue(children, open);
  const closeShield = useOverlayCloseShield(open, OVERLAY_THROTTLE_MS);
  const handleBackdropClose = useThrottledCallback(() => {
    closeShield.activate();
    onClose();
  }, OVERLAY_THROTTLE_MS);
  useWindowEscapeBridge(open, onClose);

  const isWithinLayer = (target: EventTarget | null): boolean => {
    const content = contentRef.current;
    return Boolean(content && target instanceof Node && content.contains(target));
  };

  const isBackdropTarget = (target: EventTarget | null): boolean =>
    target === contentRef.current || target === stageRef.current;

  return (
    <>
      <Dialog.Root modal={false} open={open} onOpenChange={(next) => { if (!next) onClose(); }}>
        <Dialog.Portal>
          <Dialog.Content
            ref={contentRef}
            data-overlay-layer="lightbox"
            data-overlay-rank={String(OVERLAY_RANK.lightbox)}
            aria-modal="true"
            aria-label={ariaLabel}
            aria-describedby={undefined}
            onEscapeKeyDown={(e) => {
              e.preventDefault();
            }}
            onPointerDownOutside={(e) => e.preventDefault()}
            onFocusOutside={(e) => e.preventDefault()}
            onInteractOutside={(e) => e.preventDefault()}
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
              if (!startedInside && isBackdropTarget(e.target)) handleBackdropClose();
            }}
            onKeyDown={(e) => {
              if (!isWithinLayer(e.target)) return;
              e.stopPropagation();
              trapFocusOnTabKeyDown(e, contentRef.current);
            }}
            className={cn(
              'om-overlay-layer fixed inset-0 flex flex-col items-center justify-center p-6 outline-none',
              OVERLAY_Z.lightbox,
              overlayClassName
            )}
          >
            <div
              aria-hidden="true"
              data-modal-backdrop="true"
              className={cn(
                'om-overlay-backdrop pointer-events-none fixed inset-0 -z-[1] bg-black/80',
                backdropClassName
              )}
            />
            <Dialog.Title className="sr-only">{ariaLabel}</Dialog.Title>
            <div
              ref={stageRef}
              data-lightbox-stage="true"
              className="om-overlay-lightbox flex h-full w-full flex-col items-center justify-center"
            >
              {retainedChildren}
            </div>
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>
      {closeShield.active && <OverlayDismissShield />}
    </>
  );
};
