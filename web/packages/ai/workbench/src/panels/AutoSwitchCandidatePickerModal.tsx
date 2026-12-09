import React, { useEffect, useMemo, useState } from "react";
import { Check, RotateCcw, Search, UserCheck, Users } from "lucide-react";
import { MoteBadge, MoteButton, MoteDialogFrame, MoteInput } from "@mote/core-design-system";
import {
  maskIdentity,
  type AccountGroup,
  type AutoSwitchCandidateView,
  type AutoSwitchRuntimeView,
  type AutoSwitchSkippedAccount,
  type PublicAccountEnvelope,
  type QuotaChip,
} from "@mote/ai-sdk";

export interface AutoSwitchCandidatePickerModalProps {
  readonly open: boolean;
  readonly onClose: () => void;
  readonly displayName: string;
  readonly accounts: readonly PublicAccountEnvelope[];
  readonly groups: readonly AccountGroup[];
  readonly activeAccountId?: string;
  readonly runtimeView?: AutoSwitchRuntimeView;
  readonly scopeMode: "all" | "group" | "selected";
  readonly candidateGroupId: string;
  readonly selectedAccountIds: readonly string[];
  readonly privacyMode: boolean;
  readonly onApplySelected: (ids: readonly string[]) => void;
  readonly onResetAll: () => void;
}

type FilterTab = "all" | "healthy" | "selected" | "skipped";

function quotaChipToneColor(tone?: QuotaChip["tone"]): { bg: string; fg: string; border: string } {
  switch (tone) {
    case "danger":
      return {
        bg: "rgba(239, 68, 68, 0.10)",
        fg: "var(--mote-danger, #EF4444)",
        border: "rgba(239, 68, 68, 0.25)",
      };
    case "warning":
      return {
        bg: "rgba(245, 158, 11, 0.12)",
        fg: "var(--mote-warning, #D97706)",
        border: "rgba(245, 158, 11, 0.28)",
      };
    case "success":
      return {
        bg: "rgba(16, 185, 129, 0.10)",
        fg: "var(--mote-success, #10B981)",
        border: "rgba(16, 185, 129, 0.25)",
      };
    case "accent":
      return {
        bg: "var(--mote-accent-soft)",
        fg: "var(--mote-accent)",
        border: "var(--mote-accent)",
      };
    default:
      return {
        bg: "var(--mote-surface-subtle)",
        fg: "var(--mote-text-secondary)",
        border: "var(--mote-border)",
      };
  }
}

function buildInitialDraftSelection(
  accounts: readonly PublicAccountEnvelope[],
  scopeMode: "all" | "group" | "selected",
  candidateGroupId: string,
  selectedAccountIds: readonly string[],
): string[] {
  const switchableSet = new Set(accounts.filter((a) => a.projection.canSwitch).map((a) => a.id));
  if (scopeMode === "selected") {
    return selectedAccountIds.filter((id) => switchableSet.has(id));
  }
  if (scopeMode === "group" && candidateGroupId) {
    return accounts
      .filter((a) => a.projection.canSwitch && a.groupId === candidateGroupId)
      .map((a) => a.id);
  }
  // 默认从「全部可用健康账号」打开时，预勾选全部健康可切账号，方便用户直接取消勾选想排除的个别账号
  return accounts
    .filter(
      (a) =>
        a.projection.canSwitch &&
        a.projection.eligibleForAuto &&
        a.projection.health !== "abnormal",
    )
    .map((a) => a.id);
}

