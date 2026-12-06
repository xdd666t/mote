import React, { useEffect, useMemo, useState } from "react";
import { Activity, Layers, Shield, Users } from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { showMoteToast } from "@mote/core-design-system";
import {
  filterAccountEnvelopes,
  useAIPlatformPlugin,
  useAIStore,
  useForegroundActiveRefresh,
  usePlatformSnapshot,
  usePlatformTabFilter,
  type PublicAccountEnvelope,
} from "@mote/ai-sdk";
import { PlatformUsageView, openPlatformUsageWindow, usePlatformUsage } from "@mote/ai-usage";
import { AccountCardFrame } from "./components/AccountCardFrame";
import { AccountFilterBar } from "./components/AccountFilterBar";
import { AIEmptyState } from "./components/AIEmptyState";
import { BatchActionBar } from "./components/BatchActionBar";
import { PlatformHeaderBar } from "./components/PlatformHeaderBar";
import { ProgressBanner } from "./components/ProgressBanner";
import { CompactAccountTable, SortableAccountGrid } from "./components/SortableAccountGrid";
import { AutomationPanel } from "./panels/AutomationPanel";
import { InstancesPanel } from "./panels/InstancesPanel";

export type WorkbenchSubTab = "accounts" | "instances" | "automation" | "usage";

const EMPTY_SELECTED_IDS: readonly string[] = [];

export interface StandardPlatformWorkbenchProps {
  readonly platform: string;
  readonly initialSubTab?: WorkbenchSubTab;
  readonly headerExtra?: React.ReactNode;
  readonly aboveGrid?: React.ReactNode;
}

/**
 * 可选的“一站式标准平台工作台”组合件：
 * 串联平台顶栏、筛选栏、批量操作、可拖拽账号网格/表格、隔离多开、自动化守护与用量统计。
 * 任何独立平台包既可直接复用本组件，也可完全放弃它并自由拼装底层积木。
 */
