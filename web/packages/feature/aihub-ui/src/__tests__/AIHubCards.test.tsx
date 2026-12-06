import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import type { AntigravityAccountRecord, CodexAccountRecord, WorkBuddyAccountRecord } from "../types";
import { CompactAccountGrid } from "../CompactAccountGrid";
import { CompactAccountTable, buildUnifiedTableRows } from "../CompactAccountTable";
import { ActiveWorkBuddySummary } from "../DashboardOverviewActiveBodies";
import { AntigravityAccountCard } from "../cards/AntigravityAccountCard";
import { CodexAccountCard } from "../cards/CodexAccountCard";
import { WorkBuddyAccountCard } from "../cards/WorkBuddyAccountCard";
import { AccountDetailDialog } from "../dialogs/AccountDetailDialog";

afterEach(() => {
  cleanup();
});

const agAccount: AntigravityAccountRecord = {
  id: "ag-1",
  email: "xdd666a@outlook.com",
  isGcpTos: false,
  tags: ["付费"],
  hasRefreshToken: true,
  quota: {
    subscriptionTier: "ULTRA LITE",
    isGcpTos: false,
    isForbidden: false,
    stale: false,
    buckets: [
      { key: "gemini:5h", group: "gemini", period: "5h", label: "Gemini · 5h", percentage: 92, exhausted: false },
    ],
    models: [
      { name: "claude-opus-4-5-thinking", displayName: "Claude Opus 4.5 (High)", percentage: 100 },
      { name: "claude-opus-4-5-low", displayName: "Claude Opus 4.5 (Low)", percentage: 100 },
      { name: "claude-opus-4-5-med", displayName: "Claude Opus 4.5 (Med)", percentage: 100 },
      { name: "gemini-3-flash", displayName: "Gemini 3 Flash", percentage: 100 },
    ],
    updatedAt: 1,
  },
  requiresReauth: false,
  priority: 0,
  createdAt: 1,
  lastUsedAt: 1,
  lastRefreshedAt: 1,
};

const codexAccount: CodexAccountRecord = {
  id: "cx-1",
  email: "dev@openai.com",
  authMode: "oauth",
  planType: "pro",
  tags: ["主力"],
  requiresReauth: false,
  priority: 0,
  createdAt: 1,
  lastUsedAt: 1,
  lastRefreshedAt: 1,
};

const wbAccount: WorkBuddyAccountRecord = {
  id: "wb-1",
  email: "wb@qq.com",
  nickname: "大橘",
  tags: ["自动签到"],
  requiresReauth: false,
  priority: 0,
  createdAt: 1,
  lastUsedAt: 1,
  lastRefreshedAt: 1,
};