export const AutoSwitchCandidatePickerModal: React.FC<AutoSwitchCandidatePickerModalProps> = ({
  open,
  onClose,
  displayName,
  accounts,
  groups,
  activeAccountId,
  runtimeView,
  scopeMode,
  candidateGroupId,
  selectedAccountIds,
  privacyMode,
  onApplySelected,
  onResetAll,
}) => {
  // @ephemeral-state: 弹窗打开期间的候选账号勾选草稿，点击确认后写入平台设置
  const [draftIds, setDraftIds] = useState<string[]>([]);
  // @ephemeral-state: 弹窗内临时搜索词，关闭弹窗即释放
  const [searchText, setSearchText] = useState("");
  // @ephemeral-state: 弹窗内临时状态筛选标签，关闭弹窗即释放
  const [filterTab, setFilterTab] = useState<FilterTab>("all");
  // @ephemeral-state: 弹窗内临时分组筛选，关闭弹窗即释放
  const [groupFilter, setGroupFilter] = useState("");

  useEffect(() => {
    if (!open) return;
    setDraftIds(buildInitialDraftSelection(accounts, scopeMode, candidateGroupId, selectedAccountIds));
    setSearchText("");
    setFilterTab("all");
    setGroupFilter("");
  }, [open, accounts, scopeMode, candidateGroupId, selectedAccountIds]);

  const draftSet = useMemo(() => new Set(draftIds), [draftIds]);

  const groupNameById = useMemo(() => {
    const map = new Map<string, string>();
    for (const g of groups) {
      map.set(g.id, g.name);
    }
    return map;
  }, [groups]);

  const rankIndexById = useMemo(() => {
    const map = new Map<string, { idx: number; item: AutoSwitchCandidateView }>();
    const list = runtimeView?.candidates ?? [];
    list.forEach((item, idx) => {
      map.set(item.id, { idx, item });
    });
    return map;
  }, [runtimeView?.candidates]);

  const skippedById = useMemo(() => {
    const map = new Map<string, AutoSwitchSkippedAccount>();
    for (const sk of runtimeView?.skipped ?? []) {
      map.set(sk.id, sk);
    }
    return map;
  }, [runtimeView?.skipped]);

  const sortedAccounts = useMemo(() => {
    const list = [...accounts];
    list.sort((a, b) => {
      const aActive = a.id === activeAccountId ? 0 : 1;
      const bActive = b.id === activeAccountId ? 0 : 1;
      if (aActive !== bActive) return aActive - bActive;

      const aRank = rankIndexById.get(a.id)?.idx;
      const bRank = rankIndexById.get(b.id)?.idx;
      if (aRank !== undefined && bRank !== undefined) return aRank - bRank;
      if (aRank !== undefined) return -1;
      if (bRank !== undefined) return 1;

      const aHealthy = a.projection.canSwitch && a.projection.eligibleForAuto && a.projection.health !== "abnormal" ? 0 : 1;
      const bHealthy = b.projection.canSwitch && b.projection.eligibleForAuto && b.projection.health !== "abnormal" ? 0 : 1;
      if (aHealthy !== bHealthy) return aHealthy - bHealthy;

      if (a.projection.score !== b.projection.score) return b.projection.score - a.projection.score;
      return a.priority - b.priority;
    });
    return list;
  }, [accounts, activeAccountId, rankIndexById]);

  const counts = useMemo(() => {
    let healthy = 0;
    let switchable = 0;
    let skipped = 0;
    for (const a of accounts) {
      if (a.projection.canSwitch) switchable++;
      const isHealthy = a.projection.canSwitch && a.projection.eligibleForAuto && a.projection.health !== "abnormal";
      if (isHealthy) healthy++;
      if (!isHealthy || skippedById.has(a.id)) skipped++;
    }
    return { total: accounts.length, healthy, switchable, skipped };
  }, [accounts, skippedById]);

  const filteredAccounts = useMemo(() => {
    const q = searchText.trim().toLowerCase();
    return sortedAccounts.filter((acc) => {
      if (groupFilter && acc.groupId !== groupFilter) return false;
      const isHealthy =
        acc.projection.canSwitch &&
        acc.projection.eligibleForAuto &&
        acc.projection.health !== "abnormal";
      if (filterTab === "healthy" && !isHealthy) return false;
      if (filterTab === "selected" && !draftSet.has(acc.id)) return false;
      if (filterTab === "skipped" && isHealthy && !skippedById.has(acc.id)) return false;
      if (!q) return true;
      const gName = acc.groupId ? groupNameById.get(acc.groupId) ?? "" : "";
      const haystack = [
        acc.projection.title,
        acc.projection.subtitle,
        acc.identity,
        acc.displayName,
        acc.projection.planLabel,
        acc.projection.partitionLabel,
        acc.notes,
        gName,
        ...(acc.tags ?? []),
        skippedById.get(acc.id)?.detail,
      ]
        .filter(Boolean)
        .join(" ")
        .toLowerCase();
      return haystack.includes(q);
    });
  }, [sortedAccounts, searchText, groupFilter, filterTab, draftSet, skippedById, groupNameById]);

  const toggleAccount = (id: string) => {
    setDraftIds((prev) => (prev.includes(id) ? prev.filter((item) => item !== id) : [...prev, id]));
  };

  const selectAllFiltered = () => {
    const next = new Set(draftIds);
    for (const acc of filteredAccounts) {
      if (acc.projection.canSwitch) next.add(acc.id);
    }
    setDraftIds(Array.from(next));
  };

  const selectOnlyHealthy = () => {
    setDraftIds(
      accounts
        .filter(
          (a) =>
            a.projection.canSwitch &&
            a.projection.eligibleForAuto &&
            a.projection.health !== "abnormal",
        )
        .map((a) => a.id),
    );
  };

  const invertFiltered = () => {
    const next = new Set(draftIds);
    for (const acc of filteredAccounts) {
      if (!acc.projection.canSwitch) continue;
      if (next.has(acc.id)) next.delete(acc.id);
      else next.add(acc.id);
    }
    setDraftIds(Array.from(next));
  };

  const clearSelection = () => {
    setDraftIds([]);
  };

  const handleConfirm = () => {
    onApplySelected(draftIds);
    onClose();
  };

  const handleResetAll = () => {
    onResetAll();
    onClose();
  };

  const filterTabs: readonly { readonly id: FilterTab; readonly label: string }[] = [
    { id: "all", label: `全部 ${counts.total}` },
    { id: "healthy", label: `健康 ${counts.healthy}` },
    { id: "selected", label: `已选 ${draftIds.length}` },
    { id: "skipped", label: `受限/跳过 ${counts.skipped}` },
  ];

  return (
    <MoteDialogFrame
      open={open}
      onClose={onClose}
      title={`自定义 ${displayName} 候选账号池`}
      subtitle="查看每个账号的分桶配额、分组与健康状态，精细勾选允许自动切号接力的账号；保存后自动切换为「仅限指定账号池」"
      icon={<UserCheck size={16} />}
      size="lg"
      maxHeight="min(82vh, 720px)"
      testId="autoswitch-candidate-picker-modal"
      footer={
        <div className="flex w-full flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-2 text-xs">
            <span style={{ color: "var(--mote-text-secondary)" }}>
              已选{" "}
              <strong className="font-mono tabular-nums" style={{ color: "var(--mote-text-primary)" }}>
                {draftIds.length}
              </strong>{" "}
              / {counts.switchable} 个可切换账号
            </span>
            {scopeMode !== "all" && (
              <MoteButton
                size="sm"
                variant="ghost"
                data-testid="candidate-picker-reset-all"
                icon={<RotateCcw size={12} />}
                onClick={handleResetAll}
              >
                恢复全部健康账号
              </MoteButton>
            )}
          </div>
          <div className="flex items-center gap-2">
            <MoteButton size="sm" variant="secondary" onClick={onClose}>
              取消
            </MoteButton>
            <MoteButton
              size="sm"
              variant="primary"
              disabled={draftIds.length === 0}
              data-testid="candidate-picker-confirm"
              onClick={handleConfirm}
            >
              应用所选 ({draftIds.length})
            </MoteButton>
          </div>
        </div>
      }
    >
      <div className="flex flex-col gap-3">
        {/* 搜索 + 分组筛选 + 快捷操作栏 */}
        <div className="flex flex-col gap-2">
          <div className="flex flex-wrap items-center gap-2">
            <div className="relative min-w-[200px] flex-1">
              <Search
                size={13}
                className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2"
                style={{ color: "var(--mote-text-tertiary)" }}
              />
              <MoteInput
                data-testid="candidate-picker-search"
                value={searchText}
                placeholder="搜索邮箱、名称、套餐、分组、标签或备注..."
                onChange={(e) => setSearchText(e.target.value)}
                className="pl-8"
              />
            </div>

            {groups.length > 0 && (
              <select
                data-testid="candidate-picker-group-filter"
                aria-label="按分组筛选候选账号"
                value={groupFilter}
                onChange={(e) => setGroupFilter(e.target.value)}
                className="h-8 rounded-[8px] px-2.5 text-xs outline-none"
                style={{
                  backgroundColor: "var(--mote-surface)",
                  color: "var(--mote-text-primary)",
                  border: "1px solid var(--mote-border)",
                }}
              >
                <option value="">全部分组</option>
                {groups.map((g) => (
                  <option key={g.id} value={g.id}>
                    {g.name}
                  </option>
                ))}
              </select>
            )}
          </div>

          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex flex-wrap items-center gap-1">
              {filterTabs.map((tab) => {
                const active = filterTab === tab.id;
                return (
                  <button
                    key={tab.id}
                    type="button"
                    data-testid={`candidate-picker-tab-${tab.id}`}
                    aria-pressed={active}
                    onClick={() => setFilterTab(tab.id)}
                    className="mote-focus-ring inline-flex h-7 items-center rounded-[8px] px-2.5 text-[11px] font-medium cursor-pointer transition-colors"
                    style={{
                      backgroundColor: active ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                      color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                      border: active ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
                    }}
                  >
                    {tab.label}
                  </button>
                );
              })}
            </div>

            <div className="flex flex-wrap items-center gap-1.5 text-[11px]">
              <button
                type="button"
                data-testid="candidate-picker-select-filtered"
                onClick={selectAllFiltered}
                className="mote-focus-ring rounded-[6px] px-2 py-1 font-medium cursor-pointer transition-colors hover:underline"
                style={{ color: "var(--mote-accent)" }}
              >
                全选当前
              </button>
              <button
                type="button"
                data-testid="candidate-picker-select-healthy"
                onClick={selectOnlyHealthy}
                className="mote-focus-ring rounded-[6px] px-2 py-1 font-medium cursor-pointer transition-colors hover:underline"
                style={{ color: "var(--mote-text-secondary)" }}
              >
                仅选健康号
              </button>
              <button
                type="button"
                data-testid="candidate-picker-invert"
                onClick={invertFiltered}
                className="mote-focus-ring rounded-[6px] px-2 py-1 font-medium cursor-pointer transition-colors hover:underline"
                style={{ color: "var(--mote-text-secondary)" }}
              >
                反选
              </button>
              <button
                type="button"
                data-testid="candidate-picker-clear"
                onClick={clearSelection}
                className="mote-focus-ring rounded-[6px] px-2 py-1 font-medium cursor-pointer transition-colors hover:underline"
                style={{ color: "var(--mote-text-tertiary)" }}
              >
                清空
              </button>
            </div>
          </div>
        </div>

        {/* 详细账号列表 */}
        {filteredAccounts.length === 0 ? (
          <div
            className="flex flex-col items-center justify-center gap-1.5 rounded-[12px] px-4 py-10 text-center text-xs"
            style={{
              backgroundColor: "var(--mote-surface-subtle)",
              border: "1px dashed var(--mote-border)",
              color: "var(--mote-text-tertiary)",
            }}
          >
            <Users size={18} />
            <span>当前筛选条件下没有匹配的账号</span>
          </div>
        ) : (
          <div className="flex flex-col gap-1.5" data-testid="candidate-picker-list">
            {filteredAccounts.map((acc) => {
              const checked = draftSet.has(acc.id);
              const disabled = !acc.projection.canSwitch;
              const isActive = acc.id === activeAccountId;
              const rankMeta = rankIndexById.get(acc.id);
              const skippedMeta = skippedById.get(acc.id);
              const groupName = acc.groupId ? groupNameById.get(acc.groupId) : undefined;
              const displayTitle = maskIdentity(acc.projection.title || acc.identity, privacyMode);
              const showSubtitle =
                acc.projection.subtitle &&
                acc.projection.subtitle !== acc.projection.title &&
                acc.projection.subtitle !== acc.identity;
              const chips = acc.projection.quotaChips ?? [];

              return (
                <button
                  key={acc.id}
                  type="button"
                  role="checkbox"
                  aria-checked={checked}
                  disabled={disabled}
                  data-testid={`candidate-picker-item-${acc.id}`}
                  onClick={() => {
                    if (!disabled) toggleAccount(acc.id);
                  }}
                  className="mote-focus-ring flex w-full items-start gap-3 rounded-[10px] px-3 py-2.5 text-left transition-colors"
                  style={{
                    cursor: disabled ? "not-allowed" : "pointer",
                    opacity: disabled ? 0.55 : 1,
                    backgroundColor: checked ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                    border: checked ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
                  }}
                >
                  {/* 勾选框 */}
                  <span
                    className="mt-0.5 flex h-4 w-4 shrink-0 items-center justify-center rounded-[4px] transition-colors"
                    style={{
                      backgroundColor: checked ? "var(--mote-accent)" : "var(--mote-surface)",
                      border: checked ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border-strong, var(--mote-border))",
                      color: "#FFFFFF",
                    }}
                  >
                    {checked && <Check size={11} strokeWidth={3} />}
                  </span>

                  {/* 账号详细主信息 */}
                  <div className="flex min-w-0 flex-1 flex-col gap-1.5">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="flex min-w-0 flex-wrap items-center gap-1.5">
                        <span
                          className="max-w-[260px] truncate text-xs font-semibold"
                          style={{ color: "var(--mote-text-primary)" }}
                        >
                          {displayTitle}
                        </span>
                        {isActive && <MoteBadge tone="accent">当前值守</MoteBadge>}
                        {rankMeta && (
                          <MoteBadge tone="success">
                            {rankMeta.idx === 0 ? "下一棒 #1" : `顺位 #${rankMeta.idx + 1}`}
                          </MoteBadge>
                        )}
                        {acc.projection.planLabel && (
                          <MoteBadge tone="neutral">{acc.projection.planLabel}</MoteBadge>
                        )}
                        {acc.projection.partitionLabel && (
                          <MoteBadge tone="neutral">{acc.projection.partitionLabel}</MoteBadge>
                        )}
                        {groupName && <MoteBadge tone="neutral">{groupName}</MoteBadge>}
                        {(acc.tags ?? []).slice(0, 3).map((tag) => (
                          <span
                            key={tag}
                            className="rounded px-1.5 py-0.5 text-[10px]"
                            style={{
                              backgroundColor: "var(--mote-surface)",
                              color: "var(--mote-text-tertiary)",
                              border: "1px solid var(--mote-border)",
                            }}
                          >
                            #{tag}
                          </span>
                        ))}
                      </div>

                      <div className="flex shrink-0 items-center gap-1.5 text-[11px] font-mono tabular-nums">
                        <span
                          className="font-semibold"
                          style={{ color: "var(--mote-text-primary)" }}
                        >
                          {acc.projection.primaryMetric || "--"}
                        </span>
                        {acc.projection.resetHint && (
                          <span style={{ color: "var(--mote-text-tertiary)" }}>
                            {acc.projection.resetHint}
                          </span>
                        )}
                      </div>
                    </div>

                    {/* 分桶配额芯片明细（展示每个模型族/时间窗余量，便于精准剔除边缘残血号） */}
                    {chips.length > 0 && (
                      <div className="flex flex-wrap items-center gap-1.5">
                        {chips.map((chip, idx) => {
                          const colors = quotaChipToneColor(chip.tone);
                          const valText = chip.valueText || `${chip.percentage}%`;
                          return (
                            <span
                              key={chip.key || `${chip.label}-${idx}`}
                              title={chip.tooltip || chip.resetHint}
                              className="inline-flex items-center gap-1 rounded-[6px] px-1.5 py-0.5 font-mono text-[10px] tabular-nums"
                              style={{
                                backgroundColor: colors.bg,
                                color: colors.fg,
                                border: `1px solid ${colors.border}`,
                              }}
                            >
                              <span className="font-sans">{chip.label}</span>
                              <span className="font-semibold">{valText}</span>
                              {chip.resetHint && (
                                <span className="opacity-75">· {chip.resetHint}</span>
                              )}
                            </span>
                          );
                        })}
                      </div>
                    )}

                    {/* 状态说明 / 跳过原因 / 副标题 / 备注 */}
                    {(skippedMeta ||
                      acc.projection.statusWarning ||
                      rankMeta?.item.reasonTag ||
                      showSubtitle ||
                      acc.notes) && (
                      <div
                        className="flex flex-wrap items-center gap-x-2.5 gap-y-0.5 text-[11px]"
                        style={{ color: "var(--mote-text-tertiary)" }}
                      >
                        {skippedMeta && (
                          <span
                            style={{
                              color:
                                skippedMeta.reason === "abnormal"
                                  ? "var(--mote-danger, #EF4444)"
                                  : "var(--mote-warning, #D97706)",
                            }}
                          >
                            当前跳过：{skippedMeta.detail || skippedMeta.reason}
                          </span>
                        )}
                        {!skippedMeta && acc.projection.statusWarning && (
                          <span style={{ color: "var(--mote-danger, #EF4444)" }}>
                            {acc.projection.statusWarning}
                          </span>
                        )}
                        {rankMeta?.item.reasonTag && <span>策略理由：{rankMeta.item.reasonTag}</span>}
                        {showSubtitle && (
                          <span>{maskIdentity(acc.projection.subtitle || "", privacyMode)}</span>
                        )}
                        {acc.notes && <span className="truncate">备注：{acc.notes}</span>}
                      </div>
                    )}
                  </div>
                </button>
              );
            })}
          </div>
        )}
      </div>
    </MoteDialogFrame>
  );
};
