import React, { useMemo, useState } from "react";
import {
  Activity,
  Ban,
  Check,
  FolderKanban,
  Layers,
  ListFilter,
  Pin,
  RotateCcw,
  SlidersHorizontal,
  X,
} from "lucide-react";
import { MotePopover } from "@mote/core-design-system";
import {
  getAIPlatformPlugin,
  normalizeSortBy,
  type AIConfigPreset,
  type AISortBy,
  type AccountGroup,
  type AccountHealth,
} from "@mote/ai-sdk";
import { ConfigPresetBar } from "./ConfigPresetBar";
import { FilterTagSection } from "./FilterTagSection";

const SortOptions: readonly { readonly value: AISortBy; readonly label: string }[] = [
  { value: "manual", label: "手动顺序" },
  { value: "quota_desc", label: "余量高 → 低" },
  { value: "quota_asc", label: "余量低 → 高" },
  { value: "reset_asc", label: "重置 / 到期最早" },
  { value: "recent", label: "最近切换 / 使用" },
];

const HealthOptionList: readonly { readonly id: AccountHealth; readonly label: string }[] = [
  { id: "healthy", label: "健康" },
  { id: "abnormal", label: "异常" },
];

const DefaultAllTierOptions: readonly { readonly value: string; readonly label: string }[] = [
  { value: "ULTRA", label: "ULTRA 20X" },
  { value: "ULTRA_LITE", label: "ULTRA 5X" },
  { value: "PRO", label: "PRO / PLUS" },
  { value: "ENTERPRISE", label: "企业版 / Team" },
  { value: "FREE", label: "FREE" },
  { value: "TRIAL", label: "TRIAL" },
  { value: "API_KEY", label: "API Key" },
];

const FallbackTierLabels: Readonly<Record<string, string>> = {
  ULTRA: "ULTRA 20X",
  ULTRA_LITE: "ULTRA 5X",
  PRO: "PRO / PLUS",
  ENTERPRISE: "企业版 / Team",
  FREE: "FREE",
  TRIAL: "TRIAL",
  API_KEY: "API Key",
};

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

