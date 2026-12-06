import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { AppEnvironmentProvider, type AppEnvironment } from "@mote/app-desktop-ipc";
import {
  DefaultAIHubSettings,
  type AIHubSnapshot,
  type CodexAccountRecord,
  type LiveQuotaWindowMeta,
  type PlatformAccountUsageSummary,
} from "@mote/aihub-core";
import { CodexAccountCard, CodexPage, codexFeatureManifest } from "../index";

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

const baseTimestamps = {
  requiresReauth: false,
  priority: 0,
  createdAt: 1,
  lastUsedAt: 1,
  lastRefreshedAt: 1,
};

const codexOAuth: CodexAccountRecord = {
  id: "cx-1",
  email: "dev@openai.com",
  authMode: "oauth",
  planType: "pro",
  tags: ["主力"],
  ...baseTimestamps,
};

function makeSummary(
  partial: Partial<PlatformAccountUsageSummary> & Pick<PlatformAccountUsageSummary, "accountId">,
): PlatformAccountUsageSummary {
  return {
    email: "dev@openai.com",
    tier: "PRO",
    windowStatus: "active",
    windowStartMs: 1796510000000,
    windowResetMs: 1797114800000,
    requestCount: 42,
    successCount: 41,
    errorCount: 1,
    totalTokens: 1_150_000,
    inputTokens: 100_000,
    cacheReadTokens: 1_000_000,
    outputTokens: 50_000,
    cacheHitPercent: 82.6,
    costUsd: 0.81,
    cacheSavingsUsd: 5.0,
    predictedWeeklyUsd: 120,
    remainingWeeklyUsd: 119.19,
    predicted5hUsd: 30,
    predictionSource: "calibrated",
    predictionConfidence: "medium",
    ...partial,
  };
}

