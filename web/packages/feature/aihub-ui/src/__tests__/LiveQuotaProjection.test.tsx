import { describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import {
  formatLiveQuotaTooltip,
  getEffectiveAntigravityQuota,
  getEffectiveCodexQuota,
} from "../quotaEffective";
import { AntigravityAccountCard } from "../cards/AntigravityAccountCard";
import { CodexAccountCard } from "../cards/CodexAccountCard";
import { QuotaRefreshStrategyDialog } from "../dialogs/QuotaRefreshStrategyDialog";
import { DefaultAIHubSettings, type AntigravityAccountRecord, type CodexAccountRecord, type LiveQuotaWindowMeta } from "../types";

const sampleLive: LiveQuotaWindowMeta = {
  projected: true,
  anchorPercentage: 80,
  anchorFraction: 0.8,
  anchorAtMs: Date.UTC(2026, 11, 6, 6, 20, 0),
  estimatedDropPct: 10.0,
  deltaCostUsd: 3.0,
  deltaRequests: 4,
  budgetUsd: 30,
  budgetSource: "calibrated",
  budgetConfidence: "high",
  lastReconciledAtMs: Date.UTC(2026, 11, 6, 6, 20, 0),
  lastCorrectionDeltaPct: -12.5,
  lastReconcileKind: "remote_gap",
};

describe("LiveQuotaProjection frontend behavior", () => {
  it("preserves post-reset live deducted percentage instead of snapping back to 100%", () => {
    const nowMs = Date.UTC(2026, 11, 6, 8, 0, 0);
    const resetAt = nowMs - 10 * 60_000;
    const postResetLive: LiveQuotaWindowMeta = {
      ...sampleLive,
      anchorPercentage: 100,
      anchorFraction: 1.0,
      anchorAtMs: resetAt,
      anchorFromReset: true,
      estimatedDropPct: 6.0,
      deltaCostUsd: 1.8,
      deltaRequests: 3,
    };

    const agEff = getEffectiveAntigravityQuota(
      [
        {
          key: "gemini:5h",
          group: "gemini",
          period: "5h",
          label: "Gemini · 5h",
          percentage: 94,
          remainingFraction: 0.94,
          resetAt,
          exhausted: false,
          live: postResetLive,
        },
      ],
      nowMs,
    );
    expect(agEff.buckets[0]?.effective.percentage).toBe(94);
    expect(agEff.buckets[0]?.effective.resetLabel).toContain("新周期估算");

    const cdxEff = getEffectiveCodexQuota(
      {
        hourlyPresent: true,
        hourlyPercentage: 94,
        hourlyResetAt: resetAt,
        hourlyLive: postResetLive,
        weeklyPresent: false,
        weeklyPercentage: 100,
        updatedAt: resetAt - 3600_000,
      },
      nowMs,
    );
    expect(cdxEff?.hourly?.percentage).toBe(94);
    expect(cdxEff?.hourly?.resetLabel).toContain("新周期估算");
  });

  it("formats Chinese tooltip with remote anchor, local deduction, floor clamp, and remote_gap reconciliation", () => {
    const tip = formatLiveQuotaTooltip({ ...sampleLive, floorClamped: true }, "USD", 1);
    expect(tip).toBeDefined();
    expect(tip).toContain("远端基准 80%");
    expect(tip).toContain("本机新增 -10.0%");
    expect(tip).toContain("4次");
    expect(tip).toContain("已达本地估算 1% 封底");
    expect(tip).toContain("对齐跨端消耗 (-12.5%)");
  });

  it("renders projected percentage cleanly without tilde prefix and exposes tooltip on AG and Codex cards", () => {
    const nowMs = Date.UTC(2026, 11, 6, 7, 0, 0);
    const agAcc: AntigravityAccountRecord = {
      id: "ag-1",
      email: "pro@example.com",
      isGcpTos: false,
      disabled: false,
      requiresReauth: false,
      priority: 0,
      createdAt: 1,
      lastUsedAt: 1,
      lastRefreshedAt: nowMs - 60_000,
      quota: {
        subscriptionTier: "PRO",
        isGcpTos: false,
        isForbidden: false,
        stale: false,
        updatedAt: nowMs - 60_000,
        buckets: [
          {
            key: "gemini:5h",
            group: "gemini",
            period: "5h",
            label: "Gemini · 5h",
            percentage: 70,
            remainingFraction: 0.7,
            resetAt: nowMs + 3 * 3600_000,
            exhausted: false,
            live: sampleLive,
          },
        ],
      },
    };
    const { container } = render(
      <AntigravityAccountCard
        account={agAcc}
        isActive
        selected={false}
        isRefreshing={false}
        isSwitching={false}
        privacyMode={false}
        sortable={false}
        nowMs={nowMs}
        onToggleSelect={vi.fn()}
        onCopyIdentity={vi.fn()}
        onOpenDetail={vi.fn()}
        onOpenModels={vi.fn()}
        onSwitch={vi.fn()}
        onRefresh={vi.fn()}
        onReauth={vi.fn()}
        onOpenValidation={vi.fn()}
        onEdit={vi.fn()}
        onDelete={vi.fn()}
      />,
    );
    expect(screen.getByText("70%")).toBeTruthy();
    expect(screen.queryByText("~70%")).toBeNull();
    const agTileWithTitle = container.querySelector('[title*="远端基准 80%"]');
    expect(agTileWithTitle).not.toBeNull();

    const cdxAcc: CodexAccountRecord = {
      id: "cdx-1",
      email: "plus@example.com",
      authMode: "oauth",
      planType: "PLUS",
      requiresReauth: false,
      priority: 0,
      createdAt: 1,
      lastUsedAt: 1,
      lastRefreshedAt: nowMs - 60_000,
      quota: {
        hourlyPresent: true,
        hourlyPercentage: 75,
        hourlyResetAt: nowMs + 3 * 3600_000,
        hourlyLive: { ...sampleLive, anchorPercentage: 85, estimatedDropPct: 10 },
        weeklyPresent: true,
        weeklyPercentage: 90,
        weeklyResetAt: nowMs + 5 * 24 * 3600_000,
        updatedAt: nowMs - 60_000,
      },
    };
    const cdxRender = render(
      <CodexAccountCard
        account={cdxAcc}
        isActive
        selected={false}
        isRefreshing={false}
        isSwitching={false}
        privacyMode={false}
        sortable={false}
        nowMs={nowMs}
        onToggleSelect={vi.fn()}
        onCopyIdentity={vi.fn()}
        onOpenDetail={vi.fn()}
        onSwitch={vi.fn()}
        onRefresh={vi.fn()}
        onReauth={vi.fn()}
        onEdit={vi.fn()}
        onDelete={vi.fn()}
      />,
    );
    expect(cdxRender.getByText("75%")).toBeTruthy();
    expect(cdxRender.queryByText("~75%")).toBeNull();
    expect(cdxRender.container.querySelector('[title*="远端基准 85%"]')).not.toBeNull();
  });

  it("saves liveQuotaProjectionEnabled toggle from QuotaRefreshStrategyDialog", async () => {
    const onSave = vi.fn().mockResolvedValue(undefined);
    const onClose = vi.fn();
    render(
      <QuotaRefreshStrategyDialog
        open
        settings={{ ...DefaultAIHubSettings, liveQuotaProjectionEnabled: true }}
        onClose={onClose}
        onSave={onSave}
      />,
    );
    fireEvent.click(screen.getByTestId("qrs-mode-custom"));
    fireEvent.click(screen.getByRole("tab", { name: /本地计算与日志/ }));
    const toggle = screen.getByRole("switch", { name: "启用本地消费实时推算余量" });
    expect(toggle.getAttribute("aria-checked")).toBe("true");
    fireEvent.click(toggle);
    fireEvent.click(screen.getByTestId("qrs-save-btn"));
    await waitFor(() => {
      expect(onSave).toHaveBeenCalledWith(expect.objectContaining({ liveQuotaProjectionEnabled: false }));
    });
    expect(onClose).not.toHaveBeenCalled();
  });
});
