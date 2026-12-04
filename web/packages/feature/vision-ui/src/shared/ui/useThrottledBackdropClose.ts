import { useCallback, useEffect, useRef } from 'react';

export const BACKDROP_OPEN_GUARD_MS = 200;
export const BACKDROP_CLOSE_THROTTLE_MS = 200;

export interface BackdropCloseEventLike {
  stopPropagation?: () => void;
}

/**
 * Guards backdrop clicks with a 200ms open protection window (prevents accidental
 * flash-close immediately after opening) and a 200ms leading-edge throttle
 * (first valid click fires immediately at 0ms; rapid repeat clicks within 200ms
 * stop propagation and are discarded).
 */
export function useThrottledBackdropClose(
  open: boolean,
  onClose: () => void,
  guardMs = BACKDROP_OPEN_GUARD_MS,
  throttleMs = BACKDROP_CLOSE_THROTTLE_MS
): (event?: BackdropCloseEventLike) => boolean {
  const openedAtRef = useRef<number>(open ? Date.now() : 0);
  const lastTriggeredAtRef = useRef<number>(0);
  const wasOpenRef = useRef<boolean>(open);
  const onCloseRef = useRef(onClose);
  onCloseRef.current = onClose;

  useEffect(() => {
    if (open && !wasOpenRef.current) {
      openedAtRef.current = Date.now();
      lastTriggeredAtRef.current = 0;
    } else if (!open && wasOpenRef.current) {
      lastTriggeredAtRef.current = 0;
    }
    wasOpenRef.current = open;
  }, [open]);

  return useCallback(
    (event?: BackdropCloseEventLike) => {
      const now = Date.now();
      if (now - openedAtRef.current < guardMs) {
        event?.stopPropagation?.();
        return false;
      }
      if (lastTriggeredAtRef.current > 0 && now - lastTriggeredAtRef.current < throttleMs) {
        event?.stopPropagation?.();
        return false;
      }
      lastTriggeredAtRef.current = now;
      onCloseRef.current();
      return true;
    },
    [guardMs, throttleMs]
  );
}
