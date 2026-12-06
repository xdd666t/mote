import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { PlatformToolbar } from "../PlatformToolbar";

afterEach(() => {
  cleanup();
});

function renderToolbar(overrides: Partial<React.ComponentProps<typeof PlatformToolbar>> = {}) {
  const onChangeSubTab = vi.fn();
  const onOpenPlatformUsage = vi.fn();
  const onToggleViewMode = vi.fn();
  const onTogglePrivacy = vi.fn();
  const onRefreshAll = vi.fn();
  const onOpenImport = vi.fn();
  const onOpenRefreshStrategy = vi.fn();
  const utils = render(
    <PlatformToolbar
      platform="codex"
      viewMode="grid"
      privacyMode={false}
      refreshingAll={false}
      reconciling={false}
      searchQuery=""
      subTabContext={{
        activeSubTab: "accounts",
        accountsCount: 3,
        instancesCount: 2,
        wakeupCount: 1,
        onChangeSubTab: onChangeSubTab,
      }}
      onSearchChange={vi.fn()}
      onToggleViewMode={onToggleViewMode}
      onTogglePrivacy={onTogglePrivacy}
      onRefreshAll={onRefreshAll}
      onOpenImport={onOpenImport}
      onImportLocal={vi.fn()}
      onImportAllLocal={vi.fn()}
      onOpenBackupExport={vi.fn()}
      onOpenRecycleBin={vi.fn()}
      onOpenSwitchHistory={vi.fn()}
      onReconcileLocal={vi.fn()}
      onOpenPlatformUsage={onOpenPlatformUsage}
      refreshStrategyBadge="混合"
      onOpenRefreshStrategy={onOpenRefreshStrategy}
      onOpenSettings={vi.fn()}
      {...overrides}
    />,
  );
  return {
    ...utils,
    onChangeSubTab,
    onOpenPlatformUsage,
    onToggleViewMode,
    onTogglePrivacy,
    onRefreshAll,
    onOpenImport,
    onOpenRefreshStrategy,
  };
}

describe("PlatformToolbar left-aligned sub-tabs & overflow actions", () => {
  it("places [账号 | 多开 | 守护] at the far left and removes legacy PlatformScopeTabs", () => {
    const { onChangeSubTab } = renderToolbar({
      rightExtra: <span data-testid="custom-right-extra">CheckinAll</span>,
      afterFilterExtra: <span data-testid="custom-after-filter-extra">CN/Global</span>,
      filterConfig: {
        groups: [],
        allTags: [],
        groupFilters: [],
        tierFilters: [],
        healthFilters: [],
        tagFilters: [],
        sortBy: "manual",
        currentFirst: true,
        presets: [],
        activePresetId: "",
        onToggleGroup: vi.fn(),
        onToggleTier: vi.fn(),
        onToggleHealth: vi.fn(),
        onToggleTag: vi.fn(),
        onSortChange: vi.fn(),
        onToggleCurrentFirst: vi.fn(),
        onSelectPreset: vi.fn(),
        onSavePreset: vi.fn(),
        onDeletePreset: vi.fn(),
        onResetFilters: vi.fn(),
        onOpenGroupManager: vi.fn(),
      },
    });

    // Legacy platform switcher pills must no longer exist
    expect(screen.queryByTestId("ai-tab-all")).toBeNull();
    expect(screen.queryByTestId("ai-platform-overflow-trigger")).toBeNull();

    const leftZone = screen.getByTestId("aihub-toolbar-left");
    const subTabs = within(leftZone).getByTestId("aihub-platform-subtabs");
    expect(leftZone.firstElementChild).toBe(subTabs);

    const filterTrigger = screen.getByTestId("filter-popover-trigger");
    const afterFilterExtra = screen.getByTestId("custom-after-filter-extra");
    const searchTrigger = screen.getByTestId("ai-search-trigger");
    const actionsZone = screen.getByTestId("aihub-toolbar-actions");

    // DOM order strictly guarantees sub-tabs are leftmost, and afterFilterExtra sits between filter and search
    expect(Boolean(subTabs.compareDocumentPosition(filterTrigger) & Node.DOCUMENT_POSITION_FOLLOWING)).toBe(true);
    expect(Boolean(filterTrigger.compareDocumentPosition(afterFilterExtra) & Node.DOCUMENT_POSITION_FOLLOWING)).toBe(true);
    expect(Boolean(afterFilterExtra.compareDocumentPosition(searchTrigger) & Node.DOCUMENT_POSITION_FOLLOWING)).toBe(true);
    expect(Boolean(subTabs.compareDocumentPosition(actionsZone) & Node.DOCUMENT_POSITION_FOLLOWING)).toBe(true);
    expect(screen.getByTestId("custom-right-extra")).toBeTruthy();

    fireEvent.click(within(subTabs).getByTestId("platform-subtab-instances"));
    expect(onChangeSubTab).toHaveBeenCalledWith("instances");
    fireEvent.click(within(subTabs).getByTestId("platform-subtab-automation"));
    expect(onChangeSubTab).toHaveBeenCalledWith("automation");
  });

  it("exposes usage analytics, view toggle, refresh strategy inside more menu, and core actions directly", () => {
    const {
      onOpenPlatformUsage,
      onToggleViewMode,
      onTogglePrivacy,
      onRefreshAll,
      onOpenImport,
      onOpenRefreshStrategy,
    } = renderToolbar();

    fireEvent.click(screen.getByTestId("ai-toggle-privacy"));
    expect(onTogglePrivacy).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByTestId("ai-refresh-all"));
    expect(onRefreshAll).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByTestId("ai-add-account"));
    expect(onOpenImport).toHaveBeenCalledTimes(1);

    expect(screen.queryByTestId("ai-open-usage-codex")).toBeNull();
    fireEvent.click(screen.getByTestId("ai-more-menu"));
    const menu = screen.getByTestId("ai-more-dropdown");
    fireEvent.click(within(menu).getByTestId("ai-open-usage-codex"));
    expect(onOpenPlatformUsage).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByTestId("ai-more-menu"));
    fireEvent.click(within(screen.getByTestId("ai-more-dropdown")).getByTestId("ai-toggle-view"));
    expect(onToggleViewMode).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByTestId("ai-more-menu"));
    fireEvent.click(within(screen.getByTestId("ai-more-dropdown")).getByTestId("ai-open-refresh-strategy"));
    expect(onOpenRefreshStrategy).toHaveBeenCalledTimes(1);
  });
});
