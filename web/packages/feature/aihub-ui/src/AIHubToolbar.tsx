import React, { useEffect, useRef, useState } from "react";
import {
  Archive,
  Eye,
  EyeOff,
  FolderInput,
  FolderKanban,
  Grid2x2,
  History,
  LayoutGrid,
  List,
  MoreHorizontal,
  PictureInPicture2,
  Plus,
  RefreshCw,
  RotateCw,
  ScanSearch,
  Settings2,
  Trash2,
} from "lucide-react";
import type { AIPlatformScope, QuotaSummary } from "@mote/domain";
import { MoteButton, MoteIconButton, MoteSearchInput } from "@mote/core-design-system";
import type { AIHubViewMode } from "./AIHubState";

const ScopeTabs: readonly { readonly id: AIPlatformScope; readonly label: string }[] = [
  { id: "all", label: "总览" },
  { id: "codex", label: "Codex" },
  { id: "antigravity", label: "Antigravity" },
  { id: "workbuddy", label: "WorkBuddy" },
];

export interface AIHubToolbarProps {
  readonly activePlatform: AIPlatformScope;
  readonly viewMode: AIHubViewMode;
  readonly privacyMode: boolean;
  readonly refreshingAll: boolean;
  readonly reconciling: boolean;
  readonly searchQuery: string;
  readonly summary?: QuotaSummary;
  readonly floatingCardVisible?: boolean;
  readonly onSelectPlatform: (scope: AIPlatformScope) => void;
  readonly onSearchChange: (q: string) => void;
  readonly onToggleViewMode: () => void;
  readonly onTogglePrivacy: () => void;
  readonly onRefreshAll: () => void;
  readonly onToggleFloatingCard?: () => void;
  readonly onOpenImport: () => void;
  readonly onImportAllLocal: () => void;
  readonly onOpenBackupExport: () => void;
  readonly onOpenRecycleBin: () => void;
  readonly onOpenSwitchHistory: () => void;
  readonly onReconcileLocal: () => void;
  readonly onOpenGroupManager?: () => void;
  readonly canRestartClient?: boolean;
  readonly onRestartClient?: () => void;
  readonly onOpenSettings: () => void;
}

