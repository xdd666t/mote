import React, { useEffect, useRef, useState } from "react";
import {
  AlertTriangle,
  ArrowUpDown,
  BellRing,
  CalendarCheck2,
  Check,
  ChevronDown,
  Layers,
  Pin,
  Users,
} from "lucide-react";
import type { AIPlatformId, AIPlatformScope, AccountGroup, PlatformClientStatus } from "@mote/domain";
import type { AIHubHealthFilter, AIHubSortBy, PlatformSubTab } from "./AIHubState";
import { AccountFilterPopover } from "./AccountFilterPopover";
import { PlatformLogoIcon, PlatformMetaMap, maskIdentity } from "./platformMeta";

const SortOptions: readonly { readonly value: AIHubSortBy; readonly label: string }[] = [
  { value: "manual", label: "手动顺序" },
  { value: "quota_desc", label: "余量高 → 低" },
  { value: "quota_asc", label: "余量低 → 高" },
  { value: "reset_asc", label: "重置 / 到期最早" },
  { value: "recent", label: "最近切换 / 使用" },
];

export interface SinglePlatformClientContext {
  readonly platform: AIPlatformId;
  readonly client: PlatformClientStatus;
  readonly privacyMode: boolean;
  readonly reconciling: boolean;
  readonly batchBusy: boolean;
  readonly wbCount: number;
  readonly onReconcile: () => void;
  readonly onRestartClient: (target?: string) => void;
  readonly onCheckinAllWorkBuddy: () => void;
}

export interface PlatformSubTabContext {
  readonly activeSubTab: PlatformSubTab;
  readonly accountsCount: number;
  readonly instancesCount: number;
  readonly wakeupCount: number;
  readonly onChangeSubTab: (tab: PlatformSubTab) => void;
}

export interface AccountFilterBarProps {
  readonly activePlatform: AIPlatformScope;
  readonly groups: readonly AccountGroup[];
  readonly allTags: readonly string[];
  readonly availableTiers?: readonly string[];
  readonly groupFilters: readonly string[];
  readonly tierFilters: readonly string[];
  readonly healthFilters: readonly AIHubHealthFilter[];
  readonly tagFilters: readonly string[];
  readonly sortBy: AIHubSortBy;
  readonly currentFirst?: boolean;
  readonly showFilters?: boolean;
  readonly subTabContext?: PlatformSubTabContext;
  readonly clientContext?: SinglePlatformClientContext;
  readonly onToggleGroup: (gid: string) => void;
  readonly onToggleTier: (tier: string) => void;
  readonly onToggleHealth: (h: AIHubHealthFilter) => void;
  readonly onToggleTag: (tag: string) => void;
  readonly onSortChange: (sort: AIHubSortBy) => void;
  readonly onToggleCurrentFirst?: () => void;
  readonly onResetFilters: () => void;
  readonly onOpenGroupManager: () => void;
}

function buildClientTooltip(ctx: SinglePlatformClientContext): string {
  const parts: string[] = [];
  const c = ctx.client;
  parts.push(c.diskMatched ? "磁盘已对账（点击可重新对账）" : c.detected ? "本机凭据就绪（点击可重新对账）" : "未检测到本机登录");
  if (c.activeLabel) {
    parts.push(`当前：${maskIdentity(c.activeLabel, ctx.privacyMode)}`);
  }
  if (c.targets && c.targets.length > 0) {
    for (const t of c.targets) {
      const detail = t.activeLabel
        ? `${t.label}: ${maskIdentity(t.activeLabel, ctx.privacyMode)}`
        : `${t.label}${t.detected ? (t.running ? " (运行中)" : " (已检出)") : " (未检出)"}`;
      parts.push(detail);
    }
  }
  if (c.syncWarning) {
    parts.push(`提示：${c.syncWarning}`);
  }
  return parts.join("\n");
}

