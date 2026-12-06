import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { AppEnvironmentProvider, type AppEnvironment } from "@mote/app-desktop-ipc";
import { OperationTraceKeys, OperationTraceManager } from "@mote/core-persistence";
import { DefaultAIHubSettings, type AIHubSnapshot } from "@mote/aihub-core";
import { TaskbarQuickSwitcherPopover } from "../popover/TaskbarQuickSwitcherPopover";

afterEach(() => {
  cleanup();
  window.localStorage?.clear?.();
  window.history.replaceState({}, "", "/");
});

const sampleSnap: AIHubSnapshot = {
  summary: {
    totalAccounts: 2,
    healthyAccounts: 2,
    lowQuotaAccounts: 0,
    needsReauthAccounts: 0,
    recycledCount: 0,
    detectedClients: 1,
    codexCount: 1,
    antigravityCount: 1,
    workBuddyCount: 0,
    workBuddyTotalLeft: 0,
    workBuddyExpiring: 0,
    workBuddyCheckedIn: 0,
  },
  settings: DefaultAIHubSettings,
  clients: [],
  groups: [],
  tags: [],
  activeAccountIds: { codex: "c1", antigravity: "a1" },
  codexAccounts: [
    {
      id: "c1",
      email: "dev@openai.com",
      authMode: "oauth",
      planType: "pro",
      requiresReauth: false,
      priority: 0,
      createdAt: 1,
      lastUsedAt: 1,
      lastRefreshedAt: 1,
    },
  ],
  antigravityAccounts: [
    {
      id: "a1",
      email: "ag@gmail.com",
      isGcpTos: false,
      requiresReauth: false,
      priority: 0,
      createdAt: 1,
      lastUsedAt: 1,
      lastRefreshedAt: 1,
    },
  ],
  workBuddyAccounts: [],
};

function createPopoverEnv(opts?: {
  initialPinned?: string;
  snapshotDelay?: Promise<AIHubSnapshot>;
  failSnapshot?: boolean;
}) {
  const listeners = new Map<string, Set<(payload: unknown) => void>>();
  const remoteTraces: Record<string, string> = {};
  if (opts?.initialPinned !== undefined) {
    remoteTraces[OperationTraceKeys.shellPinnedRoutes] = opts.initialPinned;
  }

  let shouldFail = Boolean(opts?.failSnapshot);
  const callSpy = vi.fn(async (method: string, params?: Record<string, unknown>) => {
    if (method === "aihub.snapshot") {
      if (opts?.snapshotDelay) return opts.snapshotDelay;
      if (shouldFail) throw new Error("network_down");
      return sampleSnap;
    }
    if (method === "trace.snapshot") return { ...remoteTraces };
    if (method === "trace.writeBatch") {
      const updates = (params as { updates?: Record<string, string> } | undefined)?.updates ?? {};
      Object.assign(remoteTraces, updates);
      return { ...remoteTraces };
    }
    return {};
  });

  const backend = {
    call: callSpy,
    subscribe: vi.fn((topic: string, cb: (payload: unknown) => void) => {
      const set = listeners.get(topic) ?? new Set();
      set.add(cb);
      listeners.set(topic, set);
      return () => set.delete(cb);
    }),
    close: vi.fn(),
  } as unknown as AppEnvironment["backend"];

  const traceManager = new OperationTraceManager({ backend });
  if (opts?.initialPinned !== undefined) {
    traceManager.set(OperationTraceKeys.shellPinnedRoutes, opts.initialPinned);
  }
  const traceSetSpy = vi.spyOn(traceManager, "set");

  return {
    env: { backend, traceManager } as AppEnvironment,
    callSpy,
    traceSetSpy,
    setShouldFail: (v: boolean) => {
      shouldFail = v;
    },
    emit: (topic: string, payload: unknown) => {
      listeners.get(topic)?.forEach((cb) => cb(payload));
    },
  };
}

