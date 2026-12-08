import React, { useEffect, useMemo, useState } from "react";
import {
  ArrowRight,
  CheckCircle2,
  PlayCircle,
  ShieldAlert,
  UserCheck,
} from "lucide-react";
import { MoteBadge, MoteInput, MoteSwitch } from "@mote/core-design-system";
import {
  formatShortDateTime,
  maskIdentity,
  type AutoSwitchGuardTunables,
  type AutoSwitchSelectionStrategy,
  type PlatformSnapshot,
  type PublicAccountEnvelope,
  type TaskResumeMode,
  type TaskResumeResult,
} from "@mote/ai-sdk";

const IMMINENT_EXPIRY_MS = 72 * 3600 * 1000;
const ACTIVE_SHORT_WINDOW_MS = 6 * 3600 * 1000;
const FEFO_COMFORT_FLOOR = 30;

export interface AutoSwitchPreviewFilter {
  readonly enabled: boolean;
  readonly threshold: number;
  readonly scopeMode: "all" | "group" | "selected";
  readonly candidateGroupId?: string;
  readonly candidateAccountIds?: readonly string[];
  readonly selectionStrategy: AutoSwitchSelectionStrategy;
  readonly minCandidateRemaining: number;
}

export interface RankedRelayCandidate {
  readonly account: PublicAccountEnvelope;
  readonly effectivePct?: number;
  readonly reasonTag: string;
}

export interface RelaySimulationResult {
  readonly activeAccount?: PublicAccountEnvelope;
  readonly ranked: readonly RankedRelayCandidate[];
  readonly abnormalSkipped: number;
  readonly lowQuotaSkipped: number;
  readonly outOfScopeSkipped: number;
}

function validFuture(ts: number | undefined, nowMs: number): number {
  return typeof ts === "number" && ts > nowMs ? ts : 0;
}

function formatShortUntil(diffMs: number): string {
  const mins = Math.max(1, Math.round(diffMs / 60_000));
  if (mins < 60) return `${mins}m`;
  const hours = Math.floor(mins / 60);
  if (hours < 24) {
    const remM = mins % 60;
    return remM > 0 ? `${hours}h${remM}m` : `${hours}h`;
  }
  return `${Math.ceil(hours / 24)}天`;
}

function fefoTier(
  score: number,
  unlimited: boolean,
  expiring: boolean,
  resetAtMs: number,
  expiresAtMs: number,
  nowMs: number,
): readonly [number, number] {
  const comfortable = unlimited || score >= FEFO_COMFORT_FLOOR;
  const exp = validFuture(expiresAtMs, nowMs);
  if (expiring || (exp > 0 && exp - nowMs <= IMMINENT_EXPIRY_MS)) {
    return [0, exp > 0 ? exp : nowMs];
  }
  if (comfortable) {
    const rst = validFuture(resetAtMs, nowMs);
    if (rst > 0 && rst - nowMs <= ACTIVE_SHORT_WINDOW_MS) {
      return [1, rst];
    }
    if (exp > 0) {
      return [2, exp];
    }
  }
  return [3, 0];
}