function buildScopedTierOptions(
  scope: string,
  availableTiers: readonly string[] | undefined,
  selectedTiers: readonly string[],
): readonly { readonly value: string; readonly label: string }[] {
  const plugin = scope && scope !== "all" ? getAIPlatformPlugin(scope) : undefined;
  const base = plugin?.tierFilterOptions ?? DefaultAllTierOptions;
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
  readonly activePlatform: string;
  readonly groups: readonly AccountGroup[];
  readonly allTags: readonly string[];
  readonly availableTiers?: readonly string[];
  readonly healthCounts?: Readonly<Record<string, number>>;
  readonly tierCounts?: Readonly<Record<string, number>>;
  readonly groupCounts?: Readonly<Record<string, number>>;
  readonly tagCounts?: Readonly<Record<string, number>>;
  readonly groupFilters: readonly string[];
  readonly tierFilters: readonly string[];
  readonly healthFilters: readonly AccountHealth[];
  readonly tagFilters: readonly string[];
  readonly excludeTagFilters?: readonly string[];
  readonly sortBy?: AISortBy;
  readonly currentFirst?: boolean;
  readonly presets?: readonly AIConfigPreset[];
  readonly activePresetId?: string;
  readonly onToggleGroup: (gid: string) => void;
  readonly onToggleTier: (tier: string) => void;
  readonly onToggleHealth: (h: AccountHealth) => void;
  readonly onToggleTag: (tag: string) => void;
  readonly onToggleExcludeTag?: (tag: string) => void;
  readonly onClearGroups?: () => void;
  readonly onClearTiers?: () => void;
  readonly onClearHealth?: () => void;
  readonly onClearTags?: () => void;
  readonly onSortChange?: (sort: AISortBy) => void;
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
  healthCounts,
  tierCounts,
  groupCounts,
  tagCounts,
  groupFilters,
  tierFilters,
  healthFilters,
  tagFilters,
  excludeTagFilters = [],
  sortBy,
  currentFirst = true,
  presets = [],
  activePresetId = "",
  onToggleGroup,
  onToggleTier,
  onToggleHealth,
  onToggleTag,
  onToggleExcludeTag,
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
  const normalizedSort = normalizeSortBy(sortBy);

  const scopedGroups = useMemo(
    () => (activePlatform === "all" ? groups : groups.filter((g) => g.platform === activePlatform)),
    [activePlatform, groups],
  );
  const tierOptions = useMemo(
    () => buildScopedTierOptions(activePlatform, availableTiers, tierFilters),
    [activePlatform, availableTiers, tierFilters],
  );
  const validTagLowerSet = useMemo(() => new Set(allTags.map((t) => t.toLowerCase())), [allTags]);
  const effectiveTagFilters = useMemo(
    () => tagFilters.filter((t) => validTagLowerSet.has(t.trim().toLowerCase())),
    [tagFilters, validTagLowerSet],
  );
  const effectiveExcludeTagFilters = useMemo(
    () => excludeTagFilters.filter((t) => validTagLowerSet.has(t.trim().toLowerCase())),
    [excludeTagFilters, validTagLowerSet],
  );
  const activeCount =
    healthFilters.length +
    tierFilters.length +
    groupFilters.length +
    effectiveTagFilters.length +
    effectiveExcludeTagFilters.length;
  const sortChanged = Boolean(sortBy && normalizedSort !== "manual" && normalizedSort !== "priority");
  const totalHealthCount = useMemo(() => sumCounts(healthCounts), [healthCounts]);
  const totalTierCount = useMemo(() => sumCounts(tierCounts), [tierCounts]);
  const totalGroupCount = useMemo(() => sumCounts(groupCounts), [groupCounts]);
  const activePreset = useMemo(
    () => (activePresetId ? presets.find((p) => p.id === activePresetId) : undefined),
    [activePresetId, presets],
  );
  const isPresetDirty = useMemo(() => {
    if (!activePreset) return false;
    const presetValidTags = activePreset.tagFilters.filter((t) => validTagLowerSet.has(t.trim().toLowerCase()));
    const presetValidExcludes = (activePreset.excludeTagFilters ?? []).filter((t) =>
      validTagLowerSet.has(t.trim().toLowerCase()),
    );
    return (
      normalizeSortBy(activePreset.sortBy) !== normalizedSort ||
      (activePreset.currentFirst !== undefined && activePreset.currentFirst !== currentFirst) ||
      !sameUnordered(activePreset.groupFilters, groupFilters) ||
      !sameUnordered(activePreset.tierFilters, tierFilters) ||
      !sameUnordered(activePreset.healthFilters, healthFilters) ||
      !sameUnordered(presetValidTags, effectiveTagFilters) ||
      !sameUnordered(presetValidExcludes, effectiveExcludeTagFilters)
    );
  }, [
    activePreset,
    normalizedSort,
    currentFirst,
    groupFilters,
    tierFilters,
    healthFilters,
    effectiveTagFilters,
    effectiveExcludeTagFilters,
    validTagLowerSet,
  ]);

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
    if (tagFilters.length === 0 && excludeTagFilters.length === 0) return;
    if (onClearTags) onClearTags();
    else {
      for (const t of tagFilters) onToggleTag(t);
      if (onToggleExcludeTag) {
        for (const t of excludeTagFilters) onToggleExcludeTag(t);
      }
    }
  };

  const hasActiveTagSummary = effectiveTagFilters.length > 0 || effectiveExcludeTagFilters.length > 0;

  return (
    <div className="relative flex shrink-0 items-center gap-1.5">
      <MotePopover
        open={open}
        onOpenChange={setOpen}
        side="bottom"
        align="end"
        sideOffset={8}
        role="dialog"
        ariaLabel="筛选与排序配置面板"
        testId="filter-popover-panel"
        contentClassName="flex w-[448px] max-w-[94vw] max-h-[min(680px,calc(100vh-88px))] flex-col overflow-hidden rounded-[16px] p-0"
        contentStyle={{
          backgroundColor: "var(--mote-surface)",
          border: "1px solid var(--mote-border)",
          boxShadow: "var(--mote-shadow-float)",
        }}
        trigger={
          <button
            type="button"
            data-testid="filter-popover-trigger"
            aria-expanded={open}
            aria-haspopup="dialog"
            title={activeCount > 0 ? `列表配置 · 已启用 ${activeCount} 项筛选` : "列表筛选与排序配置"}
            className="mote-focus-ring inline-flex h-8 shrink-0 items-center gap-1.5 rounded-[9px] px-2.5 text-xs font-medium whitespace-nowrap cursor-pointer transition-colors"
            style={{
              backgroundColor: open || activeCount > 0 ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
              color: open || activeCount > 0 ? "var(--mote-accent)" : "var(--mote-text-secondary)",
              border: open || activeCount > 0 ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
            }}
          >
            <SlidersHorizontal size={13} />
            <span>配置</span>
            {activeCount > 0 && (
              <span
                data-testid="filter-popover-badge"
                className="inline-flex h-[16px] min-w-[16px] items-center justify-center rounded-full px-1 font-mono text-[10px] font-bold leading-none tabular-nums"
                style={{
                  backgroundColor: "var(--mote-accent)",
                  color: "#fff",
                }}
              >
                {activeCount}
              </span>
            )}
          </button>
        }
      >
        {/* 顶部固定标题栏 */}
        <div
          className="flex shrink-0 items-center justify-between gap-2 px-4 py-2.5"
          style={{ borderBottom: "1px solid var(--mote-border)" }}
        >
          <div className="flex items-center gap-2">
            <SlidersHorizontal size={13} style={{ color: "var(--mote-accent)" }} />
            <span className="text-[12.5px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
              视图配置与筛选
            </span>
            {activeCount > 0 && (
              <span
                className="rounded-full px-1.5 py-0.5 font-mono text-[10px] font-semibold leading-none tabular-nums"
                style={{
                  backgroundColor: "var(--mote-accent-soft)",
                  color: "var(--mote-accent)",
                }}
              >
                {activeCount} 项生效
              </span>
            )}
          </div>
          <div className="flex items-center gap-1.5">
            {(activeCount > 0 || sortChanged) && (
              <button
                type="button"
                onClick={onResetFilters}
                className="mote-focus-ring inline-flex h-6 items-center gap-1 rounded-[7px] px-2 text-[11px] font-medium cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
                style={{ color: "var(--mote-text-secondary)", border: "1px solid var(--mote-border)" }}
              >
                <RotateCcw size={10} />
                <span>重置</span>
              </button>
            )}
            <button
              type="button"
              aria-label="关闭配置面板"
              onClick={() => setOpen(false)}
              className="mote-focus-ring inline-flex h-6 w-6 items-center justify-center rounded-[7px] cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
              style={{ color: "var(--mote-text-tertiary)" }}
            >
              <X size={13} />
            </button>
          </div>
        </div>

        {/* 中部舒适滚动内容区 */}
        <div className="flex min-h-0 flex-1 flex-col gap-2.5 overflow-y-auto px-3.5 py-2.5">
          {(Boolean(onSelectPreset && onSavePreset) || Boolean(sortBy && onSortChange)) && (
            <div
              className="flex flex-col gap-2 rounded-[12px] p-2.5"
              style={{
                backgroundColor: "var(--mote-surface-subtle)",
                border: "1px solid var(--mote-border)",
              }}
            >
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
                  {sortBy && onSortChange && (
                    <div style={{ borderTop: "1px solid var(--mote-border)" }} />
                  )}
                </>
              )}

              {sortBy && onSortChange && (
                <FilterSection
                  title="排序方式"
                  icon={<ListFilter size={12} />}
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
                          backgroundColor: currentFirst ? "var(--mote-accent-soft)" : "var(--mote-surface)",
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
                      active={normalizedSort === opt.value}
                      label={opt.label}
                      idleBg="var(--mote-surface)"
                      onClick={() => onSortChange(opt.value)}
                    />
                  ))}
                </FilterSection>
              )}
            </div>
          )}

          <div className="flex flex-col gap-3">
            <FilterSection title="账号状态" icon={<Activity size={12} />}>
              <MultiChip
                testId="filter-health-all"
                active={healthFilters.length === 0}
                label="全部"
                count={totalHealthCount}
                onClick={handleClearHealth}
              />
              {HealthOptionList.map((opt) => (
                <MultiChip
                  key={opt.id}
                  testId={`filter-health-${opt.id}`}
                  active={healthFilters.includes(opt.id)}
                  label={opt.label}
                  count={healthCounts ? (healthCounts[opt.id] ?? 0) : undefined}
                  onClick={() => onToggleHealth(opt.id)}
                />
              ))}
            </FilterSection>

            <div style={{ borderTop: "1px solid var(--mote-border)" }} />

            <FilterSection title="套餐类型" icon={<Layers size={12} />}>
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

            {scopedGroups.length > 0 && (
              <>
                <div style={{ borderTop: "1px solid var(--mote-border)" }} />
                <FilterSection
                  title="账号分组"
                  icon={<FolderKanban size={12} />}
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
              </>
            )}

            {(allTags.length > 0 || Boolean(onOpenTagManager)) && (
              <>
                <div style={{ borderTop: "1px solid var(--mote-border)" }} />
                <FilterTagSection
                  allTags={allTags}
                  tagCounts={tagCounts}
                  includeTags={effectiveTagFilters}
                  excludeTags={effectiveExcludeTagFilters}
                  onToggleIncludeTag={onToggleTag}
                  onToggleExcludeTag={onToggleExcludeTag}
                  onClearAllTags={handleClearTags}
                  onOpenTagManager={onOpenTagManager}
                  onClosePopover={() => setOpen(false)}
                />
              </>
            )}
          </div>
        </div>

        {/* 底部固定状态总结与快捷关闭 */}
        <div
          className="flex shrink-0 flex-col gap-2 px-4 py-2.5 text-[11px]"
          style={{
            borderTop: "1px solid var(--mote-border)",
            backgroundColor: "var(--mote-surface-subtle)",
          }}
        >
          {hasActiveTagSummary && (
            <div className="flex flex-wrap items-center gap-1" data-testid="filter-active-tag-summary">
              {effectiveTagFilters.map((tag) => (
                <button
                  key={`inc-${tag}`}
                  type="button"
                  data-testid={`filter-active-include-${tag}`}
                  onClick={() => onToggleTag(tag)}
                  title={`点击移除包含标签 #${tag}`}
                  className="inline-flex h-5 items-center gap-1 rounded-full px-2 text-[10px] font-medium cursor-pointer transition-opacity hover:opacity-80"
                  style={{
                    backgroundColor: "var(--mote-accent-soft)",
                    color: "var(--mote-accent)",
                    border: "1px solid var(--mote-accent)",
                  }}
                >
                  <Check size={9} />
                  <span>含 #{tag}</span>
                  <X size={9} />
                </button>
              ))}
              {effectiveExcludeTagFilters.map((tag) => (
                <button
                  key={`exc-${tag}`}
                  type="button"
                  data-testid={`filter-active-exclude-${tag}`}
                  onClick={() => onToggleExcludeTag?.(tag)}
                  title={`点击移除排除标签 #${tag}`}
                  className="inline-flex h-5 items-center gap-1 rounded-full px-2 text-[10px] font-medium cursor-pointer transition-opacity hover:opacity-80"
                  style={{
                    backgroundColor: "var(--mote-danger-soft)",
                    color: "var(--mote-danger)",
                    border: "1px solid var(--mote-danger)",
                  }}
                >
                  <Ban size={9} />
                  <span>不含 #{tag}</span>
                  <X size={9} />
                </button>
              ))}
            </div>
          )}

          <div className="flex items-center justify-between gap-2">
            <span style={{ color: "var(--mote-text-tertiary)" }}>
              支持包含/排除组合 · 同步作用于总览推荐
            </span>
            <div className="flex shrink-0 items-center gap-1.5">
              {activeCount > 0 && (
                <button
                  type="button"
                  data-testid="filter-popover-clear"
                  onClick={onResetFilters}
                  className="mote-focus-ring h-6 rounded-[7px] px-2 text-[11px] font-medium cursor-pointer transition-colors hover:bg-[var(--mote-surface)]"
                  style={{ color: "var(--mote-text-secondary)", border: "1px solid var(--mote-border)" }}
                >
                  清空
                </button>
              )}
              <button
                type="button"
                onClick={() => setOpen(false)}
                className="mote-focus-ring h-6 rounded-[7px] px-2.5 text-[11px] font-semibold cursor-pointer transition-opacity hover:opacity-90"
                style={{ backgroundColor: "var(--mote-accent)", color: "#fff" }}
              >
                完成
              </button>
            </div>
          </div>
        </div>
      </MotePopover>
    </div>
  );
};

