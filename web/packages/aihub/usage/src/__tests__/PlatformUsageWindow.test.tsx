import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { AppEnvironmentProvider, type AppEnvironment } from "@mote/app-desktop-ipc";
import {
  DefaultAntigravitySmartRefreshSettings,
  type PlatformUsageDashboardResult,
} from "@mote/aihub-core";
import { PlatformUsageView, PlatformUsageWindowApp } from "../index";

afterEach(() => {
  cleanup();
});

describe("PlatformUsageView & PlatformUsageWindowApp", () => {
  it("renders Kiro Credits ledger view without currency toggle or fabricated tabs", async () => {
    const kiroDash: PlatformUsageDashboardResult = {
      platform: "kiro",
      capabilities: {
        platform: "kiro",
        mode: "credits_snapshot",
        sourceKind: "cloud",
        sourceLabel: "Credits 快照",
        hasCacheMetrics: false,
        hasLatencyMetrics: false,
        hasErrorEvents: false,
        hasBucketPrediction: false,
        hasPricingTable: false,
        hasSmartRefresh: false,
        canManualSync: true,
        dataSourceHint: "基于 Get-Usage-Limits 刷新快照",
        limitationNotice: "Kiro 官方未暴露单次 Token 与缓存命中率",
      },
      updatedAtMs: 1796518500000,
      preset: "weeklyQuota",
      rangeStartMs: 1796000000000,
      rangeEndMs: 1796518500000,
      rangeStatus: "active",
      selectedAccount: "all",
      availableAccounts: ["dev@kiro.test"],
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
      creditsUsed: 30.5,
      creditsTotal: 500,
      dailyBurnCredits: 6.2,
      estDaysLeft: 75,
      creditsLedger: [
        {
          id: "kiro:kr-1:2",
          accountId: "kr-1",
          accountLabel: "dev@kiro.test",
          timestampMs: 1796518000000,
          creditsUsed: 30.5,
          deltaCredits: 18,
          creditsTotal: 500,
          remainingPercent: 94,
        },
      ],
    };

    const mockEnv = {
      backend: {
        call: vi.fn(async () => kiroDash),
        subscribe: vi.fn(() => () => {}),
      },
    } as unknown as AppEnvironment;

    render(
      <PlatformUsageView
        platform="kiro"
        env={mockEnv}
        initialAccountKey="all"
        initialTab="overview"
        smartRefreshSettings={DefaultAntigravitySmartRefreshSettings}
        privacyMode={false}
        standaloneWindow
        onClose={vi.fn()}
        onUpdateSmartRefresh={vi.fn(async () => {})}
        onOpenSettings={vi.fn()}
        onAfterManualScan={vi.fn()}
      />,
    );

    await waitFor(() => {
      expect(screen.getByTestId("kiro-credits-ledger-view").textContent).toContain("30.5");
    });
    expect(screen.queryByTestId("platform-usage-toggle-currency")).toBeNull();
    expect(screen.queryByTestId("platform-usage-tab-errors")).toBeNull();
  });

  it("switches target via SSE and triggers native window controls in PlatformUsageWindowApp", async () => {
    const subscribers = new Map<string, (payload: unknown) => void>();
    const callSpy = vi.fn(async (method: string) => {
      if (method === "aihub.snapshot") {
        return {
          settings: { privacyMode: false },
          activeAccountIds: {},
          codexAccounts: [],
          antigravityAccounts: [],
          workBuddyAccounts: [],
          traeAccounts: [],
          qoderAccounts: [],
          kiroAccounts: [],
          cursorAccounts: [],
          groups: [],
          tags: [],
          instances: [],
          autoSwitchLogs: [],
        };
      }
      return {};
    });

    const backend = {
      call: callSpy,
      subscribe: vi.fn((topic: string, cb: (payload: unknown) => void) => {
        subscribers.set(topic, cb);
        return () => subscribers.delete(topic);
      }),
      close: vi.fn(),
    } as unknown as AppEnvironment["backend"];
    const env = {
      backend,
      traceManager: { get: vi.fn(() => ""), set: vi.fn(), setBatch: vi.fn() },
    } as unknown as AppEnvironment;

    window.history.replaceState({}, "", "/?view=platform-usage&platform=antigravity&account=a@example.com&tab=overview");
    render(
      <AppEnvironmentProvider value={env}>
        <PlatformUsageWindowApp />
      </AppEnvironmentProvider>,
    );

    await waitFor(() => {
      expect(screen.getByTestId("platform-usage-window")).toBeTruthy();
      expect(callSpy).toHaveBeenCalledWith(
        "aihub.antigravityUsageDashboard",
        expect.objectContaining({ accountEmail: "a@example.com" }),
      );
    });

    fireEvent.click(screen.getByTestId("ag-usage-minimize"));
    fireEvent.click(screen.getByTestId("ag-usage-maximize"));
    fireEvent.click(screen.getByTestId("ag-usage-close"));
    expect(callSpy).toHaveBeenCalledWith("aihub.minimizeUsageWindow", {});
    expect(callSpy).toHaveBeenCalledWith("aihub.maximizeUsageWindow", {});
    expect(callSpy).toHaveBeenCalledWith("aihub.closeUsageWindow", {});

    act(() => {
      subscribers.get("aihub.usageWindowTarget")?.({
        platform: "codex",
        accountKey: "dev@codex.test",
        tab: "requests",
      });
    });

    await waitFor(() => {
      expect(callSpy).toHaveBeenCalledWith(
        "aihub.platformUsageEvents",
        expect.objectContaining({ platform: "codex", accountKey: "dev@codex.test" }),
      );
    });
  });
});
