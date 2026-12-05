import { describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, within } from "@testing-library/react";
import { AIHubToolbar } from "../AIHubToolbar";

describe("AIHubToolbar", () => {
  it("groups view, privacy, and refresh buttons immediately to the left of the import/add button", () => {
    const onToggleViewMode = vi.fn();
    const onTogglePrivacy = vi.fn();
    const onRefreshAll = vi.fn();
    const onOpenImport = vi.fn();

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
        onSelectPlatform={vi.fn()}
        onSearchChange={vi.fn()}
        onToggleViewMode={onToggleViewMode}
        onTogglePrivacy={onTogglePrivacy}
        onRefreshAll={onRefreshAll}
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

    const actionsGroup = within(toolbar).getByTestId("aihub-toolbar-actions");
    const utilityGroup = within(actionsGroup).getByTestId("aihub-toolbar-utility-actions");
    const addBtn = within(actionsGroup).getByTestId("ai-add-account");
    const moreBtn = within(actionsGroup).getByTestId("ai-more-menu");

    // 视图切换 / 隐私脱敏 / 刷新 应与导入主按钮同属右侧操作组，且紧邻导入按钮左侧
    expect(toolbar.children).toHaveLength(3);
    expect(actionsGroup.contains(utilityGroup)).toBe(true);
    expect(actionsGroup.contains(addBtn)).toBe(true);
    expect(actionsGroup.contains(moreBtn)).toBe(true);
    expect(utilityGroup.nextElementSibling?.contains(addBtn)).toBe(true);
    expect(
      utilityGroup.compareDocumentPosition(addBtn) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();

    fireEvent.click(within(utilityGroup).getByTestId("ai-toggle-view"));
    fireEvent.click(within(utilityGroup).getByTestId("ai-toggle-privacy"));
    fireEvent.click(within(utilityGroup).getByTestId("ai-refresh-all"));
    fireEvent.click(addBtn);

    expect(onToggleViewMode).toHaveBeenCalledTimes(1);
    expect(onTogglePrivacy).toHaveBeenCalledTimes(1);
    expect(onRefreshAll).toHaveBeenCalledTimes(1);
    expect(onOpenImport).toHaveBeenCalledTimes(1);
  });
});