export function simulateAutoSwitchRelay(
  snapshot: PlatformSnapshot,
  cfg: AutoSwitchPreviewFilter,
  nowMs: number,
): RelaySimulationResult {
  const activeAccount = snapshot.accounts.find((a) => a.id === snapshot.activeAccountId);
  const activePart = (
    activeAccount?.projection.partitionKey ||
    activeAccount?.partitionKey ||
    ""
  )
    .trim()
    .toLowerCase();

  let abnormalSkipped = 0;
  let lowQuotaSkipped = 0;
  let outOfScopeSkipped = 0;

  interface CandidateItem {
    readonly account: PublicAccountEnvelope;
    readonly score: number;
    readonly effectivePct?: number;
    readonly resetAtMs: number;
    readonly expiresAtMs: number;
    readonly unlimited: boolean;
    readonly expiring: boolean;
  }

  const eligible: CandidateItem[] = [];
  for (const acc of snapshot.accounts) {
    if (acc.id === snapshot.activeAccountId) continue;
    const p = acc.projection;
    if (!p.canSwitch || !p.eligibleForAuto || p.health === "abnormal") {
      abnormalSkipped++;
      continue;
    }
    const candPart = (p.partitionKey || acc.partitionKey || "").trim().toLowerCase();
    if (activePart && candPart !== activePart) {
      outOfScopeSkipped++;
      continue;
    }
    if (cfg.scopeMode === "group") {
      if (!cfg.candidateGroupId || acc.groupId !== cfg.candidateGroupId) {
        outOfScopeSkipped++;
        continue;
      }
    } else if (cfg.scopeMode === "selected") {
      const selected = cfg.candidateAccountIds ?? [];
      if (!selected.includes(acc.id)) {
        outOfScopeSkipped++;
        continue;
      }
    }

    let effPct = p.remainingPct;
    let effScore = p.score;
    let candReset = p.resetAtMs ?? 0;
    if (!p.unlimited) {
      if (candReset > 0 && nowMs >= candReset) {
        effPct = 100;
        effScore = Math.max(effScore, 100);
        candReset = 0;
      }
      if (effPct !== undefined) {
        if (effPct <= cfg.threshold || (cfg.minCandidateRemaining > 0 && effPct < cfg.minCandidateRemaining)) {
          lowQuotaSkipped++;
          continue;
        }
      }
    }
    eligible.push({
      account: acc,
      score: effScore,
      effectivePct: effPct,
      resetAtMs: candReset,
      expiresAtMs: p.expiresAtMs ?? 0,
      unlimited: Boolean(p.unlimited),
      expiring: Boolean(p.expiringSoon),
    });
  }

  const mode = cfg.selectionStrategy;
  eligible.sort((a, b) => {
    if (mode === "priority") {
      if (a.account.priority !== b.account.priority) return a.account.priority - b.account.priority;
      if (a.unlimited !== b.unlimited) return a.unlimited ? -1 : 1;
      if (a.score !== b.score) return b.score - a.score;
      return a.account.id.localeCompare(b.account.id);
    }
    if (mode === "max_quota") {
      if (a.unlimited !== b.unlimited) return a.unlimited ? -1 : 1;
      if (a.score !== b.score) return b.score - a.score;
      if (a.account.priority !== b.account.priority) return a.account.priority - b.account.priority;
      return a.account.id.localeCompare(b.account.id);
    }
    const [ta, ka] = fefoTier(a.score, a.unlimited, a.expiring, a.resetAtMs, a.expiresAtMs, nowMs);
    const [tb, kb] = fefoTier(b.score, b.unlimited, b.expiring, b.resetAtMs, b.expiresAtMs, nowMs);
    if (ta !== tb) return ta - tb;
    if (ka !== kb) return ka - kb;
    const aExp = validFuture(a.expiresAtMs, nowMs);
    const bExp = validFuture(b.expiresAtMs, nowMs);
    if (aExp !== bExp) {
      if (aExp > 0 && bExp > 0) return aExp - bExp;
      return aExp > 0 ? -1 : 1;
    }
    if (a.unlimited !== b.unlimited) return a.unlimited ? -1 : 1;
    if (a.score !== b.score) return b.score - a.score;
    if (a.account.priority !== b.account.priority) return a.account.priority - b.account.priority;
    return a.account.id.localeCompare(b.account.id);
  });

  const ranked: RankedRelayCandidate[] = eligible.map((item, idx) => {
    let reasonTag = item.unlimited ? "无限额度" : `余量 ${item.account.projection.primaryMetric}`;
    if (mode === "priority") {
      reasonTag = `列表顺位 #${idx + 1}`;
    } else if (mode === "max_quota") {
      reasonTag = item.unlimited ? "无限续航" : `满血 ${item.account.projection.primaryMetric}`;
    } else {
      const exp = validFuture(item.expiresAtMs, nowMs);
      const rst = validFuture(item.resetAtMs, nowMs);
      if (item.expiring || (exp > 0 && exp - nowMs <= IMMINENT_EXPIRY_MS)) {
        reasonTag = exp > 0 ? `${formatShortUntil(exp - nowMs)}后到期 · 优先消纳` : "临期优先";
      } else if (rst > 0 && rst - nowMs <= ACTIVE_SHORT_WINDOW_MS && (item.unlimited || item.score >= FEFO_COMFORT_FLOOR)) {
        reasonTag = `${formatShortUntil(rst - nowMs)}后重置 · 优先烧完`;
      } else if (exp > 0 && (item.unlimited || item.score >= FEFO_COMFORT_FLOOR)) {
        reasonTag = `订阅剩 ${formatShortUntil(exp - nowMs)} · 先用`;
      } else if (item.account.projection.resetAtMs && nowMs >= item.account.projection.resetAtMs) {
        reasonTag = "已过重置点 · 满血就绪";
      }
    }
    return {
      account: item.account,
      effectivePct: item.effectivePct,
      reasonTag,
    };
  });

  return {
    activeAccount,
    ranked,
    abnormalSkipped,
    lowQuotaSkipped,
    outOfScopeSkipped,
  };
}

