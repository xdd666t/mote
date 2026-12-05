import { ObservableStateBase } from "@mote/core-foundation";
import type {
  AIHubProgressEvent,
  AIHubSnapshot,
  AIPlatformId,
  AIPlatformScope,
  CodexAccountRecord,
  FloatingCardState,
  RegionFilterValue,
} from "./types";

export type AIHubViewMode = "compact" | "list" | "grid";
export type PlatformSubTab = "accounts" | "instances" | "automation";
export type AIHubSortBy = "manual" | "quota_desc" | "quota_asc" | "reset_asc" | "recent";
export type AIHubHealthFilter = "healthy" | "low" | "abnormal" | "reauth" | "expiring";
export type ImportWizardTab = "file" | "local" | "oauth" | "token";
export type ExportMode = "cockpit_json" | "mote_json" | "encrypted" | "sanitized";

export const AIHubTabScopes: readonly AIPlatformScope[] = [
  "all",
  "codex",
  "antigravity",
  "workbuddy",
  "trae",
  "qoder",
  "kiro",
  "cursor",
];
export const AIHubPlatformIds: readonly AIPlatformId[] = [
  "codex",
  "antigravity",
  "workbuddy",
  "trae",
  "qoder",
  "kiro",
  "cursor",
];

export function parseHiddenPlatforms(raw: string | undefined): AIPlatformId[] {
  if (!raw || !raw.trim()) return [];
  try {
    const parsed = JSON.parse(raw) as unknown;
    if (!Array.isArray(parsed)) return [];
    const allowed = new Set<string>(AIHubPlatformIds);
    const seen = new Set<AIPlatformId>();
    const out: AIPlatformId[] = [];
    for (const item of parsed) {
      if (typeof item === "string" && allowed.has(item)) {
        const pid = item as AIPlatformId;
        if (!seen.has(pid)) {
          seen.add(pid);
          out.push(pid);
        }
      }
    }
    return out;
  } catch {
    return [];
  }
}

export function serializeHiddenPlatforms(hidden: readonly AIPlatformId[]): string {
  const allowed = new Set<string>(AIHubPlatformIds);
  const seen = new Set<AIPlatformId>();
  const normalized: AIPlatformId[] = [];
  for (const id of hidden) {
    if (allowed.has(id) && !seen.has(id)) {
      seen.add(id);
      normalized.push(id);
    }
  }
  return normalized.length === 0 ? "" : JSON.stringify(normalized);
}

export interface AIHubConfigPreset {
  readonly id: string;
  readonly name: string;
  readonly sortBy: AIHubSortBy;
  readonly currentFirst: boolean;
  readonly groupFilters: readonly string[];
  readonly tierFilters: readonly string[];
  readonly healthFilters: readonly AIHubHealthFilter[];
  readonly tagFilters: readonly string[];
}

export interface AIHubTabFilterState {
  readonly sortBy: AIHubSortBy;
  readonly searchQuery: string;
  readonly groupFilters: readonly string[];
  readonly tierFilters: readonly string[];
  readonly healthFilters: readonly AIHubHealthFilter[];
  readonly tagFilters: readonly string[];
  readonly activePresetId?: string;
  readonly presets?: readonly AIHubConfigPreset[];
}

export function createDefaultTabFilterState(): AIHubTabFilterState {
  return {
    sortBy: "manual",
    searchQuery: "",
    groupFilters: [],
    tierFilters: [],
    healthFilters: [],
    tagFilters: [],
    activePresetId: "",
    presets: [],
  };
}

function dedupeStrings(items: readonly string[]): string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const raw of items) {
    const t = raw.trim();
    if (!t || seen.has(t)) continue;
    seen.add(t);
    out.push(t);
  }
  return out;
}

function normalizeStringList(arrayVal: unknown, legacySingle: unknown): string[] {
  if (Array.isArray(arrayVal)) {
    return dedupeStrings(arrayVal.filter((v): v is string => typeof v === "string"));
  }
  if (typeof legacySingle === "string" && legacySingle.trim()) {
    return [legacySingle.trim()];
  }
  return [];
}

