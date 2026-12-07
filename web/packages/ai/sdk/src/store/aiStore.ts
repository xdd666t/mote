import {
  createScopedStoreContext,
  createStore,
  type DisposableStoreApi,
} from "@mote/core-foundation";
import type { BackendClient } from "@mote/app-desktop-ipc";
import type {
  CheckinLogRecord,
  CheckinState,
  GlobalAISettings,
  OAuthSessionView,
  OverviewSnapshot,
  PlatformSnapshot,
  ProgressEvent,
  ProxyBindingConfig,
  SwitchOptions,
  SwitchResult,
} from "../types";
import {
  DefaultAccountTabFilterState,
  applyConfigPresetSelection,
  buildDeletedConfigPreset,
  buildSavedConfigPreset,
  type AccountTabFilterState,
} from "../filters";

export type PlatformSubTab = "accounts" | "instances" | "automation";
export type AIViewMode = "grid" | "compact" | "list";

export type AIDialogRequest =
  | { readonly kind: "import"; readonly platform: string; readonly initialTab?: "file" | "local" | "oauth" | "token" }
  | {
      readonly kind: "export";
      readonly initialTab?: "export" | "backups";
      readonly platform?: string;
      readonly accountIds?: readonly string[];
      readonly singleAccountLabel?: string;
    }
  | { readonly kind: "detail"; readonly platform: string; readonly accountId: string; readonly section?: "all" | "models" }
  | { readonly kind: "meta"; readonly platform: string; readonly accountId: string }
  | { readonly kind: "launch"; readonly platform: string; readonly accountId: string; readonly accountLabel?: string }
  | { readonly kind: "delete_confirm"; readonly platform: string; readonly ids: readonly string[]; readonly label: string }
  | { readonly kind: "groups"; readonly platform: string }
  | { readonly kind: "tags"; readonly platform: string }
  | { readonly kind: "recycle"; readonly platform?: string }
  | { readonly kind: "history"; readonly platform?: string }
  | {
      readonly kind: "settings";
      readonly platform?: string;
      readonly initialTab?: "general" | "linkage" | "checkin";
    }
  | { readonly kind: "refresh_strategy"; readonly scope?: string }
  | {
      readonly kind: "usage_recovery";
      readonly scope?: string;
      readonly autoPrompt?: boolean;
      readonly fingerprint?: string;
    }
  | { readonly kind: "proxies"; readonly platform?: string }
  | { readonly kind: "fingerprints" }
  | { readonly kind: "instance_editor"; readonly platform: string; readonly instanceId?: string };

export interface AIStoreState {
  readonly overview: OverviewSnapshot | null;
  readonly platforms: Readonly<Record<string, PlatformSnapshot>>;
  readonly loadingOverview: boolean;
  readonly loadingPlatforms: Readonly<Record<string, boolean>>;
  readonly reconciling: boolean;
  readonly refreshingAll: boolean;
  readonly batchBusy: boolean;
  readonly importingPlatform: string | null;
  readonly busyAccountIds: Readonly<Record<string, boolean>>;
  readonly busySwitchKey: string | null;
  readonly busyRefreshKey: string | null;
  readonly busyCheckinId: string | null;
  readonly progress: ProgressEvent | null;
  readonly viewMode: AIViewMode;
  readonly currentFirst: boolean;
  readonly platformSubTabs: Readonly<Record<string, PlatformSubTab>>;
  readonly tabFilters: Readonly<Record<string, AccountTabFilterState>>;
  readonly selectedIds: Readonly<Record<string, readonly string[]>>;
  readonly activeDialog: AIDialogRequest | null;
  readonly lastError: string | null;

  // Queries & refreshes
  readonly loadOverview: () => Promise<OverviewSnapshot | null>;
  readonly loadPlatform: (platform: string) => Promise<PlatformSnapshot | null>;
  readonly reconcileAll: () => Promise<OverviewSnapshot | null>;
  readonly reconcilePlatform: (platform: string) => Promise<PlatformSnapshot | null>;

