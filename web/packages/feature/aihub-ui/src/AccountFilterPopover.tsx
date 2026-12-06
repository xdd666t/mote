import React, { useEffect, useMemo, useRef, useState } from "react";
import { Check, FolderKanban, Pin, SlidersHorizontal, Tags } from "lucide-react";
import type { AIPlatformScope, AccountGroup } from "./types";
import type { AIHubConfigPreset, AIHubHealthFilter, AIHubSortBy } from "./AIHubState";
import { ConfigPresetBar } from "./ConfigPresetBar";

const SortOptions: readonly { readonly value: AIHubSortBy; readonly label: string }[] = [
  { value: "manual", label: "手动顺序" },
  { value: "quota_desc", label: "余量高 → 低" },
  { value: "quota_asc", label: "余量低 → 高" },
  { value: "reset_asc", label: "重置 / 到期最早" },
  { value: "recent", label: "最近切换 / 使用" },
];

const HealthOptionList: readonly { readonly id: AIHubHealthFilter; readonly label: string }[] = [
  { id: "healthy", label: "健康" },
  { id: "low", label: "低额" },
  { id: "abnormal", label: "异常" },
  { id: "reauth", label: "待处理" },
  { id: "expiring", label: "临期" },
];

function sameUnordered(a: readonly string[], b: readonly string[]): boolean {
  if (a.length !== b.length) return false;
  const setA = new Set(a);
  return b.every((v) => setA.has(v));
}

function sumCounts(map: Readonly<Record<string, number>> | undefined): number | undefined {
  if (!map) return undefined;
  let total = 0;
  for (const v of Object.values(map)) total += v;
  return total;
}

const TierOptionsByScope: Record<AIPlatformScope, readonly { readonly value: string; readonly label: string }[]> = {
  all: [
    { value: "ULTRA", label: "20X ULTRA" },
    { value: "ULTRA_LITE", label: "5X ULTRA" },
    { value: "PRO", label: "PRO / PLUS" },
    { value: "ENTERPRISE", label: "企业版 / Team" },
    { value: "FREE", label: "FREE" },
    { value: "TRIAL", label: "TRIAL" },
    { value: "API_KEY", label: "API Key" },
  ],
  codex: [
    { value: "PRO", label: "PRO / PLUS" },
    { value: "ENTERPRISE", label: "Team / 企业版" },
    { value: "FREE", label: "FREE" },
    { value: "API_KEY", label: "API Key" },
  ],
  antigravity: [
    { value: "ULTRA", label: "20X ULTRA" },
    { value: "ULTRA_LITE", label: "5X ULTRA" },
    { value: "PRO", label: "PRO" },
    { value: "FREE", label: "FREE" },
  ],
  workbuddy: [
    { value: "ULTRA", label: "旗舰版 / ULTRA" },
    { value: "PRO", label: "专业版 / PRO" },
    { value: "ENTERPRISE", label: "企业版" },
    { value: "TRIAL", label: "试用版" },
    { value: "FREE", label: "免费版" },
  ],
  trae: [
    { value: "ULTRA", label: "ULTRA" },
    { value: "PRO", label: "PRO" },
    { value: "ENTERPRISE", label: "企业版" },
    { value: "FREE", label: "FREE" },
  ],
  qoder: [
    { value: "ULTRA", label: "ULTRA" },
    { value: "PRO", label: "PRO" },
    { value: "ENTERPRISE", label: "企业版" },
    { value: "TRIAL", label: "试用版" },
    { value: "FREE", label: "FREE" },
  ],
  kiro: [
    { value: "PRO", label: "PRO / PRO+" },
    { value: "ENTERPRISE", label: "Enterprise / Power" },
    { value: "TRIAL", label: "Free Trial" },
    { value: "FREE", label: "FREE" },
  ],
  cursor: [
    { value: "ULTRA", label: "ULTRA" },
    { value: "PRO", label: "PRO / PRO+" },
    { value: "ENTERPRISE", label: "Team / Enterprise" },
    { value: "TRIAL", label: "Free Trial" },
    { value: "FREE", label: "FREE" },
  ],
};

