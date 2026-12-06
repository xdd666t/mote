import React, { useState } from "react";
import { Filter, LayoutGrid, List, Search, Table2, X } from "lucide-react";
import { MoteBadge, MoteButton, MoteInput, MotePopover, MoteSelect } from "@mote/core-design-system";
import {
  countActiveAccountFilters,
  type AccountGroup,
  type AccountHealth,
  type AccountTabFilterState,
  type AccountTag,
  type PlatformDescriptor,
  type PublicAccountEnvelope,
} from "@mote/ai-sdk";

export interface AccountFilterBarProps {
  readonly descriptor: PlatformDescriptor;
  readonly accounts: readonly PublicAccountEnvelope[];
  readonly groups: readonly AccountGroup[];
  readonly tags: readonly AccountTag[];
  readonly filter: AccountTabFilterState;
  readonly viewMode: "grid" | "compact" | "table";
  readonly onPatchFilter: (patch: Partial<AccountTabFilterState>) => void;
  readonly onResetFilter: () => void;
  readonly onChangeViewMode: (mode: "grid" | "compact" | "table") => void;
}

const HEALTH_OPTIONS: readonly { readonly value: AccountHealth; readonly label: string }[] = [
  { value: "healthy", label: "正常" },
  { value: "low", label: "低额" },
  { value: "expiring", label: "临期" },
  { value: "reauth", label: "需重登" },
  { value: "abnormal", label: "异常" },
];