export const AccountFilterBar: React.FC<AccountFilterBarProps> = ({
  activePlatform,
  groups,
  allTags,
  availableTiers,
  groupFilters,
  tierFilters,
  healthFilters,
  tagFilters,
  sortBy,
  currentFirst = true,
  showFilters = true,
  subTabContext,
  clientContext,
  onToggleGroup,
  onToggleTier,
  onToggleHealth,
  onToggleTag,
  onSortChange,
  onToggleCurrentFirst,
  onResetFilters,
  onOpenGroupManager,
}) => {
  const [sortOpen, setSortOpen] = useState(false);
  const sortRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (!sortOpen) return;
    const onDown = (e: MouseEvent) => {
      if (sortRef.current && !sortRef.current.contains(e.target as Node)) {
        setSortOpen(false);
      }
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setSortOpen(false);
    };
    document.addEventListener("mousedown", onDown);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDown);
      document.removeEventListener("keydown", onKey);
    };
  }, [sortOpen]);

  const currentSortLabel = SortOptions.find((o) => o.value === sortBy)?.label ?? "手动顺序";

  return (
    <div
      data-testid="aihub-filter-bar"
      className="flex shrink-0 flex-nowrap items-center justify-between gap-2 rounded-[12px] px-2.5 py-1.5 text-xs"
      style={{
        backgroundColor: "var(--mote-surface)",
        border: "1px solid var(--mote-border)",
      }}
    >
      {/* 左侧：单平台子页签 + 客户端状态胶囊 */}
      <div className="flex min-w-0 shrink-0 items-center gap-1.5">
        {subTabContext && (
          <>
            <div
              data-testid="aihub-platform-subtabs"
              className="inline-flex shrink-0 items-center gap-0.5 rounded-[8px] p-0.5"
              style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
            >
              {(
                [
                  { id: "accounts", label: "账号", icon: <Users size={11} /> },
                  { id: "instances", label: "多开", icon: <Layers size={11} /> },
                  { id: "automation", label: "守护", icon: <BellRing size={11} /> },
                ] as readonly { id: PlatformSubTab; label: string; icon: React.ReactNode }[]
              ).map((tab) => {
                const active = subTabContext.activeSubTab === tab.id;
                return (
                  <button
                    key={tab.id}
                    type="button"
                    data-testid={`platform-subtab-${tab.id}`}
                    onClick={() => subTabContext.onChangeSubTab(tab.id)}
                    className="mote-focus-ring inline-flex h-6 shrink-0 items-center gap-1 rounded-[6px] px-2 text-[11px] font-medium whitespace-nowrap cursor-pointer transition-colors"
                    style={{
                      backgroundColor: active ? "var(--mote-surface)" : "transparent",
                      color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                      boxShadow: active ? "var(--mote-shadow-pill)" : "none",
                    }}
                  >
                    {tab.icon}
                    <span>{tab.label}</span>
                  </button>
                );
              })}
            </div>
            {clientContext && (
              <span className="h-4 w-px shrink-0" style={{ backgroundColor: "var(--mote-border)" }} />
            )}
          </>
        )}

        {clientContext && (
          <button
            type="button"
            disabled={clientContext.reconciling}
            onClick={clientContext.onReconcile}
            title={buildClientTooltip(clientContext)}
            data-testid="aihub-client-status-chip"
            className="mote-focus-ring inline-flex h-7 shrink-0 items-center gap-1.5 rounded-[8px] px-2 text-[11px] font-medium whitespace-nowrap cursor-pointer transition-colors hover:opacity-90 disabled:opacity-60"
            style={{
              backgroundColor: clientContext.client.syncWarning
                ? "var(--mote-warning-soft)"
                : clientContext.client.detected
                  ? "var(--mote-success-soft, var(--mote-surface-subtle))"
                  : "var(--mote-surface-subtle)",
              color: clientContext.client.syncWarning
                ? "var(--mote-warning)"
                : clientContext.client.detected
                  ? "var(--mote-text-primary)"
                  : "var(--mote-text-tertiary)",
              border: "1px solid var(--mote-border)",
            }}
          >
            <span
              className="flex h-4 w-4 shrink-0 items-center justify-center rounded-[5px]"
              style={{
                backgroundColor: PlatformMetaMap[clientContext.platform].softBg,
                color: PlatformMetaMap[clientContext.platform].accent,
              }}
            >
              <PlatformLogoIcon platform={clientContext.platform} size={11} />
            </span>
            {clientContext.client.syncWarning ? (
              <AlertTriangle size={11} className="shrink-0" style={{ color: "var(--mote-warning)" }} />
            ) : (
              <span
                className="h-1.5 w-1.5 shrink-0 rounded-full"
                style={{
                  backgroundColor: clientContext.client.detected
                    ? "var(--mote-success)"
                    : "var(--mote-border-strong)",
                }}
              />
            )}
            <span>
              {clientContext.client.syncWarning
                ? "需同步"
                : clientContext.client.installKind === "msix"
                  ? clientContext.client.running
                    ? "MSIX 运行中"
                    : "MSIX 就绪"
                  : clientContext.client.diskMatched
                    ? "已对账"
                    : clientContext.client.detected
                      ? "本机就绪"
                      : "未检出"}
            </span>
          </button>
        )}
      </div>

      {/* 右侧：极简聚合多选筛选 + 排序菜单（含当前号置顶）+ WorkBuddy 一键全签 */}
      <div className="flex shrink-0 items-center gap-1.5">
        {showFilters && (
          <>
            <AccountFilterPopover
              activePlatform={activePlatform}
              groups={groups}
              allTags={allTags}
              availableTiers={availableTiers}
              groupFilters={groupFilters}
              tierFilters={tierFilters}
              healthFilters={healthFilters}
              tagFilters={tagFilters}
              onToggleGroup={onToggleGroup}
              onToggleTier={onToggleTier}
              onToggleHealth={onToggleHealth}
              onToggleTag={onToggleTag}
              onResetFilters={onResetFilters}
              onOpenGroupManager={onOpenGroupManager}
            />

            {/* 自定义排序下拉（内嵌当前账号置顶选项） */}
            <div className="relative shrink-0" ref={sortRef}>
              <button
                type="button"
                data-testid="filter-sort-trigger"
                aria-expanded={sortOpen}
                aria-haspopup="menu"
                onClick={() => setSortOpen((v) => !v)}
                className="mote-focus-ring inline-flex h-7 shrink-0 items-center gap-1.5 rounded-[8px] px-2 text-[11px] font-medium whitespace-nowrap cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
                style={{
                  backgroundColor: sortOpen ? "var(--mote-surface-subtle)" : "var(--mote-surface-subtle)",
                  color: "var(--mote-text-secondary)",
                  border: sortOpen ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
                }}
              >
                <ArrowUpDown size={11} style={{ color: "var(--mote-text-tertiary)" }} />
                <span>{currentSortLabel}</span>
                <ChevronDown size={11} style={{ color: "var(--mote-text-tertiary)" }} />
              </button>

              {sortOpen && (
                <div
                  role="menu"
                  data-testid="filter-sort-menu"
                  className="mote-animate-panel absolute right-0 top-9 z-50 flex w-[176px] flex-col gap-0.5 rounded-[12px] p-1.5"
                  style={{
                    backgroundColor: "var(--mote-surface)",
                    border: "1px solid var(--mote-border)",
                    boxShadow: "var(--mote-shadow-float)",
                  }}
                >
                  {SortOptions.map((opt) => {
                    const active = sortBy === opt.value;
                    return (
                      <button
                        key={opt.value}
                        type="button"
                        role="menuitemradio"
                        aria-checked={active}
                        data-testid={`sort-option-${opt.value}`}
                        onClick={() => {
                          onSortChange(opt.value);
                          setSortOpen(false);
                        }}
                        className="flex items-center justify-between gap-2 rounded-[8px] px-2.5 py-1.5 text-left text-xs font-medium cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
                        style={{
                          color: active ? "var(--mote-accent)" : "var(--mote-text-primary)",
                          backgroundColor: active ? "var(--mote-accent-soft)" : "transparent",
                        }}
                      >
                        <span>{opt.label}</span>
                        {active && <Check size={12} />}
                      </button>
                    );
                  })}

                  {onToggleCurrentFirst && (
                    <>
                      <div className="my-1" style={{ borderTop: "1px solid var(--mote-border)" }} />
                      <button
                        type="button"
                        role="menuitemcheckbox"
                        aria-checked={currentFirst}
                        data-testid="filter-current-first"
                        onClick={onToggleCurrentFirst}
                        className="flex items-center justify-between gap-2 rounded-[8px] px-2.5 py-1.5 text-left text-xs font-medium cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
                        style={{ color: currentFirst ? "var(--mote-accent)" : "var(--mote-text-primary)" }}
                      >
                        <span className="inline-flex items-center gap-1.5">
                          <Pin size={12} />
                          <span>当前账号置顶</span>
                        </span>
                        {currentFirst && <Check size={12} />}
                      </button>
                    </>
                  )}
                </div>
              )}
            </div>
          </>
        )}

        {clientContext && clientContext.platform === "workbuddy" && clientContext.wbCount > 0 && (
          <button
            type="button"
            disabled={clientContext.batchBusy}
            onClick={clientContext.onCheckinAllWorkBuddy}
            className="mote-focus-ring inline-flex h-7 shrink-0 items-center gap-1 rounded-[8px] px-2 text-[11px] font-medium whitespace-nowrap cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)] disabled:opacity-50"
            style={{
              backgroundColor: "var(--mote-surface-subtle)",
              color: "var(--mote-text-secondary)",
              border: "1px solid var(--mote-border)",
            }}
          >
            <CalendarCheck2 size={12} />
            全签
          </button>
        )}
      </div>
    </div>
  );
};
