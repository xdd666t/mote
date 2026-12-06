import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { AppEnvironmentProvider, type AppEnvironment } from "@mote/app-desktop-ipc";
import {
  DefaultAIHubSettings,
  type AIHubSnapshot,
  type WorkBuddyAccountRecord,
} from "@mote/aihub-core";
import { WorkBuddyAccountCard, WorkBuddyPage, workbuddyFeatureManifest } from "../index";

afterEach(() => {
  cleanup();
});

const wbAccount: WorkBuddyAccountRecord = {
  id: "wb-1",
  email: "wb@qq.com",
  nickname: "大橘",
  tags: ["自动签到"],
  checkin: { checkedInToday: true, active: true, streakDays: 67 },
  requiresReauth: false,
  priority: 0,
  createdAt: 1,
  lastUsedAt: 1,
  lastRefreshedAt: 1,
};

describe("WorkBuddy sidebar feature & account card", () => {
  it("declares pinned manifest and renders WorkBuddyPage with left sub-tabs and checkin button", async () => {
    expect(workbuddyFeatureManifest.id).toBe("workbuddy");
    expect(workbuddyFeatureManifest.defaultPinned).toBe(true);

    const snap: AIHubSnapshot = {
      summary: { totalAccounts: 1, codexCount: 0, antigravityCount: 0, workBuddyCount: 1, healthyAccounts: 1, lowQuotaAccounts: 0, needsReauthAccounts: 0, recycledCount: 0, workBuddyTotalLeft: 900, workBuddyExpiring: 0, workBuddyCheckedIn: 1, detectedClients: 1 },
      settings: DefaultAIHubSettings,
      clients: [],
      groups: [],
      tags: [],
      activeAccountIds: { workbuddy: "wb-1" },
      codexAccounts: [],
      antigravityAccounts: [],
      workBuddyAccounts: [wbAccount],
    };
    const env = {
      backend: {
        call: vi.fn(async (m: string) => (m === "aihub.snapshot" ? snap : {})),
        subscribe: vi.fn(() => () => {}),
      },
      traceManager: { get: vi.fn(() => ""), set: vi.fn(), setBatch: vi.fn() },
    } as unknown as AppEnvironment;

    render(
      <AppEnvironmentProvider value={env}>
        <WorkBuddyPage />
      </AppEnvironmentProvider>,
    );

    await waitFor(() => {
      expect(screen.getByTestId("wb-card-wb-1")).toBeTruthy();
    });
    expect(screen.getByTestId("aihub-toolbar-left").firstElementChild).toBe(
      screen.getByTestId("aihub-platform-subtabs"),
    );
  });

  it("omits streak days, keeps checkin in overflow menu, aligns tags, and renders no_local_logs strip", () => {
    const onCheckin = vi.fn();
    const onExport = vi.fn();
    const onSwitch = vi.fn();

    render(
      <WorkBuddyAccountCard
        account={wbAccount}
        groupName="日常"
        isActive={true}
        selected={false}
        isRefreshing={false}
        isSwitching={false}
        isCheckingIn={false}
        privacyMode={false}
        restartOnSwitch={false}
        sortable={false}
        nowMs={1000}
        usageSummary={{
          accountId: "wb-1",
          email: "wb@qq.com",
          tier: "PRO",
          windowStatus: "active",
          windowStartMs: 1,
          windowResetMs: 2,
          requestCount: 0,
          successCount: 0,
          errorCount: 0,
          totalTokens: 0,
          inputTokens: 0,
          cacheReadTokens: 0,
          outputTokens: 0,
          costUsd: 0,
          cacheSavingsUsd: 0,
          predictedWeeklyUsd: 0,
          remainingWeeklyUsd: 0,
          predicted5hUsd: 0,
          predictionSource: "prior",
          predictionConfidence: "low",
          syncStatus: "no_local_logs",
          creditsUsed: 200,
          creditsTotal: 1000,
        }}
        onToggleSelect={vi.fn()}
        onCopyIdentity={vi.fn()}
        onOpenDetail={vi.fn()}
        onSwitch={onSwitch}
        onRefresh={vi.fn()}
        onCheckin={onCheckin}
        onReauth={vi.fn()}
        onExport={onExport}
        onEdit={vi.fn()}
        onDelete={vi.fn()}
      />,
    );

    const card = screen.getByTestId("wb-card-wb-1");
    expect(card.textContent).not.toContain("67天");
    const tags = within(card).getByTestId("account-card-tags");
    expect(within(tags).getByText("日常")).toBeTruthy();
    expect(within(tags).getByText("#自动签到")).toBeTruthy();

    const activeBtn = within(card).getByRole("button", { name: "切号" }) as HTMLButtonElement;
    expect(activeBtn.title).toBe("当前已是此账号，点击可重新写入凭据");
    fireEvent.click(activeBtn);
    expect(onSwitch).toHaveBeenCalledTimes(1);

    fireEvent.click(within(card).getByTestId("wb-export-wb-1"));
    expect(onExport).toHaveBeenCalledTimes(1);

    fireEvent.click(within(card).getByTestId("wb-more-wb-1"));
    fireEvent.click(screen.getByTestId("wb-checkin-wb-1"));
    expect(onCheckin).toHaveBeenCalledTimes(1);

    const strip = screen.getByTestId("workbuddy-usage-strip-wb-1");
    expect(strip.textContent).toContain("200 / 1.0K 积分");
    expect(strip.textContent).toContain("查看诊断");
  });
});
