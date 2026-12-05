import { describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, within } from "@testing-library/react";
import {
  DefaultAutoGuardSettings,
  type AIHubSettings,
  type AIHubSnapshot,
  type AntigravityAccountRecord,
  type CodexAccountRecord,
  type WorkBuddyAccountRecord,
} from "@mote/domain";
import {
  pickRecommendedAntigravity,
  pickRecommendedCodex,
  pickRecommendedWorkBuddy,
} from "../accountRecommendations";
import { filterAndSortCodex } from "../accountFilters";
import { CompactAccountGrid } from "../CompactAccountGrid";
import { DashboardOverviewSection } from "../DashboardOverviewSection";
import { AccountLaunchDialog } from "../dialogs/AccountLaunchDialog";
import {
  collectResetExpiredTargets,
  getEffectiveAntigravityQuota,
  getEffectiveCodexQuota,
  resolveEffectiveWindow,
} from "../quotaEffective";

const nowMs = 1_750_000_000_000;

const baseSettings: AIHubSettings = {
  activeRefreshMinutes: 2,
  autoRefreshMinutes: 15,
  restartOnSwitch: true,
  privacyMode: false,
  codexSyncWsl: false,
  codexRestartAppOnSwitch: false,
  antigravitySyncIde: true,
  antigravitySyncCli: true,
  workbuddyAutoCheckin: { enabled: false, startTime: "08:30", endTime: "10:30" },
  autoBackup: { enabled: false, intervalHours: 24, retentionDays: 15, maxCount: 20, format: "vault" },
  autoGuard: DefaultAutoGuardSettings,
  wakeupRiskAccepted: false,
};

const codexList: CodexAccountRecord[] = [
  {
    id: "cx-active",
    email: "active@openai.com",
    authMode: "oauth",
    planType: "pro",
    quota: {
      hourlyPercentage: 12,
      hourlyResetAt: nowMs + 3_600_000,
      hourlyPresent: true,
      weeklyPercentage: 40,
      weeklyResetAt: nowMs + 86_400_000,
      weeklyPresent: true,
      updatedAt: nowMs - 10_000,
    },
    requiresReauth: false,
    priority: 1,
    createdAt: 1,
    lastUsedAt: 1,
    lastRefreshedAt: 1,
  },
  {
    id: "cx-best",
    email: "spare-high@openai.com",
    authMode: "oauth",
    planType: "team",
    quota: {
      hourlyPercentage: 0,
      hourlyResetAt: nowMs - 5_000, // 已过重置点，前端应预测恢复为 100%
      hourlyPresent: true,
      weeklyPercentage: 88,
      weeklyResetAt: nowMs + 86_400_000,
      weeklyPresent: true,
      updatedAt: nowMs - 600_000,
    },
    requiresReauth: false,
    priority: 0,
    createdAt: 1,
    lastUsedAt: 1,
    lastRefreshedAt: 1,
  },
  {
    id: "cx-disabled",
    email: "dead@openai.com",
    authMode: "oauth",
    planType: "pro",
    disabled: true,
    requiresReauth: true,
    priority: 2,
    createdAt: 1,
    lastUsedAt: 1,
    lastRefreshedAt: 1,
  },
];

const agList: AntigravityAccountRecord[] = [
  {
    id: "ag-active",
    email: "ag-cur@gmail.com",
    isGcpTos: false,
    quota: {
      subscriptionTier: "PRO",
      isGcpTos: false,
      isForbidden: false,
      stale: false,
      buckets: [
        { key: "claude:5h", group: "claude", period: "5h", label: "Claude · 5h", percentage: 10, resetAt: nowMs + 3_600_000, exhausted: false },
      ],
      updatedAt: 1,
    },
    requiresReauth: false,
    priority: 0,
    createdAt: 1,
    lastUsedAt: 1,
    lastRefreshedAt: 1,
  },
  {
    id: "ag-best",
    email: "ag-best@gmail.com",
    isGcpTos: false,
    quota: {
      subscriptionTier: "ULTRA",
      isGcpTos: false,
      isForbidden: false,
      stale: false,
      buckets: [
        { key: "claude:5h", group: "claude", period: "5h", label: "Claude · 5h", percentage: 95, resetAt: nowMs + 3_600_000, exhausted: false },
        { key: "gemini:5h", group: "gemini", period: "5h", label: "Gemini · 5h", percentage: 100, resetAt: nowMs + 3_600_000, exhausted: false },
      ],
      updatedAt: 1,
    },
    requiresReauth: false,
    priority: 1,
    createdAt: 1,
    lastUsedAt: 1,
    lastRefreshedAt: 1,
  },
];

