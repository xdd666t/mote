import { describe, expect, it, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import { AppEnvironmentProvider, type BackendClient } from "@mote/app-desktop-ipc";
import type { OperationTraceManager } from "@mote/core-persistence";
import {
  clearAIPlatformPlugins,
  registerAIPlatformPlugin,
  type OverviewSnapshot,
  type PlatformDescriptor,
  type PlatformSnapshot,
  type PublicAccountEnvelope,
} from "@mote/ai-sdk";
import { AIRuntimeProvider, StandardPlatformWorkbench } from "../index";

const MOCK_DESC: PlatformDescriptor = {
  id: "demo",
  displayName: "Demo AI",
  shortName: "Demo",
  microCode: "DM",
  brandColorLight: "#2563EB",
  brandColorDark: "#60A5FA",
  glyphKind: "demo",
  subtitle: "测试用虚拟平台",
  order: 1,
  defaultPinned: true,
  supportsOAuth: true,
  supportsCheckin: false,
  supportsUsage: false,
  supportsLive: false,
  supportsMulti: true,
  supportsWakeup: false,
};

const MOCK_ACC: PublicAccountEnvelope = {
  id: "acc-1",
  platform: "demo",
  identity: "alice@demo.test",
  displayName: "Alice",
  priority: 1,
  requiresReauth: false,
  hasCredentials: true,
  projection: {
    id: "acc-1",
    platform: "demo",
    title: "Alice",
    subtitle: "alice@demo.test",
    planLabel: "Pro",
    tierKey: "pro",
    health: "healthy",
    score: 88,
    remainingPct: 88,
    primaryMetric: "88%",
    searchHaystack: "alice@demo.test pro",
    canRefresh: true,
    canSwitch: true,
    canCheckin: false,
    eligibleForAuto: true,
    quotaChips: [{ label: "5h 窗口", percentage: 88, valueText: "88%" }],
  },
  createdAt: 1700000000000,
  lastUsedAt: 1700000000000,
  lastRefreshedAt: 1700000000000,
};

const MOCK_SNAP: PlatformSnapshot = {
  platform: "demo",
  revision: 1,
  descriptor: MOCK_DESC,
  activeAccountId: "acc-1",
  accounts: [MOCK_ACC],
  summary: {
    platform: "demo",
    total: 1,
    healthy: 1,
    lowQuota: 0,
    needsReauth: 0,
    activeAccount: MOCK_ACC.projection,
  },
  client: {
    platform: "demo",
    displayName: "Demo AI",
    detected: true,
    running: false,
    clientExeExists: true,
    diskMatched: true,
  },
  groups: [],
  tags: [],
  instances: [],
  wakeupTasks: [],
  platformSettings: {},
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
  proxyProfiles: [],
  fingerprintProfiles: [],
  accountProxies: {},
  accountFingerprints: {},
  updatedAtMs: 1700000000000,
};

const MOCK_OVERVIEW: OverviewSnapshot = {
  revision: 1,
  catalog: [MOCK_DESC],
  globalSettings: MOCK_SNAP.globalSettings,
  platforms: [
    {
      descriptor: MOCK_DESC,
      revision: 1,
      activeAccountId: "acc-1",
      summary: MOCK_SNAP.summary,
      client: MOCK_SNAP.client,
      accounts: [MOCK_ACC.projection],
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

function createFakeBackend(): BackendClient {
  return {
    call: vi.fn(async (method: string) => {
      if (method === "ai.getOverview") return MOCK_OVERVIEW;
      if (method === "ai.getPlatformSnapshot") return MOCK_SNAP;
      return {};
    }),
    subscribe: vi.fn(() => () => {}),
    onStatusChange: vi.fn(() => () => {}),
    getStatus: () => "connected",
  } as unknown as BackendClient;
}

const fakeTraceManager = {
  get: () => undefined,
  set: () => {},
  subscribe: () => () => {},
} as unknown as OperationTraceManager;

describe("@mote/ai-workbench", () => {
  it("renders StandardPlatformWorkbench with plugin-provided card", async () => {
    clearAIPlatformPlugins();
    registerAIPlatformPlugin({
      id: "demo",
      displayName: "Demo AI",
      shortName: "Demo",
      route: "/ai/demo",
      brandColorLight: "#2563EB",
      brandColorDark: "#60A5FA",
      order: 1,
      renderIcon: () => <span data-testid="demo-icon">D</span>,
      renderAccountCard: (ctx) => <div data-testid={`custom-card-${ctx.account.id}`}>{ctx.account.projection.title}</div>,
    });

    render(
      <AppEnvironmentProvider value={{ backend: createFakeBackend(), traceManager: fakeTraceManager }}>
        <AIRuntimeProvider>
          <StandardPlatformWorkbench platform="demo" />
        </AIRuntimeProvider>
      </AppEnvironmentProvider>,
    );

    await waitFor(() => {
      expect(screen.getByTestId("ai-platform-page-demo")).toBeTruthy();
      expect(screen.getByTestId("aihub-toolbar")).toBeTruthy();
      expect(screen.getByTestId("custom-card-acc-1")).toBeTruthy();
    });
    expect(screen.getByText("账号")).toBeTruthy();
    clearAIPlatformPlugins();
  });
});
