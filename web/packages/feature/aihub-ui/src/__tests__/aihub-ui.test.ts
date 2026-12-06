import { describe, expect, it } from "vitest";
import type { AntigravityAccountRecord, CodexAccountRecord, WorkBuddyAccountRecord } from "@mote/aihub-core";
import {
  collectAllTags,
  collectScopedCategoryCounts,
  collectScopedTags,
  collectScopedTiers,
  filterAndSortAntigravity,
  filterAndSortCodex,
  filterAndSortWorkBuddy,
  mergeVisibleReorder,
} from "@mote/aihub-core";
import type { AppEnvironment } from "@mote/app-desktop-ipc";
import { createAIHubStore, selectActiveTabFilter } from "@mote/aihub-core";
import { buildUnifiedTableRows } from "../CompactAccountTable";
import { formatCredits, formatRemainingDuration, maskIdentity, planBadgeTone, quotaTone } from "@mote/aihub-core";

const sampleCodex: CodexAccountRecord[] = [
  {
    id: "c1",
    email: "dev@openai.com",
    authMode: "oauth",
    planType: "pro",
    groupId: "g_codex",
    tags: ["主力", "团队"],
    quota: {
      hourlyPercentage: 72,
      hourlyResetAt: 2_000_000,
      hourlyPresent: true,
      weeklyPercentage: 45,
      weeklyResetAt: 5_000_000,
      weeklyPresent: true,
      updatedAt: 1,
    },
    requiresReauth: false,
    priority: 1,
    createdAt: 1,
    lastUsedAt: 100,
    lastRefreshedAt: 1,
  },
  {
    id: "c2",
    email: "low@openai.com",
    authMode: "oauth",
    planType: "free",
    tags: ["备用"],
    quota: {
      hourlyPercentage: 10,
      hourlyResetAt: 1_500_000,
      hourlyPresent: true,
      weeklyPercentage: 80,
      weeklyPresent: true,
      updatedAt: 1,
    },
    requiresReauth: false,
    priority: 0,
    createdAt: 1,
    lastUsedAt: 50,
    lastRefreshedAt: 1,
  },
];

const sampleAG: AntigravityAccountRecord[] = [
  {
    id: "a1",
    email: "ag@gmail.com",
    isGcpTos: false,
    groupId: "g_ag",
    tags: ["PRO号"],
    quota: {
      subscriptionTier: "PRO",
      isGcpTos: false,
      isForbidden: false,
      stale: false,
      buckets: [{ key: "gemini:5h", group: "gemini", period: "5h", label: "Gemini · 5h", percentage: 85, exhausted: false }],
      updatedAt: 1,
    },
    requiresReauth: false,
    priority: 0,
    createdAt: 1,
    lastUsedAt: 1,
    lastRefreshedAt: 1,
  },
];

const sampleWB: WorkBuddyAccountRecord[] = [
  {
    id: "w1",
    email: "wb@qq.com",
    nickname: "测试大橘",
    tags: ["自动签到"],
    quota: {
      planBadge: "PRO",
      planLabel: "专业版",
      totalLeft: 900,
      hasTotalLeft: true,
      unlimited: false,
      expiring24h: 30,
      nextExpiryAt: 1_900_000,
      dosageNormal: true,
      updatedAt: 1,
    },
    checkin: { checkedInToday: false, active: true, streakDays: 3 },
    requiresReauth: false,
    priority: 0,
    createdAt: 1,
    lastUsedAt: 1,
    lastRefreshedAt: 1,
  },
];

