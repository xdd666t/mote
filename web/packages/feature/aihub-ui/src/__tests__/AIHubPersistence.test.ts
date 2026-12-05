import { beforeEach, describe, expect, it, vi } from "vitest";
import type { AppEnvironment } from "@mote/app-desktop-ipc";
import { OperationTraceManager, type TraceBackendTransport } from "@mote/core-persistence";
import { AIHubTraceKeys } from "../generated/traceKeys";
import "../traceMigration";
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
          totalAccounts: 3,
          codexCount: 1,
          antigravityCount: 1,
          workBuddyCount: 1,
          healthyAccounts: 3,
          lowQuotaAccounts: 0,
          needsReauthAccounts: 0,
          recycledCount: 0,
          workBuddyTotalLeft: 900,
          workBuddyExpiring: 10,
          workBuddyCheckedIn: 1,
          detectedClients: 3,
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
        groups: [
          { id: "g_codex", platform: "codex", name: "Codex组" },
          { id: "g_personal", platform: "antigravity", name: "个人" },
          { id: "g_wb", platform: "workbuddy", name: "WB组" },
        ],
        activeAccountIds: {},
        codexAccounts: [
          {
            id: "cx-1",
            email: "cx@openai.com",
            authMode: "oauth",
            planType: "team",
            groupId: "g_codex",
            tags: ["主力"],
            requiresReauth: false,
            priority: 0,
            createdAt: 1,
            lastUsedAt: 1,
            lastRefreshedAt: 1,
          },
        ],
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
        workBuddyAccounts: [
          {
            id: "wb-1",
            email: "wb@qq.com",
            groupId: "g_wb",
            tags: ["自动签到"],
            requiresReauth: false,
            priority: 0,
            createdAt: 1,
            lastUsedAt: 1,
            lastRefreshedAt: 1,
          },
        ],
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

  it("keeps and persists independent sort, search, and filter state for each tab", async () => {
    const { env: env1, traceManager: tm1 } = createTestEnv();
    const vm1 = new AIHubViewModel(env1);
    await vm1.load();

    // 总览 tab 设置独立条件
    vm1.setSortBy("recent");
    vm1.setSearchQuery("overview");
    vm1.setHealthFilters(["low"]);

    // Codex tab 设置独立条件（含多选）
    vm1.setActivePlatform("codex");
    expect(vm1.state.sortBy).toBe("manual");
    expect(vm1.state.searchQuery).toBe("");
    expect(vm1.state.healthFilters).toEqual([]);
    vm1.setSortBy("reset_asc");
    vm1.setSearchQuery("cx");
    vm1.setGroupFilters(["g_codex"]);
    vm1.setTierFilters(["ENTERPRISE", "PRO"]);
    vm1.setHealthFilters(["healthy"]);
    vm1.setTagFilters(["主力"]);

    // Antigravity tab 设置独立条件
    vm1.setActivePlatform("antigravity");
    expect(vm1.state.sortBy).toBe("manual");
    expect(vm1.state.healthFilters).toEqual([]);
    expect(vm1.state.tagFilters).toEqual([]);
    vm1.setViewMode("list");
    vm1.setSortBy("quota_desc");
    vm1.setSearchQuery("xdd");
    vm1.setGroupFilters(["g_personal"]);
    vm1.setTierFilters(["ULTRA", "ULTRA_LITE"]);
    vm1.setHealthFilters(["reauth"]);
    vm1.setTagFilters(["付费"]);

    // WorkBuddy tab 设置独立条件（含临期）
    vm1.setActivePlatform("workbuddy");
    vm1.setSortBy("quota_asc");
    vm1.setGroupFilters(["g_wb"]);
    vm1.setHealthFilters(["expiring"]);
    vm1.setTagFilters(["自动签到"]);

    // 切回 Antigravity，保持原样不被 WorkBuddy 或 Codex 污染
    vm1.setActivePlatform("antigravity");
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
    expect(vm2.state.groupFilters).toEqual(["g_personal"]);
    expect(vm2.state.tierFilters).toEqual(["ULTRA", "ULTRA_LITE"]);
    expect(vm2.state.healthFilters).toEqual(["reauth"]);
    expect(vm2.state.tagFilters).toEqual(["付费"]);

    // 切换到 Codex：完整保留 Codex 自己的筛选与排序
    vm2.setActivePlatform("codex");
    expect(vm2.state.sortBy).toBe("reset_asc");
    expect(vm2.state.searchQuery).toBe("cx");
    expect(vm2.state.groupFilters).toEqual(["g_codex"]);
    expect(vm2.state.tierFilters).toEqual(["ENTERPRISE", "PRO"]);
    expect(vm2.state.healthFilters).toEqual(["healthy"]);
    expect(vm2.state.tagFilters).toEqual(["主力"]);

    // 切换到 WorkBuddy：完整保留 WorkBuddy 自己的筛选与排序
    vm2.setActivePlatform("workbuddy");
    expect(vm2.state.sortBy).toBe("quota_asc");
    expect(vm2.state.groupFilters).toEqual(["g_wb"]);
    expect(vm2.state.healthFilters).toEqual(["expiring"]);
    expect(vm2.state.tagFilters).toEqual(["自动签到"]);

    // 切换到总览：完整保留总览自己的筛选与排序
    vm2.setActivePlatform("all");
    expect(vm2.state.sortBy).toBe("recent");
    expect(vm2.state.searchQuery).toBe("overview");
    expect(vm2.state.healthFilters).toEqual(["low"]);

    // 重置当前 tab（总览）筛选，仅清空总览，绝不影响其他 tab
    vm2.resetFilters();
    expect(vm2.state.searchQuery).toBe("");
    expect(vm2.state.healthFilters).toEqual([]);
    expect(vm2.state.sortBy).toBe("recent");

    vm2.setActivePlatform("codex");
    expect(vm2.state.searchQuery).toBe("cx");
    expect(vm2.state.groupFilters).toEqual(["g_codex"]);
    expect(vm2.state.tierFilters).toEqual(["ENTERPRISE", "PRO"]);
    expect(vm2.state.healthFilters).toEqual(["healthy"]);
    expect(vm2.state.tagFilters).toEqual(["主力"]);

    vm2.dispose();
    tm2.dispose();
  });

  it("updates per-tab state when backend SQLite trace snapshot arrives after mount and cleans stale tab tags independently", async () => {
    const { env, traceManager } = createTestEnv({
      [AIHubTraceKeys.aihubActivePlatform]: "antigravity",
      // 模拟老版本单选字符串持久化格式，验证平滑向前迁移为多选数组
      [AIHubTraceKeys.aihubTabFilterAntigravity]: JSON.stringify({
        sortBy: "quota_desc",
        searchQuery: "",
        groupFilter: "g_personal",
        tierFilter: "PRO",
        healthFilter: "healthy",
        tagFilter: "付费",
      }),
      [AIHubTraceKeys.aihubTabFilterCodex]: JSON.stringify({
        sortBy: "recent",
        searchQuery: "cx",
        groupFilter: "g_personal", // 不属于 codex 的分组，加载快照后应只清理 codex
        tierFilter: "ENTERPRISE",
        healthFilter: "low",
        tagFilter: "付费", // 不属于 codex 的标签，加载快照后应只清理 codex
      }),
    });
    const vm = new AIHubViewModel(env);
    await traceManager.hydrateFromBackend();
    await vm.load();

    // Antigravity 的合法分组和标签保持不变
    expect(vm.state.activePlatform).toBe("antigravity");
    expect(vm.state.sortBy).toBe("quota_desc");
    expect(vm.state.groupFilters).toEqual(["g_personal"]);
    expect(vm.state.tierFilters).toEqual(["PRO"]);
    expect(vm.state.healthFilters).toEqual(["healthy"]);
    expect(vm.state.tagFilters).toEqual(["付费"]);

    // Codex 的跨平台无效分组与标签已被独立清理，但自身合法的 sort/search/tier/health 保持不变
    vm.setActivePlatform("codex");
    expect(vm.state.sortBy).toBe("recent");
    expect(vm.state.searchQuery).toBe("cx");
    expect(vm.state.tierFilters).toEqual(["ENTERPRISE"]);
    expect(vm.state.healthFilters).toEqual(["low"]);
    expect(vm.state.groupFilters).toEqual([]);
    expect(vm.state.tagFilters).toEqual([]);

    vm.dispose();
    traceManager.dispose();
  });

  it("prunes removed tags from both active filters and saved config presets and persists hidden platforms", async () => {
    const { env, traceManager } = createTestEnv({
      [AIHubTraceKeys.aihubActivePlatform]: "antigravity",
      [AIHubTraceKeys.aihubTabFilterAntigravity]: JSON.stringify({
        sortBy: "manual",
        searchQuery: "",
        groupFilters: ["g_personal", "g_deleted"],
        tierFilters: ["PRO"],
        healthFilters: [],
        tagFilters: ["付费", "暂不可用"],
        activePresetId: "p_main",
        presets: [
          {
            id: "p_main",
            name: "主力",
            sortBy: "manual",
            currentFirst: true,
            groupFilters: ["g_personal", "g_deleted"],
            tierFilters: ["PRO"],
            healthFilters: [],
            tagFilters: ["付费", "暂不可用"],
          },
        ],
      }),
    });

    const vm = new AIHubViewModel(env);
    await traceManager.hydrateFromBackend();
    await vm.load();

    // 「暂不可用」标签与「g_deleted」分组在当前快照不存在，必须同时从当前筛选和已保存方案中清除
    expect(vm.state.tagFilters).toEqual(["付费"]);
    expect(vm.state.groupFilters).toEqual(["g_personal"]);
    expect(vm.state.configPresets[0]?.tagFilters).toEqual(["付费"]);
    expect(vm.state.configPresets[0]?.groupFilters).toEqual(["g_personal"]);

    // 切到默认再切回「主力」方案，绝不复活已删除的「暂不可用」标签
    vm.selectConfigPreset("");
    expect(vm.state.tagFilters).toEqual([]);
    vm.selectConfigPreset("p_main");
    expect(vm.state.tagFilters).toEqual(["付费"]);
    expect(vm.state.groupFilters).toEqual(["g_personal"]);

    // 管理平台外露数量与单个平台收纳，并在重启后恢复
    vm.setVisiblePlatformCount(1);
    expect(vm.state.hiddenPlatforms).toEqual(["antigravity", "workbuddy", "trae", "qoder", "kiro", "cursor"]);
    vm.togglePlatformHidden("antigravity");
    expect(vm.state.hiddenPlatforms).toEqual(["workbuddy", "trae", "qoder", "kiro", "cursor"]);

    traceManager.flush();
    vm.dispose();
    traceManager.dispose();

    const { env: env2, traceManager: tm2 } = createTestEnv();
    const vm2 = new AIHubViewModel(env2);
    await vm2.load();
    expect(vm2.state.hiddenPlatforms).toEqual(["workbuddy", "trae", "qoder", "kiro", "cursor"]);

    vm2.dispose();
    tm2.dispose();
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
    const { traceManager } = createTestEnv();

    expect(traceManager.get(AIHubTraceKeys.aihubTabFilterCodex)).toBe("");
    expect(JSON.parse(traceManager.get(AIHubTraceKeys.aihubTabFilterAntigravity))).toEqual({
      sortBy: "quota_asc",
      searchQuery: "",
      groupFilter: "",
      tierFilter: "",
      healthFilter: "healthy",
      tagFilter: "付费",
    });

    traceManager.dispose();
  });
});
