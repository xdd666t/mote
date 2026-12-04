import { ObservableStateBase, type LocalFileRef } from "@mote/core-foundation";
import { MainRouteIds, type FileRelayPayload, type MainRouteId } from "@mote/core-navigation";
import type { EngineHubSnapshot, JobRecord, QuotaSummary } from "@mote/domain";

export class ShellState extends ObservableStateBase {
  public activeRoute: MainRouteId = MainRouteIds.hub;
  public visitedRoutes: Set<MainRouteId> = new Set([MainRouteIds.hub]);
  public sidebarCollapsed = true;
  public commandPaletteOpen = false;
  public jobDrawerOpen = false;
  public fileTrayOpen = false;
  public highlightEngineId: string | null = null;
  public droppedFiles: LocalFileRef[] = [];
  public stagingDrop = false;
  public dragActive = false;

  public fileTray: LocalFileRef[] = [];
  public pendingRelay: FileRelayPayload | null = null;

  public jobs: JobRecord[] = [];
  public activeJobCount = 0;
  public enginesSnapshot: EngineHubSnapshot | null = null;
  public quotaSummary: QuotaSummary | null = null;
  public appVersion = "0.1.0";
  public platformKey = "windows/amd64";

  public setRoute(route: MainRouteId, highlightEngineId?: string): void {
    this.activeRoute = route;
    this.visitedRoutes.add(route);
    if (highlightEngineId !== undefined) {
      this.highlightEngineId = highlightEngineId;
    }
    this.notify();
  }

  public clearHighlightEngine(): void {
    if (this.highlightEngineId !== null) {
      this.highlightEngineId = null;
      this.notify();
    }
  }

  public setSidebarCollapsed(collapsed: boolean): void {
    if (this.sidebarCollapsed !== collapsed) {
      this.sidebarCollapsed = collapsed;
      this.notify();
    }
  }

  public setCommandPaletteOpen(open: boolean): void {
    if (this.commandPaletteOpen !== open) {
      this.commandPaletteOpen = open;
      this.notify();
    }
  }

  public setJobDrawerOpen(open: boolean): void {
    if (this.jobDrawerOpen !== open) {
      this.jobDrawerOpen = open;
      this.notify();
    }
  }

  public setFileTrayOpen(open: boolean): void {
    if (this.fileTrayOpen !== open) {
      this.fileTrayOpen = open;
      this.notify();
    }
  }

  public setDragActive(active: boolean): void {
    if (this.dragActive !== active) {
      this.dragActive = active;
      this.notify();
    }
  }

  public setStagingDrop(staging: boolean): void {
    if (this.stagingDrop !== staging) {
      this.stagingDrop = staging;
      this.notify();
    }
  }

  public setDroppedFiles(files: LocalFileRef[]): void {
    this.droppedFiles = files;
    this.dragActive = false;
    this.stagingDrop = false;
    this.notify();
  }

  public addToFileTray(files: readonly LocalFileRef[], sourceLabel?: string): void {
    if (files.length === 0) return;
    const byToken = new Map<string, LocalFileRef>();
    for (const f of files) {
      byToken.set(f.token, sourceLabel && !f.sourceLabel ? { ...f, sourceLabel } : f);
    }
    for (const existing of this.fileTray) {
      if (!byToken.has(existing.token)) {
        byToken.set(existing.token, existing);
      }
    }
    this.fileTray = Array.from(byToken.values()).slice(0, 60);
    this.notify();
  }

  public removeFromFileTray(token: string): void {
    this.fileTray = this.fileTray.filter((f) => f.token !== token);
    this.notify();
  }

  public clearFileTray(): void {
    if (this.fileTray.length > 0) {
      this.fileTray = [];
      this.notify();
    }
  }

  public setPendingRelay(payload: FileRelayPayload | null): void {
    this.pendingRelay = payload;
    this.notify();
  }

  public setJobs(jobs: JobRecord[], activeCount: number): void {
    this.jobs = jobs;
    this.activeJobCount = activeCount;
    this.notify();
  }

  public upsertJob(job: JobRecord, activeCount: number): void {
    const idx = this.jobs.findIndex((item) => item.id === job.id);
    if (idx >= 0) {
      const next = [...this.jobs];
      next[idx] = job;
      this.jobs = next;
    } else {
      this.jobs = [job, ...this.jobs].slice(0, 100);
    }
    this.activeJobCount = activeCount;
    this.notify();
  }

  public setEnginesSnapshot(snap: EngineHubSnapshot): void {
    this.enginesSnapshot = snap;
    this.notify();
  }

  public setQuotaSummary(summary: QuotaSummary): void {
    this.quotaSummary = summary;
    this.notify();
  }

  public setHostMeta(version: string, platformKey: string): void {
    this.appVersion = version;
    this.platformKey = platformKey;
    this.notify();
  }
}
