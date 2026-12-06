import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { AppEnvironmentProvider, type AppEnvironment } from "@mote/app-desktop-ipc";
import {
  DefaultAIHubSettings,
  type AIHubSnapshot,
  type KiroAccountRecord,
} from "@mote/aihub-core";
import { KiroAccountCard, KiroPage, kiroFeatureManifest } from "../index";

afterEach(() => {
  cleanup();
});

const kiroBanned: KiroAccountRecord = {
  id: "kr_banned",
  email: "suspended@kiro.dev",
  loginProvider: "BuilderId",
  authMethod: "IdC",
  idcRegion: "us-east-1",
  isBanned: true,
  statusReason: "TemporarilySuspended",
  requiresReauth: false,
  priority: 0,
  createdAt: 1,
  lastUsedAt: 1,
  lastRefreshedAt: 1,
};

describe("Kiro sidebar feature & account card", () => {
  it("declares unpinned toolbox manifest and renders KiroPage with left sub-tabs", async () => {
    expect(kiroFeatureManifest.id).toBe("kiro");
    expect(kiroFeatureManifest.defaultPinned).toBe(false);

    const snap: AIHubSnapshot = {
      summary: { totalAccounts: 1, codexCount: 0, antigravityCount: 0, workBuddyCount: 0, healthyAccounts: 0, lowQuotaAccounts: 0, needsReauthAccounts: 0, recycledCount: 0, workBuddyTotalLeft: 0, workBuddyExpiring: 0, workBuddyCheckedIn: 0, detectedClients: 1 },
      settings: DefaultAIHubSettings,
      clients: [],
      groups: [],
      tags: [],
      activeAccountIds: {},
      codexAccounts: [],
      antigravityAccounts: [],
      workBuddyAccounts: [],
      kiroAccounts: [kiroBanned],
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
        <KiroPage />
      </AppEnvironmentProvider>,
    );

    await waitFor(() => {
      expect(screen.getByTestId("kiro-banned-kr_banned")).toBeTruthy();
    });
    expect(screen.getByTestId("aihub-toolbar-left").firstElementChild).toBe(
      screen.getByTestId("aihub-platform-subtabs"),
    );
  });

  it("renders banned banner and honest Credits ledger usage strip", () => {
    render(
      <KiroAccountCard
        account={kiroBanned}
        isActive={false}
        selected={false}
        isRefreshing={false}
        isSwitching={false}
        privacyMode={false}
        sortable={false}
        nowMs={1000}
        usageSummary={{
          accountId: "kr_banned",
          email: "suspended@kiro.dev",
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
          cacheHitPercent: null,
          costUsd: 0,
          cacheSavingsUsd: 0,
          predictedWeeklyUsd: 0,
          remainingWeeklyUsd: 0,
          predicted5hUsd: 0,
          predictionSource: "prior",
          predictionConfidence: "low",
          metricMode: "credits_ledger",
          creditsUsed: 30.5,
          creditsTotal: 500,
          dailyBurnCredits: 6.2,
          estDaysLeft: 75,
        }}
        onToggleSelect={vi.fn()}
        onCopyIdentity={vi.fn()}
        onOpenDetail={vi.fn()}
        onSwitch={vi.fn()}
        onRefresh={vi.fn()}
        onReauth={vi.fn()}
        onEdit={vi.fn()}
        onDelete={vi.fn()}
      />,
    );

    expect(screen.getByTestId("kiro-banned-kr_banned").textContent).toContain("TemporarilySuspended");
    const strip = screen.getByTestId("kiro-usage-strip-kr_banned");
    expect(strip.textContent).toContain("30.5 Cr");
    expect(strip.textContent).toContain("/ 500");
    expect(strip.textContent).toContain("日均 6.2");
    expect(strip.textContent).not.toContain("%");
  });
});
