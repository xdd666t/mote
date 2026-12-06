import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { AppEnvironmentProvider, type BackendClient } from "@mote/app-desktop-ipc";
import type { OperationTraceManager } from "@mote/core-persistence";
import { AI_CURRENT_FIRST_TRACE_KEY, tabFilterTraceKey, type OverviewSnapshot } from "@mote/ai-sdk";
import { TaskbarQuickSwitcherPopover } from "../popover/TaskbarQuickSwitcherPopover";

afterEach(() => {
  cleanup();
});

const MOCK_OVERVIEW: OverviewSnapshot = {
  revision: 1,
  catalog: [
    {
      id: "beta",
      displayName: "Beta AI",
      shortName: "Beta",
      microCode: "BT",
      brandColorLight: "#059669",
      brandColorDark: "#34D399",
      glyphKind: "beta",
      subtitle: "测试平台 Beta",
      order: 1,
      defaultPinned: true,
      supportsOAuth: true,
      supportsCheckin: false,
      supportsUsage: false,
      supportsLive: false,
      supportsMulti: false,
      supportsWakeup: false,
    },
  ],
  globalSettings: {
    restartOnSwitch: true,
    privacyMode: false,
    displayCurrency: "USD",
    pricingMode: "standard",
    wakeupRiskAccepted: false,
    autoBackup: { enabled: false, intervalHours: 24, retentionDays: 7, maxCount: 10, format: "vault" },
    refreshStrategy: {
      mode: "hybrid",
      activeRefreshMinutes: 10,
      autoRefreshMinutes: 30,
      foregroundRefreshEnabled: true,
      quietHoursEnabled: false,
      quietHoursStart: "23:00",
      quietHoursEnd: "07:00",
      resetDueAutoVerify: true,
      localPollSeconds: 30,
      budgetSourceMode: "auto",
      floorClampPct: 0,
      crossResetVirtualAnchor: true,
      remoteGapAntiPollution: true,
      lowQuotaPreGuardVerify: true,
      localCalcDebugLog: false,
    },
  },
  platforms: [
    {
      descriptor: {
        id: "beta",
        displayName: "Beta AI",
        shortName: "Beta",
        microCode: "BT",
        brandColorLight: "#059669",
        brandColorDark: "#34D399",
        glyphKind: "beta",
        subtitle: "测试平台 Beta",
        order: 1,
        defaultPinned: true,
        supportsOAuth: true,
        supportsCheckin: false,
        supportsUsage: false,
        supportsLive: false,
        supportsMulti: false,
        supportsWakeup: false,
      },
      revision: 1,
      activeAccountId: "b-1",
      summary: { platform: "beta", total: 1, healthy: 1, lowQuota: 0, needsReauth: 0 },
      client: {
        platform: "beta",
        displayName: "Beta AI",
        detected: true,
        running: false,
        clientExeExists: true,
        diskMatched: true,
      },
      accounts: [
        {
          id: "b-1",
          platform: "beta",
          title: "bob@beta.dev",
          planLabel: "Max",
          tierKey: "max",
          health: "healthy",
          score: 80,
          remainingPct: 80,
          primaryMetric: "80%",
          searchHaystack: "bob@beta.dev",
          canRefresh: true,
          canSwitch: true,
          canCheckin: false,
          eligibleForAuto: true,
        },
      ],
    },
  ],
  totalAccounts: 1,
  healthyAccounts: 1,
  lowQuotaAccounts: 0,
  needsReauthAccounts: 0,
  recycledCount: 0,
  detectedClients: 1,
  updatedAtMs: 1700000000000,
};

describe("TaskbarQuickSwitcherPopover", () => {
  it("renders dynamic platform switcher and accounts", async () => {
    const backend = {
      call: vi.fn(async (method: string) => (method === "ai.getOverview" ? MOCK_OVERVIEW : {})),
      subscribe: vi.fn(() => () => {}),
      onStatusChange: vi.fn(() => () => {}),
      getStatus: () => "connected",
    } as unknown as BackendClient;
    const traceManager = { get: () => "", set: () => {}, subscribe: () => () => {} } as unknown as OperationTraceManager;

    render(
      <AppEnvironmentProvider value={{ backend, traceManager }}>
        <TaskbarQuickSwitcherPopover />
      </AppEnvironmentProvider>,
    );

    await waitFor(() => {
      expect(screen.getByTestId("taskbar-quick-switcher-popover")).toBeTruthy();
      expect(screen.getByTestId("popover-tab-beta")).toBeTruthy();
      expect(screen.getByTestId("popover-account-b-1")).toBeTruthy();
    });
  });

  it("syncs ai.current_first=false from OperationTrace so higher-quota account orders before active", async () => {
    const multiOverview: OverviewSnapshot = {
      ...MOCK_OVERVIEW,
      platforms: [
        {
          ...MOCK_OVERVIEW.platforms[0]!,
          activeAccountId: "b-1",
          accounts: [
            {
              ...MOCK_OVERVIEW.platforms[0]!.accounts[0]!,
              id: "b-1",
              title: "active-low@beta.dev",
              score: 30,
              remainingPct: 30,
              primaryMetric: "30%",
            },
            {
              ...MOCK_OVERVIEW.platforms[0]!.accounts[0]!,
              id: "b-2",
              title: "standby-high@beta.dev",
              score: 95,
              remainingPct: 95,
              primaryMetric: "95%",
            },
          ],
        },
      ],
    };
    const backend = {
      call: vi.fn(async (method: string) => (method === "ai.getOverview" ? multiOverview : {})),
      subscribe: vi.fn(() => () => {}),
      onStatusChange: vi.fn(() => () => {}),
      getStatus: () => "connected",
    } as unknown as BackendClient;
    const traces: Record<string, string> = {
      [AI_CURRENT_FIRST_TRACE_KEY]: "false",
      [tabFilterTraceKey("beta")]: JSON.stringify({ sortBy: "quota_desc" }),
    };
    const traceManager = {
      get: (k: string) => traces[k] ?? "",
      set: () => {},
      subscribe: () => () => {},
    } as unknown as OperationTraceManager;

    render(
      <AppEnvironmentProvider value={{ backend, traceManager }}>
        <TaskbarQuickSwitcherPopover />
      </AppEnvironmentProvider>,
    );

    await waitFor(() => {
      expect(screen.getByTestId("popover-account-b-2")).toBeTruthy();
    });
    const buttons = screen.getAllByTestId(/^popover-account-/);
    expect(buttons.map((b) => b.getAttribute("data-testid"))).toEqual([
      "popover-account-b-2",
      "popover-account-b-1",
    ]);
  });
});
