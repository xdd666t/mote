import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { AppEnvironmentProvider, type AppEnvironment } from "@mote/app-desktop-ipc";
import { MoteOverlayProvider } from "@mote/core-design-system";
import { NavigationProvider, type NavigationContextValue } from "@mote/core-navigation";
import { OperationTraceManager } from "@mote/core-persistence";
import { FreebiesPage } from "../FreebiesPage";
import { freebiesFeatureManifest } from "../manifest";
import type { FreebiesSnapshot } from "../types";

const MOCK_SNAPSHOT: FreebiesSnapshot = {
  overview: {
    date: "2026-12-07",
    freebiesTotalAccounts: 2,
    freebiesDoneToday: 1,
    freebiesPendingToday: 1,
    freebiesNeedsHuman: 0,
    freebiesCircuitOpen: 0,
    aiPlatforms: [
      {
        platformId: "plat-a",
        displayName: "测试平台 A",
        shortName: "A",
        totalAccounts: 2,
        checkedInTodayCount: 1,
        pendingCount: 1,
        lastMessage: "成功 1 · 已签 0 · 失败 0",
      },
    ],
    totalAllAccounts: 4,
    doneAllToday: 2,
    pendingAllToday: 2,
    activeOffersCount: 2,
    newOffersCount: 1,
    expiringOffersCount: 0,
    totalCnyValue: 10.5,
    vaultKeysCount: 1,
    vaultHealthyCount: 1,
    vaultExpiringCount: 0,
    trend14d: [{ date: "2026-12-07", success: 1, already: 0, failed: 0 }],
  },
  policy: {
    autoCheckinEnabled: true,
    windowStart: "08:30",
    windowEnd: "10:30",
    minJitterSec: 3,
    maxJitterSec: 10,
    circuitThreshold: 3,
    autoRefreshFeedHours: 6,
    logRetentionCount: 500,
    showWebViewOnRun: false,
  },
  feeds: [
    {
      id: "aihot-free-tokens",
      name: "AIHOT · Token 羊毛清单",
      kind: "aihot_md",
      url: "https://aihot.news/free-tokens.md",
      enabled: true,
      builtIn: true,
      cooldownMin: 60,
      attributionUrl: "https://aihot.news/free-tokens",
      itemCount: 2,
      updatedAt: Date.now(),
    },
  ],
  offers: [
    {
      id: "off_1",
      feedId: "aihot-free-tokens",
      category: "daily",
      title: "测试公益每日签到领 100 积分",
      provider: "TestProvider",
      valueText: "≈¥0.5",
      cnyValue: 0.5,
      howToClaim: "每日自动签到即可",
      usableModels: "DeepSeek V4",
      thresholds: ["限产品内使用"],
      validityText: "长期有效",
      claimUrl: "https://example.com/checkin",
      diffStatus: "new",
      expiringSoon: false,
      firstSeenAt: Date.now(),
      lastSeenAt: Date.now(),
      trackStatus: "none",
      starred: false,
    },
    {
      id: "off_2",
      feedId: "aihot-free-tokens",
      category: "monthly",
      title: "每月 10 元免费 API 抵扣券",
      provider: "CloudB",
      valueText: "¥10",
      cnyValue: 10,
      howToClaim: "每月 1 日自动发放",
      usableModels: "Qwen4",
      thresholds: ["要实名"],
      validityText: "当月有效",
      claimUrl: "https://example.com/coupon",
      diffStatus: "",
      expiringSoon: false,
      firstSeenAt: Date.now(),
      lastSeenAt: Date.now(),
      trackStatus: "none",
      starred: false,
    },
  ],
  tasks: [
    {
      id: "task_1",
      name: "公益站一号",
      siteUrl: "https://relay.example.com",
      category: "daily",
      mode: "http",
      enabled: true,
      resetHour: 0,
      httpConfig: { method: "POST", url: "https://relay.example.com/api/user/checkin" },
      createdAt: Date.now(),
      updatedAt: Date.now(),
    },
  ],
  accounts: [
    {
      id: "acc_1",
      taskId: "task_1",
      label: "主账号",
      enabled: true,
      sessionName: "freebies_acc_1",
      hasCredentials: true,
      credentialSummary: "Cookie (2项) · UserID",
      status: "ok",
      consecutiveAuthFailures: 0,
      circuitOpen: false,
      streakDays: 3,
      lastBalanceText: "$12.50",
      createdAt: Date.now(),
      updatedAt: Date.now(),
    },
  ],
  logs: [
    {
      id: "log_1",
      taskId: "task_1",
      accountId: "acc_1",
      taskName: "公益站一号",
      accountLabel: "主账号",
      mode: "http",
      trigger: "manual",
      status: "ok",
      rewardText: "+$0.50",
      balanceText: "$12.50",
      message: "签到成功",
      durationMs: 120,
      createdAt: Date.now(),
    },
  ],
  vaultKeys: [
    {
      id: "vkey_1",
      name: "OpenRouter 免费档",
      provider: "OpenRouter",
      apiStyle: "openai",
      baseUrl: "https://openrouter.ai/api/v1",
      keyMask: "sk-or-••••abcd",
      hasKey: true,
      freeModels: ["deepseek/deepseek-v4:free"],
      expiringSoon: false,
      status: "healthy",
      lastLatencyMs: 88,
      lastModelsCount: 15,
      createdAt: Date.now(),
      updatedAt: Date.now(),
    },
  ],
  proxies: [],
  templates: [],
  recommendedSites: [
    {
      id: "preset_modelscope",
      name: "魔搭社区",
      provider: "魔搭社区",
      siteUrl: "https://modelscope.cn",
      category: "daily",
      valueText: "每日登录领 200 魔粒",
      resetHour: 0,
      mode: "webview",
      configured: false,
    },
  ],
  updatedAtMs: Date.now(),
};