const wbList: WorkBuddyAccountRecord[] = [
  {
    id: "wb-active",
    email: "wb1@qq.com",
    nickname: "主号",
    quota: {
      planBadge: "FREE",
      planLabel: "免费版",
      totalLeft: 15,
      hasTotalLeft: true,
      unlimited: false,
      expiring24h: 0,
      dosageNormal: true,
      updatedAt: 1,
    },
    requiresReauth: false,
    priority: 0,
    createdAt: 1,
    lastUsedAt: 1,
    lastRefreshedAt: 1,
  },
  {
    id: "wb-best",
    email: "wb2@qq.com",
    nickname: "大积分备用号",
    quota: {
      planBadge: "PRO",
      planLabel: "专业版",
      totalLeft: 2400,
      hasTotalLeft: true,
      unlimited: false,
      expiring24h: 120,
      dosageNormal: true,
      updatedAt: 1,
    },
    requiresReauth: false,
    priority: 1,
    createdAt: 1,
    lastUsedAt: 1,
    lastRefreshedAt: 1,
  },
];

const snapshotFixture: AIHubSnapshot = {
  summary: {
    totalAccounts: 7,
    codexCount: 3,
    antigravityCount: 2,
    workBuddyCount: 2,
    healthyAccounts: 5,
    lowQuotaAccounts: 1,
    needsReauthAccounts: 1,
    recycledCount: 0,
    workBuddyTotalLeft: 2415,
    workBuddyExpiring: 120,
    workBuddyCheckedIn: 1,
    detectedClients: 3,
  },
  settings: baseSettings,
  clients: [
    {
      platform: "codex",
      displayName: "Codex",
      detected: true,
      running: true,
      credentialPath: "C:\\Users\\demo\\.codex\\auth.json",
      clientExeExists: true,
      installKind: "msix",
      storeAppId: "OpenAI.Codex_2p2nqsd0c76g0!App",
      installedVersion: "26.1123.13983.0",
      activeAccountId: "cx-active",
      activeLabel: "active@openai.com",
      diskMatched: true,
    },
  ],
  groups: [],
  activeAccountIds: { codex: "cx-active", antigravity: "ag-active", workbuddy: "wb-active" },
  codexAccounts: codexList,
  antigravityAccounts: agList,
  workBuddyAccounts: wbList,
};