  // Account operations
  readonly importLocal: (platform: string, target?: string) => Promise<PlatformSnapshot>;
  readonly importAllLocal: () => Promise<{ readonly importedCount: number; readonly overview: OverviewSnapshot }>;
  readonly importTokens: (
    platform: string,
    rawText: string,
    opts?: { readonly partitionKey?: string; readonly refreshAfter?: boolean },
  ) => Promise<Record<string, unknown>>;
  readonly switchAccount: (opts: SwitchOptions) => Promise<SwitchResult>;
  readonly refreshAccount: (platform: string, id: string, force?: boolean) => Promise<PlatformSnapshot>;
  readonly refreshAll: (
    scope?: string,
    visibleKeys?: readonly string[],
    force?: boolean,
  ) => Promise<{ taskId: string }>;
  readonly refreshActiveOnForeground: (scope?: string) => Promise<{ refreshed: number }>;
  readonly recomputeLiveQuota: () => Promise<{ changedPlatforms: string[] }>;
  readonly batchRefresh: (platform: string, ids: readonly string[], force?: boolean) => Promise<{ taskId: string }>;
  readonly deleteAccounts: (platform: string, ids: readonly string[]) => Promise<PlatformSnapshot>;
  readonly reorderAccounts: (platform: string, orderedIds: readonly string[]) => Promise<PlatformSnapshot>;
  readonly updateAccountMeta: (
    platform: string,
    id: string,
    patch: { groupId?: string; tags?: readonly string[]; notes?: string },
  ) => Promise<PlatformSnapshot>;
  readonly batchUpdateTags: (
    platform: string,
    ids: readonly string[],
    tags: readonly string[],
    mode: "add" | "remove" | "replace",
  ) => Promise<PlatformSnapshot>;
  readonly batchAssignGroup: (
    platform: string,
    ids: readonly string[],
    groupId: string,
  ) => Promise<PlatformSnapshot>;
  readonly stopClient: (platform: string, target?: string) => Promise<PlatformSnapshot>;
  readonly launchClient: (platform: string, target?: string) => Promise<PlatformSnapshot>;
  readonly restartClient: (platform: string, target?: string) => Promise<PlatformSnapshot>;

  // OAuth & Checkin
  readonly startOAuth: (
    platform: string,
    opts?: { mode?: string; reauthAccountId?: string; extra?: Record<string, unknown> },
  ) => Promise<OAuthSessionView>;
  readonly submitOAuthCallback: (platform: string, loginId: string, callbackUrl: string) => Promise<void>;
  readonly cancelOAuth: (loginId?: string) => Promise<void>;
  readonly getCheckinStatus: (platform: string, id: string) => Promise<CheckinState>;
  readonly performCheckin: (platform: string, id: string) => Promise<CheckinState>;
  readonly performCheckinAll: (platform: string, trigger?: string) => Promise<CheckinLogRecord>;

  // Groups, tags, settings, bindings
  readonly upsertGroup: (platform: string, name: string, id?: string) => Promise<PlatformSnapshot>;
  readonly deleteGroup: (platform: string, id: string) => Promise<PlatformSnapshot>;
  readonly upsertTag: (platform: string, name: string, id?: string) => Promise<PlatformSnapshot>;
  readonly deleteTag: (platform: string, id: string) => Promise<PlatformSnapshot>;
  readonly updateGlobalSettings: (next: GlobalAISettings) => Promise<GlobalAISettings>;
  readonly togglePrivacyMode: () => Promise<boolean>;
  readonly updatePlatformSettings: (platform: string, settings: Record<string, unknown>) => Promise<PlatformSnapshot>;
  readonly setAccountProxy: (
    platform: string,
    accountId: string,
    binding: ProxyBindingConfig,
  ) => Promise<PlatformSnapshot>;
  readonly setAccountFingerprint: (
    platform: string,
    accountId: string,
    profileId: string,
  ) => Promise<PlatformSnapshot>;

