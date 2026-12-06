import { beforeEach, describe, expect, it, vi } from "vitest";
import type { AppEnvironment } from "@mote/app-desktop-ipc";
import { OperationTraceManager, type TraceBackendTransport } from "@mote/core-persistence";
import { AIHubTraceKeys } from "@mote/aihub-core";
import "@mote/aihub-core";
import { createAIHubStore, selectActiveTabFilter } from "@mote/aihub-core";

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

describe("createAIHubStore trace persistence", () => {
  beforeEach(() => {
    installMemoryLocalStorage();
  });

  it("keeps and persists independent sort, search, and filter state for each tab", async () => {
    const { env: env1, traceManager: tm1 } = createTestEnv();
    const store1 = createAIHubStore(env1);
    await store1.getState().load();

    // 总览 tab 设置独立条件
    store1.getState().setSortBy("recent");
    store1.getState().setSearchQuery("overview");
    store1.getState().setHealthFilters(["low"]);

    // Codex tab 设置独立条件（含多选）
    store1.getState().setActivePlatform("codex");
    expect(selectActiveTabFilter(store1.getState()).sortBy).toBe("manual");
    expect(selectActiveTabFilter(store1.getState()).searchQuery).toBe("");
    expect(selectActiveTabFilter(store1.getState()).healthFilters).toEqual([]);
    store1.getState().setSortBy("reset_asc");
    store1.getState().setSearchQuery("cx");
    store1.getState().setGroupFilters(["g_codex"]);
    store1.getState().setTierFilters(["ENTERPRISE", "PRO"]);
    store1.getState().setHealthFilters(["healthy"]);
    store1.getState().setTagFilters(["主力"]);

    // Antigravity tab 设置独立条件
    store1.getState().setActivePlatform("antigravity");
    expect(selectActiveTabFilter(store1.getState()).sortBy).toBe("manual");
    expect(selectActiveTabFilter(store1.getState()).healthFilters).toEqual([]);
    expect(selectActiveTabFilter(store1.getState()).tagFilters).toEqual([]);
    store1.getState().setViewMode("list");
    store1.getState().setSortBy("quota_desc");
    store1.getState().setSearchQuery("xdd");
    store1.getState().setGroupFilters(["g_personal"]);
    store1.getState().setTierFilters(["ULTRA", "ULTRA_LITE"]);
    store1.getState().setHealthFilters(["reauth"]);
    store1.getState().setTagFilters(["付费"]);

    // WorkBuddy tab 设置独立条件（含临期）
    store1.getState().setActivePlatform("workbuddy");
    store1.getState().setSortBy("quota_asc");
    store1.getState().setGroupFilters(["g_wb"]);
    store1.getState().setHealthFilters(["expiring"]);
    store1.getState().setTagFilters(["自动签到"]);

    // 切回 Antigravity，保持原样不被 WorkBuddy 或 Codex 污染
    store1.getState().setActivePlatform("antigravity");
    tm1.flush();
    store1.dispose?.();
    tm1.dispose();

    // 重新构造新的 TraceManager + Store 模拟应用重启恢复
    const { env: env2, traceManager: tm2 } = createTestEnv();
    const store2 = createAIHubStore(env2);
    await store2.getState().load();

    expect(store2.getState().activePlatform).toBe("antigravity");
    expect(store2.getState().viewMode).toBe("list");
    expect(selectActiveTabFilter(store2.getState()).sortBy).toBe("quota_desc");
    expect(selectActiveTabFilter(store2.getState()).searchQuery).toBe("xdd");
    expect(selectActiveTabFilter(store2.getState()).groupFilters).toEqual(["g_personal"]);
    expect(selectActiveTabFilter(store2.getState()).tierFilters).toEqual(["ULTRA", "ULTRA_LITE"]);
    expect(selectActiveTabFilter(store2.getState()).healthFilters).toEqual(["reauth"]);
    expect(selectActiveTabFilter(store2.getState()).tagFilters).toEqual(["付费"]);

    // 切换到 Codex：完整保留 Codex 自己的筛选与排序
    store2.getState().setActivePlatform("codex");
    expect(selectActiveTabFilter(store2.getState()).sortBy).toBe("reset_asc");
    expect(selectActiveTabFilter(store2.getState()).searchQuery).toBe("cx");
    expect(selectActiveTabFilter(store2.getState()).groupFilters).toEqual(["g_codex"]);
    expect(selectActiveTabFilter(store2.getState()).tierFilters).toEqual(["ENTERPRISE", "PRO"]);
    expect(selectActiveTabFilter(store2.getState()).healthFilters).toEqual(["healthy"]);
    expect(selectActiveTabFilter(store2.getState()).tagFilters).toEqual(["主力"]);

    // 切换到 WorkBuddy：完整保留 WorkBuddy 自己的筛选与排序
    store2.getState().setActivePlatform("workbuddy");
    expect(selectActiveTabFilter(store2.getState()).sortBy).toBe("quota_asc");
    expect(selectActiveTabFilter(store2.getState()).groupFilters).toEqual(["g_wb"]);
    expect(selectActiveTabFilter(store2.getState()).healthFilters).toEqual(["expiring"]);
    expect(selectActiveTabFilter(store2.getState()).tagFilters).toEqual(["自动签到"]);

    // 切换到总览：完整保留总览自己的筛选与排序
    store2.getState().setActivePlatform("all");
    expect(selectActiveTabFilter(store2.getState()).sortBy).toBe("recent");
    expect(selectActiveTabFilter(store2.getState()).searchQuery).toBe("overview");
    expect(selectActiveTabFilter(store2.getState()).healthFilters).toEqual(["low"]);

    // 重置当前 tab（总览）筛选，仅清空总览，绝不影响其他 tab
    store2.getState().resetFilters();
    expect(selectActiveTabFilter(store2.getState()).searchQuery).toBe("");
    expect(selectActiveTabFilter(store2.getState()).healthFilters).toEqual([]);
    expect(selectActiveTabFilter(store2.getState()).sortBy).toBe("recent");

    store2.getState().setActivePlatform("codex");
    expect(selectActiveTabFilter(store2.getState()).searchQuery).toBe("cx");
    expect(selectActiveTabFilter(store2.getState()).groupFilters).toEqual(["g_codex"]);
    expect(selectActiveTabFilter(store2.getState()).tierFilters).toEqual(["ENTERPRISE", "PRO"]);
    expect(selectActiveTabFilter(store2.getState()).healthFilters).toEqual(["healthy"]);
    expect(selectActiveTabFilter(store2.getState()).tagFilters).toEqual(["主力"]);

    store2.dispose?.();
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
    const store = createAIHubStore(env);
    await traceManager.hydrateFromBackend();
    await store.getState().load();

    // Antigravity 的合法分组和标签保持不变
    expect(store.getState().activePlatform).toBe("antigravity");
    expect(selectActiveTabFilter(store.getState()).sortBy).toBe("quota_desc");
    expect(selectActiveTabFilter(store.getState()).groupFilters).toEqual(["g_personal"]);
    expect(selectActiveTabFilter(store.getState()).tierFilters).toEqual(["PRO"]);
    expect(selectActiveTabFilter(store.getState()).healthFilters).toEqual(["healthy"]);
    expect(selectActiveTabFilter(store.getState()).tagFilters).toEqual(["付费"]);

    // Codex 的跨平台无效分组与标签已被独立清理，但自身合法的 sort/search/tier/health 保持不变
    store.getState().setActivePlatform("codex");
    expect(selectActiveTabFilter(store.getState()).sortBy).toBe("recent");
    expect(selectActiveTabFilter(store.getState()).searchQuery).toBe("cx");
    expect(selectActiveTabFilter(store.getState()).tierFilters).toEqual(["ENTERPRISE"]);
    expect(selectActiveTabFilter(store.getState()).healthFilters).toEqual(["low"]);
    expect(selectActiveTabFilter(store.getState()).groupFilters).toEqual([]);
    expect(selectActiveTabFilter(store.getState()).tagFilters).toEqual([]);

    store.dispose?.();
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

    const store = createAIHubStore(env);
    await traceManager.hydrateFromBackend();
    await store.getState().load();

    // 「暂不可用」标签与「g_deleted」分组在当前快照不存在，必须同时从当前筛选和已保存方案中清除
    expect(selectActiveTabFilter(store.getState()).tagFilters).toEqual(["付费"]);
    expect(selectActiveTabFilter(store.getState()).groupFilters).toEqual(["g_personal"]);
    expect(selectActiveTabFilter(store.getState()).presets?.[0]?.tagFilters).toEqual(["付费"]);
    expect(selectActiveTabFilter(store.getState()).presets?.[0]?.groupFilters).toEqual([
      "g_personal",
    ]);

    // 切到默认再切回「主力」方案，绝不复活已删除的「暂不可用」标签
    store.getState().selectConfigPreset("");
    expect(selectActiveTabFilter(store.getState()).tagFilters).toEqual([]);
    store.getState().selectConfigPreset("p_main");
    expect(selectActiveTabFilter(store.getState()).tagFilters).toEqual(["付费"]);
    expect(selectActiveTabFilter(store.getState()).groupFilters).toEqual(["g_personal"]);

    // 管理平台外露数量与单个平台收纳，并在重启后恢复
    store.getState().setVisiblePlatformCount(1);
    expect(store.getState().hiddenPlatforms).toEqual([
      "antigravity",
      "workbuddy",
      "trae",
      "qoder",
      "kiro",
      "cursor",
    ]);
    store.getState().togglePlatformHidden("antigravity");
    expect(store.getState().hiddenPlatforms).toEqual([
      "workbuddy",
      "trae",
      "qoder",
      "kiro",
      "cursor",
    ]);

    traceManager.flush();
    store.dispose?.();
    traceManager.dispose();

    const { env: env2, traceManager: tm2 } = createTestEnv();
    const store2 = createAIHubStore(env2);
    await store2.getState().load();
    expect(store2.getState().hiddenPlatforms).toEqual([
      "workbuddy",
      "trae",
      "qoder",
      "kiro",
      "cursor",
    ]);

    store2.dispose?.();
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
