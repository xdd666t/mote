import { ObservableStateBase } from "@mote/core-foundation";
import type {
  AIHubProgressEvent,
  AIHubSnapshot,
  AIPlatformId,
  AIPlatformScope,
  CodexAccountRecord,
  FloatingCardState,
} from "@mote/domain";

export type AIHubViewMode = "compact" | "list" | "grid";
export type PlatformSubTab = "accounts" | "instances" | "automation";
export type AIHubSortBy = "manual" | "quota_desc" | "quota_asc" | "reset_asc" | "recent";
export type AIHubHealthFilter = "all" | "healthy" | "low" | "reauth" | "expiring";
export type ImportWizardTab = "file" | "local" | "oauth" | "token";
export type ExportMode = "encrypted" | "sanitized";

export const AIHubTabScopes: readonly AIPlatformScope[] = ["all", "codex", "antigravity", "workbuddy"];

export interface AIHubTabFilterState {
  readonly sortBy: AIHubSortBy;
  readonly searchQuery: string;
  readonly groupFilter: string;
  readonly tierFilter: string;
  readonly healthFilter: AIHubHealthFilter;
  readonly tagFilter: string;
}

export function createDefaultTabFilterState(): AIHubTabFilterState {
  return {
    sortBy: "manual",
    searchQuery: "",
    groupFilter: "",
    tierFilter: "",
    healthFilter: "all",
    tagFilter: "",
  };
}

export function sanitizeTabFilterState(
  scope: AIPlatformScope,
  raw: Partial<Record<keyof AIHubTabFilterState, unknown>>,
): AIHubTabFilterState {
  const sortRaw = raw.sortBy;
  const sortBy: AIHubSortBy =
    sortRaw === "manual" ||
    sortRaw === "quota_desc" ||
    sortRaw === "quota_asc" ||
    sortRaw === "reset_asc" ||
    sortRaw === "recent"
      ? sortRaw
      : "manual";

  const healthRaw = raw.healthFilter;
  let healthFilter: AIHubHealthFilter =
    healthRaw === "all" ||
    healthRaw === "healthy" ||
    healthRaw === "low" ||
    healthRaw === "reauth" ||
    healthRaw === "expiring"
      ? healthRaw
      : "all";
  if (healthFilter === "expiring" && scope !== "all" && scope !== "workbuddy") {
    healthFilter = "all";
  }

  return {
    sortBy,
    searchQuery: typeof raw.searchQuery === "string" ? raw.searchQuery : "",
    groupFilter: typeof raw.groupFilter === "string" ? raw.groupFilter : "",
    tierFilter: typeof raw.tierFilter === "string" ? raw.tierFilter : "",
    healthFilter,
    tagFilter: typeof raw.tagFilter === "string" ? raw.tagFilter : "",
  };
}

export function isDefaultTabFilterState(s: AIHubTabFilterState): boolean {
  return (
    s.sortBy === "manual" &&
    s.searchQuery === "" &&
    s.groupFilter === "" &&
    s.tierFilter === "" &&
    s.healthFilter === "all" &&
    s.tagFilter === ""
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
    return sanitizeTabFilterState(scope, parsed as Partial<Record<keyof AIHubTabFilterState, unknown>>);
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
}

export class AIHubState extends ObservableStateBase {
  public snapshot: AIHubSnapshot | null = null;
  public loading = true;
  public refreshingAll = false;
  public reconciling = false;
  public batchBusy = false;

  public activePlatform: AIPlatformScope = "all";
  public platformSubTab: PlatformSubTab = "accounts";
  public viewMode: AIHubViewMode = "grid";
  public currentFirst = true;
  public floatingCardState: FloatingCardState = {
    visible: false,
    alwaysOnTop: true,
    opacity: 0.96,
    supported: false,
  };
  private tabFilters: Record<AIPlatformScope, AIHubTabFilterState> = {
    all: createDefaultTabFilterState(),
    codex: createDefaultTabFilterState(),
    antigravity: createDefaultTabFilterState(),
    workbuddy: createDefaultTabFilterState(),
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

  public get groupFilter(): string {
    return this.activeTabFilter.groupFilter;
  }

  public get tierFilter(): string {
    return this.activeTabFilter.tierFilter;
  }

  public get healthFilter(): AIHubHealthFilter {
    return this.activeTabFilter.healthFilter;
  }

  public get tagFilter(): string {
    return this.activeTabFilter.tagFilter;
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

  public setPlatformSubTab(tab: PlatformSubTab): void {
    if (this.platformSubTab === tab) return;
    this.platformSubTab = tab;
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
    const next = sanitizeTabFilterState(scope, { ...prev, ...patch });
    if (
      prev.sortBy === next.sortBy &&
      prev.searchQuery === next.searchQuery &&
      prev.groupFilter === next.groupFilter &&
      prev.tierFilter === next.tierFilter &&
      prev.healthFilter === next.healthFilter &&
      prev.tagFilter === next.tagFilter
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

  public setGroupFilter(gid: string, scope: AIPlatformScope = this.activePlatform): void {
    this.setTabFilterState(scope, { groupFilter: gid });
  }

  public setTierFilter(tier: string, scope: AIPlatformScope = this.activePlatform): void {
    this.setTabFilterState(scope, { tierFilter: tier });
  }

  public setHealthFilter(health: AIHubHealthFilter, scope: AIPlatformScope = this.activePlatform): void {
    this.setTabFilterState(scope, { healthFilter: health });
  }

  public setTagFilter(tag: string, scope: AIPlatformScope = this.activePlatform): void {
    this.setTabFilterState(scope, { tagFilter: tag });
  }

  public resetFilters(scope: AIPlatformScope = this.activePlatform): void {
    this.setTabFilterState(scope, {
      searchQuery: "",
      groupFilter: "",
      tierFilter: "",
      healthFilter: "all",
      tagFilter: "",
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