describe("AIHub P1-P4 overhaul helpers and views", () => {
  it("predicts restored quota when resetAt has passed and collects expired accounts for silent sync", () => {
    const expired = resolveEffectiveWindow(0, nowMs - 1000, nowMs, true);
    expect(expired.expiredReset).toBe(true);
    expect(expired.predictedRestored).toBe(true);
    expect(expired.percentage).toBe(100);
    expect(expired.resetLabel).toContain("已到重置点");

    const effCodex = getEffectiveCodexQuota(codexList[1]!.quota, nowMs);
    expect(effCodex?.hourly?.percentage).toBe(100);
    expect(effCodex?.minPercentage).toBe(88);
    expect(effCodex?.anyExpired).toBe(true);

    const effAG = getEffectiveAntigravityQuota(
      [{ key: "c:5h", group: "claude", period: "5h", label: "Claude · 5h", percentage: 0, resetAt: nowMs - 500, exhausted: true }],
      nowMs,
    );
    expect(effAG.minPercentage).toBe(100);
    expect(effAG.anyExpired).toBe(true);

    const targets = collectResetExpiredTargets(snapshotFixture, nowMs);
    expect(targets).toEqual([{ platform: "codex", id: "cx-best" }]);
  });

  it("picks best recommended spare accounts across Codex, Antigravity, and WorkBuddy", () => {
    const cx = pickRecommendedCodex(codexList, "cx-active", nowMs);
    expect(cx?.account.id).toBe("cx-best");
    expect(cx?.score).toBe(88);

    const ag = pickRecommendedAntigravity(agList, "ag-active", nowMs);
    expect(ag?.account.id).toBe("ag-best");
    expect(ag?.score).toBe(95);

    const wb = pickRecommendedWorkBuddy(wbList, "wb-active");
    expect(wb?.account.id).toBe("wb-best");
    expect(wb?.reason).toContain("2,400");
  });

  it("pins active account first when currentFirst is enabled", () => {
    const pinned = filterAndSortCodex(codexList, {
      keyword: "",
      groupFilters: [],
      tierFilters: [],
      healthFilters: [],
      tagFilters: [],
      sortBy: "quota_desc",
      activeAccountId: "cx-active",
      currentFirst: true,
      nowMs,
    });
    expect(pinned[0]?.id).toBe("cx-active");
    expect(pinned[1]?.id).toBe("cx-best");

    const unpinned = filterAndSortCodex(codexList, {
      keyword: "",
      groupFilters: [],
      tierFilters: [],
      healthFilters: [],
      tagFilters: [],
      sortBy: "quota_desc",
      activeAccountId: "cx-active",
      currentFirst: false,
      nowMs,
    });
    expect(unpinned[0]?.id).toBe("cx-best");
  });

  it("renders split-half DashboardOverviewSection with MSIX badge and 1-click recommended switch", () => {
    const onSwitchAccount = vi.fn();
    const onSelectPlatform = vi.fn();
    render(
      <DashboardOverviewSection
        snapshot={snapshotFixture}
        privacyMode={false}
        nowMs={nowMs}
        refreshingAll={false}
        busySwitchKey={null}
        importingPlatform={null}
        batchBusy={false}
        onSelectPlatform={onSelectPlatform}
        onSwitchAccount={onSwitchAccount}
        onRefreshPlatform={vi.fn()}
        onRestartClient={vi.fn()}
        onImportLocal={vi.fn()}
        onOpenImport={vi.fn()}
        onCheckinAllWorkBuddy={vi.fn()}
      />,
    );

    const cxCard = screen.getByTestId("overview-card-codex");
    expect(within(cxCard).getByText("MSIX 运行中")).toBeTruthy();
    expect(within(cxCard).getByText("active@openai.com")).toBeTruthy();
    expect(within(cxCard).getByText("spare-high@openai.com")).toBeTruthy();

    fireEvent.click(screen.getByTestId("overview-quick-switch-codex"));
    expect(onSwitchAccount).toHaveBeenCalledWith("codex", "cx-best");

    fireEvent.click(screen.getByTestId("overview-enter-antigravity"));
    expect(onSelectPlatform).toHaveBeenCalledWith("antigravity");
  });

  it("renders high-density CompactAccountGrid and triggers launch options dialog", () => {
    const onOpenLaunchOptions = vi.fn();
    render(
      <CompactAccountGrid
        singlePlatform="codex"
        codexAccounts={codexList.slice(0, 2)}
        antigravityAccounts={[]}
        workBuddyAccounts={[]}
        activeIds={{ codex: "cx-active" }}
        selectedKeys={new Set()}
        busyRefreshKey={null}
        busySwitchKey={null}
        busyCheckinId={null}
        privacyMode={false}
        nowMs={nowMs}
        onToggleSelect={vi.fn()}
        onCopyIdentity={vi.fn()}
        onOpenDetail={vi.fn()}
        onSwitch={vi.fn()}
        onOpenLaunchOptions={onOpenLaunchOptions}
        onRefresh={vi.fn()}
        onCheckin={vi.fn()}
      />,
    );

    const card = screen.getByTestId("compact-card-codex-cx-best");
    expect(within(card).getByText("100%")).toBeTruthy(); // 过期重置预测为 100%
    fireEvent.click(within(card).getByLabelText("切换目标与启动选项"));
    expect(onOpenLaunchOptions).toHaveBeenCalledWith("codex", "cx-best", "spare-high@openai.com");
  });

  it("shows in-place missing path recovery in AccountLaunchDialog and dispatches selected launch target", async () => {
    const onExecuteSwitch = vi.fn(async () => true);
    render(
      <AccountLaunchDialog
        target={{ platform: "antigravity", accountId: "ag-best", accountLabel: "ag-best@gmail.com" }}
        client={{
          platform: "antigravity",
          displayName: "Antigravity",
          detected: true,
          running: false,
          credentialPath: "C:\\Users\\demo\\state.vscdb",
          clientExeExists: false,
          diskMatched: true,
        }}
        settings={baseSettings}
        busy={false}
        onClose={vi.fn()}
        onExecuteSwitch={onExecuteSwitch}
        onPickClientExe={vi.fn(async () => null)}
        onPickDirectory={vi.fn(async () => null)}
        onSaveCustomPath={vi.fn(async () => {})}
        onCopyText={vi.fn()}
      />,
    );

    expect(screen.getByTestId("launch-dialog-missing-path")).toBeTruthy();
    fireEvent.click(screen.getByText("切号并打开终端启动 agy CLI"));
    fireEvent.click(screen.getByTestId("launch-dialog-confirm"));

    expect(onExecuteSwitch).toHaveBeenCalledWith("antigravity", "ag-best", {
      restartClient: true,
      target: "cli",
      workDir: "",
      trigger: "manual",
    });
  });
});
