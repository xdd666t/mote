import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import type { PlatformCardRenderContext, PlatformDetailRenderContext } from "@mote/ai-sdk";
import { geminidesktopAIPlugin, geminidesktopFeatureManifest } from "../index";
import { GeminiDesktopAccountCard } from "../GeminiDesktopAccountCard";
import { GeminiDesktopDetailBody } from "../GeminiDesktopDetailBody";
import type { GeminiDesktopPayload, GeminiDesktopQuota } from "../types";

afterEach(cleanup);

function makeGeminiCtx(
  overrides: Partial<PlatformCardRenderContext<GeminiDesktopPayload, GeminiDesktopQuota>> = {},
): PlatformCardRenderContext<GeminiDesktopPayload, GeminiDesktopQuota> {
  return {
    account: {
      id: "gd-1",
      platform: "geminidesktop",
      identity: "alice@corp.example",
      displayName: "Alice Gemini",
      priority: 1,
      status: "active",
      requiresReauth: false,
      hasCredentials: true,
      payload: {
        email: "alice@corp.example",
        profileName: "Alice Gemini",
        hostedDomain: "corp.example",
        alias: "work-slot",
        planType: "ULTRA",
        isWorkspace: true,
      },
      quota: {
        userTier: "ULTRA",
        hasUsage: true,
        isWorkspace: true,
        remainingPercent: 64,
        fiveHour: {
          poolType: 1,
          title: "5 小时滑动窗口",
          pctUsed: 18,
          remainingPct: 82,
          remaining: 82,
          cap: 100,
          refreshesAtMs: 1_700_010_000_000,
        },
        weekly: {
          poolType: 2,
          title: "每周额度窗口",
          pctUsed: 36,
          remainingPct: 64,
          remaining: 320,
          cap: 500,
          refreshesAtMs: 1_700_200_000_000,
        },
        overageCredits: {
          creditsRemaining: 120,
          title: "AI Ultra Credits",
          description: "超额后自动扣减 AI 积分",
          expiresAtMs: 1_700_500_000_000,
        },
        updatedAt: 1_700_000_000_000,
      },
      projection: {
        id: "gd-1",
        platform: "geminidesktop",
        title: "Alice Gemini",
        planLabel: "ULTRA",
        tierKey: "ULTRA",
        health: "healthy",
        score: 64,
        remainingPct: 64,
        primaryMetric: "64%",
        searchHaystack: "alice@corp.example corp.example",
        canRefresh: true,
        canSwitch: true,
        canCheckin: false,
        eligibleForAuto: true,
      },
      createdAt: 1_700_000_000_000,
      lastUsedAt: 1_700_000_000_000,
      lastRefreshedAt: 1_700_000_000_000,
    },
    isActive: false,
    isSelected: false,
    isRecommended: false,
    isBusy: false,
    privacyMode: false,
    nowMs: 1_700_000_000_000,
    onToggleSelect: vi.fn(),
    onSwitch: vi.fn(),
    onRefresh: vi.fn(),
    onDelete: vi.fn(),
    onOpenMeta: vi.fn(),
    onOpenDetail: vi.fn(),
    onOpenLaunch: vi.fn(),
    onCopyIdentity: vi.fn(),
    ...overrides,
  };
}

describe("@mote/feature-geminidesktop-ui", () => {
  it("exports autonomous manifest and AI platform plugin", () => {
    expect(geminidesktopFeatureManifest.id).toBe("geminidesktop");
    expect(geminidesktopAIPlugin.id).toBe("geminidesktop");
    expect(typeof geminidesktopAIPlugin.renderAccountCard).toBe("function");
    expect(typeof geminidesktopAIPlugin.renderDetailBody).toBe("function");
  });

  it("renders GeminiDesktopAccountCard windows, Workspace badge, overage credits, and reauth/switch actions", () => {
    const onReauth = vi.fn();
    const onSwitch = vi.fn();
    const base = makeGeminiCtx({ onReauth, onSwitch });
    const ctx: PlatformCardRenderContext<GeminiDesktopPayload, GeminiDesktopQuota> = {
      ...base,
      account: {
        ...base.account,
        requiresReauth: true,
        reauthReason: "OAuth Token 已吊销",
      },
    };

    render(<GeminiDesktopAccountCard ctx={ctx} />);

    const card = screen.getByTestId("geminidesktop-card-gd-1");
    expect(card.textContent).toContain("ULTRA");
    expect(card.textContent).toContain("Workspace");
    expect(card.textContent).toContain("5 小时窗口");
    expect(card.textContent).toContain("82%");
    expect(card.textContent).toContain("每周额度");
    expect(card.textContent).toContain("64%");
    expect(card.textContent).toContain("AI Ultra Credits");
    expect(card.textContent).toContain("120");
    expect(card.textContent).toContain("OAuth Token 已吊销");

    fireEvent.click(screen.getByRole("button", { name: "重新授权" }));
    expect(onReauth).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByRole("button", { name: "切号" }));
    expect(onSwitch).toHaveBeenCalledTimes(1);
  });

  it("renders pending state when hasUsage is false and masks identity in privacy mode", () => {
    const base = makeGeminiCtx({ privacyMode: true });
    const ctx: PlatformCardRenderContext<GeminiDesktopPayload, GeminiDesktopQuota> = {
      ...base,
      account: {
        ...base.account,
        quota: {
          userTier: "FREE",
          hasUsage: false,
          overageCredits: { creditsRemaining: 50 },
        },
      },
    };
    render(<GeminiDesktopAccountCard ctx={ctx} />);

    const card = screen.getByTestId("geminidesktop-card-gd-1");
    expect(card.textContent).toContain("待刷新 RobinService 额度（5h / 周限 / AI Credits）");
    expect(card.textContent).not.toContain("alice@corp.example");
  });

  it("renders GeminiDesktopDetailBody window cards and overage description", () => {
    const detailCtx: PlatformDetailRenderContext<GeminiDesktopPayload, GeminiDesktopQuota> = {
      account: makeGeminiCtx().account,
      section: "all",
      privacyMode: false,
      nowMs: 1_700_000_000_000,
    };
    render(<GeminiDesktopDetailBody ctx={detailCtx} />);
    expect(screen.getByText("corp.example")).toBeTruthy();
    expect(screen.getByText("5 小时滑动窗口")).toBeTruthy();
    expect(screen.getByText("每周额度窗口")).toBeTruthy();
    expect(screen.getByText("已用 18.0%")).toBeTruthy();
    expect(screen.getByText("82 / 100")).toBeTruthy();
    expect(screen.getByText("超额后自动扣减 AI 积分")).toBeTruthy();
  });

  it("renders 未知 instead of FREE when tier is missing or unfetched", () => {
    const base = makeGeminiCtx();
    const ctx: PlatformCardRenderContext<GeminiDesktopPayload, GeminiDesktopQuota> = {
      ...base,
      account: {
        ...base.account,
        payload: {
          email: "new@gmail.com",
          alias: "user1",
        },
        quota: undefined,
        projection: {
          ...base.account.projection!,
          planLabel: "UNKNOWN",
          tierKey: "UNKNOWN",
        },
      },
    };
    render(<GeminiDesktopAccountCard ctx={ctx} />);
    const card = screen.getByTestId("geminidesktop-card-gd-1");
    expect(card.textContent).toContain("未知");
    expect(card.textContent).not.toContain("FREE");
  });
});
