import React, { useState } from "react";
import {
  Archive,
  BarChart3,
  Eye,
  EyeOff,
  FolderInput,
  FolderKanban,
  Grid2x2,
  History,
  LayoutGrid,
  List,
  MoreHorizontal,
  Plus,
  RefreshCw,
  RotateCw,
  ScanSearch,
  Settings2,
  SlidersHorizontal,
  Tags,
  Trash2,
} from "lucide-react";
import type { AIPlatformId, AIPlatformScope, QuotaSummary } from "@mote/aihub-core";
import { MoteButton, MoteIconButton, MotePopover } from "@mote/core-design-system";
import type { AIHubViewMode } from "@mote/aihub-core";
import { AccountFilterPopover, type AccountFilterPopoverProps } from "./AccountFilterPopover";
import { PlatformMetaMap } from "@mote/aihub-core";
import { PlatformScopeTabs } from "./PlatformScopeTabs";
import {
  PlatformSubTabs,
  RegionFilterPill,
  ToolbarSearchPopover,
  WorkBuddyCheckinAllButton,
  type PlatformSubTabContext,
  type RegionFilterContext,
  type WorkBuddyCheckinContext,
} from "./PlatformToolbarControls";

export type { PlatformSubTabContext, RegionFilterContext, WorkBuddyCheckinContext };

export type ToolbarFilterConfig = Omit<AccountFilterPopoverProps, "activePlatform"> & {
  readonly visible?: boolean;
};

const ViewModeLabels: Record<AIHubViewMode, string> = {
  grid: "卡片",
  compact: "紧凑",
  list: "列表",
};

export interface AIHubToolbarProps {
  readonly activePlatform: AIPlatformScope;
  readonly hiddenPlatforms?: readonly AIPlatformId[];
  readonly viewMode: AIHubViewMode;
  readonly privacyMode: boolean;
  readonly refreshingAll: boolean;
  readonly reconciling: boolean;
  readonly searchQuery: string;
  readonly summary?: QuotaSummary;
  readonly subTabContext?: PlatformSubTabContext;
  readonly regionFilter?: RegionFilterContext;
  readonly workBuddyCheckin?: WorkBuddyCheckinContext;
  readonly filterConfig?: ToolbarFilterConfig;
  readonly onSelectPlatform: (scope: AIPlatformScope) => void;
  readonly onTogglePlatformHidden?: (platform: AIPlatformId) => void;
  readonly onSetVisiblePlatformCount?: (count: number) => void;
  readonly onShowAllPlatforms?: () => void;
  readonly onSearchChange: (q: string) => void;
  readonly onToggleViewMode: () => void;
  readonly onTogglePrivacy: () => void;
  readonly onRefreshAll: () => void;
  readonly onOpenImport: () => void;
  readonly onImportAllLocal: () => void;
  readonly onOpenBackupExport: () => void;
  readonly onOpenRecycleBin: () => void;
  readonly onOpenSwitchHistory: () => void;
  readonly onReconcileLocal: () => void;
  readonly onOpenGroupManager?: () => void;
  readonly onOpenTagManager?: () => void;
  readonly canRestartClient?: boolean;
  readonly onRestartClient?: () => void;
  readonly onOpenAntigravityUsage?: () => void;
  readonly onOpenPlatformUsage?: (platform: AIPlatformId) => void;
  readonly refreshStrategyBadge?: string;
  readonly onOpenRefreshStrategy?: () => void;
  readonly onOpenSettings: () => void;
}