function normalizeHealthList(
  scope: AIPlatformScope,
  arrayVal: unknown,
  legacySingle: unknown,
): AIHubHealthFilter[] {
  const candidates: string[] = [];
  if (Array.isArray(arrayVal)) {
    for (const v of arrayVal) {
      if (typeof v === "string") candidates.push(v);
    }
  } else if (typeof legacySingle === "string" && legacySingle && legacySingle !== "all") {
    candidates.push(legacySingle);
  }
  const seen = new Set<AIHubHealthFilter>();
  const out: AIHubHealthFilter[] = [];
  for (const h of candidates) {
    if (h !== "healthy" && h !== "low" && h !== "abnormal" && h !== "reauth" && h !== "expiring") continue;
    if (h === "expiring" && scope !== "all" && scope !== "workbuddy") continue;
    if (seen.has(h)) continue;
    seen.add(h);
    out.push(h);
  }
  return out;
}

function normalizeSortBy(raw: unknown): AIHubSortBy {
  return raw === "manual" || raw === "quota_desc" || raw === "quota_asc" || raw === "reset_asc" || raw === "recent"
    ? raw
    : "manual";
}

function normalizePresets(scope: AIPlatformScope, raw: unknown): AIHubConfigPreset[] {
  if (!Array.isArray(raw)) return [];
  const seen = new Set<string>();
  const out: AIHubConfigPreset[] = [];
  for (const item of raw) {
    if (!item || typeof item !== "object") continue;
    const rec = item as Record<string, unknown>;
    const id = typeof rec.id === "string" ? rec.id.trim() : "";
    const name = typeof rec.name === "string" ? rec.name.trim() : "";
    if (!id || !name || seen.has(id)) continue;
    seen.add(id);
    out.push({
      id,
      name,
      sortBy: normalizeSortBy(rec.sortBy),
      currentFirst: typeof rec.currentFirst === "boolean" ? rec.currentFirst : true,
      groupFilters: normalizeStringList(rec.groupFilters, undefined),
      tierFilters: normalizeStringList(rec.tierFilters, undefined),
      healthFilters: normalizeHealthList(scope, rec.healthFilters, undefined),
      tagFilters: normalizeStringList(rec.tagFilters, undefined),
    });
  }
  return out;
}

function samePresets(a: readonly AIHubConfigPreset[] | undefined, b: readonly AIHubConfigPreset[] | undefined): boolean {
  const la = a ?? [];
  const lb = b ?? [];
  if (la.length !== lb.length) return false;
  for (let i = 0; i < la.length; i++) {
    const x = la[i]!;
    const y = lb[i]!;
    if (
      x.id !== y.id ||
      x.name !== y.name ||
      x.sortBy !== y.sortBy ||
      x.currentFirst !== y.currentFirst ||
      !sameStringArray(x.groupFilters, y.groupFilters) ||
      !sameStringArray(x.tierFilters, y.tierFilters) ||
      !sameStringArray(x.healthFilters, y.healthFilters) ||
      !sameStringArray(x.tagFilters, y.tagFilters)
    ) {
      return false;
    }
  }
  return true;
}

function sameStringArray(a: readonly string[], b: readonly string[]): boolean {
  if (a.length !== b.length) return false;
  for (let i = 0; i < a.length; i++) {
    if (a[i] !== b[i]) return false;
  }
  return true;
}

export function sanitizeTabFilterState(
  scope: AIPlatformScope,
  raw: Record<string, unknown>,
): AIHubTabFilterState {
  const sortBy = normalizeSortBy(raw.sortBy);
  const presets = normalizePresets(scope, raw.presets);
  const rawActiveId = typeof raw.activePresetId === "string" ? raw.activePresetId.trim() : "";
  const activePresetId = rawActiveId && presets.some((p) => p.id === rawActiveId) ? rawActiveId : "";

  return {
    sortBy,
    searchQuery: typeof raw.searchQuery === "string" ? raw.searchQuery : "",
    groupFilters: normalizeStringList(raw.groupFilters, raw.groupFilter),
    tierFilters: normalizeStringList(raw.tierFilters, raw.tierFilter),
    healthFilters: normalizeHealthList(scope, raw.healthFilters, raw.healthFilter),
    tagFilters: normalizeStringList(raw.tagFilters, raw.tagFilter),
    activePresetId,
    presets,
  };
}

