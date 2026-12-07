import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import type { PlatformCardRenderContext } from "@mote/ai-sdk";
import { codexAIPlugin, codexFeatureManifest } from "../index";
import { CodexAccountCard } from "../CodexAccountCard";
import { CodexRefreshStrategyExtra } from "../CodexRefreshStrategyExtra";
import { getCodexSubscriptionInfo } from "../codexHelpers";
import type { CodexPayload, CodexQuota } from "../types";

afterEach(() => {
  cleanup();
});

describe("@mote/feature-codex-ui", () => {
  it("exports autonomous manifest and aligned AI platform plugin metadata", () => {
    expect(codexFeatureManifest.id).toBe("codex");
    expect(codexAIPlugin.id).toBe("codex");
    expect(typeof codexAIPlugin.renderAccountCard).toBe("function");
    expect(typeof codexAIPlugin.renderImportTab).toBe("function");
    expect(typeof codexAIPlugin.renderAutoGuardSection).toBe("function");
    expect(typeof codexAIPlugin.renderRefreshStrategyExtra).toBe("function");
    expect(codexAIPlugin.tierFilterOptions?.map((o) => o.value)).toEqual([
      "PRO",
      "ENTERPRISE",
      "FREE",
      "API_KEY",
    ]);
    expect(codexAIPlugin.launchWriteOnlyDesc?.({ syncWsl: true })).toContain("WSL");
    expect(codexAIPlugin.launchWriteOnlyDesc?.({ syncWsl: false })).not.toContain("WSL");
  });

  it("renders Codex plan filter pills and smart refresh thresholds with 90s floor clamp", () => {
    const onChange = vi.fn();
    render(<CodexRefreshStrategyExtra settings={{}} onChange={onChange} />);

    fireEvent.click(screen.getByTestId("qrs-plan-PRO"));
    expect(onChange).toHaveBeenLastCalledWith(
      expect.objectContaining({ refreshPlanFilter: ["PRO"] }),
    );

    expect(screen.getByTestId("codex-smart-refresh-card")).toBeTruthy();
    fireEvent.change(screen.getByTestId("qrs-codex-cooldown"), { target: { value: "30" } });
    expect(onChange).toHaveBeenLastCalledWith(
      expect.objectContaining({
        smartRefresh: expect.objectContaining({ minCooldownSeconds: 90 }),
      }),
    );
  });

  it("computes subscription countdown tones and labels across active, warning, <24h, >99d and expired states", () => {
    const nowMs = Date.parse("2026-12-07T06:00:00Z");

    const active = getCodexSubscriptionInfo("2027-01-02T04:29:00Z", nowMs);
    expect(active?.tone).toBe("active");
    expect(active?.shortLabel).toBe("26天");

    const longTerm = getCodexSubscriptionInfo("2027-06-01T00:00:00Z", nowMs);
    expect(longTerm?.tone).toBe("active");
    expect(longTerm?.shortLabel).toBe("99+天");

    const soon = getCodexSubscriptionInfo("2026-12-10T04:00:00Z", nowMs);
    expect(soon?.tone).toBe("warning");
    expect(soon?.shortLabel).toBe("3天");

    const hours = getCodexSubscriptionInfo("2026-12-07T18:00:00Z", nowMs);
    expect(hours?.tone).toBe("warning");
    expect(hours?.shortLabel).toBe("12小时");

    const expired = getCodexSubscriptionInfo("2026-12-06T00:00:00Z", nowMs);
    expect(expired?.tone).toBe("expired");
    expect(expired?.shortLabel).toBe("已到期");

    const numericSec = getCodexSubscriptionInfo(String(Math.floor(Date.parse("2026-12-20T06:00:00Z") / 1000)), nowMs);
    expect(numericSec?.shortLabel).toBe("13天");

    expect(getCodexSubscriptionInfo("", nowMs)).toBeNull();
    expect(getCodexSubscriptionInfo("invalid", nowMs)).toBeNull();
  });

  it("renders styled subscription validity strip on CodexAccountCard and hides it for Free / API Key accounts", () => {
    const nowMs = Date.parse("2026-12-07T06:00:00Z");
    const makeCtx = (
      id: string,
      payload: CodexPayload,
      onRefresh = vi.fn(),
    ): PlatformCardRenderContext<CodexPayload, CodexQuota> => ({
      account: {
        id,
        platform: "codex",
        identity: `${id}@example.com`,
        displayName: `${id}-space`,
        status: "active",
        priority: 0,
        requiresReauth: false,
        hasCredentials: true,
        projection: {
          id,
          platform: "codex",
          title: `${id}-space`,
          planLabel: (payload.planType || "TEAM").toUpperCase(),
          tierKey: (payload.planType || "TEAM").toUpperCase(),
          health: "healthy",
          score: 80,
          primaryMetric: "5h 89%",
          searchHaystack: id,
          canRefresh: payload.authMode !== "apikey",
          canSwitch: true,
          canCheckin: false,
          eligibleForAuto: true,
        },
        payload,
        quota: {
          hourlyPercentage: 89,
          hourlyPresent: true,
          hourlyResetAt: nowMs + 3_600_000,
          weeklyPercentage: 71,
          weeklyPresent: true,
          weeklyResetAt: nowMs + 3 * 86_400_000,
          updatedAt: nowMs,
        },
        createdAt: nowMs,
        lastUsedAt: nowMs,
        lastRefreshedAt: nowMs,
      },
      nowMs,
      isActive: id === "team-ok",
      isSelected: false,
      isRecommended: false,
      isBusy: false,
      privacyMode: false,
      onToggleSelect: vi.fn(),
      onSwitch: vi.fn(),
      onRefresh,
      onDelete: vi.fn(),
      onOpenDetail: vi.fn(),
      onOpenMeta: vi.fn(),
      onOpenLaunch: vi.fn(),
    });

    const { rerender } = render(
      <CodexAccountCard
        ctx={makeCtx("team-ok", {
          authMode: "oauth",
          planType: "team",
          accountName: "工作空间",
          subscriptionActiveUntil: "2027-01-02T04:29:00Z",
        })}
      />,
    );
    const activeStrip = screen.getByTestId("codex-sub-strip-team-ok");
    expect(activeStrip.getAttribute("data-subscription-tone")).toBe("active");
    expect(activeStrip.textContent).toContain("订阅有效期");
    expect(activeStrip.textContent).toContain("26天");

    rerender(
      <CodexAccountCard
        ctx={makeCtx("team-soon", {
          authMode: "oauth",
          planType: "team",
          subscriptionActiveUntil: "2026-12-10T04:00:00Z",
        })}
      />,
    );
    const soonStrip = screen.getByTestId("codex-sub-strip-team-soon");
    expect(soonStrip.getAttribute("data-subscription-tone")).toBe("warning");
    expect(soonStrip.textContent).toContain("3天");

    rerender(
      <CodexAccountCard
        ctx={makeCtx("team-expired", {
          authMode: "oauth",
          planType: "team",
          subscriptionActiveUntil: "2026-12-01T00:00:00Z",
        })}
      />,
    );
    const expiredStrip = screen.getByTestId("codex-sub-strip-team-expired");
    expect(expiredStrip.getAttribute("data-subscription-tone")).toBe("expired");
    expect(expiredStrip.textContent).toContain("订阅已到期");

    const onRefresh = vi.fn();
    rerender(
      <CodexAccountCard
        ctx={makeCtx("team-missing", { authMode: "oauth", planType: "team" }, onRefresh)}
      />,
    );
    fireEvent.click(screen.getByTestId("codex-sub-refresh-team-missing"));
    expect(onRefresh).toHaveBeenCalledTimes(1);

    rerender(
      <CodexAccountCard
        ctx={makeCtx("free-acc", { authMode: "oauth", planType: "free" })}
      />,
    );
    expect(screen.queryByTestId("codex-sub-strip-free-acc")).toBeNull();

    rerender(
      <CodexAccountCard
        ctx={makeCtx("apikey-acc", { authMode: "apikey", planType: "API_KEY", apiKeyMasked: "sk-••••" })}
      />,
    );
    expect(screen.queryByTestId("codex-sub-strip-apikey-acc")).toBeNull();
  });
});
