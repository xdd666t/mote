import type { AppEnvironment } from "@mote/app-desktop-ipc";
import { MainRouteIds, MoteRoutes, type MainRouteId } from "@mote/core-navigation";
import { OperationTraceKeys } from "@mote/core-persistence";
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