export function isDefaultTabFilterState(s: AIHubTabFilterState): boolean {
  return (
    s.sortBy === "manual" &&
    s.searchQuery === "" &&
    s.groupFilters.length === 0 &&
    s.tierFilters.length === 0 &&
    s.healthFilters.length === 0 &&
    s.tagFilters.length === 0 &&
    !s.activePresetId &&
    (s.presets?.length ?? 0) === 0
  );
}

export function serializeTabFilterState(s: AIHubTabFilterState): string {
  return isDefaultTabFilterState(s) ? "" : JSON.stringify(s);
}

export function parseTabFilterState(scope: AIPlatformScope, raw: string): AIHubTabFilterState {
  if (!raw) return createDefaultTabFilterState();
  try {
    const parsed = JSON.parse(raw) as unknown;
    if (!parsed || typeof parsed !== "object") return createDefaultTabFilterState();
    return sanitizeTabFilterState(scope, parsed as Record<string, unknown>);
  } catch {
    return createDefaultTabFilterState();
  }
}

export interface MetaEditTarget {
  readonly platform: AIPlatformId;
  readonly id: string;
  readonly label: string;
  readonly notes: string;
  readonly tags: readonly string[];
  readonly groupId: string;
  readonly codexApiKeyRecord?: CodexAccountRecord;
}

export interface DeleteConfirmTarget {
  readonly platform: AIPlatformId;
  readonly ids: readonly string[];
  readonly label: string;
}

export interface AccountDetailTarget {
  readonly platform: AIPlatformId;
  readonly id: string;
  readonly section?: "all" | "models";
}

export interface LaunchDialogTarget {
  readonly platform: AIPlatformId;
  readonly accountId: string;
  readonly accountLabel: string;
}

export interface BackupDialogOptions {
  readonly initialTab?: "export" | "backups";
  readonly initialMode?: ExportMode;
  readonly platform?: AIPlatformScope;
  readonly accountIds?: readonly string[];
  readonly singleAccountLabel?: string;
}

export class AIHubState extends ObservableStateBase {
  public snapshot: AIHubSnapshot | null = null;
  public loading = true;
  public refreshingAll = false;
  public reconciling = false;
  public batchBusy = false;

  public activePlatform: AIPlatformScope = "all";
  public hiddenPlatforms: readonly AIPlatformId[] = [];
  public platformSubTab: PlatformSubTab = "accounts";
  public viewMode: AIHubViewMode = "grid";
  public currentFirst = true;
  public floatingCardState: FloatingCardState = {
    visible: false,
    alwaysOnTop: true,
    opacity: 1.0,
    supported: false,
  };
  private tabFilters: Record<AIPlatformScope, AIHubTabFilterState> = {
    all: createDefaultTabFilterState(),
    codex: createDefaultTabFilterState(),
    antigravity: createDefaultTabFilterState(),
    workbuddy: createDefaultTabFilterState(),
    trae: createDefaultTabFilterState(),
    qoder: createDefaultTabFilterState(),
    kiro: createDefaultTabFilterState(),
    cursor: createDefaultTabFilterState(),
  };
  public regionFilters: Readonly<Record<"trae" | "qoder", RegionFilterValue>> = {
    trae: "all",
    qoder: "all",
  };

  public get activeTabFilter(): AIHubTabFilterState {
    return this.tabFilters[this.activePlatform];
  }

  public get sortBy(): AIHubSortBy {
    return this.activeTabFilter.sortBy;
  }

  public get searchQuery(): string {
    return this.activeTabFilter.searchQuery;
  }

  public get groupFilters(): readonly string[] {
    return this.activeTabFilter.groupFilters;
  }

  public get tierFilters(): readonly string[] {
    return this.activeTabFilter.tierFilters;
  }

  public get healthFilters(): readonly AIHubHealthFilter[] {
    return this.activeTabFilter.healthFilters;
  }

  public get tagFilters(): readonly string[] {
    return this.activeTabFilter.tagFilters;
  }

