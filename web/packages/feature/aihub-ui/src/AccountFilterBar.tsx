import React from "react";
import { ArrowUpDown, FolderKanban, RotateCcw } from "lucide-react";
import type { AIPlatformScope, AccountGroup } from "@mote/domain";
import type { AIHubHealthFilter, AIHubSortBy } from "./AIHubState";

const HealthPills: readonly { readonly id: AIHubHealthFilter; readonly label: string }[] = [
  { id: "all", label: "全部状态" },
  { id: "healthy", label: "健康" },
  { id: "low", label: "低额" },
  { id: "reauth", label: "待处理" },
  { id: "expiring", label: "24h 临期" },
];

const TierOptions: readonly { readonly value: string; readonly label: string }[] = [
  { value: "", label: "全部套餐" },
  { value: "ULTRA", label: "ULTRA" },
  { value: "PRO", label: "PRO / PLUS" },
  { value: "ENTERPRISE", label: "企业版 / Team" },
  { value: "FREE", label: "FREE" },
  { value: "TRIAL", label: "TRIAL" },
  { value: "API_KEY", label: "API Key" },
];

const SortOptions: readonly { readonly value: AIHubSortBy; readonly label: string }[] = [
  { value: "manual", label: "手动顺序" },
  { value: "quota_desc", label: "余量高 → 低" },
  { value: "quota_asc", label: "余量低 → 高" },
  { value: "reset_asc", label: "重置 / 到期最早" },
  { value: "recent", label: "最近切换 / 使用" },
];

export interface AccountFilterBarProps {
  readonly activePlatform: AIPlatformScope;
  readonly groups: readonly AccountGroup[];
  readonly allTags: readonly string[];
  readonly groupFilter: string;
  readonly tierFilter: string;
  readonly healthFilter: AIHubHealthFilter;
  readonly tagFilter: string;
  readonly sortBy: AIHubSortBy;
  readonly hasActiveFilter: boolean;
  readonly onGroupChange: (gid: string) => void;
  readonly onTierChange: (tier: string) => void;
  readonly onHealthChange: (h: AIHubHealthFilter) => void;
  readonly onTagChange: (tag: string) => void;
  readonly onSortChange: (sort: AIHubSortBy) => void;
  readonly onResetFilters: () => void;
  readonly onOpenGroupManager: () => void;
}

export const AccountFilterBar: React.FC<AccountFilterBarProps> = ({
  activePlatform,
  groups,
  allTags,
  groupFilter,
  tierFilter,
  healthFilter,
  tagFilter,
  sortBy,
  hasActiveFilter,
  onGroupChange,
  onTierChange,
  onHealthChange,
  onTagChange,
  onSortChange,
  onResetFilters,
  onOpenGroupManager,
}) => {
  const scopedGroups =
    activePlatform === "all" ? groups : groups.filter((g) => g.platform === activePlatform);

  return (
    <div
      data-testid="aihub-filter-bar"
      className="flex shrink-0 flex-wrap items-center justify-between gap-2 rounded-[12px] px-3 py-2 text-xs"
      style={{
        backgroundColor: "var(--mote-surface)",
        border: "1px solid var(--mote-border)",
      }}
    >
      {/* 左侧：分组胶囊 + 状态筛选 */}
      <div className="flex min-w-0 flex-wrap items-center gap-1.5">
        {scopedGroups.length > 0 && (
          <div className="flex flex-wrap items-center gap-1 pr-1.5" style={{ borderRight: "1px solid var(--mote-border)" }}>
            <FilterPill active={groupFilter === ""} onClick={() => onGroupChange("")}>
              全部分组
            </FilterPill>
            {scopedGroups.map((g) => (
              <FilterPill key={g.id} active={groupFilter === g.id} onClick={() => onGroupChange(groupFilter === g.id ? "" : g.id)}>
                {g.name}
              </FilterPill>
            ))}
            <FilterPill
              active={groupFilter === "__ungrouped__"}
              onClick={() => onGroupChange(groupFilter === "__ungrouped__" ? "" : "__ungrouped__")}
            >
              未分组
            </FilterPill>
          </div>
        )}

        <div className="flex flex-wrap items-center gap-1">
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
      </div>

      {/* 右侧：套餐 / 标签 / 排序 / 分组管理 */}
      <div className="flex shrink-0 flex-wrap items-center gap-1.5">
        <select
          aria-label="按套餐筛选"
          data-testid="filter-tier-select"
          value={tierFilter}
          onChange={(e) => onTierChange(e.target.value)}
          className="mote-focus-ring h-7 rounded-[8px] px-2 text-[11px] font-medium cursor-pointer outline-none"
          style={{
            backgroundColor: "var(--mote-surface-subtle)",
            color: "var(--mote-text-secondary)",
            border: "1px solid var(--mote-border)",
          }}
        >
          {TierOptions.map((opt) => (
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
            className="mote-focus-ring h-7 max-w-[120px] rounded-[8px] px-2 text-[11px] font-medium cursor-pointer outline-none"
            style={{
              backgroundColor: "var(--mote-surface-subtle)",
              color: "var(--mote-text-secondary)",
              border: "1px solid var(--mote-border)",
            }}
          >
            <option value="">全部标签</option>
            {allTags.map((t) => (
              <option key={t} value={t}>
                #{t}
              </option>
            ))}
          </select>
        )}

        <label className="inline-flex items-center gap-1">
          <ArrowUpDown size={12} style={{ color: "var(--mote-text-tertiary)" }} />
          <select
            aria-label="排序方式"
            data-testid="filter-sort-select"
            value={sortBy}
            onChange={(e) => onSortChange(e.target.value as AIHubSortBy)}
            className="mote-focus-ring h-7 rounded-[8px] px-2 text-[11px] font-medium cursor-pointer outline-none"
            style={{
              backgroundColor: "var(--mote-surface-subtle)",
              color: "var(--mote-text-secondary)",
              border: "1px solid var(--mote-border)",
            }}
          >
            {SortOptions.map((opt) => (
              <option key={opt.value} value={opt.value}>
                {opt.label}
              </option>
            ))}
          </select>
        </label>

        <button
          type="button"
          data-testid="open-group-manager"
          onClick={onOpenGroupManager}
          className="mote-focus-ring inline-flex h-7 items-center gap-1 rounded-[8px] px-2 text-[11px] font-medium cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
          style={{ color: "var(--mote-text-secondary)", border: "1px solid var(--mote-border)" }}
        >
          <FolderKanban size={12} />
          分组
        </button>

        {hasActiveFilter && (
          <button
            type="button"
            onClick={onResetFilters}
            className="inline-flex h-7 items-center gap-1 rounded-[8px] px-2 text-[11px] font-medium cursor-pointer hover:underline"
            style={{ color: "var(--mote-accent)" }}
          >
            <RotateCcw size={11} />
            重置
          </button>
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
    className="mote-focus-ring h-6 rounded-full px-2.5 text-[11px] font-medium cursor-pointer transition-colors whitespace-nowrap"
    style={{
      backgroundColor: active ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
      color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
      border: active ? "1px solid var(--mote-accent)" : "1px solid transparent",
    }}
  >
    {children}
  </button>
);
