import React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render } from "@testing-library/react";
import type { AppEnvironment } from "@mote/app-desktop-ipc";
import {
  AIHubTraceKeys,
  DefaultAutoGuardSettings,
  collectResetExpiredTargets,
  createAIHubStore,
  derivePinnedAIPlatformsFromTrace,
  filterAndSortCodex,
  filterAndSortCursor,
  filterAndSortKiro,
  filterAndSortQoder,
  filterAndSortTrae,
  formatLiveQuotaTooltip,
  getEffectiveAntigravityQuota,
  getEffectiveCodexQuota,
  pickRecommendedAntigravity,
  pickRecommendedCodex,
  pickRecommendedCursor,
  pickRecommendedKiro,
  pickRecommendedQoder,
  pickRecommendedTrae,
  pickRecommendedWorkBuddy,
  resolveEffectiveWindow,
  setAllAIPlatformsPinnedInTrace,
  togglePinnedAIPlatformInTrace,
  useForegroundActiveRefresh,
  type AIHubSettings,
  type AIHubSnapshot,
  type AntigravityAccountRecord,
  type CodexAccountRecord,
  type CursorAccountRecord,
  type KiroAccountRecord,
  type LiveQuotaWindowMeta,
  type QoderAccountRecord,
  type TraeAccountRecord,
  type WorkBuddyAccountRecord,
} from "../index";

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

describe("AIHub pinned platforms & store persistence", () => {
  it("derives, toggles, and bulk-pins AI platforms in shell.pinned_routes while preserving non-AI workshops", () => {
    expect(derivePinnedAIPlatformsFromTrace("")).toEqual(["codex", "antigravity", "workbuddy"]);
    expect(derivePinnedAIPlatformsFromTrace("__empty__")).toEqual([]);
    expect(derivePinnedAIPlatformsFromTrace("ai-overview,workbuddy,codex,systools")).toEqual([
      "workbuddy",
      "codex",
    ]);

    const afterPinTrae = togglePinnedAIPlatformInTrace("ai-overview,codex,systools", "trae");
    expect(afterPinTrae).toBe("ai-overview,codex,trae,systools");

    const afterUnpinCodex = togglePinnedAIPlatformInTrace(afterPinTrae, "codex");
    expect(afterUnpinCodex).toBe("ai-overview,trae,systools");

    const allPinned = setAllAIPlatformsPinnedInTrace("ai-overview,workbuddy,systools");
    expect(derivePinnedAIPlatformsFromTrace(allPinned)).toEqual([
      "workbuddy",
      "codex",
      "antigravity",
      "trae",
      "qoder",
      "kiro",
      "cursor",
    ]);
    expect(allPinned.startsWith("ai-overview,workbuddy,")).toBe(true);
    expect(allPinned.endsWith(",systools")).toBe(true);
  });

  it("syncs tabFilters on trace.updated SSE and preserves per-platform subTab isolation", () => {
    const traces = new Map<string, string>();
    const listeners = new Map<string, Set<(payload: unknown) => void>>();
    const mockEnv = {
      backend: {
        call: () => new Promise(() => {}),
        subscribe: (topic: string, cb: (payload: unknown) => void) => {
          const set = listeners.get(topic) ?? new Set();
          set.add(cb);
          listeners.set(topic, set);
          return () => set.delete(cb);
        },
      },
      traceManager: {
        get: (key: string) => traces.get(key) ?? "",
        set: (key: string, val: string) => {
          traces.set(key, val);
        },
        setBatch: (batch: Record<string, string>) => {
          Object.entries(batch).forEach(([k, v]) => traces.set(k, v));
        },
        hydrateFromBackend: async () => {},
      },
    } as unknown as AppEnvironment;

    const store = createAIHubStore(mockEnv);
    store.getState().setTierFilters("antigravity", ["ULTRA"]);
    expect(traces.get(AIHubTraceKeys.aihubTabFilterAntigravity)).toContain("ULTRA");

    // Simulate external SSE update for codex filter
    const remoteCodexFilter = JSON.stringify({
      sortBy: "quota_desc",
      searchQuery: "team",
      groupFilters: [],
      tierFilters: ["PRO"],
      healthFilters: [],
      tagFilters: [],
    });
    traces.set(AIHubTraceKeys.aihubTabFilterCodex, remoteCodexFilter);
    listeners.get("trace.updated")?.forEach((cb) =>
      cb({
        updates: {
          [AIHubTraceKeys.aihubTabFilterCodex]: remoteCodexFilter,
        },
      }),
    );
    store.getState().hydrateFromTrace();

    expect(store.getState().tabFilters.codex.tierFilters).toEqual(["PRO"]);
    expect(store.getState().tabFilters.codex.sortBy).toBe("quota_desc");
    expect(store.getState().tabFilters.antigravity.tierFilters).toEqual(["ULTRA"]);

    store.getState().setPlatformSubTab("trae", "automation");
    expect(store.getState().platformSubTabs.trae).toBe("automation");
    expect(store.getState().platformSubTabs.antigravity).toBe("accounts");

    store.dispose?.();
  });

  it("triggers useForegroundActiveRefresh only after background -> foreground transition with debounce", () => {
    vi.useFakeTimers();
    const onForeground = vi.fn();

    const Harness: React.FC = () => {
      useForegroundActiveRefresh(onForeground);
      return <div data-testid="fg-harness" />;
    };
    render(<Harness />);

    fireEvent(window, new Event("focus"));
    expect(onForeground).not.toHaveBeenCalled();

    fireEvent(window, new Event("blur"));
    fireEvent(window, new Event("focus"));
    expect(onForeground).toHaveBeenCalledTimes(1);

    vi.advanceTimersByTime(5_000);
    fireEvent(window, new Event("blur"));
    fireEvent(window, new Event("focus"));
    expect(onForeground).toHaveBeenCalledTimes(1);

    vi.advanceTimersByTime(16_000);
    fireEvent(window, new Event("blur"));
    fireEvent(window, new Event("focus"));
    expect(onForeground).toHaveBeenCalledTimes(2);
  });
});

