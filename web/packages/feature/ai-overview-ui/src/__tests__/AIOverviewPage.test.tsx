import { describe, expect, it, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import { AppEnvironmentProvider, type BackendClient } from "@mote/app-desktop-ipc";
import type { OperationTraceManager } from "@mote/core-persistence";
import type { OverviewSnapshot } from "@mote/ai-sdk";
import { AIRuntimeProvider } from "@mote/ai-workbench";
import { AIOverviewPage } from "../AIOverviewPage";

const MOCK_OVERVIEW: OverviewSnapshot = {
  revision: 1,
  catalog: [
    {
      id: "alpha",
      displayName: "Alpha AI",
      shortName: "Alpha",
      microCode: "AL",
      brandColorLight: "#2563EB",
      brandColorDark: "#60A5FA",
      glyphKind: "alpha",
      subtitle: "测试平台 Alpha",
      order: 1,
      defaultPinned: true,
      supportsOAuth: true,
      supportsCheckin: true,
      supportsUsage: true,
      supportsLive: false,
      supportsMulti: true,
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
        id: "alpha",
        displayName: "Alpha AI",
        shortName: "Alpha",
        microCode: "AL",
        brandColorLight: "#2563EB",
        brandColorDark: "#60A5FA",
        glyphKind: "alpha",
        subtitle: "测试平台 Alpha",
        order: 1,
        defaultPinned: true,
        supportsOAuth: true,
        supportsCheckin: true,
        supportsUsage: true,
        supportsLive: false,
        supportsMulti: true,
        supportsWakeup: false,
      },
      revision: 1,
      activeAccountId: "a-1",
      summary: {
        platform: "alpha",
        total: 1,
        healthy: 1,
        lowQuota: 0,
        needsReauth: 0,
        activeAccount: {
          id: "a-1",
          platform: "alpha",
          title: "alice@alpha.dev",
          planLabel: "Pro",
          tierKey: "pro",
          health: "healthy",
          score: 92,
          remainingPct: 92,
          primaryMetric: "92%",
          searchHaystack: "alice@alpha.dev pro",
          canRefresh: true,
          canSwitch: true,
          canCheckin: true,
          eligibleForAuto: true,
          quotaChips: [{ label: "5h", percentage: 92, valueText: "92%" }],
        },
      },
      client: {
        platform: "alpha",
        displayName: "Alpha AI",
        detected: true,
        running: true,
        clientExeExists: true,
        diskMatched: true,
      },
      accounts: [
        {
          id: "a-1",
          platform: "alpha",
          title: "alice@alpha.dev",
          planLabel: "Pro",
          tierKey: "pro",
          health: "healthy",
          score: 92,
          remainingPct: 92,
          primaryMetric: "92%",
          searchHaystack: "alice@alpha.dev pro",
          canRefresh: true,
          canSwitch: true,
          canCheckin: true,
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

function createBackend(): BackendClient {
  return {
    call: vi.fn(async (method: string) => {
      if (method === "ai.getOverview") return MOCK_OVERVIEW;
      return {};
    }),
    subscribe: vi.fn(() => () => {}),
    onStatusChange: vi.fn(() => () => {}),
    getStatus: () => "connected",
  } as unknown as BackendClient;
}

const traceManager = {
  get: () => "",
  set: () => {},
  subscribe: () => () => {},
} as unknown as OperationTraceManager;

describe("AIOverviewPage (data-driven zero platform hardcode)", () => {
  it("renders dynamic platform card from OverviewSnapshot", async () => {
    render(
      <AppEnvironmentProvider value={{ backend: createBackend(), traceManager }}>
        <AIRuntimeProvider>
          <AIOverviewPage />
        </AIRuntimeProvider>
      </AppEnvironmentProvider>,
    );

    await waitFor(() => {
      expect(screen.getByTestId("ai-overview-toolbar")).toBeTruthy();
      expect(screen.getByTestId("overview-card-alpha")).toBeTruthy();
    });
    expect(screen.getByText("Alpha AI")).toBeTruthy();
    expect(screen.getByText("alice@alpha.dev")).toBeTruthy();
  });
});
