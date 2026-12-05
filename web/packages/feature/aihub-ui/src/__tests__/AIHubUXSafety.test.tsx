import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { DefaultAutoGuardSettings, type AIHubSettings, type AIHubSnapshot, type AntigravityAccountRecord } from "@mote/domain";
import { AccountFilterBar } from "../AccountFilterBar";
import { createDefaultTabFilterState } from "../AIHubState";
import { DashboardOverviewSection } from "../DashboardOverviewSection";
import { AntigravityAccountCard } from "../cards/AntigravityAccountCard";
import { AccountLaunchDialog } from "../dialogs/AccountLaunchDialog";
import { AutomationPanel } from "../panels/AutomationPanel";

afterEach(() => {
  cleanup();
});

const baseSettings: AIHubSettings = {
  activeRefreshMinutes: 5,
  autoRefreshMinutes: 30,
  restartOnSwitch: false, // 故意传 false，验证切号弹窗仍默认高亮推荐重启
  privacyMode: false,
  codexSyncWsl: false,
  codexRestartAppOnSwitch: false,
  antigravitySyncIde: true,
  antigravitySyncCli: true,
  antigravityStrictCliMode: false,
  workbuddyAutoCheckin: { enabled: false, startTime: "08:30", endTime: "10:30" },
  autoBackup: { enabled: false, intervalHours: 24, retentionDays: 15, maxCount: 20, format: "vault" },
  autoGuard: DefaultAutoGuardSettings,
};

