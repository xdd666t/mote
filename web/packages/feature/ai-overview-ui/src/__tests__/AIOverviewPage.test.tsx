import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { AppEnvironmentProvider, type AppEnvironment } from "@mote/app-desktop-ipc";
import { NavigationProvider, type NavigationContextValue } from "@mote/core-navigation";
import {
  DefaultAIHubSettings,
  createDefaultTabFilterState,
  type AIHubSnapshot,
  type WorkBuddyAccountRecord,
} from "@mote/aihub-core";
import {
  AIOverviewPage,
  ActiveWorkBuddySummary,
  DashboardOverviewSection,
  aiOverviewFeatureManifest,
  buildOverviewSearchRows,
} from "../index";

afterEach(() => {
  cleanup();
});

const nowMs = 1_750_000_000_000;

function createSampleSnapshot(): AIHubSnapshot {
  return {
    summary: {
      totalAccounts: 4,
      codexCount: 2,
      antigravityCount: 1,
      workBuddyCount: 1,
      healthyAccounts: 4,
      lowQuotaAccounts: 0,
      needsReauthAccounts: 0,
      recycledCount: 0,
      workBuddyTotalLeft: 900,
      workBuddyExpiring: 30,
      workBuddyCheckedIn: 1,
      detectedClients: 2,
    },
    settings: DefaultAIHubSettings,
    clients: [
      {
        platform: "codex",
        displayName: "Codex",
        detected: true,
        running: true,
        credentialPath: "C:\\Users\\demo\\.codex\\auth.json",
        clientExeExists: true,
        installKind: "msix",
        activeAccountId: "cx-active",
        activeLabel: "active@openai.com",
        diskMatched: true,
      },
    ],
    groups: [{ id: "g_codex", platform: "codex", name: "主力工作区", order: 0, createdAt: 1 }],
    tags: [],
    activeAccountIds: { codex: "cx-active", antigravity: "ag-1", workbuddy: "wb-1" },
    codexAccounts: [
      {
        id: "cx-active",
        email: "active@openai.com",
        authMode: "oauth",
        planType: "pro",
        groupId: "g_codex",
        quota: {
          hourlyPercentage: 12,
          hourlyResetAt: nowMs + 3_600_000,
          hourlyPresent: true,
          weeklyPercentage: 40,
          weeklyResetAt: nowMs + 86_400_000,
          weeklyPresent: true,
          updatedAt: nowMs,
        },
        requiresReauth: false,
        priority: 0,
        createdAt: 1,
        lastUsedAt: 1,
        lastRefreshedAt: nowMs,
      },
      {
        id: "cx-best",
        email: "spare-high@openai.com",
        authMode: "oauth",
        planType: "team",
        quota: {
          hourlyPercentage: 95,
          hourlyResetAt: nowMs + 3_600_000,
          hourlyPresent: true,
          weeklyPercentage: 88,
          weeklyResetAt: nowMs + 86_400_000,
          weeklyPresent: true,
          updatedAt: nowMs,
        },
        requiresReauth: false,
        priority: 1,
        createdAt: 1,
        lastUsedAt: 1,
        lastRefreshedAt: nowMs,
      },
    ],
    antigravityAccounts: [
      {
        id: "ag-1",
        email: "ag@gmail.com",
        isGcpTos: false,
        tags: ["付费"],
        quota: {
          subscriptionTier: "ULTRA",
          isGcpTos: false,
          isForbidden: false,
          stale: false,
          buckets: [
            { key: "gemini:5h", group: "gemini", period: "5h", label: "Gemini · 5h", percentage: 85, exhausted: false },
          ],
          updatedAt: nowMs,
        },
        requiresReauth: false,
        priority: 0,
        createdAt: 1,
        lastUsedAt: 1,
        lastRefreshedAt: nowMs,
      },
    ],
    workBuddyAccounts: [
      {
        id: "wb-1",
        email: "wb@qq.com",
        nickname: "测试大橘",
        quota: {
          planBadge: "PRO",
          planLabel: "专业版",
          totalLeft: 900,
          hasTotalLeft: true,
          unlimited: false,
          expiring24h: 30,
          dosageNormal: true,
          updatedAt: nowMs,
        },
        checkin: { checkedInToday: true, active: true, streakDays: 67 },
        requiresReauth: false,
        priority: 0,
        createdAt: 1,
        lastUsedAt: 1,
        lastRefreshedAt: nowMs,
      },
    ],
  };
}

