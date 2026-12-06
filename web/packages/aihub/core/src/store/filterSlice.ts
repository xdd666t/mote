import type { AppEnvironment } from "@mote/app-desktop-ipc";
import { showMoteToast } from "@mote/core-design-system";
import { collectScopedTags } from "../accountFilters";
import { AIHubTraceKeys, type AIHubTraceKey } from "../generated/traceKeys";
import type { AIHubSnapshot, AIPlatformId, AIPlatformScope, RegionFilterValue } from "../types";
import {
  AIHubTabScopes,
  createDefaultTabFilterState,
  parseTabFilterState,
  samePresets,
  sameStringArray,
  sanitizeTabFilterState,
  serializeTabFilterState,
  type AIHubConfigPreset,
  type AIHubHealthFilter,
  type AIHubSortBy,
  type AIHubTabFilterState,
  type AIHubViewMode,
  type PlatformSubTab,
} from "./types";

const TabFilterTraceKeyMap: Record<AIPlatformScope, AIHubTraceKey> = {
  all: AIHubTraceKeys.aihubTabFilterAll,
  codex: AIHubTraceKeys.aihubTabFilterCodex,
  antigravity: AIHubTraceKeys.aihubTabFilterAntigravity,
  workbuddy: AIHubTraceKeys.aihubTabFilterWorkbuddy,
  trae: AIHubTraceKeys.aihubTabFilterTrae,
  qoder: AIHubTraceKeys.aihubTabFilterQoder,
  kiro: AIHubTraceKeys.aihubTabFilterKiro,
  cursor: AIHubTraceKeys.aihubTabFilterCursor,
};

export interface AIHubFilterSlice {
  readonly platformSubTabs: Readonly<Record<AIPlatformId, PlatformSubTab>>;
  readonly viewMode: AIHubViewMode;
  readonly currentFirst: boolean;
  readonly tabFilters: Readonly<Record<AIPlatformScope, AIHubTabFilterState>>;
  readonly regionFilters: Readonly<Record<"trae" | "qoder", RegionFilterValue>>;
  readonly selectedKeys: ReadonlySet<string>;

  readonly getTabFilterState: (scope: AIPlatformScope) => AIHubTabFilterState;
  readonly setPlatformSubTab: (platform: AIPlatformId, tab: PlatformSubTab) => void;
  readonly setRegionFilter: (platform: "trae" | "qoder", value: RegionFilterValue) => void;
  readonly setCurrentFirst: (enabled: boolean) => void;
  readonly setViewMode: (mode: AIHubViewMode) => void;
  readonly cycleViewMode: () => void;

  readonly setSortBy: (scope: AIPlatformScope, sort: AIHubSortBy) => void;
  readonly setSearchQuery: (scope: AIPlatformScope, query: string) => void;
  readonly setGroupFilters: (scope: AIPlatformScope, groupIds: readonly string[]) => void;
  readonly toggleGroupFilter: (scope: AIPlatformScope, groupId: string) => void;
  readonly setTierFilters: (scope: AIPlatformScope, tiers: readonly string[]) => void;
  readonly toggleTierFilter: (scope: AIPlatformScope, tier: string) => void;
  readonly setHealthFilters: (scope: AIPlatformScope, healths: readonly AIHubHealthFilter[]) => void;
  readonly toggleHealthFilter: (scope: AIPlatformScope, health: AIHubHealthFilter) => void;
  readonly setTagFilters: (scope: AIPlatformScope, tags: readonly string[]) => void;
  readonly toggleTagFilter: (scope: AIPlatformScope, tag: string) => void;
  readonly resetFilters: (scope: AIPlatformScope) => void;
  readonly selectConfigPreset: (scope: AIPlatformScope, presetId: string) => void;
  readonly saveConfigPreset: (scope: AIPlatformScope, name: string, overwriteId?: string) => void;
  readonly deleteConfigPreset: (scope: AIPlatformScope, presetId: string) => void;

  readonly toggleSelect: (platform: AIPlatformId, id: string) => void;
  readonly selectMany: (keys: readonly string[]) => void;
  readonly clearSelection: () => void;
  readonly clearSelectionForPlatform: (platform: AIPlatformId) => void;

