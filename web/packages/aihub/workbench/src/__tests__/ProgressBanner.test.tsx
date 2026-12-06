import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ProgressBanner } from "@mote/aihub-core";
import { buildPlatformVisibleKeys } from "../workbenchHelpers";
import { createDefaultTabFilterState } from "@mote/aihub-core";
import type { AIHubProgressEvent, AIHubSnapshot } from "@mote/aihub-core";

afterEach(() => {
  cleanup();
});

describe("ProgressBanner dual-track manual refresh UI", () => {
  it("renders visible-running and hidden-pending dual progress tracks with privacy masking", () => {
    const onDismiss = vi.fn();
    const progress: AIHubProgressEvent = {
      taskId: "ref_1",
      kind: "refresh_all",
      status: "running",
      completed: 1,
      total: 5,
      succeeded: 1,
      failed: 0,
      currentKey: "codex:c2",
      currentLabel: "alice@example.com",
      activeTrack: "visible",
      tracks: [
        {
          key: "visible",
          label: "当前筛选可见",
          status: "running",
          completed: 1,
          total: 2,
          succeeded: 1,
          failed: 0,
          currentLabel: "alice@example.com",
        },
        {
          key: "hidden",
          label: "已筛选隐藏",
          status: "pending",
          completed: 0,
          total: 3,
          succeeded: 0,
          failed: 0,
        },
      ],
    };

    render(<ProgressBanner progress={progress} privacyMode={true} onDismiss={onDismiss} />);

    const banner = screen.getByTestId("aihub-progress-banner");
    expect(banner.textContent).toContain("批量配额刷新");
    expect(banner.textContent).toContain("1/5");

    const visibleTrack = screen.getByTestId("aihub-progress-track-visible");
    const hiddenTrack = screen.getByTestId("aihub-progress-track-hidden");

    expect(visibleTrack.getAttribute("data-status")).toBe("running");
    expect(visibleTrack.textContent).toContain("当前筛选可见");
    expect(visibleTrack.textContent).toContain("按序刷新");
    expect(visibleTrack.textContent).toContain("1/2");
    expect(visibleTrack.textContent).toContain("50%");
    expect(visibleTrack.textContent).not.toContain("alice@example.com");

    expect(hiddenTrack.getAttribute("data-status")).toBe("pending");
    expect(hiddenTrack.textContent).toContain("已筛选隐藏");
    expect(hiddenTrack.textContent).toContain("排队等待");
    expect(hiddenTrack.textContent).toContain("0/3");

    fireEvent.click(screen.getByLabelText("关闭进度提示"));
    expect(onDismiss).toHaveBeenCalledTimes(1);
  });

  it("renders visible completed and hidden running, plus skipped state when no hidden items", () => {
    const progress: AIHubProgressEvent = {
      taskId: "ref_2",
      kind: "refresh_all",
      status: "running",
      completed: 3,
      total: 5,
      succeeded: 3,
      failed: 0,
      activeTrack: "hidden",
      tracks: [
        {
          key: "visible",
          label: "当前筛选可见",
          status: "completed",
          completed: 2,
          total: 2,
          succeeded: 2,
          failed: 0,
        },
        {
          key: "hidden",
          label: "已筛选隐藏",
          status: "running",
          completed: 1,
          total: 3,
          succeeded: 1,
          failed: 0,
          currentLabel: "bob@company.com",
        },
      ],
    };

    const { rerender } = render(<ProgressBanner progress={progress} onDismiss={() => {}} />);

    expect(screen.getByTestId("aihub-progress-track-visible").textContent).toContain("已完成");
    expect(screen.getByTestId("aihub-progress-track-hidden").textContent).toContain("bob@company.com");
    expect(screen.getByTestId("aihub-progress-track-hidden").textContent).toContain("1/3");

    rerender(
      <ProgressBanner
        progress={{
          ...progress,
          status: "completed",
          completed: 2,
          total: 2,
          succeeded: 2,
          activeTrack: "",
          tracks: [
            {
              key: "visible",
              label: "当前筛选可见",
              status: "completed",
              completed: 2,
              total: 2,
              succeeded: 2,
              failed: 0,
            },
            {
              key: "hidden",
              label: "已筛选隐藏",
              status: "skipped",
              completed: 0,
              total: 0,
              succeeded: 0,
              failed: 0,
            },
          ],
        }}
        onDismiss={() => {}}
      />,
    );
    expect(screen.getByTestId("aihub-progress-track-hidden").textContent).toContain("无隐藏项");
  });

  it("falls back cleanly to single-track display for non-phased progress events", () => {
    render(
      <ProgressBanner
        progress={{
          taskId: "imp_1",
          kind: "import_refresh",
          status: "running",
          completed: 2,
          total: 4,
          succeeded: 2,
          failed: 0,
          currentLabel: "user@test.io",
        }}
        onDismiss={() => {}}
      />,
    );

    expect(screen.queryByTestId("aihub-progress-track-visible")).toBeNull();
    expect(screen.getByRole("progressbar")).toBeTruthy();
    expect(screen.getByTestId("aihub-progress-banner").textContent).toContain("导入后后台配额同步");
  });
});

describe("buildPlatformVisibleKeys", () => {
  it("returns filtered and sorted visible account keys for a platform", () => {
    const snap = {
      codexAccounts: [
        { id: "c1", email: "alpha@demo.com", displayName: "Alpha", planType: "pro", priority: 2, tags: [], createdAt: 1 },
        { id: "c2", email: "beta@demo.com", displayName: "Beta", planType: "free", priority: 0, tags: [], createdAt: 2 },
        { id: "c3", email: "alpha2@demo.com", displayName: "Alpha Two", planType: "pro", priority: 1, tags: [], createdAt: 3 },
      ],
      antigravityAccounts: [],
      workBuddyAccounts: [],
      traeAccounts: [],
      qoderAccounts: [],
      kiroAccounts: [],
      cursorAccounts: [],
    } as unknown as AIHubSnapshot;

    const filter = {
      ...createDefaultTabFilterState(),
      searchQuery: "alpha",
      sortBy: "manual" as const,
    };

    expect(buildPlatformVisibleKeys(snap, "codex", filter, "all", "c1", true, Date.now())).toEqual([
      "codex:c1",
      "codex:c3",
    ]);
  });
});
