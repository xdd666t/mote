import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import {
  DefaultAIHubSettings,
  DefaultAutoGuardSettings,
  type AIHubSettings,
} from "@mote/aihub-core";
import { AutomationPanel, QuotaRefreshStrategyDialog } from "@mote/aihub-automation";
import { AccountLaunchDialog } from "@mote/aihub-instances";
import { AccountFilterPopover } from "../AccountFilterPopover";
import { RegionFilterPill } from "../PlatformToolbarControls";
import { AIHubSettingsDialog } from "../dialogs/AIHubSettingsDialog";
import { CompactAccountGrid, type CompactAccountItem } from "../views/CompactAccountGrid";
import { CompactAccountTable, type UnifiedTableRow } from "../views/CompactAccountTable";

afterEach(() => {
  cleanup();
});

const baseSettings: AIHubSettings = {
  ...DefaultAIHubSettings,
  activeRefreshMinutes: 0,
  autoRefreshMinutes: 30,
  restartOnSwitch: false,
  autoGuard: DefaultAutoGuardSettings,
};

describe("Workbench views, filter popover & shared dialogs", () => {
  it("renders CompactAccountGrid with active re-switch and launch options trigger", () => {
    const onSwitch = vi.fn();
    const onOpenLaunchOptions = vi.fn();
    const items: CompactAccountItem[] = [
      {
        platform: "codex",
        id: "cx-1",
        title: "dev@openai.com",
        rawIdentity: "dev@openai.com",
        planLabel: "PRO",
        isActive: true,
        chips: [{ label: "5h", pct: 40 }],
        canRefresh: true,
      },
      {
        platform: "codex",
        id: "cx-2",
        title: "spare@openai.com",
        rawIdentity: "spare@openai.com",
        planLabel: "TEAM",
        isActive: false,
        chips: [{ label: "5h", pct: 100 }],
        canRefresh: true,
      },
    ];

    render(
      <CompactAccountGrid
        items={items}
        singlePlatform="codex"
        selectedKeys={new Set()}
        busyRefreshKey={null}
        busySwitchKey={null}
        busyCheckinId={null}
        onToggleSelect={vi.fn()}
        onCopyIdentity={vi.fn()}
        onOpenDetail={vi.fn()}
        onSwitch={onSwitch}
        onOpenLaunchOptions={onOpenLaunchOptions}
        onRefresh={vi.fn()}
        onCheckin={vi.fn()}
      />,
    );

    const activeBtn = within(screen.getByTestId("compact-card-codex-cx-1")).getByRole("button", { name: "切号" }) as HTMLButtonElement;
    expect(activeBtn.disabled).toBe(false);
    expect(activeBtn.title).toBe("当前已是此账号，点击可再次切号并重启客户端");
    fireEvent.click(activeBtn);
    expect(onSwitch).toHaveBeenCalledWith("codex", "cx-1");

    const spareCard = screen.getByTestId("compact-card-codex-cx-2");
    expect(within(spareCard).getByText("100%")).toBeTruthy();
    fireEvent.click(within(spareCard).getByLabelText("切换目标与启动选项"));
    expect(onOpenLaunchOptions).toHaveBeenCalledWith("codex", "cx-2", "spare@openai.com");
  });

  it("renders CompactAccountTable with re-switch and optional platform tab jump button", () => {
    const onSwitch = vi.fn();
    const onOpenPlatformTab = vi.fn();
    const rows: UnifiedTableRow[] = [
      {
        platform: "codex",
        id: "cx-1",
        title: "dev@openai.com",
        rawIdentity: "dev@openai.com",
        planLabel: "PRO",
        quotaSummary: "5h 72% · 7d 45%",
        quotaPercent: 45,
        isActive: true,
        canRefresh: true,
      },
      {
        platform: "antigravity",
        id: "ag-1",
        title: "ag@gmail.com",
        rawIdentity: "ag@gmail.com",
        planLabel: "ULTRA",
        quotaSummary: "Gemini · 5h 90%",
        quotaPercent: 90,
        isActive: false,
        canRefresh: true,
      },
    ];

    render(
      <CompactAccountTable
        singlePlatform={null}
        hideSelection
        rows={rows}
        selectedKeys={new Set()}
        busyRefreshKey={null}
        busySwitchKey={null}
        busyCheckinId={null}
        onToggleSelect={vi.fn()}
        onToggleSelectAll={vi.fn()}
        onCopyIdentity={vi.fn()}
        onOpenDetail={vi.fn()}
        onOpenPlatformTab={onOpenPlatformTab}
        onSwitch={onSwitch}
        onRefresh={vi.fn()}
        onCheckin={vi.fn()}
        onDelete={vi.fn()}
      />,
    );

    const switchButtons = screen.getAllByRole("button", { name: "切号" }) as HTMLButtonElement[];
    expect(switchButtons).toHaveLength(2);
    expect(switchButtons[0]!.disabled).toBe(false);
    fireEvent.click(switchButtons[0]!);
    expect(onSwitch).toHaveBeenCalledWith("codex", "cx-1");

    fireEvent.click(screen.getByTestId("table-jump-antigravity-ag-1"));
    expect(onOpenPlatformTab).toHaveBeenCalledWith("antigravity");
  });

  it("supports unified AccountFilterPopover with presets, counts, and confirm delete", () => {
    const onToggleTier = vi.fn();
    const onToggleHealth = vi.fn();
    const onClearHealth = vi.fn();
    const onSortChange = vi.fn();
    const onToggleCurrentFirst = vi.fn();
    const onSelectPreset = vi.fn();
    const onSavePreset = vi.fn();
    const onDeletePreset = vi.fn();

    render(
      <AccountFilterPopover
        activePlatform="antigravity"
        groups={[
          { id: "g1", platform: "antigravity", name: "个人", order: 0, createdAt: 1 },
          { id: "g2", platform: "antigravity", name: "公司", order: 1, createdAt: 2 },
        ]}
        allTags={["付费", "主力"]}
        tierCounts={{ ULTRA: 2, ULTRA_LITE: 1, PRO: 3 }}
        groupCounts={{ g1: 4, g2: 0, __ungrouped__: 2 }}
        groupFilters={["g1"]}
        tierFilters={["ULTRA", "PRO"]}
        healthFilters={["healthy"]}
        tagFilters={[]}
        sortBy="manual"
        currentFirst={true}
        presets={[
          {
            id: "p1",
            name: "主力付费",
            sortBy: "quota_desc",
            currentFirst: true,
            groupFilters: ["g1"],
            tierFilters: ["ULTRA"],
            healthFilters: ["healthy"],
            tagFilters: [],
          },
        ]}
        activePresetId="p1"
        onToggleGroup={vi.fn()}
        onToggleTier={onToggleTier}
        onToggleHealth={onToggleHealth}
        onToggleTag={vi.fn()}
        onClearHealth={onClearHealth}
        onSortChange={onSortChange}
        onToggleCurrentFirst={onToggleCurrentFirst}
        onSelectPreset={onSelectPreset}
        onSavePreset={onSavePreset}
        onDeletePreset={onDeletePreset}
        onResetFilters={vi.fn()}
        onOpenGroupManager={vi.fn()}
      />,
    );

    const trigger = screen.getByTestId("filter-popover-trigger");
    expect(trigger.textContent?.trim()).toBe("配置");
    fireEvent.click(trigger);

    const panel = screen.getByTestId("filter-popover-panel");
    expect(within(panel).queryByText("完成")).toBeNull();
    expect(within(panel).queryByTestId("config-preset-delete-p1")).toBeNull();
    expect(within(panel).getByTestId("config-preset-dirty-p1")).toBeTruthy();

    fireEvent.click(within(panel).getByTestId("config-preset-save-current"));
    expect(onSavePreset).toHaveBeenCalledWith("主力付费", "p1");

    fireEvent.click(within(panel).getByTestId("config-preset-manage-trigger"));
    fireEvent.click(within(panel).getByTestId("config-preset-delete-p1"));
    expect(onDeletePreset).not.toHaveBeenCalled();
    fireEvent.click(within(panel).getByTestId("config-preset-delete-cancel"));
    expect(onDeletePreset).not.toHaveBeenCalled();
    fireEvent.click(within(panel).getByTestId("config-preset-delete-p1"));
    fireEvent.click(within(panel).getByTestId("config-preset-delete-confirm"));
    expect(onDeletePreset).toHaveBeenCalledWith("p1");

    fireEvent.click(within(panel).getByTestId("filter-health-all"));
    expect(onClearHealth).toHaveBeenCalledTimes(1);
    fireEvent.click(within(panel).getByTestId("filter-health-abnormal"));
    expect(onToggleHealth).toHaveBeenCalledWith("abnormal");
    fireEvent.click(within(panel).getByTestId("sort-option-quota_desc"));
    expect(onSortChange).toHaveBeenCalledWith("quota_desc");
    fireEvent.click(within(panel).getByTestId("filter-current-first"));
    expect(onToggleCurrentFirst).toHaveBeenCalled();
    fireEvent.click(within(panel).getByTestId("filter-tier-ULTRA_LITE"));
    expect(onToggleTier).toHaveBeenCalledWith("ULTRA_LITE");
  });

  it("handles RegionFilterPill, AccountLaunchDialog, AutomationPanel, AIHubSettingsDialog, and QuotaRefreshStrategyDialog", async () => {
    const onRegionChange = vi.fn();
    const { unmount: unmountRegion } = render(
      <RegionFilterPill context={{ value: "all", cnCount: 2, globalCount: 1, onChange: onRegionChange }} />,
    );
    fireEvent.click(screen.getByTestId("region-filter-cn"));
    expect(onRegionChange).toHaveBeenCalledWith("cn");
    unmountRegion();

    // AccountLaunchDialog defaults to restart and handles missing path CLI target
    const onExecuteSwitch = vi.fn(async () => true);
    const { unmount: unmountLaunch } = render(
      <AccountLaunchDialog
        target={{ platform: "antigravity", accountId: "ag-best", accountLabel: "ag-best@gmail.com" }}
        client={{
          platform: "antigravity",
          displayName: "Antigravity",
          detected: true,
          running: false,
          credentialPath: "C:\\Users\\demo\\state.vscdb",
          clientExeExists: false,
          diskMatched: true,
        }}
        settings={baseSettings}
        busy={false}
        onClose={vi.fn()}
        onExecuteSwitch={onExecuteSwitch}
        onPickClientExe={vi.fn(async () => null)}
        onPickDirectory={vi.fn(async () => null)}
        onSaveCustomPath={vi.fn(async () => {})}
        onCopyText={vi.fn()}
      />,
    );
    expect(screen.getByTestId("launch-dialog-missing-path")).toBeTruthy();
    fireEvent.click(screen.getByText("切号并打开终端启动 agy CLI"));
    fireEvent.click(screen.getByTestId("launch-dialog-confirm"));
    expect(onExecuteSwitch).toHaveBeenCalledWith("antigravity", "ag-best", {
      restartClient: true,
      target: "cli",
      workDir: "",
      trigger: "manual",
    });
    unmountLaunch();

    // AutomationPanel instant persistence
    const onSaveAuto = vi.fn(async () => {});
    const { unmount: unmountAuto } = render(
      <AutomationPanel
        platform="antigravity"
        settings={baseSettings}
        groups={[]}
        codexAccounts={[]}
        antigravityAccounts={[]}
        wakeupTasks={[]}
        privacyMode={false}
        busyWakeupId={null}
        onSaveSettings={onSaveAuto}
        onUpsertWakeupTask={vi.fn(async () => null)}
        onDeleteWakeupTask={vi.fn(async () => true)}
        onRunWakeupTaskNow={vi.fn(async () => null)}
        onListWakeupHistory={vi.fn(async () => [])}
        onOpenSettings={vi.fn()}
      />,
    );
    fireEvent.click(screen.getAllByRole("switch")[0]!);
    await waitFor(() => {
      expect(onSaveAuto).toHaveBeenCalledWith(
        expect.objectContaining({
          autoGuard: expect.objectContaining({
            antigravity: expect.objectContaining({ autoSwitchEnabled: true }),
          }),
        }),
      );
    });
    unmountAuto();

    // AIHubSettingsDialog & QuotaRefreshStrategyDialog conservative options + live projection toggle
    const onSaveStrategy = vi.fn(async () => {});
    const onCloseStrategy = vi.fn();
    render(
      <>
        <AIHubSettingsDialog
          open={true}
          settings={baseSettings}
          clients={[]}
          onClose={vi.fn()}
          onSave={vi.fn(async () => {})}
          onPickClientExe={vi.fn(async () => null)}
          onPickDirectory={vi.fn(async () => null)}
          onCheckinAllWorkBuddy={vi.fn(async () => {})}
          onListCheckinLogs={vi.fn(async () => [])}
          onClearCheckinLogs={vi.fn(async () => true)}
        />
        <QuotaRefreshStrategyDialog
          open={true}
          settings={{ ...baseSettings, liveQuotaProjectionEnabled: true }}
          onClose={onCloseStrategy}
          onSave={onSaveStrategy}
        />
      </>,
    );
    expect(screen.getByText("Antigravity CLI (agy)")).toBeTruthy();

    const activeGroup = screen.getByRole("radiogroup", { name: "活跃账号高频刷新间隔" });
    expect(within(activeGroup).queryByText("2m")).toBeNull();
    fireEvent.click(screen.getByTestId("qrs-mode-custom"));
    fireEvent.click(within(activeGroup).getByText("15m"));
    fireEvent.click(screen.getByRole("tab", { name: /本地计算与日志/ }));
    fireEvent.click(screen.getByRole("switch", { name: "启用本地消费实时推算余量" }));
    fireEvent.click(screen.getByTestId("qrs-save-btn"));
    await waitFor(() => {
      expect(onSaveStrategy).toHaveBeenCalledWith(
        expect.objectContaining({
          activeRefreshMinutes: 15,
          liveQuotaProjectionEnabled: false,
        }),
      );
    });
    expect(onCloseStrategy).not.toHaveBeenCalled();
  });
});