const RESUME_MODE_OPTIONS: readonly {
  readonly id: TaskResumeMode;
  readonly label: string;
  readonly badge?: string;
  readonly desc: string;
}[] = [
  {
    id: "auto",
    label: "智能双模接力",
    badge: "推荐",
    desc: "优先原会话续跑，跨号隔离自动无损交接",
  },
  {
    id: "direct_only",
    label: "仅原会话续跑",
    desc: "仅调用官方 resume，不新建交接会话",
  },
  {
    id: "handoff_only",
    label: "无损交接新会话",
    desc: "始终合成目标、进展与 Git 现场开新会话",
  },
];

const MIN_CUSTOM_RELAYS = 1;
const MAX_CUSTOM_RELAYS = 100;

const MAX_RELAY_PRESETS: readonly { readonly value: number; readonly label: string }[] = [
  { value: 2, label: "2 次" },
  { value: 3, label: "3 次 推荐" },
  { value: 5, label: "5 次" },
  { value: 8, label: "8 次" },
];
const MAX_RELAY_PRESET_VALUES = new Set(MAX_RELAY_PRESETS.map((p) => p.value));

function clampRelayCount(v: number): number {
  if (!Number.isFinite(v)) return 3;
  return Math.max(MIN_CUSTOM_RELAYS, Math.min(MAX_CUSTOM_RELAYS, Math.floor(v)));
}

