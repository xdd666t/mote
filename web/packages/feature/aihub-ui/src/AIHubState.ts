import { ObservableStateBase } from "@mote/core-foundation";
import type {
  AIHubProgressEvent,
  AIHubSnapshot,
  AIPlatformId,
  AIPlatformScope,
  CodexAccountRecord,
} from "@mote/domain";

export type AIHubViewMode = "grid" | "list";
export type AIHubSortBy = "manual" | "quota_desc" | "quota_asc" | "reset_asc" | "recent";
export type AIHubHealthFilter = "all" | "healthy" | "low" | "reauth" | "expiring";
export type ImportWizardTab = "file" | "local" | "oauth" | "token";
export type ExportMode = "encrypted" | "sanitized";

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
  public viewMode: AIHubViewMode = "grid";
  public sortBy: AIHubSortBy = "manual";
  public searchQuery = "";
  public groupFilter = "";
  public tierFilter = "";
  public healthFilter: AIHubHealthFilter = "all";
  public tagFilter = "";

  public selectedKeys: ReadonlySet<string> = new Set();
  public progress: AIHubProgressEvent | null = null;

  public busyRefreshKey: string | null = null;
  public busySwitchKey: string | null = null;
  public busyCheckinId: string | null = null;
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
      this.groupFilter = "";
      this.tierFilter = "";
      this.selectedKeys = new Set();
      this.notify();
    }
  }

  public setViewMode(mode: AIHubViewMode): void {
    if (this.viewMode === mode) return;
    this.viewMode = mode;
    this.notify();
  }

  public setSortBy(sort: AIHubSortBy): void {
    if (this.sortBy === sort) return;
    this.sortBy = sort;
    this.notify();
  }

  public setSearchQuery(q: string): void {
    if (this.searchQuery === q) return;
    this.searchQuery = q;
    this.notify();
  }

  public setGroupFilter(gid: string): void {
    if (this.groupFilter === gid) return;
    this.groupFilter = gid;
    this.notify();
  }

  public setTierFilter(tier: string): void {
    if (this.tierFilter === tier) return;
    this.tierFilter = tier;
    this.notify();
  }

  public setHealthFilter(health: AIHubHealthFilter): void {
    if (this.healthFilter === health) return;
    this.healthFilter = health;
    this.notify();
  }

  public setTagFilter(tag: string): void {
    if (this.tagFilter === tag) return;
    this.tagFilter = tag;
    this.notify();
  }

  public resetFilters(): void {
    if (
      this.searchQuery === "" &&
      this.groupFilter === "" &&
      this.tierFilter === "" &&
      this.healthFilter === "all" &&
      this.tagFilter === ""
    ) {
      return;
    }
    this.searchQuery = "";
    this.groupFilter = "";
    this.tierFilter = "";
    this.healthFilter = "all";
    this.tagFilter = "";
    this.notify();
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