const FallbackTierLabels: Readonly<Record<string, string>> = {
  ULTRA: "20X ULTRA",
  ULTRA_LITE: "5X ULTRA",
  PRO: "PRO / PLUS",
  ENTERPRISE: "企业版 / Team",
  FREE: "FREE",
  TRIAL: "TRIAL",
  API_KEY: "API Key",
};

function buildScopedTierOptions(
  scope: AIPlatformScope,
  availableTiers: readonly string[] | undefined,
  selectedTiers: readonly string[],
): readonly { readonly value: string; readonly label: string }[] {
  const base = TierOptionsByScope[scope];
  const seen = new Set(base.map((opt) => opt.value));
  const extras: { readonly value: string; readonly label: string }[] = [];
  for (const tier of [...(availableTiers ?? []), ...selectedTiers]) {
    if (!tier || seen.has(tier)) continue;
    seen.add(tier);
    extras.push({ value: tier, label: FallbackTierLabels[tier] ?? tier });
  }
  return extras.length > 0 ? [...base, ...extras] : base;
}

export interface AccountFilterPopoverProps {
  readonly activePlatform: AIPlatformScope;
  readonly groups: readonly AccountGroup[];
  readonly allTags: readonly string[];
  readonly availableTiers?: readonly string[];
  readonly tierCounts?: Readonly<Record<string, number>>;
  readonly groupCounts?: Readonly<Record<string, number>>;
  readonly tagCounts?: Readonly<Record<string, number>>;
  readonly groupFilters: readonly string[];
  readonly tierFilters: readonly string[];
  readonly healthFilters: readonly AIHubHealthFilter[];
  readonly tagFilters: readonly string[];
  readonly sortBy?: AIHubSortBy;
  readonly currentFirst?: boolean;
  readonly presets?: readonly AIHubConfigPreset[];
  readonly activePresetId?: string;
  readonly onToggleGroup: (gid: string) => void;
  readonly onToggleTier: (tier: string) => void;
  readonly onToggleHealth: (h: AIHubHealthFilter) => void;
  readonly onToggleTag: (tag: string) => void;
  readonly onClearGroups?: () => void;
  readonly onClearTiers?: () => void;
  readonly onClearHealth?: () => void;
  readonly onClearTags?: () => void;
  readonly onSortChange?: (sort: AIHubSortBy) => void;
  readonly onToggleCurrentFirst?: () => void;
  readonly onSelectPreset?: (presetId: string) => void;
  readonly onSavePreset?: (name: string, overwriteId?: string) => void;
  readonly onDeletePreset?: (presetId: string) => void;
  readonly onResetFilters: () => void;
  readonly onOpenGroupManager: () => void;
  readonly onOpenTagManager?: () => void;
}