describe("aihub-ui formatting & privacy helpers", () => {
  it("masks email and uid cleanly when privacyMode is enabled", () => {
    expect(maskIdentity("alice.smith@example.com", false)).toBe("alice.smith@example.com");
    expect(maskIdentity("alice.smith@example.com", true)).toBe("al***@example.com");
    expect(maskIdentity("wb_user_8842", true)).toBe("wb***42");
    expect(maskIdentity("abc", true)).toBe("****");
  });

  it("formats credits, durations, and tones deterministically", () => {
    expect(formatCredits(1234.5)).toBe("1,234.5");
    expect(formatCredits(900)).toBe("900");
    expect(quotaTone(15)).toBe("danger");
    expect(quotaTone(40)).toBe("warning");
    expect(quotaTone(85)).toBe("success");
    expect(planBadgeTone("ULTRA")).toBe("warning");
    expect(planBadgeTone("ENTERPRISE")).toBe("purple");
    expect(planBadgeTone("PRO")).toBe("accent");
    const now = 1_700_000_000_000;
    expect(formatRemainingDuration(now + 2 * 3_600_000 + 15 * 60_000, now)).toBe("2小时 15分");
    expect(formatRemainingDuration(now - 1000, now)).toBe("已到期");
  });

  it("builds unified rows across Codex, Antigravity, and WorkBuddy with privacy mode & group names", () => {
    const groups = new Map([["g_codex", "主力工作区"]]);
    const rows = buildUnifiedTableRows(sampleCodex.slice(0, 1), sampleAG, sampleWB, { codex: "c1" }, true, groups);
    expect(rows).toHaveLength(3);
    expect(rows[0]?.title).toBe("de***@openai.com");
    expect(rows[0]?.groupName).toBe("主力工作区");
    expect(rows[0]?.isActive).toBe(true);
    expect(rows[0]?.quotaSummary).toContain("5h 72%");
    expect(rows[1]?.quotaSummary).toContain("Gemini · 5h 85%");
    expect(rows[2]?.quotaSummary).toContain("剩余 900 积分");
    expect(rows[2]?.quotaSummary).toContain("24h到期 30");
  });

  it("filters and sorts accounts deterministically by multi-select group, tier, health, tag, and quota", () => {
    const lowOnly = filterAndSortCodex(sampleCodex, {
      keyword: "",
      groupFilters: [],
      tierFilters: [],
      healthFilters: ["low"],
      tagFilters: [],
      sortBy: "manual",
    });
    expect(lowOnly.map((a) => a.id)).toEqual(["c2"]);

    const descOrder = filterAndSortCodex(sampleCodex, {
      keyword: "",
      groupFilters: [],
      tierFilters: [],
      healthFilters: [],
      tagFilters: [],
      sortBy: "quota_desc",
    });
    expect(descOrder.map((a) => a.id)).toEqual(["c1", "c2"]);

    const resetEarliest = filterAndSortCodex(sampleCodex, {
      keyword: "",
      groupFilters: [],
      tierFilters: [],
      healthFilters: [],
      tagFilters: [],
      sortBy: "reset_asc",
    });
    expect(resetEarliest.map((a) => a.id)).toEqual(["c2", "c1"]);

    const ungrouped = filterAndSortCodex(sampleCodex, {
      keyword: "",
      groupFilters: ["__ungrouped__"],
      tierFilters: [],
      healthFilters: [],
      tagFilters: [],
      sortBy: "manual",
    });
    expect(ungrouped.map((a) => a.id)).toEqual(["c2"]);

    // 同维度多选取并集 (PRO OR FREE)
    const multiTier = filterAndSortCodex(sampleCodex, {
      keyword: "",
      groupFilters: [],
      tierFilters: ["PRO", "FREE"],
      healthFilters: [],
      tagFilters: [],
      sortBy: "manual",
    });
    expect(multiTier.map((a) => a.id)).toEqual(["c2", "c1"]);

    const expiringWB = filterAndSortWorkBuddy(sampleWB, {
      keyword: "",
      groupFilters: [],
      tierFilters: ["PRO"],
      healthFilters: ["expiring"],
      tagFilters: ["自动签到"],
      sortBy: "quota_desc",
    });
    expect(expiringWB.map((a) => a.id)).toEqual(["w1"]);

    const agByTag = filterAndSortAntigravity(sampleAG, {
      keyword: "",
      groupFilters: ["g_ag"],
      tierFilters: ["PRO"],
      healthFilters: ["healthy"],
      tagFilters: ["PRO号"],
      sortBy: "manual",
    });
    expect(agByTag.map((a) => a.id)).toEqual(["a1"]);

    expect(collectAllTags(sampleCodex, sampleAG, sampleWB)).toEqual(["PRO号", "主力", "团队", "备用", "自动签到"]);
    expect(collectScopedTags("codex", sampleCodex, sampleAG, sampleWB)).toEqual(["主力", "团队", "备用"]);
    expect(collectScopedTags("antigravity", sampleCodex, sampleAG, sampleWB)).toEqual(["PRO号"]);
    expect(collectScopedTags("workbuddy", sampleCodex, sampleAG, sampleWB)).toEqual(["自动签到"]);
    expect(collectScopedTiers("codex", sampleCodex, sampleAG, sampleWB).sort()).toEqual(["FREE", "PRO"]);
    expect(collectScopedTiers("antigravity", sampleCodex, sampleAG, sampleWB)).toEqual(["PRO"]);
    expect(collectScopedCategoryCounts("codex", sampleCodex, sampleAG, sampleWB)).toEqual({
      tierCounts: { PRO: 1, FREE: 1 },
      groupCounts: { g_codex: 1, __ungrouped__: 1 },
      tagCounts: { 主力: 1, 团队: 1, 备用: 1 },
    });
    expect(collectScopedCategoryCounts("antigravity", sampleCodex, sampleAG, sampleWB)).toEqual({
      tierCounts: { PRO: 1 },
      groupCounts: { g_ag: 1 },
      tagCounts: { PRO号: 1 },
    });
    expect(collectScopedCategoryCounts("all", sampleCodex, sampleAG, sampleWB)).toEqual({
      tierCounts: { PRO: 3, FREE: 1 },
      groupCounts: { g_codex: 1, g_ag: 1, __ungrouped__: 2 },
      tagCounts: { PRO号: 1, 主力: 1, 团队: 1, 备用: 1, 自动签到: 1 },
    });
    expect(mergeVisibleReorder(["a", "b", "c", "d", "e"], ["e", "b", "d"])).toEqual(["a", "e", "c", "b", "d"]);
    expect(mergeVisibleReorder(["a", "b", "c"], ["c", "a", "b"])).toEqual(["c", "a", "b"]);

    // 只要账号无异常问题均属于「健康」（含低余量正常账号），「异常」单独筛出报错/需验证账号
    const healthyCodex = filterAndSortCodex(sampleCodex, {
      keyword: "",
      groupFilters: [],
      tierFilters: [],
      healthFilters: ["healthy"],
      tagFilters: [],
      sortBy: "manual",
    });
    expect(healthyCodex.map((a) => a.id)).toEqual(["c2", "c1"]);

    const agWithAbnormal: AntigravityAccountRecord[] = [
      ...sampleAG,
      {
        ...sampleAG[0]!,
        id: "a_err",
        email: "err@gmail.com",
        quotaError: "Cloud Code 限制",
        priority: 1,
      },
    ];
    expect(
      filterAndSortAntigravity(agWithAbnormal, {
        keyword: "",
        groupFilters: [],
        tierFilters: [],
        healthFilters: ["healthy"],
        tagFilters: [],
        sortBy: "manual",
      }).map((a) => a.id),
    ).toEqual(["a1"]);
    expect(
      filterAndSortAntigravity(agWithAbnormal, {
        keyword: "",
        groupFilters: [],
        tierFilters: [],
        healthFilters: ["abnormal"],
        tagFilters: [],
        sortBy: "manual",
      }).map((a) => a.id),
    ).toEqual(["a_err"]);
  });

  it("manages AIHubStore modal, independent per-tab filters, and multi-select transitions cleanly", () => {
    const mockEnv = {
      backend: {
        call: () => new Promise(() => {}),
        subscribe: () => () => {},
      },
      traceManager: {
        get: () => "",
        set: () => {},
        setBatch: () => {},
      },
    } as unknown as AppEnvironment;
    const store = createAIHubStore(mockEnv);
    store.getState().setActivePlatform("workbuddy");
    store.getState().toggleSelect("workbuddy", "w1");
    expect(store.getState().selectedKeys.has("workbuddy:w1")).toBe(true);

    // Switching platform clears selection, keeps each tab's filter/sort independent
    store.getState().setGroupFilters(["g1"]);
    store.getState().setHealthFilters(["expiring"]);
    store.getState().setSortBy("quota_desc");
    store.getState().setSearchQuery("wb-query");

    store.getState().setActivePlatform("codex");
    expect(store.getState().selectedKeys.size).toBe(0);
    expect(selectActiveTabFilter(store.getState()).groupFilters).toEqual([]);
    expect(selectActiveTabFilter(store.getState()).healthFilters).toEqual([]);
    expect(selectActiveTabFilter(store.getState()).sortBy).toBe("manual");
    expect(selectActiveTabFilter(store.getState()).searchQuery).toBe("");

    store.getState().setHealthFilters(["healthy", "low"]);
    store.getState().setSortBy("reset_asc");
    store.getState().setActivePlatform("workbuddy");
    expect(selectActiveTabFilter(store.getState()).groupFilters).toEqual(["g1"]);
    expect(selectActiveTabFilter(store.getState()).healthFilters).toEqual(["expiring"]);
    expect(selectActiveTabFilter(store.getState()).sortBy).toBe("quota_desc");
    expect(selectActiveTabFilter(store.getState()).searchQuery).toBe("wb-query");

    store.getState().openImportDialog("workbuddy", "file");
    expect(store.getState().importDialogOpen).toBe(true);
    expect(store.getState().importDialogPlatform).toBe("workbuddy");
    expect(store.getState().importDialogTab).toBe("file");
    store.getState().closeImportDialog();
    expect(store.getState().importDialogOpen).toBe(false);

    store.dispose?.();
  });
});
