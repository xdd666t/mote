import React from "react";
import {
  Activity,
  CalendarCheck2,
  Download,
  History,
  MoreHorizontal,
  Play,
  Plus,
  RefreshCw,
  Settings2,
  Shield,
  Square,
  Trash2,
  Upload,
} from "lucide-react";
import {
  MoteBadge,
  MoteButton,
  MoteDropdownMenu,
  MoteDropdownMenuContent,
  MoteDropdownMenuItem,
  MoteDropdownMenuSeparator,
  MoteDropdownMenuTrigger,
} from "@mote/core-design-system";
import {
  PlatformBrandIcon,
  type PlatformSnapshot,
} from "@mote/ai-sdk";

export interface PlatformHeaderBarProps {
  readonly snapshot: PlatformSnapshot;
  readonly refreshing?: boolean;
  readonly toolbarExtra?: React.ReactNode;
  readonly onImportLocal: () => void;
  readonly onOpenAdd: () => void;
  readonly onRefreshAll: () => void;
  readonly onCheckinAll?: () => void;
  readonly onOpenUsage?: () => void;
  readonly onLaunchClient: () => void;
  readonly onStopClient: () => void;
  readonly onOpenExport: () => void;
  readonly onOpenGroups: () => void;
  readonly onOpenTags: () => void;
  readonly onOpenHistory: () => void;
  readonly onOpenRecycle: () => void;
  readonly onOpenSettings: () => void;
  readonly onOpenProxies: () => void;
  readonly onOpenFingerprints: () => void;
}

export const PlatformHeaderBar: React.FC<PlatformHeaderBarProps> = ({
  snapshot,
  refreshing = false,
  toolbarExtra,
  onImportLocal,
  onOpenAdd,
  onRefreshAll,
  onCheckinAll,
  onOpenUsage,
  onLaunchClient,
  onStopClient,
  onOpenExport,
  onOpenGroups,
  onOpenTags,
  onOpenHistory,
  onOpenRecycle,
  onOpenSettings,
  onOpenProxies,
  onOpenFingerprints,
}) => {
  const { descriptor, summary, client } = snapshot;

  return (
    <header
      data-testid={`platform-header-${descriptor.id}`}
      className="flex flex-wrap items-center justify-between gap-3 rounded-[16px] px-4 py-3.5"
      style={{
        backgroundColor: "var(--mote-surface)",
        border: "1px solid var(--mote-border)",
      }}
    >
      {/* 左侧品牌标题 + 客户端状态 */}
      <div className="flex min-w-0 items-center gap-3">
        <div
          className="flex h-10 w-10 shrink-0 items-center justify-center rounded-[12px]"
          style={{
            backgroundColor: "var(--mote-surface-subtle)",
            color: descriptor.brandColorLight,
            border: "1px solid var(--mote-border)",
          }}
        >
          <PlatformBrandIcon platformId={descriptor.id} descriptor={descriptor} size={20} />
        </div>
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <h1 className="text-[15px] font-semibold tracking-tight" style={{ color: "var(--mote-text-primary)" }}>
              {descriptor.displayName}
            </h1>
            <MoteBadge tone="neutral">{summary.total} 账号</MoteBadge>
            <MoteBadge tone={client.running ? "success" : client.detected ? "accent" : "neutral"}>
              {client.running ? "客户端运行中" : client.detected ? "已检测到客户端" : "未检测到本机端"}
            </MoteBadge>
            {summary.needsReauth > 0 && (
              <MoteBadge tone="danger">{summary.needsReauth} 需重登</MoteBadge>
            )}
          </div>
          <p className="mt-0.5 truncate text-[11.5px]" style={{ color: "var(--mote-text-tertiary)" }}>
            {descriptor.subtitle}
          </p>
        </div>
      </div>

      {/* 右侧高频操作栏 */}
      <div className="flex flex-wrap items-center gap-1.5">
        {toolbarExtra}
        <MoteButton size="sm" variant="primary" icon={<Plus size={13} />} onClick={onOpenAdd}>
          添加账号
        </MoteButton>
        <MoteButton size="sm" variant="secondary" icon={<Download size={13} />} onClick={onImportLocal}>
          本机导入
        </MoteButton>
        <MoteButton
          size="sm"
          variant="secondary"
          disabled={refreshing}
          icon={<RefreshCw size={13} className={refreshing ? "animate-spin" : ""} />}
          onClick={onRefreshAll}
        >
          刷新全部
        </MoteButton>
        {descriptor.supportsCheckin && onCheckinAll && (
          <MoteButton size="sm" variant="secondary" icon={<CalendarCheck2 size={13} />} onClick={onCheckinAll}>
            一键签到
          </MoteButton>
        )}
        {descriptor.supportsUsage && onOpenUsage && (
          <MoteButton size="sm" variant="ghost" icon={<Activity size={13} />} onClick={onOpenUsage}>
            用量
          </MoteButton>
        )}
        <MoteDropdownMenu>
          <MoteDropdownMenuTrigger asChild>
            <MoteButton size="sm" variant="ghost" icon={<MoreHorizontal size={14} />} title="更多操作" />
          </MoteDropdownMenuTrigger>
          <MoteDropdownMenuContent align="end">
            <MoteDropdownMenuItem onSelect={onLaunchClient}>
              <Play size={13} className="mr-2" /> 启动本机客户端
            </MoteDropdownMenuItem>
            <MoteDropdownMenuItem onSelect={onStopClient}>
              <Square size={13} className="mr-2" /> 关闭本机客户端
            </MoteDropdownMenuItem>
            <MoteDropdownMenuSeparator />
            <MoteDropdownMenuItem onSelect={onOpenGroups}>分组管理</MoteDropdownMenuItem>
            <MoteDropdownMenuItem onSelect={onOpenTags}>标签管理</MoteDropdownMenuItem>
            <MoteDropdownMenuItem onSelect={onOpenProxies}>
              <Shield size={13} className="mr-2" /> 代理池管理
            </MoteDropdownMenuItem>
            <MoteDropdownMenuItem onSelect={onOpenFingerprints}>设备指纹库</MoteDropdownMenuItem>
            <MoteDropdownMenuSeparator />
            <MoteDropdownMenuItem onSelect={onOpenExport}>
              <Upload size={13} className="mr-2" /> 导出与本地备份
            </MoteDropdownMenuItem>
            <MoteDropdownMenuItem onSelect={onOpenHistory}>
              <History size={13} className="mr-2" /> 切号历史与回滚
            </MoteDropdownMenuItem>
            <MoteDropdownMenuItem onSelect={onOpenRecycle}>
              <Trash2 size={13} className="mr-2" /> 回收站
            </MoteDropdownMenuItem>
            <MoteDropdownMenuSeparator />
            <MoteDropdownMenuItem onSelect={onOpenSettings}>
              <Settings2 size={13} className="mr-2" /> AI 全局与平台设置
            </MoteDropdownMenuItem>
          </MoteDropdownMenuContent>
        </MoteDropdownMenu>
      </div>
    </header>
  );
};