  public get configPresets(): readonly AIHubConfigPreset[] {
    return this.activeTabFilter.presets ?? [];
  }

  public get activePresetId(): string {
    return this.activeTabFilter.activePresetId ?? "";
  }

  public getTabFilterState(scope: AIPlatformScope): AIHubTabFilterState {
    return this.tabFilters[scope];
  }

  public selectedKeys: ReadonlySet<string> = new Set();
  public progress: AIHubProgressEvent | null = null;

  public busyRefreshKey: string | null = null;
  public busySwitchKey: string | null = null;
  public busyCheckinId: string | null = null;
  public busyInstanceId: string | null = null;
  public busyWakeupId: string | null = null;
  public importingPlatform: AIPlatformId | null = null;

  public importDialogOpen = false;
  public importDialogPlatform: AIPlatformId = "codex";
  public importDialogTab: ImportWizardTab = "file";

  public backupDialogOpen = false;
  public backupDialogOptions: BackupDialogOptions = {};

  public recycleBinOpen = false;
  public switchHistoryOpen = false;
  public groupManagerOpen = false;
  public tagManagerOpen = false;
  public settingsDialogOpen = false;

  public detailTarget: AccountDetailTarget | null = null;
  public metaEditTarget: MetaEditTarget | null = null;
  public deleteTarget: DeleteConfirmTarget | null = null;
  public launchDialogTarget: LaunchDialogTarget | null = null;

  public setSnapshot(snap: AIHubSnapshot): void {
    this.snapshot = snap;
    this.loading = false;
    if (this.selectedKeys.size > 0) {
      const valid = new Set<string>();
      for (const a of snap.codexAccounts) valid.add(`codex:${a.id}`);
      for (const a of snap.antigravityAccounts) valid.add(`antigravity:${a.id}`);
      for (const a of snap.workBuddyAccounts) valid.add(`workbuddy:${a.id}`);
      for (const a of snap.traeAccounts ?? []) valid.add(`trae:${a.id}`);
      for (const a of snap.qoderAccounts ?? []) valid.add(`qoder:${a.id}`);
      for (const a of snap.kiroAccounts ?? []) valid.add(`kiro:${a.id}`);
      for (const a of snap.cursorAccounts ?? []) valid.add(`cursor:${a.id}`);
      const next = new Set<string>();
      for (const k of this.selectedKeys) {
        if (valid.has(k)) next.add(k);
      }
      this.selectedKeys = next;
    }
    this.notify();
  }

  public setLoading(v: boolean): void {
    this.loading = v;
    this.notify();
  }

  public setRefreshingAll(v: boolean): void {
    this.refreshingAll = v;
    this.notify();
  }

  public setReconciling(v: boolean): void {
    this.reconciling = v;
    this.notify();
  }

  public setBatchBusy(v: boolean): void {
    this.batchBusy = v;
    this.notify();
  }

  public setActivePlatform(scope: AIPlatformScope): void {
    if (this.activePlatform !== scope) {
      this.activePlatform = scope;
      if (scope === "all") {
        this.platformSubTab = "accounts";
      }
      this.selectedKeys = new Set();
      this.notify();
    }
  }

  public setHiddenPlatforms(ids: readonly AIPlatformId[]): boolean {
    const allowed = new Set<string>(AIHubPlatformIds);
    const seen = new Set<AIPlatformId>();
    const next: AIPlatformId[] = [];
    for (const id of ids) {
      if (allowed.has(id) && !seen.has(id)) {
        seen.add(id);
        next.push(id);
      }
    }
    if (sameStringArray(this.hiddenPlatforms, next)) return false;
    this.hiddenPlatforms = next;
    this.notify();
    return true;
  }

  public setPlatformSubTab(tab: PlatformSubTab): void {
    if (this.platformSubTab === tab) return;
    this.platformSubTab = tab;
    this.notify();
  }

  public setRegionFilter(platform: "trae" | "qoder", value: RegionFilterValue): void {
    if (this.regionFilters[platform] === value) return;
    this.regionFilters = { ...this.regionFilters, [platform]: value };
    this.notify();
  }

