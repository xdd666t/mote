import React, { useEffect, useMemo, useRef, useState } from "react";
import { Check, FolderKanban, RotateCcw, SlidersHorizontal, X } from "lucide-react";
import type { AIPlatformScope, AccountGroup } from "@mote/domain";
import type { AIHubHealthFilter } from "./AIHubState";

const HealthOptionList: readonly { readonly id: AIHubHealthFilter; readonly label: string }[] = [
  { id: "healthy", label: "健康" },
  { id: "low", label: "低额" },
  { id: "reauth", label: "待处理" },
  { id: "expiring", label: "临期" },
];

const TierOptionsByScope: Record<AIPlatformScope, readonly { readonly value: string; readonly label: string }[]> = {
  all: [
    { value: "ULTRA", label: "ULTRA" },
    { value: "ULTRA_LITE", label: "ULTRA LITE" },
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
    { value: "ULTRA", label: "ULTRA" },
    { value: "ULTRA_LITE", label: "ULTRA LITE" },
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
};

const FallbackTierLabels: Readonly<Record<string, string>> = {
  ULTRA: "ULTRA",
  ULTRA_LITE: "ULTRA LITE",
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

interface ActiveChip {
  readonly key: string;
  readonly label: string;
  readonly onRemove: () => void;
}

export interface AccountFilterPopoverProps {
  readonly activePlatform: AIPlatformScope;
  readonly groups: readonly AccountGroup[];
  readonly allTags: readonly string[];
  readonly availableTiers?: readonly string[];
  readonly groupFilters: readonly string[];
  readonly tierFilters: readonly string[];
  readonly healthFilters: readonly AIHubHealthFilter[];
  readonly tagFilters: readonly string[];
  readonly onToggleGroup: (gid: string) => void;
  readonly onToggleTier: (tier: string) => void;
  readonly onToggleHealth: (h: AIHubHealthFilter) => void;
  readonly onToggleTag: (tag: string) => void;
  readonly onResetFilters: () => void;
  readonly onOpenGroupManager: () => void;
}

export const AccountFilterPopover: React.FC<AccountFilterPopoverProps> = ({
  activePlatform,
  groups,
  allTags,
  availableTiers,
  groupFilters,
  tierFilters,
  healthFilters,
  tagFilters,
  onToggleGroup,
  onToggleTier,
  onToggleHealth,
  onToggleTag,
  onResetFilters,
  onOpenGroupManager,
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
  const groupNameMap = useMemo(() => new Map(scopedGroups.map((g) => [g.id, g.name])), [scopedGroups]);
  const tierOptions = useMemo(
    () => buildScopedTierOptions(activePlatform, availableTiers, tierFilters),
    [activePlatform, availableTiers, tierFilters],
  );
  const tierLabelMap = useMemo(() => new Map(tierOptions.map((o) => [o.value, o.label])), [tierOptions]);
  const healthOptions = useMemo(
    () => HealthOptionList.filter((h) => h.id !== "expiring" || activePlatform === "all" || activePlatform === "workbuddy"),
    [activePlatform],
  );
  const healthLabelMap = useMemo(() => new Map(HealthOptionList.map((h) => [h.id, h.label])), []);

  const activeChips = useMemo<ActiveChip[]>(() => {
    const out: ActiveChip[] = [];
    for (const h of healthFilters) {
      out.push({ key: `h:${h}`, label: healthLabelMap.get(h) ?? h, onRemove: () => onToggleHealth(h) });
    }
    for (const t of tierFilters) {
      out.push({ key: `t:${t}`, label: tierLabelMap.get(t) ?? t, onRemove: () => onToggleTier(t) });
    }
    for (const gid of groupFilters) {
      const label = gid === "__ungrouped__" ? "未分组" : (groupNameMap.get(gid) ?? gid);
      out.push({ key: `g:${gid}`, label, onRemove: () => onToggleGroup(gid) });
    }
    for (const tag of tagFilters) {
      out.push({ key: `tag:${tag}`, label: `#${tag}`, onRemove: () => onToggleTag(tag) });
    }
    return out;
  }, [
    healthFilters,
    tierFilters,
    groupFilters,
    tagFilters,
    healthLabelMap,
    tierLabelMap,
    groupNameMap,
    onToggleHealth,
    onToggleTier,
    onToggleGroup,
    onToggleTag,
  ]);

  const activeCount = activeChips.length;
  const visibleSummaryChips = activeChips.slice(0, 2);
  const overflowCount = Math.max(0, activeCount - visibleSummaryChips.length);

  return (
    <div className="relative flex shrink-0 items-center gap-1.5" ref={rootRef}>
      {/* 平铺 1~2 个已选条件小标签，超出折叠为 +N */}
      {visibleSummaryChips.map((chip) => (
        <span
          key={chip.key}
          data-testid={`active-filter-chip-${chip.key}`}
          className="inline-flex h-6 max-w-[108px] shrink-0 items-center gap-1 rounded-full px-2 text-[11px] font-medium whitespace-nowrap"
          style={{
            backgroundColor: "var(--mote-accent-soft)",
            color: "var(--mote-accent)",
            border: "1px solid var(--mote-accent-ring, var(--mote-border))",
          }}
        >
          <span className="truncate">{chip.label}</span>
          <button
            type="button"
            aria-label={`移除筛选 ${chip.label}`}
            onClick={chip.onRemove}
            className="inline-flex h-3.5 w-3.5 shrink-0 items-center justify-center rounded-full cursor-pointer hover:bg-black/10"
          >
            <X size={10} />
          </button>
        </span>
      ))}
      {overflowCount > 0 && (
        <button
          type="button"
          data-testid="active-filter-overflow"
          onClick={() => setOpen((v) => !v)}
          className="inline-flex h-6 shrink-0 items-center rounded-full px-2 font-mono text-[11px] font-semibold cursor-pointer"
          style={{
            backgroundColor: "var(--mote-accent-soft)",
            color: "var(--mote-accent)",
            border: "1px solid var(--mote-accent-ring, var(--mote-border))",
          }}
        >
          +{overflowCount}
        </button>
      )}

      {/* 聚合多选筛选触发按钮 */}
      <div className="inline-flex shrink-0 items-center gap-1">
        <button
          type="button"
          data-testid="filter-popover-trigger"
          aria-expanded={open}
          aria-haspopup="dialog"
          onClick={() => setOpen((v) => !v)}
          className="mote-focus-ring inline-flex h-7 shrink-0 items-center gap-1.5 rounded-[8px] px-2.5 text-[11px] font-medium whitespace-nowrap cursor-pointer transition-colors"
          style={{
            backgroundColor: open || activeCount > 0 ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
            color: open || activeCount > 0 ? "var(--mote-accent)" : "var(--mote-text-secondary)",
            border: open || activeCount > 0 ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
          }}
        >
          <SlidersHorizontal size={12} />
          <span>筛选</span>
          {activeCount > 0 && (
            <span
              className="inline-flex h-4 min-w-[16px] items-center justify-center rounded-full px-1 font-mono text-[10px] font-bold tabular-nums"
              style={{ backgroundColor: "var(--mote-accent)", color: "#fff" }}
            >
              {activeCount}
            </span>
          )}
        </button>

        {activeCount > 0 && (
          <button
            type="button"
            data-testid="filter-reset-btn"
            title="清空全部筛选条件"
            aria-label="清空全部筛选条件"
            onClick={onResetFilters}
            className="mote-focus-ring inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-[8px] cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
            style={{ color: "var(--mote-text-tertiary)", border: "1px solid var(--mote-border)" }}
          >
            <RotateCcw size={12} />
          </button>
        )}
      </div>

      {/* 多选筛选 Popover 面板 */}
      {open && (
        <div
          role="dialog"
          aria-label="多维筛选面板"
          data-testid="filter-popover-panel"
          className="mote-animate-panel absolute right-0 top-9 z-50 flex w-[356px] max-w-[92vw] flex-col gap-3 rounded-[14px] p-3.5"
          style={{
            backgroundColor: "var(--mote-surface)",
            border: "1px solid var(--mote-border)",
            boxShadow: "var(--mote-shadow-float)",
          }}
        >
          {/* 1. 账号状态（多选） */}
          <FilterSection title="账号状态">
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
            {tierOptions.map((opt) => (
              <MultiChip
                key={opt.value}
                testId={`filter-tier-${opt.value}`}
                active={tierFilters.includes(opt.value)}
                label={opt.label}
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
              {scopedGroups.map((g) => (
                <MultiChip
                  key={g.id}
                  testId={`filter-group-${g.id}`}
                  active={groupFilters.includes(g.id)}
                  label={g.name}
                  onClick={() => onToggleGroup(g.id)}
                />
              ))}
              <MultiChip
                testId="filter-group-__ungrouped__"
                active={groupFilters.includes("__ungrouped__")}
                label="未分组"
                onClick={() => onToggleGroup("__ungrouped__")}
              />
            </FilterSection>
          )}

          {/* 4. 自定义标签（多选） */}
          {allTags.length > 0 && (
            <FilterSection title="自定义标签">
              {allTags.map((tag) => (
                <MultiChip
                  key={tag}
                  testId={`filter-tag-${tag}`}
                  active={tagFilters.includes(tag)}
                  label={`#${tag}`}
                  onClick={() => onToggleTag(tag)}
                />
              ))}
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
            <div className="flex items-center gap-2">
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
              <button
                type="button"
                onClick={() => setOpen(false)}
                className="rounded-[7px] px-2.5 py-1 font-semibold cursor-pointer"
                style={{ backgroundColor: "var(--mote-accent)", color: "#fff" }}
              >
                完成
              </button>
            </div>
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
  readonly testId?: string;
  readonly onClick: () => void;
}> = ({ active, label, testId, onClick }) => (
  <button
    type="button"
    data-testid={testId}
    aria-pressed={active}
    onClick={onClick}
    className="mote-focus-ring inline-flex h-7 items-center gap-1 rounded-[8px] px-2.5 text-[11px] font-medium cursor-pointer transition-colors"
    style={{
      backgroundColor: active ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
      color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
      border: active ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
    }}
  >
    {active && <Check size={11} className="shrink-0" />}
    <span>{label}</span>
  </button>
);
