import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AIHubToolbar } from "../AIHubToolbar";
import { AIHubSettingsDialog } from "../dialogs/AIHubSettingsDialog";
import { QuotaRefreshStrategyDialog } from "../dialogs/QuotaRefreshStrategyDialog";
import { DefaultAIHubSettings, DefaultQuotaRefreshStrategySettings } from "../types";

afterEach(cleanup);

describe("AIHubToolbar 额度刷新与本地计算菜单入口位置", () => {
  it("在 Antigravity 视图三点菜单中紧跟在「Antigravity 用量统计」正下方并可点击打开", async () => {
    const onOpenRefreshStrategy = vi.fn();
    render(
      <AIHubToolbar
        activePlatform="antigravity"
        viewMode="grid"
        privacyMode={false}
        refreshingAll={false}
        reconciling={false}
        searchQuery=""
        refreshStrategyBadge="混合"
        onSelectPlatform={() => {}}
        onSearchChange={() => {}}
        onToggleViewMode={() => {}}
        onTogglePrivacy={() => {}}
        onRefreshAll={() => {}}
        onOpenImport={() => {}}
        onImportAllLocal={() => {}}
        onOpenBackupExport={() => {}}
        onOpenRecycleBin={() => {}}
        onOpenSwitchHistory={() => {}}
        onReconcileLocal={() => {}}
        onOpenPlatformUsage={() => {}}
        onOpenRefreshStrategy={onOpenRefreshStrategy}
        onOpenSettings={() => {}}
      />,
    );

    fireEvent.click(screen.getByTestId("ai-more-menu"));
    const items = await screen.findAllByRole("menuitem");
    const labels = items.map((el) => el.textContent ?? "");

    const usageIdx = labels.findIndex((text) => text.includes("Antigravity 用量统计"));
    const strategyIdx = labels.findIndex((text) => text.includes("额度刷新与本地计算"));
    expect(usageIdx).toBeGreaterThanOrEqual(0);
    expect(strategyIdx).toBe(usageIdx + 1);
    expect(labels[strategyIdx]).toContain("混合");

    fireEvent.click(screen.getByTestId("ai-open-refresh-strategy"));
    expect(onOpenRefreshStrategy).toHaveBeenCalledTimes(1);
  });
});

