import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AppEnvironmentProvider, type AppEnvironment } from "@mote/app-desktop-ipc";
import { OperationTraceManager } from "@mote/core-persistence";
import { DashboardOverviewSection } from "../DashboardOverviewSection";
import { FloatingCardApp } from "../floating/FloatingCardApp";
import { TaskbarQuickSwitcherPopover } from "../popover/TaskbarQuickSwitcherPopover";
import { AIHubTraceKeys } from "../generated/traceKeys";
import { resolvePlatformQuickView } from "../platformScopedSelection";
import { DefaultAIHubSettings, type AIHubSnapshot } from "../types";

afterEach(() => {
  cleanup();
  window.localStorage?.clear?.();
});

function buildThreeSurfaceSnapshot(nowMs: number): AIHubSnapshot {
  return {
    summary: {
      totalAccounts: 3,
      healthyAccounts: 3,
      lowQuotaAccounts: 0,
      needsReauthAccounts: 0,
      recycledCount: 0,
      detectedClients: 1,
      codexCount: 3,
      antigravityCount: 0,
      workBuddyCount: 0,
      workBuddyTotalLeft: 0,
      workBuddyExpiring: 0,
      workBuddyCheckedIn: 0,
    },
    settings: {
      ...DefaultAIHubSettings,
      activeRefreshMinutes: 0,
      autoRefreshMinutes: 0,
      restartOnSwitch: false,
      privacyMode: false,
    },
    clients: [],
    groups: [],
    tags: [],
    activeAccountIds: { codex: "c1" },
    codexAccounts: [
      {
        id: "c1",
        email: "active-plus@demo.io",
        displayName: "ActivePlus",
        authMode: "oauth",
        planType: "pro",
        priority: 0,
        createdAt: 1,
        requiresReauth: false,
        lastUsedAt: 0,
        lastRefreshedAt: nowMs,
        quota: { hourlyPresent: true, hourlyPercentage: 25, weeklyPresent: true, weeklyPercentage: 30, hourlyResetAt: nowMs + 3600_000, updatedAt: nowMs },
      },
      {
        id: "c2",
        email: "free-full@demo.io",
        displayName: "FreeFull100",
        authMode: "oauth",
        planType: "free",
        priority: 1,
        createdAt: 2,
        requiresReauth: false,
        lastUsedAt: 0,
        lastRefreshedAt: nowMs,
        quota: { hourlyPresent: true, hourlyPercentage: 100, weeklyPresent: true, weeklyPercentage: 100, hourlyResetAt: nowMs + 3600_000, updatedAt: nowMs },
      },
      {
        id: "c3",
        email: "pro-backup@demo.io",
        displayName: "ProBackup82",
        authMode: "oauth",
        planType: "pro",
        priority: 2,
        createdAt: 3,
        requiresReauth: false,
        lastUsedAt: 0,
        lastRefreshedAt: nowMs,
        quota: { hourlyPresent: true, hourlyPercentage: 82, weeklyPresent: true, weeklyPercentage: 80, hourlyResetAt: nowMs + 3600_000, updatedAt: nowMs },
      },
    ],
    antigravityAccounts: [],
    workBuddyAccounts: [],
    traeAccounts: [],
    qoderAccounts: [],
    kiroAccounts: [],
    cursorAccounts: [],
  };
}

function createSharedEnv(snap: AIHubSnapshot, remoteTraces: Record<string, string>) {
  const callSpy = vi.fn(async (method: string) => {
    if (method === "aihub.snapshot") return snap;
    if (method === "aihub.floatingCardStatus") return { visible: true, alwaysOnTop: true, opacity: 1, supported: true };
    if (method === "trace.snapshot") return { ...remoteTraces };
    if (method === "trace.writeBatch") return { ...remoteTraces };
    return {};
  });
  const backend = {
    call: callSpy,
    subscribe: vi.fn(() => () => {}),
    close: vi.fn(),
  } as unknown as AppEnvironment["backend"];
  const traceManager = new OperationTraceManager({ backend });
  for (const [k, v] of Object.entries(remoteTraces)) {
    traceManager.set(k as never, v);
  }
  return { env: { backend, traceManager } as AppEnvironment, callSpy, traceManager };
}

