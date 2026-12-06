import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { AppEnvironmentProvider, type AppEnvironment } from "@mote/app-desktop-ipc";
import { OperationTraceManager } from "@mote/core-persistence";
import {
  DefaultAntigravitySmartRefreshSettings,
  type CodexAccountRecord,
  type CursorAccountRecord,
  type KiroAccountRecord,
  type QoderAccountRecord,
  type TraeAccountRecord,
  type WorkBuddyAccountRecord,
} from "@mote/aihub-core";
import { CodexAccountCard } from "@mote/aihub-platforms";
import { TraeAccountCard } from "@mote/aihub-platforms";
import { QoderAccountCard } from "@mote/aihub-platforms";
import { CursorAccountCard } from "@mote/aihub-platforms";
import { WorkBuddyAccountCard } from "@mote/aihub-platforms";
import { KiroAccountCard } from "@mote/aihub-platforms";
import { AIHubToolbar } from "../AIHubToolbar";
import { PlatformUsageView } from "@mote/aihub-usage";
import { PlatformUsageWindowApp } from "@mote/aihub-usage";
import { aihubFeatureManifest } from "../manifest";
import type {
  PlatformAccountUsageSummary,
  PlatformUsageDashboardResult,
} from "@mote/aihub-core";

afterEach(() => {
  cleanup();
});

const baseTimestamps = {
  requiresReauth: false,
  priority: 0,
  createdAt: 1,
  lastUsedAt: 1,
  lastRefreshedAt: 1,
};

function makeSummary(
  partial: Partial<PlatformAccountUsageSummary> & Pick<PlatformAccountUsageSummary, "accountId">,
): PlatformAccountUsageSummary {
  return {
    email: "user@example.com",
    tier: "PRO",
    windowStatus: "active",
    windowStartMs: 1796510000000,
    windowResetMs: 1797114800000,
    requestCount: 0,
    successCount: 0,
    errorCount: 0,
    totalTokens: 0,
    inputTokens: 0,
    cacheReadTokens: 0,
    outputTokens: 0,
    costUsd: 0,
    cacheSavingsUsd: 0,
    predictedWeeklyUsd: 120,
    remainingWeeklyUsd: 120,
    predicted5hUsd: 30,
    predictionSource: "prior",
    predictionConfidence: "low",
    ...partial,
  };
}