  readonly renameTagInFilters: (platform: AIPlatformId, oldName: string, newName: string) => void;
  readonly hydrateFromTrace: () => void;
  readonly reconcileFiltersWithSnapshot: (snap: AIHubSnapshot) => void;
}

export function createInitialPlatformSubTabs(): Record<AIPlatformId, PlatformSubTab> {
  return {
    codex: "accounts",
    antigravity: "accounts",
    workbuddy: "accounts",
    trae: "accounts",
    qoder: "accounts",
    kiro: "accounts",
    cursor: "accounts",
  };
}

export function createInitialTabFilters(): Record<AIPlatformScope, AIHubTabFilterState> {
  return {
    all: createDefaultTabFilterState(),
    codex: createDefaultTabFilterState(),
    antigravity: createDefaultTabFilterState(),
    workbuddy: createDefaultTabFilterState(),
    trae: createDefaultTabFilterState(),
    qoder: createDefaultTabFilterState(),
    kiro: createDefaultTabFilterState(),
    cursor: createDefaultTabFilterState(),
  };
}

export function createAIHubFilterSlice(
  env: AppEnvironment,
  set: (
    partial:
      | Partial<AIHubFilterSlice>
      | ((prev: AIHubFilterSlice & { readonly snapshot: AIHubSnapshot | null }) => Partial<AIHubFilterSlice>),
  ) => void,
  get: () => AIHubFilterSlice & { readonly snapshot: AIHubSnapshot | null },
): AIHubFilterSlice {
  const writeTraceBatch = (updates: Partial<Record<AIHubTraceKey, string>>): void => {
    if (typeof env.traceManager.setBatch === "function") {
      env.traceManager.setBatch(updates);
      return;
    }
    for (const [k, v] of Object.entries(updates)) {
      if (typeof v === "string") {
        env.traceManager.set(k as AIHubTraceKey, v);
      }
    }
  };

  const persistTabFilter = (scope: AIPlatformScope): void => {
    const key = TabFilterTraceKeyMap[scope];
    env.traceManager.set(key, serializeTabFilterState(get().tabFilters[scope]));
  };

  const applyTabFilterLocal = (
    scope: AIPlatformScope,
    patch: Partial<AIHubTabFilterState>,
  ): boolean => {
    const prev = get().tabFilters[scope];
    const next = sanitizeTabFilterState(scope, {
      ...prev,
      ...patch,
    } as unknown as Record<string, unknown>);
    if (
      prev.sortBy === next.sortBy &&
      prev.searchQuery === next.searchQuery &&
      (prev.activePresetId ?? "") === (next.activePresetId ?? "") &&
      sameStringArray(prev.groupFilters, next.groupFilters) &&
      sameStringArray(prev.tierFilters, next.tierFilters) &&
      sameStringArray(prev.healthFilters, next.healthFilters) &&
      sameStringArray(prev.tagFilters, next.tagFilters) &&
      samePresets(prev.presets, next.presets)
    ) {
      return false;
    }
    set((s) => ({
      tabFilters: { ...s.tabFilters, [scope]: next },
    }));
    return true;
  };

  const reconcileFiltersWithSnapshot = (snap: AIHubSnapshot): void => {
    const stalePatches: Partial<Record<AIHubTraceKey, string>> = {};
    for (const scope of AIHubTabScopes) {
      const cur = get().tabFilters[scope];
      const scopedGroups =
        scope === "all" ? snap.groups : snap.groups.filter((g) => g.platform === scope);
      const validGroupIds = new Set(scopedGroups.map((g) => g.id));
      const validTags = new Set(
        collectScopedTags(
          scope,
          snap.codexAccounts,
          snap.antigravityAccounts,
          snap.workBuddyAccounts,
          snap.tags,
          {
            trae: snap.traeAccounts,
            qoder: snap.qoderAccounts,
            kiro: snap.kiroAccounts,
            cursor: snap.cursorAccounts,
          },
        ),
      );
      const patch: {
        groupFilters?: readonly string[];
        tagFilters?: readonly string[];
        presets?: readonly AIHubConfigPreset[];
      } = {};
      if (cur.groupFilters.length > 0) {
        const nextGroups = cur.groupFilters.filter(
          (gid) => gid === "__ungrouped__" || validGroupIds.has(gid),
        );
        if (nextGroups.length !== cur.groupFilters.length) {
          patch.groupFilters = nextGroups;
        }
      }
      if (cur.tagFilters.length > 0) {
        const nextTags = cur.tagFilters.filter((t) => validTags.has(t));
        if (nextTags.length !== cur.tagFilters.length) {
          patch.tagFilters = nextTags;
        }
      }
      const existingPresets = cur.presets ?? [];
      if (existingPresets.length > 0) {
        let presetsChanged = false;
        const nextPresets = existingPresets.map((preset) => {
          const nextPresetGroups = preset.groupFilters.filter(
            (gid) => gid === "__ungrouped__" || validGroupIds.has(gid),
          );
          const nextPresetTags = preset.tagFilters.filter((t) => validTags.has(t));
          if (
            nextPresetGroups.length !== preset.groupFilters.length ||
            nextPresetTags.length !== preset.tagFilters.length
          ) {
            presetsChanged = true;
            return {
              ...preset,
              groupFilters: nextPresetGroups,
              tagFilters: nextPresetTags,
            };
          }
          return preset;
        });
        if (presetsChanged) {
          patch.presets = nextPresets;
        }
      }
      if (
        patch.groupFilters !== undefined ||
        patch.tagFilters !== undefined ||
        patch.presets !== undefined
      ) {
        applyTabFilterLocal(scope, patch);
        stalePatches[TabFilterTraceKeyMap[scope]] = serializeTabFilterState(get().tabFilters[scope]);
      }
    }
    if (Object.keys(stalePatches).length > 0) {
      writeTraceBatch(stalePatches);
    }
  };

  const setViewMode = (mode: AIHubViewMode): void => {
    if (get().viewMode !== mode) {
      set({ viewMode: mode });
    }
    env.traceManager.set(AIHubTraceKeys.aihubViewMode, mode);
  };

  const setGroupFilters = (scope: AIPlatformScope, groupIds: readonly string[]): void => {
    applyTabFilterLocal(scope, { groupFilters: groupIds });
    persistTabFilter(scope);
  };

  const setTierFilters = (scope: AIPlatformScope, tiers: readonly string[]): void => {
    applyTabFilterLocal(scope, { tierFilters: tiers });
    persistTabFilter(scope);
  };

  const setHealthFilters = (
    scope: AIPlatformScope,
    healths: readonly AIHubHealthFilter[],
  ): void => {
    applyTabFilterLocal(scope, { healthFilters: healths });
    persistTabFilter(scope);
  };

  const setTagFilters = (scope: AIPlatformScope, tags: readonly string[]): void => {
    applyTabFilterLocal(scope, { tagFilters: tags });
    persistTabFilter(scope);
  };

  return {
    platformSubTabs: createInitialPlatformSubTabs(),
    viewMode: "grid",
    currentFirst: true,
    tabFilters: createInitialTabFilters(),
    regionFilters: { trae: "all", qoder: "all" },
    selectedKeys: new Set(),

    getTabFilterState: (scope) => get().tabFilters[scope],

    setPlatformSubTab: (platform, tab) => {
      if (get().platformSubTabs[platform] === tab) return;
      set((prev) => ({
        platformSubTabs: { ...prev.platformSubTabs, [platform]: tab },
      }));
    },

    setRegionFilter: (platform, value) => {
      if (get().regionFilters[platform] === value) return;
      set((prev) => ({ regionFilters: { ...prev.regionFilters, [platform]: value } }));
    },

    setCurrentFirst: (enabled) => {
      if (get().currentFirst !== enabled) set({ currentFirst: enabled });
    },

    setViewMode,

    cycleViewMode: () => {
      const order: readonly AIHubViewMode[] = ["grid", "compact", "list"];
      const idx = order.indexOf(get().viewMode);
      setViewMode(order[(idx + 1) % order.length] ?? "grid");
    },

    setSortBy: (scope, sort) => {
      applyTabFilterLocal(scope, { sortBy: sort });
      persistTabFilter(scope);
    },

    setSearchQuery: (scope, query) => {
      applyTabFilterLocal(scope, { searchQuery: query });
      persistTabFilter(scope);
    },

    setGroupFilters,

    toggleGroupFilter: (scope, groupId) => {
      const cur = get().tabFilters[scope].groupFilters;
      const next = cur.includes(groupId) ? cur.filter((id) => id !== groupId) : [...cur, groupId];
      setGroupFilters(scope, next);
    },

    setTierFilters,

    toggleTierFilter: (scope, tier) => {
      const cur = get().tabFilters[scope].tierFilters;
      const next = cur.includes(tier) ? cur.filter((t) => t !== tier) : [...cur, tier];
      setTierFilters(scope, next);
    },

    setHealthFilters,

    toggleHealthFilter: (scope, health) => {
      const cur = get().tabFilters[scope].healthFilters;
      const next = cur.includes(health) ? cur.filter((h) => h !== health) : [...cur, health];
      setHealthFilters(scope, next);
    },

    setTagFilters,

    toggleTagFilter: (scope, tag) => {
      const cur = get().tabFilters[scope].tagFilters;
      const next = cur.includes(tag) ? cur.filter((t) => t !== tag) : [...cur, tag];
      setTagFilters(scope, next);
    },

    resetFilters: (scope) => {
      applyTabFilterLocal(scope, {
        searchQuery: "",
        groupFilters: [],
        tierFilters: [],
        healthFilters: [],
        tagFilters: [],
      });
      persistTabFilter(scope);
    },

    selectConfigPreset: (scope, presetId) => {
      const cur = get().tabFilters[scope];
      if (!presetId) {
        applyTabFilterLocal(scope, {
          activePresetId: "",
          sortBy: "manual",
          groupFilters: [],
          tierFilters: [],
          healthFilters: [],
          tagFilters: [],
        });
        if (!get().currentFirst) set({ currentFirst: true });
        persistTabFilter(scope);
        return;
      }
      const target = (cur.presets ?? []).find((p) => p.id === presetId);
      if (!target) return;
      const snap = get().snapshot;
      let nextGroups = [...target.groupFilters];
      let nextTags = [...target.tagFilters];
      if (snap) {
        const scopedGroups =
          scope === "all" ? snap.groups : snap.groups.filter((g) => g.platform === scope);
        const validGroupIds = new Set(scopedGroups.map((g) => g.id));
        const validTags = new Set(
          collectScopedTags(
            scope,
            snap.codexAccounts,
            snap.antigravityAccounts,
            snap.workBuddyAccounts,
            snap.tags,
            {
              trae: snap.traeAccounts,
              qoder: snap.qoderAccounts,
              kiro: snap.kiroAccounts,
              cursor: snap.cursorAccounts,
            },
          ),
        );
        nextGroups = nextGroups.filter((gid) => gid === "__ungrouped__" || validGroupIds.has(gid));
        nextTags = nextTags.filter((t) => validTags.has(t));
      }
      applyTabFilterLocal(scope, {
        activePresetId: target.id,
        sortBy: target.sortBy,
        groupFilters: nextGroups,
        tierFilters: [...target.tierFilters],
        healthFilters: [...target.healthFilters],
        tagFilters: nextTags,
      });
      if (get().currentFirst !== target.currentFirst) {
        set({ currentFirst: target.currentFirst });
      }
      persistTabFilter(scope);
    },

    saveConfigPreset: (scope, name, overwriteId) => {
      const cleanName = name.trim();
      if (!cleanName) return;
      const cur = get().tabFilters[scope];
      const existing = cur.presets ?? [];
      const snapshot = {
        sortBy: cur.sortBy,
        currentFirst: get().currentFirst,
        groupFilters: [...cur.groupFilters],
        tierFilters: [...cur.tierFilters],
        healthFilters: [...cur.healthFilters],
        tagFilters: [...cur.tagFilters],
      };
      if (overwriteId && existing.some((p) => p.id === overwriteId)) {
        const nextPresets = existing.map((p) =>
          p.id === overwriteId ? { ...p, name: cleanName, ...snapshot } : p,
        );
        applyTabFilterLocal(scope, { presets: nextPresets, activePresetId: overwriteId });
        persistTabFilter(scope);
        showMoteToast(`已保存配置「${cleanName}」`);
        return;
      }
      const newId = `preset_${Date.now().toString(36)}_${Math.random().toString(36).slice(2, 6)}`;
      const nextPresets = [...existing, { id: newId, name: cleanName, ...snapshot }];
      applyTabFilterLocal(scope, { presets: nextPresets, activePresetId: newId });
      persistTabFilter(scope);
      showMoteToast(`已保存新配置「${cleanName}」`);
    },

    deleteConfigPreset: (scope, presetId) => {
      const cur = get().tabFilters[scope];
      const existing = cur.presets ?? [];
      const removed = existing.find((p) => p.id === presetId);
      if (!removed) return;
      const nextPresets = existing.filter((p) => p.id !== presetId);
      const nextActiveId = cur.activePresetId === presetId ? "" : (cur.activePresetId ?? "");
      applyTabFilterLocal(scope, { presets: nextPresets, activePresetId: nextActiveId });
      persistTabFilter(scope);
      showMoteToast(`已删除配置「${removed.name}」`);
    },

    toggleSelect: (platform, id) => {
      const key = `${platform}:${id}`;
      set((prev) => {
        const next = new Set(prev.selectedKeys);
        if (next.has(key)) next.delete(key);
        else next.add(key);
        return { selectedKeys: next };
      });
    },

    selectMany: (keys) => {
      set((prev) => {
        const next = new Set(prev.selectedKeys);
        for (const k of keys) next.add(k);
        return { selectedKeys: next };
      });
    },

    clearSelection: () => {
      if (get().selectedKeys.size === 0) return;
      set({ selectedKeys: new Set() });
    },

    clearSelectionForPlatform: (platform) => {
      const prefix = `${platform}:`;
      const cur = get().selectedKeys;
      let changed = false;
      const next = new Set<string>();
      for (const k of cur) {
        if (k.startsWith(prefix)) changed = true;
        else next.add(k);
      }
      if (changed) set({ selectedKeys: next });
    },

    renameTagInFilters: (platform, oldName, newName) => {
      const oldLower = oldName.trim().toLowerCase();
      const cleanNew = newName.trim();
      if (!oldLower || !cleanNew || oldName === cleanNew) return;
      const replaceList = (list: readonly string[]): { changed: boolean; next: string[] } => {
        let changed = false;
        const out: string[] = [];
        const seen = new Set<string>();
        for (const item of list) {
          const mapped = item.trim().toLowerCase() === oldLower ? cleanNew : item;
          if (mapped !== item) changed = true;
          const k = mapped.toLowerCase();
          if (!seen.has(k)) {
            seen.add(k);
            out.push(mapped);
          }
        }
        return { changed, next: out };
      };
      for (const scope of [platform, "all"] as const) {
        const cur = get().tabFilters[scope];
        const tf = replaceList(cur.tagFilters);
        let presetsChanged = false;
        const nextPresets = (cur.presets ?? []).map((p) => {
          const ptf = replaceList(p.tagFilters);
          if (!ptf.changed) return p;
          presetsChanged = true;
          return { ...p, tagFilters: ptf.next };
        });
        if (tf.changed || presetsChanged) {
          applyTabFilterLocal(scope, {
            ...(tf.changed ? { tagFilters: tf.next } : {}),
            ...(presetsChanged ? { presets: nextPresets } : {}),
          });
          persistTabFilter(scope);
        }
      }
    },

    hydrateFromTrace: () => {
      const savedView = env.traceManager.get(AIHubTraceKeys.aihubViewMode);
      if (savedView === "grid" || savedView === "list" || savedView === "compact") {
        if (get().viewMode !== savedView) {
          set({ viewMode: savedView });
        }
      }
      for (const scope of AIHubTabScopes) {
        const raw = env.traceManager.get(TabFilterTraceKeyMap[scope]);
        applyTabFilterLocal(scope, parseTabFilterState(scope, raw));
      }
      const snap = get().snapshot;
      if (snap) {
        reconcileFiltersWithSnapshot(snap);
      }
    },

    reconcileFiltersWithSnapshot,
  };
}