  // Local UI state
  readonly setViewMode: (mode: AIViewMode) => void;
  readonly cycleViewMode: () => AIViewMode;
  readonly setCurrentFirst: (enabled: boolean) => void;
  readonly setPlatformSubTab: (platform: string, tab: PlatformSubTab) => void;
  readonly setTabFilter: (platform: string, filter: AccountTabFilterState) => void;
  readonly resetTabFilter: (platform: string) => void;
  readonly selectConfigPreset: (platform: string, presetId: string) => AccountTabFilterState;
  readonly saveConfigPreset: (platform: string, name: string, overwriteId?: string) => AccountTabFilterState;
  readonly deleteConfigPreset: (platform: string, presetId: string) => AccountTabFilterState;
  readonly toggleSelectAccount: (platform: string, id: string) => void;
  readonly selectAllAccounts: (platform: string, ids: readonly string[]) => void;
  readonly clearSelection: (platform: string) => void;
  readonly openDialog: (dialog: AIDialogRequest) => void;
  readonly closeDialog: () => void;
  readonly clearProgress: () => void;
}

export type AIStoreApi = DisposableStoreApi<AIStoreState>;

export function createAIStore(backend: BackendClient): AIStoreApi {
  const unsubs: Array<() => void> = [];
  let clearProgressTimer: ReturnType<typeof setTimeout> | null = null;
  let overviewInFlight: Promise<OverviewSnapshot | null> | null = null;
  const platformInFlight = new Map<string, Promise<PlatformSnapshot | null>>();

  const setBusy = (
    set: (fn: (s: AIStoreState) => Partial<AIStoreState>) => void,
    accountId: string,
    busy: boolean,
  ) => {
    set((s) => {
      const next = { ...s.busyAccountIds };
      if (busy) next[accountId] = true;
      else delete next[accountId];
      return { busyAccountIds: next };
    });
  };

  const applyPlatformSnap = (
    set: (fn: (s: AIStoreState) => Partial<AIStoreState>) => void,
    snap: PlatformSnapshot,
  ): PlatformSnapshot => {
    const key = snap.platform.toLowerCase();
    set((s) => {
      const cur = s.platforms[key];
      if (cur && cur.revision > snap.revision) return {};
      return { platforms: { ...s.platforms, [key]: snap }, lastError: null };
    });
    return snap;
  };

  const store = createStore<AIStoreState>((set, get) => ({
    overview: null,
    platforms: {},
    loadingOverview: false,
    loadingPlatforms: {},
    reconciling: false,
    refreshingAll: false,
    batchBusy: false,
    importingPlatform: null,
    busyAccountIds: {},
    busySwitchKey: null,
    busyRefreshKey: null,
    busyCheckinId: null,
    progress: null,
    viewMode: "grid",
    currentFirst: true,
    platformSubTabs: {},
    tabFilters: {},
    selectedIds: {},
    activeDialog: null,
    lastError: null,

    async loadOverview() {
      if (overviewInFlight) return overviewInFlight;
      set({ loadingOverview: true });
      overviewInFlight = (async () => {
        try {
          const res = (await backend.call("ai.getOverview", {})) as unknown as OverviewSnapshot;
          set({ overview: res, loadingOverview: false, lastError: null });
          return res;
        } catch (err) {
          set({ loadingOverview: false, lastError: err instanceof Error ? err.message : String(err) });
          return null;
        } finally {
          overviewInFlight = null;
        }
      })();
      return overviewInFlight;
    },

    async loadPlatform(platform) {
      const key = platform.trim().toLowerCase();
      const existing = platformInFlight.get(key);
      if (existing) return existing;
      set((s) => ({ loadingPlatforms: { ...s.loadingPlatforms, [key]: true } }));
      const req = (async () => {
        try {
          const res = (await backend.call("ai.getPlatformSnapshot", { platform: key })) as unknown as PlatformSnapshot;
          applyPlatformSnap(set, res);
          set((s) => ({ loadingPlatforms: { ...s.loadingPlatforms, [key]: false } }));
          return res;
        } catch (err) {
          set((s) => ({
            loadingPlatforms: { ...s.loadingPlatforms, [key]: false },
            lastError: err instanceof Error ? err.message : String(err),
          }));
          return null;
        } finally {
          platformInFlight.delete(key);
        }
      })();
      platformInFlight.set(key, req);
      return req;
    },

    async reconcileAll() {
      set({ reconciling: true });
      try {
        const res = (await backend.call("ai.reconcileAll", {})) as unknown as OverviewSnapshot;
        set({ overview: res, lastError: null });
        return res;
      } finally {
        set({ reconciling: false });
      }
    },

    async reconcilePlatform(platform) {
      const key = platform.trim().toLowerCase();
      set({ reconciling: true });
      try {
        const res = (await backend.call("ai.reconcilePlatform", {
          platform: key,
        })) as unknown as PlatformSnapshot;
        return applyPlatformSnap(set, res);
      } finally {
        set({ reconciling: false });
      }
    },

    async importLocal(platform, target) {
      const key = platform.trim().toLowerCase();
      set({ importingPlatform: key });
      try {
        const res = (await backend.call("ai.importLocal", {
          platform: key,
          target,
        })) as unknown as PlatformSnapshot;
        return applyPlatformSnap(set, res);
      } finally {
        set({ importingPlatform: null });
      }
    },

    async importAllLocal() {
      set({ importingPlatform: "all" });
      try {
        const res = (await backend.call("ai.importAllLocal", {})) as unknown as {
          importedCount: number;
          overview: OverviewSnapshot;
        };
        if (res.overview) {
          set({ overview: res.overview, lastError: null });
        }
        return res;
      } finally {
        set({ importingPlatform: null });
      }
    },

    async importTokens(platform, rawText, opts) {
      const key = platform.trim().toLowerCase();
      set({ importingPlatform: key });
      try {
        const res = (await backend.call("ai.importTokens", {
          platform: key,
          rawText,
          partitionKey: opts?.partitionKey,
          refreshAfter: opts?.refreshAfter,
        })) as Record<string, unknown>;
        void get().loadPlatform(key);
        void get().loadOverview();
        return res;
      } finally {
        set({ importingPlatform: null });
      }
    },

    async switchAccount(opts) {
      const key = `${opts.platform.trim().toLowerCase()}:${opts.id}`;
      setBusy(set, opts.id, true);
      set({ busySwitchKey: key });
      try {
        const res = (await backend.call("ai.switchAccount", opts)) as unknown as SwitchResult;
        void get().loadPlatform(opts.platform);
        void get().loadOverview();
        return res;
      } finally {
        setBusy(set, opts.id, false);
        set((s) => (s.busySwitchKey === key ? { busySwitchKey: null } : {}));
      }
    },

    async refreshAccount(platform, id, force = true) {
      const plat = platform.trim().toLowerCase();
      const key = `${plat}:${id}`;
      setBusy(set, id, true);
      set({ busyRefreshKey: key });
      try {
        const res = (await backend.call("ai.refreshAccount", {
          platform: plat,
          id,
          force,
        })) as unknown as PlatformSnapshot;
        return applyPlatformSnap(set, res);
      } finally {
        setBusy(set, id, false);
        set((s) => (s.busyRefreshKey === key ? { busyRefreshKey: null } : {}));
      }
    },

    async refreshAll(scope, visibleKeys, force = true) {
      set({ refreshingAll: true });
      try {
        return (await backend.call("ai.refreshAll", {
          scope,
          force,
          visibleKeys: visibleKeys !== undefined ? [...visibleKeys] : undefined,
        })) as unknown as { taskId: string };
      } catch (err) {
        set({ refreshingAll: false });
        throw err;
      }
    },

    async refreshActiveOnForeground(scope) {
      return (await backend.call("ai.refreshActiveOnForeground", {
        scope,
      })) as unknown as { refreshed: number };
    },

    async recomputeLiveQuota() {
      return (await backend.call("ai.recomputeLiveQuota", {})) as unknown as {
        changedPlatforms: string[];
      };
    },

    async batchRefresh(platform, ids, force = true) {
      set({ batchBusy: true });
      try {
        return (await backend.call("ai.batchRefresh", {
          platform: platform.trim().toLowerCase(),
          ids: [...ids],
          force,
        })) as unknown as { taskId: string };
      } catch (err) {
        set({ batchBusy: false });
        throw err;
      }
    },

    async deleteAccounts(platform, ids) {
      const key = platform.trim().toLowerCase();
      const res = (await backend.call("ai.deleteAccounts", {
        platform: key,
        ids: [...ids],
      })) as unknown as PlatformSnapshot;
      get().clearSelection(key);
      return applyPlatformSnap(set, res);
    },

    async reorderAccounts(platform, orderedIds) {
      const res = (await backend.call("ai.reorderAccounts", {
        platform: platform.trim().toLowerCase(),
        orderedIds: [...orderedIds],
      })) as unknown as PlatformSnapshot;
      return applyPlatformSnap(set, res);
    },

    async updateAccountMeta(platform, id, patch) {
      const res = (await backend.call("ai.updateAccountMeta", {
        platform: platform.trim().toLowerCase(),
        id,
        groupId: patch.groupId,
        tags: patch.tags ? [...patch.tags] : undefined,
        notes: patch.notes,
      })) as unknown as PlatformSnapshot;
      return applyPlatformSnap(set, res);
    },

    async batchUpdateTags(platform, ids, tags, mode) {
      const res = (await backend.call("ai.batchUpdateTags", {
        platform: platform.trim().toLowerCase(),
        ids: [...ids],
        tags: [...tags],
        mode,
      })) as unknown as PlatformSnapshot;
      return applyPlatformSnap(set, res);
    },

    async batchAssignGroup(platform, ids, groupId) {
      const res = (await backend.call("ai.batchAssignGroup", {
        platform: platform.trim().toLowerCase(),
        ids: [...ids],
        groupId,
      })) as unknown as PlatformSnapshot;
      return applyPlatformSnap(set, res);
    },

    async stopClient(platform, target) {
      const res = (await backend.call("ai.stopClient", {
        platform: platform.trim().toLowerCase(),
        target,
      })) as unknown as PlatformSnapshot;
      return applyPlatformSnap(set, res);
    },

    async launchClient(platform, target) {
      const res = (await backend.call("ai.launchClient", {
        platform: platform.trim().toLowerCase(),
        target,
      })) as unknown as PlatformSnapshot;
      return applyPlatformSnap(set, res);
    },

    async restartClient(platform, target) {
      const res = (await backend.call("ai.restartClient", {
        platform: platform.trim().toLowerCase(),
        target,
      })) as unknown as PlatformSnapshot;
      return applyPlatformSnap(set, res);
    },

    async startOAuth(platform, opts) {
      return (await backend.call("ai.startOAuth", {
        platform: platform.trim().toLowerCase(),
        mode: opts?.mode,
        reauthAccountId: opts?.reauthAccountId,
        extra: opts?.extra,
      })) as unknown as OAuthSessionView;
    },

    async submitOAuthCallback(platform, loginId, callbackUrl) {
      await backend.call("ai.submitOAuthCallback", {
        platform: platform.trim().toLowerCase(),
        loginId,
        callbackUrl,
      });
    },

    async cancelOAuth(loginId) {
      await backend.call("ai.cancelOAuth", { loginId });
    },

    async getCheckinStatus(platform, id) {
      return (await backend.call("ai.getCheckinStatus", {
        platform: platform.trim().toLowerCase(),
        id,
      })) as unknown as CheckinState;
    },

    async performCheckin(platform, id) {
      const plat = platform.trim().toLowerCase();
      const key = `${plat}:${id}`;
      setBusy(set, id, true);
      set({ busyCheckinId: key });
      try {
        const res = (await backend.call("ai.performCheckin", {
          platform: plat,
          id,
        })) as unknown as { state: CheckinState; snapshot: PlatformSnapshot };
        if (res.snapshot) applyPlatformSnap(set, res.snapshot);
        return res.state;
      } finally {
        setBusy(set, id, false);
        set((s) => (s.busyCheckinId === key ? { busyCheckinId: null } : {}));
      }
    },

    async performCheckinAll(platform, trigger = "manual") {
      set({ batchBusy: true });
      try {
        const res = (await backend.call("ai.performCheckinAll", {
          platform: platform.trim().toLowerCase(),
          trigger,
        })) as unknown as { log: CheckinLogRecord; snapshot: PlatformSnapshot };
        if (res.snapshot) applyPlatformSnap(set, res.snapshot);
        return res.log;
      } finally {
        set({ batchBusy: false });
      }
    },

    async upsertGroup(platform, name, id) {
      const res = (await backend.call("ai.upsertGroup", {
        platform: platform.trim().toLowerCase(),
        id,
        name,
      })) as unknown as PlatformSnapshot;
      return applyPlatformSnap(set, res);
    },

    async deleteGroup(platform, id) {
      const res = (await backend.call("ai.deleteGroup", {
        platform: platform.trim().toLowerCase(),
        id,
      })) as unknown as PlatformSnapshot;
      return applyPlatformSnap(set, res);
    },

    async upsertTag(platform, name, id) {
      const res = (await backend.call("ai.upsertTag", {
        platform: platform.trim().toLowerCase(),
        id,
        name,
      })) as unknown as PlatformSnapshot;
      return applyPlatformSnap(set, res);
    },

    async deleteTag(platform, id) {
      const res = (await backend.call("ai.deleteTag", {
        platform: platform.trim().toLowerCase(),
        id,
      })) as unknown as PlatformSnapshot;
      return applyPlatformSnap(set, res);
    },

    async updateGlobalSettings(next) {
      const saved = (await backend.call(
        "ai.updateGlobalSettings",
        next as unknown as Record<string, unknown>,
      )) as unknown as GlobalAISettings;
      set((s) => {
        const nextPlatforms: Record<string, PlatformSnapshot> = {};
        for (const [k, snap] of Object.entries(s.platforms)) {
          nextPlatforms[k] = { ...snap, globalSettings: saved };
        }
        return {
          overview: s.overview ? { ...s.overview, globalSettings: saved } : s.overview,
          platforms: nextPlatforms,
        };
      });
      void get().loadOverview();
      return saved;
    },

    async togglePrivacyMode() {
      const st = get();
      const current =
        st.overview?.globalSettings ??
        Object.values(st.platforms)[0]?.globalSettings;
      if (!current) return false;
      const nextVal = !current.privacyMode;
      await st.updateGlobalSettings({ ...current, privacyMode: nextVal });
      return nextVal;
    },

    async updatePlatformSettings(platform, settings) {
      const res = (await backend.call("ai.updatePlatformSettings", {
        platform: platform.trim().toLowerCase(),
        settings,
      })) as unknown as PlatformSnapshot;
      return applyPlatformSnap(set, res);
    },

    async setAccountProxy(platform, accountId, binding) {
      const res = (await backend.call("ai.setAccountProxy", {
        platform: platform.trim().toLowerCase(),
        accountId,
        binding: binding as unknown as Record<string, unknown>,
      })) as unknown as PlatformSnapshot;
      return applyPlatformSnap(set, res);
    },

    async setAccountFingerprint(platform, accountId, profileId) {
      const res = (await backend.call("ai.setAccountFingerprint", {
        platform: platform.trim().toLowerCase(),
        accountId,
        profileId,
      })) as unknown as PlatformSnapshot;
      return applyPlatformSnap(set, res);
    },

    setViewMode(mode) {
      set({ viewMode: mode });
    },

    cycleViewMode() {
      const cur = get().viewMode;
      const next: AIViewMode = cur === "grid" ? "compact" : cur === "compact" ? "list" : "grid";
      set({ viewMode: next });
      return next;
    },

    setCurrentFirst(enabled) {
      set({ currentFirst: enabled });
    },

    setPlatformSubTab(platform, tab) {
      const key = platform.trim().toLowerCase();
      set((s) => ({ platformSubTabs: { ...s.platformSubTabs, [key]: tab } }));
    },

    setTabFilter(platform, filter) {
      const key = platform.trim().toLowerCase();
      set((s) => ({ tabFilters: { ...s.tabFilters, [key]: filter } }));
    },

    resetTabFilter(platform) {
      const key = platform.trim().toLowerCase();
      set((s) => {
        const cur = s.tabFilters[key] ?? DefaultAccountTabFilterState;
        return {
          tabFilters: {
            ...s.tabFilters,
            [key]: { ...DefaultAccountTabFilterState, presets: cur.presets },
          },
        };
      });
    },

    selectConfigPreset(platform, presetId) {
      const key = platform.trim().toLowerCase();
      const st = get();
      const cur = st.tabFilters[key] ?? DefaultAccountTabFilterState;
      const { nextFilter, nextCurrentFirst } = applyConfigPresetSelection(cur, presetId, st.currentFirst);
      set((s) => ({
        currentFirst: nextCurrentFirst,
        tabFilters: { ...s.tabFilters, [key]: nextFilter },
      }));
      return nextFilter;
    },

    saveConfigPreset(platform, name, overwriteId) {
      const key = platform.trim().toLowerCase();
      const st = get();
      const cur = st.tabFilters[key] ?? DefaultAccountTabFilterState;
      const next = buildSavedConfigPreset(cur, st.currentFirst, name, overwriteId);
      set((s) => ({ tabFilters: { ...s.tabFilters, [key]: next } }));
      return next;
    },

    deleteConfigPreset(platform, presetId) {
      const key = platform.trim().toLowerCase();
      const cur = get().tabFilters[key] ?? DefaultAccountTabFilterState;
      const next = buildDeletedConfigPreset(cur, presetId);
      set((s) => ({ tabFilters: { ...s.tabFilters, [key]: next } }));
      return next;
    },

    toggleSelectAccount(platform, id) {
      const key = platform.trim().toLowerCase();
      set((s) => {
        const cur = s.selectedIds[key] ?? [];
        const next = cur.includes(id) ? cur.filter((x) => x !== id) : [...cur, id];
        return { selectedIds: { ...s.selectedIds, [key]: next } };
      });
    },

    selectAllAccounts(platform, ids) {
      const key = platform.trim().toLowerCase();
      set((s) => ({ selectedIds: { ...s.selectedIds, [key]: [...ids] } }));
    },

    clearSelection(platform) {
      const key = platform.trim().toLowerCase();
      set((s) => ({ selectedIds: { ...s.selectedIds, [key]: [] } }));
    },

    openDialog(dialog) {
      set({ activeDialog: dialog });
    },

    closeDialog() {
      set({ activeDialog: null });
    },

    clearProgress() {
      set({ progress: null });
    },
  })) as AIStoreApi;

  unsubs.push(
    backend.subscribe("ai.overview.updated", (raw) => {
      const ov = raw as unknown as OverviewSnapshot;
      if (!ov || typeof ov !== "object") return;
      const cur = store.getState().overview;
      if (cur && cur.revision > ov.revision) return;
      store.setState({ overview: ov });
    }),
    backend.subscribe("ai.platform.updated", (raw) => {
      const snap = raw as unknown as PlatformSnapshot;
      if (!snap || typeof snap !== "object" || !snap.platform) return;
      const key = snap.platform.toLowerCase();
      const cur = store.getState().platforms[key];
      if (cur && cur.revision > snap.revision) return;
      store.setState((s) => ({ platforms: { ...s.platforms, [key]: snap } }));
    }),
    backend.subscribe("ai.progress", (raw) => {
      const ev = raw as unknown as ProgressEvent;
      if (!ev || typeof ev !== "object") return;
      if (clearProgressTimer) {
        clearTimeout(clearProgressTimer);
        clearProgressTimer = null;
      }
      store.setState((s) => ({
        progress: ev,
        refreshingAll: ev.kind === "refresh_all" ? ev.status === "running" : s.refreshingAll,
        batchBusy: ev.kind === "batch_refresh" ? ev.status === "running" : s.batchBusy,
      }));
      if (ev.status === "completed" || ev.status === "failed") {
        clearProgressTimer = setTimeout(() => {
          const cur = store.getState().progress;
          if (cur && cur.taskId === ev.taskId) {
            store.setState({ progress: null });
          }
        }, 4000);
      }
    }),
  );

  return Object.assign(store, {
    dispose() {
      if (clearProgressTimer) {
        clearTimeout(clearProgressTimer);
        clearProgressTimer = null;
      }
      for (const fn of unsubs) {
        fn();
      }
      unsubs.length = 0;
    },
  });
}

export const AIStoreContext = createScopedStoreContext<AIStoreState, AIStoreApi>("AIStore");