export const StandardPlatformWorkbench: React.FC<StandardPlatformWorkbenchProps> = ({
  platform,
  initialSubTab = "accounts",
  headerExtra,
  aboveGrid,
}) => {
  const cleanPlatform = platform.trim().toLowerCase();
  const env = useAppEnvironment();
  const plugin = useAIPlatformPlugin(cleanPlatform);
  const snapshot = usePlatformSnapshot(cleanPlatform);
  const loading = useAIStore((s) => Boolean(s.loadingPlatforms[cleanPlatform]));
  const loadPlatform = useAIStore((s) => s.loadPlatform);
  const reload = async () => {
    await loadPlatform(cleanPlatform);
  };
  const { filter, patchFilter, resetFilter } = usePlatformTabFilter(cleanPlatform);
  const usageCtrl = usePlatformUsage(
    env,
    snapshot?.descriptor.supportsUsage ? [cleanPlatform] : [],
  );
  const usageSummaries = usageCtrl.summariesByPlatform[cleanPlatform] ?? {};

  useForegroundActiveRefresh(cleanPlatform);

  const [subTab, setSubTab] = useState<WorkbenchSubTab>(initialSubTab);
  const [savingGuard, setSavingGuard] = useState(false);

  useEffect(() => {
    setSubTab(initialSubTab);
  }, [initialSubTab, cleanPlatform]);

  const viewMode = useAIStore((s) => s.viewMode);
  const setViewMode = useAIStore((s) => s.setViewMode);
  const busyIds = useAIStore((s) => s.busyAccountIds);
  const progress = useAIStore((s) => s.progress);
  const clearProgress = useAIStore((s) => s.clearProgress);
  const selectedIds = useAIStore((s) => s.selectedIds[cleanPlatform] ?? EMPTY_SELECTED_IDS);
  const toggleSelect = useAIStore((s) => s.toggleSelectAccount);
  const selectAll = useAIStore((s) => s.selectAllAccounts);
  const clearSelection = useAIStore((s) => s.clearSelection);
  const openDialog = useAIStore((s) => s.openDialog);
  const importLocal = useAIStore((s) => s.importLocal);
  const switchAccount = useAIStore((s) => s.switchAccount);
  const refreshAccount = useAIStore((s) => s.refreshAccount);
  const refreshAll = useAIStore((s) => s.refreshAll);
  const batchRefresh = useAIStore((s) => s.batchRefresh);
  const deleteAccounts = useAIStore((s) => s.deleteAccounts);
  const reorderAccounts = useAIStore((s) => s.reorderAccounts);
  const batchAssignGroup = useAIStore((s) => s.batchAssignGroup);
  const launchClient = useAIStore((s) => s.launchClient);
  const stopClient = useAIStore((s) => s.stopClient);
  const performCheckin = useAIStore((s) => s.performCheckin);
  const performCheckinAll = useAIStore((s) => s.performCheckinAll);
  const updatePlatformSettings = useAIStore((s) => s.updatePlatformSettings);

  const visibleAccounts = useMemo(() => {
    if (!snapshot) return [];
    return filterAccountEnvelopes(snapshot.accounts, filter);
  }, [snapshot, filter]);

  const groupNameMap = useMemo(() => {
    const m = new Map<string, string>();
    for (const g of snapshot?.groups ?? []) m.set(g.id, g.name);
    return m;
  }, [snapshot?.groups]);

  const proxyNameMap = useMemo(() => {
    const m = new Map<string, string>();
    for (const p of snapshot?.proxyProfiles ?? []) m.set(p.id, p.name);
    return m;
  }, [snapshot?.proxyProfiles]);

  const fpNameMap = useMemo(() => {
    const m = new Map<string, string>();
    for (const f of snapshot?.fingerprintProfiles ?? []) m.set(f.id, f.name);
    return m;
  }, [snapshot?.fingerprintProfiles]);

  if (!snapshot) {
    return (
      <div
        data-testid={`platform-workbench-loading-${cleanPlatform}`}
        className="flex h-64 items-center justify-center text-xs"
        style={{ color: "var(--mote-text-tertiary)" }}
      >
        {loading ? "正在加载平台数据..." : "平台尚未就绪"}
      </div>
    );
  }

  const { descriptor } = snapshot;
  const privacyMode = snapshot.globalSettings.privacyMode;
  const recommendedId = snapshot.summary.recommended?.id;
  const activeProgress =
    progress && (!progress.platform || progress.platform === cleanPlatform) ? progress : null;

  const handleSwitch = async (id: string) => {
    try {
      const res = await switchAccount({
        platform: cleanPlatform,
        id,
        restartClient: snapshot.globalSettings.restartOnSwitch,
      });
      showMoteToast(res.message || `已切换至 ${res.accountLabel}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "切号失败");
    }
  };

  const handleRefresh = async (id: string) => {
    try {
      await refreshAccount(cleanPlatform, id, true);
      showMoteToast("配额已刷新");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "刷新配额失败");
    }
  };

  const handleImportLocal = async () => {
    try {
      await importLocal(cleanPlatform);
      showMoteToast("已从本机客户端导入账号");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "本机导入失败");
    }
  };

  const handleCheckinOne = async (id: string) => {
    try {
      const res = await performCheckin(cleanPlatform, id);
      showMoteToast(res.lastMessage || (res.checkedInToday ? "今日签到已完成" : "签到已提交"));
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "签到失败");
    }
  };

  const handleCheckinAll = async () => {
    try {
      const log = await performCheckinAll(cleanPlatform, "manual");
      showMoteToast(`批量签到完成：成功 ${log.successCount}，已签 ${log.alreadyCheckedCount}，失败 ${log.failedCount}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "批量签到失败");
    }
  };

  const handleOpenUsage = async (accountKey?: string) => {
    const ok = await openPlatformUsageWindow(env, cleanPlatform, accountKey || "all");
    if (!ok) {
      setSubTab("usage");
    }
  };

  const renderCard = (acc: PublicAccountEnvelope) => {
    const px = snapshot.accountProxies[acc.id];
    const proxyLabel =
      px?.mode === "profile" && px.profileId
        ? proxyNameMap.get(px.profileId)
        : px?.mode === "direct"
          ? "直连"
          : undefined;
    const fpId = snapshot.accountFingerprints[acc.id];
    const fingerprintLabel = fpId ? fpNameMap.get(fpId) : undefined;
    const usageSummary = usageSummaries[acc.id] ?? usageSummaries[acc.identity];

    const ctx = {
      account: acc,
      isActive: snapshot.activeAccountId === acc.id,
      isRecommended: recommendedId === acc.id,
      isSelected: selectedIds.includes(acc.id),
      isBusy: Boolean(busyIds[acc.id]),
      privacyMode,
      groupName: acc.groupId ? groupNameMap.get(acc.groupId) : undefined,
      proxyLabel,
      fingerprintLabel,
      usageSummary,
      onToggleSelect: () => toggleSelect(cleanPlatform, acc.id),
      onSwitch: () => void handleSwitch(acc.id),
      onRefresh: () => void handleRefresh(acc.id),
      onDelete: () => void deleteAccounts(cleanPlatform, [acc.id]),
      onOpenDetail: () => openDialog({ kind: "detail", platform: cleanPlatform, accountId: acc.id }),
      onOpenMeta: () => openDialog({ kind: "meta", platform: cleanPlatform, accountId: acc.id }),
      onOpenLaunch: () => openDialog({ kind: "launch", platform: cleanPlatform, accountId: acc.id }),
      onOpenUsage: descriptor.supportsUsage ? () => void handleOpenUsage(acc.identity) : undefined,
      onCheckin: descriptor.supportsCheckin ? () => void handleCheckinOne(acc.id) : undefined,
    };

    if (plugin?.renderAccountCard) {
      return plugin.renderAccountCard(ctx);
    }

    return <AccountCardFrame ctx={ctx} />;
  };

  const tabs: Array<{ id: WorkbenchSubTab; label: string; icon: React.ReactNode; badge?: number }> = [
    { id: "accounts", label: "账号池", icon: <Users size={13} />, badge: snapshot.accounts.length },
  ];
  if (descriptor.supportsMulti) {
    tabs.push({ id: "instances", label: "隔离多开", icon: <Layers size={13} />, badge: snapshot.instances.length });
  }
  tabs.push({ id: "automation", label: "自动守护", icon: <Shield size={13} /> });
  if (descriptor.supportsUsage) {
    tabs.push({ id: "usage", label: "用量统计", icon: <Activity size={13} /> });
  }

  return (
    <div
      data-testid={`platform-workbench-${cleanPlatform}`}
      className="flex flex-col gap-3.5 pb-6"
    >
      <PlatformHeaderBar
        snapshot={snapshot}
        refreshing={activeProgress?.status === "running"}
        toolbarExtra={
          <>
            {headerExtra}
            {plugin?.renderPlatformToolbarExtra?.({
              snapshot,
              refresh: async () => {
                await reload();
              },
            })}
          </>
        }
        onImportLocal={() => void handleImportLocal()}
        onOpenAdd={() => openDialog({ kind: "import", platform: cleanPlatform })}
        onRefreshAll={() => void refreshAll(cleanPlatform)}
        onCheckinAll={descriptor.supportsCheckin ? () => void handleCheckinAll() : undefined}
        onOpenUsage={descriptor.supportsUsage ? () => void handleOpenUsage() : undefined}
        onLaunchClient={() => void launchClient(cleanPlatform)}
        onStopClient={() => void stopClient(cleanPlatform)}
        onOpenExport={() => openDialog({ kind: "export", platform: cleanPlatform })}
        onOpenGroups={() => openDialog({ kind: "groups", platform: cleanPlatform })}
        onOpenTags={() => openDialog({ kind: "tags", platform: cleanPlatform })}
        onOpenHistory={() => openDialog({ kind: "history", platform: cleanPlatform })}
        onOpenRecycle={() => openDialog({ kind: "recycle", platform: cleanPlatform })}
        onOpenSettings={() => openDialog({ kind: "settings", platform: cleanPlatform })}
        onOpenProxies={() => openDialog({ kind: "proxies" })}
        onOpenFingerprints={() => openDialog({ kind: "fingerprints" })}
      />

      {activeProgress && <ProgressBanner progress={activeProgress} onDismiss={clearProgress} />}

      {/* 子视图切换条 */}
      <div className="flex flex-wrap items-center gap-1.5">
        {tabs.map((t) => {
          const active = subTab === t.id;
          return (
            <button
              key={t.id}
              type="button"
              onClick={() => setSubTab(t.id)}
              className="inline-flex items-center gap-1.5 rounded-[10px] px-3 py-1.5 text-xs font-medium cursor-pointer transition-colors"
              style={{
                backgroundColor: active ? "var(--mote-accent-soft)" : "var(--mote-surface)",
                color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                border: `1px solid ${active ? "var(--mote-accent)" : "var(--mote-border)"}`,
              }}
            >
              {t.icon}
              <span>{t.label}</span>
              {typeof t.badge === "number" && t.badge > 0 && (
                <span className="rounded-full px-1.5 text-[10px] font-mono">{t.badge}</span>
              )}
            </button>
          );
        })}
      </div>

      {subTab === "accounts" && (
        <>
          {aboveGrid}
          <AccountFilterBar
            descriptor={descriptor}
            accounts={snapshot.accounts}
            groups={snapshot.groups}
            tags={snapshot.tags}
            filter={filter}
            viewMode={viewMode}
            onPatchFilter={patchFilter}
            onResetFilter={resetFilter}
            onChangeViewMode={setViewMode}
          />
          <BatchActionBar
            selectedIds={selectedIds}
            totalVisible={visibleAccounts.length}
            groups={snapshot.groups}
            onSelectAll={() => selectAll(cleanPlatform, visibleAccounts.map((a) => a.id))}
            onClear={() => clearSelection(cleanPlatform)}
            onBatchRefresh={() => void batchRefresh(cleanPlatform, selectedIds, true)}
            onBatchAssignGroup={(gid) => void batchAssignGroup(cleanPlatform, selectedIds, gid)}
            onBatchExport={() => openDialog({ kind: "export", platform: cleanPlatform, accountIds: selectedIds })}
            onBatchDelete={() => void deleteAccounts(cleanPlatform, selectedIds)}
          />

          {visibleAccounts.length === 0 ? (
            <AIEmptyState
              descriptor={descriptor}
              filtered={snapshot.accounts.length > 0}
              onImportLocal={() => void handleImportLocal()}
              onOpenImport={() => openDialog({ kind: "import", platform: cleanPlatform })}
              onResetFilter={resetFilter}
            />
          ) : viewMode === "table" ? (
            <CompactAccountTable
              accounts={visibleAccounts}
              activeAccountId={snapshot.activeAccountId}
              privacyMode={privacyMode}
              busyIds={busyIds}
              onSwitch={(id) => void handleSwitch(id)}
              onRefresh={(id) => void handleRefresh(id)}
              onOpenDetail={(id) => openDialog({ kind: "detail", platform: cleanPlatform, accountId: id })}
            />
          ) : (
            <SortableAccountGrid
              accounts={visibleAccounts}
              dragEnabled={filter.sortBy === "priority"}
              compact={viewMode === "compact"}
              onReorder={(orderedIds) => void reorderAccounts(cleanPlatform, orderedIds)}
              renderCard={renderCard}
            />
          )}
        </>
      )}

      {subTab === "instances" && descriptor.supportsMulti && (
        <InstancesPanel
          snapshot={snapshot}
          onCreateInstance={() => openDialog({ kind: "instance_editor", platform: cleanPlatform })}
          onEditInstance={(instanceId) =>
            openDialog({ kind: "instance_editor", platform: cleanPlatform, instanceId })
          }
          onReload={async () => {
            await reload();
          }}
        />
      )}

      {subTab === "automation" && (
        <AutomationPanel
          snapshot={snapshot}
          customAutoGuardSection={plugin?.renderAutoGuardSection?.({
            platform: cleanPlatform,
            settings: snapshot.platformSettings,
            groups: snapshot.groups,
            accounts: snapshot.accounts,
            saving: savingGuard,
            onSave: async (next) => {
              setSavingGuard(true);
              try {
                await updatePlatformSettings(cleanPlatform, next as Record<string, unknown>);
                showMoteToast("自动守护策略已保存");
              } finally {
                setSavingGuard(false);
              }
            },
          })}
          onSavePlatformSettings={async (next) => {
            await updatePlatformSettings(cleanPlatform, next);
          }}
          onRunCheckinAll={descriptor.supportsCheckin ? handleCheckinAll : undefined}
          onReload={async () => {
            await reload();
          }}
        />
      )}

      {subTab === "usage" && descriptor.supportsUsage && (
        <div
          className="overflow-hidden rounded-[16px]"
          style={{ border: "1px solid var(--mote-border)", minHeight: 520 }}
        >
          <PlatformUsageView
            platform={cleanPlatform}
            env={env}
            privacyMode={privacyMode}
            onOpenSettings={() => openDialog({ kind: "settings", platform: cleanPlatform })}
          />
        </div>
      )}
    </div>
  );
};
