import React from "react";
import {
  AlertTriangle,
  ArrowUpDown,
  BellRing,
  CalendarCheck2,
  FolderKanban,
  Layers,
  Pin,
  RotateCcw,
  RotateCw,
  ScanSearch,
  Users,
} from "lucide-react";
import type { AIPlatformId, AIPlatformScope, AccountGroup, PlatformClientStatus } from "@mote/domain";
import type { AIHubHealthFilter, AIHubSortBy, PlatformSubTab } from "./AIHubState";
import { PlatformLogoIcon, PlatformMetaMap, maskIdentity } from "./platformMeta";

const HealthPills: readonly { readonly id: AIHubHealthFilter; readonly label: string }[] = [
  { id: "all", label: "全部" },
  { id: "healthy", label: "健康" },
  { id: "low", label: "低额" },
  { id: "reauth", label: "待处理" },
  { id: "expiring", label: "临期" },
];

const TierOptionsByScope: Record<AIPlatformScope, readonly { readonly value: string; readonly label: string }[]> = {
  all: [
    { value: "", label: "全部套餐" },
    { value: "ULTRA", label: "ULTRA" },
    { value: "PRO", label: "PRO / PLUS" },
    { value: "ENTERPRISE", label: "企业版 / Team" },
    { value: "FREE", label: "FREE" },
    { value: "TRIAL", label: "TRIAL" },
    { value: "API_KEY", label: "API Key" },
  ],
  codex: [
    { value: "", label: "全部套餐" },
    { value: "PRO", label: "PRO / PLUS" },
    { value: "ENTERPRISE", label: "Team / 企业版" },
    { value: "FREE", label: "FREE" },
    { value: "API_KEY", label: "API Key" },
  ],
  antigravity: [
    { value: "", label: "全部套餐" },
    { value: "ULTRA", label: "ULTRA" },
    { value: "PRO", label: "PRO" },
    { value: "FREE", label: "FREE" },
  ],
  workbuddy: [
    { value: "", label: "全部套餐" },
    { value: "ULTRA", label: "旗舰版 / ULTRA" },
    { value: "PRO", label: "专业版 / PRO" },
    { value: "ENTERPRISE", label: "企业版" },
    { value: "TRIAL", label: "试用版" },
    { value: "FREE", label: "免费版" },
  ],
};

const FallbackTierLabels: Readonly<Record<string, string>> = {
  ULTRA: "ULTRA",
  PRO: "PRO / PLUS",
  ENTERPRISE: "企业版 / Team",
  FREE: "FREE",
  TRIAL: "TRIAL",
  API_KEY: "API Key",
};

function buildScopedTierOptions(
  scope: AIPlatformScope,
  availableTiers: readonly string[] | undefined,
  currentTier: string,
): readonly { readonly value: string; readonly label: string }[] {
  const base = TierOptionsByScope[scope];
  const seen = new Set(base.map((opt) => opt.value));
  const extras: { readonly value: string; readonly label: string }[] = [];
  for (const tier of [...(availableTiers ?? []), currentTier]) {
    if (!tier || seen.has(tier)) continue;
    seen.add(tier);
    extras.push({ value: tier, label: FallbackTierLabels[tier] ?? tier });
  }
  return extras.length > 0 ? [...base, ...extras] : base;
}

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
  readonly groupFilter: string;
  readonly tierFilter: string;
  readonly healthFilter: AIHubHealthFilter;
  readonly tagFilter: string;
  readonly sortBy: AIHubSortBy;
  readonly currentFirst?: boolean;
  readonly hasActiveFilter: boolean;
  readonly showFilters?: boolean;
  readonly subTabContext?: PlatformSubTabContext;
  readonly clientContext?: SinglePlatformClientContext;
  readonly onGroupChange: (gid: string) => void;
  readonly onTierChange: (tier: string) => void;
  readonly onHealthChange: (h: AIHubHealthFilter) => void;
  readonly onTagChange: (tag: string) => void;
  readonly onSortChange: (sort: AIHubSortBy) => void;
  readonly onToggleCurrentFirst?: () => void;
  readonly onResetFilters: () => void;
  readonly onOpenGroupManager: () => void;
}