export const AIHubToolbar: React.FC<AIHubToolbarProps> = ({
  activePlatform,
  viewMode,
  privacyMode,
  refreshingAll,
  reconciling,
  searchQuery,
  summary,
  floatingCardVisible,
  onSelectPlatform,
  onSearchChange,
  onToggleViewMode,
  onTogglePrivacy,
  onRefreshAll,
  onToggleFloatingCard,
  onOpenImport,
  onImportAllLocal,
  onOpenBackupExport,
  onOpenRecycleBin,
  onOpenSwitchHistory,
  onReconcileLocal,
  onOpenGroupManager,
  canRestartClient,
  onRestartClient,
  onOpenSettings,
}) => {
  const [menuOpen, setMenuOpen] = useState(false);
  const menuRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (!menuOpen) return;
    const onDocDown = (e: MouseEvent) => {
      if (menuRef.current && !menuRef.current.contains(e.target as Node)) {
        setMenuOpen(false);
      }
    };
    document.addEventListener("mousedown", onDocDown);
    return () => document.removeEventListener("mousedown", onDocDown);
  }, [menuOpen]);

  const recycledCount = summary?.recycledCount ?? 0;

  return (
    <div
      data-testid="aihub-toolbar"
      className="flex shrink-0 flex-nowrap items-center justify-between gap-2 rounded-[14px] px-2.5 py-2"
      style={{
        backgroundColor: "var(--mote-surface)",
        border: "1px solid var(--mote-border)",
        boxShadow: "var(--mote-shadow-card)",
      }}
    >
      {/* 组 1：三平台分段切换 */}
      <div
        role="tablist"
        aria-label="AI 平台切换"
        className="inline-flex shrink-0 flex-nowrap items-center gap-0.5 rounded-full p-0.5"
        style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
      >
        {ScopeTabs.map((tab) => {
          const active = activePlatform === tab.id;
          return (
            <button
              key={tab.id}
              type="button"
              role="tab"
              aria-selected={active}
              data-testid={`ai-tab-${tab.id}`}
              onClick={() => onSelectPlatform(tab.id)}
              className="mote-focus-ring inline-flex h-7 shrink-0 items-center rounded-full px-3 text-xs font-medium whitespace-nowrap cursor-pointer transition-colors"
              style={{
                backgroundColor: active ? "var(--mote-surface)" : "transparent",
                color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                boxShadow: active ? "var(--mote-shadow-pill)" : "none",
              }}
            >
              <span>{tab.label}</span>
            </button>
          );
        })}
      </div>

      {/* 组 2：搜索框 */}
      <MoteSearchInput
        value={searchQuery}
        onChange={onSearchChange}
        placeholder="搜索账号、套餐、标签或备注..."
        ariaLabel="搜索 AI 账号"
        className="min-w-[88px] max-w-[220px] flex-1"
      />

      {/* 右侧操作组：视图切换 + 隐私脱敏 + 刷新全部紧邻导入按钮左侧 */}
      <div className="flex shrink-0 items-center gap-1.5" data-testid="aihub-toolbar-actions">
        {/* 组 3：视图切换 + 隐私脱敏 + 刷新全部 (+ 悬浮窗) */}
        <div className="flex shrink-0 items-center gap-1" data-testid="aihub-toolbar-utility-actions">
          <MoteIconButton
            title={
              viewMode === "grid"
                ? "当前：卡片视图（点击切紧凑视图）"
                : viewMode === "compact"
                  ? "当前：紧凑视图（点击切列表视图）"
                  : "当前：列表视图（点击切卡片视图）"
            }
            aria-label="切换卡片、紧凑与列表视图"
            data-testid="ai-toggle-view"
            onClick={onToggleViewMode}
          >
            {viewMode === "grid" ? (
              <LayoutGrid size={14} />
            ) : viewMode === "compact" ? (
              <Grid2x2 size={14} />
            ) : (
              <List size={14} />
            )}
          </MoteIconButton>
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
            title="刷新当前可见账号配额"
            aria-label="刷新配额"
            data-testid="ai-refresh-all"
            disabled={refreshingAll}
            onClick={onRefreshAll}
          >
            <RefreshCw size={14} className={refreshingAll ? "animate-spin" : ""} />
          </MoteIconButton>
          {onToggleFloatingCard && (
            <MoteIconButton
              title={floatingCardVisible ? "隐藏置顶悬浮额度卡" : "打开置顶悬浮额度卡"}
              aria-label="切换置顶悬浮额度卡"
              data-testid="ai-toggle-floating"
              active={floatingCardVisible}
              onClick={onToggleFloatingCard}
            >
              <PictureInPicture2 size={14} />
            </MoteIconButton>
          )}
        </div>

        {/* 组 4：导入/添加主按钮 + ··· 更多菜单 */}
        <div className="relative flex shrink-0 items-center gap-1.5" ref={menuRef}>
          <MoteButton
            size="sm"
            variant="primary"
            data-testid="ai-add-account"
            icon={<Plus size={14} />}
            onClick={onOpenImport}
          >
            <span>导入</span>
            <span className="hidden lg:inline"> / 添加</span>
          </MoteButton>
          <MoteIconButton
            title="更多操作、备份、回收站与设置"
            aria-label="更多操作与设置"
            data-testid="ai-more-menu"
            active={menuOpen}
            onClick={() => setMenuOpen((v) => !v)}
          >
            <MoreHorizontal size={15} />
          </MoteIconButton>

          {menuOpen && (
            <div
              role="menu"
              data-testid="ai-more-dropdown"
              className="mote-animate-panel absolute right-0 top-10 z-50 flex w-[206px] flex-col gap-0.5 rounded-[12px] p-1.5"
              style={{
                backgroundColor: "var(--mote-surface)",
                border: "1px solid var(--mote-border)",
                boxShadow: "var(--mote-shadow-float)",
              }}
            >
              <MenuItem
                icon={<FolderInput size={13} />}
                label="一键读取本机全部客户端"
                onClick={() => {
                  setMenuOpen(false);
                  onImportAllLocal();
                }}
              />
              {onToggleFloatingCard && (
                <MenuItem
                  icon={<PictureInPicture2 size={13} />}
                  label={floatingCardVisible ? "隐藏置顶悬浮额度卡" : "打开置顶悬浮额度卡"}
                  onClick={() => {
                    setMenuOpen(false);
                    onToggleFloatingCard();
                  }}
                />
              )}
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
              {canRestartClient && onRestartClient && activePlatform !== "all" && (
                <MenuItem
                  icon={<RotateCw size={13} />}
                  label={`安全重启 ${ScopeTabs.find((t) => t.id === activePlatform)?.label ?? ""} 客户端`}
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
                label="刷新、联动与签到设置"
                testId="ai-open-settings"
                onClick={() => {
                  setMenuOpen(false);
                  onOpenSettings();
                }}
              />
            </div>
          )}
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
