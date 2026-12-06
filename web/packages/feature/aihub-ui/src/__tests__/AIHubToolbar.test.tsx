import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AIHubToolbar } from "../AIHubToolbar";

afterEach(() => {
  cleanup();
});

describe("AIHubToolbar", () => {
  it("keeps privacy, refresh, and import on the single-row bar and folds view mode into the more menu", () => {
    const onToggleViewMode = vi.fn();
    const onTogglePrivacy = vi.fn();
    const onRefreshAll = vi.fn();
    const onOpenImport = vi.fn();
    const onSearchChange = vi.fn();
    const onOpenPlatformUsage = vi.fn();

    render(
      <AIHubToolbar
        activePlatform="antigravity"
        viewMode="grid"
        privacyMode={false}
        refreshingAll={false}
        reconciling={false}
        searchQuery=""
        summary={{
          totalAccounts: 37,
          codexCount: 2,
          antigravityCount: 27,
          workBuddyCount: 8,
          healthyAccounts: 35,
          lowQuotaAccounts: 1,
          needsReauthAccounts: 1,
          recycledCount: 0,
          workBuddyTotalLeft: 1200,
          workBuddyExpiring: 0,
          workBuddyCheckedIn: 5,
          detectedClients: 3,
        }}
        workBuddyCheckin={{
          busy: false,
          onCheckinAll: vi.fn(),
        }}
        subTabContext={{
          activeSubTab: "accounts",
          accountsCount: 27,
          instancesCount: 0,
          wakeupCount: 0,
          onChangeSubTab: vi.fn(),
        }}
        filterConfig={{
          groups: [],
          allTags: [],
          groupFilters: [],
          tierFilters: [],
          healthFilters: [],
          tagFilters: [],
          sortBy: "manual",
          onToggleGroup: vi.fn(),
          onToggleTier: vi.fn(),
          onToggleHealth: vi.fn(),
          onToggleTag: vi.fn(),
          onSortChange: vi.fn(),
          onResetFilters: vi.fn(),
          onOpenGroupManager: vi.fn(),
        }}
        onSelectPlatform={vi.fn()}
        onSearchChange={onSearchChange}
        onToggleViewMode={onToggleViewMode}
        onTogglePrivacy={onTogglePrivacy}
        onRefreshAll={onRefreshAll}
        onOpenImport={onOpenImport}
        onImportAllLocal={vi.fn()}
        onOpenBackupExport={vi.fn()}
        onOpenRecycleBin={vi.fn()}
        onOpenSwitchHistory={vi.fn()}
        onReconcileLocal={vi.fn()}
        onOpenPlatformUsage={onOpenPlatformUsage}
        onOpenSettings={vi.fn()}
      />,
    );

    const toolbar = screen.getByTestId("aihub-toolbar");
    expect(within(toolbar).getByTestId("ai-tab-all").textContent).toBe("总览");
    expect(within(toolbar).getByTestId("ai-tab-codex").textContent).toBe("Codex");
    expect(within(toolbar).getByTestId("ai-tab-antigravity").textContent).toBe("Antigravity");
    expect(within(toolbar).getByTestId("ai-tab-workbuddy").textContent).toBe("WorkBuddy");

    // 全签位于配置左侧，配置位于子页签左侧，搜索图标位于子页签右侧；点击搜索图标弹出搜索弹窗
    const checkinBtn = within(toolbar).getByTestId("ai-checkin-all");
    const subTabs = within(toolbar).getByTestId("aihub-platform-subtabs");
    const configBtn = within(toolbar).getByTestId("filter-popover-trigger");
    const searchBtn = within(toolbar).getByTestId("ai-search-trigger");
    expect(checkinBtn.compareDocumentPosition(configBtn) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(configBtn.compareDocumentPosition(subTabs) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(subTabs.compareDocumentPosition(searchBtn) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(screen.queryByTestId("ai-search-popover")).toBeNull();
    // 搜索按钮内不渲染小圆点装饰
    expect(searchBtn.querySelector("span")).toBeNull();

    fireEvent.click(searchBtn);
    const searchInput = within(screen.getByTestId("ai-search-popover")).getByTestId("ai-search-input");
    fireEvent.change(searchInput, { target: { value: "ultra" } });
    expect(onSearchChange).toHaveBeenCalledWith("ultra");

    const actionsGroup = within(toolbar).getByTestId("aihub-toolbar-actions");
    const utilityGroup = within(actionsGroup).getByTestId("aihub-toolbar-utility-actions");
    const addBtn = within(actionsGroup).getByTestId("ai-add-account");
    const moreBtn = within(actionsGroup).getByTestId("ai-more-menu");

    // 顶栏工具区仅保留隐私脱敏与刷新，视图切换与用量统计收入更多菜单
    expect(within(toolbar).queryByTestId("ai-open-ag-usage")).toBeNull();
    expect(within(utilityGroup).queryByTestId("ai-toggle-view")).toBeNull();
    expect(within(utilityGroup).getByTestId("ai-toggle-privacy")).toBeTruthy();
    expect(within(utilityGroup).getByTestId("ai-refresh-all")).toBeTruthy();
    expect(actionsGroup.contains(addBtn)).toBe(true);
    expect(actionsGroup.contains(moreBtn)).toBe(true);

    fireEvent.click(within(utilityGroup).getByTestId("ai-toggle-privacy"));
    fireEvent.click(within(utilityGroup).getByTestId("ai-refresh-all"));
    fireEvent.click(addBtn);

    expect(onTogglePrivacy).toHaveBeenCalledTimes(1);
    expect(onRefreshAll).toHaveBeenCalledTimes(1);
    expect(onOpenImport).toHaveBeenCalledTimes(1);

    // 展开更多菜单可操作视图切换与用量统计
    fireEvent.click(moreBtn);
    const dropdown = screen.getByTestId("ai-more-dropdown");
    fireEvent.click(within(dropdown).getByTestId("ai-open-ag-usage"));
    expect(onOpenPlatformUsage).toHaveBeenCalledWith("antigravity");

    fireEvent.click(moreBtn);
    fireEvent.click(within(screen.getByTestId("ai-more-dropdown")).getByTestId("ai-toggle-view"));
    expect(onToggleViewMode).toHaveBeenCalledTimes(1);
  });

  it("manages visible platform tabs via the trailing icon and allows switching to hidden platforms", () => {
    const onSelectPlatform = vi.fn();
    const onTogglePlatformHidden = vi.fn();
    const onSetVisiblePlatformCount = vi.fn();
    const onShowAllPlatforms = vi.fn();

    render(
      <AIHubToolbar
        activePlatform="workbuddy"
        hiddenPlatforms={["workbuddy"]}
        viewMode="grid"
        privacyMode={false}
        refreshingAll={false}
        reconciling={false}
        searchQuery=""
        onSelectPlatform={onSelectPlatform}
        onTogglePlatformHidden={onTogglePlatformHidden}
        onSetVisiblePlatformCount={onSetVisiblePlatformCount}
        onShowAllPlatforms={onShowAllPlatforms}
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
        onOpenSettings={vi.fn()}
      />,
    );

    const toolbar = screen.getByTestId("aihub-toolbar");
    // WorkBuddy 被收纳后不在主栏平铺，但因为当前正处于 WorkBuddy，末尾图标按钮会高亮回显其名称
    expect(within(toolbar).queryByTestId("ai-tab-workbuddy")).toBeNull();
    expect(within(toolbar).getByTestId("ai-tab-codex")).toBeTruthy();
    expect(within(toolbar).getByTestId("ai-tab-antigravity")).toBeTruthy();
    expect(within(toolbar).getByTestId("ai-platform-overflow-active-label").textContent).toBe("WorkBuddy");

    // 打开末尾管理浮层，验证数量增减、外露开关、直接切换隐藏平台与全部显示
    fireEvent.click(within(toolbar).getByTestId("ai-platform-overflow-trigger"));
    const panel = screen.getByTestId("ai-platform-overflow-panel");
    expect(within(panel).getByTestId("ai-platform-count-label").textContent).toBe("6/7");

    fireEvent.click(within(panel).getByTestId("ai-platform-count-dec"));
    expect(onSetVisiblePlatformCount).toHaveBeenCalledWith(5);

    fireEvent.click(within(panel).getByTestId("ai-platform-pin-codex"));
    expect(onTogglePlatformHidden).toHaveBeenCalledWith("codex");

    fireEvent.click(within(panel).getByTestId("ai-platform-show-all"));
    expect(onShowAllPlatforms).toHaveBeenCalledTimes(1);

    fireEvent.click(within(panel).getByTestId("ai-platform-menu-switch-workbuddy"));
    expect(onSelectPlatform).toHaveBeenCalledWith("workbuddy");
    expect(screen.queryByTestId("ai-platform-overflow-panel")).toBeNull();

    // 再次打开后，点击顶部外露平台标签同样自动关闭面板
    fireEvent.click(within(toolbar).getByTestId("ai-platform-overflow-trigger"));
    expect(screen.getByTestId("ai-platform-overflow-panel")).toBeTruthy();
    fireEvent.mouseDown(within(toolbar).getByTestId("ai-tab-codex"));
    fireEvent.click(within(toolbar).getByTestId("ai-tab-codex"));
    expect(screen.queryByTestId("ai-platform-overflow-panel")).toBeNull();
    expect(onSelectPlatform).toHaveBeenCalledWith("codex");
  });
});
