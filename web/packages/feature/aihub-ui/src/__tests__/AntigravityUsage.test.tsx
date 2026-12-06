import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import type { AppEnvironment } from "@mote/app-desktop-ipc";
import { DefaultAntigravitySmartRefreshSettings, type AntigravityAccountRecord } from "../types";
import { AntigravityAccountCard } from "../cards/AntigravityAccountCard";
import { PlatformUsageView } from "../usage/PlatformUsageView";
import { SmartRefreshSettingsCard } from "../dialogs/SmartRefreshSettingsCard";
import type { AGAccountUsageSummary, AGUsageDashboardResult, AGUsageEventsPage } from "../usage/types";

afterEach(() => {
  cleanup();
});

const baseAccount: AntigravityAccountRecord = {
  id: "ag-ultra",
  email: "xdd666a@outlook.com",
  isGcpTos: false,
  hasRefreshToken: true,
  quota: {
    subscriptionTier: "ULTRA LITE",
    isGcpTos: false,
    isForbidden: false,
    stale: false,
    buckets: [
      { key: "gemini:5h", group: "gemini", period: "5h", label: "Gemini · 5h", percentage: 84, remainingFraction: 0.84, exhausted: false },
      { key: "gemini:weekly", group: "gemini", period: "weekly", label: "Gemini · Weekly", percentage: 96, remainingFraction: 0.96, exhausted: false },
    ],
    updatedAt: 1796518000000,
  },
  requiresReauth: false,
  priority: 0,
  createdAt: 1,
  lastUsedAt: 1,
  lastRefreshedAt: 1,
};

const activeSummary: AGAccountUsageSummary = {
  accountId: "ag-ultra",
  email: "xdd666a@outlook.com",
  tier: "ULTRA LITE",
  windowStatus: "active",
  windowStartMs: 1796510000000,
  windowResetMs: 1797114800000,
  requestCount: 340,
  successCount: 337,
  errorCount: 3,
  totalTokens: 66_710_000,
  inputTokens: 1_970_000,
  cacheReadTokens: 64_200_000,
  outputTokens: 540_000,
  cacheHitPercent: 97.0,
  costUsd: 23.2,
  cacheSavingsUsd: 182.9,
  predictedWeeklyUsd: 580,
  remainingWeeklyUsd: 556.8,
  predicted5hUsd: 145,
  predictionSource: "calibrated",
  predictionConfidence: "medium",
};