export const AccountFilterPopover: React.FC<AccountFilterPopoverProps> = ({
  activePlatform,
  groups,
  allTags,
  availableTiers,
  tierCounts,
  groupCounts,
  tagCounts,
  groupFilters,
  tierFilters,
  healthFilters,
  tagFilters,
  sortBy,
  currentFirst = true,
  presets = [],
  activePresetId = "",
  onToggleGroup,
  onToggleTier,
  onToggleHealth,
  onToggleTag,
  onClearGroups,
  onClearTiers,
  onClearHealth,
  onClearTags,
  onSortChange,
  onToggleCurrentFirst,
  onSelectPreset,
  onSavePreset,
  onDeletePreset,
  onResetFilters,
  onOpenGroupManager,
  onOpenTagManager,
}) => {
  const [open, setOpen] = useState(false);
  const rootRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent) => {
      if (rootRef.current && !rootRef.current.contains(e.target as Node)) {
        setOpen(false);
      }
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setOpen(false);
    };
    document.addEventListener("mousedown", onDown);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDown);
      document.removeEventListener("keydown", onKey);
    };
  }, [open]);

  const scopedGroups = useMemo(
    () => (activePlatform === "all" ? groups : groups.filter((g) => g.platform === activePlatform)),
    [activePlatform, groups],
  );
  const tierOptions = useMemo(
    () => buildScopedTierOptions(activePlatform, availableTiers, tierFilters),
    [activePlatform, availableTiers, tierFilters],
  );
  const healthOptions = useMemo(
    () => HealthOptionList.filter((h) => h.id !== "expiring" || activePlatform === "all" || activePlatform === "workbuddy"),
    [activePlatform],
  );

  const validTagSet = useMemo(() => new Set(allTags), [allTags]);
  const effectiveTagFilters = useMemo(
    () => tagFilters.filter((t) => validTagSet.has(t)),
    [tagFilters, validTagSet],
  );
  const activeCount = healthFilters.length + tierFilters.length + groupFilters.length + effectiveTagFilters.length;
  const totalTierCount = useMemo(() => sumCounts(tierCounts), [tierCounts]);
  const totalGroupCount = useMemo(() => sumCounts(groupCounts), [groupCounts]);
  const activePreset = useMemo(
    () => (activePresetId ? presets.find((p) => p.id === activePresetId) : undefined),
    [activePresetId, presets],
  );
  const isPresetDirty = useMemo(() => {
    if (!activePreset) return false;
    const presetValidTags = activePreset.tagFilters.filter((t) => validTagSet.has(t));
    return (
      activePreset.sortBy !== (sortBy ?? "manual") ||
      activePreset.currentFirst !== currentFirst ||
      !sameUnordered(activePreset.groupFilters, groupFilters) ||
      !sameUnordered(activePreset.tierFilters, tierFilters) ||
      !sameUnordered(activePreset.healthFilters, healthFilters) ||
      !sameUnordered(presetValidTags, effectiveTagFilters)
    );
  }, [activePreset, sortBy, currentFirst, groupFilters, tierFilters, healthFilters, effectiveTagFilters, validTagSet]);

  const handleClearHealth = () => {
    if (healthFilters.length === 0) return;
    if (onClearHealth) onClearHealth();
    else for (const h of healthFilters) onToggleHealth(h);
  };
  const handleClearTiers = () => {
    if (tierFilters.length === 0) return;
    if (onClearTiers) onClearTiers();
    else for (const t of tierFilters) onToggleTier(t);
  };
  const handleClearGroups = () => {
    if (groupFilters.length === 0) return;
    if (onClearGroups) onClearGroups();
    else for (const g of groupFilters) onToggleGroup(g);
  };
  const handleClearTags = () => {
    if (tagFilters.length === 0) return;
    if (onClearTags) onClearTags();
    else for (const t of tagFilters) onToggleTag(t);
  };

  return (
    <div className="relative flex shrink-0 items-center gap-1.5" ref={rootRef}>
      {/* 聚合配置（筛选 + 排序）触发按钮 */}
      <button
        type="button"
        data-testid="filter-popover-trigger"
        aria-expanded={open}
        aria-haspopup="dialog"
        onClick={() => setOpen((v) => !v)}
        className="mote-focus-ring inline-flex h-8 shrink-0 items-center gap-1.5 rounded-[9px] px-2.5 text-xs font-medium whitespace-nowrap cursor-pointer transition-colors"
        style={{
          backgroundColor: open ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
          color: open ? "var(--mote-accent)" : "var(--mote-text-secondary)",
          border: open ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
        }}
      >
        <SlidersHorizontal size={13} />
        <span>配置</span>
      </button>

      {/* 筛选与排序配置 Popover 面板 */}
      {open && (
        <div
          role="dialog"
          aria-label="筛选与排序配置面板"
          data-testid="filter-popover-panel"
          className="mote-animate-panel absolute right-0 top-10 z-50 flex w-[388px] max-w-[92vw] max-h-[calc(100vh-110px)] flex-col gap-3 overflow-y-auto rounded-[14px] p-3.5"
          style={{
            backgroundColor: "var(--mote-surface)",
            border: "1px solid var(--mote-border)",
            boxShadow: "var(--mote-shadow-float)",
          }}
        >
          {/* 配置方案 Tabs（显式保存与切换） */}
          {onSelectPreset && onSavePreset && (
            <>
              <ConfigPresetBar
                presets={presets}
                activePresetId={activePresetId}
                isDirty={isPresetDirty}
                onSelectPreset={onSelectPreset}
                onSavePreset={onSavePreset}
                onDeletePreset={onDeletePreset}
              />
              <div style={{ borderTop: "1px solid var(--mote-border)" }} />
            </>
          )}
          {/* 0. 排序方式（含当前账号置顶开关） */}
          {sortBy && onSortChange && (
            <>
              <FilterSection
                title="排序方式"
                action={
                  onToggleCurrentFirst ? (
                    <button
                      type="button"
                      role="switch"
                      aria-checked={currentFirst}
                      data-testid="filter-current-first"
                      onClick={onToggleCurrentFirst}
                      className="mote-focus-ring inline-flex h-5 items-center gap-1 rounded-full px-2 text-[10px] font-medium cursor-pointer transition-colors"
                      style={{
                        backgroundColor: currentFirst ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                        color: currentFirst ? "var(--mote-accent)" : "var(--mote-text-tertiary)",
                        border: currentFirst ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
                      }}
                    >
                      <Pin size={10} />
                      <span>当前号置顶</span>
                    </button>
                  ) : undefined
                }
              >
                {SortOptions.map((opt) => (
                  <MultiChip
                    key={opt.value}
                    testId={`sort-option-${opt.value}`}
                    active={sortBy === opt.value}
                    label={opt.label}
                    onClick={() => onSortChange(opt.value)}
                  />
                ))}
              </FilterSection>
              <div style={{ borderTop: "1px solid var(--mote-border)" }} />
            </>
          )}
          {/* 1. 账号状态（多选） */}
          <FilterSection title="账号状态">
            <MultiChip
              testId="filter-health-all"
              active={healthFilters.length === 0}
              label="全部"
              onClick={handleClearHealth}
            />
            {healthOptions.map((opt) => (
              <MultiChip
                key={opt.id}
                testId={`filter-health-${opt.id}`}
                active={healthFilters.includes(opt.id)}
                label={opt.label}
                onClick={() => onToggleHealth(opt.id)}
              />
            ))}
          </FilterSection>

          {/* 2. 套餐类型（多选） */}
          <FilterSection title="套餐类型">
            <MultiChip
              testId="filter-tier-all"
              active={tierFilters.length === 0}
              label="全部"
              count={totalTierCount}
              onClick={handleClearTiers}
            />
            {tierOptions.map((opt) => (
              <MultiChip
                key={opt.value}
                testId={`filter-tier-${opt.value}`}
                active={tierFilters.includes(opt.value)}
                label={opt.label}
                count={tierCounts ? (tierCounts[opt.value] ?? 0) : undefined}
                onClick={() => onToggleTier(opt.value)}
              />
            ))}
          </FilterSection>

          {/* 3. 账号分组（多选） */}
          {scopedGroups.length > 0 && (
            <FilterSection
              title="账号分组"
              action={
                <button
                  type="button"
                  data-testid="popover-open-group-manager"
                  onClick={() => {
                    setOpen(false);
                    onOpenGroupManager();
                  }}
                  className="inline-flex items-center gap-1 text-[11px] font-medium cursor-pointer hover:underline"
                  style={{ color: "var(--mote-accent)" }}
                >
                  <FolderKanban size={11} />
                  管理分组
                </button>
              }
            >
              <MultiChip
                testId="filter-group-all"
                active={groupFilters.length === 0}
                label="全部"
                count={totalGroupCount}
                onClick={handleClearGroups}
              />
              {scopedGroups.map((g) => (
                <MultiChip
                  key={g.id}
                  testId={`filter-group-${g.id}`}
                  active={groupFilters.includes(g.id)}
                  label={g.name}
                  count={groupCounts ? (groupCounts[g.id] ?? 0) : undefined}
                  onClick={() => onToggleGroup(g.id)}
                />
              ))}
              <MultiChip
                testId="filter-group-__ungrouped__"
                active={groupFilters.includes("__ungrouped__")}
                label="未分组"
                count={groupCounts ? (groupCounts.__ungrouped__ ?? 0) : undefined}
                onClick={() => onToggleGroup("__ungrouped__")}
              />
            </FilterSection>
          )}

          {/* 4. 自定义标签（多选） */}
          {(allTags.length > 0 || Boolean(onOpenTagManager)) && (
            <FilterSection
              title="自定义标签"
              action={
                onOpenTagManager ? (
                  <button
                    type="button"
                    data-testid="popover-open-tag-manager"
                    onClick={() => {
                      setOpen(false);
                      onOpenTagManager();
                    }}
                    className="inline-flex items-center gap-1 text-[11px] font-medium cursor-pointer hover:underline"
                    style={{ color: "var(--mote-accent)" }}
                  >
                    <Tags size={11} />
                    管理标签
                  </button>
                ) : undefined
              }
            >
              {allTags.length > 0 ? (
                <>
                  <MultiChip
                    testId="filter-tag-all"
                    active={effectiveTagFilters.length === 0}
                    label="全部"
                    onClick={handleClearTags}
                  />
                  {allTags.map((tag) => (
                    <MultiChip
                      key={tag}
                      testId={`filter-tag-${tag}`}
                      active={effectiveTagFilters.includes(tag)}
                      label={`#${tag}`}
                      count={tagCounts ? (tagCounts[tag] ?? 0) : undefined}
                      onClick={() => onToggleTag(tag)}
                    />
                  ))}
                </>
              ) : (
                <span className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                  暂无标签，点击右侧「管理标签」新建
                </span>
              )}
            </FilterSection>
          )}

          {/* 底栏 */}
          <div
            className="flex items-center justify-between gap-2 pt-2.5 text-[11px]"
            style={{ borderTop: "1px solid var(--mote-border)" }}
          >
            <span style={{ color: "var(--mote-text-tertiary)" }}>
              支持多选组合 · 同时作用于总览推荐
            </span>
            {activeCount > 0 && (
              <button
                type="button"
                data-testid="filter-popover-clear"
                onClick={onResetFilters}
                className="font-medium cursor-pointer hover:underline"
                style={{ color: "var(--mote-text-secondary)" }}
              >
                清空
              </button>
            )}
          </div>
        </div>
      )}
    </div>
  );
};

