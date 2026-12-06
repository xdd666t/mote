import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import {
  DefaultAntigravitySmartRefreshSettings,
  antigravityAIPlugin,
  antigravityFeatureManifest,
} from "../index";
import { AntigravitySmartRefreshCard } from "../AntigravitySmartRefreshCard";

afterEach(() => {
  cleanup();
});

describe("@mote/feature-antigravity-ui", () => {
  it("exports autonomous manifest and AI platform plugin", () => {
    expect(antigravityFeatureManifest.id).toBe("antigravity");
    expect(antigravityAIPlugin.id).toBe("antigravity");
    expect(typeof antigravityAIPlugin.renderAccountCard).toBe("function");
    expect(typeof antigravityAIPlugin.renderAutoGuardSection).toBe("function");
  });

  it("applies redesigned conservative smart refresh presets and 180s floor", () => {
    const onChange = vi.fn();
    render(
      <AntigravitySmartRefreshCard
        value={DefaultAntigravitySmartRefreshSettings}
        onChange={onChange}
      />,
    );

    expect(DefaultAntigravitySmartRefreshSettings).toMatchObject({
      profile: "balanced",
      minCooldownSeconds: 300,
      maxHourlyRefreshes: 6,
      ultraLite5hDropPct: 15,
      ultraLiteWeeklyDropPct: 5,
      ultra5hDropPct: 10,
      ultraWeeklyDropPct: 3,
      pro5hDropPct: 20,
      proWeeklyDropPct: 8,
      free5hDropPct: 25,
      freeWeeklyDropPct: 10,
      lowQuotaAccelerate: true,
    });

    fireEvent.click(screen.getByTestId("smart-refresh-profile-conservative"));
    expect(onChange).toHaveBeenLastCalledWith(
      expect.objectContaining({
        profile: "conservative",
        minCooldownSeconds: 600,
        maxHourlyRefreshes: 4,
        ultraLite5hDropPct: 25,
        ultraLiteWeeklyDropPct: 8,
        ultra5hDropPct: 15,
        ultraWeeklyDropPct: 5,
        pro5hDropPct: 30,
        proWeeklyDropPct: 12,
        free5hDropPct: 35,
        freeWeeklyDropPct: 15,
        lowQuotaAccelerate: false,
      }),
    );

    fireEvent.click(screen.getByTestId("smart-refresh-profile-sensitive"));
    expect(onChange).toHaveBeenLastCalledWith(
      expect.objectContaining({
        profile: "sensitive",
        minCooldownSeconds: 180,
        maxHourlyRefreshes: 10,
        ultraLite5hDropPct: 10,
        ultraLiteWeeklyDropPct: 3,
        ultra5hDropPct: 6,
        ultraWeeklyDropPct: 2,
        pro5hDropPct: 15,
        proWeeklyDropPct: 5,
        free5hDropPct: 20,
        freeWeeklyDropPct: 8,
        lowQuotaAccelerate: true,
      }),
    );

    expect(screen.getByTestId("smart-refresh-settings-card").textContent).toContain("≥ 180 秒");
  });

  it("wires inline validation and reauth alertAction buttons into compact and table rows", () => {
    const onOpenExternal = vi.fn();
    const onCopyText = vi.fn();
    const onReauth = vi.fn();
    const baseCtx = {
      isActive: false,
      privacyMode: false,
      nowMs: Date.now(),
      refreshing: false,
      onOpenExternal,
      onCopyText,
      onReauth,
    };

    const verifyAcc = {
      id: "ag-val",
      platform: "antigravity",
      identity: "verify@gmail.com",
      priority: 1,
      requiresReauth: false,
      quotaError: "VALIDATION_REQUIRED",
      hasCredentials: true,
      payload: { validationUrl: "https://accounts.google.com/verify" },
      quota: { isForbidden: true, buckets: [], models: [], credits: [], updatedAt: 1 },
      projection: {} as never,
      createdAt: 1,
      lastUsedAt: 1,
      lastRefreshedAt: 1,
    };
    const compact = antigravityAIPlugin.toCompactItem?.(verifyAcc as never, baseCtx);
    expect(compact?.alertAction).toBeTruthy();
    render(<div>{compact?.alertAction}</div>);
    fireEvent.click(screen.getByTestId("compact-ag-copy-validation-ag-val"));
    fireEvent.click(screen.getByTestId("compact-ag-verify-ag-val"));
    expect(onCopyText).toHaveBeenCalledWith(
      "https://accounts.google.com/verify",
      expect.stringContaining("验证链接"),
    );
    expect(onOpenExternal).toHaveBeenCalledWith("https://accounts.google.com/verify");
    cleanup();

    const pendingAcc = {
      ...verifyAcc,
      id: "ag-pending",
      quotaError: undefined,
      payload: { pendingOAuth: true },
      quota: { isForbidden: false, buckets: [], models: [], credits: [], updatedAt: 1 },
    };
    const row = antigravityAIPlugin.toTableRow?.(pendingAcc as never, baseCtx);
    expect(row?.alertAction).toBeTruthy();
    render(<div>{row?.alertAction}</div>);
    fireEvent.click(screen.getByTestId("table-ag-reauth-ag-pending"));
    expect(onReauth).toHaveBeenCalledWith("ag-pending");
  });
});