  public setCurrentFirst(enabled: boolean): void {
    if (this.currentFirst === enabled) return;
    this.currentFirst = enabled;
    this.notify();
  }

  public setFloatingCardState(next: FloatingCardState): void {
    this.floatingCardState = next;
    this.notify();
  }

  public setBusyInstanceId(id: string | null): void {
    this.busyInstanceId = id;
    this.notify();
  }

  public setBusyWakeupId(id: string | null): void {
    this.busyWakeupId = id;
    this.notify();
  }

  public setLaunchDialogTarget(target: LaunchDialogTarget | null): void {
    this.launchDialogTarget = target;
    this.notify();
  }

  public setViewMode(mode: AIHubViewMode): void {
    if (this.viewMode === mode) return;
    this.viewMode = mode;
    this.notify();
  }

  public setTabFilterState(scope: AIPlatformScope, patch: Partial<AIHubTabFilterState>): boolean {
    const prev = this.tabFilters[scope];
    const next = sanitizeTabFilterState(scope, { ...prev, ...patch } as unknown as Record<string, unknown>);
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
    this.tabFilters = { ...this.tabFilters, [scope]: next };
    this.notify();
    return true;
  }

  public setSortBy(sort: AIHubSortBy, scope: AIPlatformScope = this.activePlatform): void {
    this.setTabFilterState(scope, { sortBy: sort });
  }

  public setSearchQuery(q: string, scope: AIPlatformScope = this.activePlatform): void {
    this.setTabFilterState(scope, { searchQuery: q });
  }

  public setGroupFilters(gids: readonly string[], scope: AIPlatformScope = this.activePlatform): void {
    this.setTabFilterState(scope, { groupFilters: gids });
  }

  public setTierFilters(tiers: readonly string[], scope: AIPlatformScope = this.activePlatform): void {
    this.setTabFilterState(scope, { tierFilters: tiers });
  }

  public setHealthFilters(healths: readonly AIHubHealthFilter[], scope: AIPlatformScope = this.activePlatform): void {
    this.setTabFilterState(scope, { healthFilters: healths });
  }

  public setTagFilters(tags: readonly string[], scope: AIPlatformScope = this.activePlatform): void {
    this.setTabFilterState(scope, { tagFilters: tags });
  }

  public resetFilters(scope: AIPlatformScope = this.activePlatform): void {
    this.setTabFilterState(scope, {
      searchQuery: "",
      groupFilters: [],
      tierFilters: [],
      healthFilters: [],
      tagFilters: [],
    });
  }

  public toggleSelect(platform: AIPlatformId, id: string): void {
    const key = `${platform}:${id}`;
    const next = new Set(this.selectedKeys);
    if (next.has(key)) next.delete(key);
    else next.add(key);
    this.selectedKeys = next;
    this.notify();
  }

  public selectMany(keys: readonly string[]): void {
    this.selectedKeys = new Set(keys);
    this.notify();
  }

  public clearSelection(): void {
    if (this.selectedKeys.size === 0) return;
    this.selectedKeys = new Set();
    this.notify();
  }

  public setProgress(ev: AIHubProgressEvent | null): void {
    this.progress = ev;
    this.notify();
  }

  public setBusyRefreshKey(key: string | null): void {
    this.busyRefreshKey = key;
    this.notify();
  }

  public setBusySwitchKey(key: string | null): void {
    this.busySwitchKey = key;
    this.notify();
  }

  public setBusyCheckinId(id: string | null): void {
    this.busyCheckinId = id;
    this.notify();
  }

  public setImportingPlatform(p: AIPlatformId | null): void {
    this.importingPlatform = p;
    this.notify();
  }

  public openImportDialog(platform: AIPlatformId = "codex", tab: ImportWizardTab = "file"): void {
    this.importDialogPlatform = platform;
    this.importDialogTab = tab;
    this.importDialogOpen = true;
    this.notify();
  }

  public closeImportDialog(): void {
    this.importDialogOpen = false;
    this.notify();
  }

  public openBackupDialog(opts: BackupDialogOptions = {}): void {
    this.backupDialogOptions = opts;
    this.backupDialogOpen = true;
    this.notify();
  }

  public closeBackupDialog(): void {
    this.backupDialogOpen = false;
    this.notify();
  }

