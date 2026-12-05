import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { DefaultAutoGuardSettings, type AIHubSettings, type AIHubSnapshot, type AntigravityAccountRecord } from "@mote/domain";
import { AccountFilterPopover } from "../AccountFilterPopover";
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

  it("supports unified config popover with presets, All chips, abnormal filter, sort/pin, tier/group counts, and no Done button", () => {
    const onToggleTier = vi.fn();
    const onToggleHealth = vi.fn();
    const onClearHealth = vi.fn();
    const onSortChange = vi.fn();
    const onToggleCurrentFirst = vi.fn();
    const onSelectPreset = vi.fn();
    const onSavePreset = vi.fn();
    const onDeletePreset = vi.fn();
    render(
      <AccountFilterPopover
        activePlatform="antigravity"
        groups={[
          { id: "g1", platform: "antigravity", name: "个人", order: 0, createdAt: 1 },
          { id: "g2", platform: "antigravity", name: "公司", order: 1, createdAt: 2 },
        ]}
        allTags={["付费", "主力"]}
        tierCounts={{ ULTRA: 2, ULTRA_LITE: 1, PRO: 3 }}
        groupCounts={{ g1: 4, g2: 0, __ungrouped__: 2 }}
        groupFilters={["g1"]}
        tierFilters={["ULTRA", "PRO"]}
        healthFilters={["healthy"]}
        tagFilters={[]}
        sortBy="manual"
        currentFirst={true}
        presets={[
          {
            id: "p1",
            name: "主力付费",
            sortBy: "quota_desc",
            currentFirst: true,
            groupFilters: ["g1"],
            tierFilters: ["ULTRA"],
            healthFilters: ["healthy"],
            tagFilters: [],
          },
        ]}
        activePresetId="p1"
        onToggleGroup={vi.fn()}
        onToggleTier={onToggleTier}
        onToggleHealth={onToggleHealth}
        onToggleTag={vi.fn()}
        onClearHealth={onClearHealth}
        onSortChange={onSortChange}
        onToggleCurrentFirst={onToggleCurrentFirst}
        onSelectPreset={onSelectPreset}
        onSavePreset={onSavePreset}
        onDeletePreset={onDeletePreset}
        onResetFilters={vi.fn()}
        onOpenGroupManager={vi.fn()}
      />,
    );

    // 不再平铺已选摘要标签、+N 折叠标签与外露清空按钮，按钮仅显示「配置」，不展示选中高亮与数字角标
    expect(screen.queryByTestId("active-filter-chip-h:healthy")).toBeNull();
    expect(screen.queryByTestId("active-filter-chip-t:ULTRA")).toBeNull();
    expect(screen.queryByTestId("active-filter-overflow")).toBeNull();
    expect(screen.queryByTestId("filter-reset-btn")).toBeNull();
    const trigger = screen.getByTestId("filter-popover-trigger");
    expect(trigger.textContent?.trim()).toBe("配置");

    // 展开配置面板，验证配置方案 Tab、平时绝不显示删除叉号、进入管理态并二次确认后才删除
    fireEvent.click(trigger);
    const panel = screen.getByTestId("filter-popover-panel");
    expect(within(panel).queryByText("完成")).toBeNull();
    expect(within(panel).queryByTestId("config-preset-delete-p1")).toBeNull();
    expect(within(panel).getByTestId("config-preset-dirty-p1")).toBeTruthy();
    fireEvent.click(within(panel).getByTestId("config-preset-save-current"));
    expect(onSavePreset).toHaveBeenCalledWith("主力付费", "p1");

    // 进入管理态 -> 点删除图标先弹确认条而不直接删 -> 取消不删 -> 再确认才删
    fireEvent.click(within(panel).getByTestId("config-preset-manage-trigger"));
    fireEvent.click(within(panel).getByTestId("config-preset-delete-p1"));
    expect(onDeletePreset).not.toHaveBeenCalled();
    expect(within(panel).getByTestId("config-preset-delete-confirm-bar").textContent).toContain("主力付费");
    fireEvent.click(within(panel).getByTestId("config-preset-delete-cancel"));
    expect(within(panel).queryByTestId("config-preset-delete-confirm-bar")).toBeNull();
    expect(onDeletePreset).not.toHaveBeenCalled();
    fireEvent.click(within(panel).getByTestId("config-preset-delete-p1"));
    fireEvent.click(within(panel).getByTestId("config-preset-delete-confirm"));
    expect(onDeletePreset).toHaveBeenCalledWith("p1");
    fireEvent.click(within(panel).getByTestId("config-preset-manage-done"));
    expect(within(panel).queryByTestId("config-preset-delete-p1")).toBeNull();

    // 另存新方案
    fireEvent.click(within(panel).getByTestId("config-preset-new-trigger"));
    fireEvent.change(within(panel).getByTestId("config-preset-name-input"), { target: { value: "异常排查" } });
    fireEvent.click(within(panel).getByTestId("config-preset-save-confirm"));
    expect(onSavePreset).toHaveBeenCalledWith("异常排查");

    // 四个维度均带「全部」标签，未筛选维度默认选中「全部」
    expect(within(panel).getByTestId("filter-health-all").getAttribute("aria-pressed")).toBe("false");
    expect(within(panel).getByTestId("filter-tag-all").getAttribute("aria-pressed")).toBe("true");
    expect(within(panel).getByTestId("filter-tier-all-count").textContent).toBe("6");
    expect(within(panel).getByTestId("filter-group-all-count").textContent).toBe("6");
    fireEvent.click(within(panel).getByTestId("filter-health-all"));
    expect(onClearHealth).toHaveBeenCalledTimes(1);
    fireEvent.click(within(panel).getByTestId("filter-health-abnormal"));
    expect(onToggleHealth).toHaveBeenCalledWith("abnormal");

    fireEvent.click(within(panel).getByTestId("sort-option-quota_desc"));
    expect(onSortChange).toHaveBeenCalledWith("quota_desc");
    fireEvent.click(within(panel).getByTestId("filter-current-first"));
    expect(onToggleCurrentFirst).toHaveBeenCalled();

    expect(within(panel).getByTestId("filter-tier-ULTRA-count").textContent).toBe("2");
    expect(within(panel).getByTestId("filter-tier-ULTRA_LITE-count").textContent).toBe("1");
    expect(within(panel).getByTestId("filter-tier-PRO-count").textContent).toBe("3");
    expect(within(panel).getByTestId("filter-tier-FREE-count").textContent).toBe("0");
    expect(within(panel).getByTestId("filter-group-g1-count").textContent).toBe("4");
    expect(within(panel).getByTestId("filter-group-g2-count").textContent).toBe("0");
    expect(within(panel).getByTestId("filter-group-__ungrouped__-count").textContent).toBe("2");
    expect(within(panel).queryByTestId("filter-health-healthy-count")).toBeNull();
    expect(within(panel).queryByTestId("filter-tag-付费-count")).toBeNull();

    fireEvent.click(within(panel).getByTestId("filter-tier-ULTRA_LITE"));
    expect(onToggleTier).toHaveBeenCalledWith("ULTRA_LITE");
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
    // 卡片切号主按钮统一精简显示为「切号」
    expect(screen.getByRole("button", { name: "切号" })).toBeTruthy();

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
