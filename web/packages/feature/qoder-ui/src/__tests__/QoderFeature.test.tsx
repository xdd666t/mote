import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { AppEnvironmentProvider, type AppEnvironment } from "@mote/app-desktop-ipc";
import {
  DefaultAIHubSettings,
  type AIHubSnapshot,
  type QoderAccountRecord,
} from "@mote/aihub-core";
import { QoderAccountCard, QoderPage, qoderFeatureManifest } from "../index";

afterEach(() => {
  cleanup();
});

const qoderCN: QoderAccountRecord = {
  id: "qd_cn_1",
  email: "cn@qoder.cn",
  channel: "qoder_cn",
  planType: "PRO",
  requiresReauth: false,
  priority: 0,
  createdAt: 1,
  lastUsedAt: 1,
  lastRefreshedAt: 1,
  checkin: { checkedInToday: false, active: true },
};

describe("Qoder sidebar feature & account card", () => {
  it("declares unpinned toolbox manifest and renders QoderPage with left sub-tabs and region filter", async () => {
    expect(qoderFeatureManifest.id).toBe("qoder");
    expect(qoderFeatureManifest.defaultPinned).toBe(false);

    const snap: AIHubSnapshot = {
      summary: { totalAccounts: 1, codexCount: 0, antigravityCount: 0, workBuddyCount: 0, healthyAccounts: 1, lowQuotaAccounts: 0, needsReauthAccounts: 0, recycledCount: 0, workBuddyTotalLeft: 0, workBuddyExpiring: 0, workBuddyCheckedIn: 0, detectedClients: 1 },
      settings: DefaultAIHubSettings,
      clients: [],
      groups: [],
      tags: [],
      activeAccountIds: { qoder: "qd_cn_1" },
      codexAccounts: [],
      antigravityAccounts: [],
      workBuddyAccounts: [],
      qoderAccounts: [qoderCN],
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
        <QoderPage />
      </AppEnvironmentProvider>,
    );

    await waitFor(() => {
      expect(screen.getByTestId("qoder-card-qd_cn_1")).toBeTruthy();
    });
    expect(screen.getByTestId("aihub-toolbar-left").firstElementChild).toBe(
      screen.getByTestId("aihub-platform-subtabs"),
    );
    expect(screen.getByTestId("region-filter-cn")).toBeTruthy();
  });

  it("renders QoderAccountCard CN check-in in overflow menu and usage strip", () => {
    const onCheckin = vi.fn();
    render(
      <QoderAccountCard
        account={qoderCN}
        isActive={false}
        selected={false}
        isRefreshing={false}
        isSwitching={false}
        isCheckingIn={false}
        privacyMode={false}
        sortable={false}
        nowMs={1000}
        usageSummary={{
          accountId: "qd_cn_1",
          email: "cn@qoder.cn",
          tier: "PRO",
          windowStatus: "active",
          windowStartMs: 1,
          windowResetMs: 2,
          requestCount: 25,
          successCount: 25,
          errorCount: 0,
          totalTokens: 1_500_000,
          inputTokens: 100_000,
          cacheReadTokens: 1_300_000,
          outputTokens: 100_000,
          cacheHitPercent: 91.2,
          costUsd: 3.5,
          cacheSavingsUsd: 5,
          predictedWeeklyUsd: 60,
          remainingWeeklyUsd: 56.5,
          predicted5hUsd: 15,
          predictionSource: "prior",
          predictionConfidence: "low",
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

    expect(screen.getByTestId("qoder-usage-strip-qd_cn_1").textContent).toContain("91.2%");
    fireEvent.click(screen.getByTestId("qoder-more-qd_cn_1"));
    fireEvent.click(screen.getByTestId("qoder-checkin-qd_cn_1"));
    expect(onCheckin).toHaveBeenCalledTimes(1);
  });
});
