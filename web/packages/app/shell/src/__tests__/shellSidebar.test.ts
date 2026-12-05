import { beforeEach, describe, expect, it, vi } from "vitest";
import type { AppEnvironment } from "@mote/app-desktop-ipc";
import { DefaultPinnedRouteIds, MainRouteIds } from "@mote/core-navigation";
import { OperationTraceKeys, OperationTraceManager, type TraceBackendTransport } from "@mote/core-persistence";
import {
  buildSideNavItems,
  filterToolboxRoutes,
  ShellLayoutSpec,
  ShellSidebarModes,
  ShellViewModel,
  SideNavItemStatus,
  sideNavItemTranslationY,
} from "../index";

function installMemoryLocalStorage() {
  const store = new Map<string, string>();
  const mockStorage: Storage = {
    get length() {
      return store.size;
    },
    clear: () => store.clear(),
    getItem: (key: string) => store.get(key) ?? null,
    key: (index: number) => Array.from(store.keys())[index] ?? null,
    removeItem: (key: string) => {
      store.delete(key);
    },
    setItem: (key: string, value: string) => {
      store.set(key, String(value));
    },
  };
  Object.defineProperty(window, "localStorage", { value: mockStorage, configurable: true });
}

function createTestEnv(): {
  env: AppEnvironment;
  traceSetSpy: ReturnType<typeof vi.spyOn>;
} {
  const backend = {
    call: vi.fn(async (method: string) => {
      if (method === "trace.snapshot") return {};
      if (method === "host.windowStatus") {
        return { appVersion: "0.2.0", platformKey: "windows/amd64" };
      }
      if (method === "jobs.snapshot") {
        return { jobs: [], activeCount: 0 };
      }
      return {};
    }),
    subscribe: vi.fn(() => () => {}),
    setHttpBaseUrl: vi.fn(),
    startWindowDrag: vi.fn(),
    stageFiles: vi.fn(async () => []),
    registerLocalFiles: vi.fn(async () => []),
  };
  const traceManager = new OperationTraceManager({
    backend: backend as unknown as TraceBackendTransport,
  });
  const traceSetSpy = vi.spyOn(traceManager, "set");
  return {
    env: {
      backend,
      traceManager,
    } as unknown as AppEnvironment,
    traceSetSpy,
  };
}

describe("ShellLayoutSpec & sideNavItemTranslationY", () => {
  it("computes responsive widths and clamps against viewport minContentWidth", () => {
    expect(ShellLayoutSpec.forWidth(1280).sidebarWidth).toBe(208);
    expect(ShellLayoutSpec.forWidth(1280).compactSidebar).toBe(false);

    expect(ShellLayoutSpec.forWidth(900).sidebarWidth).toBe(178);
    expect(ShellLayoutSpec.forWidth(900).compactSidebar).toBe(true);

    // 700px 视口下 minContentWidth=480 -> 最大侧栏宽 220px
    expect(ShellLayoutSpec.maxSidebarWidthForViewport(700)).toBe(220);
    expect(ShellLayoutSpec.forWidth(700, 320).sidebarWidth).toBe(220);

    // 低于 minSidebarWidth 钳制为 156px
    expect(ShellLayoutSpec.forWidth(1280, 90).sidebarWidth).toBe(156);
    expect(ShellLayoutSpec.forWidth(1280, 170).compactSidebar).toBe(true);
    // 单图标侧边栏模式固定 60px 且 iconOnly=true
    const railSpec = ShellLayoutSpec.forWidth(1280, 260, ShellSidebarModes.rail);
    expect(railSpec.iconOnly).toBe(true);
    expect(railSpec.sidebarWidth).toBe(60);
  });

  it("parses persisted sidebar width and falls back to null on blank/invalid input", () => {
    expect(ShellLayoutSpec.parsePersistedSidebarWidth("")).toBeNull();
    expect(ShellLayoutSpec.parsePersistedSidebarWidth("   ")).toBeNull();
    expect(ShellLayoutSpec.parsePersistedSidebarWidth("NaN")).toBeNull();
    expect(ShellLayoutSpec.parsePersistedSidebarWidth("-20")).toBeNull();
    expect(ShellLayoutSpec.parsePersistedSidebarWidth("248")).toBe(248);
    expect(ShellLayoutSpec.parsePersistedSidebarWidth("999")).toBe(360);
  });

  it("shifts sibling items smoothly during pointer drag", () => {
    const step = 51;
    // 拖拽第 0 项到第 2 项位置
    expect(sideNavItemTranslationY("aihub", "aihub", 0, 2, 102, step, 0)).toBe(102);
    expect(sideNavItemTranslationY("vision", "aihub", 0, 2, 102, step, 1)).toBe(-step);
    expect(sideNavItemTranslationY("doc", "aihub", 0, 2, 102, step, 2)).toBe(-step);
    expect(sideNavItemTranslationY("media", "aihub", 0, 2, 102, step, 3)).toBe(0);

    // 拖拽第 3 项到第 1 项位置
    expect(sideNavItemTranslationY("vision", "media", 3, 1, -100, step, 1)).toBe(step);
    expect(sideNavItemTranslationY("doc", "media", 3, 1, -100, step, 2)).toBe(step);
    expect(sideNavItemTranslationY("aihub", "media", 3, 1, -100, step, 0)).toBe(0);
  });
});

