import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { AppEnvironmentProvider, type AppEnvironment } from "@mote/app-desktop-ipc";
import {
  DefaultAIHubSettings,
  type AIHubSnapshot,
  type CursorAccountRecord,
} from "@mote/aihub-core";
import { AccountDetailDialog } from "@mote/aihub-workbench";
import { CursorAccountCard, CursorPage, cursorFeatureManifest } from "../index";

afterEach(() => {
  cleanup();
});

const cursorAcc: CursorAccountRecord = {
  id: "cur_1",
  email: "pro@cursor.sh",
  membershipType: "pro_plus",
  isBanned: false,
  requiresReauth: false,
  priority: 0,
  createdAt: 1,
  lastUsedAt: 1,
  lastRefreshedAt: 1,
  quota: {
    planLabel: "PRO+",
    planBadge: "PRO_PLUS",
    allowancePeriod: "monthly",
    unifiedBilling: true,
    usedPercent: 30,
    remainingPercent: 70,
    hasUsage: true,
    autoPercentUsed: 25,
    apiPercentUsed: 12,
    planUsedCents: 600,
    planLimitCents: 2000,
    onDemandUsedCents: 150,
    onDemandLimitCents: 5000,
    credits: { balanceCents: 1550 },
    sandUsage: { percentUsed: 10, stale: false },
    updatedAt: 1,
  },
};

describe("Cursor sidebar feature, account card & auto-registered detail dialog", () => {
  it("declares unpinned toolbox manifest and renders CursorPage with left sub-tabs", async () => {
    expect(cursorFeatureManifest.id).toBe("cursor");
    expect(cursorFeatureManifest.defaultPinned).toBe(false);

    const snap: AIHubSnapshot = {
      summary: { totalAccounts: 1, codexCount: 0, antigravityCount: 0, workBuddyCount: 0, healthyAccounts: 1, lowQuotaAccounts: 0, needsReauthAccounts: 0, recycledCount: 0, workBuddyTotalLeft: 0, workBuddyExpiring: 0, workBuddyCheckedIn: 0, detectedClients: 1 },
      settings: DefaultAIHubSettings,
      clients: [],
      groups: [],
      tags: [],
      activeAccountIds: { cursor: "cur_1" },
      codexAccounts: [],
      antigravityAccounts: [],
      workBuddyAccounts: [],
      cursorAccounts: [cursorAcc],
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
        <CursorPage />
      </AppEnvironmentProvider>,
    );

    await waitFor(() => {
      expect(screen.getByTestId("cursor-wallet-cur_1")).toBeTruthy();
    });
    expect(screen.getByTestId("aihub-toolbar-left").firstElementChild).toBe(
      screen.getByTestId("aihub-platform-subtabs"),
    );
  });

  it("renders CursorAccountCard wallet balance, cloud sync usage strip, and CursorDetailBody inside AccountDetailDialog", () => {
    render(
      <>
        <CursorAccountCard
          account={cursorAcc}
          isActive={true}
          selected={false}
          isRefreshing={false}
          isSwitching={false}
          privacyMode={false}
          sortable={false}
          nowMs={1000}
          usageSummary={{
            accountId: "cur_1",
            email: "pro@cursor.sh",
            tier: "PRO+",
            windowStatus: "active",
            windowStartMs: 1,
            windowResetMs: 2,
            periodLabel: "月额",
            requestCount: 0,
            successCount: 0,
            errorCount: 0,
            totalTokens: 0,
            inputTokens: 0,
            cacheReadTokens: 0,
            outputTokens: 0,
            costUsd: 4.5,
            officialCostUsd: 4.5,
            officialLimitUsd: 20,
            cacheSavingsUsd: 0,
            predictedWeeklyUsd: 20,
            remainingWeeklyUsd: 15.5,
            predicted5hUsd: 0,
            predictionSource: "official",
            predictionConfidence: "high",
            syncStatus: "cloud_unfetched",
          }}
          onToggleSelect={vi.fn()}
          onCopyIdentity={vi.fn()}
          onOpenDetail={vi.fn()}
          onSwitch={vi.fn()}
          onRefresh={vi.fn()}
          onReauth={vi.fn()}
          onEdit={vi.fn()}
          onDelete={vi.fn()}
        />
        <AccountDetailDialog
          detail={{ platform: "cursor", record: cursorAcc }}
          privacyMode={false}
          nowMs={1000}
          onClose={vi.fn()}
          onCopyText={vi.fn()}
          onOpenExternal={vi.fn()}
          onOpenEdit={vi.fn()}
        />
      </>,
    );

    expect(screen.getByTestId("cursor-wallet-cur_1").textContent).toContain("$15.50");
    const strip = screen.getByTestId("cursor-usage-strip-cur_1");
    expect(strip.textContent).toContain("$4.50");
    expect(strip.textContent).toContain("同步明细");

    expect(screen.getByText("Cursor 订阅与计费钱包详情")).toBeTruthy();
  });
});
