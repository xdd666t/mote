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

    mgr.set(OperationTraceKeys.aihubHealthFilter, "healthy");
    mgr.setBatch({
      [OperationTraceKeys.aihubGroupFilter]: "g_personal",
      [OperationTraceKeys.aihubTierFilter]: "PRO",
      [OperationTraceKeys.mediaActiveTab]: "ytdlp",
      [OperationTraceKeys.sysgeekActiveTool]: "dev-json",
    });

    // 同步恢复（模拟新窗口/页面重建）
    const restored = new OperationTraceManager({ backend });
    expect(restored.get(OperationTraceKeys.aihubHealthFilter)).toBe("healthy");
    expect(restored.get(OperationTraceKeys.aihubGroupFilter)).toBe("g_personal");
    expect(restored.get(OperationTraceKeys.aihubTierFilter)).toBe("PRO");
    expect(restored.get(OperationTraceKeys.mediaActiveTab)).toBe("ytdlp");
    expect(restored.get(OperationTraceKeys.sysgeekActiveTool)).toBe("dev-json");

    // 立即 flush 应一次性写入 SQLite 批量 RPC
    mgr.flush();
    expect(call).toHaveBeenCalledWith("trace.writeBatch", {
      updates: {
        [OperationTraceKeys.aihubHealthFilter]: "healthy",
        [OperationTraceKeys.aihubGroupFilter]: "g_personal",
        [OperationTraceKeys.aihubTierFilter]: "PRO",
        [OperationTraceKeys.mediaActiveTab]: "ytdlp",
        [OperationTraceKeys.sysgeekActiveTool]: "dev-json",
      },
    });

    mgr.dispose();
    restored.dispose();
  });

  it("hydrates missing local values from backend SQLite snapshot and notifies subscribers", async () => {
    const call = vi.fn(async (method: string) => {
      if (method === "trace.snapshot") {
        return {
          [OperationTraceKeys.settingsActiveTab]: "backup",
          [OperationTraceKeys.aihubTagFilter]: "付费",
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
    expect(mgr.get(OperationTraceKeys.aihubTagFilter)).toBe("付费");
    expect(listener).toHaveBeenCalledTimes(1);

    mgr.dispose();
  });
});