describe("TaskbarQuickSwitcherPopover sidebar sync & navigation", () => {
  it("syncs pill order with shell.pinned_routes, toggles pins, pins all, and wakes main window to active platform", async () => {
    const { env, callSpy, traceSetSpy, emit } = createPopoverEnv({
      initialPinned: "ai-overview,antigravity,codex,systools",
    });

    render(
      <AppEnvironmentProvider value={env}>
        <TaskbarQuickSwitcherPopover />
      </AppEnvironmentProvider>,
    );

    await waitFor(() => {
      expect(screen.getByTestId("popover-tab-antigravity")).toBeTruthy();
    });

    // Exact sidebar order: Antigravity before Codex
    const tablist = screen.getByRole("tablist", { name: "快捷切号平台切换" });
    const tabs = within(tablist).getAllByRole("tab");
    expect(tabs.map((t) => t.getAttribute("data-testid"))).toEqual([
      "popover-tab-antigravity",
      "popover-tab-codex",
    ]);

    // Switch to Antigravity and click "打开主界面" -> focusMainWindow({ platform: "antigravity" })
    fireEvent.click(screen.getByTestId("popover-tab-antigravity"));
    fireEvent.click(screen.getByTestId("popover-open-main-window"));
    expect(callSpy).toHaveBeenCalledWith("aihub.focusMainWindow", { platform: "antigravity" });

    // Open [⊞] overflow panel, pin Trae -> updates shell.pinned_routes preserving ai-overview and systools
    fireEvent.click(screen.getByTestId("popover-platform-overflow-trigger"));
    const panel = screen.getByTestId("popover-platform-overflow-panel");
    fireEvent.click(within(panel).getByTestId("popover-platform-pin-trae"));
    expect(traceSetSpy).toHaveBeenCalledWith(
      OperationTraceKeys.shellPinnedRoutes,
      "ai-overview,antigravity,codex,trae,systools",
    );

    // Click "全部固定" -> all 7 platforms pinned
    fireEvent.click(within(panel).getByTestId("popover-platform-show-all"));
    const lastWrite = traceSetSpy.mock.calls.at(-1)?.[1] ?? "";
    expect(lastWrite).toContain("cursor");
    expect(lastWrite).toContain("kiro");
    expect(lastWrite).toContain("qoder");
    expect(lastWrite).toContain("workbuddy");

    // Live SSE trace.updated from main window sidebar reorders pills immediately
    act(() => {
      emit("trace.updated", {
        updates: {
          [OperationTraceKeys.shellPinnedRoutes]: "ai-overview,codex,systools",
        },
      });
    });
    const updatedTabs = within(screen.getByRole("tablist", { name: "快捷切号平台切换" })).getAllByRole("tab");
    expect(updatedTabs.map((t) => t.getAttribute("data-testid"))).toEqual(["popover-tab-codex"]);
  });

  it("renders skeleton while loading and recovers cleanly on retry after failure", async () => {
    let resolveSnap!: (snap: AIHubSnapshot) => void;
    const delayed = new Promise<AIHubSnapshot>((resolve) => {
      resolveSnap = resolve;
    });
    const { env } = createPopoverEnv({ snapshotDelay: delayed });

    const { unmount } = render(
      <AppEnvironmentProvider value={env}>
        <TaskbarQuickSwitcherPopover />
      </AppEnvironmentProvider>,
    );
    expect(screen.getByTestId("popover-header-skeleton-tabs")).toBeTruthy();
    act(() => {
      resolveSnap(sampleSnap);
    });
    await waitFor(() => {
      expect(screen.getByTestId("popover-tab-codex")).toBeTruthy();
    });
    unmount();

    const failCtx = createPopoverEnv({ failSnapshot: true });
    render(
      <AppEnvironmentProvider value={failCtx.env}>
        <TaskbarQuickSwitcherPopover />
      </AppEnvironmentProvider>,
    );
    await waitFor(() => {
      expect(screen.getByTestId("popover-load-error")).toBeTruthy();
    });
    failCtx.setShouldFail(false);
    fireEvent.click(screen.getByTestId("popover-retry-load"));
    await waitFor(() => {
      expect(screen.getByTestId("popover-account-c1")).toBeTruthy();
    });
  });
});
