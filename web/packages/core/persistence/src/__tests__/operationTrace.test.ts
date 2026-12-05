import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { OperationTraceKeys, OperationTraceManager, type TraceBackendTransport } from "../index";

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

describe("OperationTraceManager", () => {
  beforeEach(() => {
    installMemoryLocalStorage();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it("persists single and batch trace updates to localStorage and flushes to backend", () => {
    const call = vi.fn(async () => ({}));
    const backend = { call } as unknown as TraceBackendTransport;
    const mgr = new OperationTraceManager({ backend });

    const codexTabJson = JSON.stringify({
      sortBy: "quota_desc",
      searchQuery: "",
      groupFilter: "g_personal",
      tierFilter: "PRO",
      healthFilter: "healthy",
      tagFilter: "",
    });
    mgr.set(OperationTraceKeys.aihubTabFilterCodex, codexTabJson);
    mgr.setBatch({
      [OperationTraceKeys.aihubActivePlatform]: "codex",
      [OperationTraceKeys.mediaActiveTab]: "ytdlp",
      [OperationTraceKeys.sysgeekActiveTool]: "dev-json",
    });

    // 同步恢复（模拟新窗口/页面重建）
    const restored = new OperationTraceManager({ backend });
    expect(restored.get(OperationTraceKeys.aihubTabFilterCodex)).toBe(codexTabJson);
    expect(restored.get(OperationTraceKeys.aihubActivePlatform)).toBe("codex");
    expect(restored.get(OperationTraceKeys.mediaActiveTab)).toBe("ytdlp");
    expect(restored.get(OperationTraceKeys.sysgeekActiveTool)).toBe("dev-json");

    // 立即 flush 应一次性写入 SQLite 批量 RPC
    mgr.flush();
    expect(call).toHaveBeenCalledWith("trace.writeBatch", {
      updates: {
        [OperationTraceKeys.aihubTabFilterCodex]: codexTabJson,
        [OperationTraceKeys.aihubActivePlatform]: "codex",
        [OperationTraceKeys.mediaActiveTab]: "ytdlp",
        [OperationTraceKeys.sysgeekActiveTool]: "dev-json",
      },
    });

    mgr.dispose();
    restored.dispose();
  });

  it("hydrates missing local values from backend SQLite snapshot and notifies subscribers", async () => {
    const agTabJson = JSON.stringify({
      sortBy: "recent",
      searchQuery: "",
      groupFilter: "",
      tierFilter: "",
      healthFilter: "all",
      tagFilter: "付费",
    });
    const call = vi.fn(async (method: string) => {
      if (method === "trace.snapshot") {
        return {
          [OperationTraceKeys.settingsActiveTab]: "backup",
          [OperationTraceKeys.aihubTabFilterAntigravity]: agTabJson,
        };
      }
      return {};
    });
    const backend = { call } as unknown as TraceBackendTransport;
    const mgr = new OperationTraceManager({ backend });
    const listener = vi.fn();
    mgr.subscribe(listener);

    await mgr.hydrateFromBackend();
    expect(mgr.get(OperationTraceKeys.settingsActiveTab)).toBe("backup");
    expect(mgr.get(OperationTraceKeys.aihubTabFilterAntigravity)).toBe(agTabJson);
    expect(listener).toHaveBeenCalledTimes(1);

    mgr.dispose();
  });

  it("migrates legacy global AIHub filter keys in localStorage into the active tab", () => {
    window.localStorage.setItem(
      "mote.operation_trace.v1",
      JSON.stringify({
        "aihub.active_platform": "antigravity",
        "aihub.sort_by": "quota_asc",
        "aihub.health_filter": "healthy",
        "aihub.tag_filter": "付费",
      }),
    );
    const call = vi.fn(async () => ({}));
    const backend = { call } as unknown as TraceBackendTransport;
    const mgr = new OperationTraceManager({ backend });

    expect(mgr.get(OperationTraceKeys.aihubTabFilterCodex)).toBe("");
    expect(JSON.parse(mgr.get(OperationTraceKeys.aihubTabFilterAntigravity))).toEqual({
      sortBy: "quota_asc",
      searchQuery: "",
      groupFilter: "",
      tierFilter: "",
      healthFilter: "healthy",
      tagFilter: "付费",
    });

    mgr.dispose();
  });

  it("migrates legacy sidebar trace keys so existing users get expanded responsive sidebar", () => {
    window.localStorage.setItem(
      "mote.operation_trace.v1",
      JSON.stringify({
        "shell.sidebar_collapsed": "true",
        "shell.sidebar_width": "196",
      }),
    );
    const call = vi.fn(async () => ({}));
    const backend = { call } as unknown as TraceBackendTransport;
    const mgr = new OperationTraceManager({ backend });

    expect(mgr.get(OperationTraceKeys.shellSidebarHidden)).toBe("false");
    expect(mgr.get(OperationTraceKeys.shellSidebarWidth)).toBe("");
    expect(mgr.get(OperationTraceKeys.shellPinnedRoutes)).toBe("aihub,vision,doc,media,sysgeek,engines");

    mgr.dispose();
  });
});