export const AutoSwitchTaskResumeCard: React.FC<{
  readonly displayName: string;
  readonly tunables: AutoSwitchGuardTunables;
  readonly lastResume?: TaskResumeResult;
  readonly onPatchImmediate: (patch: Partial<AutoSwitchGuardTunables>) => void;
  readonly onPatchDebounced: (patch: Partial<AutoSwitchGuardTunables>) => void;
}> = ({ displayName, tunables, lastResume, onPatchImmediate, onPatchDebounced }) => {
  const enabled = Boolean(tunables.autoResumeEnabled);
  const mode: TaskResumeMode =
    tunables.autoResumeMode === "direct_only" || tunables.autoResumeMode === "handoff_only"
      ? tunables.autoResumeMode
      : "auto";
  const maxRelays =
    tunables.autoResumeMaxRelays && tunables.autoResumeMaxRelays > 0
      ? clampRelayCount(tunables.autoResumeMaxRelays)
      : 3;
  const isPresetRelay = MAX_RELAY_PRESET_VALUES.has(maxRelays);
  const [customRelayDraft, setCustomRelayDraft] = useState<string>(() =>
    isPresetRelay ? "" : String(maxRelays),
  );
  const [editingCustomRelay, setEditingCustomRelay] = useState(false);

  useEffect(() => {
    if (!editingCustomRelay) {
      setCustomRelayDraft(isPresetRelay ? "" : String(maxRelays));
    }
  }, [editingCustomRelay, isPresetRelay, maxRelays]);
  const includeGit = tunables.autoResumeIncludeGit !== false;

  const resumeBadgeTone = !lastResume
    ? enabled
      ? "success"
      : "neutral"
    : lastResume.mode === "circuit_open"
      ? "warning"
      : lastResume.succeeded
        ? "success"
        : "danger";
  const resumeBadgeText = !lastResume
    ? enabled
      ? "已就绪 · 切后自动续跑"
      : "未开启"
    : lastResume.mode === "direct_resume"
      ? "上次原会话续跑成功"
      : lastResume.mode === "handoff_relay"
        ? "上次跨号无损交接成功"
        : lastResume.mode === "circuit_open"
          ? "已触发连续接力熔断"
          : lastResume.mode === "skipped"
            ? "上次无进行中任务"
            : "上次续跑失败";

  return (
    <div
      data-testid="autoswitch-task-resume-card"
      className="flex flex-col gap-3 rounded-[12px] p-3"
      style={{
        backgroundColor: "var(--mote-surface-subtle)",
        border: enabled ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
      }}
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-2">
            <PlayCircle size={14} style={{ color: "var(--mote-accent)" }} />
            <span className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
              切号后任务自动续跑（零断档接力）
            </span>
            <MoteBadge tone={resumeBadgeTone}>{resumeBadgeText}</MoteBadge>
          </div>
          <div className="mt-0.5 text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
            当 {displayName} 触发自动切号时，自动把断掉的编码/Agent 任务无缝移交给新账号继续跑完，无需手动重新复制上下文。
          </div>
        </div>
        <MoteSwitch
          checked={enabled}
          ariaLabel="开启切号后任务自动续跑"
          onChange={(autoResumeEnabled) => onPatchImmediate({ autoResumeEnabled })}
        />
      </div>

      {lastResume && (lastResume.message || lastResume.error) && (
        <div
          data-testid="autoswitch-last-resume-status"
          className="flex flex-wrap items-center justify-between gap-2 rounded-[9px] px-2.5 py-1.5 text-[11px]"
          style={{
            backgroundColor: "var(--mote-surface)",
            border: "1px solid var(--mote-border)",
          }}
        >
          <div className="flex min-w-0 items-center gap-1.5">
            {lastResume.succeeded ? (
              <CheckCircle2 size={13} style={{ color: "var(--mote-success)" }} className="shrink-0" />
            ) : (
              <ShieldAlert size={13} style={{ color: "var(--mote-warning)" }} className="shrink-0" />
            )}
            <span className="truncate" style={{ color: "var(--mote-text-secondary)" }}>
              {lastResume.error || lastResume.message}
            </span>
          </div>
          {lastResume.executedAtMs ? (
            <span className="shrink-0 font-mono text-[10px] tabular-nums" style={{ color: "var(--mote-text-tertiary)" }}>
              {formatShortDateTime(lastResume.executedAtMs)}
            </span>
          ) : null}
        </div>
      )}

      {/* 条件显隐：开启后展开完整续跑配置 */}
      {enabled && (
        <div
          data-testid="autoswitch-task-resume-options"
          className="flex flex-col gap-3 pt-2"
          style={{ borderTop: "1px solid var(--mote-border)" }}
        >
          <div className="grid gap-1.5 grid-cols-[repeat(auto-fit,minmax(160px,1fr))]" role="radiogroup" aria-label="任务续跑模式">
            {RESUME_MODE_OPTIONS.map((opt) => {
              const active = mode === opt.id;
              return (
                <button
                  key={opt.id}
                  type="button"
                  role="radio"
                  aria-checked={active}
                  data-testid={`resume-mode-${opt.id}`}
                  onClick={() => onPatchImmediate({ autoResumeMode: opt.id })}
                  className="mote-focus-ring flex flex-col items-start gap-0.5 rounded-[9px] px-2.5 py-2 text-left cursor-pointer transition-colors"
                  style={{
                    backgroundColor: active ? "var(--mote-accent-soft)" : "var(--mote-surface)",
                    border: active ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
                  }}
                >
                  <div className="flex w-full items-center justify-between gap-1.5">
                    <span
                      className="whitespace-nowrap text-[11px] font-semibold"
                      style={{ color: active ? "var(--mote-accent)" : "var(--mote-text-primary)" }}
                    >
                      {opt.label}
                    </span>
                    {opt.badge && (
                      <span
                        className="shrink-0 whitespace-nowrap rounded px-1 text-[9px] font-semibold"
                        style={{
                          backgroundColor: active ? "var(--mote-accent)" : "var(--mote-surface-subtle)",
                          color: active ? "#FFFFFF" : "var(--mote-text-tertiary)",
                        }}
                      >
                        {opt.badge}
                      </span>
                    )}
                  </div>
                  <span className="text-[10px] leading-tight" style={{ color: "var(--mote-text-tertiary)" }}>
                    {opt.desc}
                  </span>
                </button>
              );
            })}
          </div>

          <div className="grid gap-3 lg:grid-cols-2">
            <div className="flex flex-col gap-1.5">
              <div>
                <div className="text-xs font-medium" style={{ color: "var(--mote-text-primary)" }}>
                  连续接力熔断上限（30 分钟内）
                </div>
                <div className="text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                  防止异常死循环任务连续烧光全部备用账号，达上限自动暂停并提醒确认
                </div>
              </div>
              <div className="flex flex-wrap items-center gap-1.5">
                {MAX_RELAY_PRESETS.map((p) => {
                  const active = maxRelays === p.value;
                  return (
                    <button
                      key={p.value}
                      type="button"
                      data-testid={`resume-max-relays-${p.value}`}
                      aria-pressed={active}
                      onClick={() => {
                        setEditingCustomRelay(false);
                        setCustomRelayDraft("");
                        onPatchImmediate({ autoResumeMaxRelays: p.value });
                      }}
                      className="mote-focus-ring inline-flex h-7 items-center whitespace-nowrap rounded-[7px] px-2.5 text-[11px] font-medium cursor-pointer transition-colors"
                      style={{
                        backgroundColor: active ? "var(--mote-accent-soft)" : "var(--mote-surface)",
                        color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                        border: active ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
                      }}
                    >
                      {p.label}
                    </button>
                  );
                })}
                <label
                  data-testid="resume-max-relays-custom-box"
                  title="自定义 1-100 次"
                  className="inline-flex h-7 items-center gap-1 rounded-[7px] px-2 text-[11px] font-medium cursor-text transition-colors focus-within:ring-2 focus-within:ring-[var(--mote-accent)]/25"
                  style={{
                    backgroundColor: !isPresetRelay ? "var(--mote-accent-soft)" : "var(--mote-surface)",
                    color: !isPresetRelay ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                    border: !isPresetRelay ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
                  }}
                >
                  <input
                    type="text"
                    inputMode="numeric"
                    pattern="[0-9]*"
                    data-testid="resume-max-relays-custom-input"
                    aria-label="自定义连续接力熔断次数"
                    placeholder="自定义"
                    value={customRelayDraft}
                    onFocus={() => setEditingCustomRelay(true)}
                    onChange={(e) => {
                      const digits = e.target.value.replace(/\D/g, "");
                      if (!digits) {
                        setCustomRelayDraft("");
                        return;
                      }
                      const parsed = Number.parseInt(digits, 10);
                      if (parsed <= 0) {
                        setCustomRelayDraft(digits);
                        return;
                      }
                      const clamped = clampRelayCount(parsed);
                      setCustomRelayDraft(String(clamped));
                      onPatchDebounced({ autoResumeMaxRelays: clamped });
                    }}
                    onBlur={() => {
                      setEditingCustomRelay(false);
                      if (!customRelayDraft) {
                        setCustomRelayDraft(isPresetRelay ? "" : String(maxRelays));
                        return;
                      }
                      const parsed = Number.parseInt(customRelayDraft, 10);
                      const clamped = clampRelayCount(parsed);
                      if (clamped !== maxRelays) {
                        onPatchImmediate({ autoResumeMaxRelays: clamped });
                      }
                      setCustomRelayDraft(MAX_RELAY_PRESET_VALUES.has(clamped) ? "" : String(clamped));
                    }}
                    onKeyDown={(e) => {
                      if (e.key === "Enter") {
                        const parsed = Number.parseInt(customRelayDraft, 10);
                        if (Number.isFinite(parsed)) {
                          const clamped = clampRelayCount(parsed);
                          onPatchImmediate({ autoResumeMaxRelays: clamped });
                          setCustomRelayDraft(MAX_RELAY_PRESET_VALUES.has(clamped) ? "" : String(clamped));
                        }
                        e.currentTarget.blur();
                      }
                    }}
                    className="w-11 bg-transparent text-center font-mono text-[11px] font-medium tabular-nums outline-none placeholder:font-sans placeholder:text-[var(--mote-text-tertiary)]"
                    style={{
                      color: !isPresetRelay ? "var(--mote-accent)" : "var(--mote-text-primary)",
                    }}
                  />
                  <span
                    className="select-none text-[11px]"
                    style={{ color: !isPresetRelay ? "var(--mote-accent)" : "var(--mote-text-tertiary)" }}
                  >
                    次
                  </span>
                </label>
              </div>
            </div>

            <div className="flex items-center justify-between gap-3">
              <div className="min-w-0">
                <div className="text-xs font-medium" style={{ color: "var(--mote-text-primary)" }}>
                  交接上下文附带 Git 变更文件清单
                </div>
                <div className="text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                  跨号无损交接时自动注入工作区 git status 摘要，让新号瞬间对齐当前改动
                </div>
              </div>
              <MoteSwitch
                checked={includeGit}
                ariaLabel="交接上下文附带 Git 变更文件清单"
                onChange={(autoResumeIncludeGit) => onPatchImmediate({ autoResumeIncludeGit })}
              />
            </div>
          </div>

          <label className="flex flex-col gap-1 text-xs">
            <span className="font-medium" style={{ color: "var(--mote-text-secondary)" }}>
              自定义续跑指令（留空使用内置标准交接词）
            </span>
            <MoteInput
              data-testid="resume-prompt-input"
              value={tunables.autoResumePrompt ?? ""}
              placeholder="例如：账号已自动切换，请基于当前工作区继续完成未结束的改动并运行测试..."
              onChange={(e) => onPatchDebounced({ autoResumePrompt: e.target.value })}
            />
          </label>
        </div>
      )}
    </div>
  );
};

