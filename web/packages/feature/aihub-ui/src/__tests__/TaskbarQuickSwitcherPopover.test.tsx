import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { AppEnvironmentProvider, type AppEnvironment } from "@mote/app-desktop-ipc";
import { OperationTraceManager } from "@mote/core-persistence";
import { TaskbarQuickSwitcherPopover } from "../popover/TaskbarQuickSwitcherPopover";
import { aihubFeatureManifest } from "../manifest";

afterEach(() => {
  cleanup();
});

function createMockEnv(callSpy: ReturnType<typeof vi.fn>): AppEnvironment {
  const backend = {
    call: callSpy,
    subscribe: vi.fn(() => () => {}),
    close: vi.fn(),
  } as unknown as AppEnvironment["backend"];
  const traceManager = new OperationTraceManager({ backend });
  return { backend, traceManager };
}

describe("TaskbarQuickSwitcherPopover", () => {
  it("registers taskbar-popover extra view and switches accounts on click", async () => {
    expect(aihubFeatureManifest.extraViews?.["taskbar-popover"]).toBeDefined();

    const now = Date.now();
    const callSpy = vi.fn(async (method: string) => {
      if (method === "aihub.snapshot") {
        return {
          settings: { privacyMode: false },
          activeAccountIds: { codex: "c1" },
          codexAccounts: [
            {
              id: "c1",
              email: "first@example.com",
              displayName: "PrimaryDev",
              planType: "plus",
              quota: { hourlyPresent: true, hourlyPercentage: 22, weeklyPresent: true, weeklyPercentage: 40 },
            },
            {
              id: "c2",
              email: "backup@example.com",
              displayName: "BackupFull",
              planType: "pro",
              quota: { hourlyPresent: true, hourlyPercentage: 100, weeklyPresent: true, weeklyPercentage: 95, hourlyResetAt: now + 3600_000 },
            },
          ],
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
      if (method === "aihub.platformUsageSummaries") {
        return {
          platform: "codex",
          currency: "USD",
          fxRate: 1,
          pricingMode: "standard",
          summaries: {
            c1: {
              accountId: "c1",
              accountKey: "first@example.com",
              requestCount: 120,
              totalTokens: 51_920_000,
              inputTokens: 3_000_000,
              cacheReadTokens: 48_000_000,
              outputTokens: 920_000,
              thinkingTokens: 0,
              costUsd: 24.84,
              cacheHitPercent: 92.9,
              cacheSavingsUsd: 110,
              predictedWeeklyUsd: 117,
              remainingWeeklyUsd: 92.16,
              predictionSource: "calibrated",
              predictionConfidence: "high",
              windowStatus: "active",
            },
          },
        };
      }
      if (method === "aihub.openUsageWindow") {
        return { ok: true, standalone: true };
      }
      if (method === "aihub.switchAccount") {
        return { ok: true, accountLabel: "BackupFull" };
      }
      return {};
    });

    const env = createMockEnv(callSpy);
    render(
      <AppEnvironmentProvider value={env}>
        <TaskbarQuickSwitcherPopover />
      </AppEnvironmentProvider>,
    );

    await waitFor(() => {
      expect(screen.getByTestId("taskbar-quick-switcher-popover")).toBeTruthy();
      expect(screen.getByTestId("popover-account-c2")).toBeTruthy();
      const strip = screen.getByTestId("popover-usage-strip-codex-c1");
      expect(strip.textContent).toContain("$24.84");
    });

    const usageStrip = screen.getByTestId("popover-usage-strip-codex-c1");
    expect(usageStrip.textContent).toContain("$24.84");
    expect(usageStrip.textContent).toContain("92.9%");
    expect(usageStrip.textContent).toContain("51.92M");

    fireEvent.click(usageStrip);
    await waitFor(() => {
      expect(callSpy).toHaveBeenCalledWith(
        "aihub.openUsageWindow",
        expect.objectContaining({
          platform: "codex",
          accountKey: "first@example.com",
          tab: "overview",
        }),
      );
    });

    fireEvent.click(screen.getByTestId("popover-account-c2"));
    await waitFor(() => {
      expect(callSpy).toHaveBeenCalledWith(
        "aihub.switchAccount",
        expect.objectContaining({ platform: "codex", id: "c2", trigger: "floating" }),
      );
    });

    // 验证一行式顶栏内置 [⊞] 平台外露管理与折叠切换面板
    fireEvent.click(screen.getByTestId("popover-platform-overflow-trigger"));
    expect(screen.getByTestId("popover-platform-overflow-panel")).toBeTruthy();

    // 点击顶部区域空白处也能关闭外露管理弹窗
    fireEvent.mouseDown(screen.getByTestId("popover-header"));
    expect(screen.queryByTestId("popover-platform-overflow-panel")).toBeNull();

    // 再次打开后，点击 [⊞] 自身仍可正常关闭（无 mousedown/click 竞态重开）
    fireEvent.click(screen.getByTestId("popover-platform-overflow-trigger"));
    expect(screen.getByTestId("popover-platform-overflow-panel")).toBeTruthy();
    fireEvent.mouseDown(screen.getByTestId("popover-platform-overflow-trigger"));
    fireEvent.click(screen.getByTestId("popover-platform-overflow-trigger"));
    expect(screen.queryByTestId("popover-platform-overflow-panel")).toBeNull();

    // 再次打开后，点击顶栏平台胶囊可同时关闭弹窗并切换平台
    fireEvent.click(screen.getByTestId("popover-platform-overflow-trigger"));
    expect(screen.getByTestId("popover-platform-overflow-panel")).toBeTruthy();
    fireEvent.mouseDown(screen.getByTestId("popover-tab-codex"));
    fireEvent.click(screen.getByTestId("popover-tab-codex"));
    expect(screen.queryByTestId("popover-platform-overflow-panel")).toBeNull();

    // 再次打开并从面板切换已收纳平台
    fireEvent.click(screen.getByTestId("popover-platform-overflow-trigger"));
    expect(screen.getByTestId("popover-platform-overflow-panel")).toBeTruthy();
    fireEvent.click(screen.getByTestId("popover-platform-menu-switch-antigravity"));
    await waitFor(() => {
      expect(callSpy).toHaveBeenCalledWith(
        "aihub.selectTaskbarPlatform",
        expect.objectContaining({ platform: "antigravity" }),
      );
    });
    expect(screen.getByTestId("popover-platform-overflow-active-label").textContent).toBe("AG");
  });

  it("renders shimmer skeleton while initial snapshot is pending without flashing empty copy", async () => {
    const deferred: { resolve: ((val: unknown) => void) | null } = { resolve: null };
    const callSpy = vi.fn((method: string) => {
      if (method === "aihub.snapshot") {
        return new Promise((resolve) => {
          deferred.resolve = resolve;
        });
      }
      return Promise.resolve({});
    });

    const env = createMockEnv(callSpy);
    render(
      <AppEnvironmentProvider value={env}>
        <TaskbarQuickSwitcherPopover />
      </AppEnvironmentProvider>,
    );

    expect(screen.getByTestId("popover-loading-skeleton")).toBeTruthy();
    expect(screen.getByTestId("popover-header-skeleton-tabs")).toBeTruthy();
    expect(screen.queryByText(/暂无激活/)).toBeNull();
    expect(screen.queryByText(/尚未添加该平台账号/)).toBeNull();

    deferred.resolve?.({
      settings: { privacyMode: false },
      activeAccountIds: { codex: "c1" },
      codexAccounts: [
        {
          id: "c1",
          email: "ready@example.com",
          displayName: "ReadyUser",
          planType: "pro",
          quota: { hourlyPresent: true, hourlyPercentage: 88, weeklyPresent: true, weeklyPercentage: 92 },
        },
      ],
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
    });

    await waitFor(() => {
      expect(screen.queryByTestId("popover-loading-skeleton")).toBeNull();
      expect(screen.getByTestId("popover-account-c1")).toBeTruthy();
    });
  });

  it("shows retry state when initial snapshot fails and recovers on retry click", async () => {
    let attempts = 0;
    const callSpy = vi.fn(async (method: string) => {
      if (method === "aihub.snapshot") {
        attempts += 1;
        if (attempts === 1) {
          throw new Error("backend unavailable");
        }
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

    const env = createMockEnv(callSpy);
    render(
      <AppEnvironmentProvider value={env}>
        <TaskbarQuickSwitcherPopover />
      </AppEnvironmentProvider>,
    );

    await waitFor(() => {
      expect(screen.getByTestId("popover-load-error")).toBeTruthy();
    });

    fireEvent.click(screen.getByTestId("popover-retry-load"));

    await waitFor(() => {
      expect(screen.queryByTestId("popover-load-error")).toBeNull();
      expect(screen.getByText("尚未添加该平台账号")).toBeTruthy();
    });
  });
});