describe("Antigravity card usage strip & usage analytics modal", () => {
  it("renders weekly cost, predicted weekly quota, cache hit rate, and invokes onOpenUsage on click", () => {
    const onOpenUsage = vi.fn();
    render(
      <AntigravityAccountCard
        account={baseAccount}
        isActive
        selected={false}
        isRefreshing={false}
        isSwitching={false}
        privacyMode={false}
        sortable={false}
        nowMs={1796518500000}
        usageSummary={activeSummary}
        onOpenUsage={onOpenUsage}
        onToggleSelect={vi.fn()}
        onCopyIdentity={vi.fn()}
        onOpenDetail={vi.fn()}
        onOpenModels={vi.fn()}
        onSwitch={vi.fn()}
        onRefresh={vi.fn()}
        onReauth={vi.fn()}
        onOpenValidation={vi.fn()}
        onEdit={vi.fn()}
        onDelete={vi.fn()}
      />,
    );

    const strip = screen.getByTestId("ag-usage-strip-ag-ultra");
    expect(strip.textContent).toContain("$23.20");
    expect(strip.textContent).toContain("$580");
    expect(strip.textContent).toContain("97.0%");
    expect(strip.textContent).toContain("66.71M");

    fireEvent.click(strip);
    expect(onOpenUsage).toHaveBeenCalledTimes(1);
  });

  it("renders equal-height fallback strip with prior weekly estimate when an account has no local usage", () => {
    render(
      <AntigravityAccountCard
        account={{
          ...baseAccount,
          id: "ag-pro",
          quota: { ...baseAccount.quota!, subscriptionTier: "PRO" },
        }}
        isActive={false}
        selected={false}
        isRefreshing={false}
        isSwitching={false}
        privacyMode={false}
        sortable={false}
        nowMs={1796518500000}
        onToggleSelect={vi.fn()}
        onCopyIdentity={vi.fn()}
        onOpenDetail={vi.fn()}
        onOpenModels={vi.fn()}
        onSwitch={vi.fn()}
        onRefresh={vi.fn()}
        onReauth={vi.fn()}
        onOpenValidation={vi.fn()}
        onEdit={vi.fn()}
        onDelete={vi.fn()}
      />,
    );

    const strip = screen.getByTestId("ag-usage-strip-ag-pro");
    expect(strip.textContent).toContain("$0.00");
    expect(strip.textContent).toContain("$120");
  });

  it("opens 4-tab usage modal, displays overview KPIs & heatmap, switches to requests with cache anomaly badge, and masks emails in privacy mode", async () => {
    const dashboardResp: AGUsageDashboardResult = {
      updatedAtMs: 1796518500000,
      preset: "weeklyQuota",
      rangeStartMs: 1796510000000,
      rangeEndMs: 1796518500000,
      rangeResetMs: 1797114800000,
      rangeStatus: "active",
      activeAccountEmail: "xdd666a@outlook.com",
      selectedAccount: "xdd666a@outlook.com",
      availableAccounts: ["xdd666a@outlook.com"],
      hasUnattributed: false,
      totalRequests: 340,
      successCount: 337,
      errorCount: 3,
      recordedCount: 0,
      retryErrorCount: 0,
      totalTokens: 66_710_000,
      inputTokens: 1_970_000,
      cacheReadTokens: 64_200_000,
      outputTokens: 540_000,
      thinkingTokens: 120_000,
      cacheHitPercent: 97.0,
      costUsd: 23.2,
      pricedCount: 340,
      avgCostUsd: 0.0682,
      cacheSavingsUsd: 182.9,
      currency: "USD",
      fxRate: 1,
      pricingMode: "standard",
      series: Array.from({ length: 32 }, (_, i) => ({ requests: i + 1, tokens: (i + 1) * 100000, costUsd: 0.5 })),
      heatmap: Array.from({ length: 371 }, (_, i) => ({
        startMs: 1796510000000 + i * 20000,
        endMs: 1796510000000 + (i + 1) * 20000,
        requests: i % 5 === 0 ? 3 : 0,
        tokens: i % 5 === 0 ? 50000 : 0,
        costUsd: i % 5 === 0 ? 0.1 : 0,
      })),
      models: [
        {
          id: "gemini-4-neon",
          requests: 340,
          success: 337,
          errors: 3,
          recorded: 0,
          retryErrorCount: 0,
          tokens: 66_710_000,
          inputTokens: 1_970_000,
          cacheReadTokens: 64_200_000,
          outputTokens: 540_000,
          thinkingTokens: 120_000,
          cacheHitPercent: 97.0,
          costUsd: 23.2,
          priced: 340,
          avgTtftMs: 1400,
          avgTps: 245.5,
          peakTps: 420.1,
          healthBuckets: Array.from({ length: 32 }, () => ({ good: 10, errors: 0, recorded: 0, retryErrorCount: 0 })),
        },
      ],
      bucketEstimates: [
        {
          bucketKey: "gemini:weekly",
          poolKey: "gemini",
          period: "weekly",
          label: "Gemini · Weekly",
          remainingFraction: 0.96,
          cycleStartMs: 1796510000000,
          resetTimeMs: 1797114800000,
          predictedTotalUsd: 580,
          remainingUsd: 556.8,
          observedCostUsd: 23.2,
          observedTokens: 66_710_000,
          observedRequests: 340,
          confidence: "medium",
          source: "calibrated",
          expectedPacePct: 98.5,
        },
      ],
      smartRefresh: {
        enabled: true,
        profile: "balanced",
        activeAccountId: "ag-ultra",
        activeEmail: "xdd666a@outlook.com",
        tier: "ULTRA LITE",
        deltaCostUsd: 2.1,
        deltaRequests: 14,
        estDrop5hPct: 1.4,
        threshold5hPct: 5,
        estDropWeeklyPct: 0.36,
        thresholdWeeklyPct: 1,
        budget5hUsd: 150,
        budgetWeeklyUsd: 580,
        driftMultiplier: 1,
        cooldownRemainingSec: 0,
        hourlyRefreshesUsed: 2,
        hourlyRefreshesMax: 20,
      },
    };

    const eventsResp: AGUsageEventsPage = {
      updatedAtMs: 1796518500000,
      total: 1,
      offset: 0,
      limit: 50,
      hasMore: false,
      currency: "USD",
      fxRate: 1,
      pricingMode: "standard",
      availableAccounts: ["xdd666a@outlook.com"],
      availableModels: ["Gemini 4 Hydrogen (Medium)"],
      hasUnattributed: false,
      anomalyCount: 1,
      items: [
        {
          id: "ev-1",
          conversationId: "conv-1",
          stepIndex: 1,
          timestampMs: 1796518557000,
          model: "Gemini 4 Hydrogen (Medium)",
          accountEmail: "xdd666a@outlook.com",
          inputTokens: 2560,
          cacheReadTokens: 48360,
          outputTokens: 716,
          cacheHitPercent: 95.0,
          ttftMs: 3500,
          tps: 303.8,
          costUsd: 0.01,
          status: "success",
          cacheAnomaly: { kind: "dropped", gapMs: 30000, prevHit: 96, curHit: 12, prevCache: 50000, curCache: 5000, prevTotalIn: 52000 },
        },
      ],
    };

    let activeCurrency = "USD";
    const rpcCall = vi.fn(async (method: string) => {
      const fx = activeCurrency === "CNY" ? 6.7 : 1;
      if (method === "aihub.antigravityUsageDashboard") {
        return { ...dashboardResp, currency: activeCurrency, fxRate: fx };
      }
      if (method === "aihub.antigravityUsageEvents") {
        return { ...eventsResp, currency: activeCurrency, fxRate: fx };
      }
      if (method === "aihub.antigravityUsagePricing") {
        return { rates: [{ model: "gemini-4-neon", input: 3, cache: 0.15, output: 15, source: "official", verifiedAt: "2026-11-19" }], checkedAt: "2026-11-19", source: "official", status: "snapshot", currency: activeCurrency, pricingMode: "standard", fxRates: { USD: 1, CNY: 6.7 } };
      }
      return {};
    });

    const mockEnv = {
      backend: { call: rpcCall, subscribe: vi.fn(() => () => {}) },
    } as unknown as AppEnvironment;

    const onUpdateSmartRefresh = vi.fn(async (next: typeof DefaultAntigravitySmartRefreshSettings) => {
      activeCurrency = next.displayCurrency;
    });

    render(
      <PlatformUsageView
        platform="antigravity"
        env={mockEnv}
        initialAccountKey="xdd666a@outlook.com"
        initialTab="overview"
        smartRefreshSettings={DefaultAntigravitySmartRefreshSettings}
        privacyMode
        standaloneWindow
        onClose={vi.fn()}
        onUpdateSmartRefresh={onUpdateSmartRefresh}
        onOpenSettings={vi.fn()}
        onAfterManualScan={vi.fn()}
      />,
    );

    await waitFor(() => {
      expect(screen.getByTestId("ag-usage-kpi-requests").textContent).toContain("340");
      expect(screen.getByTestId("ag-usage-kpi-cost").textContent).toContain("$23.20");
    });
    expect(screen.getByTestId("ag-usage-heatmap")).toBeTruthy();
    // 隐私脱敏模式不应明文暴露完整邮箱
    expect(screen.getByTestId("ag-usage-account-select").textContent).not.toContain("xdd666a@outlook.com");

    // 切换币种 USD -> CNY 并校验按钮文案与费用立即换算
    fireEvent.click(screen.getByTestId("ag-usage-toggle-currency"));
    await waitFor(() => {
      expect(onUpdateSmartRefresh).toHaveBeenCalledWith(expect.objectContaining({ displayCurrency: "CNY" }));
      expect(screen.getByTestId("ag-usage-toggle-currency").textContent).toContain("CNY ¥");
      expect(screen.getByTestId("ag-usage-kpi-cost").textContent).toContain("¥155.44");
    });
    // 切回 USD
    fireEvent.click(screen.getByTestId("ag-usage-toggle-currency"));
    await waitFor(() => {
      expect(screen.getByTestId("ag-usage-toggle-currency").textContent).toContain("USD $");
      expect(screen.getByTestId("ag-usage-kpi-cost").textContent).toContain("$23.20");
    });

    fireEvent.click(screen.getByTestId("ag-usage-tab-requests"));
    await waitFor(() => {
      expect(screen.getByTestId("ag-requests-table").textContent).toContain("Gemini 4 Hydrogen (Medium)");
      expect(screen.getByTestId("ag-cache-anomaly-badge").textContent).toContain("命中骤降");
    });

    fireEvent.click(screen.getByTestId("ag-usage-tab-quota"));
    await waitFor(() => {
      expect(screen.getByTestId("ag-estimate-bucket-gemini:weekly").textContent).toContain("$580");
      expect(screen.getByTestId("ag-smart-refresh-telemetry").textContent).toContain("均衡模式");
    });
  });

  it("updates smart refresh settings profile cleanly", () => {
    const onChange = vi.fn();
    render(
      <SmartRefreshSettingsCard
        value={DefaultAntigravitySmartRefreshSettings}
        onChange={onChange}
      />,
    );
    fireEvent.click(screen.getByTestId("smart-refresh-profile-conservative"));
    expect(onChange).toHaveBeenCalledWith(
      expect.objectContaining({
        profile: "conservative",
        minCooldownSeconds: 180,
        pro5hDropPct: 15,
      }),
    );
  });
});