export const AutoSwitchRelayQueue: React.FC<{
  readonly snapshot: PlatformSnapshot;
  readonly filter: AutoSwitchPreviewFilter;
  readonly nowMs: number;
}> = ({ snapshot, filter, nowMs }) => {
  const privacy = snapshot.globalSettings.privacyMode;
  const sim = useMemo(() => simulateAutoSwitchRelay(snapshot, filter, nowMs), [snapshot, filter, nowMs]);
  const topThree = sim.ranked.slice(0, 3);
  const restCount = Math.max(0, sim.ranked.length - topThree.length);

  return (
    <div
      data-testid="autoswitch-relay-queue"
      className="flex flex-col gap-2.5 rounded-[12px] p-3"
      style={{
        backgroundColor: "var(--mote-surface-subtle)",
        border: "1px solid var(--mote-border)",
      }}
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-1.5 text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
          <UserCheck size={13} style={{ color: "var(--mote-accent)" }} />
          <span>实时接替队列推演</span>
          <span className="text-[10px] font-normal" style={{ color: "var(--mote-text-tertiary)" }}>
            随下方策略与阈值实时重排
          </span>
        </div>
        <div className="flex flex-wrap items-center gap-1.5">
          <MoteBadge tone={sim.ranked.length > 0 ? "success" : "warning"}>
            可用候补 {sim.ranked.length}
          </MoteBadge>
          {sim.abnormalSkipped > 0 && (
            <MoteBadge tone="danger">自动跳过异常 {sim.abnormalSkipped}</MoteBadge>
          )}
          {sim.lowQuotaSkipped > 0 && (
            <MoteBadge tone="neutral">低于起跳线 {sim.lowQuotaSkipped}</MoteBadge>
          )}
        </div>
      </div>

      <div className="flex flex-wrap items-stretch gap-2">
        {/* 当前值守账号 */}
        <div
          className="flex min-w-[170px] flex-1 flex-col justify-between gap-1 rounded-[10px] px-2.5 py-2"
          style={{
            backgroundColor: "var(--mote-surface)",
            border: "1px solid var(--mote-border)",
          }}
        >
          <div className="flex items-center justify-between gap-1.5">
            <span className="text-[10px] font-semibold" style={{ color: "var(--mote-text-tertiary)" }}>
              当前值守
            </span>
            {sim.activeAccount && (
              <MoteBadge tone="accent">{sim.activeAccount.projection.planLabel}</MoteBadge>
            )}
          </div>
          {sim.activeAccount ? (
            <>
              <div className="truncate text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                {maskIdentity(sim.activeAccount.projection.title || sim.activeAccount.identity, privacy)}
              </div>
              <div className="flex items-center justify-between gap-1 text-[10px] font-mono tabular-nums" style={{ color: "var(--mote-text-secondary)" }}>
                <span>余量 {sim.activeAccount.projection.primaryMetric}</span>
                {sim.activeAccount.projection.resetHint && (
                  <span style={{ color: "var(--mote-text-tertiary)" }}>
                    {sim.activeAccount.projection.resetHint}
                  </span>
                )}
              </div>
            </>
          ) : (
            <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
              尚未绑定活跃账号
            </div>
          )}
        </div>

        <div className="hidden items-center sm:flex" style={{ color: "var(--mote-text-tertiary)" }}>
          <ArrowRight size={14} />
        </div>

        {/* Top-3 顺位接替候选 */}
        {topThree.length === 0 ? (
          <div
            className="flex min-w-[220px] flex-[2] items-center justify-center rounded-[10px] px-3 py-2 text-center text-[11px]"
            style={{
              backgroundColor: "var(--mote-surface)",
              border: "1px dashed var(--mote-border)",
              color: "var(--mote-text-tertiary)",
            }}
          >
            当前规则下暂无满足条件的健康候补账号（可导入更多账号或适当放宽最低起跳余量/范围）。
          </div>
        ) : (
          <div className="grid min-w-[240px] flex-[2.6] gap-2 sm:grid-cols-3">
            {topThree.map((item, idx) => (
              <div
                key={item.account.id}
                data-testid={`relay-candidate-${idx + 1}`}
                className="flex flex-col justify-between gap-1 rounded-[10px] px-2.5 py-2"
                style={{
                  backgroundColor: "var(--mote-surface)",
                  border: idx === 0 ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
                }}
              >
                <div className="flex items-center justify-between gap-1">
                  <span
                    className="text-[10px] font-semibold"
                    style={{ color: idx === 0 ? "var(--mote-accent)" : "var(--mote-text-tertiary)" }}
                  >
                    {idx === 0 ? "下一棒 · #1" : `顺位 #${idx + 1}`}
                  </span>
                  <span className="font-mono text-[10px] font-semibold tabular-nums" style={{ color: "var(--mote-text-secondary)" }}>
                    {item.account.projection.primaryMetric}
                  </span>
                </div>
                <div className="truncate text-[11px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                  {maskIdentity(item.account.projection.title || item.account.identity, privacy)}
                </div>
                <div className="truncate text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                  {item.reasonTag}
                </div>
              </div>
            ))}
          </div>
        )}
      </div>

      {restCount > 0 && (
        <div className="text-right text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
          另有 {restCount} 个健康备用号在池待命（单轮自动切号最多顺位接管 Top-5）
        </div>
      )}
    </div>
  );
};