const FilterSection: React.FC<{
  readonly title: string;
  readonly action?: React.ReactNode;
  readonly children: React.ReactNode;
}> = ({ title, action, children }) => (
  <div className="flex flex-col gap-1.5">
    <div className="flex items-center justify-between gap-2">
      <span className="text-[11px] font-semibold" style={{ color: "var(--mote-text-secondary)" }}>
        {title}
      </span>
      {action}
    </div>
    <div className="flex flex-wrap gap-1.5">{children}</div>
  </div>
);

const MultiChip: React.FC<{
  readonly active: boolean;
  readonly label: string;
  readonly count?: number;
  readonly testId?: string;
  readonly onClick: () => void;
}> = ({ active, label, count, testId, onClick }) => (
  <button
    type="button"
    data-testid={testId}
    aria-pressed={active}
    onClick={onClick}
    className={`mote-focus-ring inline-flex h-7 items-center gap-1 rounded-[8px] text-[11px] font-medium cursor-pointer transition-colors ${
      count !== undefined ? "pl-2.5 pr-1.5" : "px-2.5"
    }`}
    style={{
      backgroundColor: active ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
      color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
      border: active ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
    }}
  >
    {active && <Check size={11} className="shrink-0" />}
    <span>{label}</span>
    {count !== undefined && (
      <span
        data-testid={testId ? `${testId}-count` : undefined}
        className="ml-0.5 inline-flex h-[16px] min-w-[16px] items-center justify-center rounded-full px-1 font-mono text-[10px] font-semibold leading-none tabular-nums"
        style={{
          backgroundColor: active ? "var(--mote-accent)" : "var(--mote-surface)",
          color: active ? "#fff" : count > 0 ? "var(--mote-text-secondary)" : "var(--mote-text-tertiary)",
          border: active ? "1px solid transparent" : "1px solid var(--mote-border)",
        }}
      >
        {count}
      </span>
    )}
  </button>
);
