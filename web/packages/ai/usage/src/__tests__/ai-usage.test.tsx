import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import type { AppEnvironment } from "@mote/app-desktop-ipc";
import { PlatformUsageStrip, PlatformUsageView, buildPlatformUsageWindowURL } from "../index";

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
});