describe("QuotaRefreshStrategyDialog 七平台统一刷新、本地计算与调试日志弹窗", () => {
  it("整合全局调度、七平台差异化配置、本地推算、默认关闭调试日志与完整保存", async () => {
    const onSave = vi.fn().mockResolvedValue(undefined);
    const onClose = vi.fn();
    const onRecompute = vi.fn().mockResolvedValue(undefined);
    const onOpenPath = vi.fn();
    const onCopyText = vi.fn();
    const logPath = "C:\\Users\\demo\\AppData\\Local\\Mote\\logs\\aihub_live_quota_calc.jsonl";

    render(
      <QuotaRefreshStrategyDialog
        open
        initialPlatform="codex"
        settings={{
          ...DefaultAIHubSettings,
          quotaRefreshStrategy: { ...DefaultQuotaRefreshStrategySettings },
        }}
        liveQuotaLogPath={logPath}
        onClose={onClose}
        onSave={onSave}
        onRecomputeLiveQuota={onRecompute}
        onOpenPath={onOpenPath}
        onCopyText={onCopyText}
      />,
    );

    // 1. 切换极致本地预设 + 开启跨午夜静默时段 + 单独关闭 Kiro 自动刷新
    fireEvent.click(screen.getByTestId("qrs-mode-local_first"));
    expect(screen.getByTestId("qrs-mode-local_first").getAttribute("aria-checked")).toBe("true");
    fireEvent.click(screen.getByRole("switch", { name: "启用后台远端刷新静默时段" }));
    fireEvent.change(screen.getByTestId("qrs-quiet-start"), { target: { value: "23:30" } });
    fireEvent.change(screen.getByTestId("qrs-quiet-end"), { target: { value: "07:00" } });
    fireEvent.click(screen.getByRole("switch", { name: "启用 Kiro 自动刷新" }));

    // 2. Tab 2（分平台配置）：默认自动聚焦 initialPlatform="codex"
    fireEvent.click(screen.getByRole("tab", { name: /分平台配置/ }));
    expect(screen.getByTestId("qrs-platform-panel-codex")).toBeTruthy();
    fireEvent.click(screen.getByTestId("qrs-plan-PRO"));
    fireEvent.click(screen.getByRole("switch", { name: "启用 Codex 消费驱动主动刷新" }));
    fireEvent.change(screen.getByTestId("qrs-codex-drop-5h"), { target: { value: "6" } });
    fireEvent.change(screen.getByTestId("qrs-codex-cooldown"), { target: { value: "180" } });

    // 切到 Antigravity 子页签：确认消费驱动智能刷新卡片已统一整合在此处
    fireEvent.click(screen.getByTestId("qrs-plat-tab-antigravity"));
    expect(screen.getByTestId("smart-refresh-settings-card")).toBeTruthy();
    // 切到 WorkBuddy / Kiro 子页签确认均有统一刷新机制说明
    fireEvent.click(screen.getByTestId("qrs-plat-tab-workbuddy"));
    expect(screen.getByTestId("qrs-platform-panel-workbuddy")).toBeTruthy();

    // 3. Tab 3（本地计算与日志）：校验调试日志默认关闭，开启后变为记录中
    fireEvent.click(screen.getByRole("tab", { name: /本地计算与日志/ }));
    const debugSwitch = screen.getByRole("switch", { name: "开启本地计算调试日志" });
    expect(debugSwitch.getAttribute("aria-checked")).toBe("false");
    expect(screen.getByText("默认关闭")).toBeTruthy();
    fireEvent.click(debugSwitch);
    expect(debugSwitch.getAttribute("aria-checked")).toBe("true");
    expect(screen.getByText("记录中")).toBeTruthy();

    fireEvent.click(screen.getByTestId("qrs-floor-2"));
    fireEvent.click(screen.getByTestId("qrs-budget-prior_only"));
    fireEvent.click(screen.getByTestId("qrs-poll-10"));
    fireEvent.click(screen.getByTestId("qrs-recompute-now"));
    await waitFor(() => expect(onRecompute).toHaveBeenCalledTimes(1));

    fireEvent.click(screen.getByTestId("qrs-open-log-dir"));
    expect(onOpenPath).toHaveBeenCalledWith("C:\\Users\\demo\\AppData\\Local\\Mote\\logs");
    fireEvent.click(screen.getByTestId("qrs-copy-log-path"));
    expect(onCopyText).toHaveBeenCalledWith(logPath, "调试日志路径");

    // 4. 保存并校验完整 patch
    fireEvent.click(screen.getByTestId("qrs-save-btn"));
    await waitFor(() => expect(onSave).toHaveBeenCalledTimes(1));

    const saved = onSave.mock.calls[0]?.[0];
    expect(saved).toMatchObject({
      activeRefreshMinutes: 0,
      autoRefreshMinutes: 0,
      codexRefreshPlanFilter: ["PRO"],
      liveQuotaProjectionEnabled: true,
      quotaRefreshStrategy: {
        mode: "custom",
        foregroundRefreshEnabled: false,
        quietHoursEnabled: true,
        quietHoursStart: "23:30",
        quietHoursEnd: "07:00",
        localPollSeconds: 10,
        budgetSourceMode: "prior_only",
        floorClampPct: 2,
        localCalcDebugLog: true,
        codexSmartRefreshEnabled: true,
        codexDrop5hPct: 6,
        codexMinCooldownSeconds: 180,
        platformAutoRefresh: expect.objectContaining({
          kiro: false,
          antigravity: true,
          codex: true,
        }),
      },
    });
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("AIHubSettingsDialog 已剥离重复刷新项并保留快捷跳转至刷新策略弹窗", () => {
    const onOpenRefreshStrategy = vi.fn();
    render(
      <AIHubSettingsDialog
        open
        settings={DefaultAIHubSettings}
        clients={[]}
        onClose={vi.fn()}
        onSave={vi.fn().mockResolvedValue(undefined)}
        onOpenRefreshStrategy={onOpenRefreshStrategy}
        onPickClientExe={vi.fn().mockResolvedValue(null)}
        onPickDirectory={vi.fn().mockResolvedValue(null)}
        onCheckinAllWorkBuddy={vi.fn().mockResolvedValue(undefined)}
        onListCheckinLogs={vi.fn().mockResolvedValue([])}
        onClearCheckinLogs={vi.fn().mockResolvedValue(true)}
      />,
    );

    expect(screen.queryByTestId("smart-refresh-settings-card")).toBeNull();
    expect(screen.queryByRole("switch", { name: "启用本地消费实时推算余量" })).toBeNull();
    fireEvent.click(screen.getByTestId("settings-open-refresh-strategy"));
    expect(onOpenRefreshStrategy).toHaveBeenCalledTimes(1);
  });

  it("弹窗打开期间后台 SSE 推送新 settings 引用时不会跳回首个 Tab 或清空未保存修改", () => {
    const baseSettings = {
      ...DefaultAIHubSettings,
      quotaRefreshStrategy: { ...DefaultQuotaRefreshStrategySettings },
    };
    const { rerender } = render(
      <QuotaRefreshStrategyDialog
        open
        settings={baseSettings}
        onClose={vi.fn()}
        onSave={vi.fn().mockResolvedValue(undefined)}
        onRecomputeLiveQuota={vi.fn().mockResolvedValue(undefined)}
      />,
    );

    fireEvent.click(screen.getByRole("tab", { name: /本地计算与日志/ }));
    expect(screen.getByTestId("qrs-tab-local")).toBeTruthy();
    const debugSwitch = screen.getByRole("switch", { name: "开启本地计算调试日志" });
    fireEvent.click(debugSwitch);
    expect(debugSwitch.getAttribute("aria-checked")).toBe("true");

    // 模拟后台 SSE aihub.updated 或点击立即重算导致父组件传入新的 settings 对象引用
    rerender(
      <QuotaRefreshStrategyDialog
        open
        settings={{
          ...baseSettings,
          quotaRefreshStrategy: { ...DefaultQuotaRefreshStrategySettings },
        }}
        onClose={vi.fn()}
        onSave={vi.fn().mockResolvedValue(undefined)}
        onRecomputeLiveQuota={vi.fn().mockResolvedValue(undefined)}
      />,
    );

    expect(screen.getByTestId("qrs-tab-local")).toBeTruthy();
    expect(screen.getByRole("switch", { name: "开启本地计算调试日志" }).getAttribute("aria-checked")).toBe("true");
  });
});
