import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { AppEnvironmentProvider, type AppEnvironment } from "@mote/app-desktop-ipc";
import {
  DefaultAIHubSettings,
  type AIHubSnapshot,
  type TraeAccountRecord,
} from "@mote/aihub-core";
import { TraeAccountCard, TraePage, traeFeatureManifest } from "../index";

afterEach(() => {
  cleanup();
});

const traeCN: TraeAccountRecord = {
  id: "tr_cn_1",
  email: "cn@trae.cn",
  nickname: "TraeCNUser",
  variant: "trae_cn",
  planType: "PRO",
  requiresReauth: false,
  priority: 0,
  createdAt: 1,
  lastUsedAt: 1,
  lastRefreshedAt: 1,
  checkin: { checkedInToday: false, active: true },
};

const traeGlobal: TraeAccountRecord = {
  id: "tr_gl_1",
  email: "intl@trae.ai",
  variant: "trae",
  planType: "PRO",
  requiresReauth: false,
  priority: 1,
  createdAt: 1,
  lastUsedAt: 1,
  lastRefreshedAt: 1,
};

describe("Trae sidebar feature & account card", () => {
  it("declares unpinned toolbox manifest and renders TraePage with left sub-tabs and region filter", async () => {
    expect(traeFeatureManifest.id).toBe("trae");
    expect(traeFeatureManifest.defaultPinned).toBe(false);

    const snap: AIHubSnapshot = {
      summary: { totalAccounts: 2, codexCount: 0, antigravityCount: 0, workBuddyCount: 0, healthyAccounts: 2, lowQuotaAccounts: 0, needsReauthAccounts: 0, recycledCount: 0, workBuddyTotalLeft: 0, workBuddyExpiring: 0, workBuddyCheckedIn: 0, detectedClients: 1 },
      settings: DefaultAIHubSettings,
      clients: [],
      groups: [],
      tags: [],
      activeAccountIds: { trae: "tr_cn_1" },
      codexAccounts: [],
      antigravityAccounts: [],
      workBuddyAccounts: [],
      traeAccounts: [traeCN, traeGlobal],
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
        <TraePage />
      </AppEnvironmentProvider>,
    );

    await waitFor(() => {
      expect(screen.getByTestId("trae-card-tr_cn_1")).toBeTruthy();
    });
    expect(screen.getByTestId("aihub-toolbar-left").firstElementChild).toBe(
      screen.getByTestId("aihub-platform-subtabs"),
    );
    expect(screen.getByTestId("region-filter-cn")).toBeTruthy();
  });

  it("shows CN check-in in overflow menu, hides it for Global, and renders usage strip", () => {
    const onCheckin = vi.fn();
    const { rerender } = render(
      <TraeAccountCard
        account={traeCN}
        isActive={true}
        selected={false}
        isRefreshing={false}
        isSwitching={false}
        isCheckingIn={false}
        privacyMode={false}
        sortable={false}
        nowMs={1000}
        usageSummary={{
          accountId: "tr_cn_1",
          email: "cn@trae.cn",
          tier: "PRO",
          windowStatus: "active",
          windowStartMs: 1,
          windowResetMs: 2,
          requestCount: 18,
          successCount: 18,
          errorCount: 0,
          totalTokens: 820_000,
          inputTokens: 100_000,
          cacheReadTokens: 650_000,
          outputTokens: 70_000,
          cacheHitPercent: 79.4,
          costUsd: 2.1,
          officialCostUsd: 2.1,
          officialLimitUsd: 10,
          cacheSavingsUsd: 2,
          predictedWeeklyUsd: 10,
          remainingWeeklyUsd: 7.9,
          predicted5hUsd: 2,
          predictionSource: "official",
          predictionConfidence: "high",
          syncStatus: "ready",
        }}
        onToggleSelect={vi.fn()}
        onCopyIdentity={vi.fn()}
        onOpenDetail={vi.fn()}
        onSwitch={vi.fn()}
        onRefresh={vi.fn()}
        onCheckin={onCheckin}
        onReauth={vi.fn()}
        onEdit={vi.fn()}
        onDelete={vi.fn()}
      />,
    );

    expect(screen.getByTestId("trae-usage-strip-tr_cn_1").textContent).toContain("$2.10");
    fireEvent.click(screen.getByTestId("trae-more-tr_cn_1"));
    fireEvent.click(screen.getByTestId("trae-checkin-tr_cn_1"));
    expect(onCheckin).toHaveBeenCalledTimes(1);

    rerender(
      <TraeAccountCard
        account={traeGlobal}
        isActive={false}
        selected={false}
        isRefreshing={false}
        isSwitching={false}
        isCheckingIn={false}
        privacyMode={false}
        sortable={false}
        nowMs={1000}
        onToggleSelect={vi.fn()}
        onCopyIdentity={vi.fn()}
        onOpenDetail={vi.fn()}
        onSwitch={vi.fn()}
        onRefresh={vi.fn()}
        onCheckin={onCheckin}
        onReauth={vi.fn()}
        onEdit={vi.fn()}
        onDelete={vi.fn()}
      />,
    );
    fireEvent.click(screen.getByTestId("trae-more-tr_gl_1"));
    expect(screen.queryByTestId("trae-checkin-tr_gl_1")).toBeNull();
  });
});