const FilterSection: React.FC<{
  readonly title: string;
  readonly icon?: React.ReactNode;
  readonly action?: React.ReactNode;
  readonly children: React.ReactNode;
}> = ({ title, icon, action, children }) => (
  <div className="flex flex-col gap-1.5">
    <div className="flex items-center justify-between gap-2">
      <div className="flex items-center gap-1.5">
        {icon && <span style={{ color: "var(--mote-text-tertiary)" }}>{icon}</span>}
        <span className="text-[11px] font-semibold" style={{ color: "var(--mote-text-secondary)" }}>
          {title}
        </span>
      </div>
      {action}
    </div>
    <div className="flex flex-wrap gap-1.5">{children}</div>
  </div>
);

const MultiChip: React.FC<{
  readonly active: boolean;
  readonly label: string;
  readonly count?: number;
  readonly idleBg?: string;
  readonly testId?: string;
  readonly onClick: () => void;
}> = ({ active, label, count, idleBg = "var(--mote-surface-subtle)", testId, onClick }) => (
  <button
    type="button"
    data-testid={testId}
    aria-pressed={active}
    onClick={onClick}
    className={`mote-focus-ring inline-flex h-7 items-center gap-1 rounded-[8px] text-[11px] font-medium cursor-pointer transition-colors ${
      count !== undefined ? "pl-2.5 pr-1.5" : "px-2.5"
    }`}
    style={{
      backgroundColor: active ? "var(--mote-accent-soft)" : idleBg,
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