export const AccountFilterBar: React.FC<AccountFilterBarProps> = ({
  descriptor,
  accounts,
  groups,
  tags,
  filter,
  viewMode,
  onPatchFilter,
  onResetFilter,
  onChangeViewMode,
}) => {
  const [filterOpen, setFilterOpen] = useState(false);
  const activeCount = countActiveAccountFilters(filter);
  const availableTiers = Array.from(new Set(accounts.map((a) => a.projection.tierKey).filter(Boolean))).sort();
  const partitions = descriptor.partitions ?? [];

  const toggleItem = <T extends string>(list: readonly T[], item: T): T[] =>
    list.includes(item) ? list.filter((x) => x !== item) : [...list, item];

  const groupOptions = [
    { value: "", label: "全部分组" },
    { value: "__ungrouped__", label: "未分组" },
    ...groups.map((g) => ({ value: g.id, label: g.name })),
  ];

  const sortOptions = [
    { value: "priority", label: "手动排序" },
    { value: "score_desc", label: "余量从高到低" },
    { value: "score_asc", label: "余量从低到高" },
    { value: "recent", label: "最近使用" },
    { value: "title", label: "名称 A-Z" },
  ];

  return (
    <div className="flex flex-col gap-2" data-testid="ai-account-filter-bar">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-1 flex-wrap items-center gap-2">
          <div className="relative min-w-[200px] max-w-xs flex-1">
            <Search
              size={13}
              className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2"
              style={{ color: "var(--mote-text-tertiary)" }}
            />
            <MoteInput
              value={filter.query}
              onChange={(e) => onPatchFilter({ query: e.target.value })}
              placeholder={`搜索 ${descriptor.displayName} 账号、邮箱、标签或备注...`}
              className="pl-8"
            />
          </div>

          {groups.length > 0 && (
            <div className="w-32">
              <MoteSelect
                value={filter.groupId}
                options={groupOptions}
                onValueChange={(v) => onPatchFilter({ groupId: v })}
              />
            </div>
          )}

          <MotePopover
            open={filterOpen}
            onOpenChange={setFilterOpen}
            trigger={
              <MoteButton size="sm" variant={activeCount > 0 ? "primary" : "secondary"} icon={<Filter size={12} />}>
                筛选{activeCount > 0 ? ` (${activeCount})` : ""}
              </MoteButton>
            }
          >
            <div className="flex w-72 flex-col gap-3 p-3 text-xs">
              {availableTiers.length > 0 && (
                <div className="flex flex-col gap-1.5">
                  <span className="font-semibold" style={{ color: "var(--mote-text-secondary)" }}>
                    订阅套餐
                  </span>
                  <div className="flex flex-wrap gap-1.5">
                    {availableTiers.map((t) => {
                      const on = filter.tierFilters.includes(t);
                      return (
                        <button
                          key={t}
                          type="button"
                          onClick={() => onPatchFilter({ tierFilters: toggleItem(filter.tierFilters, t) })}
                          className="rounded-full px-2.5 py-0.5 text-[11px] font-medium cursor-pointer"
                          style={{
                            backgroundColor: on ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                            color: on ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                            border: `1px solid ${on ? "var(--mote-accent)" : "var(--mote-border)"}`,
                          }}
                        >
                          {t}
                        </button>
                      );
                    })}
                  </div>
                </div>
              )}

              <div className="flex flex-col gap-1.5">
                <span className="font-semibold" style={{ color: "var(--mote-text-secondary)" }}>
                  健康状态
                </span>
                <div className="flex flex-wrap gap-1.5">
                  {HEALTH_OPTIONS.map((opt) => {
                    const on = filter.healthFilters.includes(opt.value);
                    return (
                      <button
                        key={opt.value}
                        type="button"
                        onClick={() => onPatchFilter({ healthFilters: toggleItem(filter.healthFilters, opt.value) })}
                        className="rounded-full px-2.5 py-0.5 text-[11px] font-medium cursor-pointer"
                        style={{
                          backgroundColor: on ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                          color: on ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                          border: `1px solid ${on ? "var(--mote-accent)" : "var(--mote-border)"}`,
                        }}
                      >
                        {opt.label}
                      </button>
                    );
                  })}
                </div>
              </div>

              {tags.length > 0 && (
                <div className="flex flex-col gap-1.5">
                  <span className="font-semibold" style={{ color: "var(--mote-text-secondary)" }}>
                    标签
                  </span>
                  <div className="flex flex-wrap gap-1.5">
                    {tags.map((tag) => {
                      const on = filter.tagFilters.includes(tag.name);
                      return (
                        <button
                          key={tag.id}
                          type="button"
                          onClick={() => onPatchFilter({ tagFilters: toggleItem(filter.tagFilters, tag.name) })}
                          className="rounded-full px-2.5 py-0.5 text-[11px] font-medium cursor-pointer"
                          style={{
                            backgroundColor: on ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                            color: on ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                            border: `1px solid ${on ? "var(--mote-accent)" : "var(--mote-border)"}`,
                          }}
                        >
                          #{tag.name}
                        </button>
                      );
                    })}
                  </div>
                </div>
              )}

              {descriptor.supportsCheckin && (
                <div className="flex flex-col gap-1.5">
                  <span className="font-semibold" style={{ color: "var(--mote-text-secondary)" }}>
                    今日签到
                  </span>
                  <div className="flex gap-1.5">
                    {(
                      [
                        { v: "all", l: "全部" },
                        { v: "checked", l: "已签到" },
                        { v: "unchecked", l: "待签到" },
                      ] as const
                    ).map((opt) => (
                      <button
                        key={opt.v}
                        type="button"
                        onClick={() => onPatchFilter({ checkinFilter: opt.v })}
                        className="rounded-full px-2.5 py-0.5 text-[11px] font-medium cursor-pointer"
                        style={{
                          backgroundColor:
                            filter.checkinFilter === opt.v ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                          color: filter.checkinFilter === opt.v ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                        }}
                      >
                        {opt.l}
                      </button>
                    ))}
                  </div>
                </div>
              )}

              {activeCount > 0 && (
                <div className="flex justify-end pt-1" style={{ borderTop: "1px solid var(--mote-border)" }}>
                  <MoteButton size="sm" variant="ghost" icon={<X size={12} />} onClick={onResetFilter}>
                    清空筛选
                  </MoteButton>
                </div>
              )}
            </div>
          </MotePopover>

          {activeCount > 0 && (
            <MoteButton size="sm" variant="ghost" icon={<X size={12} />} onClick={onResetFilter}>
              重置
            </MoteButton>
          )}
        </div>

        <div className="flex items-center gap-2">
          <div className="w-32">
            <MoteSelect
              value={filter.sortBy}
              options={sortOptions}
              onValueChange={(v) => onPatchFilter({ sortBy: v as AccountTabFilterState["sortBy"] })}
            />
          </div>
          <div
            className="inline-flex items-center rounded-[10px] p-0.5"
            style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
          >
            {(
              [
                { id: "grid", icon: <LayoutGrid size={13} />, label: "卡片" },
                { id: "compact", icon: <List size={13} />, label: "紧凑" },
                { id: "table", icon: <Table2 size={13} />, label: "表格" },
              ] as const
            ).map((m) => (
              <button
                key={m.id}
                type="button"
                title={m.label}
                onClick={() => onChangeViewMode(m.id)}
                className="rounded-[8px] p-1.5 transition-colors cursor-pointer"
                style={{
                  backgroundColor: viewMode === m.id ? "var(--mote-accent-soft)" : "transparent",
                  color: viewMode === m.id ? "var(--mote-accent)" : "var(--mote-text-tertiary)",
                }}
              >
                {m.icon}
              </button>
            ))}
          </div>
        </div>
      </div>

      {/* 动态分区/渠道胶囊（由后端 Descriptor.partitions 驱动，零平台硬编码） */}
      {partitions.length > 0 && (
        <div className="flex flex-wrap items-center gap-1.5">
          <button
            type="button"
            onClick={() => onPatchFilter({ partitionKey: "" })}
            className="inline-flex items-center gap-1 rounded-full px-3 py-1 text-xs font-medium cursor-pointer"
            style={{
              backgroundColor: filter.partitionKey === "" ? "var(--mote-accent-soft)" : "var(--mote-surface)",
              color: filter.partitionKey === "" ? "var(--mote-accent)" : "var(--mote-text-secondary)",
              border: `1px solid ${filter.partitionKey === "" ? "var(--mote-accent)" : "var(--mote-border)"}`,
            }}
          >
            全部渠道 <MoteBadge tone="neutral">{accounts.length}</MoteBadge>
          </button>
          {partitions.map((part) => {
            const cnt = accounts.filter((a) => a.projection.partitionKey === part.key).length;
            const active = filter.partitionKey === part.key;
            return (
              <button
                key={part.key}
                type="button"
                onClick={() => onPatchFilter({ partitionKey: active ? "" : part.key })}
                className="inline-flex items-center gap-1 rounded-full px-3 py-1 text-xs font-medium cursor-pointer"
                style={{
                  backgroundColor: active ? "var(--mote-accent-soft)" : "var(--mote-surface)",
                  color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                  border: `1px solid ${active ? "var(--mote-accent)" : "var(--mote-border)"}`,
                }}
              >
                {part.label} <MoteBadge tone="neutral">{cnt}</MoteBadge>
              </button>
            );
          })}
        </div>
      )}
    </div>
  );
};
