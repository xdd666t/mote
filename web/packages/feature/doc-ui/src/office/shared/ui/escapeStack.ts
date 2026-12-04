import { useEffect, useRef } from 'react';

interface EscapeStackEntry {
  id: number;
  handlerRef: { current: () => void };
}

let nextEscapeEntryId = 1;
const escapeStack: EscapeStackEntry[] = [];
let listenerAttached = false;

function handleGlobalEscapeKeyDown(e: KeyboardEvent): void {
  if (e.key !== 'Escape' || e.defaultPrevented || e.isComposing || e.keyCode === 229) return;
  const top = escapeStack[escapeStack.length - 1];
  if (!top) return;
  e.preventDefault();
  e.stopImmediatePropagation();
  top.handlerRef.current();
}

function syncGlobalEscapeListener(): void {
  if (typeof window === 'undefined') return;
  if (escapeStack.length > 0 && !listenerAttached) {
    window.addEventListener('keydown', handleGlobalEscapeKeyDown, true);
    listenerAttached = true;
  } else if (escapeStack.length === 0 && listenerAttached) {
    window.removeEventListener('keydown', handleGlobalEscapeKeyDown, true);
    listenerAttached = false;
  }
}

export function useEscapeStackLayer(active: boolean, onEscape: () => void): void {
  const handlerRef = useRef(onEscape);
  handlerRef.current = onEscape;

  useEffect(() => {
    if (!active || typeof window === 'undefined') return;
    const id = nextEscapeEntryId++;
    escapeStack.push({ id, handlerRef });
    syncGlobalEscapeListener();
    return () => {
      const idx = escapeStack.findIndex((entry) => entry.id === id);
      if (idx >= 0) escapeStack.splice(idx, 1);
      syncGlobalEscapeListener();
    };
  }, [active]);
}
