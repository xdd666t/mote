import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AIHubToolbar } from "../AIHubToolbar";
import { AIHubSettingsDialog } from "../dialogs/AIHubSettingsDialog";
import { QuotaRefreshStrategyDialog } from "../dialogs/QuotaRefreshStrategyDialog";
import {
  DefaultAIHubSettings,
  DefaultAntigravitySmartRefreshSettings,
  DefaultQuotaRefreshStrategySettings,
} from "../types";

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

describe("QuotaRefreshStrategyDialog 七平台统一刷新、本地计算与多配置隔离弹窗", () => {
  it("预设档位写死只读，复制为自定义后可完整编辑并保存（保存不关闭弹窗，且移除立即重算按钮）", async () => {
    const onSave = vi.fn().mockResolvedValue(undefined);
    const onClose = vi.fn();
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
        onOpenPath={onOpenPath}
        onCopyText={onCopyText}
      />,
    );

    // 1. 切换极致本地预设：应处于写死只读锁定状态
    fireEvent.click(screen.getByTestId("qrs-mode-local_first"));
    expect(screen.getByTestId("qrs-mode-local_first").getAttribute("aria-checked")).toBe("true");
    expect(screen.getByTestId("qrs-preset-locked-banner")).toBeTruthy();
    expect(
      (screen.getByRole("switch", { name: "启用 Kiro 自动刷新" }) as HTMLButtonElement).disabled,
    ).toBe(true);

    // 点击「复制为自定义」后解除锁定并基于 local_first 编辑
    fireEvent.click(screen.getByTestId("qrs-clone-preset-to-custom"));
    expect(screen.getByTestId("qrs-mode-custom").getAttribute("aria-checked")).toBe("true");
    expect(screen.queryByTestId("qrs-preset-locked-banner")).toBeNull();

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
    // 切到 WorkBuddy 子页签确认均有统一刷新机制说明
    fireEvent.click(screen.getByTestId("qrs-plat-tab-workbuddy"));
    expect(screen.getByTestId("qrs-platform-panel-workbuddy")).toBeTruthy();

    // 3. Tab 3（本地计算与日志）：确认无「立即重算」按钮，调试日志默认关闭，开启后变为记录中
    fireEvent.click(screen.getByRole("tab", { name: /本地计算与日志/ }));
    expect(screen.queryByTestId("qrs-recompute-now")).toBeNull();
    expect(screen.queryByText("立即重算")).toBeNull();

    const debugSwitch = screen.getByRole("switch", { name: "开启本地计算调试日志" });
    expect(debugSwitch.getAttribute("aria-checked")).toBe("false");
    expect(screen.getByText("默认关闭")).toBeTruthy();
    fireEvent.click(debugSwitch);
    expect(debugSwitch.getAttribute("aria-checked")).toBe("true");
    expect(screen.getByText("记录中")).toBeTruthy();

    fireEvent.click(screen.getByTestId("qrs-floor-2"));
    fireEvent.click(screen.getByTestId("qrs-budget-prior_only"));
    fireEvent.click(screen.getByTestId("qrs-poll-10"));

    fireEvent.click(screen.getByTestId("qrs-open-log-dir"));
    expect(onOpenPath).toHaveBeenCalledWith("C:\\Users\\demo\\AppData\\Local\\Mote\\logs");
    fireEvent.click(screen.getByTestId("qrs-copy-log-path"));
    expect(onCopyText).toHaveBeenCalledWith(logPath, "调试日志路径");

    // 4. 保存并校验完整 patch，且保存后弹窗保持打开（不调用 onClose）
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
      quotaRefreshCustomProfile: expect.objectContaining({
        codexRefreshPlanFilter: ["PRO"],
        quotaRefreshStrategy: expect.objectContaining({
          mode: "custom",
          localPollSeconds: 10,
          floorClampPct: 2,
          localCalcDebugLog: true,
        }),
      }),
    });
    expect(onClose).not.toHaveBeenCalled();
  });

  it("在自定义模式下修改参数后，切换到其它预设模式再切回自定义，自定义配置绝不被重置", () => {
    render(
      <QuotaRefreshStrategyDialog
        open
        settings={{
          ...DefaultAIHubSettings,
          quotaRefreshStrategy: {
            ...DefaultQuotaRefreshStrategySettings,
            mode: "custom",
            localPollSeconds: 20,
            floorClampPct: 1,
          },
        }}
        onClose={vi.fn()}
        onSave={vi.fn().mockResolvedValue(undefined)}
      />,
    );

    // 在自定义模式下把本地扫描周期改为 10s、封底改为 5%
    fireEvent.click(screen.getByRole("tab", { name: /本地计算与日志/ }));
    fireEvent.click(screen.getByTestId("qrs-poll-10"));
    fireEvent.click(screen.getByTestId("qrs-floor-5"));
    expect(screen.getByTestId("qrs-poll-10").getAttribute("aria-checked")).toBe("true");
    expect(screen.getByTestId("qrs-floor-5").getAttribute("aria-checked")).toBe("true");

    // 依次切换到 混合 / 远端 / 手动 / 本地 再切回 自定义
    fireEvent.click(screen.getByTestId("qrs-mode-hybrid"));
    expect(screen.getByTestId("qrs-poll-20").getAttribute("aria-checked")).toBe("true");

    fireEvent.click(screen.getByTestId("qrs-mode-manual_only"));
    expect(
      screen.getByRole("switch", { name: "启用本地消费实时推算余量" }).getAttribute("aria-checked"),
    ).toBe("false");

    fireEvent.click(screen.getByTestId("qrs-mode-remote_first"));
    fireEvent.click(screen.getByTestId("qrs-mode-local_first"));

    // 切回自定义：10s 和 5% 必须原封不动恢复
    fireEvent.click(screen.getByTestId("qrs-mode-custom"));
    expect(screen.getByTestId("qrs-poll-10").getAttribute("aria-checked")).toBe("true");
    expect(screen.getByTestId("qrs-floor-5").getAttribute("aria-checked")).toBe("true");
    expect(
      screen.getByRole("switch", { name: "启用本地消费实时推算余量" }).getAttribute("aria-checked"),
    ).toBe("true");
  });

  it("当前生效模式为预设 hybrid 时，切换到自定义应加载已持久化保存的 quotaRefreshCustomProfile", () => {
    render(
      <QuotaRefreshStrategyDialog
        open
        settings={{
          ...DefaultAIHubSettings,
          quotaRefreshStrategy: { ...DefaultQuotaRefreshStrategySettings, mode: "hybrid" },
          quotaRefreshCustomProfile: {
            activeRefreshMinutes: 30,
            autoRefreshMinutes: 60,
            codexRefreshPlanFilter: ["PLUS"],
            antigravityStrictCliMode: true,
            antigravitySmartRefresh: { ...DefaultAntigravitySmartRefreshSettings },
            liveQuotaProjectionEnabled: true,
            quotaRefreshStrategy: {
              ...DefaultQuotaRefreshStrategySettings,
              mode: "custom",
              localPollSeconds: 10,
              floorClampPct: 2,
            },
          },
        }}
        onClose={vi.fn()}
        onSave={vi.fn().mockResolvedValue(undefined)}
      />,
    );

    expect(screen.getByTestId("qrs-mode-hybrid").getAttribute("aria-checked")).toBe("true");
    expect(screen.getByTestId("qrs-active-interval-0").getAttribute("aria-checked")).toBe("true");

    fireEvent.click(screen.getByTestId("qrs-mode-custom"));
    expect(screen.getByTestId("qrs-active-interval-30").getAttribute("aria-checked")).toBe("true");
    expect(screen.getByTestId("qrs-auto-interval-60").getAttribute("aria-checked")).toBe("true");

    fireEvent.click(screen.getByRole("tab", { name: /本地计算与日志/ }));
    expect(screen.getByTestId("qrs-poll-10").getAttribute("aria-checked")).toBe("true");
    expect(screen.getByTestId("qrs-floor-2").getAttribute("aria-checked")).toBe("true");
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
      quotaRefreshStrategy: { ...DefaultQuotaRefreshStrategySettings, mode: "custom" as const },
    };
    const { rerender } = render(
      <QuotaRefreshStrategyDialog
        open
        settings={baseSettings}
        onClose={vi.fn()}
        onSave={vi.fn().mockResolvedValue(undefined)}
      />,
    );

    fireEvent.click(screen.getByRole("tab", { name: /本地计算与日志/ }));
    expect(screen.getByTestId("qrs-tab-local")).toBeTruthy();
    const debugSwitch = screen.getByRole("switch", { name: "开启本地计算调试日志" });
    fireEvent.click(debugSwitch);
    expect(debugSwitch.getAttribute("aria-checked")).toBe("true");

    // 模拟后台 SSE aihub.updated 导致父组件传入新的 settings 对象引用
    rerender(
      <QuotaRefreshStrategyDialog
        open
        settings={{
          ...baseSettings,
          quotaRefreshStrategy: { ...DefaultQuotaRefreshStrategySettings, mode: "custom" },
        }}
        onClose={vi.fn()}
        onSave={vi.fn().mockResolvedValue(undefined)}
      />,
    );

    expect(screen.getByTestId("qrs-tab-local")).toBeTruthy();
    expect(screen.getByRole("switch", { name: "开启本地计算调试日志" }).getAttribute("aria-checked")).toBe("true");
  });

  it("将三个策略 Tab 固定放在单行顶栏左侧（与模式切换、关闭按钮同排），不随正文区滚动", () => {
    const onClose = vi.fn();
    render(
      <QuotaRefreshStrategyDialog
        open
        settings={{
          ...DefaultAIHubSettings,
          quotaRefreshStrategy: { ...DefaultQuotaRefreshStrategySettings },
        }}
        onClose={onClose}
        onSave={vi.fn().mockResolvedValue(undefined)}
      />,
    );

    const header = screen.getByTestId("qrs-dialog-header");
    const body = screen.getByTestId("quota-refresh-strategy-dialog");
    const globalTab = screen.getByRole("tab", { name: /全局调度/ });
    const modeGroup = screen.getByRole("radiogroup", { name: "刷新与推算综合策略模式" });
    const closeBtn = screen.getByRole("button", { name: "关闭弹窗" });

    expect(header.contains(globalTab)).toBe(true);
    expect(header.contains(modeGroup)).toBe(true);
    expect(header.contains(closeBtn)).toBe(true);
    expect(body.contains(globalTab)).toBe(false);
    expect(screen.getByRole("dialog", { name: "额度刷新与本地计算策略" })).toBeTruthy();

    fireEvent.click(closeBtn);
    expect(onClose).toHaveBeenCalledTimes(1);
  });
});