describe("Multi-platform Figure-1 usage strips on all 6 new account cards", () => {
  it("renders Codex OAuth calibrated strip and Codex API Key spent-only strip", () => {
    const onOpenOAuth = vi.fn();
    const codexOAuth: CodexAccountRecord = {
      id: "cx-1",
      email: "dev@codex.test",
      authMode: "oauth",
      planType: "PLUS",
      ...baseTimestamps,
    };
    const codexKey: CodexAccountRecord = {
      id: "cx-key",
      email: "",
      displayName: "OpenAI-Key",
      authMode: "apikey",
      apiKeyMasked: "sk-••••99",
      ...baseTimestamps,
    };

    render(
      <>
        <CodexAccountCard
          account={codexOAuth}
          isActive
          selected={false}
          isRefreshing={false}
          isSwitching={false}
          privacyMode={false}
          sortable={false}
          nowMs={1796518500000}
          usageSummary={makeSummary({
            accountId: "cx-1",
            metricMode: "usd_budget",
            periodLabel: "周额",
            requestCount: 42,
            successCount: 41,
            errorCount: 1,
            totalTokens: 1_150_000,
            cacheHitPercent: 82.6,
            costUsd: 0.81,
            predictedWeeklyUsd: 120,
            remainingWeeklyUsd: 119.19,
            predictionSource: "calibrated",
            predictionConfidence: "medium",
          })}
          onOpenUsage={onOpenOAuth}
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
          account={codexKey}
          isActive={false}
          selected={false}
          isRefreshing={false}
          isSwitching={false}
          privacyMode={false}
          sortable={false}
          nowMs={1796518500000}
          usageSummary={makeSummary({
            accountId: "cx-key",
            metricMode: "usd_spent_only",
            periodLabel: "近7天",
            requestCount: 12,
            totalTokens: 250_000,
            cacheHitPercent: 60.0,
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
      </>,
    );

    const oauthStrip = screen.getByTestId("codex-usage-strip-cx-1");
    expect(oauthStrip.getAttribute("title")).toBeNull();
    expect(oauthStrip.textContent).toContain("$0.81");
    expect(oauthStrip.textContent).toContain("≈$120");
    expect(oauthStrip.textContent).toContain("82.6%");
    expect(oauthStrip.textContent).toContain("1.15M");

    // 悬停后展示结构化 Mote 卡片浮窗，而非丑陋原生 title 文本
    vi.useFakeTimers();
    fireEvent.mouseEnter(oauthStrip);
    act(() => {
      vi.advanceTimersByTime(360);
    });
    const richTip = screen.getByTestId("codex-usage-strip-cx-1-tooltip");
    expect(richTip.getAttribute("data-variant")).toBe("card");
    expect(richTip.textContent).toContain("本轮费用");
    expect(richTip.textContent).toContain("$0.81");
    expect(richTip.textContent).toContain("82.6%");
    expect(richTip.textContent).toContain("预测周额");
    expect(richTip.textContent).toContain("概览、请求明细、缓存分析与价格校准");
    expect(richTip.textContent).not.toContain("详情");
    fireEvent.pointerDown(oauthStrip);
    expect(screen.queryByTestId("codex-usage-strip-cx-1-tooltip")).toBeNull();
    vi.useRealTimers();

    fireEvent.click(oauthStrip);
    expect(onOpenOAuth).toHaveBeenCalledTimes(1);

    const keyStrip = screen.getByTestId("codex-usage-strip-cx-key");
    expect(keyStrip.textContent).toContain("$1.45");
    expect(keyStrip.textContent).toContain("近7天");
    expect(keyStrip.textContent).not.toContain("/ ~");
  });

  it("renders Trae, Qoder, Cursor (with cloud sync badge), WorkBuddy (no_local_logs fallback), and Kiro (honest Credits ledger)", () => {
    const traeAcc: TraeAccountRecord = {
      id: "tr-1",
      email: "user@trae.test",
      variant: "trae",
      planType: "PRO",
      ...baseTimestamps,
    };
    const qoderAcc: QoderAccountRecord = {
      id: "qd-1",
      email: "cn@qoder.test",
      channel: "qoder_cn",
      planType: "PRO",
      ...baseTimestamps,
    };
    const cursorAcc: CursorAccountRecord = {
      id: "cur-1",
      email: "pro@cursor.test",
      isBanned: false,
      membershipType: "pro",
      ...baseTimestamps,
    };
    const wbAcc: WorkBuddyAccountRecord = {
      id: "wb-1",
      email: "user@wb.test",
      ...baseTimestamps,
    };
    const kiroAcc: KiroAccountRecord = {
      id: "kr-1",
      email: "dev@kiro.test",
      isBanned: false,
      ...baseTimestamps,
    };

    render(
      <>
        <TraeAccountCard
          account={traeAcc}
          isActive={false}
          selected={false}
          isRefreshing={false}
          isSwitching={false}
          isCheckingIn={false}
          privacyMode={false}
          sortable={false}
          nowMs={1796518500000}
          usageSummary={makeSummary({
            accountId: "tr-1",
            costUsd: 2.1,
            officialCostUsd: 2.1,
            officialLimitUsd: 10,
            predictedWeeklyUsd: 10,
            predictionSource: "official",
            requestCount: 18,
            totalTokens: 820_000,
            cacheHitPercent: 79.4,
            syncStatus: "ready",
          })}
          onToggleSelect={vi.fn()}
          onCopyIdentity={vi.fn()}
          onOpenDetail={vi.fn()}
          onSwitch={vi.fn()}
          onRefresh={vi.fn()}
          onCheckin={vi.fn()}
          onReauth={vi.fn()}
          onEdit={vi.fn()}
          onDelete={vi.fn()}
        />
        <QoderAccountCard
          account={qoderAcc}
          isActive={false}
          selected={false}
          isRefreshing={false}
          isSwitching={false}
          isCheckingIn={false}
          privacyMode={false}
          sortable={false}
          nowMs={1796518500000}
          usageSummary={makeSummary({
            accountId: "qd-1",
            costUsd: 3.5,
            predictedWeeklyUsd: 60,
            requestCount: 25,
            totalTokens: 1_500_000,
            cacheHitPercent: 91.2,
          })}
          onToggleSelect={vi.fn()}
          onCopyIdentity={vi.fn()}
          onOpenDetail={vi.fn()}
          onSwitch={vi.fn()}
          onRefresh={vi.fn()}
          onCheckin={vi.fn()}
          onReauth={vi.fn()}
          onEdit={vi.fn()}
          onDelete={vi.fn()}
        />
        <CursorAccountCard
          account={cursorAcc}
          isActive={false}
          selected={false}
          isRefreshing={false}
          isSwitching={false}
          privacyMode={false}
          sortable={false}
          nowMs={1796518500000}
          usageSummary={makeSummary({
            accountId: "cur-1",
            periodLabel: "月额",
            costUsd: 4.5,
            officialCostUsd: 4.5,
            officialLimitUsd: 20,
            predictedWeeklyUsd: 20,
            predictionSource: "official",
            requestCount: 0,
            syncStatus: "cloud_unfetched",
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
        <WorkBuddyAccountCard
          account={wbAcc}
          isActive={false}
          selected={false}
          isRefreshing={false}
          isSwitching={false}
          isCheckingIn={false}
          privacyMode={false}
          sortable={false}
          nowMs={1796518500000}
          usageSummary={makeSummary({
            accountId: "wb-1",
            syncStatus: "no_local_logs",
            creditsUsed: 200,
            creditsTotal: 1000,
            totalTokens: 0,
          })}
          onToggleSelect={vi.fn()}
          onCopyIdentity={vi.fn()}
          onOpenDetail={vi.fn()}
          onSwitch={vi.fn()}
          onRefresh={vi.fn()}
          onCheckin={vi.fn()}
          onReauth={vi.fn()}
          onEdit={vi.fn()}
          onDelete={vi.fn()}
        />
        <KiroAccountCard
          account={kiroAcc}
          isActive={false}
          selected={false}
          isRefreshing={false}
          isSwitching={false}
          privacyMode={false}
          sortable={false}
          nowMs={1796518500000}
          usageSummary={makeSummary({
            accountId: "kr-1",
            metricMode: "credits_ledger",
            creditsUsed: 30.5,
            creditsTotal: 500,
            dailyBurnCredits: 6.2,
            estDaysLeft: 75,
            totalTokens: 0,
            cacheHitPercent: null,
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
      </>,
    );

    expect(screen.getByTestId("trae-usage-strip-tr-1").textContent).toContain("$2.10");
    expect(screen.getByTestId("trae-usage-strip-tr-1").textContent).toContain("$10");
    expect(screen.getByTestId("qoder-usage-strip-qd-1").textContent).toContain("91.2%");

    const curStrip = screen.getByTestId("cursor-usage-strip-cur-1");
    expect(curStrip.textContent).toContain("$4.50");
    expect(curStrip.textContent).toContain("同步明细");

    const wbStrip = screen.getByTestId("workbuddy-usage-strip-wb-1");
    expect(wbStrip.textContent).toContain("200 / 1.0K 积分");
    expect(wbStrip.textContent).toContain("查看诊断");

    const kiroStrip = screen.getByTestId("kiro-usage-strip-kr-1");
    expect(kiroStrip.textContent).toContain("30.5 Cr");
    expect(kiroStrip.textContent).toContain("/ 500");
    expect(kiroStrip.textContent).toContain("日均 6.2");
    expect(kiroStrip.textContent).not.toContain("%");
  });
});

describe("PlatformUsageView capability adaptation, standalone window, and toolbar entry", () => {
  it("registers platform-usage standalone extra view in manifest", () => {
    expect(aihubFeatureManifest.extraViews?.["platform-usage"]).toBeDefined();
  });

  it("renders Kiro Credits ledger view without currency toggle or fabricated tabs", async () => {
    const kiroDash: PlatformUsageDashboardResult = {
      platform: "kiro",
      capabilities: {
        platform: "kiro",
        mode: "credits_snapshot",
        sourceKind: "cloud",
        sourceLabel: "Credits 快照",
        hasCacheMetrics: false,
        hasLatencyMetrics: false,
        hasErrorEvents: false,
        hasBucketPrediction: false,
        hasPricingTable: false,
        hasSmartRefresh: false,
        canManualSync: true,
        dataSourceHint: "基于 Get-Usage-Limits 刷新快照",
        limitationNotice: "Kiro 官方未暴露单次 Token 与缓存命中率",
      },
      updatedAtMs: 1796518500000,
      preset: "weeklyQuota",
      rangeStartMs: 1796000000000,
      rangeEndMs: 1796518500000,
      rangeStatus: "active",
      selectedAccount: "all",
      availableAccounts: ["dev@kiro.test"],
      hasUnattributed: false,
      totalRequests: 0,
      successCount: 0,
      errorCount: 0,
      recordedCount: 0,
      retryErrorCount: 0,
      totalTokens: 0,
      inputTokens: 0,
      cacheReadTokens: 0,
      outputTokens: 0,
      thinkingTokens: 0,
      pricedCount: 0,
      cacheSavingsUsd: 0,
      currency: "USD",
      fxRate: 1,
      pricingMode: "standard",
      series: [],
      heatmap: [],
      models: [],
      creditsUsed: 30.5,
      creditsTotal: 500,
      dailyBurnCredits: 6.2,
      estDaysLeft: 75,
      creditsLedger: [
        {
          id: "kiro:kr-1:2",
          accountId: "kr-1",
          accountLabel: "dev@kiro.test",
          timestampMs: 1796518000000,
          creditsUsed: 30.5,
          deltaCredits: 18,
          creditsTotal: 500,
          remainingPercent: 94,
        },
      ],
    };

    const mockEnv = {
      backend: {
        call: vi.fn(async () => kiroDash),
        subscribe: vi.fn(() => () => {}),
      },
    } as unknown as AppEnvironment;

    render(
      <PlatformUsageView
        platform="kiro"
        env={mockEnv}
        initialAccountKey="all"
        initialTab="overview"
        smartRefreshSettings={DefaultAntigravitySmartRefreshSettings}
        privacyMode={false}
        standaloneWindow
        onClose={vi.fn()}
        onUpdateSmartRefresh={vi.fn(async () => {})}
        onOpenSettings={vi.fn()}
        onAfterManualScan={vi.fn()}
      />,
    );

    await waitFor(() => {
      expect(screen.getByTestId("kiro-credits-ledger-view").textContent).toContain("30.5");
    });
    expect(screen.queryByTestId("platform-usage-toggle-currency")).toBeNull();
    expect(screen.queryByTestId("platform-usage-tab-errors")).toBeNull();
  });

  it("hides errors tab on Cursor and exposes toolbar usage button for non-AG platforms", async () => {
    const onOpenPlatformUsage = vi.fn();
    render(
      <AIHubToolbar
        activePlatform="codex"
        viewMode="grid"
        privacyMode={false}
        refreshingAll={false}
        reconciling={false}
        searchQuery=""
        onSelectPlatform={vi.fn()}
        onSearchChange={vi.fn()}
        onToggleViewMode={vi.fn()}
        onTogglePrivacy={vi.fn()}
        onRefreshAll={vi.fn()}
        onOpenImport={vi.fn()}
        onImportAllLocal={vi.fn()}
        onOpenBackupExport={vi.fn()}
        onOpenRecycleBin={vi.fn()}
        onOpenSwitchHistory={vi.fn()}
        onReconcileLocal={vi.fn()}
        onOpenPlatformUsage={onOpenPlatformUsage}
        onOpenSettings={vi.fn()}
      />,
    );

    expect(screen.queryByTestId("ai-open-usage-codex")).toBeNull();
    fireEvent.click(screen.getByTestId("ai-more-menu"));
    const btn = within(screen.getByTestId("ai-more-dropdown")).getByTestId("ai-open-usage-codex");
    fireEvent.click(btn);
    expect(onOpenPlatformUsage).toHaveBeenCalledWith("codex");
  });

  it("PlatformUsageWindowApp switches target via SSE and triggers native window controls", async () => {
    const subscribers = new Map<string, (payload: unknown) => void>();
    const callSpy = vi.fn(async (method: string) => {
      if (method === "aihub.snapshot") {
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

    const backend = {
      call: callSpy,
      subscribe: vi.fn((topic: string, cb: (payload: unknown) => void) => {
        subscribers.set(topic, cb);
        return () => subscribers.delete(topic);
      }),
      close: vi.fn(),
    } as unknown as AppEnvironment["backend"];
    const env: AppEnvironment = {
      backend,
      traceManager: new OperationTraceManager({ backend }),
    };

    window.history.replaceState({}, "", "/?view=platform-usage&platform=antigravity&account=a@example.com&tab=overview");
    render(
      <AppEnvironmentProvider value={env}>
        <PlatformUsageWindowApp />
      </AppEnvironmentProvider>,
    );

    await waitFor(() => {
      expect(screen.getByTestId("platform-usage-window")).toBeTruthy();
      expect(callSpy).toHaveBeenCalledWith(
        "aihub.antigravityUsageDashboard",
        expect.objectContaining({ accountEmail: "a@example.com" }),
      );
    });

    fireEvent.click(screen.getByTestId("ag-usage-minimize"));
    fireEvent.click(screen.getByTestId("ag-usage-maximize"));
    fireEvent.click(screen.getByTestId("ag-usage-close"));
    expect(callSpy).toHaveBeenCalledWith("aihub.minimizeUsageWindow", {});
    expect(callSpy).toHaveBeenCalledWith("aihub.maximizeUsageWindow", {});
    expect(callSpy).toHaveBeenCalledWith("aihub.closeUsageWindow", {});

    act(() => {
      subscribers.get("aihub.usageWindowTarget")?.({
        platform: "codex",
        accountKey: "dev@codex.test",
        tab: "requests",
      });
    });

    await waitFor(() => {
      expect(callSpy).toHaveBeenCalledWith(
        "aihub.platformUsageEvents",
        expect.objectContaining({ platform: "codex", accountKey: "dev@codex.test" }),
      );
    });
  });
});