describe("AI Overview sidebar tab, manifest, dashboard & cross-platform search", () => {
  it("registers ai-overview manifest with taskbar-popover and platform-usage extra views", () => {
    expect(aiOverviewFeatureManifest.id).toBe("ai-overview");
    expect(aiOverviewFeatureManifest.defaultPinned).toBe(true);
    expect(aiOverviewFeatureManifest.extraViews?.["taskbar-popover"]).toBeDefined();
    expect(aiOverviewFeatureManifest.extraViews?.["platform-usage"]).toBeDefined();
  });

  it("builds cross-platform overview search rows with privacy masking and group names", () => {
    const snap = createSampleSnapshot();
    const groups = new Map([["g_codex", "主力工作区"]]);
    const rows = buildOverviewSearchRows(snap, "", snap.activeAccountIds, groups, true, true, nowMs);
    expect(rows).toHaveLength(4);
    expect(rows[0]?.title).toBe("ac***@openai.com");
    expect(rows[0]?.groupName).toBe("主力工作区");
    expect(rows[0]?.isActive).toBe(true);
    expect(rows[2]?.quotaSummary).toContain("Gemini · 5h 85%");
    expect(rows[3]?.quotaSummary).toContain("剩余 900 积分");
    expect(rows[3]?.quotaSummary).toContain("24h到期 30");
  });

  it("renders DashboardOverviewSection MSIX badge, recommended switch, scoped filter, and ActiveWorkBuddySummary without streak days", () => {
    const snap = createSampleSnapshot();
    const onSwitchAccount = vi.fn();
    const onSelectPlatform = vi.fn();

    const wbChecked: WorkBuddyAccountRecord = snap.workBuddyAccounts[0]!;
    render(
      <>
        <ActiveWorkBuddySummary account={wbChecked} privacyMode={false} />
        <DashboardOverviewSection
          snapshot={snap}
          privacyMode={false}
          nowMs={nowMs}
          refreshingAll={false}
          busySwitchKey={null}
          importingPlatform={null}
          batchBusy={false}
          tabFilters={{ codex: createDefaultTabFilterState() }}
          onSelectPlatform={onSelectPlatform}
          onSwitchAccount={onSwitchAccount}
          onRefreshPlatform={vi.fn()}
          onRestartClient={vi.fn()}
          onImportLocal={vi.fn()}
          onOpenImport={vi.fn()}
          onCheckinAllWorkBuddy={vi.fn()}
        />
      </>,
    );

    expect(screen.queryByText(/67天/)).toBeNull();
    expect(screen.getAllByText("今日已签").length).toBeGreaterThan(0);

    const cxCard = screen.getByTestId("overview-card-codex");
    expect(within(cxCard).getByText("MSIX 运行中")).toBeTruthy();
    expect(within(cxCard).getByText("spare-high@openai.com")).toBeTruthy();

    fireEvent.click(screen.getByTestId("overview-quick-switch-codex"));
    expect(onSwitchAccount).toHaveBeenCalledWith("codex", "cx-best");

    fireEvent.click(screen.getByTestId("overview-enter-antigravity"));
    expect(onSelectPlatform).toHaveBeenCalledWith("antigravity");
  });

  it("navigates to platform sidebar tab from AIOverviewPage card click and cross-platform search table", async () => {
    const snap = createSampleSnapshot();
    const navigate = vi.fn();
    const nav: NavigationContextValue = {
      activeRoute: "ai-overview",
      navigate,
      highlightEngineId: null,
      clearHighlightEngine: vi.fn(),
      openJobDrawer: vi.fn(),
      openCommandPalette: vi.fn(),
      openFileTray: vi.fn(),
      fileTray: [],
      addToFileTray: vi.fn(),
      removeFromFileTray: vi.fn(),
      clearFileTray: vi.fn(),
      pendingRelay: null,
      relayToWorkshop: vi.fn(),
      consumeRelay: vi.fn(() => null),
    };
    const env = {
      backend: {
        call: vi.fn(async (method: string) => (method === "aihub.snapshot" ? snap : {})),
        subscribe: vi.fn(() => () => {}),
      },
      traceManager: {
        get: vi.fn(() => ""),
        set: vi.fn(),
        setBatch: vi.fn(),
      },
    } as unknown as AppEnvironment;

    render(
      <AppEnvironmentProvider value={env}>
        <NavigationProvider value={nav}>
          <AIOverviewPage />
        </NavigationProvider>
      </AppEnvironmentProvider>,
    );

    await waitFor(() => {
      expect(screen.getByTestId("overview-enter-antigravity")).toBeTruthy();
    });

    // Summary pills are hoisted into toolbar; duplicate overview summary bar is hidden
    expect(screen.getByTestId("ai-overview-toolbar").textContent).toContain("账号");
    expect(screen.queryByTestId("aihub-overview-summary")).toBeNull();

    fireEvent.click(screen.getByTestId("overview-enter-antigravity"));
    expect(navigate).toHaveBeenCalledWith("antigravity");

    // Cross-platform search shows unified table with jump button to the platform tab
    fireEvent.click(screen.getByTestId("ai-search-trigger"));
    fireEvent.change(screen.getByTestId("ai-search-input"), { target: { value: "ag@gmail" } });

    await waitFor(() => {
      expect(screen.getByTestId("table-jump-antigravity-ag-1")).toBeTruthy();
    });
    fireEvent.click(screen.getByTestId("table-jump-antigravity-ag-1"));
    expect(navigate).toHaveBeenCalledWith("antigravity");
  });
});
