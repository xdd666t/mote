import React, { useMemo, useState } from "react";
import { AlertTriangle, ChevronDown, Search, Shield } from "lucide-react";
import { useTraceBool, useTraceString } from "@mote/app-desktop-ipc";
import { MoteBadge, MoteInput, MoteSwitch } from "@mote/core-design-system";
import {
  maskIdentity,
  planBadgeTone,
  quotaTone,
  type PublicAccountEnvelope,
} from "@mote/ai-sdk";
import { CODEX_WAKEUP_MODEL_PRESETS, isCodexWakeupEligible } from "../CodexWakeupDialog";
import { codexPlanLabel, getEffectiveCodexQuota } from "../codexHelpers";
import { CODEXTraceKeys } from "../generated/traceKeys";
import type { CodexCLIStatus, CodexPayload, CodexQuota } from "../types";
import {
  CODEX_DEGRADE_BENCHMARKS,
  findDegradeBenchmark,
  type DegradeBenchmarkCategory,
} from "./benchmarks";
import { CodexDegradeCliBanner } from "./CodexDegradeCliBanner";
import { CODEX_DEGRADE_TAG, hasCodexDegradeTag } from "./degradeTagHelper";

type CodexAccount = PublicAccountEnvelope<CodexPayload, CodexQuota>;

const EFFORT_LABELS: Record<string, string> = {
  low: "低 (low)",
  medium: "中 (medium)",
  high: "高 (high)",
  xhigh: "超高 (xhigh)",
  max: "最大 (max)",
  ultra: "极致 (ultra)",
};

const CATEGORY_TABS: readonly { id: "all" | DegradeBenchmarkCategory; label: string }[] = [
  { id: "all", label: "全部题库" },
  { id: "visual", label: "视觉动画" },
  { id: "fingerprint", label: "数字指纹" },
  { id: "reasoning", label: "逻辑与代码" },
  { id: "custom", label: "自定义" },
];

export interface CodexDegradeSetupTabProps {
  readonly accounts: readonly CodexAccount[];
  readonly visibleAccounts: readonly CodexAccount[];
  readonly privacyMode: boolean;
  readonly selectedIds: readonly string[];
  readonly customPrompt: string;
  readonly starting: boolean;
  readonly checkingCli: boolean;
  readonly cliStatus: CodexCLIStatus | null;
  readonly onChangeSelectedIds: (next: readonly string[]) => void;
  readonly onChangeCustomPrompt: (next: string) => void;
  readonly onProbeCli: () => void;
  readonly onInstallCli: () => void;
  readonly onCancelInstallCli: () => void;
}

function resolveHourlyPct(acc: CodexAccount, nowMs: number): number {
  const eff = getEffectiveCodexQuota(acc.quota, nowMs);
  if (eff?.hourly) return eff.hourly.percentage;
  if (acc.quota?.hourlyPresent) return acc.quota.hourlyPercentage;
  return -1;
}

function resolveWeeklyPct(acc: CodexAccount, nowMs: number): number {
  const eff = getEffectiveCodexQuota(acc.quota, nowMs);
  if (eff?.weekly) return eff.weekly.percentage;
  if (acc.quota?.weeklyPresent) return acc.quota.weeklyPercentage;
  return -1;
}

