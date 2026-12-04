import type { StateCreator } from 'zustand';
import { pictureEventBus } from '../../business';
import { NARROW_VIEWPORT_PX } from '../../shared/appearance';
import type { PictureStoreState, WorkspaceSlice } from './store-types';

type SetState = Parameters<StateCreator<PictureStoreState, [], [], WorkspaceSlice>>[0];
type GetState = Parameters<StateCreator<PictureStoreState, [], [], WorkspaceSlice>>[1];

let toastCounter = 0;
const toastTimers = new Map<string, ReturnType<typeof setTimeout>>();

function createToastId(): string {
  toastCounter += 1;
  return `toast_${Date.now()}_${toastCounter}`;
}

function clearToastTimer(id: string): void {
  const existing = toastTimers.get(id);
  if (existing !== undefined) {
    clearTimeout(existing);
    toastTimers.delete(id);
  }
}

function isNarrowWindow(): boolean {
  return typeof window !== 'undefined' && window.innerWidth > 0 && window.innerWidth < NARROW_VIEWPORT_PX;
}

function runToggleFocusCanvasMode(
  set: Parameters<StateCreator<PictureStoreState, [], [], WorkspaceSlice>>[0],
  get: Parameters<StateCreator<PictureStoreState, [], [], WorkspaceSlice>>[1]
): void {
  const s = get();
  const narrow = isNarrowWindow();
  const leftOpen = narrow ? s.narrowDrawerOpen : !s.preferences.sidebarCollapsed;
  const rightOpen = !s.inspectorCollapsed;

  if (leftOpen || rightOpen) {
    set({
      focusCanvasSnapshot: {
        sidebarCollapsed: s.preferences.sidebarCollapsed,
        inspectorCollapsed: s.inspectorCollapsed,
      },
      narrowDrawerOpen: false,
      inspectorCollapsed: true,
    });
    const prefPatch: Partial<PictureStoreState['preferences']> = {};
    if (!narrow && !s.preferences.sidebarCollapsed) prefPatch.sidebarCollapsed = true;
    if (!s.preferences.inspectorCollapsed) prefPatch.inspectorCollapsed = true;
    if (Object.keys(prefPatch).length > 0) void s.updatePreferences(prefPatch);
    get().pushToast('已进入专注画布模式 · 再按 Ctrl+\\ 恢复双栏', 'info');
    return;
  }

  const snap = s.focusCanvasSnapshot;
  const restoreSidebarCollapsed = snap ? snap.sidebarCollapsed : false;
  const restoreInspectorCollapsed = snap ? snap.inspectorCollapsed : false;
  set({
    focusCanvasSnapshot: null,
    inspectorCollapsed: restoreInspectorCollapsed,
  });
  const restorePatch: Partial<PictureStoreState['preferences']> = {};
  if (!narrow && s.preferences.sidebarCollapsed !== restoreSidebarCollapsed) {
    restorePatch.sidebarCollapsed = restoreSidebarCollapsed;
  }
  if (s.preferences.inspectorCollapsed !== restoreInspectorCollapsed) {
    restorePatch.inspectorCollapsed = restoreInspectorCollapsed;
  }
  if (Object.keys(restorePatch).length > 0) void s.updatePreferences(restorePatch);
}

const INITIAL_WORKSPACE_STATE = {
  activeView: 'tool' as const,
  activeTool: 'compress' as const,
  pendingSearchQuery: null as string | null,
  pendingReverseImageSeed: null as WorkspaceSlice['pendingReverseImageSeed'],
  searchFocusNonce: 0,
  sidebarSubPage: 'main' as const,
  narrowDrawerOpen: false,
  inspectorCollapsed: false,
  focusCanvasSnapshot: null,
  settingsModalOpen: false,
  settingsInitialTab: 'ui' as const,
  importModalOpen: false,
  exportModalOpen: false,
  statsModalOpen: false,
  commandModalOpen: false,
  toasts: [],
};

