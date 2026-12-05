import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { AppEnvironmentProvider, type AppEnvironment } from "@mote/app-desktop-ipc";
import { OperationTraceManager } from "@mote/core-persistence";
import { TaskbarQuickSwitcherPopover } from "../popover/TaskbarQuickSwitcherPopover";
import { aihubFeatureManifest } from "../manifest";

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
      if (method === "aihub.floatingCardState") {
        return { visible: false, alwaysOnTop: true, opacity: 1, supported: true };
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
    });

    fireEvent.click(screen.getByTestId("popover-account-c2"));
    await waitFor(() => {
      expect(callSpy).toHaveBeenCalledWith(
        "aihub.switchAccount",
        expect.objectContaining({ platform: "codex", id: "c2", trigger: "floating" }),
      );
    });
  });
});
