import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { AppEnvironmentProvider, type AppEnvironment } from "@mote/app-desktop-ipc";
import { PlatformUsageStrip, PlatformUsageView, PlatformUsageWindowApp, buildPlatformUsageWindowURL } from "../index";

afterEach(() => {
  cleanup();
});

describe("@mote/ai-usage", () => {
  it("builds usage window URLs cleanly for arbitrary platforms", () => {
    expect(buildPlatformUsageWindowURL("alpha", "user@alpha.dev", "requests")).toBe(
      "/?view=platform-usage&platform=alpha&account=user%40alpha.dev&tab=requests",
    );
  });

  it("renders credits_ledger and usd_budget usage strips generically", () => {
    const { rerender } = render(
      <PlatformUsageStrip
        platform="alpha"
        accountId="a1"
        summary={{
          accountId: "a1",
          accountKey: "a1",
          email: "a@example.com",
          tier: "PRO",
          windowStatus: "active",
          windowStartMs: 0,
          requestCount: 0,
          successCount: 0,
          errorCount: 0,
          totalTokens: 0,
          inputTokens: 0,
          cacheReadTokens: 0,
          outputTokens: 0,
          costUsd: 0,
          cacheSavingsUsd: 0,
          predictedWeeklyUsd: 0,
          remainingWeeklyUsd: 0,
          predicted5hUsd: 0,
          predictionSource: "official",
          predictionConfidence: "high",
          metricMode: "credits_ledger",
          creditsUsed: 120,
          creditsTotal: 500,
          dailyBurnCredits: 25,
          estDaysLeft: 15,
        }}
      />,
    );
    expect(screen.getByTestId("alpha-usage-strip-a1").textContent).toContain("120 Cr");
    expect(screen.getByTestId("alpha-usage-strip-a1").textContent).toContain("/ 500");

    rerender(
      <PlatformUsageStrip
        platform="beta"
        accountId="b1"
        summary={{
          accountId: "b1",
          accountKey: "b1",
          email: "b@example.com",
          tier: "PRO",
          windowStatus: "active",
          windowStartMs: 0,
          requestCount: 12,
          successCount: 12,
          errorCount: 0,
          totalTokens: 125_000,
          inputTokens: 80_000,
          cacheReadTokens: 30_000,
          outputTokens: 15_000,
          cacheHitPercent: 75,
          costUsd: 4.5,
          cacheSavingsUsd: 1.2,
          predictedWeeklyUsd: 120,
          remainingWeeklyUsd: 115.5,
          predicted5hUsd: 20,
          predictionSource: "official",
          predictionConfidence: "high",
          metricMode: "usd_budget",
        }}
      />,
    );
    expect(screen.getByTestId("beta-usage-strip-b1").textContent).toContain("$4.50");
    expect(screen.getByTestId("beta-usage-strip-b1").textContent).toContain("75.0%");
  });

  it("hides header source badge, expands body width, and supports dragging on empty header zones", async () => {
    const startWindowDrag = vi.fn();
    const onMaximize = vi.fn();
    const call = vi.fn(async () => ({
      platform: "alpha",
      capabilities: {
        platform: "alpha",
        mode: "token_full",
        sourceKind: "local",
        sourceLabel: "Local DB (.db)",
        hasCacheMetrics: true,
        hasLatencyMetrics: true,
        hasErrorEvents: true,
        hasBucketPrediction: true,
        hasPricingTable: true,
        hasSmartRefresh: false,
        canManualSync: true,
        dataSourceHint: "",
      },
      updatedAtMs: 1796518500000,
      preset: "weeklyQuota",
      rangeStartMs: 1796000000000,
      rangeEndMs: 1796518500000,
      rangeStatus: "active",
      selectedAccount: "all",
      availableAccounts: [],
      hasUnattributed: false,
      totalRequests: 12,
      successCount: 12,
      errorCount: 0,
      recordedCount: 0,
      retryErrorCount: 0,
      totalTokens: 1000,
      inputTokens: 800,
      cacheReadTokens: 0,
      outputTokens: 200,
      thinkingTokens: 0,
      pricedCount: 12,
      cacheSavingsUsd: 0,
      currency: "USD",
      fxRate: 1,
      pricingMode: "standard",
      series: [],
      heatmap: [],
      models: [],
    }));
    const env = {
      backend: {
        call,
        subscribe: vi.fn(() => () => {}),
        close: vi.fn(),
        startWindowDrag,
      },
    } as unknown as AppEnvironment;

    render(
      <PlatformUsageView
        platform="alpha"
        env={env}
        standaloneWindow
        onClose={vi.fn()}
        onMaximize={onMaximize}
      />,
    );

    await waitFor(() => {
      expect(call).toHaveBeenCalled();
    });

    const header = screen.getByTestId("platform-usage-header");
    expect(header.textContent).not.toContain("Local DB (.db)");
    expect(screen.getByTestId("platform-usage-content-wrap").className).toContain("max-w-[1280px]");

    fireEvent.mouseDown(screen.getByTestId("platform-usage-header-left-spacer"), { button: 0 });
    fireEvent.mouseDown(screen.getByTestId("platform-usage-header-right-spacer"), { button: 0 });
    expect(startWindowDrag).toHaveBeenCalledTimes(2);

    fireEvent.mouseDown(screen.getByTestId("platform-usage-tab-overview"), { button: 0 });
    fireEvent.mouseDown(screen.getByTestId("platform-usage-toggle-currency"), { button: 0 });
    expect(startWindowDrag).toHaveBeenCalledTimes(2);

    fireEvent.doubleClick(screen.getByTestId("platform-usage-header-right-spacer"), { button: 0 });
    expect(onMaximize).toHaveBeenCalledTimes(1);
  });

  it("renders per-account custom range prefix and weekly remote gap estimate on PlatformUsageStrip", () => {
    const baseSummary = {
      accountId: "u1",
      accountKey: "u1@example.com",
      email: "u1@example.com",
      tier: "PRO",
      windowStatus: "custom_range",
      windowStartMs: 1796400000000,
      windowEndMs: 1796486400000,
      activePreset: "24h",
      activeRangeLabel: "24h",
      requestCount: 6,
      successCount: 6,
      errorCount: 0,
      totalTokens: 50_000,
      inputTokens: 30_000,
      cacheReadTokens: 15_000,
      outputTokens: 5_000,
      costUsd: 12.5,
      observedCostUsd: 12.5,
      cacheSavingsUsd: 0.8,
      predictedWeeklyUsd: 120,
      remainingWeeklyUsd: 100,
      predicted5hUsd: 30,
      predictionSource: "tier_pool",
      predictionConfidence: "medium",
      metricMode: "usd_budget",
      periodLabel: "周额",
    };
    const { rerender } = render(
      <PlatformUsageStrip platform="alpha" accountId="u1" summary={baseSummary} />,
    );
    const stripText = screen.getByTestId("alpha-usage-strip-u1").textContent ?? "";
    expect(stripText).toContain("24h $12.50");
    expect(stripText).toContain("周额 ~$120");

    rerender(
      <PlatformUsageStrip
        platform="alpha"
        accountId="u1"
        summary={{
          ...baseSummary,
          windowStatus: "active",
          activePreset: "weeklyQuota",
          activeRangeLabel: "本轮",
          costUsd: 24,
          observedCostUsd: 24,
          estimatedGapCostUsd: 300,
          estimatedTotalCostUsd: 324,
          hasRemoteGap: true,
          gapRatioPct: 92.6,
          predictedWeeklyUsd: 600,
          remainingWeeklyUsd: 276,
          budgetScopeLabel: "Alpha 周额",
          calibrationNote: "3 段实测 · Δ$28.01 / Δ5.9%",
        }}
      />,
    );
    const stripEl = screen.getByTestId("alpha-usage-strip-u1");
    const gapText = stripEl.textContent ?? "";
    expect(gapText).toContain("本轮 $324.00");
    expect(gapText).not.toContain("≈$324.00");
    expect(gapText).toContain("· 周额 ~$600");
    const gapSpan = screen.getByText("本轮 $324.00 · 周额 ~$600");
    expect(gapSpan.className).toContain("text-[10px]");
    expect(gapSpan.className).not.toContain("font-semibold");

    // 实测校准与双窗比例推导均显示 ≈ 前缀
    rerender(
      <PlatformUsageStrip
        platform="alpha"
        accountId="u1"
        summary={{
          ...baseSummary,
          windowStatus: "active",
          activePreset: "weeklyQuota",
          activeRangeLabel: "本轮",
          costUsd: 48,
          observedCostUsd: 48,
          predictedWeeklyUsd: 481,
          remainingWeeklyUsd: 433,
          predictionSource: "calibrated",
          predictionConfidence: "high",
          budgetScopeLabel: "Alpha 周额",
          calibrationNote: "3 段实测 · Δ$28.01 / Δ5.9%",
        }}
      />,
    );
    expect(screen.getByTestId("alpha-usage-strip-u1").textContent ?? "").toContain("≈$481");
  });

  it("persists per-account preset/tab independently and keeps top tab when switching dropdown account", async () => {
    window.localStorage?.clear?.();
    const prefsStore = new Map<string, Record<string, unknown>>([
      [
        "alpha:b@example.com",
        {
          platform: "alpha",
          accountKey: "b@example.com",
          preset: "30d",
          activeTab: "quota",
          heatmapMetric: "cost",
          updatedAt: 100,
        },
      ],
    ]);
    const traceStore = new Map<string, string>();
    const call = vi.fn(async (method: string, params: Record<string, unknown>) => {
      if (method === "ai.getAccountUsagePref") {
        const k = `${params.platform}:${params.accountKey}`;
        return (
          prefsStore.get(k) ?? {
            platform: params.platform,
            accountKey: params.accountKey,
            preset: "weeklyQuota",
            activeTab: "overview",
            heatmapMetric: "tokens",
            updatedAt: 0,
          }
        );
      }
      if (method === "ai.setAccountUsagePref") {
        const k = `${params.platform}:${params.accountKey}`;
        const next = { ...(prefsStore.get(k) ?? {}), ...params, updatedAt: Date.now() };
        prefsStore.set(k, next);
        return next;
      }
      if (method === "ai.getUsageEvents") {
        return {
          platform: "alpha",
          capabilities: {
            platform: "alpha",
            mode: "token_full",
            sourceKind: "local",
            sourceLabel: "DB",
            hasCacheMetrics: true,
            hasLatencyMetrics: false,
            hasErrorEvents: true,
            hasBucketPrediction: true,
            hasPricingTable: true,
            hasSmartRefresh: false,
            canManualSync: true,
            dataSourceHint: "",
          },
          updatedAtMs: 1,
          total: 0,
          offset: 0,
          limit: 50,
          hasMore: false,
          currency: "USD",
          fxRate: 1,
          pricingMode: "standard",
          availableAccounts: ["a@example.com", "b@example.com"],
          availableModels: [],
          hasUnattributed: false,
          anomalyCount: 0,
          items: [],
        };
      }
      return {
        platform: "alpha",
        capabilities: {
          platform: "alpha",
          mode: "token_full",
          sourceKind: "local",
          sourceLabel: "DB",
          hasCacheMetrics: true,
          hasLatencyMetrics: false,
          hasErrorEvents: true,
          hasBucketPrediction: true,
          hasPricingTable: true,
          hasSmartRefresh: false,
          canManualSync: true,
          dataSourceHint: "",
        },
        updatedAtMs: 1,
        preset: String(params.preset ?? "weeklyQuota"),
        rangeStartMs: 1,
        rangeEndMs: 2,
        rangeStatus: "active",
        selectedAccount: String(params.accountKey ?? "all"),
        availableAccounts: ["a@example.com", "b@example.com"],
        hasUnattributed: false,
        totalRequests: 0,
        successCount: 0,
        errorCount: 0,
        recordedCount: 0,
        retryErrorCount: 0,
        totalTokens: 0,
        inputTokens: 0,
        cacheReadTokens: 0,
        outputTokens: 0,
        thinkingTokens: 0,
        pricedCount: 0,
        cacheSavingsUsd: 0,
        currency: "USD",
        fxRate: 1,
        pricingMode: "standard",
        series: [],
        heatmap: [],
        models: [],
      };
    });
    const env = {
      backend: { call, subscribe: vi.fn(() => () => {}), close: vi.fn() },
      traceManager: {
        get: (k: string) => traceStore.get(k) ?? "",
        set: (k: string, v: string) => {
          traceStore.set(k, v);
        },
      },
    } as unknown as AppEnvironment;

    const { unmount } = render(
      <PlatformUsageView
        platform="alpha"
        env={env}
        initialAccountKey="a@example.com"
        onClose={vi.fn()}
      />,
    );

    await waitFor(() => {
      expect(screen.getByTestId("usage-preset-select")).toBeTruthy();
    });

    // 切换账号 A 的时间范围为 24h，并切换 Tab 至请求事件
    fireEvent.click(screen.getByTestId("usage-preset-select"));
    fireEvent.click(screen.getByText("近 24 小时"));
    fireEvent.click(screen.getByTestId("platform-usage-tab-requests"));

    await waitFor(() => {
      expect(call).toHaveBeenCalledWith(
        "ai.setAccountUsagePref",
        expect.objectContaining({ platform: "alpha", accountKey: "a@example.com", preset: "24h" }),
      );
      expect(call).toHaveBeenCalledWith(
        "ai.setAccountUsagePref",
        expect.objectContaining({ platform: "alpha", accountKey: "a@example.com", activeTab: "requests" }),
      );
    });

    // 关闭并重新以账号 A 打开（不传 initialTab），应自动还原上次停留的 requests Tab
    unmount();
    render(
      <PlatformUsageView
        platform="alpha"
        env={env}
        initialAccountKey="a@example.com"
        onClose={vi.fn()}
      />,
    );
    await waitFor(() => {
      expect(screen.getByTestId("platform-usage-tab-requests").getAttribute("aria-selected")).toBe("true");
    });

    // 切回概览并验证账号 A 仍保持 24h，再在窗内下拉切换至账号 B，确认 B 还原为独立配置 30d 且顶栏保持在概览
    fireEvent.click(screen.getByTestId("platform-usage-tab-overview"));
    await waitFor(() => {
      expect(screen.getByTestId("usage-preset-select").textContent).toContain("近 24 小时");
    });
    fireEvent.click(screen.getByTestId("usage-account-select"));
    fireEvent.click(screen.getByText("b@example.com"));
    await waitFor(() => {
      expect(screen.getByTestId("usage-preset-select").textContent).toContain("近 30 天");
      expect(screen.getByTestId("platform-usage-tab-overview").getAttribute("aria-selected")).toBe("true");
    });
  });

  it("loads lightweight ai.getGlobalSettings instead of ai.getOverview on standalone window mount", async () => {
    window.history.replaceState({}, "", "/?view=platform-usage&platform=alpha");
    const call = vi.fn(async (method: string) => {
      if (method === "ai.getGlobalSettings") {
        return { displayCurrency: "CNY", pricingMode: "standard", privacyMode: false };
      }
      if (method === "ai.getAccountUsagePref") {
        return { platform: "alpha", accountKey: "all", preset: "weeklyQuota", activeTab: "overview", heatmapMetric: "tokens", updatedAt: 1 };
      }
      if (method === "ai.getUsageDashboard") {
        return {
          platform: "alpha",
          capabilities: {
            platform: "alpha", mode: "token_full", sourceKind: "local", sourceLabel: "DB",
            hasCacheMetrics: true, hasLatencyMetrics: false, hasErrorEvents: true, hasBucketPrediction: true,
            hasPricingTable: true, hasSmartRefresh: false, canManualSync: true, dataSourceHint: "",
          },
          updatedAtMs: 1, preset: "weeklyQuota", rangeStartMs: 1, rangeEndMs: 2, rangeStatus: "active",
          selectedAccount: "all", availableAccounts: [], hasUnattributed: false,
          totalRequests: 1, successCount: 1, errorCount: 0, recordedCount: 0, retryErrorCount: 0,
          totalTokens: 100, inputTokens: 80, cacheReadTokens: 0, outputTokens: 20, thinkingTokens: 0,
          pricedCount: 1, cacheSavingsUsd: 0, currency: "CNY", fxRate: 7.2, pricingMode: "standard",
          series: [], heatmap: [], models: [],
        };
      }
      return {};
    });
    const env = {
      backend: { call, subscribe: vi.fn(() => () => {}), close: vi.fn() },
    } as unknown as AppEnvironment;

    render(
      <AppEnvironmentProvider value={env}>
        <PlatformUsageWindowApp />
      </AppEnvironmentProvider>,
    );

    await waitFor(() => {
      expect(call).toHaveBeenCalledWith("ai.getGlobalSettings", {});
      expect(call).toHaveBeenCalledWith("ai.getUsageDashboard", expect.objectContaining({ platform: "alpha" }));
    });
    const calledMethods = call.mock.calls.map((c) => c[0]);
    expect(calledMethods).not.toContain("ai.getOverview");
    expect(calledMethods.filter((m) => m === "ai.getUsageDashboard").length).toBe(1);
  });
});