export const CodexDegradeSetupTab: React.FC<CodexDegradeSetupTabProps> = ({
  accounts,
  visibleAccounts,
  privacyMode,
  selectedIds,
  customPrompt,
  starting,
  checkingCli,
  cliStatus,
  onChangeSelectedIds,
  onChangeCustomPrompt,
  onProbeCli,
  onInstallCli,
  onCancelInstallCli,
}) => {
  const [benchmarkIdRaw, setBenchmarkIdRaw] = useTraceString(CODEXTraceKeys.codexDegradeBenchmarkId);
  const [modelRaw, setModelRaw] = useTraceString(CODEXTraceKeys.codexDegradeModel);
  const [effortRaw, setEffortRaw] = useTraceString(CODEXTraceKeys.codexDegradeReasoningEffort);
  const [concurrencyRaw, setConcurrencyRaw] = useTraceString(CODEXTraceKeys.codexDegradeConcurrency);
  const [refreshAfter, setRefreshAfter] = useTraceBool(CODEXTraceKeys.codexDegradeRefreshAfter);

  // @ephemeral-state: 弹窗新建检测区临时题库分类筛选与账号搜索词
  const [categoryFilter, setCategoryFilter] = useState<"all" | DegradeBenchmarkCategory>("all");
  // @ephemeral-state: 弹窗新建检测账号过滤词
  const [accountSearch, setAccountSearch] = useState("");
  const [customModelMode, setCustomModelMode] = useState(false);
  // @ephemeral-state: 可编辑题型（非 custom）的本地编辑标记
  const [animationEdited, setAnimationEdited] = useState(false);

  const activeBenchmark =
    findDegradeBenchmark(benchmarkIdRaw) ?? CODEX_DEGRADE_BENCHMARKS[0]!;
  const model = modelRaw.trim() || "gpt-5.6-luna";
  const activePreset = useMemo(
    () => CODEX_WAKEUP_MODEL_PRESETS.find((p) => p.id === model) ?? CODEX_WAKEUP_MODEL_PRESETS[0]!,
    [model],
  );
  const availableEfforts = CODEX_WAKEUP_MODEL_PRESETS.some((p) => p.id === model)
    ? activePreset.efforts
    : (["low", "medium", "high", "xhigh", "max", "ultra"] as const);
  const effort = availableEfforts.includes(effortRaw) ? effortRaw : activePreset.defaultEffort;
  const concurrency = (() => {
    const n = Number(concurrencyRaw);
    return Number.isInteger(n) && n >= 1 && n <= 3 ? n : 1;
  })();

  const nowMs = Date.now();

  const eligibleAccounts = useMemo(() => {
    const base = visibleAccounts.length > 0 ? visibleAccounts : accounts;
    const list = base.filter(isCodexWakeupEligible);
    const finalList = list.length > 0 ? list.slice() : accounts.filter(isCodexWakeupEligible);
    finalList.sort((a, b) => {
      const diff = resolveHourlyPct(b, nowMs) - resolveHourlyPct(a, nowMs);
      if (diff !== 0) return diff;
      return (a.identity || a.displayName || a.id).localeCompare(
        b.identity || b.displayName || b.id,
      );
    });
    return finalList;
  }, [accounts, visibleAccounts, nowMs]);

  const filteredAccounts = useMemo(() => {
    const q = accountSearch.trim().toLowerCase();
    if (!q) return eligibleAccounts;
    return eligibleAccounts.filter((acc) =>
      [acc.identity, acc.displayName, acc.payload?.accountName, acc.payload?.planType, acc.notes]
        .filter(Boolean)
        .join(" ")
        .toLowerCase()
        .includes(q),
    );
  }, [eligibleAccounts, accountSearch]);

  const visibleBenchmarks = useMemo(() => {
    if (categoryFilter === "all") return CODEX_DEGRADE_BENCHMARKS;
    return CODEX_DEGRADE_BENCHMARKS.filter((b) => b.category === categoryFilter);
  }, [categoryFilter]);

  const selectedSet = useMemo(() => new Set(selectedIds), [selectedIds]);
  const fullQuotaIds = useMemo(
    () => eligibleAccounts.filter((a) => resolveHourlyPct(a, nowMs) >= 100).map((a) => a.id),
    [eligibleAccounts, nowMs],
  );
  const nonDegradedIds = useMemo(
    () => eligibleAccounts.filter((a) => !hasCodexDegradeTag(a.tags)).map((a) => a.id),
    [eligibleAccounts],
  );
  const hasAnyTaggedDegraded = nonDegradedIds.length < eligibleAccounts.length;
  const allFilteredSelected =
    filteredAccounts.length > 0 && filteredAccounts.every((a) => selectedSet.has(a.id));

  const displayedPrompt =
    activeBenchmark.id === "custom"
      ? customPrompt
      : activeBenchmark.id === "animation" && (animationEdited || customPrompt.trim().length > 0)
        ? customPrompt
        : activeBenchmark.prompt;

  const handleSelectBenchmark = (id: string) => {
    setBenchmarkIdRaw(id);
    setAnimationEdited(false);
    if (id === "animation") {
      onChangeCustomPrompt("");
    }
  };

  return (
    <div className="flex h-full min-h-0 flex-col gap-2.5 text-xs">
      <CodexDegradeCliBanner
        checkingCli={checkingCli}
        cliStatus={cliStatus}
        onProbeCli={onProbeCli}
        onInstallCli={onInstallCli}
        onCancelInstallCli={onCancelInstallCli}
      />

      <div className="grid min-h-0 flex-1 grid-cols-1 gap-3 lg:grid-cols-[minmax(0,1.18fr)_minmax(0,0.82fr)]">
        {/* 左侧：题库选择、提示词预览、模型与安全策略 */}
        <div className="flex min-h-0 flex-col gap-2.5 overflow-y-auto pr-0.5">
          <div className="flex flex-wrap items-center justify-between gap-1.5">
            <span className="text-[11px] font-semibold" style={{ color: "var(--mote-text-secondary)" }}>
              检测题库（融合 Magpie 指纹与 Cockpit 基准）
            </span>
            <div className="flex flex-wrap items-center gap-1">
              {CATEGORY_TABS.map((cat) => {
                const active = categoryFilter === cat.id;
                return (
                  <button
                    key={cat.id}
                    type="button"
                    onClick={() => setCategoryFilter(cat.id)}
                    className="h-6 cursor-pointer rounded-[6px] px-2 text-[10.5px] font-medium transition-colors"
                    style={{
                      backgroundColor: active ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                      color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                      border: active ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
                    }}
                  >
                    {cat.label}
                  </button>
                );
              })}
            </div>
          </div>

          <div
            className="grid max-h-[168px] grid-cols-1 gap-1.5 overflow-y-auto rounded-[11px] p-1.5 sm:grid-cols-2"
            style={{
              backgroundColor: "var(--mote-surface-subtle)",
              border: "1px solid var(--mote-border)",
            }}
          >
            {visibleBenchmarks.map((b) => {
              const selected = b.id === activeBenchmark.id;
              return (
                <button
                  key={b.id}
                  type="button"
                  disabled={starting}
                  data-testid={`codex-degrade-bench-${b.id}`}
                  onClick={() => handleSelectBenchmark(b.id)}
                  className="flex cursor-pointer flex-col gap-1 rounded-[8px] px-2.5 py-2 text-left transition-colors disabled:opacity-60"
                  style={{
                    backgroundColor: selected ? "var(--mote-surface)" : "transparent",
                    border: selected ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
                    boxShadow: selected ? "var(--mote-shadow-pill)" : undefined,
                  }}
                >
                  <div className="flex items-center justify-between gap-1.5">
                    <span
                      className="truncate text-[11.5px] font-semibold"
                      style={{ color: selected ? "var(--mote-accent)" : "var(--mote-text-primary)" }}
                    >
                      {b.title}
                    </span>
                    <MoteBadge tone={b.source === "Magpie" ? "purple" : b.source === "Cockpit" ? "accent" : "neutral"}>
                      {b.source}
                    </MoteBadge>
                  </div>
                  <div className="line-clamp-2 text-[10px] leading-4" style={{ color: "var(--mote-text-tertiary)" }}>
                    {b.summary}
                  </div>
                </button>
              );
            })}
          </div>

          <div className="flex flex-col gap-1">
            <div className="flex items-center justify-between gap-2">
              <span className="text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                发送提示词{activeBenchmark.editablePrompt ? "（可编辑）" : "（基准题锁定原文，保障判题一致）"}
              </span>
              <span className="text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                {activeBenchmark.shortBadge}
              </span>
            </div>
            <textarea
              data-testid="codex-degrade-prompt-input"
              rows={3}
              readOnly={!activeBenchmark.editablePrompt}
              disabled={starting}
              value={displayedPrompt}
              onChange={(e) => {
                if (activeBenchmark.id === "animation") setAnimationEdited(true);
                onChangeCustomPrompt(e.target.value);
              }}
              placeholder="输入需要对比多个 Codex 账号表现的提示词..."
              className="w-full resize-y rounded-[9px] px-2.5 py-2 font-mono text-[11px] leading-relaxed outline-none"
              style={{
                backgroundColor: activeBenchmark.editablePrompt
                  ? "var(--mote-surface)"
                  : "var(--mote-surface-subtle)",
                color: "var(--mote-text-primary)",
                border: "1px solid var(--mote-border)",
                minHeight: "74px",
                maxHeight: "150px",
              }}
            />
          </div>

          {(activeBenchmark.reference || activeBenchmark.guidance || activeBenchmark.licenseNote) && (
            <details
              className="rounded-[9px] px-2.5 py-1.5 text-[11px]"
              style={{
                backgroundColor: "var(--mote-surface-subtle)",
                border: "1px solid var(--mote-border)",
              }}
            >
              <summary
                className="flex cursor-pointer list-none items-center justify-between font-medium"
                style={{ color: "var(--mote-text-secondary)" }}
              >
                <span>参考解法与评估边界（绝不发送给模型）</span>
                <ChevronDown size={13} />
              </summary>
              <div className="mt-1.5 flex flex-col gap-1 text-[10.5px] leading-4" style={{ color: "var(--mote-text-tertiary)" }}>
                {activeBenchmark.reference && <div>参考答案：{activeBenchmark.reference}</div>}
                {activeBenchmark.guidance && <div>评估说明：{activeBenchmark.guidance}</div>}
                {activeBenchmark.licenseNote && <div>来源许可：{activeBenchmark.licenseNote}</div>}
              </div>
            </details>
          )}

          <div
            className="grid grid-cols-1 gap-2 rounded-[10px] p-2.5 sm:grid-cols-3"
            style={{
              backgroundColor: "var(--mote-surface-subtle)",
              border: "1px solid var(--mote-border)",
            }}
          >
            <label className="flex flex-col gap-1">
              <div className="flex items-center justify-between">
                <span className="text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                  测试模型
                </span>
                <button
                  type="button"
                  onClick={() => setCustomModelMode((v) => !v)}
                  className="cursor-pointer text-[10px] underline"
                  style={{ color: "var(--mote-accent)" }}
                >
                  {customModelMode ? "用预设" : "手填"}
                </button>
              </div>
              {customModelMode ? (
                <MoteInput
                  data-testid="codex-degrade-model-input"
                  value={model}
                  disabled={starting}
                  onChange={(e) => setModelRaw(e.target.value)}
                  placeholder="例如 gpt-5.6-luna"
                />
              ) : (
                <select
                  data-testid="codex-degrade-model-select"
                  value={model}
                  disabled={starting}
                  onChange={(e) => {
                    const next = e.target.value;
                    setModelRaw(next);
                    const preset = CODEX_WAKEUP_MODEL_PRESETS.find((p) => p.id === next);
                    if (preset && !preset.efforts.includes(effortRaw)) {
                      setEffortRaw(preset.defaultEffort);
                    }
                  }}
                  className="h-8 rounded-[8px] px-2 text-xs outline-none"
                  style={{
                    backgroundColor: "var(--mote-surface)",
                    color: "var(--mote-text-primary)",
                    border: "1px solid var(--mote-border)",
                  }}
                >
                  {CODEX_WAKEUP_MODEL_PRESETS.map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.label}
                    </option>
                  ))}
                  {!CODEX_WAKEUP_MODEL_PRESETS.some((p) => p.id === model) && (
                    <option value={model}>{model}</option>
                  )}
                </select>
              )}
            </label>

            <label className="flex flex-col gap-1">
              <span className="text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                思考强度
              </span>
              <select
                data-testid="codex-degrade-effort-select"
                value={effort}
                disabled={starting}
                onChange={(e) => setEffortRaw(e.target.value)}
                className="h-8 rounded-[8px] px-2 text-xs outline-none"
                style={{
                  backgroundColor: "var(--mote-surface)",
                  color: "var(--mote-text-primary)",
                  border: "1px solid var(--mote-border)",
                }}
              >
                {availableEfforts.map((item) => (
                  <option key={item} value={item}>
                    {EFFORT_LABELS[item] ?? item}
                  </option>
                ))}
              </select>
            </label>

            <label className="flex flex-col gap-1">
              <span className="text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                并发安全档位
              </span>
              <select
                data-testid="codex-degrade-concurrency-select"
                value={String(concurrency)}
                disabled={starting}
                onChange={(e) => setConcurrencyRaw(e.target.value)}
                className="h-8 rounded-[8px] px-2 text-xs outline-none"
                style={{
                  backgroundColor: "var(--mote-surface)",
                  color: "var(--mote-text-primary)",
                  border: "1px solid var(--mote-border)",
                }}
              >
                <option value="1">1 · 串行抖动（推荐最稳）</option>
                <option value="2">2 · 低并发</option>
                <option value="3">3 · 较高并发</option>
              </select>
            </label>
          </div>

          <div className="flex flex-wrap items-center justify-between gap-2 px-0.5">
            <div className="flex items-center gap-2">
              <MoteSwitch
                checked={refreshAfter}
                onChange={setRefreshAfter}
                ariaLabel="检测完成后自动刷新选中账号 5h/7d 配额"
              />
              <span className="text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
                完成后自动刷新账号配额（统计消耗 %）
              </span>
            </div>
            {concurrency > 1 && (
              <span className="inline-flex items-center gap-1 text-[10.5px]" style={{ color: "var(--mote-warning)" }}>
                <AlertTriangle size={11} />
                多账号并发若共用同一出口 IP，建议改回 1 或绑定独立代理
              </span>
            )}
          </div>
        </div>

        {/* 右侧：可检测 OAuth 账号选择器 */}
        <div
          className="flex min-h-0 flex-col gap-2 rounded-[11px] p-2.5"
          style={{
            backgroundColor: "var(--mote-surface-subtle)",
            border: "1px solid var(--mote-border)",
          }}
        >
          <div className="flex items-center justify-between gap-2">
            <span className="inline-flex items-center gap-1.5 text-[11.5px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
              <Shield size={12} style={{ color: "var(--mote-accent)" }} />
              待测 OAuth 账号 ({selectedIds.length}/{eligibleAccounts.length})
            </span>
            <div className="flex items-center gap-1">
              {hasAnyTaggedDegraded && nonDegradedIds.length > 0 && (
                <button
                  type="button"
                  disabled={starting}
                  data-testid="codex-degrade-select-non-degraded"
                  onClick={() => onChangeSelectedIds(nonDegradedIds)}
                  className="h-6 cursor-pointer rounded-[6px] px-2 text-[10.5px] font-medium transition-colors hover:bg-[var(--mote-surface)]"
                  style={{ color: "var(--mote-accent)", border: "1px solid var(--mote-border)" }}
                >
                  排除#{CODEX_DEGRADE_TAG} ({nonDegradedIds.length})
                </button>
              )}
              {fullQuotaIds.length > 0 && (
                <button
                  type="button"
                  disabled={starting}
                  onClick={() => onChangeSelectedIds(fullQuotaIds)}
                  className="h-6 cursor-pointer rounded-[6px] px-2 text-[10.5px] font-medium transition-colors hover:bg-[var(--mote-surface)]"
                  style={{ color: "var(--mote-success)", border: "1px solid var(--mote-border)" }}
                >
                  仅满额 ({fullQuotaIds.length})
                </button>
              )}
              <button
                type="button"
                disabled={starting || filteredAccounts.length === 0}
                data-testid="codex-degrade-toggle-all"
                onClick={() => {
                  const vis = new Set(filteredAccounts.map((a) => a.id));
                  if (allFilteredSelected) {
                    onChangeSelectedIds(selectedIds.filter((id) => !vis.has(id)));
                  } else {
                    onChangeSelectedIds(Array.from(new Set([...selectedIds, ...vis])));
                  }
                }}
                className="h-6 cursor-pointer rounded-[6px] px-2 text-[10.5px] font-medium transition-colors hover:bg-[var(--mote-surface)]"
                style={{ color: "var(--mote-text-secondary)", border: "1px solid var(--mote-border)" }}
              >
                {allFilteredSelected ? "取消全选" : "全选"}
              </button>
            </div>
          </div>

          <div
            className="flex h-8 shrink-0 items-center rounded-[8px] px-2.5"
            style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
          >
            <Search size={12} className="mr-1.5 shrink-0" style={{ color: "var(--mote-text-tertiary)" }} />
            <input
              type="text"
              data-testid="codex-degrade-account-search"
              value={accountSearch}
              onChange={(e) => setAccountSearch(e.target.value)}
              placeholder="筛选邮箱、工作区或套餐..."
              className="h-full min-w-0 flex-1 bg-transparent text-xs outline-none placeholder:text-[var(--mote-text-tertiary)]"
              style={{ color: "var(--mote-text-primary)" }}
            />
          </div>

          <div className="flex min-h-0 flex-1 flex-col gap-1.5 overflow-y-auto pr-0.5">
            {filteredAccounts.length === 0 ? (
              <div className="py-10 text-center text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                暂无可用的 Codex OAuth 账号（已自动过滤 API Key 与受限账号）
              </div>
            ) : (
              filteredAccounts.map((acc) => {
                const checked = selectedSet.has(acc.id);
                const email = maskIdentity(acc.identity || acc.displayName || acc.id, privacyMode);
                const plan = codexPlanLabel(acc);
                const hPct = resolveHourlyPct(acc, nowMs);
                const wPct = resolveWeeklyPct(acc, nowMs);
                return (
                  <label
                    key={acc.id}
                    data-testid={`codex-degrade-acc-${acc.id}`}
                    className="flex cursor-pointer items-center justify-between gap-2 rounded-[8px] px-2.5 py-2 transition-colors"
                    style={{
                      backgroundColor: checked ? "var(--mote-surface)" : "transparent",
                      border: checked ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
                    }}
                  >
                    <div className="flex min-w-0 items-center gap-2">
                      <input
                        type="checkbox"
                        checked={checked}
                        disabled={starting}
                        onChange={() =>
                          onChangeSelectedIds(
                            checked
                              ? selectedIds.filter((id) => id !== acc.id)
                              : [...selectedIds, acc.id],
                          )
                        }
                        className="h-3.5 w-3.5 shrink-0 accent-[var(--mote-accent)]"
                      />
                      <div className="min-w-0">
                        <div className="truncate text-[11.5px] font-medium" style={{ color: "var(--mote-text-primary)" }}>
                          {email}
                        </div>
                        {acc.payload?.accountName && (
                          <div className="truncate text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                            {acc.payload.accountName}
                          </div>
                        )}
                      </div>
                    </div>
                    <div className="flex shrink-0 items-center gap-1 font-mono text-[10px] tabular-nums">
                      {hasCodexDegradeTag(acc.tags) && (
                        <MoteBadge tone="danger">#{CODEX_DEGRADE_TAG}</MoteBadge>
                      )}
                      <MoteBadge tone={planBadgeTone(plan)}>{plan}</MoteBadge>
                      <MoteBadge tone={hPct >= 0 ? quotaTone(hPct) : "neutral"}>
                        5h {hPct >= 0 ? `${hPct}%` : "--"}
                      </MoteBadge>
                      <MoteBadge tone={wPct >= 0 ? quotaTone(wPct) : "neutral"}>
                        7d {wPct >= 0 ? `${wPct}%` : "--"}
                      </MoteBadge>
                    </div>
                  </label>
                );
              })
            )}
          </div>
          <div className="text-[10px] leading-4" style={{ color: "var(--mote-text-tertiary)" }}>
            说明：每次检测会通过隔离沙盒向账号发送 1 次提示词（ModelTrace 为 3 轮）并按正常对话消耗少许额度。
          </div>
        </div>
      </div>
    </div>
  );
};
