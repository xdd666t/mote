import React, { useMemo, useState } from "react";
import { Ban, Check, Plus, Search, Tags, X } from "lucide-react";

export interface FilterTagSectionProps {
  readonly allTags: readonly string[];
  readonly tagCounts?: Readonly<Record<string, number>>;
  readonly includeTags: readonly string[];
  readonly excludeTags: readonly string[];
  readonly onToggleIncludeTag: (tag: string) => void;
  readonly onToggleExcludeTag?: (tag: string) => void;
  readonly onClearAllTags: () => void;
  readonly onOpenTagManager?: () => void;
  readonly onClosePopover: () => void;
}

/**
 * 自定义标签筛选分区：支持「包含（任意匹配）」与「排除（不含指定标签）」双模式无缝切换，
 * 同一标签云内通过蓝色对勾与红色禁用徽标区分三种状态，确保低心智负担且无歧义。
 */
export const FilterTagSection: React.FC<FilterTagSectionProps> = ({
  allTags,
  tagCounts,
  includeTags,
  excludeTags,
  onToggleIncludeTag,
  onToggleExcludeTag,
  onClearAllTags,
  onOpenTagManager,
  onClosePopover,
}) => {
  // @ephemeral-state: 标签筛选当前点击模式游标，真实包含/排除列表已由 OperationTrace 持久化
  const [mode, setMode] = useState<"include" | "exclude">(() =>
    onToggleExcludeTag && excludeTags.length > 0 && includeTags.length === 0 ? "exclude" : "include",
  );
  // @ephemeral-state: 多标签场景下的弹窗内临时搜索词
  const [tagSearch, setTagSearch] = useState("");

  const effectiveMode: "include" | "exclude" = onToggleExcludeTag ? mode : "include";

  const includeSet = useMemo(
    () => new Set(includeTags.map((t) => t.trim().toLowerCase())),
    [includeTags],
  );
  const excludeSet = useMemo(
    () => new Set(excludeTags.map((t) => t.trim().toLowerCase())),
    [excludeTags],
  );

  const visibleTags = useMemo(() => {
    const q = tagSearch.trim().toLowerCase();
    if (!q) return allTags;
    return allTags.filter((t) => t.toLowerCase().includes(q));
  }, [allTags, tagSearch]);

  const hasAnyTagFilter = includeTags.length > 0 || excludeTags.length > 0;

  return (
    <div className="flex flex-col gap-2" data-testid="filter-tag-section">
      <div className="flex flex-wrap items-center justify-between gap-1.5">
        <div className="flex items-center gap-1.5">
          <Tags size={12} style={{ color: "var(--mote-text-tertiary)" }} />
          <span className="text-[11px] font-semibold" style={{ color: "var(--mote-text-secondary)" }}>
            自定义标签
          </span>
          {includeTags.length > 0 && (
            <span
              className="rounded-full px-1.5 py-0.5 text-[9.5px] font-semibold leading-none"
              style={{ backgroundColor: "var(--mote-accent-soft)", color: "var(--mote-accent)" }}
            >
              含 {includeTags.length}
            </span>
          )}
          {excludeTags.length > 0 && (
            <span
              className="rounded-full px-1.5 py-0.5 text-[9.5px] font-semibold leading-none"
              style={{ backgroundColor: "var(--mote-danger-soft)", color: "var(--mote-danger)" }}
            >
              排 {excludeTags.length}
            </span>
          )}
        </div>

        <div className="flex items-center gap-2">
          {allTags.length > 0 && onToggleExcludeTag && (
            <div
              role="group"
              aria-label="标签筛选模式"
              data-testid="filter-tag-mode-switch"
              className="inline-flex h-6 items-center gap-0.5 rounded-[7px] p-0.5"
              style={{
                backgroundColor: "var(--mote-surface-subtle)",
                border: "1px solid var(--mote-border)",
              }}
            >
              <button
                type="button"
                data-testid="filter-tag-mode-include"
                aria-pressed={effectiveMode === "include"}
                onClick={() => setMode("include")}
                className="mote-focus-ring inline-flex h-[18px] items-center gap-0.5 rounded-[5px] px-1.5 text-[10px] font-semibold cursor-pointer transition-colors"
                style={
                  effectiveMode === "include"
                    ? {
                        backgroundColor: "var(--mote-accent-soft)",
                        color: "var(--mote-accent)",
                      }
                    : { color: "var(--mote-text-tertiary)" }
                }
              >
                <Plus size={10} />
                <span>包含</span>
              </button>
              <button
                type="button"
                data-testid="filter-tag-mode-exclude"
                aria-pressed={effectiveMode === "exclude"}
                onClick={() => setMode("exclude")}
                className="mote-focus-ring inline-flex h-[18px] items-center gap-0.5 rounded-[5px] px-1.5 text-[10px] font-semibold cursor-pointer transition-colors"
                style={
                  effectiveMode === "exclude"
                    ? {
                        backgroundColor: "var(--mote-danger-soft)",
                        color: "var(--mote-danger)",
                      }
                    : { color: "var(--mote-text-tertiary)" }
                }
              >
                <Ban size={10} />
                <span>排除</span>
              </button>
            </div>
          )}

          {onOpenTagManager && (
            <button
              type="button"
              data-testid="popover-open-tag-manager"
              onClick={() => {
                onClosePopover();
                onOpenTagManager();
              }}
              className="mote-focus-ring inline-flex items-center gap-1 text-[11px] font-medium cursor-pointer hover:underline"
              style={{ color: "var(--mote-accent)" }}
            >
              管理标签
            </button>
          )}
        </div>
      </div>

      {allTags.length > 0 ? (
        <>
          {onToggleExcludeTag && (
            <div className="text-[10.5px] leading-4" style={{ color: "var(--mote-text-tertiary)" }}>
              {effectiveMode === "exclude"
                ? "排除模式：点击标签隐藏带有该标签的账号（可与「包含」同时组合使用）"
                : "包含模式：点击标签筛选带有任意所选标签的账号；切至「排除」可隐藏指定标签"}
            </div>
          )}

          {allTags.length > 8 && (
            <div
              className="flex h-7 items-center gap-1.5 rounded-[8px] px-2"
              style={{
                backgroundColor: "var(--mote-surface-subtle)",
                border: "1px solid var(--mote-border)",
              }}
            >
              <Search size={11} style={{ color: "var(--mote-text-tertiary)" }} />
              <input
                type="text"
                value={tagSearch}
                onChange={(e) => setTagSearch(e.target.value)}
                placeholder="筛选标签名称..."
                className="h-full min-w-0 flex-1 bg-transparent text-[11px] outline-none placeholder:text-[var(--mote-text-tertiary)]"
                style={{ color: "var(--mote-text-primary)" }}
              />
              {tagSearch && (
                <button
                  type="button"
                  onClick={() => setTagSearch("")}
                  aria-label="清空标签搜索"
                  className="cursor-pointer opacity-70 hover:opacity-100"
                  style={{ color: "var(--mote-text-tertiary)" }}
                >
                  <X size={11} />
                </button>
              )}
            </div>
          )}

          <div className="flex flex-wrap gap-1.5">
            <button
              type="button"
              data-testid="filter-tag-all"
              aria-pressed={!hasAnyTagFilter}
              onClick={onClearAllTags}
              className="mote-focus-ring inline-flex h-7 items-center gap-1 rounded-[8px] px-2.5 text-[11px] font-medium cursor-pointer transition-colors"
              style={{
                backgroundColor: !hasAnyTagFilter ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                color: !hasAnyTagFilter ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                border: !hasAnyTagFilter ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
              }}
            >
              {!hasAnyTagFilter && <Check size={11} className="shrink-0" />}
              <span>全部</span>
            </button>

            {visibleTags.map((tag) => {
              const lower = tag.trim().toLowerCase();
              const isInclude = includeSet.has(lower);
              const isExclude = excludeSet.has(lower);
              const count = tagCounts ? (tagCounts[tag] ?? 0) : undefined;
              const chipState = isExclude ? "exclude" : isInclude ? "include" : "idle";
              const title = isExclude
                ? `已排除 #${tag}${effectiveMode === "exclude" ? "，点击取消排除" : "，点击改回包含"}`
                : isInclude
                  ? `已包含 #${tag}${effectiveMode === "include" ? "，点击取消" : "，点击改为排除"}`
                  : effectiveMode === "exclude"
                    ? `点击排除含 #${tag} 的账号`
                    : `点击筛选含 #${tag} 的账号`;

              return (
                <button
                  key={tag}
                  type="button"
                  data-testid={`filter-tag-${tag}`}
                  data-filter-state={chipState}
                  aria-pressed={isInclude || isExclude}
                  title={title}
                  onClick={() => {
                    if (effectiveMode === "exclude" && onToggleExcludeTag) {
                      onToggleExcludeTag(tag);
                    } else {
                      onToggleIncludeTag(tag);
                    }
                  }}
                  className={`mote-focus-ring inline-flex h-7 items-center gap-1 rounded-[8px] text-[11px] font-medium cursor-pointer transition-colors ${
                    count !== undefined ? "pl-2.5 pr-1.5" : "px-2.5"
                  }`}
                  style={
                    isExclude
                      ? {
                          backgroundColor: "var(--mote-danger-soft)",
                          color: "var(--mote-danger)",
                          border: "1px solid var(--mote-danger)",
                        }
                      : isInclude
                        ? {
                            backgroundColor: "var(--mote-accent-soft)",
                            color: "var(--mote-accent)",
                            border: "1px solid var(--mote-accent)",
                          }
                        : {
                            backgroundColor: "var(--mote-surface-subtle)",
                            color: "var(--mote-text-secondary)",
                            border: "1px solid var(--mote-border)",
                          }
                  }
                >
                  {isExclude && <Ban size={11} className="shrink-0" />}
                  {isInclude && <Check size={11} className="shrink-0" />}
                  <span>{isExclude ? `不含 #${tag}` : `#${tag}`}</span>
                  {count !== undefined && (
                    <span
                      data-testid={`filter-tag-${tag}-count`}
                      className="ml-0.5 inline-flex h-[16px] min-w-[16px] items-center justify-center rounded-full px-1 font-mono text-[10px] font-semibold leading-none tabular-nums"
                      style={{
                        backgroundColor: isExclude
                          ? "var(--mote-danger)"
                          : isInclude
                            ? "var(--mote-accent)"
                            : "var(--mote-surface)",
                        color:
                          isExclude || isInclude
                            ? "#fff"
                            : count > 0
                              ? "var(--mote-text-secondary)"
                              : "var(--mote-text-tertiary)",
                        border: isExclude || isInclude ? "1px solid transparent" : "1px solid var(--mote-border)",
                      }}
                    >
                      {count}
                    </span>
                  )}
                </button>
              );
            })}
          </div>
        </>
      ) : (
        <span className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
          暂无标签，点击右侧「管理标签」新建或直接通过降智检测打标
        </span>
      )}
    </div>
  );
};