function createMockEnv(callSpy: ReturnType<typeof vi.fn>): AppEnvironment {
  const backend = {
    call: callSpy,
    subscribe: vi.fn(() => () => {}),
    close: vi.fn(),
  } as unknown as AppEnvironment["backend"];
  const traceManager = new OperationTraceManager({ backend });
  return { backend, traceManager };
}

describe("freebies-ui", () => {
  it("registers standalone freebies manifest pinned in bottom system tools group", () => {
    expect(freebiesFeatureManifest.id).toBe("freebies");
    expect(freebiesFeatureManifest.route.label).toBe("羊毛雷达");
    expect(freebiesFeatureManifest.route.pinPlacement).toBe("bottom");
    expect(freebiesFeatureManifest.defaultPinned).toBe(true);
    expect(freebiesFeatureManifest.commandEntries?.length).toBe(5);
  });

  it("renders all 5 studios cleanly and supports switching tabs and triggering actions", async () => {
    const callSpy = vi.fn(async (method: string) => {
      if (method === "freebies.snapshot") return MOCK_SNAPSHOT;
      if (method === "freebies.runAllDueCheckins") {
        return { total: 1, succeeded: 1, already: 0, needsHuman: 0, failed: 0, skipped: 0 };
      }
      if (method === "freebies.probeVaultKey") return MOCK_SNAPSHOT.vaultKeys[0];
      return { ok: true };
    });

    const env = createMockEnv(callSpy);
    const navVal: NavigationContextValue = {
      activeRoute: "freebies",
      navigate: vi.fn(),
      highlightEngineId: null,
      clearHighlightEngine: vi.fn(),
      openCommandPalette: vi.fn(),
      pendingRelay: null,
      relayToWorkshop: vi.fn(),
      consumeRelay: vi.fn(() => null),
    };
    render(
      <AppEnvironmentProvider value={env}>
        <NavigationProvider value={navVal}>
          <MoteOverlayProvider>
            <FreebiesPage />
          </MoteOverlayProvider>
        </NavigationProvider>
      </AppEnvironmentProvider>,
    );

    await waitFor(() => {
      expect(screen.getByTestId("freebies-overview-studio")).toBeTruthy();
      expect(screen.getByText("测试平台 A")).toBeTruthy();
    });

    // 切换到全网羊毛雷达
    fireEvent.click(screen.getByTestId("freebies-item-radar"));
    await waitFor(() => {
      expect(screen.getByTestId("freebies-radar-studio")).toBeTruthy();
      expect(screen.getByText("测试公益每日签到领 100 积分")).toBeTruthy();
    });

    // 切换到自动签到工坊
    fireEvent.click(screen.getByTestId("freebies-item-tasks"));
    await waitFor(() => {
      expect(screen.getByTestId("freebies-tasks-studio")).toBeTruthy();
      expect(screen.getByText("公益站一号")).toBeTruthy();
      expect(screen.getByText("主账号")).toBeTruthy();
    });

    // 切换到免费 Key 保险箱
    fireEvent.click(screen.getByTestId("freebies-item-vault"));
    await waitFor(() => {
      expect(screen.getByTestId("freebies-vault-studio")).toBeTruthy();
      expect(screen.getByText("OpenRouter 免费档")).toBeTruthy();
      expect(screen.getByText("sk-or-••••abcd")).toBeTruthy();
    });

    // 切换到风控与代理策略
    fireEvent.click(screen.getByTestId("freebies-item-policy"));
    await waitFor(() => {
      expect(screen.getByTestId("freebies-policy-studio")).toBeTruthy();
      expect(screen.getByText("全局反风控与错峰调度护栏")).toBeTruthy();
    });
  });

  it("supports zero-form smart site setup and inline vault key provider picking", async () => {
    const callSpy = vi.fn(async (method: string, params?: Record<string, unknown>) => {
      if (method === "freebies.snapshot") return MOCK_SNAPSHOT;
      if (method === "freebies.smartSetupSite") {
        return {
          status: "needs_login",
          detectedProtocol: "newapi",
          siteName: "极光公益站",
          task: MOCK_SNAPSHOT.tasks[0],
          account: MOCK_SNAPSHOT.accounts[0],
          guideText: "请在弹出的安全窗口中登录「极光公益站」",
          message: "等待登录",
        };
      }
      if (method === "freebies.smartImportVaultKey") {
        if (!params?.overrideBaseUrl) {
          return {
            status: "needs_base_url",
            detectedKeyMask: "sk-ge••••ef",
            message: "请点选所属平台",
            suggestedProviders: [
              { id: "siliconflow", name: "硅基流动", baseUrl: "https://api.siliconflow.cn/v1", apiStyle: "openai" },
            ],
          };
        }
        return {
          status: "saved",
          key: MOCK_SNAPSHOT.vaultKeys[0],
          message: "已收纳硅基流动",
        };
      }
      return { ok: true };
    });

    const env = createMockEnv(callSpy);
    const navVal: NavigationContextValue = {
      activeRoute: "freebies",
      navigate: vi.fn(),
      highlightEngineId: null,
      clearHighlightEngine: vi.fn(),
      openCommandPalette: vi.fn(),
      pendingRelay: null,
      relayToWorkshop: vi.fn(),
      consumeRelay: vi.fn(() => null),
    };
    render(
      <AppEnvironmentProvider value={env}>
        <NavigationProvider value={navVal}>
          <MoteOverlayProvider>
            <FreebiesPage />
          </MoteOverlayProvider>
        </NavigationProvider>
      </AppEnvironmentProvider>,
    );

    await waitFor(() => expect(screen.getByTestId("freebies-overview-studio")).toBeTruthy());

    // 1. 自动签到工坊：零表单贴网址直接触发智能托管并出现一步登录引导条
    fireEvent.click(screen.getByTestId("freebies-item-tasks"));
    await waitFor(() => expect(screen.getByTestId("freebies-quick-setup-input")).toBeTruthy());
    fireEvent.change(screen.getByTestId("freebies-quick-setup-input"), {
      target: { value: "https://relay.example.com" },
    });
    fireEvent.click(screen.getByTestId("freebies-quick-setup-submit"));
    await waitFor(() => {
      expect(screen.getByTestId("freebies-login-assist-banner")).toBeTruthy();
      expect(screen.getByText(/只需一步：登录「极光公益站」/)).toBeTruthy();
    });

    // 2. 免费 Key 保险箱：贴通用 sk- 不弹 12 字段大表单，就地展开一步平台选择条
    fireEvent.click(screen.getByTestId("freebies-item-vault"));
    await waitFor(() => expect(screen.getByTestId("freebies-smart-key-input")).toBeTruthy());
    fireEvent.change(screen.getByTestId("freebies-smart-key-input"), {
      target: { value: "sk-generic1234567890abcdef" },
    });
    fireEvent.click(screen.getByTestId("freebies-smart-key-submit"));
    await waitFor(() => {
      expect(screen.getByTestId("freebies-provider-pick-strip")).toBeTruthy();
      expect(screen.getByText("硅基流动")).toBeTruthy();
    });
    fireEvent.click(screen.getByText("硅基流动"));
    await waitFor(() => {
      expect(screen.queryByTestId("freebies-provider-pick-strip")).toBeNull();
    });
  });

  it("renders tasks tab and all 5 studios cleanly on cold start while snapshot is still null", async () => {
    // 复现真实冷启白屏场景：持久化了 freebies.active_tool=tasks，而 freebies.snapshot 尚未返回（snapshot===null）
    const pendingSnapshot = new Promise<FreebiesSnapshot>(() => {});
    const callSpy = vi.fn(async (method: string) => {
      if (method === "freebies.snapshot") return pendingSnapshot;
      return { ok: true };
    });

    const env = createMockEnv(callSpy);
    env.traceManager.set("freebies.active_tool", "tasks");
    const navVal: NavigationContextValue = {
      activeRoute: "freebies",
      navigate: vi.fn(),
      highlightEngineId: null,
      clearHighlightEngine: vi.fn(),
      openCommandPalette: vi.fn(),
      pendingRelay: null,
      relayToWorkshop: vi.fn(),
      consumeRelay: vi.fn(() => null),
    };

    render(
      <AppEnvironmentProvider value={env}>
        <NavigationProvider value={navVal}>
          <MoteOverlayProvider>
            <FreebiesPage />
          </MoteOverlayProvider>
        </NavigationProvider>
      </AppEnvironmentProvider>,
    );

    expect(screen.getByTestId("freebies-tasks-studio")).toBeTruthy();
    expect(screen.queryByTestId("mote-error-boundary-fallback")).toBeNull();

    // 在 snapshot 仍为 null 时连续切遍其余全部子页，不得触发任何渲染异常
    fireEvent.click(screen.getByTestId("freebies-item-radar"));
    expect(screen.getByTestId("freebies-radar-studio")).toBeTruthy();
    fireEvent.click(screen.getByTestId("freebies-item-vault"));
    expect(screen.getByTestId("freebies-vault-studio")).toBeTruthy();
    fireEvent.click(screen.getByTestId("freebies-item-policy"));
    expect(screen.getByTestId("freebies-policy-studio")).toBeTruthy();
    fireEvent.click(screen.getByTestId("freebies-item-overview"));
    expect(screen.queryByTestId("mote-error-boundary-fallback")).toBeNull();
  });

  it("handles sparse/null fields in snapshot without crashing any studio", async () => {
    const sparseSnapshot = {
      ...MOCK_SNAPSHOT,
      feeds: null,
      logs: null,
      proxies: null,
      templates: null,
      offers: [
        {
          ...MOCK_SNAPSHOT.offers[0],
          category: "unknown_cat",
          thresholds: null,
        },
      ],
      vaultKeys: [
        {
          ...MOCK_SNAPSHOT.vaultKeys[0],
          status: "unexpected_status",
          freeModels: null,
        },
      ],
    } as unknown as FreebiesSnapshot;

    const callSpy = vi.fn(async (method: string) => {
      if (method === "freebies.snapshot") return sparseSnapshot;
      return { ok: true };
    });

    const env = createMockEnv(callSpy);
    const navVal: NavigationContextValue = {
      activeRoute: "freebies",
      navigate: vi.fn(),
      highlightEngineId: null,
      clearHighlightEngine: vi.fn(),
      openCommandPalette: vi.fn(),
      pendingRelay: null,
      relayToWorkshop: vi.fn(),
      consumeRelay: vi.fn(() => null),
    };

    render(
      <AppEnvironmentProvider value={env}>
        <NavigationProvider value={navVal}>
          <MoteOverlayProvider>
            <FreebiesPage />
          </MoteOverlayProvider>
        </NavigationProvider>
      </AppEnvironmentProvider>,
    );

    await waitFor(() => expect(screen.getByTestId("freebies-overview-studio")).toBeTruthy());
    fireEvent.click(screen.getByTestId("freebies-item-radar"));
    await waitFor(() => expect(screen.getByTestId("freebies-radar-studio")).toBeTruthy());
    fireEvent.click(screen.getByTestId("freebies-item-tasks"));
    await waitFor(() => expect(screen.getByTestId("freebies-tasks-studio")).toBeTruthy());
    fireEvent.click(screen.getByTestId("freebies-item-vault"));
    await waitFor(() => expect(screen.getByTestId("freebies-vault-studio")).toBeTruthy());
    fireEvent.click(screen.getByTestId("freebies-item-policy"));
    await waitFor(() => expect(screen.getByTestId("freebies-policy-studio")).toBeTruthy());
    expect(screen.queryByTestId("mote-error-boundary-fallback")).toBeNull();
  });
});
