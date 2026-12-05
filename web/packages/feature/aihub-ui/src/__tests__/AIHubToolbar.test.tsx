import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AIHubToolbar } from "../AIHubToolbar";

afterEach(() => {
  cleanup();
});

describe("AIHubToolbar", () => {
  it("keeps privacy, refresh, and import on the single-row bar and folds view & floating card into the more menu", () => {
    const onToggleViewMode = vi.fn();
    const onTogglePrivacy = vi.fn();
    const onRefreshAll = vi.fn();
    const onToggleFloatingCard = vi.fn();
    const onOpenImport = vi.fn();
    const onSearchChange = vi.fn();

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
        floatingCardVisible={false}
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
        onToggleFloatingCard={onToggleFloatingCard}
        onOpenImport={onOpenImport}
        onImportAllLocal={vi.fn()}
        onOpenBackupExport={vi.fn()}
        onOpenRecycleBin={vi.fn()}
        onOpenSwitchHistory={vi.fn()}
        onReconcileLocal={vi.fn()}
        onOpenSettings={vi.fn()}
      />,
    );

    const toolbar = screen.getByTestId("aihub-toolbar");
    expect(within(toolbar).getByTestId("ai-tab-all").textContent).toBe("总览");
    expect(within(toolbar).getByTestId("ai-tab-codex").textContent).toBe("Codex");
    expect(within(toolbar).getByTestId("ai-tab-antigravity").textContent).toBe("Antigravity");
    expect(within(toolbar).getByTestId("ai-tab-workbuddy").textContent).toBe("WorkBuddy");

    // 子页签位于配置左侧，搜索图标位于配置右侧；点击搜索图标弹出搜索弹窗
    const subTabs = within(toolbar).getByTestId("aihub-platform-subtabs");
    const configBtn = within(toolbar).getByTestId("filter-popover-trigger");
    const searchBtn = within(toolbar).getByTestId("ai-search-trigger");
    expect(subTabs.compareDocumentPosition(configBtn) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(configBtn.compareDocumentPosition(searchBtn) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(screen.queryByTestId("ai-search-popover")).toBeNull();

    fireEvent.click(searchBtn);
    const searchInput = within(screen.getByTestId("ai-search-popover")).getByTestId("ai-search-input");
    fireEvent.change(searchInput, { target: { value: "ultra" } });
    expect(onSearchChange).toHaveBeenCalledWith("ultra");

    const actionsGroup = within(toolbar).getByTestId("aihub-toolbar-actions");
    const utilityGroup = within(actionsGroup).getByTestId("aihub-toolbar-utility-actions");
    const addBtn = within(actionsGroup).getByTestId("ai-add-account");
    const moreBtn = within(actionsGroup).getByTestId("ai-more-menu");

    // 顶栏工具区仅保留隐私脱敏与刷新，视图切换与悬浮卡收入更多菜单
    expect(within(utilityGroup).queryByTestId("ai-toggle-view")).toBeNull();
    expect(within(utilityGroup).queryByTestId("ai-toggle-floating")).toBeNull();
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

    // 展开更多菜单可操作视图切换与置顶悬浮卡
    fireEvent.click(moreBtn);
    const dropdown = screen.getByTestId("ai-more-dropdown");
    fireEvent.click(within(dropdown).getByTestId("ai-toggle-view"));
    expect(onToggleViewMode).toHaveBeenCalledTimes(1);

    fireEvent.click(moreBtn);
    fireEvent.click(within(screen.getByTestId("ai-more-dropdown")).getByTestId("ai-toggle-floating"));
    expect(onToggleFloatingCard).toHaveBeenCalledTimes(1);
  });
});
