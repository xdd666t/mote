import { beforeEach, describe, expect, it, vi } from "vitest";
import type { AppEnvironment } from "@mote/app-desktop-ipc";
import { OperationTraceKeys, OperationTraceManager, type TraceBackendTransport } from "@mote/core-persistence";
import { AIHubViewModel } from "../AIHubViewModel";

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

function createTestEnv(initialRemote: Record<string, string> = {}) {
  const call = vi.fn(async (method: string) => {
    if (method === "trace.snapshot") return initialRemote;
    if (method === "aihub.snapshot") {
      return {
        summary: {
          totalAccounts: 1,
          codexCount: 0,
          antigravityCount: 1,
          workBuddyCount: 0,
          healthyAccounts: 1,
          lowQuotaAccounts: 0,
          needsReauthAccounts: 0,
          recycledCount: 0,
          workBuddyTotalLeft: 0,
          workBuddyExpiring: 0,
          workBuddyCheckedIn: 0,
          detectedClients: 1,
        },
        settings: {
          autoRefreshMinutes: 5,
          restartOnSwitch: false,
          privacyMode: false,
          codexSyncWsl: false,
          codexRestartAppOnSwitch: false,
          antigravitySyncIde: true,
          antigravitySyncCli: true,
          workbuddyAutoCheckin: { enabled: false, startTime: "08:30", endTime: "10:30" },
          autoBackup: { enabled: false, intervalHours: 24, retentionDays: 15, maxCount: 20, format: "vault" },
        },
        clients: [],
        groups: [{ id: "g_personal", platform: "antigravity", name: "个人" }],
        activeAccountIds: {},
        codexAccounts: [],
        antigravityAccounts: [
          {
            id: "ag-1",
            email: "a@outlook.com",
            isGcpTos: false,
            groupId: "g_personal",
            tags: ["付费"],
            requiresReauth: false,
            priority: 0,
            createdAt: 1,
            lastUsedAt: 1,
            lastRefreshedAt: 1,
          },
        ],
        workBuddyAccounts: [],
      };
    }
    return {};
  });
  const backend = {
    call,
    subscribe: vi.fn(() => () => {}),
  };
  const traceManager = new OperationTraceManager({
    backend: backend as unknown as TraceBackendTransport,
  });
  const env: AppEnvironment = {
    backend: backend as unknown as AppEnvironment["backend"],
    traceManager,
  };
  return { env, traceManager };
}

describe("AIHubViewModel trace persistence", () => {
  beforeEach(() => {
    installMemoryLocalStorage();
  });

  it("persists and restores all toolbar and filter bar selections across ViewModel lifecycles", async () => {
    const { env: env1, traceManager: tm1 } = createTestEnv();
    const vm1 = new AIHubViewModel(env1);
    await vm1.load();

    vm1.setActivePlatform("antigravity");
    vm1.setViewMode("list");
    vm1.setSortBy("quota_desc");
    vm1.setSearchQuery("xdd");
    vm1.setGroupFilter("g_personal");
    vm1.setTierFilter("ULTRA LITE");
    vm1.setHealthFilter("healthy");
    vm1.setTagFilter("付费");
    tm1.flush();
    vm1.dispose();
    tm1.dispose();

    // 重新构造新的 TraceManager + ViewModel 模拟应用重启恢复
    const { env: env2, traceManager: tm2 } = createTestEnv();
    const vm2 = new AIHubViewModel(env2);
    await vm2.load();

    expect(vm2.state.activePlatform).toBe("antigravity");
    expect(vm2.state.viewMode).toBe("list");
    expect(vm2.state.sortBy).toBe("quota_desc");
    expect(vm2.state.searchQuery).toBe("xdd");
    expect(vm2.state.groupFilter).toBe("g_personal");
    expect(vm2.state.tierFilter).toBe("ULTRA LITE");
    expect(vm2.state.healthFilter).toBe("healthy");
    expect(vm2.state.tagFilter).toBe("付费");

    // 重置筛选同步清空持久化记录
    vm2.resetFilters();
    expect(tm2.get(OperationTraceKeys.aihubSearchQuery)).toBe("");
    expect(tm2.get(OperationTraceKeys.aihubGroupFilter)).toBe("");
    expect(tm2.get(OperationTraceKeys.aihubTierFilter)).toBe("");
    expect(tm2.get(OperationTraceKeys.aihubHealthFilter)).toBe("all");
    expect(tm2.get(OperationTraceKeys.aihubTagFilter)).toBe("");

    vm2.dispose();
    tm2.dispose();
  });

  it("updates state when backend SQLite trace snapshot arrives after mount", async () => {
    const { env, traceManager } = createTestEnv({
      [OperationTraceKeys.aihubActivePlatform]: "antigravity",
      [OperationTraceKeys.aihubGroupFilter]: "g_personal",
      [OperationTraceKeys.aihubHealthFilter]: "healthy",
    });
    const vm = new AIHubViewModel(env);
    await traceManager.hydrateFromBackend();

    expect(vm.state.activePlatform).toBe("antigravity");
    expect(vm.state.groupFilter).toBe("g_personal");
    expect(vm.state.healthFilter).toBe("healthy");

    vm.dispose();
    traceManager.dispose();
  });
});