  public setRecycleBinOpen(open: boolean): void {
    this.recycleBinOpen = open;
    this.notify();
  }

  public setSwitchHistoryOpen(open: boolean): void {
    this.switchHistoryOpen = open;
    this.notify();
  }

  public setGroupManagerOpen(open: boolean): void {
    this.groupManagerOpen = open;
    this.notify();
  }

  public setTagManagerOpen(open: boolean): void {
    this.tagManagerOpen = open;
    this.notify();
  }

  public renameTagInFilters(platform: AIPlatformId, oldName: string, newName: string): AIPlatformScope[] {
    const oldLower = oldName.trim().toLowerCase();
    const cleanNew = newName.trim();
    if (!oldLower || !cleanNew || oldName === cleanNew) return [];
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
    const affected: AIPlatformScope[] = [];
    for (const scope of [platform, "all"] as const) {
      const cur = this.getTabFilterState(scope);
      const tf = replaceList(cur.tagFilters);
      let presetsChanged = false;
      const nextPresets = (cur.presets ?? []).map((p) => {
        const ptf = replaceList(p.tagFilters);
        if (!ptf.changed) return p;
        presetsChanged = true;
        return { ...p, tagFilters: ptf.next };
      });
      if (tf.changed || presetsChanged) {
        this.setTabFilterState(scope, {
          ...(tf.changed ? { tagFilters: tf.next } : {}),
          ...(presetsChanged ? { presets: nextPresets } : {}),
        });
        affected.push(scope);
      }
    }
    return affected;
  }

  public setSettingsDialogOpen(open: boolean): void {
    this.settingsDialogOpen = open;
    this.notify();
  }

  public setDetailTarget(target: AccountDetailTarget | null): void {
    this.detailTarget = target;
    this.notify();
  }

  public setMetaEditTarget(target: MetaEditTarget | null): void {
    this.metaEditTarget = target;
    this.notify();
  }

  public setDeleteTarget(target: DeleteConfirmTarget | null): void {
    this.deleteTarget = target;
    this.notify();
  }
}

export function resolveMetaEditTarget(
  snap: AIHubSnapshot | null,
  platform: AIPlatformId,
  id: string,
): MetaEditTarget | null {
  if (!snap) return null;
  if (platform === "codex") {
    const acc = snap.codexAccounts.find((a) => a.id === id);
    if (!acc) return null;
    return { platform, id: acc.id, label: acc.displayName || acc.email, notes: acc.notes ?? "", tags: acc.tags ?? [], groupId: acc.groupId ?? "", codexApiKeyRecord: acc.authMode === "apikey" ? acc : undefined };
  }
  const pick = (acc: { readonly id: string; readonly notes?: string; readonly tags?: readonly string[]; readonly groupId?: string } | undefined, label: string): MetaEditTarget | null =>
    acc ? { platform, id: acc.id, label, notes: acc.notes ?? "", tags: acc.tags ?? [], groupId: acc.groupId ?? "" } : null;
  if (platform === "antigravity") {
    const acc = snap.antigravityAccounts.find((a) => a.id === id);
    return pick(acc, acc?.email || acc?.displayName || id);
  }
  if (platform === "workbuddy") {
    const acc = snap.workBuddyAccounts.find((a) => a.id === id);
    return pick(acc, acc?.nickname || acc?.email || acc?.uid || id);
  }
  if (platform === "trae") {
    const acc = (snap.traeAccounts ?? []).find((a) => a.id === id);
    return pick(acc, acc?.nickname || acc?.email || acc?.userId || id);
  }
  if (platform === "qoder") {
    const acc = (snap.qoderAccounts ?? []).find((a) => a.id === id);
    return pick(acc, acc?.displayName || acc?.email || acc?.userId || id);
  }
  if (platform === "kiro") {
    const acc = (snap.kiroAccounts ?? []).find((a) => a.id === id);
    return pick(acc, acc?.email || acc?.userId || id);
  }
  const acc = (snap.cursorAccounts ?? []).find((a) => a.id === id);
  return pick(acc, acc?.email || acc?.name || acc?.authId || id);
}
