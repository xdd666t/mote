import type { AppEnvironment } from "@mote/app-desktop-ipc";
import type { LocalFileRef } from "@mote/core-foundation";
import {
  getRouteMetaById,
  MainRouteIds,
  MoteRoutes,
  normalizeActiveRouteId,
  normalizePinnedRouteIds,
  parsePinnedRouteIds,
  serializePinnedRouteIds,
  type FileRelayPayload,
  type MainRouteId,
} from "@mote/core-navigation";
import { OperationTraceKeys } from "@mote/core-persistence";
import { showMoteToast } from "@mote/core-design-system";
import type { JobRecord } from "@mote/domain";
import {
  nextShellSidebarMode,
  normalizeShellSidebarMode,
  reorderVisiblePinnedRoutes,
  ShellSidebarModes,
  type ShellSidebarMode,
} from "./ShellContracts";
import { ShellLayoutSpec } from "./ShellSpecs";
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
    const savedRoute = normalizeActiveRouteId(
      this.env.traceManager.get(OperationTraceKeys.shellActiveRoute),
    );
    this.state.setRoute(savedRoute);

    const legacyHidden =
      this.env.traceManager.get(OperationTraceKeys.shellSidebarHidden) === "true";
    const savedMode = normalizeShellSidebarMode(
      this.env.traceManager.get(OperationTraceKeys.shellSidebarMode),
      legacyHidden,
    );
    this.state.setSidebarMode(savedMode);

    const rawWidth = this.env.traceManager.get(OperationTraceKeys.shellSidebarWidth);
    const parsedWidth = ShellLayoutSpec.parsePersistedSidebarWidth(rawWidth);
    this.state.setSidebarWidth(parsedWidth);
    const normalizedWidthStr = parsedWidth === null ? "" : String(parsedWidth);
    if (rawWidth !== "" && rawWidth !== normalizedWidthStr) {
      this.env.traceManager.set(OperationTraceKeys.shellSidebarWidth, normalizedWidthStr);
    }

    const rawPinned = this.env.traceManager.get(OperationTraceKeys.shellPinnedRoutes);
    const parsedPinned = parsePinnedRouteIds(rawPinned);
    this.state.setPinnedRouteIds(parsedPinned);

    const savedToolboxQuery = this.env.traceManager.get(
      OperationTraceKeys.toolboxSearchQuery,
    );
    this.state.setToolboxSearchQuery(savedToolboxQuery);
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
    );
  }

  private async bootstrap(): Promise<void> {
    await this.env.traceManager.hydrateFromBackend();
    this.hydrateLocalTrace();

    const [hostRes, jobsRes] = await Promise.allSettled([
      this.env.backend.call("host.windowStatus", {}),
      this.env.backend.call("jobs.snapshot", {}),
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
  }

  public navigate(route: MainRouteId, opts?: { highlightEngineId?: string }): void {
    const normalized = normalizeActiveRouteId(route);
    this.state.setQuickRemoveRouteId(null);
    this.state.setRoute(normalized, opts?.highlightEngineId);
    this.env.traceManager.set(OperationTraceKeys.shellActiveRoute, normalized);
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

  // --- 侧边栏三态（展开 / 单图标 / 隐藏）与拖拽调宽 ---

  public setSidebarMode(mode: ShellSidebarMode): void {
    this.state.setSidebarMode(mode);
    this.env.traceManager.set(OperationTraceKeys.shellSidebarMode, mode);
    this.env.traceManager.set(
      OperationTraceKeys.shellSidebarHidden,
      String(mode === ShellSidebarModes.hidden),
    );
  }

  public cycleSidebarMode(): void {
    this.setSidebarMode(nextShellSidebarMode(this.state.sidebarMode));
  }

  public toggleSidebarRail(): void {
    const next =
      this.state.sidebarMode === ShellSidebarModes.rail
        ? ShellSidebarModes.expanded
        : ShellSidebarModes.rail;
    this.setSidebarMode(next);
  }

  public toggleSidebarHidden(): void {
    const next = this.state.sidebarHidden
      ? ShellSidebarModes.expanded
      : ShellSidebarModes.hidden;
    this.setSidebarMode(next);
  }

  public previewSidebarWidth(width: number, viewportWidth?: number): void {
    const clamped = ShellLayoutSpec.clampSidebarWidth(width, viewportWidth);
    this.state.setSidebarWidth(clamped);
  }

  public commitSidebarWidth(width: number, viewportWidth?: number): void {
    const clamped = ShellLayoutSpec.clampSidebarWidth(width, viewportWidth);
    this.state.setSidebarWidth(clamped);
    this.env.traceManager.set(OperationTraceKeys.shellSidebarWidth, String(clamped));
  }

  public resetSidebarWidth(): void {
    this.state.setSidebarWidth(null);
    this.env.traceManager.set(OperationTraceKeys.shellSidebarWidth, "");
  }

  // --- 百宝箱固定/移除与拖拽排序 ---

  private persistPinnedRoutes(ids: readonly MainRouteId[]): void {
    this.env.traceManager.set(
      OperationTraceKeys.shellPinnedRoutes,
      serializePinnedRouteIds(ids),
    );
  }

  public pinRoute(routeId: MainRouteId): void {
    const meta = getRouteMetaById(routeId);
    if (!meta || !meta.pinEligible) return;
    if (this.state.pinnedRouteIds.includes(routeId)) return;
    const next = normalizePinnedRouteIds([...this.state.pinnedRouteIds, routeId]);
    this.state.setPinnedRouteIds(next);
    this.persistPinnedRoutes(next);
  }

  public unpinRoute(routeId: MainRouteId): void {
    if (!this.state.pinnedRouteIds.includes(routeId)) return;
    const next = normalizePinnedRouteIds(
      this.state.pinnedRouteIds.filter((id) => id !== routeId),
    );
    const wasActive = this.state.activeRoute === routeId;
    this.state.setPinnedRouteIds(next);
    this.persistPinnedRoutes(next);
    if (wasActive) {
      this.navigate(MainRouteIds.toolbox);
    }
  }

  public togglePinRoute(routeId: MainRouteId): void {
    if (this.state.pinnedRouteIds.includes(routeId)) {
      this.unpinRoute(routeId);
    } else {
      this.pinRoute(routeId);
    }
  }

  public moveVisiblePinnedRoute(oldIndex: number, newIndex: number): void {
    const reordered = reorderVisiblePinnedRoutes(
      this.state.pinnedRouteIds,
      this.state.visiblePinnedRouteIds,
      oldIndex,
      newIndex,
    );
    if (reordered.join(",") === this.state.pinnedRouteIds.join(",")) return;
    this.state.setPinnedRouteIds(reordered);
    this.persistPinnedRoutes(reordered);
  }

  public requestQuickRemove(routeId: MainRouteId): void {
    this.state.setQuickRemoveRouteId(routeId);
  }

  public dismissQuickRemove(routeId?: MainRouteId): void {
    if (!routeId || this.state.quickRemoveRouteId === routeId) {
      this.state.setQuickRemoveRouteId(null);
    }
  }

  public setToolboxSearchQuery(query: string): void {
    this.state.setToolboxSearchQuery(query);
    this.env.traceManager.set(OperationTraceKeys.toolboxSearchQuery, query);
  }

  // --- 任务与宿主窗口控制 ---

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
