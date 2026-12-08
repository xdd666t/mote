import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import {
  DefaultAntigravitySmartRefreshSettings,
  antigravityAIPlugin,
  antigravityFeatureManifest,
} from "../index";
import { AntigravityAccountCard } from "../AntigravityAccountCard";
import { AntigravityDetailBody } from "../AntigravityDetailBody";
import { AntigravityAutoGuardSection } from "../AntigravityOverviewAndFloating";
import { AntigravitySmartRefreshCard } from "../AntigravitySmartRefreshCard";
import { formatAntigravityTier, getEffectiveAntigravityQuota } from "../antigravityHelpers";

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

describe("@mote/feature-antigravity-ui", () => {
  it("exports autonomous manifest and AI platform plugin", () => {
    expect(antigravityFeatureManifest.id).toBe("antigravity");
    expect(antigravityAIPlugin.id).toBe("antigravity");
    expect(typeof antigravityAIPlugin.renderAccountCard).toBe("function");
    expect(typeof antigravityAIPlugin.renderAutoGuardSection).toBe("function");
  });

  it("renders family-only AntigravityAutoGuardSection without dead 5h/Weekly inputs and hides disabled thresholds", () => {
    const onPatchImmediate = vi.fn();
    const onPatchDebounced = vi.fn();
    const { rerender } = render(
      <AntigravityAutoGuardSection
        ctx={{
          platform: "antigravity",
          settings: {},
          groups: [],
          accounts: [],
          saving: false,
          onSave: vi.fn(),
          onPatchImmediate,
          onPatchDebounced,
        }}
      />,
    );

    const root = screen.getByTestId("ag-autoguard-thresholds");
    // 确认已彻底删除失效的 5h / Weekly 阈值死框，且默认启用 Claude & Gemini
    expect(root.textContent).not.toContain("5h 窗口阈值");
    expect(root.textContent).not.toContain("Weekly 阈值");
    expect(screen.getByText("Claude 触发阈值 (%)")).toBeTruthy();
    expect(screen.getByText("Gemini 触发阈值 (%)")).toBeTruthy();

    fireEvent.click(screen.getByRole("switch", { name: "监控 Gemini 模型族" }));
    expect(onPatchImmediate).toHaveBeenCalledWith({ geminiEnabled: false });

    rerender(
      <AntigravityAutoGuardSection
        ctx={{
          platform: "antigravity",
          settings: {
            autoSwitch: {
              alertEnabled: true,
              autoSwitchEnabled: true,
              claudeEnabled: true,
              geminiEnabled: false,
              claudeThreshold: 20,
              geminiThreshold: 15,
              scopeMode: "all",
              restartOnAutoSwitch: true,
            },
          },
          groups: [],
          accounts: [],
          saving: false,
          onSave: vi.fn(),
          onPatchImmediate,
          onPatchDebounced,
        }}
      />,
    );
    // 0px 条件渲染：关闭 Gemini 后阈值输入框彻底移除
    expect(screen.getByText("Claude 触发阈值 (%)")).toBeTruthy();
    expect(screen.queryByText("Gemini 触发阈值 (%)")).toBeNull();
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

  it("renders circular header error icon with hover tooltip for passive quotaError and keeps inline banner when actionable", () => {
    vi.useFakeTimers();
    const baseCardCtx = {
      isActive: false,
      isSelected: false,
      isRecommended: false,
      isBusy: false,
      privacyMode: false,
      nowMs: Date.now(),
      onToggleSelect: vi.fn(),
      onSwitch: vi.fn(),
      onRefresh: vi.fn(),
      onDelete: vi.fn(),
      onEdit: vi.fn(),
      onOpenMeta: vi.fn(),
      onOpenDetail: vi.fn(),
      onOpenLaunch: vi.fn(),
    };

    const passiveErrAcc = {
      id: "ag-cli-err",
      platform: "antigravity",
      identity: "ds@outlook.com",
      priority: 1,
      requiresReauth: false,
      quotaError: "agy CLI 返回异常",
      hasCredentials: true,
      payload: {},
      quota: {
        subscriptionTier: "PRO",
        isForbidden: false,
        buckets: [{ key: "gemini_5h", label: "Gemini · 5h", percentage: 100 }],
        models: [],
        credits: [],
        updatedAt: 1,
      },
      projection: {} as never,
      createdAt: 1,
      lastUsedAt: 1,
      lastRefreshedAt: 1,
    };

    render(<AntigravityAccountCard ctx={{ ...baseCardCtx, account: passiveErrAcc as never }} />);
    // 纯报错不再撑开底部横幅，改为顶栏圆形红感叹号图标
    expect(screen.queryByText("agy CLI 返回异常")).toBeNull();
    const iconBtn = screen.getByTestId("ag-error-icon-ag-cli-err");
    fireEvent.mouseEnter(iconBtn);
    act(() => {
      vi.advanceTimersByTime(150);
    });
    const tip = screen.getByTestId("ag-error-icon-ag-cli-err-tooltip");
    expect(tip.textContent).toContain("agy CLI 返回异常");
    cleanup();

    // 若包含可点击恢复操作（如去验证/复制链接），仍保留内联告警条而非折叠进图标
    const actionableAcc = {
      ...passiveErrAcc,
      id: "ag-val-err",
      quotaError: "VALIDATION_REQUIRED",
      payload: { validationUrl: "https://accounts.google.com/verify" },
      quota: { subscriptionTier: "PRO", isForbidden: true, buckets: [], models: [], credits: [], updatedAt: 1 },
    };
    render(
      <AntigravityAccountCard
        ctx={{
          ...baseCardCtx,
          account: actionableAcc as never,
          onOpenExternal: vi.fn(),
          onCopyText: vi.fn(),
        }}
      />,
    );
    expect(screen.queryByTestId("ag-error-icon-ag-val-err")).toBeNull();
    expect(screen.getByText("VALIDATION_REQUIRED")).toBeTruthy();
    expect(screen.getByText("去验证")).toBeTruthy();
  });

  it("formats ULTRA 5X/20X tiers, enforces weekly-exhausted gating, and renders agyError", () => {
    expect(formatAntigravityTier("ULTRA LITE")).toBe("ULTRA 5X");
    expect(formatAntigravityTier("ULTRA")).toBe("ULTRA 20X");

    const nowMs = 2_000_000;
    const gated = getEffectiveAntigravityQuota(
      [
        { key: "gemini:5h", group: "gemini", period: "5h", label: "Gemini 5h", percentage: 20, resetAt: 1_000_000 },
        { key: "gemini:weekly", group: "gemini", period: "weekly", label: "Gemini Weekly", percentage: 0, exhausted: true, resetAt: 5_000_000 },
      ],
      nowMs,
    );
    expect(gated.buckets[0]?.effective.percentage).toBe(0);
    expect(gated.buckets[0]?.effective.resetLabel).toBe("受周限额阻断");

    const unblocked = getEffectiveAntigravityQuota(
      [
        { key: "gemini:5h", group: "gemini", period: "5h", label: "Gemini 5h", percentage: 0, exhausted: true },
        { key: "gemini:weekly", group: "gemini", period: "weekly", label: "Gemini Weekly", percentage: 0, exhausted: true, resetAt: 1_000_000 },
      ],
      nowMs,
    );
    expect(unblocked.buckets[0]?.effective.percentage).toBe(100);
    expect(unblocked.buckets[1]?.effective.percentage).toBe(100);

    const forbidden = getEffectiveAntigravityQuota(
      [{ key: "gemini:5h", group: "gemini", period: "5h", label: "Gemini 5h", percentage: 15, resetAt: 1_000_000 }],
      nowMs,
      { isForbidden: true },
    );
    expect(forbidden.buckets[0]?.effective.percentage).toBe(15);

    render(
      <AntigravityDetailBody
        ctx={{
          account: {
            id: "ag-diag",
            platform: "antigravity",
            identity: "diag@example.com",
            priority: 1,
            requiresReauth: false,
            hasCredentials: true,
            payload: { agyError: "CLI timeout fallback" },
            quota: { subscriptionTier: "ULTRA LITE", buckets: [], models: [], credits: [], updatedAt: nowMs },
            projection: {} as never,
            createdAt: 1,
            lastUsedAt: 1,
            lastRefreshedAt: 1,
          } as never,
          section: "all",
          privacyMode: false,
          nowMs,
        }}
      />,
    );
    expect(screen.getByText("ULTRA 5X")).toBeTruthy();
    expect(screen.getByText("CLI timeout fallback")).toBeTruthy();
  });
});