describe("ShellViewModel sidebar & toolbox orchestration", () => {
  beforeEach(() => {
    installMemoryLocalStorage();
  });

  it("defaults to expanded sidebar with all 6 workshops pinned", () => {
    const { env } = createTestEnv();
    const vm = new ShellViewModel(env);

    expect(vm.state.sidebarHidden).toBe(false);
    expect(vm.state.sidebarWidth).toBeNull();
    expect(vm.state.pinnedRouteIds).toEqual(DefaultPinnedRouteIds);
    expect(vm.state.sideNavItems.map((i) => i.routeId)).toEqual(DefaultPinnedRouteIds);

    vm.dispose();
    env.traceManager.dispose();
  });

  it("previews sidebar width without persisting, commits on release, and resets on double click", () => {
    const { env, traceSetSpy } = createTestEnv();
    const vm = new ShellViewModel(env);
    traceSetSpy.mockClear();

    vm.previewSidebarWidth(264, 1280);
    expect(vm.state.sidebarWidth).toBe(264);
    expect(traceSetSpy).not.toHaveBeenCalled();

    vm.commitSidebarWidth(280, 1280);
    expect(vm.state.sidebarWidth).toBe(280);
    expect(traceSetSpy).toHaveBeenCalledWith(OperationTraceKeys.shellSidebarWidth, "280");

    vm.resetSidebarWidth();
    expect(vm.state.sidebarWidth).toBeNull();
    expect(traceSetSpy).toHaveBeenCalledWith(OperationTraceKeys.shellSidebarWidth, "");

    vm.dispose();
    env.traceManager.dispose();
  });

  it("toggles sidebar hidden state and persists to trace", () => {
    const { env, traceSetSpy } = createTestEnv();
    const vm = new ShellViewModel(env);
    traceSetSpy.mockClear();

    vm.toggleSidebarHidden();
    expect(vm.state.sidebarHidden).toBe(true);
    expect(traceSetSpy).toHaveBeenCalledWith(OperationTraceKeys.shellSidebarHidden, "true");

    vm.toggleSidebarHidden();
    expect(vm.state.sidebarHidden).toBe(false);
    expect(traceSetSpy).toHaveBeenCalledWith(OperationTraceKeys.shellSidebarHidden, "false");

    vm.dispose();
    env.traceManager.dispose();
  });

  it("cycles sidebar mode expanded -> rail -> hidden -> expanded and persists to trace", () => {
    const { env, traceSetSpy } = createTestEnv();
    const vm = new ShellViewModel(env);
    expect(vm.state.sidebarMode).toBe(ShellSidebarModes.expanded);
    traceSetSpy.mockClear();

    vm.cycleSidebarMode();
    expect(vm.state.sidebarMode).toBe(ShellSidebarModes.rail);
    expect(vm.state.sidebarRail).toBe(true);
    expect(vm.state.sidebarHidden).toBe(false);
    expect(traceSetSpy).toHaveBeenCalledWith(OperationTraceKeys.shellSidebarMode, "rail");

    vm.cycleSidebarMode();
    expect(vm.state.sidebarMode).toBe(ShellSidebarModes.hidden);
    expect(vm.state.sidebarHidden).toBe(true);
    expect(traceSetSpy).toHaveBeenCalledWith(OperationTraceKeys.shellSidebarMode, "hidden");
    expect(traceSetSpy).toHaveBeenCalledWith(OperationTraceKeys.shellSidebarHidden, "true");

    vm.cycleSidebarMode();
    expect(vm.state.sidebarMode).toBe(ShellSidebarModes.expanded);
    expect(traceSetSpy).toHaveBeenCalledWith(OperationTraceKeys.shellSidebarMode, "expanded");

    // 持久化单图标模式后重载恢复仍保持 rail，且 doc 导航短名为 Office
    vm.setSidebarMode(ShellSidebarModes.rail);
    const vmRestored = new ShellViewModel(env);
    expect(vmRestored.state.sidebarMode).toBe(ShellSidebarModes.rail);
    expect(vmRestored.state.sideNavItems.find((i) => i.routeId === MainRouteIds.doc)?.label).toBe("Office");

    vm.dispose();
    vmRestored.dispose();
    env.traceManager.dispose();
  });

  it("reorders pinned workshops and persists the new sequence", () => {
    const { env } = createTestEnv();
    const vm = new ShellViewModel(env);

    // 将 index 0 (aihub) 拖到 index 2 (doc) 之后 -> newIndex = 3
    vm.moveVisiblePinnedRoute(0, 3);
    expect(vm.state.pinnedRouteIds).toEqual([
      MainRouteIds.vision,
      MainRouteIds.doc,
      MainRouteIds.aihub,
      MainRouteIds.media,
      MainRouteIds.sysgeek,
      MainRouteIds.engines,
    ]);
    expect(env.traceManager.get(OperationTraceKeys.shellPinnedRoutes)).toBe(
      "vision,doc,aihub,media,sysgeek,engines",
    );

    vm.dispose();
    env.traceManager.dispose();
  });

  it("unpins active route with graceful fallback to toolbox and shows transient entry when reopened", () => {
    const { env } = createTestEnv();
    const vm = new ShellViewModel(env);

    vm.navigate(MainRouteIds.doc);
    expect(vm.state.activeRoute).toBe(MainRouteIds.doc);

    vm.unpinRoute(MainRouteIds.doc);
    expect(vm.state.pinnedRouteIds).not.toContain(MainRouteIds.doc);
    expect(vm.state.activeRoute).toBe(MainRouteIds.toolbox);

    // 从百宝箱或命令面板打开未固定工坊 -> 侧边栏临时呈现，但不污染已固定列表
    vm.navigate(MainRouteIds.doc);
    expect(vm.state.activeRoute).toBe(MainRouteIds.doc);
    expect(vm.state.pinnedRouteIds).not.toContain(MainRouteIds.doc);
    const items = buildSideNavItems(vm.state.pinnedRouteIds, vm.state.activeRoute);
    const transient = items.find((i) => i.routeId === MainRouteIds.doc);
    expect(transient?.status).toBe(SideNavItemStatus.TransientSelected);
    expect(transient?.removable).toBe(false);
    expect(transient?.showDragHandle).toBe(false);

    // 重新固定回侧边栏
    vm.pinRoute(MainRouteIds.doc);
    expect(vm.state.pinnedRouteIds).toContain(MainRouteIds.doc);
    const pinnedItem = vm.state.sideNavItems.find((i) => i.routeId === MainRouteIds.doc);
    expect(pinnedItem?.status).toBe(SideNavItemStatus.Pinned);

    vm.dispose();
    env.traceManager.dispose();
  });

  it("supports unpinning all workshops and restoring empty state accurately", () => {
    const { env } = createTestEnv();
    const vm = new ShellViewModel(env);

    for (const id of [...DefaultPinnedRouteIds]) {
      vm.unpinRoute(id);
    }
    expect(vm.state.pinnedRouteIds).toEqual([]);
    expect(env.traceManager.get(OperationTraceKeys.shellPinnedRoutes)).toBe("__empty__");

    // 模拟重载恢复仍为空固定列表（不退回默认全固定）
    const vm2 = new ShellViewModel(env);
    expect(vm2.state.pinnedRouteIds).toEqual([]);

    vm.dispose();
    vm2.dispose();
    env.traceManager.dispose();
  });

  it("filters toolbox routes by Chinese text, keywords, and pinyin initials", () => {
    expect(filterToolboxRoutes("").length).toBe(6);
    expect(filterToolboxRoutes("pdf").map((r) => r.id)).toEqual([MainRouteIds.doc]);
    expect(filterToolboxRoutes("yqzx").map((r) => r.id)).toEqual([MainRouteIds.engines]);
    expect(filterToolboxRoutes("音视频").map((r) => r.id)).toEqual([MainRouteIds.media]);
    expect(filterToolboxRoutes("不存在的工坊名")).toEqual([]);
  });
});