describe("AIHub account cards & model list entry", () => {
  it("hides inline model capsules, places tags under tier badge, exposes export/refresh, and collapses secondary actions into overflow menu", () => {
    const onOpenDetail = vi.fn();
    const onOpenModels = vi.fn();
    const onExport = vi.fn();
    const onRefresh = vi.fn();
    const onEdit = vi.fn();
    const onDelete = vi.fn();

    render(
      <AntigravityAccountCard
        account={agAccount}
        groupName="个人"
        isActive={false}
        selected={false}
        isRefreshing={false}
        isSwitching={false}
        privacyMode={false}
        sortable={false}
        nowMs={1000}
        onToggleSelect={vi.fn()}
        onCopyIdentity={vi.fn()}
        onOpenDetail={onOpenDetail}
        onOpenModels={onOpenModels}
        onSwitch={vi.fn()}
        onRefresh={onRefresh}
        onReauth={vi.fn()}
        onOpenValidation={vi.fn()}
        onExport={onExport}
        onEdit={onEdit}
        onDelete={onDelete}
      />,
    );

    const card = screen.getByTestId("ag-card-ag-1");

    // 卡片主体不再展示一堆模型胶囊与 +N 模型按钮
    expect(within(card).queryByText("Claude Opus 4.5 (High)")).toBeNull();
    expect(within(card).queryByText(/\+\d+\s*模型/)).toBeNull();

    // 分组与标签收拢到头部等级下方、与平台副标题同排
    const tags = within(card).getByTestId("account-card-tags");
    expect(within(tags).getByText("个人")).toBeTruthy();
    expect(within(tags).getByText("#付费")).toBeTruthy();
    expect(within(card).getByText("5X ULTRA")).toBeTruthy();
    expect(tags.parentElement?.previousElementSibling?.textContent).toContain("5X ULTRA");

    // 底栏外露：导出 -> 刷新 -> 编辑 -> 更多(···)；详情 / 模型列表 / 删除收进更多菜单
    const exportBtn = within(card).getByTestId("ag-export-ag-1");
    const refreshBtn = within(card).getByLabelText("刷新配额");
    const editBtn = within(card).getByLabelText("编辑备注与标签");
    const moreBtn = within(card).getByTestId("ag-more-ag-1");
    expect(exportBtn.nextElementSibling).toBe(refreshBtn);
    expect(refreshBtn.nextElementSibling).toBe(editBtn);
    expect(editBtn.nextElementSibling?.contains(moreBtn)).toBe(true);
    expect(within(card).queryByTestId("ag-models-ag-1")).toBeNull();
    expect(within(card).queryByLabelText("查看详情")).toBeNull();
    expect(within(card).queryByLabelText("移入回收站")).toBeNull();

    fireEvent.click(exportBtn);
    expect(onExport).toHaveBeenCalledTimes(1);
    fireEvent.click(refreshBtn);
    expect(onRefresh).toHaveBeenCalledTimes(1);
    fireEvent.click(editBtn);
    expect(onEdit).toHaveBeenCalledTimes(1);

    fireEvent.click(moreBtn);
    expect(screen.queryByRole("menuitem", { name: "编辑备注与标签" })).toBeNull();
    fireEvent.click(screen.getByTestId("ag-models-ag-1"));
    expect(onOpenModels).toHaveBeenCalledTimes(1);

    fireEvent.click(moreBtn);
    fireEvent.click(screen.getByRole("menuitem", { name: "查看详情" }));
    expect(onOpenDetail).toHaveBeenCalledTimes(1);

    fireEvent.click(moreBtn);
    fireEvent.click(screen.getByRole("menuitem", { name: "移入回收站" }));
    expect(onDelete).toHaveBeenCalledTimes(1);
  });

  it("removes streak days from WorkBuddy card and overview, and moves checkin/detail/edit/delete into overflow menu", () => {
    const onCheckin = vi.fn();
    const onExport = vi.fn();
    const wbCheckedIn: WorkBuddyAccountRecord = {
      ...wbAccount,
      checkin: { checkedInToday: true, active: true, streakDays: 67 },
    };

    render(
      <div>
        <WorkBuddyAccountCard
          account={wbCheckedIn}
          isActive={true}
          selected={false}
          isRefreshing={false}
          isSwitching={false}
          isCheckingIn={false}
          privacyMode={false}
          sortable={false}
          nowMs={1000}
          onToggleSelect={vi.fn()}
          onCopyIdentity={vi.fn()}
          onOpenDetail={vi.fn()}
          onSwitch={vi.fn()}
          onRefresh={vi.fn()}
          onCheckin={onCheckin}
          onReauth={vi.fn()}
          onExport={onExport}
          onEdit={vi.fn()}
          onDelete={vi.fn()}
        />
        <ActiveWorkBuddySummary account={wbCheckedIn} privacyMode={false} />
      </div>,
    );

    const wbCard = screen.getByTestId("wb-card-wb-1");
    expect(wbCard.textContent).not.toContain("67天");
    expect(wbCard.textContent).not.toContain("已签");
    expect(screen.queryByText(/67天/)).toBeNull();
    expect(screen.getByText("今日已签")).toBeTruthy();

    fireEvent.click(within(wbCard).getByTestId("wb-export-wb-1"));
    expect(onExport).toHaveBeenCalledTimes(1);

    const moreBtn = within(wbCard).getByTestId("wb-more-wb-1");
    fireEvent.click(moreBtn);
    const checkinItem = screen.getByTestId("wb-checkin-wb-1");
    expect(checkinItem.textContent).toContain("每日签到");
    expect(checkinItem.textContent).toContain("已签");
    expect(checkinItem.textContent).not.toContain("67");
    fireEvent.click(checkinItem);
    expect(onCheckin).toHaveBeenCalledTimes(1);
  });

  it("aligns group and tag pills with platform subtitle in Codex and WorkBuddy cards", () => {
    render(
      <div>
        <CodexAccountCard
          account={codexAccount}
          groupName="工作"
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
          onSwitch={vi.fn()}
          onRefresh={vi.fn()}
          onReauth={vi.fn()}
          onEdit={vi.fn()}
          onDelete={vi.fn()}
        />
        <WorkBuddyAccountCard
          account={wbAccount}
          groupName="日常"
          isActive={false}
          selected={false}
          isRefreshing={false}
          isSwitching={false}
          isCheckingIn={false}
          privacyMode={false}
          sortable={false}
          nowMs={1000}
          onToggleSelect={vi.fn()}
          onCopyIdentity={vi.fn()}
          onOpenDetail={vi.fn()}
          onSwitch={vi.fn()}
          onRefresh={vi.fn()}
          onCheckin={vi.fn()}
          onReauth={vi.fn()}
          onEdit={vi.fn()}
          onDelete={vi.fn()}
        />
      </div>,
    );

    const cxCard = screen.getByTestId("codex-card-cx-1");
    const cxTags = within(cxCard).getByTestId("account-card-tags");
    expect(within(cxTags).getByText("工作")).toBeTruthy();
    expect(within(cxTags).getByText("#主力")).toBeTruthy();
    expect(within(cxCard).getByText(/Codex/).parentElement?.contains(cxTags)).toBe(true);

    const wbCard = screen.getByTestId("wb-card-wb-1");
    const wbTags = within(wbCard).getByTestId("account-card-tags");
    expect(within(wbTags).getByText("日常")).toBeTruthy();
    expect(within(wbTags).getByText("#自动签到")).toBeTruthy();
    expect(within(wbCard).getByText("WorkBuddy 国内版").parentElement?.contains(wbTags)).toBe(true);
  });

  it("supports models-only mode and full detail mode in AccountDetailDialog", () => {
    const { rerender } = render(
      <AccountDetailDialog
        detail={{ platform: "antigravity", record: agAccount }}
        section="models"
        privacyMode={false}
        nowMs={1000}
        onClose={vi.fn()}
        onCopyText={vi.fn()}
        onOpenExternal={vi.fn()}
        onOpenEdit={vi.fn()}
      />,
    );

    expect(screen.getByText("Antigravity 模型配额列表")).toBeTruthy();
    expect(screen.getByText("Claude Opus 4.5 (High)")).toBeTruthy();
    expect(screen.queryByText("GCP Project ID")).toBeNull();

    rerender(
      <AccountDetailDialog
        detail={{ platform: "antigravity", record: agAccount }}
        section="all"
        privacyMode={false}
        nowMs={1000}
        onClose={vi.fn()}
        onCopyText={vi.fn()}
        onOpenExternal={vi.fn()}
        onOpenEdit={vi.fn()}
      />,
    );

    expect(screen.getByText("Antigravity 全量模型与配额详情")).toBeTruthy();
    expect(screen.getByText("GCP Terms of Service")).toBeTruthy();
    expect(screen.getByText("Claude Opus 4.5 (High)")).toBeTruthy();
  });

  it("allows re-switching and restarting active accounts across cards, compact grid, and table", () => {
    const onSwitchCodexActive = vi.fn();
    const onSwitchCodexIdle = vi.fn();
    const onSwitchAG = vi.fn();
    const onSwitchWB = vi.fn();
    const onOpenLaunch = vi.fn();
    const codexIdle: CodexAccountRecord = { ...codexAccount, id: "cx-2", email: "spare@openai.com" };

    render(
      <div>
        <CodexAccountCard
          account={codexAccount}
          isActive={true}
          selected={false}
          isRefreshing={false}
          isSwitching={false}
          privacyMode={false}
          sortable={false}
          nowMs={1000}
          onToggleSelect={vi.fn()}
          onCopyIdentity={vi.fn()}
          onOpenDetail={vi.fn()}
          onSwitch={onSwitchCodexActive}
          onOpenLaunchOptions={onOpenLaunch}
          onRefresh={vi.fn()}
          onReauth={vi.fn()}
          onEdit={vi.fn()}
          onDelete={vi.fn()}
        />
        <CodexAccountCard
          account={codexIdle}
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
          onSwitch={onSwitchCodexIdle}
          onRefresh={vi.fn()}
          onReauth={vi.fn()}
          onEdit={vi.fn()}
          onDelete={vi.fn()}
        />
        <AntigravityAccountCard
          account={agAccount}
          isActive={true}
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
          onSwitch={onSwitchAG}
          onRefresh={vi.fn()}
          onReauth={vi.fn()}
          onOpenValidation={vi.fn()}
          onEdit={vi.fn()}
          onDelete={vi.fn()}
        />
        <WorkBuddyAccountCard
          account={wbAccount}
          isActive={true}
          selected={false}
          isRefreshing={false}
          isSwitching={false}
          isCheckingIn={false}
          privacyMode={false}
          restartOnSwitch={false}
          sortable={false}
          nowMs={1000}
          onToggleSelect={vi.fn()}
          onCopyIdentity={vi.fn()}
          onOpenDetail={vi.fn()}
          onSwitch={onSwitchWB}
          onRefresh={vi.fn()}
          onCheckin={vi.fn()}
          onReauth={vi.fn()}
          onEdit={vi.fn()}
          onDelete={vi.fn()}
        />
      </div>,
    );

    const activeCxBtn = within(screen.getByTestId("codex-card-cx-1")).getByRole("button", { name: "切号" }) as HTMLButtonElement;
    expect(activeCxBtn.disabled).toBe(false);
    expect(activeCxBtn.title).toBe("当前已是此账号，点击可再次切号并重启客户端");
    fireEvent.click(activeCxBtn);
    expect(onSwitchCodexActive).toHaveBeenCalledTimes(1);

    const activeCxLaunchBtn = within(screen.getByTestId("codex-card-cx-1")).getByRole("button", { name: "切号与启动选项" }) as HTMLButtonElement;
    expect(activeCxLaunchBtn.disabled).toBe(false);
    fireEvent.click(activeCxLaunchBtn);
    expect(onOpenLaunch).toHaveBeenCalledTimes(1);

    const idleCxBtn = within(screen.getByTestId("codex-card-cx-2")).getByRole("button", { name: "切号" }) as HTMLButtonElement;
    expect(idleCxBtn.disabled).toBe(false);
    fireEvent.click(idleCxBtn);
    expect(onSwitchCodexIdle).toHaveBeenCalledTimes(1);

    const activeAgBtn = within(screen.getByTestId("ag-card-ag-1")).getByRole("button", { name: "切号" }) as HTMLButtonElement;
    expect(activeAgBtn.disabled).toBe(false);
    expect(activeAgBtn.title).toBe("当前已是此账号，点击可再次切号并重启客户端");
    fireEvent.click(activeAgBtn);
    expect(onSwitchAG).toHaveBeenCalledTimes(1);

    const activeWbBtn = within(screen.getByTestId("wb-card-wb-1")).getByRole("button", { name: "切号" }) as HTMLButtonElement;
    expect(activeWbBtn.disabled).toBe(false);
    expect(activeWbBtn.title).toBe("当前已是此账号，点击可重新写入凭据");
    fireEvent.click(activeWbBtn);
    expect(onSwitchWB).toHaveBeenCalledTimes(1);

    cleanup();

    const onGridSwitch = vi.fn();
    render(
      <CompactAccountGrid
        singlePlatform="codex"
        codexAccounts={[codexAccount, codexIdle]}
        antigravityAccounts={[]}
        workBuddyAccounts={[]}
        activeIds={{ codex: "cx-1" }}
        selectedKeys={new Set()}
        busyRefreshKey={null}
        busySwitchKey={null}
        busyCheckinId={null}
        privacyMode={false}
        nowMs={1000}
        onToggleSelect={vi.fn()}
        onCopyIdentity={vi.fn()}
        onOpenDetail={vi.fn()}
        onSwitch={onGridSwitch}
        onOpenLaunchOptions={vi.fn()}
        onRefresh={vi.fn()}
        onCheckin={vi.fn()}
      />,
    );

    const gridActiveBtn = within(screen.getByTestId("compact-card-codex-cx-1")).getByRole("button", { name: "切号" }) as HTMLButtonElement;
    expect(gridActiveBtn.disabled).toBe(false);
    expect(gridActiveBtn.title).toBe("当前已是此账号，点击可再次切号并重启客户端");
    fireEvent.click(gridActiveBtn);
    expect(onGridSwitch).toHaveBeenCalledWith("codex", "cx-1");

    const gridIdleBtn = within(screen.getByTestId("compact-card-codex-cx-2")).getByRole("button", { name: "切号" }) as HTMLButtonElement;
    expect(gridIdleBtn.disabled).toBe(false);
    fireEvent.click(gridIdleBtn);
    expect(onGridSwitch).toHaveBeenCalledWith("codex", "cx-2");

    cleanup();

    const onTableSwitch = vi.fn();
    const rows = buildUnifiedTableRows([codexAccount, codexIdle], [], [], { codex: "cx-1" }, false);
    render(
      <CompactAccountTable
        singlePlatform="codex"
        rows={rows}
        selectedKeys={new Set()}
        busyRefreshKey={null}
        busySwitchKey={null}
        busyCheckinId={null}
        onToggleSelect={vi.fn()}
        onToggleSelectAll={vi.fn()}
        onCopyIdentity={vi.fn()}
        onOpenDetail={vi.fn()}
        onSwitch={onTableSwitch}
        onRefresh={vi.fn()}
        onCheckin={vi.fn()}
        onDelete={vi.fn()}
      />,
    );

    const tableButtons = screen.getAllByRole("button", { name: "切号" }) as HTMLButtonElement[];
    expect(tableButtons).toHaveLength(2);
    expect(tableButtons[0]!.disabled).toBe(false);
    expect(tableButtons[0]!.title).toBe("当前已是此账号，点击可再次切号并重启客户端");
    expect(tableButtons[1]!.disabled).toBe(false);
    fireEvent.click(tableButtons[0]!);
    fireEvent.click(tableButtons[1]!);
    expect(onTableSwitch).toHaveBeenCalledTimes(2);
    expect(onTableSwitch).toHaveBeenNthCalledWith(1, "codex", "cx-1");
    expect(onTableSwitch).toHaveBeenNthCalledWith(2, "codex", "cx-2");
  });
});
