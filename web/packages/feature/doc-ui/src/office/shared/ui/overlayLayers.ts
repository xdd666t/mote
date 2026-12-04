import { useCallback, useEffect, useRef } from 'react';
import type React from 'react';

export const OVERLAY_Z = {
  popover: 'z-[2000]',
  popoverNested: 'z-[2100]',
  drawer: 'z-[3000]',
  drawerPopover: 'z-[3100]',
  modal: 'z-[4000]',
  modalPopover: 'z-[4100]',
  lightbox: 'z-[5000]',
  lightboxPopover: 'z-[5100]',
  shield: 'z-[5500]',
  toast: 'z-[6000]',
} as const;

export const OVERLAY_RANK = {
  drawer: 3000,
  modal: 4000,
  lightbox: 5000,
} as const;

export const BACKDROP_CLICK_THROTTLE_MS = 200;

const ACTIVE_OVERLAY_LAYER_SELECTOR =
  '[data-overlay-rank]:not([data-state="closed"]), [role="dialog"][aria-modal="true"]:not([data-state="closed"])';

const FOCUSABLE_SELECTOR = [
  'a[href]',
  'area[href]',
  'button:not([disabled])',
  'input:not([disabled]):not([type="hidden"])',
  'select:not([disabled])',
  'textarea:not([disabled])',
  '[tabindex]:not([tabindex="-1"])',
  '[contenteditable="true"]',
].join(', ');

function readOverlayRank(el: Element): number {
  const raw = el.getAttribute('data-overlay-rank');
  if (raw) {
    const parsed = Number(raw);
    if (Number.isFinite(parsed)) return parsed;
  }
  return OVERLAY_RANK.modal;
}

export function isTopmostOverlayLayer(
  target: HTMLElement | null,
  options?: { ignoreHigherPoppers?: boolean }
): boolean {
  if (!target || typeof document === 'undefined') return true;
  if (target.getAttribute('data-state') === 'closed') return false;
  const targetRank = readOverlayRank(target);

  if (!options?.ignoreHigherPoppers && targetRank <= OVERLAY_RANK.drawer) {
    const openPoppers = document.querySelectorAll(
      '[data-radix-popper-content-wrapper] [data-state="open"]'
    );
    if (openPoppers.length > 0) return false;
  }

  const layers = Array.from(document.querySelectorAll(ACTIVE_OVERLAY_LAYER_SELECTOR));
  if (layers.length === 0) return true;

  let topEl: Element | null = null;
  let topRank = -Infinity;
  for (const el of layers) {
    const rank = readOverlayRank(el);
    if (rank >= topRank) {
      topRank = rank;
      topEl = el;
    }
  }
  return topEl === target;
}

export function trapFocusOnTabKeyDown(
  e: React.KeyboardEvent,
  container: HTMLElement | null
): void {
  if (e.key !== 'Tab' || !container) return;
  const focusables = Array.from(container.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR)).filter(
    (el) => !el.hidden && el.getAttribute('aria-hidden') !== 'true' && !el.closest('[hidden]')
  );

  if (focusables.length === 0) {
    e.preventDefault();
    container.focus();
    return;
  }

  const first = focusables[0];
  const last = focusables[focusables.length - 1];
  const active = document.activeElement as HTMLElement | null;

  if (e.shiftKey) {
    if (!active || active === first || !container.contains(active)) {
      e.preventDefault();
      last.focus();
    }
  } else if (!active || active === last || !container.contains(active)) {
    e.preventDefault();
    first.focus();
  }
}

export function useThrottledBackdropClose(
  open: boolean,
  onClose: () => void,
  throttleMs = BACKDROP_CLICK_THROTTLE_MS
): () => void {
  const onCloseRef = useRef(onClose);
  onCloseRef.current = onClose;
  const lastClosedAtRef = useRef(0);

  useEffect(() => {
    if (!open) {
      lastClosedAtRef.current = 0;
    }
  }, [open]);

  return useCallback(() => {
    const now = Date.now();
    if (now - lastClosedAtRef.current < throttleMs) return;
    lastClosedAtRef.current = now;
    onCloseRef.current();
  }, [throttleMs]);
}

export function useRetainedValue<T>(value: T, active: boolean): T {
  const retainedRef = useRef<T>(value);
  if (active) {
    retainedRef.current = value;
  }
  return active ? value : retainedRef.current;
}
