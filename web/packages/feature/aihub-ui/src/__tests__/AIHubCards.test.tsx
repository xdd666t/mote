import { describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, within } from "@testing-library/react";
import type { AntigravityAccountRecord, CodexAccountRecord, WorkBuddyAccountRecord } from "@mote/domain";
import { AntigravityAccountCard } from "../cards/AntigravityAccountCard";
import { CodexAccountCard } from "../cards/CodexAccountCard";
import { WorkBuddyAccountCard } from "../cards/WorkBuddyAccountCard";
import { AccountDetailDialog } from "../dialogs/AccountDetailDialog";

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
  it("hides inline model capsules, places tags under tier badge, and opens model list from footer icon", () => {
    const onOpenDetail = vi.fn();
    const onOpenModels = vi.fn();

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
        onRefresh={vi.fn()}
        onReauth={vi.fn()}
        onOpenValidation={vi.fn()}
        onEdit={vi.fn()}
        onDelete={vi.fn()}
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
    expect(within(card).getByText("Antigravity").parentElement?.contains(tags)).toBe(true);

    // 底部模型列表图标紧邻详情 (i) 图标左侧
    const modelsBtn = within(card).getByTestId("ag-models-ag-1");
    const detailBtn = within(card).getByLabelText("查看详情");
    expect(modelsBtn.nextElementSibling).toBe(detailBtn);

    fireEvent.click(modelsBtn);
    expect(onOpenModels).toHaveBeenCalledTimes(1);
    fireEvent.click(detailBtn);
    expect(onOpenDetail).toHaveBeenCalledTimes(1);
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
});
