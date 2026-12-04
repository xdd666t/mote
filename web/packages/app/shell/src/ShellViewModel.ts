import type { AppEnvironment } from "@mote/app-desktop-ipc";
import type { LocalFileRef } from "@mote/core-foundation";
import { MainRouteIds, MoteRoutes, type FileRelayPayload, type MainRouteId } from "@mote/core-navigation";
import { OperationTraceKeys } from "@mote/core-persistence";
import { showMoteToast } from "@mote/core-design-system";
import type { AIHubSnapshot, EngineHubSnapshot, JobRecord } from "@mote/domain";
import { ShellState } from "./ShellState";

export class ShellViewModel {
  public readonly state = new ShellState();
  private readonly env: AppEnvironment;
  private readonly unsubs: Array<() => void> = [];

  public constructor(env: AppEnvironment) {
    this.env = env;
    this.hydrateLocalTrace();
    this.bindEvents();
    void this.bootstrap();
  }

  private hydrateLocalTrace(): void {
    const savedRoute = this.env.traceManager.get(OperationTraceKeys.shellActiveRoute);
    if (MoteRoutes.some((r) => r.id === savedRoute)) {
      this.state.setRoute(savedRoute as MainRouteId);
    }
    const collapsed = this.env.traceManager.get(OperationTraceKeys.shellSidebarCollapsed) === "true";
    this.state.setSidebarCollapsed(collapsed);
  }

  private bindEvents(): void {
    this.unsubs.push(
      this.env.backend.subscribe("jobs.updated", (payload) => {
        const data = payload as { job?: JobRecord; activeCount?: number };
        if (data.job) {
          this.state.upsertJob(data.job, data.activeCount ?? this.state.activeJobCount);
          if (data.job.status === "succeeded" && data.job.outputPath) {
            void this.env.backend
              .registerLocalFiles([data.job.outputPath])
              .then((refs) => {
                if (refs.length > 0) this.state.addToFileTray(refs, data.job?.title);
              })
              .catch(() => {});
          }
        }
      }),
      this.env.backend.subscribe("jobs.snapshot", (payload) => {
        const data = payload as { jobs?: JobRecord[]; activeCount?: number };
        this.state.setJobs(data.jobs ?? [], data.activeCount ?? 0);
      }),
      this.env.backend.subscribe("engines.updated", (payload) => {
        if (payload && typeof payload === "object") {
          this.state.setEnginesSnapshot(payload as unknown as EngineHubSnapshot);
        }
      }),
      this.env.backend.subscribe("aihub.updated", (payload) => {
        const snap = payload as unknown as AIHubSnapshot;
        if (snap?.summary) {
          this.state.setQuotaSummary(snap.summary);
        }
      }),
    );
  }

  private async bootstrap(): Promise<void> {
    await this.env.traceManager.hydrateFromBackend();
    this.hydrateLocalTrace();

    const [hostRes, jobsRes, enginesRes, aiRes] = await Promise.allSettled([
      this.env.backend.call("host.windowStatus", {}),
      this.env.backend.call("jobs.snapshot", {}),
      this.env.backend.call("engines.snapshot", {}),
      this.env.backend.call("aihub.snapshot", {}),
    ]);
    if (hostRes.status === "fulfilled" && hostRes.value) {
      if (hostRes.value.httpBaseUrl) {
        this.env.backend.setHttpBaseUrl(hostRes.value.httpBaseUrl);
      }
      this.state.setHostMeta(hostRes.value.appVersion, hostRes.value.platformKey);
    }
    if (jobsRes.status === "fulfilled" && jobsRes.value) {
      this.state.setJobs((jobsRes.value.jobs as JobRecord[]) ?? [], jobsRes.value.activeCount ?? 0);
    }
    if (enginesRes.status === "fulfilled" && enginesRes.value) {
      this.state.setEnginesSnapshot(enginesRes.value as unknown as EngineHubSnapshot);
    }
    if (aiRes.status === "fulfilled" && aiRes.value) {
      const snap = aiRes.value as unknown as AIHubSnapshot;
      if (snap.summary) {
        this.state.setQuotaSummary(snap.summary);
      }
    }
  }

  public navigate(route: MainRouteId, opts?: { highlightEngineId?: string }): void {
    this.state.setRoute(route, opts?.highlightEngineId);
    this.env.traceManager.set(OperationTraceKeys.shellActiveRoute, route);
  }

  public relayToWorkshop(payload: Omit<FileRelayPayload, "id">): void {
    const full: FileRelayPayload = {
      ...payload,
      id: `relay-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`,
    };
    if (full.files.length > 0) {
      this.state.addToFileTray(full.files, full.sourceLabel);
    }
    this.state.setPendingRelay(full);
    this.navigate(full.targetRoute);
  }

  public consumeRelay(route: MainRouteId): FileRelayPayload | null {
    const cur = this.state.pendingRelay;
    if (!cur || cur.targetRoute !== route) return null;
    this.state.setPendingRelay(null);
    return cur;
  }

  public async stageBrowserFiles(files: FileList | readonly File[], openDropPicker = true): Promise<LocalFileRef[]> {
    const list = Array.from(files);
    if (list.length === 0) return [];
    this.state.setStagingDrop(true);
    this.state.setDragActive(false);
    try {
      const refs = await this.env.backend.stageFiles(list);
      this.state.addToFileTray(refs, "拖拽投递");
      if (openDropPicker) {
        this.state.setDroppedFiles(refs);
      } else {
        this.state.setStagingDrop(false);
      }
      return refs;
    } catch (err) {
      this.state.setStagingDrop(false);
      showMoteToast(err instanceof Error ? err.message : "暂存本地文件失败");
      return [];
    }
  }

  public async pickNativeFiles(openDropPicker = true): Promise<LocalFileRef[]> {
    try {
      const res = await this.env.backend.call("host.pickFiles", { title: "选择本地文件投递到 Mote" });
      if (!res.paths || res.paths.length === 0) return [];
      const refs = await this.env.backend.registerLocalFiles(res.paths);
      if (refs.length > 0) {
        this.state.addToFileTray(refs, "本地选取");
        if (openDropPicker) {
          this.state.setDroppedFiles(refs);
        }
      }
      return refs;
    } catch {
      return [];
    }
  }

  public toggleSidebar(): void {
    const next = !this.state.sidebarCollapsed;
    this.state.setSidebarCollapsed(next);
    this.env.traceManager.set(OperationTraceKeys.shellSidebarCollapsed, String(next));
  }

  public async cancelJob(jobId: string): Promise<void> {
    await this.env.backend.call("jobs.cancel", { jobId });
  }

  public async clearCompletedJobs(): Promise<void> {
    await this.env.backend.call("jobs.clearCompleted", {});
  }

  public openPath(path: string): void {
    void this.env.backend.call("host.showInFolder", { path }).catch(() => {});
  }

  public minimizeWindow(): void {
    void this.env.backend.call("host.minimizeWindow", {}).catch(() => {});
  }

  public maximizeWindow(): void {
    void this.env.backend.call("host.maximizeWindow", {}).catch(() => {});
  }

  public closeWindow(): void {
    void this.env.backend.call("host.closeWindow", {}).catch(() => {});
  }

  public startWindowDrag(): void {
    this.env.backend.startWindowDrag();
  }

  public dispose(): void {
    for (const unsub of this.unsubs) {
      unsub();
    }
  }
}

export function getDefaultRouteMeta(route: MainRouteId) {
  return MoteRoutes.find((r) => r.id === route) ?? MoteRoutes[0]!;
}

export { MainRouteIds };