describe("AIHub quota projection, recommendation pickers & 4-platform filters", () => {
  const nowMs = 1_750_000_000_000;
  const baseSettings: AIHubSettings = {
    activeRefreshMinutes: 2,
    autoRefreshMinutes: 15,
    restartOnSwitch: true,
    privacyMode: false,
    codexSyncWsl: false,
    codexRestartAppOnSwitch: false,
    antigravitySyncIde: true,
    antigravitySyncCli: true,
    workbuddyAutoCheckin: { enabled: false, startTime: "08:30", endTime: "10:30" },
    autoBackup: { enabled: false, intervalHours: 24, retentionDays: 15, maxCount: 20, format: "vault" },
    autoGuard: DefaultAutoGuardSettings,
    wakeupRiskAccepted: false,
  };

  it("predicts restored quota on expired reset, preserves post-reset live deductions, and formats tooltips", () => {
    const expired = resolveEffectiveWindow(0, nowMs - 1000, nowMs, true);
    expect(expired.expiredReset).toBe(true);
    expect(expired.predictedRestored).toBe(true);
    expect(expired.percentage).toBe(100);
    expect(expired.resetLabel).toContain("已到重置点");

    const sampleLive: LiveQuotaWindowMeta = {
      projected: true,
      anchorPercentage: 80,
      anchorFraction: 0.8,
      anchorAtMs: Date.UTC(2026, 11, 6, 6, 20, 0),
      estimatedDropPct: 10.0,
      deltaCostUsd: 3.0,
      deltaRequests: 4,
      budgetUsd: 30,
      budgetSource: "calibrated",
      budgetConfidence: "high",
      lastReconciledAtMs: Date.UTC(2026, 11, 6, 6, 20, 0),
      lastCorrectionDeltaPct: -12.5,
      lastReconcileKind: "remote_gap",
    };

    const tip = formatLiveQuotaTooltip({ ...sampleLive, floorClamped: true }, "USD", 1);
    expect(tip).toContain("远端基准 80%");
    expect(tip).toContain("本机新增 -10.0%");
    expect(tip).toContain("4次");
    expect(tip).toContain("已达本地估算 1% 封底");
    expect(tip).toContain("对齐跨端消耗 (-12.5%)");

    const postNow = Date.UTC(2026, 11, 6, 8, 0, 0);
    const resetAt = postNow - 10 * 60_000;
    const postResetLive: LiveQuotaWindowMeta = {
      ...sampleLive,
      anchorPercentage: 100,
      anchorFraction: 1.0,
      anchorAtMs: resetAt,
      anchorFromReset: true,
      estimatedDropPct: 6.0,
    };
    const agEff = getEffectiveAntigravityQuota(
      [{ key: "gemini:5h", group: "gemini", period: "5h", label: "Gemini · 5h", percentage: 94, remainingFraction: 0.94, resetAt, exhausted: false, live: postResetLive }],
      postNow,
    );
    expect(agEff.buckets[0]?.effective.percentage).toBe(94);
    expect(agEff.buckets[0]?.effective.resetLabel).toContain("新周期估算");

    const cdxEff = getEffectiveCodexQuota(
      { hourlyPresent: true, hourlyPercentage: 94, hourlyResetAt: resetAt, hourlyLive: postResetLive, weeklyPresent: false, weeklyPercentage: 100, updatedAt: resetAt - 3600_000 },
      postNow,
    );
    expect(cdxEff?.hourly?.percentage).toBe(94);
    expect(cdxEff?.hourly?.resetLabel).toContain("新周期估算");
  });

  it("collects expired targets, pins active account first, and picks recommended accounts across all 7 platforms", () => {
    const codexList: CodexAccountRecord[] = [
      {
        id: "cx-active",
        email: "active@openai.com",
        authMode: "oauth",
        planType: "pro",
        quota: { hourlyPercentage: 12, hourlyResetAt: nowMs + 3_600_000, hourlyPresent: true, weeklyPercentage: 40, weeklyResetAt: nowMs + 86_400_000, weeklyPresent: true, updatedAt: nowMs - 10_000 },
        requiresReauth: false,
        priority: 1,
        createdAt: 1,
        lastUsedAt: 1,
        lastRefreshedAt: 1,
      },
      {
        id: "cx-best",
        email: "spare-high@openai.com",
        authMode: "oauth",
        planType: "team",
        quota: { hourlyPercentage: 0, hourlyResetAt: nowMs - 5_000, hourlyPresent: true, weeklyPercentage: 88, weeklyResetAt: nowMs + 86_400_000, weeklyPresent: true, updatedAt: nowMs - 600_000 },
        requiresReauth: false,
        priority: 0,
        createdAt: 1,
        lastUsedAt: 1,
        lastRefreshedAt: 1,
      },
    ];
    const agList: AntigravityAccountRecord[] = [
      { id: "ag-active", email: "ag-cur@gmail.com", isGcpTos: false, quota: { subscriptionTier: "PRO", isGcpTos: false, isForbidden: false, stale: false, buckets: [{ key: "claude:5h", group: "claude", period: "5h", label: "Claude · 5h", percentage: 10, resetAt: nowMs + 3_600_000, exhausted: false }], updatedAt: 1 }, requiresReauth: false, priority: 0, createdAt: 1, lastUsedAt: 1, lastRefreshedAt: 1 },
      { id: "ag-best", email: "ag-best@gmail.com", isGcpTos: false, quota: { subscriptionTier: "ULTRA", isGcpTos: false, isForbidden: false, stale: false, buckets: [{ key: "claude:5h", group: "claude", period: "5h", label: "Claude · 5h", percentage: 95, resetAt: nowMs + 3_600_000, exhausted: false }], updatedAt: 1 }, requiresReauth: false, priority: 1, createdAt: 1, lastUsedAt: 1, lastRefreshedAt: 1 },
    ];
    const wbList: WorkBuddyAccountRecord[] = [
      { id: "wb-active", email: "wb1@qq.com", nickname: "主号", quota: { planBadge: "FREE", planLabel: "免费版", totalLeft: 15, hasTotalLeft: true, unlimited: false, expiring24h: 0, dosageNormal: true, updatedAt: 1 }, requiresReauth: false, priority: 0, createdAt: 1, lastUsedAt: 1, lastRefreshedAt: 1 },
      { id: "wb-best", email: "wb2@qq.com", nickname: "大积分备用号", quota: { planBadge: "PRO", planLabel: "专业版", totalLeft: 2400, hasTotalLeft: true, unlimited: false, expiring24h: 120, dosageNormal: true, updatedAt: 1 }, requiresReauth: false, priority: 1, createdAt: 1, lastUsedAt: 1, lastRefreshedAt: 1 },
    ];

    const snapshotFixture: AIHubSnapshot = {
      summary: { totalAccounts: 6, codexCount: 2, antigravityCount: 2, workBuddyCount: 2, healthyAccounts: 6, lowQuotaAccounts: 0, needsReauthAccounts: 0, recycledCount: 0, workBuddyTotalLeft: 2415, workBuddyExpiring: 120, workBuddyCheckedIn: 0, detectedClients: 1 },
      settings: baseSettings,
      clients: [],
      groups: [],
      activeAccountIds: { codex: "cx-active", antigravity: "ag-active", workbuddy: "wb-active" },
      codexAccounts: codexList,
      antigravityAccounts: agList,
      workBuddyAccounts: wbList,
    };

    expect(collectResetExpiredTargets(snapshotFixture, nowMs)).toEqual([{ platform: "codex", id: "cx-best" }]);
    expect(pickRecommendedCodex(codexList, "cx-active", nowMs)?.account.id).toBe("cx-best");
    expect(pickRecommendedAntigravity(agList, "ag-active", nowMs)?.account.id).toBe("ag-best");
    expect(pickRecommendedWorkBuddy(wbList, "wb-active")?.account.id).toBe("wb-best");

    const baseCriteria = { keyword: "", groupFilters: [], tierFilters: [], healthFilters: [], tagFilters: [], sortBy: "quota_desc" as const, activeAccountId: "cx-active", nowMs };
    expect(filterAndSortCodex(codexList, { ...baseCriteria, currentFirst: true })[0]?.id).toBe("cx-active");
    expect(filterAndSortCodex(codexList, { ...baseCriteria, currentFirst: false })[0]?.id).toBe("cx-best");

    const traeCN: TraeAccountRecord = { id: "tr_cn_1", email: "cn@trae.cn", variant: "trae_cn", planType: "PRO", requiresReauth: false, priority: 0, createdAt: 1, lastUsedAt: 1, lastRefreshedAt: 1, quota: { planLabel: "PRO", usageModel: "credits", usedPercent: 25, remainingPercent: 75, hasUsage: true, creditsUsed: 125, creditsLimit: 500, creditsRemaining: 375, updatedAt: 1 } };
    const traeGlobal: TraeAccountRecord = { id: "tr_gl_1", email: "intl@trae.ai", variant: "trae", planType: "PRO", requiresReauth: false, priority: 1, createdAt: 1, lastUsedAt: 1, lastRefreshedAt: 1, quota: { planLabel: "PRO", usageModel: "usd", usedPercent: 40, remainingPercent: 60, hasUsage: true, spentUsd: 8, totalUsd: 20, updatedAt: 1 } };
    const qoderCN: QoderAccountRecord = { id: "qd_cn_1", email: "cn@qoder.cn", channel: "qoder_cn", planType: "PRO", requiresReauth: false, priority: 0, createdAt: 1, lastUsedAt: 1, lastRefreshedAt: 1, quota: { planTag: "PRO", isEnterpriseManaged: true, userQuota: { used: 20, total: 100, remaining: 80, percentage: 20, present: true }, addOnQuota: { used: 5, total: 50, remaining: 45, percentage: 10, present: true }, totalUsagePercent: 20, remainingPercent: 80, hasUsage: true, updatedAt: 1 } };
    const qoderGlobal: QoderAccountRecord = { id: "qd_gl_1", email: "intl@qoder.com", channel: "qoder", planType: "FREE", requiresReauth: false, priority: 1, createdAt: 1, lastUsedAt: 1, lastRefreshedAt: 1, quota: { planTag: "FREE", userQuota: { used: 10, total: 100, remaining: 90, percentage: 10, present: true }, addOnQuota: { used: 0, total: 0, remaining: 0, percentage: 0, present: false }, totalUsagePercent: 10, remainingPercent: 90, hasUsage: true, updatedAt: 1 } };
    const kiroGood: KiroAccountRecord = { id: "kr_1", email: "dev@kiro.dev", isBanned: false, requiresReauth: false, priority: 0, createdAt: 1, lastUsedAt: 1, lastRefreshedAt: 1, quota: { planName: "KIRO PRO", creditsTotal: 500, creditsUsed: 100, creditsRemaining: 400, remainingPercent: 80, hasCredits: true, hasBonus: false, bonusTotal: 0, bonusUsed: 0, bonusRemaining: 0, updatedAt: 1 } };
    const kiroBanned: KiroAccountRecord = { ...kiroGood, id: "kr_banned", isBanned: true, statusReason: "TemporarilySuspended" };
    const cursorAcc: CursorAccountRecord = { id: "cur_1", email: "pro@cursor.sh", membershipType: "pro_plus", isBanned: false, requiresReauth: false, priority: 0, createdAt: 1, lastUsedAt: 1, lastRefreshedAt: 1, quota: { planLabel: "PRO+", planBadge: "PRO_PLUS", allowancePeriod: "monthly", unifiedBilling: true, usedPercent: 30, remainingPercent: 70, hasUsage: true, credits: { balanceCents: 1550 }, updatedAt: 1 } };

    const plain = { keyword: "", groupFilters: [], tierFilters: [], healthFilters: [], tagFilters: [], sortBy: "manual" as const };
    expect(filterAndSortTrae([traeCN, traeGlobal], { ...plain, regionFilter: "cn" }).map((a) => a.id)).toEqual(["tr_cn_1"]);
    expect(filterAndSortTrae([traeCN, traeGlobal], { ...plain, regionFilter: "global" }).map((a) => a.id)).toEqual(["tr_gl_1"]);
    expect(filterAndSortQoder([qoderCN, qoderGlobal], { ...plain, regionFilter: "cn" }).map((a) => a.id)).toEqual(["qd_cn_1"]);
    expect(filterAndSortQoder([qoderCN, qoderGlobal], { ...plain, regionFilter: "global" }).map((a) => a.id)).toEqual(["qd_gl_1"]);
    expect(filterAndSortKiro([kiroGood, kiroBanned], { ...plain, healthFilters: ["healthy"] }).map((a) => a.id)).toEqual(["kr_1"]);
    expect(filterAndSortCursor([cursorAcc], { ...plain, keyword: "pro@cursor" }).map((a) => a.id)).toEqual(["cur_1"]);

    expect(pickRecommendedTrae([traeCN, traeGlobal], "tr_gl_1")?.account.id).toBe("tr_cn_1");
    expect(pickRecommendedQoder([qoderCN, qoderGlobal], "qd_cn_1")?.account.id).toBe("qd_gl_1");
    expect(pickRecommendedKiro([kiroBanned], undefined)).toBeNull();
    expect(pickRecommendedKiro([kiroGood, kiroBanned], undefined)?.account.id).toBe("kr_1");
    expect(pickRecommendedCursor([cursorAcc], undefined)?.reason).toContain("$15.50");
  });
});
