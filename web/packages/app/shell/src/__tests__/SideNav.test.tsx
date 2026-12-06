import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { ShellTestTags, SideNavItemStatus, type MoteSideNavItem } from "../ShellContracts";
import { SideNav } from "../SideNav";

afterEach(() => {
  cleanup();
});

const MAIN_ITEMS: readonly MoteSideNavItem[] = [
  {
    routeId: "ai-overview",
    label: "AI 总览",
    fullLabel: "AI 账号与额度总览",
    status: SideNavItemStatus.Pinned,
    removable: true,
    showDragHandle: true,
  },
];

const SYSTOOLS_ITEM: MoteSideNavItem = {
  routeId: "systools",
  label: "系统工具",
  fullLabel: "系统工具",
  status: SideNavItemStatus.Pinned,
  removable: true,
  showDragHandle: false,
};

describe("SideNav divider and fixed bottom utility section", () => {
  it("renders horizontal divider above [systools, toolbox] and supports removing systools", () => {
    const onRemove = vi.fn();
    const onQuickRemoveRequested = vi.fn();
    const { rerender } = render(
      <SideNav
        items={MAIN_ITEMS}
        bottomItems={[SYSTOOLS_ITEM]}
        selectedRouteId="ai-overview"
        compactSidebar={false}
        quickRemoveRouteId={null}
        onQuickRemoveRequested={onQuickRemoveRequested}
        onQuickRemoveDismissed={vi.fn()}
        onSelect={vi.fn()}
        onRemove={onRemove}
        onMoveItem={vi.fn()}
      />,
    );

    const divider = screen.getByTestId(ShellTestTags.bottomDivider);
    const bottomGroup = screen.getByTestId(ShellTestTags.bottomGroup);
    const mainBtn = screen.getByTestId(ShellTestTags.item("ai-overview"));
    const systoolsBtn = within(bottomGroup).getByTestId(ShellTestTags.item("systools"));
    const toolboxBtn = within(bottomGroup).getByTestId(ShellTestTags.item("toolbox"));

    expect(Boolean(mainBtn.compareDocumentPosition(divider) & Node.DOCUMENT_POSITION_FOLLOWING)).toBe(true);
    expect(Boolean(divider.compareDocumentPosition(bottomGroup) & Node.DOCUMENT_POSITION_FOLLOWING)).toBe(true);
    expect(Boolean(systoolsBtn.compareDocumentPosition(toolboxBtn) & Node.DOCUMENT_POSITION_FOLLOWING)).toBe(true);
    expect(within(systoolsBtn).queryByTestId(ShellTestTags.dragHandle("systools"))).toBeNull();

    fireEvent.contextMenu(systoolsBtn);
    expect(onQuickRemoveRequested).toHaveBeenCalledWith("systools");

    rerender(
      <SideNav
        items={MAIN_ITEMS}
        bottomItems={[SYSTOOLS_ITEM]}
        selectedRouteId="ai-overview"
        compactSidebar={false}
        quickRemoveRouteId="systools"
        onQuickRemoveRequested={onQuickRemoveRequested}
        onQuickRemoveDismissed={vi.fn()}
        onSelect={vi.fn()}
        onRemove={onRemove}
        onMoveItem={vi.fn()}
      />,
    );

    const removeBtn = within(bottomGroup).getByTestId(ShellTestTags.quickRemove("systools"));
    fireEvent.click(removeBtn);
    expect(onRemove).toHaveBeenCalledWith("systools");

    // 移除系统工具后保留分割线且百宝箱仍处于底部区域
    rerender(
      <SideNav
        items={MAIN_ITEMS}
        bottomItems={[]}
        selectedRouteId="ai-overview"
        compactSidebar={false}
        quickRemoveRouteId={null}
        onQuickRemoveRequested={onQuickRemoveRequested}
        onQuickRemoveDismissed={vi.fn()}
        onSelect={vi.fn()}
        onRemove={onRemove}
        onMoveItem={vi.fn()}
      />,
    );
    expect(screen.getByTestId(ShellTestTags.bottomDivider)).toBeTruthy();
    expect(within(screen.getByTestId(ShellTestTags.bottomGroup)).queryByTestId(ShellTestTags.item("systools"))).toBeNull();
    expect(within(screen.getByTestId(ShellTestTags.bottomGroup)).getByTestId(ShellTestTags.item("toolbox"))).toBeTruthy();
  });
});