describe("AIHub UX & safety upgrades", () => {
  it("defaults AccountLaunchDialog to restart mode even if legacy setting was false", async () => {
    const onExecuteSwitch = vi.fn(async () => true);
    render(
      <AccountLaunchDialog
        target={{ platform: "codex", accountId: "cx-1", accountLabel: "xdd@gmail.com" }}
        client={{
          platform: "codex",
          displayName: "Codex",
          detected: true,
          running: false,
          credentialPath: "C:\\Users\\demo\\.codex\\auth.json",
          clientExeExists: true,
          installKind: "msix",
          storeAppId: "OpenAI.Codex!App",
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

    expect(screen.getByTestId("launch-dialog-confirm").textContent).toContain("执行切号并重启");
    fireEvent.click(screen.getByTestId("launch-dialog-confirm"));
    expect(onExecuteSwitch).toHaveBeenCalledWith("codex", "cx-1", {
      restartClient: true,
      target: "desktop",
      trigger: "manual",
    });
  });

  it("supports multi-select filter popover, 1-2 inline summary chips + overflow, and sort-menu pin toggle", () => {
    const onToggleTier = vi.fn();
    const onToggleHealth = vi.fn();
    const onToggleCurrentFirst = vi.fn();
    render(
      <AccountFilterBar
        activePlatform="antigravity"
        groups={[{ id: "g1", platform: "antigravity", name: "个人", order: 0, createdAt: 1 }]}
        allTags={["付费", "主力"]}
        groupFilters={["g1"]}
        tierFilters={["ULTRA", "PRO"]}
        healthFilters={["healthy"]}
        tagFilters={[]}
        sortBy="manual"
        currentFirst={true}
        onToggleGroup={vi.fn()}
        onToggleTier={onToggleTier}
        onToggleHealth={onToggleHealth}
        onToggleTag={vi.fn()}
        onSortChange={vi.fn()}
        onToggleCurrentFirst={onToggleCurrentFirst}
        onResetFilters={vi.fn()}
        onOpenGroupManager={vi.fn()}
      />,
    );

    // 4 个已选条件 -> 平铺 2 个摘要标签 + "+2" 折叠标签
    expect(screen.getByTestId("active-filter-chip-h:healthy")).toBeTruthy();
    expect(screen.getByTestId("active-filter-chip-t:ULTRA")).toBeTruthy();
    expect(screen.getByTestId("active-filter-overflow").textContent).toBe("+2");

    // 展开筛选面板，支持点击 ULTRA LITE 等多选芯片
    fireEvent.click(screen.getByTestId("filter-popover-trigger"));
    const panel = screen.getByTestId("filter-popover-panel");
    fireEvent.click(within(panel).getByTestId("filter-tier-ULTRA_LITE"));
    expect(onToggleTier).toHaveBeenCalledWith("ULTRA_LITE");

    // 展开排序菜单，当前账号置顶收纳在内
    fireEvent.click(screen.getByTestId("filter-sort-trigger"));
    fireEvent.click(screen.getByTestId("filter-current-first"));
    expect(onToggleCurrentFirst).toHaveBeenCalled();
  });

  it("scopes DashboardOverviewSection recommendations by each tab's active filter and omits count badges", () => {
    const nowMs = 1_750_000_000_000;
    const agList: AntigravityAccountRecord[] = [
      {
        id: "ag-active",
        email: "active@gmail.com",
        isGcpTos: false,
        pendingOAuth: false,
        disabled: false,
        requiresReauth: false,
        tags: ["付费"],
        priority: 0,
        createdAt: 1,
        lastUsedAt: 1,
        lastRefreshedAt: nowMs,
        quota: {
          subscriptionTier: "ULTRA LITE",
          isGcpTos: false,
          isForbidden: false,
          stale: false,
          updatedAt: nowMs,
          buckets: [{ key: "gemini:5h", group: "gemini", period: "5h", label: "Gemini · 5h", percentage: 20, exhausted: false }],
        },
      },
      {
        id: "ag-untagged-high",
        email: "untagged@gmail.com",
        isGcpTos: false,
        pendingOAuth: false,
        disabled: false,
        requiresReauth: false,
        tags: [],
        priority: 1,
        createdAt: 1,
        lastUsedAt: 1,
        lastRefreshedAt: nowMs,
        quota: {
          subscriptionTier: "PRO",
          isGcpTos: false,
          isForbidden: false,
          stale: false,
          updatedAt: nowMs,
          buckets: [{ key: "gemini:5h", group: "gemini", period: "5h", label: "Gemini · 5h", percentage: 100, exhausted: false }],
        },
      },
      {
        id: "ag-paid-spare",
        email: "paid-spare@gmail.com",
        isGcpTos: false,
        pendingOAuth: false,
        disabled: false,
        requiresReauth: false,
        tags: ["付费"],
        priority: 2,
        createdAt: 1,
        lastUsedAt: 1,
        lastRefreshedAt: nowMs,
        quota: {
          subscriptionTier: "PRO",
          isGcpTos: false,
          isForbidden: false,
          stale: false,
          updatedAt: nowMs,
          buckets: [{ key: "gemini:5h", group: "gemini", period: "5h", label: "Gemini · 5h", percentage: 85, exhausted: false }],
        },
      },
    ];

    const snap: AIHubSnapshot = {
      summary: {
        totalAccounts: 3,
        codexCount: 0,
        antigravityCount: 3,
        workBuddyCount: 0,
        healthyAccounts: 3,
        lowQuotaAccounts: 0,
        needsReauthAccounts: 0,
        detectedClients: 1,
        workBuddyCheckedIn: 0,
        workBuddyTotalLeft: 0,
        workBuddyExpiring: 0,
        recycledCount: 0,
      },
      settings: baseSettings,
      clients: [],
      groups: [],
      activeAccountIds: { antigravity: "ag-active" },
      codexAccounts: [],
      antigravityAccounts: agList,
      workBuddyAccounts: [],
    };

    render(
      <DashboardOverviewSection
        snapshot={snap}
        privacyMode={false}
        nowMs={nowMs}
        refreshingAll={false}
        busySwitchKey={null}
        importingPlatform={null}
        batchBusy={false}
        tabFilters={{
          codex: createDefaultTabFilterState(),
          antigravity: { ...createDefaultTabFilterState(), tagFilters: ["付费"] },
          workbuddy: createDefaultTabFilterState(),
        }}
        onSelectPlatform={vi.fn()}
        onSwitchAccount={vi.fn()}
        onRefreshPlatform={vi.fn()}
        onRestartClient={vi.fn()}
        onImportLocal={vi.fn()}
        onOpenImport={vi.fn()}
        onCheckinAllWorkBuddy={vi.fn()}
      />,
    );

    const agCard = screen.getByTestId("overview-card-antigravity");
    // 虽然 untagged@gmail.com 余量 100%，但不在 #付费 筛选内，因此只能推荐 paid-spare@gmail.com
    expect(within(agCard).getByText("paid-spare@gmail.com")).toBeTruthy();
    expect(within(agCard).queryByText("untagged@gmail.com")).toBeNull();
    // 不显示底部数量
    expect(within(agCard).getByTestId("overview-enter-antigravity").textContent).toContain("查看全部账号、多开与守护");
  });

  it("renders copy validation link button on AntigravityAccountCard and persists AutomationPanel toggles immediately", async () => {
    const onCopyValidation = vi.fn();
    render(
      <AntigravityAccountCard
        account={{
          id: "ag-verify",
          email: "verify@gmail.com",
          isGcpTos: false,
          pendingOAuth: false,
          disabled: false,
          requiresReauth: true,
          reauthReason: "Verify your account to continue.",
          validationUrl: "https://accounts.google.com/verify?authuser=verify%40gmail.com",
          priority: 0,
          createdAt: 1,
          lastUsedAt: 1,
          lastRefreshedAt: 1,
        }}
        isActive={false}
        selected={false}
        isRefreshing={false}
        isSwitching={false}
        privacyMode={false}
        sortable={false}
        nowMs={1000}
        onToggleSelect={vi.fn()}
        onCopyIdentity={vi.fn()}
        onOpenDetail={vi.fn()}
        onOpenModels={vi.fn()}
        onSwitch={vi.fn()}
        onRefresh={vi.fn()}
        onReauth={vi.fn()}
        onOpenValidation={vi.fn()}
        onCopyValidation={onCopyValidation}
        onEdit={vi.fn()}
        onDelete={vi.fn()}
      />,
    );

    fireEvent.click(screen.getByTestId("ag-copy-validation-ag-verify"));
    expect(onCopyValidation).toHaveBeenCalledWith("https://accounts.google.com/verify?authuser=verify%40gmail.com");

    const onSaveSettings = vi.fn(async () => {});
    render(
      <AutomationPanel
        platform="antigravity"
        settings={baseSettings}
        groups={[]}
        codexAccounts={[]}
        antigravityAccounts={[]}
        wakeupTasks={[]}
        privacyMode={false}
        busyWakeupId={null}
        onSaveSettings={onSaveSettings}
        onUpsertWakeupTask={vi.fn(async () => null)}
        onDeleteWakeupTask={vi.fn(async () => true)}
        onRunWakeupTaskNow={vi.fn(async () => null)}
        onListWakeupHistory={vi.fn(async () => [])}
        onOpenSettings={vi.fn()}
      />,
    );

    // 默认全部关闭；点击任一开关后立即触发持久化保存
    const switches = screen.getAllByRole("switch");
    expect(switches[0]?.getAttribute("aria-checked")).toBe("false");
    expect(switches[1]?.getAttribute("aria-checked")).toBe("false");
    fireEvent.click(switches[0]!);
    await waitFor(() => {
      expect(onSaveSettings).toHaveBeenCalledWith(
        expect.objectContaining({
          autoGuard: expect.objectContaining({
            antigravity: expect.objectContaining({ alertEnabled: true }),
          }),
        }),
      );
    });
  });
});
