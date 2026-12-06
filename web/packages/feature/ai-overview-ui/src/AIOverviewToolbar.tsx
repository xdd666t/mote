import React, { useState } from "react";
import {
  Archive,
  CalendarCheck2,
  Eye,
  EyeOff,
  FolderInput,
  FolderKanban,
  History,
  MoreHorizontal,
  Plus,
  RefreshCw,
  ScanSearch,
  Settings2,
  SlidersHorizontal,
  Tags,
  Trash2,
} from "lucide-react";
import { formatCredits, type CheckinPlatformId, type QuotaSummary } from "@mote/aihub-core";
import { ToolbarMenuItem, ToolbarSearchPopover } from "@mote/aihub-workbench";
import { MoteButton, MoteIconButton, MotePopover } from "@mote/core-design-system";

export interface AIOverviewToolbarProps {
  readonly summary?: QuotaSummary;
  readonly traeCNCount: number;
  readonly qoderCNCount: number;
  readonly privacyMode: boolean;
  readonly refreshingAll: boolean;
  readonly reconciling: boolean;
  readonly batchBusy: boolean;
  readonly searchQuery: string;
  readonly refreshStrategyBadge?: string;
  readonly onSearchChange: (q: string) => void;
  readonly onTogglePrivacy: () => void;
  readonly onRefreshAll: () => void;
  readonly onOpenImport: () => void;
  readonly onImportAllLocal: () => void;
  readonly onOpenBackupExport: () => void;
  readonly onOpenRecycleBin: () => void;
  readonly onOpenSwitchHistory: () => void;
  readonly onReconcileLocal: () => void;
  readonly onOpenGroupManager: () => void;
  readonly onOpenTagManager: () => void;
  readonly onOpenRefreshStrategy: () => void;
  readonly onOpenSettings: () => void;
  readonly onCheckinAllWorkBuddy: () => void;
  readonly onCheckinAllPlatform: (platform: CheckinPlatformId) => void;
}