function createToastActions(
  set: Parameters<StateCreator<PictureStoreState, [], [], WorkspaceSlice>>[0],
  get: Parameters<StateCreator<PictureStoreState, [], [], WorkspaceSlice>>[1]
): Pick<WorkspaceSlice, 'pushToast' | 'dismissToast'> {
  return {
    pushToast: (text, type = 'info', options) => {
      const id = createToastId();
      const durationMs = options?.durationMs ?? 3200;
      set((s) => ({
        toasts: [...s.toasts.slice(-4), { id, type, text, action: options?.action }],
      }));
      const timer = setTimeout(() => {
        toastTimers.delete(id);
        get().dismissToast(id);
      }, durationMs);
      toastTimers.set(id, timer);
      return id;
    },
    dismissToast: (id) => {
      clearToastTimer(id);
      set((s) => ({ toasts: s.toasts.filter((t) => t.id !== id) }));
    },
  };
}

function createNavigationActions(set: SetState, get: GetState) {
  return {
    setActiveTool: (tool: PictureStoreState['activeTool']) => {
      set({ activeView: 'tool', activeTool: tool, sidebarSubPage: 'main', narrowDrawerOpen: false });
      pictureEventBus.emit('tool:changed', { toolId: tool });
      const pref = get().preferences;
      if (pref.lastActiveView !== 'tool' || pref.lastActiveTool !== tool) {
        void get().updatePreferences({ lastActiveView: 'tool', lastActiveTool: tool });
      }
    },
    openOnlineSearch: (query?: string) => {
      set((s) => ({
        activeView: 'search',
        sidebarSubPage: 'main',
        narrowDrawerOpen: false,
        searchFocusNonce: s.searchFocusNonce + 1,
        ...(typeof query === 'string' && query.trim() ? { pendingSearchQuery: query.trim() } : {}),
      }));
      if (get().preferences.lastActiveView !== 'search') {
        void get().updatePreferences({ lastActiveView: 'search' });
      }
    },
    openReverseImageSearch: (seed: Omit<NonNullable<WorkspaceSlice['pendingReverseImageSeed']>, 'timestamp'>) => {
      set({
        activeView: 'search',
        sidebarSubPage: 'main',
        narrowDrawerOpen: false,
        pendingReverseImageSeed: { ...seed, timestamp: Date.now() },
      });
      if (get().preferences.lastActiveView !== 'search') {
        void get().updatePreferences({ lastActiveView: 'search' });
      }
    },
    setInspectorCollapsed: (inspectorCollapsed: boolean) => {
      set({ inspectorCollapsed });
      if (get().preferences.inspectorCollapsed !== inspectorCollapsed) {
        void get().updatePreferences({ inspectorCollapsed });
      }
    },
    toggleInspectorCollapsed: () => {
      const next = !get().inspectorCollapsed;
      set({ inspectorCollapsed: next });
      if (get().preferences.inspectorCollapsed !== next) {
        void get().updatePreferences({ inspectorCollapsed: next });
      }
    },
  };
}

export const createWorkspaceSlice: StateCreator<PictureStoreState, [], [], WorkspaceSlice> = (
  set,
  get
) => ({
  ...INITIAL_WORKSPACE_STATE,
  ...createNavigationActions(set, get),
  consumePendingSearchQuery: () => {
    const q = get().pendingSearchQuery;
    if (q !== null) set({ pendingSearchQuery: null });
    return q;
  },
  consumePendingReverseImageSeed: () => {
    const seed = get().pendingReverseImageSeed;
    if (seed !== null) set({ pendingReverseImageSeed: null });
    return seed;
  },
  setSidebarSubPage: (sidebarSubPage) => set({ sidebarSubPage }),
  setNarrowDrawerOpen: (narrowDrawerOpen) => set({ narrowDrawerOpen }),
  toggleNarrowDrawer: () => set((s) => ({ narrowDrawerOpen: !s.narrowDrawerOpen })),
  toggleFocusCanvasMode: () => runToggleFocusCanvasMode(set, get),
  openSettingsModal: (tab) =>
    set((s) => ({ settingsModalOpen: true, settingsInitialTab: tab ?? s.preferences.lastSettingsTab ?? 'ui' })),
  closeSettingsModal: () => set({ settingsModalOpen: false }),
  setImportModalOpen: (importModalOpen) => set({ importModalOpen }),
  setExportModalOpen: (exportModalOpen) => set({ exportModalOpen }),
  setStatsModalOpen: (statsModalOpen) => set({ statsModalOpen }),
  setCommandModalOpen: (commandModalOpen) => set({ commandModalOpen }),
  ...createToastActions(set, get),
});