describe("Codex sidebar feature & account card", () => {
  it("declares pinned manifest and renders CodexPage with left-aligned sub-tabs", async () => {
    expect(codexFeatureManifest.id).toBe("codex");
    expect(codexFeatureManifest.defaultPinned).toBe(true);

    const snap: AIHubSnapshot = {
      summary: { totalAccounts: 1, codexCount: 1, antigravityCount: 0, workBuddyCount: 0, healthyAccounts: 1, lowQuotaAccounts: 0, needsReauthAccounts: 0, recycledCount: 0, workBuddyTotalLeft: 0, workBuddyExpiring: 0, workBuddyCheckedIn: 0, detectedClients: 1 },
      settings: DefaultAIHubSettings,
      clients: [],
      groups: [],
      tags: [],
      activeAccountIds: { codex: "cx-1" },
      codexAccounts: [codexOAuth],
      antigravityAccounts: [],
      workBuddyAccounts: [],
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
        <CodexPage />
      </AppEnvironmentProvider>,
    );

    await waitFor(() => {
      expect(screen.getByTestId("codex-card-cx-1")).toBeTruthy();
    });
    expect(screen.getByTestId("aihub-toolbar-left").firstElementChild).toBe(
      screen.getByTestId("aihub-platform-subtabs"),
    );
  });

  it("renders group/tag pills, active re-switch, live quota tooltip, revoked disable, and OAuth/API-Key usage strips", () => {
    const onSwitch = vi.fn();
    const onOpenLaunch = vi.fn();
    const onOpenUsage = vi.fn();
    const nowMs = Date.UTC(2026, 11, 6, 7, 0, 0);
    const liveMeta: LiveQuotaWindowMeta = {
      projected: true,
      anchorPercentage: 85,
      anchorFraction: 0.85,
      anchorAtMs: nowMs - 60_000,
      estimatedDropPct: 10,
      deltaCostUsd: 3,
      deltaRequests: 4,
      budgetUsd: 30,
      budgetSource: "calibrated",
      budgetConfidence: "high",
    };

    const codexWithLive: CodexAccountRecord = {
      ...codexOAuth,
      quota: {
        hourlyPresent: true,
        hourlyPercentage: 75,
        hourlyResetAt: nowMs + 3 * 3600_000,
        hourlyLive: liveMeta,
        weeklyPresent: true,
        weeklyPercentage: 90,
        weeklyResetAt: nowMs + 5 * 24 * 3600_000,
        updatedAt: nowMs - 60_000,
      },
    };
    const codexKey: CodexAccountRecord = {
      id: "cx-key",
      email: "",
      displayName: "OpenAI-Key",
      authMode: "apikey",
      apiKeyMasked: "sk-••••99",
      ...baseTimestamps,
    };
    const revokedCodex: CodexAccountRecord = {
      id: "cx-revoked",
      email: "revoked@openai.com",
      authMode: "oauth",
      planType: "plus",
      requiresReauth: true,
      tokenRevoked: true,
      priority: 0,
      createdAt: 1,
      lastUsedAt: 1,
      lastRefreshedAt: 1,
    };

    const { container } = render(
      <>
        <CodexAccountCard
          account={codexWithLive}
          groupName="工作"
          isActive={true}
          selected={false}
          isRefreshing={false}
          isSwitching={false}
          privacyMode={false}
          sortable={false}
          nowMs={nowMs}
          usageSummary={makeSummary({ accountId: "cx-1", metricMode: "usd_budget", periodLabel: "周额" })}
          onOpenUsage={onOpenUsage}
          onToggleSelect={vi.fn()}
          onCopyIdentity={vi.fn()}
          onOpenDetail={vi.fn()}
          onSwitch={onSwitch}
          onOpenLaunchOptions={onOpenLaunch}
          onRefresh={vi.fn()}
          onReauth={vi.fn()}
          onEdit={vi.fn()}
          onDelete={vi.fn()}
        />
        <CodexAccountCard
          account={codexKey}
          isActive={false}
          selected={false}
          isRefreshing={false}
          isSwitching={false}
          privacyMode={false}
          sortable={false}
          nowMs={nowMs}
          usageSummary={makeSummary({
            accountId: "cx-key",
            metricMode: "usd_spent_only",
            periodLabel: "近7天",
            costUsd: 1.45,
            predictedWeeklyUsd: 0,
            remainingWeeklyUsd: 0,
          })}
          onToggleSelect={vi.fn()}
          onCopyIdentity={vi.fn()}
          onOpenDetail={vi.fn()}
          onSwitch={vi.fn()}
          onRefresh={vi.fn()}
          onReauth={vi.fn()}
          onEdit={vi.fn()}
          onDelete={vi.fn()}
        />
        <CodexAccountCard
          account={revokedCodex}
          isActive={false}
          selected={false}
          isRefreshing={false}
          isSwitching={false}
          privacyMode={false}
          sortable={false}
          nowMs={nowMs}
          onToggleSelect={vi.fn()}
          onCopyIdentity={vi.fn()}
          onOpenDetail={vi.fn()}
          onSwitch={vi.fn()}
          onRefresh={vi.fn()}
          onReauth={vi.fn()}
          onEdit={vi.fn()}
          onDelete={vi.fn()}
        />
      </>,
    );

    const cxCard = screen.getByTestId("codex-card-cx-1");
    expect(within(cxCard).getByText("工作")).toBeTruthy();
    expect(within(cxCard).getByText("#主力")).toBeTruthy();
    expect(within(cxCard).getByText("75%")).toBeTruthy();
    expect(container.querySelector('[title*="远端基准 85%"]')).not.toBeNull();

    fireEvent.click(within(cxCard).getByRole("button", { name: "切号" }));
    expect(onSwitch).toHaveBeenCalledTimes(1);
    fireEvent.click(within(cxCard).getByRole("button", { name: "切号与启动选项" }));
    expect(onOpenLaunch).toHaveBeenCalledTimes(1);

    const oauthStrip = screen.getByTestId("codex-usage-strip-cx-1");
    expect(oauthStrip.textContent).toContain("$0.81");
    expect(oauthStrip.textContent).toContain("≈$120");
    vi.useFakeTimers();
    fireEvent.mouseEnter(oauthStrip);
    act(() => {
      vi.advanceTimersByTime(360);
    });
    expect(screen.getByTestId("codex-usage-strip-cx-1-tooltip").textContent).toContain("预测周额");
    fireEvent.pointerDown(oauthStrip);
    vi.useRealTimers();
    fireEvent.click(oauthStrip);
    expect(onOpenUsage).toHaveBeenCalledTimes(1);

    const keyStrip = screen.getByTestId("codex-usage-strip-cx-key");
    expect(keyStrip.textContent).toContain("$1.45");
    expect(keyStrip.textContent).toContain("近7天");

    const revokedCard = screen.getByTestId("codex-card-cx-revoked");
    expect(revokedCard.textContent).toContain("已撤销");
    expect((within(revokedCard).getByRole("button", { name: /切号/ }) as HTMLButtonElement).disabled).toBe(true);
  });
});
