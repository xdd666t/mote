import { ObservableStateBase } from "@mote/core-foundation";
import { MainRouteIds, type MainRouteId } from "@mote/core-navigation";
import type { EngineHubSnapshot, JobRecord, ProxyRuntimeStatus } from "@mote/domain";

export class ShellState extends ObservableStateBase {
  public activeRoute: MainRouteId = MainRouteIds.hub;
  public visitedRoutes: Set<MainRouteId> = new Set([MainRouteIds.hub]);
  public sidebarCollapsed = false;
  public commandPaletteOpen = false;
  public jobDrawerOpen = false;
  public highlightEngineId: string | null = null;
  public droppedFileNames: string[] = [];
  public dragActive = false;

  public jobs: JobRecord[] = [];
  public activeJobCount = 0;
  public enginesSnapshot: EngineHubSnapshot | null = null;
  public proxyStatus: ProxyRuntimeStatus | null = null;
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

  public setDragActive(active: boolean): void {
    if (this.dragActive !== active) {
      this.dragActive = active;
      this.notify();
    }
  }

  public setDroppedFiles(fileNames: string[]): void {
    this.droppedFileNames = fileNames;
    this.dragActive = false;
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

  public setProxyStatus(status: ProxyRuntimeStatus): void {
    this.proxyStatus = status;
    this.notify();
  }

  public setHostMeta(version: string, platformKey: string): void {
    this.appVersion = version;
    this.platformKey = platformKey;
    this.notify();
  }
}