export const AIHubToolbar: React.FC<AIHubToolbarProps> = ({
  activePlatform,
  hiddenPlatforms,
  viewMode,
  privacyMode,
  refreshingAll,
  reconciling,
  searchQuery,
  summary,
  subTabContext,
  regionFilter,
  workBuddyCheckin,
  filterConfig,
  onSelectPlatform,
  onTogglePlatformHidden,
  onSetVisiblePlatformCount,
  onShowAllPlatforms,
  onSearchChange,
  onToggleViewMode,
  onTogglePrivacy,
  onRefreshAll,
  onOpenImport,
  onImportAllLocal,
  onOpenBackupExport,
  onOpenRecycleBin,
  onOpenSwitchHistory,
  onReconcileLocal,
  onOpenGroupManager,
  onOpenTagManager,
  canRestartClient,
  onRestartClient,
  onOpenAntigravityUsage,
  onOpenPlatformUsage,
  refreshStrategyBadge,
  onOpenRefreshStrategy,
  onOpenSettings,
}) => {
  const [menuOpen, setMenuOpen] = useState(false);

  const recycledCount = summary?.recycledCount ?? 0;
  const showFilterPopover = Boolean(filterConfig && filterConfig.visible !== false);

  return (
    <div
      data-testid="aihub-toolbar"
      className="flex shrink-0 flex-wrap items-center justify-between gap-x-2 gap-y-1.5 rounded-[14px] px-2.5 py-2"
      style={{
        backgroundColor: "var(--mote-surface)",
        border: "1px solid var(--mote-border)",
        boxShadow: "var(--mote-shadow-card)",
      }}
    >
      {/* 左侧导航区：总览 + 外露平台 + 末尾管理/折叠切换入口 */}
      <PlatformScopeTabs
        activePlatform={activePlatform}
        hiddenPlatforms={hiddenPlatforms}
        summary={summary}
        onSelectPlatform={onSelectPlatform}
        onTogglePlatformHidden={onTogglePlatformHidden}
        onSetVisiblePlatformCount={onSetVisiblePlatformCount}
        onShowAllPlatforms={onShowAllPlatforms}
      />

      {/* 右侧功能区：全签 + 配置（筛选/排序）+ 子页签 + 搜索图标弹窗 + 隐私/刷新 + 导入 + 更多 */}
      <div className="ml-auto flex max-w-full flex-wrap items-center justify-end gap-1.5">
        {workBuddyCheckin && <WorkBuddyCheckinAllButton context={workBuddyCheckin} />}

        {showFilterPopover && filterConfig && (
          <AccountFilterPopover
            activePlatform={activePlatform}
            groups={filterConfig.groups}
            allTags={filterConfig.allTags}
            availableTiers={filterConfig.availableTiers}
            tierCounts={filterConfig.tierCounts}
            groupCounts={filterConfig.groupCounts}
            tagCounts={filterConfig.tagCounts}
            groupFilters={filterConfig.groupFilters}
            tierFilters={filterConfig.tierFilters}
            healthFilters={filterConfig.healthFilters}
            tagFilters={filterConfig.tagFilters}
            sortBy={filterConfig.sortBy}
            currentFirst={filterConfig.currentFirst}
            presets={filterConfig.presets}
            activePresetId={filterConfig.activePresetId}
            onToggleGroup={filterConfig.onToggleGroup}
            onToggleTier={filterConfig.onToggleTier}
            onToggleHealth={filterConfig.onToggleHealth}
            onToggleTag={filterConfig.onToggleTag}
            onClearGroups={filterConfig.onClearGroups}
            onClearTiers={filterConfig.onClearTiers}
            onClearHealth={filterConfig.onClearHealth}
            onClearTags={filterConfig.onClearTags}
            onSortChange={filterConfig.onSortChange}
            onToggleCurrentFirst={filterConfig.onToggleCurrentFirst}
            onSelectPreset={filterConfig.onSelectPreset}
            onSavePreset={filterConfig.onSavePreset}
            onDeletePreset={filterConfig.onDeletePreset}
            onResetFilters={filterConfig.onResetFilters}
            onOpenGroupManager={filterConfig.onOpenGroupManager}
            onOpenTagManager={filterConfig.onOpenTagManager}
          />
        )}

        {regionFilter && <RegionFilterPill context={regionFilter} />}

        {subTabContext && <PlatformSubTabs context={subTabContext} />}

        <ToolbarSearchPopover value={searchQuery} onChange={onSearchChange} />

        <div className="flex shrink-0 items-center gap-1.5" data-testid="aihub-toolbar-actions">
          {/* 仅保留隐私脱敏 + 刷新全部，视图切换与悬浮窗收至更多菜单 */}
          <div className="flex shrink-0 items-center gap-1" data-testid="aihub-toolbar-utility-actions">
            <MoteIconButton
              title={privacyMode ? "关闭隐私脱敏" : "开启隐私脱敏"}
              aria-label="切换隐私脱敏模式"
              data-testid="ai-toggle-privacy"
              active={privacyMode}
              onClick={onTogglePrivacy}
            >
              {privacyMode ? <EyeOff size={14} /> : <Eye size={14} />}
            </MoteIconButton>
            <MoteIconButton
              title="手动刷新配额（先按序刷新当前可见账号，再刷新已筛选隐藏账号）"
              aria-label="刷新配额"
              data-testid="ai-refresh-all"
              disabled={refreshingAll}
              onClick={onRefreshAll}
            >
              <RefreshCw size={14} className={refreshingAll ? "animate-spin" : ""} />
            </MoteIconButton>
          </div>

          {/* 导入/添加主按钮 + ··· 更多菜单 */}
          <div className="relative flex shrink-0 items-center gap-1.5">
            <MoteButton
              size="sm"
              variant="primary"
              data-testid="ai-add-account"
              icon={<Plus size={14} />}
              onClick={onOpenImport}
            >
              <span>导入</span>
              <span className="hidden xl:inline"> / 添加</span>
            </MoteButton>
            <MotePopover
              open={menuOpen}
              onOpenChange={setMenuOpen}
              side="bottom"
              align="end"
              sideOffset={8}
              role="menu"
              ariaLabel="更多操作与设置"
              testId="ai-more-dropdown"
              contentClassName="flex w-[224px] flex-col gap-0.5 rounded-[12px] p-1.5"
              contentStyle={{
                backgroundColor: "var(--mote-surface)",
                border: "1px solid var(--mote-border)",
                boxShadow: "var(--mote-shadow-float)",
              }}
              trigger={
                <MoteIconButton
                  title="更多操作、视图、悬浮卡与设置"
                  aria-label="更多操作与设置"
                  data-testid="ai-more-menu"
                  active={menuOpen}
                >
                  <MoreHorizontal size={15} />
                </MoteIconButton>
              }
            >
                <MenuItem
                  icon={
                    viewMode === "grid" ? (
                      <LayoutGrid size={13} />
                    ) : viewMode === "compact" ? (
                      <Grid2x2 size={13} />
                    ) : (
                      <List size={13} />
                    )
                  }
                  label="切换展示视图"
                  badge={ViewModeLabels[viewMode]}
                  testId="ai-toggle-view"
                  onClick={() => {
                    setMenuOpen(false);
                    onToggleViewMode();
                  }}
                />
                {activePlatform !== "all" && (onOpenPlatformUsage || (activePlatform === "antigravity" && onOpenAntigravityUsage)) && (
                  <MenuItem
                    icon={<BarChart3 size={13} />}
                    label={
                      activePlatform === "kiro"
                        ? "Kiro Credits 扣减账本"
                        : `${PlatformMetaMap[activePlatform].label} 用量统计`
                    }
                    testId={activePlatform === "antigravity" ? "ai-open-ag-usage" : `ai-open-usage-${activePlatform}`}
                    onClick={() => {
                      setMenuOpen(false);
                      if (onOpenPlatformUsage) onOpenPlatformUsage(activePlatform);
                      else if (activePlatform === "antigravity" && onOpenAntigravityUsage) onOpenAntigravityUsage();
                    }}
                  />
                )}
                {onOpenRefreshStrategy && (
                  <MenuItem
                    icon={<SlidersHorizontal size={13} />}
                    label="额度刷新与本地计算"
                    badge={refreshStrategyBadge}
                    testId="ai-open-refresh-strategy"
                    onClick={() => {
                      setMenuOpen(false);
                      onOpenRefreshStrategy();
                    }}
                  />
                )}
                <div className="my-0.5" style={{ borderTop: "1px solid var(--mote-border)" }} />
                <MenuItem
                  icon={<FolderInput size={13} />}
                  label="一键读取本机全部客户端"
                  onClick={() => {
                    setMenuOpen(false);
                    onImportAllLocal();
                  }}
                />
                <MenuItem
                  icon={<Archive size={13} />}
                  label="备份管理与安全导出"
                  testId="ai-menu-backup"
                  onClick={() => {
                    setMenuOpen(false);
                    onOpenBackupExport();
                  }}
                />
                <div className="my-0.5" style={{ borderTop: "1px solid var(--mote-border)" }} />
                <MenuItem
                  icon={<Trash2 size={13} />}
                  label="加密回收站"
                  badge={recycledCount > 0 ? String(recycledCount) : undefined}
                  testId="ai-menu-recycle"
                  onClick={() => {
                    setMenuOpen(false);
                    onOpenRecycleBin();
                  }}
                />
                <MenuItem
                  icon={<History size={13} />}
                  label="切号审计与快照回滚"
                  testId="ai-menu-history"
                  onClick={() => {
                    setMenuOpen(false);
                    onOpenSwitchHistory();
                  }}
                />
                <MenuItem
                  icon={<ScanSearch size={13} />}
                  label={reconciling ? "正在重新对账本机..." : "重新对账本机登录态"}
                  onClick={() => {
                    setMenuOpen(false);
                    onReconcileLocal();
                  }}
                />
                {onOpenGroupManager && (
                  <MenuItem
                    icon={<FolderKanban size={13} />}
                    label="管理账号分组"
                    testId="ai-menu-groups"
                    onClick={() => {
                      setMenuOpen(false);
                      onOpenGroupManager();
                    }}
                  />
                )}
                {onOpenTagManager && (
                  <MenuItem
                    icon={<Tags size={13} />}
                    label="管理自定义标签"
                    testId="ai-menu-tags"
                    onClick={() => {
                      setMenuOpen(false);
                      onOpenTagManager();
                    }}
                  />
                )}
                {canRestartClient && onRestartClient && activePlatform !== "all" && (
                  <MenuItem
                    icon={<RotateCw size={13} />}
                    label={`安全重启 ${PlatformMetaMap[activePlatform].label} 客户端`}
                    testId="ai-menu-restart-client"
                    onClick={() => {
                      setMenuOpen(false);
                      onRestartClient();
                    }}
                  />
                )}
                <div className="my-0.5" style={{ borderTop: "1px solid var(--mote-border)" }} />
                <MenuItem
                  icon={<Settings2 size={13} />}
                  label="联动、路径与签到设置"
                  testId="ai-open-settings"
                  onClick={() => {
                    setMenuOpen(false);
                    onOpenSettings();
                  }}
                />
            </MotePopover>
          </div>
        </div>
      </div>
    </div>
  );
};

const MenuItem: React.FC<{
  readonly icon: React.ReactNode;
  readonly label: string;
  readonly badge?: string;
  readonly testId?: string;
  readonly onClick: () => void;
}> = ({ icon, label, badge, testId, onClick }) => (
  <button
    type="button"
    role="menuitem"
    data-testid={testId}
    onClick={onClick}
    className="flex items-center justify-between gap-2 rounded-[8px] px-2.5 py-2 text-left text-xs font-medium cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
    style={{ color: "var(--mote-text-primary)" }}
  >
    <span className="flex items-center gap-2">
      {icon}
      <span>{label}</span>
    </span>
    {badge && (
      <span
        className="inline-flex h-4 min-w-[16px] items-center justify-center rounded-full px-1 font-mono text-[10px] font-semibold tabular-nums"
        style={{ backgroundColor: "var(--mote-accent-soft)", color: "var(--mote-accent)" }}
      >
        {badge}
      </span>
    )}
  </button>
);
