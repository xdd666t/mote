import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { TraeAccountCard } from "../cards/TraeAccountCard";
import { QoderAccountCard } from "../cards/QoderAccountCard";
import { KiroAccountCard } from "../cards/KiroAccountCard";
import { CursorAccountCard } from "../cards/CursorAccountCard";
import { RegionFilterPill } from "../PlatformToolbarControls";
import { AccountDetailDialog } from "../dialogs/AccountDetailDialog";
import {
  filterAndSortCursor,
  filterAndSortKiro,
  filterAndSortQoder,
  filterAndSortTrae,
} from "../accountFilters";
import {
  pickRecommendedCursor,
  pickRecommendedKiro,
  pickRecommendedQoder,
  pickRecommendedTrae,
} from "../accountRecommendations";
import type {
  CursorAccountRecord,
  KiroAccountRecord,
  QoderAccountRecord,
  TraeAccountRecord,
} from "../types";

afterEach(() => {
  cleanup();
});

const baseCriteria = {
  keyword: "",
  groupFilters: [],
  tierFilters: [],
  healthFilters: [],
  tagFilters: [],
  sortBy: "manual" as const,
};

describe("AIHub Four New Platforms (Trae / Qoder / Kiro / Cursor)", () => {
  const traeCN: TraeAccountRecord = {
    id: "tr_cn_1",
    email: "cn@trae.cn",
    nickname: "TraeCNUser",
    variant: "trae_cn",
    planType: "PRO",
    requiresReauth: false,
    priority: 0,
    createdAt: 1,
    lastUsedAt: 1,
    lastRefreshedAt: 1,
    quota: {
      planLabel: "PRO",
      usageModel: "credits",
      usedPercent: 25,
      remainingPercent: 75,
      hasUsage: true,
      creditsUsed: 125,
      creditsLimit: 500,
      creditsRemaining: 375,
      updatedAt: 1,
    },
    checkin: { checkedInToday: false, active: true },
  };

  const traeGlobal: TraeAccountRecord = {
    id: "tr_gl_1",
    email: "intl@trae.ai",
    variant: "trae",
    planType: "PRO",
    requiresReauth: false,
    priority: 1,
    createdAt: 1,
    lastUsedAt: 1,
    lastRefreshedAt: 1,
    quota: {
      planLabel: "PRO",
      usageModel: "usd",
      usedPercent: 40,
      remainingPercent: 60,
      hasUsage: true,
      spentUsd: 8,
      totalUsd: 20,
      updatedAt: 1,
    },
  };

  const qoderCN: QoderAccountRecord = {
    id: "qd_cn_1",
    email: "cn@qoder.cn",
    channel: "qoder_cn",
    planType: "PRO",
    requiresReauth: false,
    priority: 0,
    createdAt: 1,
    lastUsedAt: 1,
    lastRefreshedAt: 1,
    quota: {
      planTag: "PRO",
      isEnterpriseManaged: true,
      userQuota: { used: 20, total: 100, remaining: 80, percentage: 20, present: true },
      addOnQuota: { used: 5, total: 50, remaining: 45, percentage: 10, present: true },
      totalUsagePercent: 20,
      remainingPercent: 80,
      hasUsage: true,
      updatedAt: 1,
    },
    checkin: { checkedInToday: false, active: true },
  };

  const qoderGlobal: QoderAccountRecord = {
    id: "qd_gl_1",
    email: "intl@qoder.com",
    channel: "qoder",
    planType: "FREE",
    requiresReauth: false,
    priority: 1,
    createdAt: 1,
    lastUsedAt: 1,
    lastRefreshedAt: 1,
    quota: {
      planTag: "FREE",
      userQuota: { used: 10, total: 100, remaining: 90, percentage: 10, present: true },
      addOnQuota: { used: 0, total: 0, remaining: 0, percentage: 0, present: false },
      totalUsagePercent: 10,
      remainingPercent: 90,
      hasUsage: true,
      updatedAt: 1,
    },
  };

  const kiroGood: KiroAccountRecord = {
    id: "kr_1",
    email: "dev@kiro.dev",
    loginProvider: "BuilderId",
    authMethod: "IdC",
    idcRegion: "us-east-1",
    isBanned: false,
    requiresReauth: false,
    priority: 0,
    createdAt: 1,
    lastUsedAt: 1,
    lastRefreshedAt: 1,
    quota: {
      planName: "KIRO PRO",
      creditsTotal: 500,
      creditsUsed: 100,
      creditsRemaining: 400,
      remainingPercent: 80,
      hasCredits: true,
      hasBonus: true,
      bonusTotal: 50,
      bonusUsed: 10,
      bonusRemaining: 40,
      bonusExpireDays: 14,
      updatedAt: 1,
    },
  };

  const kiroBanned: KiroAccountRecord = {
    ...kiroGood,
    id: "kr_banned",
    email: "suspended@kiro.dev",
    isBanned: true,
    statusReason: "TemporarilySuspended",
  };

  const cursorAcc: CursorAccountRecord = {
    id: "cur_1",
    email: "pro@cursor.sh",
    membershipType: "pro_plus",
    isBanned: false,
    requiresReauth: false,
    priority: 0,
    createdAt: 1,
    lastUsedAt: 1,
    lastRefreshedAt: 1,
    quota: {
      planLabel: "PRO+",
      planBadge: "PRO_PLUS",
      allowancePeriod: "monthly",
      unifiedBilling: true,
      usedPercent: 30,
      remainingPercent: 70,
      hasUsage: true,
      autoPercentUsed: 25,
      apiPercentUsed: 12,
      planUsedCents: 600,
      planLimitCents: 2000,
      onDemandUsedCents: 150,
      onDemandLimitCents: 5000,
      credits: { balanceCents: 1550 },
      sandUsage: { percentUsed: 10, stale: false },
      updatedAt: 1,
    },
  };

  it("renders TraeAccountCard with CN check-in button and hides check-in for Global variant", () => {
    const onCheckin = vi.fn();
    const { rerender } = render(
      <TraeAccountCard
        account={traeCN}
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
        onEdit={vi.fn()}
        onDelete={vi.fn()}
      />,
    );
    expect(screen.queryByTestId("trae-checkin-tr_cn_1")).toBeNull();
    fireEvent.click(screen.getByTestId("trae-more-tr_cn_1"));
    const btn = screen.getByTestId("trae-checkin-tr_cn_1");
    fireEvent.click(btn);
    expect(onCheckin).toHaveBeenCalledTimes(1);

    rerender(
      <TraeAccountCard
        account={traeGlobal}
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
        onCheckin={onCheckin}
        onReauth={vi.fn()}
        onEdit={vi.fn()}
        onDelete={vi.fn()}
      />,
    );
    fireEvent.click(screen.getByTestId("trae-more-tr_gl_1"));
    expect(screen.queryByTestId("trae-checkin-tr_gl_1")).toBeNull();
  });

  it("renders QoderAccountCard CN check-in, KiroAccountCard banned banner, and CursorAccountCard wallet balance", () => {
    const onQoderCheckin = vi.fn();
    render(
      <div>
        <QoderAccountCard
          account={qoderCN}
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
          onCheckin={onQoderCheckin}
          onReauth={vi.fn()}
          onEdit={vi.fn()}
          onDelete={vi.fn()}
        />
        <KiroAccountCard
          account={kiroBanned}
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
        <CursorAccountCard
          account={cursorAcc}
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
          onSwitch={vi.fn()}
          onRefresh={vi.fn()}
          onReauth={vi.fn()}
          onEdit={vi.fn()}
          onDelete={vi.fn()}
        />
      </div>,
    );

    expect(screen.queryByTestId("qoder-checkin-qd_cn_1")).toBeNull();
    fireEvent.click(screen.getByTestId("qoder-more-qd_cn_1"));
    fireEvent.click(screen.getByTestId("qoder-checkin-qd_cn_1"));
    expect(onQoderCheckin).toHaveBeenCalledTimes(1);
    expect(screen.getByTestId("kiro-banned-kr_banned").textContent).toContain("TemporarilySuspended");
    expect(screen.getByTestId("cursor-wallet-cur_1").textContent).toContain("$15.50");
  });

  it("filters Trae/Qoder by region pill and skips banned accounts in recommendations", () => {
    expect(filterAndSortTrae([traeCN, traeGlobal], { ...baseCriteria, regionFilter: "cn" }).map((a) => a.id)).toEqual(["tr_cn_1"]);
    expect(filterAndSortTrae([traeCN, traeGlobal], { ...baseCriteria, regionFilter: "global" }).map((a) => a.id)).toEqual(["tr_gl_1"]);
    expect(filterAndSortQoder([qoderCN, qoderGlobal], { ...baseCriteria, regionFilter: "cn" }).map((a) => a.id)).toEqual(["qd_cn_1"]);
    expect(filterAndSortQoder([qoderCN, qoderGlobal], { ...baseCriteria, regionFilter: "global" }).map((a) => a.id)).toEqual(["qd_gl_1"]);
    expect(filterAndSortKiro([kiroGood, kiroBanned], { ...baseCriteria, healthFilters: ["healthy"] }).map((a) => a.id)).toEqual(["kr_1"]);
    expect(filterAndSortCursor([cursorAcc], { ...baseCriteria, keyword: "pro@cursor" }).map((a) => a.id)).toEqual(["cur_1"]);

    expect(pickRecommendedTrae([traeCN, traeGlobal], "tr_gl_1")?.account.id).toBe("tr_cn_1");
    expect(pickRecommendedQoder([qoderCN, qoderGlobal], "qd_cn_1")?.account.id).toBe("qd_gl_1");
    expect(pickRecommendedKiro([kiroBanned], undefined)).toBeNull();
    expect(pickRecommendedKiro([kiroGood, kiroBanned], undefined)?.account.id).toBe("kr_1");
    expect(pickRecommendedCursor([cursorAcc], undefined)?.reason).toContain("$15.50");

    const onChange = vi.fn();
    render(<RegionFilterPill context={{ value: "all", cnCount: 2, globalCount: 1, onChange }} />);
    fireEvent.click(screen.getByTestId("region-filter-cn"));
    expect(onChange).toHaveBeenCalledWith("cn");
  });

  it("renders AccountDetailDialog for Cursor wallet & Kiro banned accounts", () => {
    render(
      <AccountDetailDialog
        detail={{ platform: "cursor", record: cursorAcc }}
        privacyMode={false}
        nowMs={1000}
        onClose={vi.fn()}
        onCopyText={vi.fn()}
        onOpenExternal={vi.fn()}
        onOpenEdit={vi.fn()}
      />,
    );
    expect(screen.getByText("Cursor 订阅与计费钱包详情")).toBeTruthy();
    expect(screen.getByText(/\$15\.50/)).toBeTruthy();
  });
});