function buildClientTooltip(ctx: SinglePlatformClientContext): string {
  const parts: string[] = [];
  const c = ctx.client;
  parts.push(c.diskMatched ? "磁盘已对账" : c.detected ? "本机凭据就绪" : "未检测到本机登录");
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
  groupFilter,
  tierFilter,
  healthFilter,
  tagFilter,
  sortBy,
  currentFirst = true,
  hasActiveFilter,
  showFilters = true,
  subTabContext,
  clientContext,
  onGroupChange,
  onTierChange,
  onHealthChange,
  onTagChange,
  onSortChange,
  onToggleCurrentFirst,
  onResetFilters,
  onOpenGroupManager,
}) => {
  const scopedGroups =
    activePlatform === "all" ? groups : groups.filter((g) => g.platform === activePlatform);
  const tierOptions = buildScopedTierOptions(activePlatform, availableTiers, tierFilter);

  const selectStyle: React.CSSProperties = {
    backgroundColor: "var(--mote-surface-subtle)",
    color: "var(--mote-text-secondary)",
    border: "1px solid var(--mote-border)",
  };

  return (
    <div
      data-testid="aihub-filter-bar"
      className="flex shrink-0 flex-nowrap items-center justify-between gap-2 overflow-x-auto rounded-[12px] px-2.5 py-1.5 text-xs [scrollbar-width:none] [&::-webkit-scrollbar]:hidden"
      style={{
        backgroundColor: "var(--mote-surface)",
        border: "1px solid var(--mote-border)",
      }}
    >
      {/* 左侧：单平台子页签 + 客户端紧凑胶囊 + 分组 + 健康胶囊（严格单行） */}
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
                  { id: "accounts", label: "账号", count: subTabContext.accountsCount, icon: <Users size={11} /> },
                  { id: "instances", label: "多开", count: subTabContext.instancesCount, icon: <Layers size={11} /> },
                  { id: "automation", label: "守护", count: subTabContext.wakeupCount, icon: <BellRing size={11} /> },
                ] as readonly { id: PlatformSubTab; label: string; count: number; icon: React.ReactNode }[]
              ).map((tab) => {
                const active = subTabContext.activeSubTab === tab.id;
                return (
                  <button
                    key={tab.id}
                    type="button"
                    data-testid={`platform-subtab-${tab.id}`}
                    title={`${tab.label} (${tab.count})`}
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
            {(clientContext || showFilters) && (
              <span className="h-4 w-px shrink-0" style={{ backgroundColor: "var(--mote-border)" }} />
            )}
          </>
        )}

        {clientContext && (
          <>
            <div
              title={buildClientTooltip(clientContext)}
              data-testid="aihub-client-status-chip"
              className="inline-flex h-7 shrink-0 items-center gap-1.5 rounded-[8px] px-2 text-[11px] font-medium whitespace-nowrap"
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
            </div>
            {showFilters && <span className="h-4 w-px shrink-0" style={{ backgroundColor: "var(--mote-border)" }} />}
          </>
        )}

        {showFilters && scopedGroups.length > 0 && (
          <select
            aria-label="按分组筛选"
            data-testid="filter-group-select"
            value={groupFilter}
            onChange={(e) => onGroupChange(e.target.value)}
            className="mote-focus-ring h-7 max-w-[110px] shrink-0 rounded-[8px] px-2 text-[11px] font-medium cursor-pointer outline-none"
            style={selectStyle}
          >
            <option value="">全部分组</option>
            {scopedGroups.map((g) => (
              <option key={g.id} value={g.id}>
                {g.name}
              </option>
            ))}
            <option value="__ungrouped__">未分组</option>
          </select>
        )}

        {showFilters && (
          <div className="flex shrink-0 items-center gap-1">
            {HealthPills.map((p) => {
              if (p.id === "expiring" && activePlatform !== "all" && activePlatform !== "workbuddy") {
                return null;
              }
              return (
                <FilterPill
                  key={p.id}
                  active={healthFilter === p.id}
                  testId={`filter-health-${p.id}`}
                  onClick={() => onHealthChange(p.id)}
                >
                  {p.label}
                </FilterPill>
              );
            })}
          </div>
        )}
      </div>

      {/* 右侧：套餐 / 标签 / 排序 / 分组管理 + 单平台快捷操作 */}
      <div className="flex shrink-0 items-center gap-1.5">
        {showFilters && (
          <>
            <select
              aria-label="按套餐筛选"
              data-testid="filter-tier-select"
              value={tierFilter}
              onChange={(e) => onTierChange(e.target.value)}
              className="mote-focus-ring h-7 rounded-[8px] px-1.5 text-[11px] font-medium cursor-pointer outline-none"
              style={selectStyle}
            >
              {tierOptions.map((opt) => (
                <option key={opt.value || "all"} value={opt.value}>
                  {opt.label}
                </option>
              ))}
            </select>

            {allTags.length > 0 && (
              <select
                aria-label="按标签筛选"
                data-testid="filter-tag-select"
                value={tagFilter}
                onChange={(e) => onTagChange(e.target.value)}
                className="mote-focus-ring h-7 max-w-[104px] rounded-[8px] px-1.5 text-[11px] font-medium cursor-pointer outline-none"
                style={selectStyle}
              >
                <option value="">全部标签</option>
                {allTags.map((t) => (
                  <option key={t} value={t}>
                    #{t}
                  </option>
                ))}
              </select>
            )}

            <label className="inline-flex shrink-0 items-center gap-1">
              <ArrowUpDown size={11} style={{ color: "var(--mote-text-tertiary)" }} />
              <select
                aria-label="排序方式"
                data-testid="filter-sort-select"
                value={sortBy}
                onChange={(e) => onSortChange(e.target.value as AIHubSortBy)}
                className="mote-focus-ring h-7 rounded-[8px] px-1.5 text-[11px] font-medium cursor-pointer outline-none"
                style={selectStyle}
              >
                {SortOptions.map((opt) => (
                  <option key={opt.value} value={opt.value}>
                    {opt.label}
                  </option>
                ))}
              </select>
            </label>

            {onToggleCurrentFirst && (
              <button
                type="button"
                title={currentFirst ? "当前账号已置顶显示（点击取消）" : "将当前生效账号置顶显示"}
                aria-label="当前账号置顶"
                data-testid="filter-current-first"
                onClick={onToggleCurrentFirst}
                className="mote-focus-ring inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-[8px] cursor-pointer transition-colors"
                style={{
                  backgroundColor: currentFirst ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                  color: currentFirst ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                  border: currentFirst ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
                }}
              >
                <Pin size={12} />
              </button>
            )}

            <button
              type="button"
              title="管理账号分组"
              aria-label="管理账号分组"
              data-testid="open-group-manager"
              onClick={onOpenGroupManager}
              className="mote-focus-ring inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-[8px] cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
              style={{ color: "var(--mote-text-secondary)", border: "1px solid var(--mote-border)" }}
            >
              <FolderKanban size={13} />
            </button>

            {hasActiveFilter && (
              <button
                type="button"
                title="重置筛选条件"
                onClick={onResetFilters}
                className="inline-flex h-7 shrink-0 items-center gap-1 rounded-[8px] px-1.5 text-[11px] font-medium whitespace-nowrap cursor-pointer hover:underline"
                style={{ color: "var(--mote-accent)" }}
              >
                <RotateCcw size={11} />
                重置
              </button>
            )}
          </>
        )}

        {clientContext && (
          <>
            {showFilters && <span className="h-4 w-px shrink-0" style={{ backgroundColor: "var(--mote-border)" }} />}

            {clientContext.platform === "workbuddy" && clientContext.wbCount > 0 && (
              <button
                type="button"
                disabled={clientContext.batchBusy}
                onClick={clientContext.onCheckinAllWorkBuddy}
                className="mote-focus-ring inline-flex h-7 shrink-0 items-center gap-1 rounded-[8px] px-2 text-[11px] font-medium whitespace-nowrap cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)] disabled:opacity-50"
                style={selectStyle}
              >
                <CalendarCheck2 size={12} />
                全签
              </button>
            )}

            <button
              type="button"
              title="重新对账本机登录态"
              aria-label="重新对账本机登录态"
              disabled={clientContext.reconciling}
              onClick={clientContext.onReconcile}
              className="mote-focus-ring inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-[8px] cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)] disabled:opacity-50"
              style={{ color: "var(--mote-text-secondary)", border: "1px solid var(--mote-border)" }}
            >
              <ScanSearch size={13} />
            </button>

            {(clientContext.client.clientExeExists || clientContext.client.installKind === "msix") && (
              <button
                type="button"
                title="安全重启客户端"
                aria-label="重启客户端"
                onClick={() => clientContext.onRestartClient()}
                className="mote-focus-ring inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-[8px] cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
                style={{ color: "var(--mote-text-secondary)", border: "1px solid var(--mote-border)" }}
              >
                <RotateCw size={13} />
              </button>
            )}
          </>
        )}
      </div>
    </div>
  );
};

const FilterPill: React.FC<{
  readonly active: boolean;
  readonly testId?: string;
  readonly onClick: () => void;
  readonly children: React.ReactNode;
}> = ({ active, testId, onClick, children }) => (
  <button
    type="button"
    data-testid={testId}
    onClick={onClick}
    className="mote-focus-ring h-6 shrink-0 rounded-full px-2 text-[11px] font-medium cursor-pointer transition-colors whitespace-nowrap"
    style={{
      backgroundColor: active ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
      color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
      border: active ? "1px solid var(--mote-accent)" : "1px solid transparent",
    }}
  >
    {children}
  </button>
);
