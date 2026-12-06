import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AccountFilterPopover } from "../AccountFilterPopover";
import { BatchActionBar } from "../BatchActionBar";
import { TagSelector } from "@mote/aihub-core";
import { collectScopedCategoryCounts, collectScopedTags } from "@mote/aihub-core";
import { AccountMetaDialog } from "../dialogs/AccountMetaDialog";
import { TagManagerDialog } from "../dialogs/TagManagerDialog";
import type { AccountTag, AntigravityAccountRecord } from "@mote/aihub-core";

afterEach(() => {
  cleanup();
});

describe("AIHub first-class tag system", () => {
  it("collectScopedTags & collectScopedCategoryCounts include zero-usage registered tags and compute exact counts", () => {
    const registered: AccountTag[] = [
      { id: "tag_1", platform: "antigravity", name: "主力", order: 0, createdAt: 1 },
      { id: "tag_2", platform: "antigravity", name: "备用", order: 1, createdAt: 2 },
      { id: "tag_3", platform: "codex", name: "团队", order: 0, createdAt: 3 },
    ];
    const agAccounts: AntigravityAccountRecord[] = [
      {
        id: "ag-1",
        email: "a1@gmail.com",
        isGcpTos: false,
        pendingOAuth: false,
        disabled: false,
        requiresReauth: false,
        tags: ["主力"],
        priority: 0,
        createdAt: 1,
        lastUsedAt: 1,
        lastRefreshedAt: 1,
      },
    ];

    expect(collectScopedTags("antigravity", [], agAccounts, [], registered)).toEqual(["主力", "备用"]);
    const counts = collectScopedCategoryCounts("antigravity", [], agAccounts, [], registered);
    expect(counts.tagCounts).toEqual({ 主力: 1, 备用: 0 });
  });

  it("TagSelector toggles existing chips and creates new tags without comma splitting", async () => {
    const onChangeSelected = vi.fn();
    const onCreateTag = vi.fn(async (name: string) => name);

    render(
      <TagSelector
        availableTags={["付费", "主力"]}
        selectedTags={["付费"]}
        onChangeSelected={onChangeSelected}
        onCreateTag={onCreateTag}
      />,
    );

    fireEvent.click(screen.getByTestId("tag-selector-chip-主力"));
    expect(onChangeSelected).toHaveBeenCalledWith(["付费", "主力"]);

    const input = screen.getByTestId("tag-selector-new-input");
    fireEvent.change(input, { target: { value: "#备用测试" } });
    fireEvent.keyDown(input, { key: "Enter" });

    await waitFor(() => {
      expect(onCreateTag).toHaveBeenCalledWith("备用测试");
      expect(onChangeSelected).toHaveBeenCalledWith(["付费", "备用测试"]);
    });
  });

  it("TagManagerDialog supports creating, renaming, instant delete for unused tags, and confirmation for in-use tags", async () => {
    const onUpsertTag = vi.fn(async (_p, name: string) => name);
    const onDeleteTag = vi.fn(async () => {});
    const tags: AccountTag[] = [
      { id: "tag_paid", platform: "antigravity", name: "付费", order: 0, createdAt: 1 },
      { id: "tag_idle", platform: "antigravity", name: "闲置", order: 1, createdAt: 2 },
    ];

    render(
      <TagManagerDialog
        open={true}
        initialPlatform="antigravity"
        tags={tags}
        tagUsageCountsByPlatform={{
          codex: {},
          antigravity: { 付费: 3, 闲置: 0 },
          workbuddy: {},
          trae: {},
          qoder: {},
          kiro: {},
          cursor: {},
        }}
        onClose={vi.fn()}
        onUpsertTag={onUpsertTag}
        onDeleteTag={onDeleteTag}
      />,
    );

    expect(screen.getByTestId("tag-manager-count-tag_paid").textContent).toBe("3 个账号");
    expect(screen.getByTestId("tag-manager-count-tag_idle").textContent).toBe("未使用");

    // 创建新标签
    fireEvent.change(screen.getByTestId("tag-manager-create-input"), { target: { value: "新主力" } });
    fireEvent.click(screen.getByTestId("tag-manager-create-btn"));
    await waitFor(() => expect(onUpsertTag).toHaveBeenCalledWith("antigravity", "新主力"));

    // 未使用标签直接删除
    fireEvent.click(screen.getByTestId("tag-manager-delete-tag_idle"));
    await waitFor(() => expect(onDeleteTag).toHaveBeenCalledWith("tag_idle"));

    // 使用中标签需行内二次确认
    fireEvent.click(screen.getByTestId("tag-manager-delete-tag_paid"));
    expect(onDeleteTag).toHaveBeenCalledTimes(1);
    expect(screen.getByTestId("tag-manager-delete-confirm-tag_paid").textContent).toContain("3 个账号");
    fireEvent.click(screen.getByTestId("tag-manager-delete-yes-tag_paid"));
    await waitFor(() => expect(onDeleteTag).toHaveBeenCalledWith("tag_paid"));
  });

  it("AccountMetaDialog and BatchActionBar use chip pickers instead of comma-separated inputs", async () => {
    const onSaveMeta = vi.fn(async () => true);
    const onCreateTag = vi.fn(async (_p, name: string) => name);

    render(
      <AccountMetaDialog
        target={{ platform: "antigravity", id: "ag-1", label: "a@gmail.com", notes: "", tags: ["付费"], groupId: "" }}
        groups={[]}
        tags={[
          { id: "t1", platform: "antigravity", name: "付费", order: 0, createdAt: 1 },
          { id: "t2", platform: "antigravity", name: "主力", order: 1, createdAt: 2 },
        ]}
        onClose={vi.fn()}
        onSaveMeta={onSaveMeta}
        onSaveCodexApiKey={vi.fn(async () => true)}
        onCreateTag={onCreateTag}
      />,
    );

    expect(screen.queryByPlaceholderText(/逗号分隔/)).toBeNull();
    fireEvent.click(screen.getByTestId("meta-tag-selector-chip-主力"));
    fireEvent.click(screen.getByRole("button", { name: "保存" }));
    await waitFor(() => expect(onSaveMeta).toHaveBeenCalledWith("", ["付费", "主力"], ""));

    cleanup();

    const onBatchUpdateTags = vi.fn();
    render(
      <BatchActionBar
        selectedCount={2}
        totalVisibleCount={5}
        singlePlatform="antigravity"
        groups={[]}
        availableTags={["付费", "主力"]}
        busy={false}
        onSelectAllVisible={vi.fn()}
        onClearSelection={vi.fn()}
        onBatchRefresh={vi.fn()}
        onBatchUpdateTags={onBatchUpdateTags}
        onBatchAssignGroup={vi.fn()}
        onBatchExport={vi.fn()}
        onBatchDelete={vi.fn()}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: "批量标签" }));
    expect(screen.queryByPlaceholderText(/逗号分隔/)).toBeNull();
    fireEvent.click(screen.getByTestId("batch-tag-selector-chip-主力"));
    fireEvent.click(screen.getByTestId("batch-tag-apply"));
    expect(onBatchUpdateTags).toHaveBeenCalledWith("add", ["主力"]);
  });

  it("AccountFilterPopover displays tag counts and tag manager entry", () => {
    const onOpenTagManager = vi.fn();
    render(
      <AccountFilterPopover
        activePlatform="antigravity"
        groups={[]}
        allTags={["付费", "备用"]}
        tagCounts={{ 付费: 4, 备用: 0 }}
        groupFilters={[]}
        tierFilters={[]}
        healthFilters={[]}
        tagFilters={[]}
        onToggleGroup={vi.fn()}
        onToggleTier={vi.fn()}
        onToggleHealth={vi.fn()}
        onToggleTag={vi.fn()}
        onResetFilters={vi.fn()}
        onOpenGroupManager={vi.fn()}
        onOpenTagManager={onOpenTagManager}
      />,
    );

    fireEvent.click(screen.getByTestId("filter-popover-trigger"));
    const panel = screen.getByTestId("filter-popover-panel");
    expect(within(panel).getByTestId("filter-tag-付费-count").textContent).toBe("4");
    expect(within(panel).getByTestId("filter-tag-备用-count").textContent).toBe("0");
    fireEvent.click(within(panel).getByTestId("popover-open-tag-manager"));
    expect(onOpenTagManager).toHaveBeenCalledTimes(1);
  });
});