export const AIOverviewToolbar: React.FC<AIOverviewToolbarProps> = ({
  summary,
  traeCNCount,
  qoderCNCount,
  privacyMode,
  refreshingAll,
  reconciling,
  batchBusy,
  searchQuery,
  refreshStrategyBadge,
  onSearchChange,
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
  onOpenRefreshStrategy,
  onOpenSettings,
  onCheckinAllWorkBuddy,
  onCheckinAllPlatform,
}) => {
  const [menuOpen, setMenuOpen] = useState(false);
  const recycledCount = summary?.recycledCount ?? 0;

  return (
    <div
      data-testid="ai-overview-toolbar"
      className="flex shrink-0 flex-wrap items-center justify-between gap-x-3 gap-y-1.5 rounded-[14px] px-3 py-2"
      style={{
        backgroundColor: "var(--mote-surface)",
        border: "1px solid var(--mote-border)",
        boxShadow: "var(--mote-shadow-card)",
      }}
    >
      {/* 左侧：全平台紧凑健康态势摘要 */}
      <div className="flex flex-wrap items-center gap-3 text-xs" data-testid="ai-overview-summary-pills">
        <SummaryStat label="纳管账号" value={String(summary?.totalAccounts ?? 0)} />
        <SummaryStat label="健康" value={String(summary?.healthyAccounts ?? 0)} tone="success" />
        {(summary?.lowQuotaAccounts ?? 0) > 0 && (
          <SummaryStat label="低额预警" value={String(summary?.lowQuotaAccounts ?? 0)} tone="warning" />
        )}
        {(summary?.needsReauthAccounts ?? 0) > 0 && (
          <SummaryStat label="待处理" value={String(summary?.needsReauthAccounts ?? 0)} tone="danger" />
        )}
        {(summary?.workBuddyCount ?? 0) > 0 && (
          <SummaryStat
            label="WB 积分"
            value={formatCredits(summary?.workBuddyTotalLeft)}
            extra={
              (summary?.workBuddyExpiring ?? 0) > 0
                ? `24h到期 ${formatCredits(summary?.workBuddyExpiring)}`
                : undefined
            }
            tone={(summary?.workBuddyExpiring ?? 0) > 0 ? "warning" : "neutral"}
          />
        )}
      </div>

      {/* 右侧：签到快捷按钮 + 跨平台搜索 + 隐私/刷新 + 导入 + 更多 */}
      <div className="ml-auto flex max-w-full flex-wrap items-center justify-end gap-1.5">
        {(summary?.workBuddyCount ?? 0) > 0 && (
          <MoteButton
            size="sm"
            variant="secondary"
            disabled={batchBusy}
            icon={<CalendarCheck2 size={12} />}
            onClick={onCheckinAllWorkBuddy}
          >
            WB 全签 ({summary?.workBuddyCheckedIn ?? 0}/{summary?.workBuddyCount ?? 0})
          </MoteButton>
        )}
        {traeCNCount > 0 && (
          <MoteButton
            size="sm"
            variant="secondary"
            disabled={batchBusy}
            icon={<CalendarCheck2 size={12} />}
            onClick={() => onCheckinAllPlatform("trae")}
          >
            Trae CN 全签 ({summary?.traeCheckedIn ?? 0}/{traeCNCount})
          </MoteButton>
        )}
        {qoderCNCount > 0 && (
          <MoteButton
            size="sm"
            variant="secondary"
            disabled={batchBusy}
            icon={<CalendarCheck2 size={12} />}
            onClick={() => onCheckinAllPlatform("qoder")}
          >
            Qoder CN 全签 ({summary?.qoderCheckedIn ?? 0}/{qoderCNCount})
          </MoteButton>
        )}

        <ToolbarSearchPopover value={searchQuery} onChange={onSearchChange} />

        <div className="flex shrink-0 items-center gap-1.5" data-testid="aihub-toolbar-actions">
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
              title="手动刷新全部平台配额"
              aria-label="刷新全部平台配额"
              data-testid="ai-refresh-all"
              disabled={refreshingAll}
              onClick={onRefreshAll}
            >
              <RefreshCw size={14} className={refreshingAll ? "animate-spin" : ""} />
            </MoteIconButton>
          </div>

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
                title="更多操作与全局设置"
                aria-label="更多操作与设置"
                data-testid="ai-more-menu"
                active={menuOpen}
              >
                <MoreHorizontal size={15} />
              </MoteIconButton>
            }
          >
            <ToolbarMenuItem
              icon={<SlidersHorizontal size={13} />}
              label="额度刷新与本地计算"
              badge={refreshStrategyBadge}
              testId="ai-open-refresh-strategy"
              onClick={() => {
                setMenuOpen(false);
                onOpenRefreshStrategy();
              }}
            />
            <div className="my-0.5" style={{ borderTop: "1px solid var(--mote-border)" }} />
            <ToolbarMenuItem
              icon={<FolderInput size={13} />}
              label="一键读取本机全部客户端"
              onClick={() => {
                setMenuOpen(false);
                onImportAllLocal();
              }}
            />
            <ToolbarMenuItem
              icon={<Archive size={13} />}
              label="备份管理与安全导出"
              testId="ai-menu-backup"
              onClick={() => {
                setMenuOpen(false);
                onOpenBackupExport();
              }}
            />
            <div className="my-0.5" style={{ borderTop: "1px solid var(--mote-border)" }} />
            <ToolbarMenuItem
              icon={<Trash2 size={13} />}
              label="加密回收站"
              badge={recycledCount > 0 ? String(recycledCount) : undefined}
              testId="ai-menu-recycle"
              onClick={() => {
                setMenuOpen(false);
                onOpenRecycleBin();
              }}
            />
            <ToolbarMenuItem
              icon={<History size={13} />}
              label="切号审计与快照回滚"
              testId="ai-menu-history"
              onClick={() => {
                setMenuOpen(false);
                onOpenSwitchHistory();
              }}
            />
            <ToolbarMenuItem
              icon={<ScanSearch size={13} />}
              label={reconciling ? "正在重新对账本机..." : "重新对账本机登录态"}
              onClick={() => {
                setMenuOpen(false);
                onReconcileLocal();
              }}
            />
            <ToolbarMenuItem
              icon={<FolderKanban size={13} />}
              label="管理账号分组"
              testId="ai-menu-groups"
              onClick={() => {
                setMenuOpen(false);
                onOpenGroupManager();
              }}
            />
            <ToolbarMenuItem
              icon={<Tags size={13} />}
              label="管理自定义标签"
              testId="ai-menu-tags"
              onClick={() => {
                setMenuOpen(false);
                onOpenTagManager();
              }}
            />
            <div className="my-0.5" style={{ borderTop: "1px solid var(--mote-border)" }} />
            <ToolbarMenuItem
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
  );
};

const SummaryStat: React.FC<{
  readonly label: string;
  readonly value: string;
  readonly extra?: string;
  readonly tone?: "neutral" | "success" | "warning" | "danger";
}> = ({ label, value, extra, tone = "neutral" }) => {
  const color =
    tone === "success"
      ? "var(--mote-success)"
      : tone === "warning"
        ? "var(--mote-warning)"
        : tone === "danger"
          ? "var(--mote-danger)"
          : "var(--mote-text-primary)";
  return (
    <div className="inline-flex items-baseline gap-1.5">
      <span className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
        {label}
      </span>
      <span className="font-mono text-[13px] font-bold tabular-nums" style={{ color }}>
        {value}
      </span>
      {extra && (
        <span className="font-mono text-[10px] tabular-nums" style={{ color: "var(--mote-warning)" }}>
          ({extra})
        </span>
      )}
    </div>
  );
};