describe("Three-surface unified recommendation & filter consistency", () => {
  it("resolves identical filtered recommendation & visible keys across Dashboard, Taskbar Popover, and Floating Card", async () => {
    const nowMs = Date.now();
    const snap = buildThreeSurfaceSnapshot(nowMs);
    const proOnlyFilter = {
      sortBy: "manual" as const,
      searchQuery: "",
      groupFilters: [],
      tierFilters: ["PRO"],
      healthFilters: [],
      tagFilters: [],
      activePresetId: "",
      presets: [],
    };
    const traces = {
      [AIHubTraceKeys.aihubTabFilterCodex]: JSON.stringify(proOnlyFilter),
    };

    // 0. 统一解析器断言：排除更高余量的 FREE 账号 c2，精准推荐 PRO 备用账号 c3
    const unified = resolvePlatformQuickView(snap, "codex", {
      tabFilter: proOnlyFilter,
      privacyMode: false,
      nowMs,
    });
    expect(unified.filterScoped).toBe(true);
    expect(unified.recommended?.id).toBe("c3");
    expect(unified.visibleKeys).toEqual(["codex:c1", "codex:c3"]);
    expect(unified.accountRows.map((r) => r.id)).toEqual(["c1", "c3"]);

    // 1. 软件主窗总览
    const { unmount: unmountMain } = render(
      <DashboardOverviewSection
        snapshot={snap}
        privacyMode={false}
        nowMs={nowMs}
        refreshingAll={false}
        busySwitchKey={null}
        importingPlatform={null}
        batchBusy={false}
        tabFilters={{ codex: proOnlyFilter }}
        onSelectPlatform={() => {}}
        onSwitchAccount={() => {}}
        onRefreshPlatform={() => {}}
        onRestartClient={() => {}}
        onImportLocal={() => {}}
        onOpenImport={() => {}}
        onCheckinAllWorkBuddy={() => {}}
      />,
    );
    expect(screen.getByTestId("aihub-dashboard-overview").textContent).toContain("ProBackup82");
    expect(screen.getByTestId("aihub-dashboard-overview").textContent).toContain("按筛选范围");
    expect(screen.getByTestId("aihub-dashboard-overview").textContent).not.toContain("FreeFull100");
    unmountMain();

    // 2. 任务栏/网速胶囊快捷弹窗
    const { env: popEnv } = createSharedEnv(snap, traces);
    const { unmount: unmountPopover } = render(
      <AppEnvironmentProvider value={popEnv}>
        <TaskbarQuickSwitcherPopover />
      </AppEnvironmentProvider>,
    );
    await waitFor(() => {
      expect(screen.getByTestId("popover-recommended-card").textContent).toContain("ProBackup82");
    });
    expect(screen.getByTestId("popover-recommended-card").textContent).toContain("按筛选范围");
    expect(screen.queryByTestId("popover-account-c2")).toBeNull();
    expect(screen.getByTestId("popover-account-c3")).toBeTruthy();
    unmountPopover();

    // 3. 独立悬浮小窗
    const { env: floatEnv } = createSharedEnv(snap, traces);
    render(
      <AppEnvironmentProvider value={floatEnv}>
        <FloatingCardApp />
      </AppEnvironmentProvider>,
    );
    await waitFor(() => {
      expect(screen.getByTestId("floating-recommended-card").textContent).toContain("ProBackup82");
    });
    expect(screen.getByTestId("floating-recommended-card").textContent).toContain("按筛选范围");
    expect(screen.getByTestId("floating-recommended-card").textContent).not.toContain("FreeFull100");
  });

  it("syncs updated filter from backend when taskbar popover regains focus", async () => {
    const nowMs = Date.now();
    const snap = buildThreeSurfaceSnapshot(nowMs);
    const remoteTraces: Record<string, string> = {};
    const { env } = createSharedEnv(snap, remoteTraces);

    render(
      <AppEnvironmentProvider value={env}>
        <TaskbarQuickSwitcherPopover />
      </AppEnvironmentProvider>,
    );

    // 初始无筛选：FreeFull100（100%）是推荐账号
    await waitFor(() => {
      expect(screen.getByTestId("popover-recommended-card").textContent).toContain("FreeFull100");
    });

    // 模拟主窗写入了 PRO 筛选，弹窗重新获得焦点自动从后端同步
    remoteTraces[AIHubTraceKeys.aihubTabFilterCodex] = JSON.stringify({
      sortBy: "manual",
      searchQuery: "",
      groupFilters: [],
      tierFilters: ["PRO"],
      healthFilters: [],
      tagFilters: [],
    });
    fireEvent(window, new Event("focus"));

    await waitFor(() => {
      expect(screen.getByTestId("popover-recommended-card").textContent).toContain("ProBackup82");
    });
    expect(screen.queryByTestId("popover-account-c2")).toBeNull();
  });
});
