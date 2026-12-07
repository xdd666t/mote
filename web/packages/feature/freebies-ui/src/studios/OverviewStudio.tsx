import React, { useMemo, useState } from "react";
import {
  AlertTriangle,
  CheckCircle2,
  Play,
  RefreshCw,
  ShieldAlert,
  Trash2,
} from "lucide-react";
import {
  MoteBadge,
  MoteButton,
  MoteCard,
  MoteFilterPills,
  MoteProgressBar,
} from "@mote/core-design-system";
import { FreebiesStoreContext } from "../store/freebiesStore";
import { formatShortTime, statusMeta, type FreebiesToolId } from "../types";

export interface OverviewStudioProps {
  readonly onJumpTool: (tool: FreebiesToolId) => void;
}

export const OverviewStudio: React.FC<OverviewStudioProps> = ({ onJumpTool }) => {
  const snapshot = FreebiesStoreContext.useSelector((s) => s.snapshot);
  const loading = FreebiesStoreContext.useSelector((s) => s.loading);
  const runningBatch = FreebiesStoreContext.useSelector((s) => s.runningBatch);
  const batchProgress = FreebiesStoreContext.useSelector((s) => s.batchProgress);
  const busyAccountIds = FreebiesStoreContext.useSelector((s) => s.busyAccountIds);
  const runAllDueCheckins = FreebiesStoreContext.useSelector((s) => s.runAllDueCheckins);
  const triggerAICheckinAll = FreebiesStoreContext.useSelector((s) => s.triggerAICheckinAll);
  const openLoginCapture = FreebiesStoreContext.useSelector((s) => s.openLoginCapture);
  const confirmHumanAction = FreebiesStoreContext.useSelector((s) => s.confirmHumanAction);
  const resetAccountCircuit = FreebiesStoreContext.useSelector((s) => s.resetAccountCircuit);
  const clearLogs = FreebiesStoreContext.useSelector((s) => s.clearLogs);

  const [logFilter, setLogFilter] = useState<"all" | "ok" | "issue">("all");

  const taskMap = useMemo(() => {
    const m = new Map<string, string>();
    for (const t of snapshot?.tasks ?? []) m.set(t.id, t.name);
    return m;
  }, [snapshot?.tasks]);

  const humanAccounts = useMemo(
    () =>
      (snapshot?.accounts ?? []).filter(
        (a) => a.status === "needs_human" || a.humanWindowOpen || a.circuitOpen,
      ),
    [snapshot?.accounts],
  );

  const filteredLogs = useMemo(() => {
    const all = snapshot?.logs ?? [];
    if (logFilter === "ok") return all.filter((l) => l.status === "ok" || l.status === "already");
    if (logFilter === "issue") return all.filter((l) => l.status !== "ok" && l.status !== "already");
    return all;
  }, [snapshot?.logs, logFilter]);

  if (loading && !snapshot) {
    return (
      <div className="flex flex-col gap-3 p-4">
        <div className="h-24 animate-pulse rounded-[14px]" style={{ backgroundColor: "var(--mote-surface)" }} />
        <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
          {[0, 1, 2, 3].map((i) => (
            <div key={i} className="h-24 animate-pulse rounded-[14px]" style={{ backgroundColor: "var(--mote-surface)" }} />
          ))}
        </div>
      </div>
    );
  }

  const ov = snapshot?.overview;
  const donePct =
    ov && ov.totalAllAccounts > 0
      ? Math.round((ov.doneAllToday / ov.totalAllAccounts) * 100)
      : 0;
  const maxTrend = Math.max(
    1,
    ...(ov?.trend14d ?? []).map((p) => p.success + p.already + p.failed),
  );

  return (
    <div className="flex flex-col gap-3.5 p-4" data-testid="freebies-overview-studio">
      {/* 顶栏主战报与唯一主执行按钮 */}
      <MoteCard className="p-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="min-w-0">
            <div className="flex items-center gap-2">
              <h2 className="text-[15px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                今日全站签到战报
              </h2>
              <MoteBadge tone={donePct === 100 && (ov?.totalAllAccounts ?? 0) > 0 ? "success" : "accent"}>
                {ov?.date || "--"} · {ov?.doneAllToday ?? 0} / {ov?.totalAllAccounts ?? 0} 已完成
              </MoteBadge>
            </div>
            <p className="mt-1 text-xs" style={{ color: "var(--mote-text-secondary)" }}>
              聚合本模块多账号任务与 Mote AI 平台签到进度，后台按随机错峰窗口安全静默运行（关窗常驻）
            </p>
          </div>
          <div className="flex items-center gap-2">
            <MoteButton
              variant="primary"
              size="sm"
              disabled={runningBatch}
              icon={<Play size={13} />}
              onClick={() => void runAllDueCheckins(true)}
            >
              {runningBatch ? "补签执行中..." : `一键补签待签 (${ov?.pendingAllToday ?? 0})`}
            </MoteButton>
          </div>
        </div>
        <div className="mt-3">
          <MoteProgressBar
            percent={donePct}
            tone={donePct === 100 ? "success" : (ov?.freebiesNeedsHuman ?? 0) > 0 ? "warning" : "accent"}
            height={6}
          />
          {batchProgress && (
            <div className="mt-2 flex items-center justify-between text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
              <span>正在安全错峰执行：{batchProgress.label || "准备中"}</span>
              <span className="font-mono tabular-nums">
                {batchProgress.done} / {batchProgress.total}
              </span>
            </div>
          )}
        </div>
      </MoteCard>

      {/* 待人工接管 / 熔断告警条（仅在异常时渲染，0px 隐藏无噪音） */}
      {humanAccounts.length > 0 && (
        <MoteCard
          className="p-3.5"
          style={{
            backgroundColor: "var(--mote-warning-soft)",
            borderColor: "var(--mote-warning)",
          }}
        >
          <div className="flex items-center gap-2 text-xs font-semibold" style={{ color: "var(--mote-warning)" }}>
            <AlertTriangle size={14} />
            <span>以下账号需要您手动处理一步，完成后将自动恢复每日后台签到</span>
          </div>
          <div className="mt-2.5 flex flex-col gap-2">
            {humanAccounts.map((acc) => {
              const busy = Boolean(busyAccountIds[acc.id]);
              const guideLine = acc.circuitOpen
                ? `${acc.circuitReason || "登录态连续失效已暂停"} — 点右侧「重置并恢复」后重新登录即可`
                : `${acc.humanReason || acc.lastMessage || "站点弹出人机验证"} — 点「打开窗口」完成验证后点「我已完成」`;
              return (
                <div
                  key={acc.id}
                  className="flex flex-wrap items-center justify-between gap-2 rounded-[10px] px-3 py-2 text-xs"
                  style={{
                    backgroundColor: "var(--mote-surface)",
                    border: "1px solid var(--mote-border)",
                  }}
                >
                  <div className="min-w-0 flex-1">
                    <span className="font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                      {taskMap.get(acc.taskId) || "未命名任务"} · {acc.label}
                    </span>
                    <span className="ml-2 text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
                      {guideLine}
                    </span>
                  </div>
                  <div className="flex items-center gap-1.5">
                    {acc.circuitOpen ? (
                      <MoteButton
                        size="sm"
                        variant="secondary"
                        disabled={busy}
                        onClick={() => void resetAccountCircuit(acc.id)}
                      >
                        重置并恢复
                      </MoteButton>
                    ) : (
                      <>
                        <MoteButton
                          size="sm"
                          variant="secondary"
                          disabled={busy}
                          onClick={() => void openLoginCapture(acc.id)}
                        >
                          打开窗口
                        </MoteButton>
                        <MoteButton
                          size="sm"
                          variant="primary"
                          disabled={busy}
                          onClick={() => void confirmHumanAction(acc.id)}
                        >
                          我已完成
                        </MoteButton>
                      </>
                    )}
                  </div>
                </div>
              );
            })}
          </div>
        </MoteCard>
      )}

      {/* 4 格精炼指标卡 */}
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <MoteCard
          interactive
          className="cursor-pointer p-3.5"
          onClick={() => onJumpTool("tasks")}
        >
          <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
            羊毛工坊自动账号
          </div>
          <div className="mt-1.5 flex items-baseline justify-between">
            <span className="font-mono text-xl font-bold tabular-nums">
              {ov?.freebiesDoneToday ?? 0}/{ov?.freebiesTotalAccounts ?? 0}
            </span>
            <MoteBadge tone={(ov?.freebiesPendingToday ?? 0) === 0 ? "success" : "neutral"}>
              待签 {ov?.freebiesPendingToday ?? 0}
            </MoteBadge>
          </div>
        </MoteCard>

        <MoteCard
          interactive
          className="cursor-pointer p-3.5"
          onClick={() => onJumpTool("radar")}
        >
          <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
            全网羊毛情报池
          </div>
          <div className="mt-1.5 flex items-baseline justify-between">
            <span className="font-mono text-xl font-bold tabular-nums">
              ≈¥{ov?.totalCnyValue ?? 0}
            </span>
            <MoteBadge tone={(ov?.newOffersCount ?? 0) > 0 ? "accent" : "neutral"}>
              {ov?.activeOffersCount ?? 0} 项
              {(ov?.newOffersCount ?? 0) > 0 ? ` · +${ov?.newOffersCount} 新` : ""}
            </MoteBadge>
          </div>
        </MoteCard>

        <MoteCard
          interactive
          className="cursor-pointer p-3.5"
          onClick={() => onJumpTool("vault")}
        >
          <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
            免费 API Key 保险箱
          </div>
          <div className="mt-1.5 flex items-baseline justify-between">
            <span className="font-mono text-xl font-bold tabular-nums">
              {ov?.vaultHealthyCount ?? 0}/{ov?.vaultKeysCount ?? 0}
            </span>
            <MoteBadge tone={(ov?.vaultExpiringCount ?? 0) > 0 ? "warning" : "success"}>
              {(ov?.vaultExpiringCount ?? 0) > 0 ? `临期 ${ov?.vaultExpiringCount}` : "DPAPI 加密"}
            </MoteBadge>
          </div>
        </MoteCard>

        <MoteCard
          interactive
          className="cursor-pointer p-3.5"
          onClick={() => onJumpTool("policy")}
        >
          <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
            风控护栏与调度窗
          </div>
          <div className="mt-1.5 flex items-baseline justify-between">
            <span className="font-mono text-base font-bold tabular-nums">
              {snapshot?.policy?.windowStart ?? "08:30"}–{snapshot?.policy?.windowEnd ?? "10:30"}
            </span>
            <MoteBadge tone={snapshot?.policy?.autoCheckinEnabled ? "success" : "neutral"}>
              {snapshot?.policy?.autoCheckinEnabled ? "守护中" : "仅手动"}
            </MoteBadge>
          </div>
        </MoteCard>
      </div>

      {/* Mote AI 平台每日签到联动区 + 近 14 天执行趋势 */}
      <div className="grid grid-cols-1 gap-3.5 lg:grid-cols-2">
        <MoteCard className="p-4">
          <div className="flex items-center justify-between">
            <span className="text-xs font-semibold">Mote AI 平台签到聚合</span>
            <span className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
              自动汇总支持每日签到的 AI 平台
            </span>
          </div>
          {(ov?.aiPlatforms?.length ?? 0) === 0 ? (
            <div className="mt-4 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
              暂无已接入的每日签到 AI 平台账号
            </div>
          ) : (
            <div className="mt-3 flex flex-col gap-2">
              {(ov?.aiPlatforms ?? []).map((plat) => (
                <div
                  key={plat.platformId}
                  className="flex items-center justify-between gap-2 rounded-[10px] px-3 py-2 text-xs"
                  style={{
                    backgroundColor: "var(--mote-surface-subtle)",
                    border: "1px solid var(--mote-border)",
                  }}
                >
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-2">
                      <span className="font-semibold">{plat.displayName}</span>
                      <MoteBadge tone={plat.pendingCount === 0 && plat.totalAccounts > 0 ? "success" : "neutral"}>
                        {plat.checkedInTodayCount}/{plat.totalAccounts}
                      </MoteBadge>
                    </div>
                    {plat.lastMessage && (
                      <div className="mt-0.5 truncate text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                        {plat.lastMessage}
                      </div>
                    )}
                  </div>
                  <MoteButton
                    size="sm"
                    variant="secondary"
                    disabled={runningBatch || plat.totalAccounts === 0}
                    icon={<RefreshCw size={12} />}
                    onClick={() => void triggerAICheckinAll(plat.platformId)}
                  >
                    全部签到
                  </MoteButton>
                </div>
              ))}
            </div>
          )}
        </MoteCard>

        <MoteCard className="p-4">
          <div className="flex items-center justify-between">
            <span className="text-xs font-semibold">近 14 天执行趋势</span>
            <div className="flex items-center gap-2 text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
              <span className="inline-flex items-center gap-1">
                <span className="h-2 w-2 rounded-full" style={{ backgroundColor: "var(--mote-success)" }} />
                成功/已签
              </span>
              <span className="inline-flex items-center gap-1">
                <span className="h-2 w-2 rounded-full" style={{ backgroundColor: "var(--mote-danger)" }} />
                异常
              </span>
            </div>
          </div>
          <div className="mt-4 flex h-28 items-end gap-1.5">
            {(ov?.trend14d ?? []).map((pt) => {
              const okCount = pt.success + pt.already;
              const okPct = Math.round((okCount / maxTrend) * 100);
              const failPct = Math.round((pt.failed / maxTrend) * 100);
              return (
                <div
                  key={pt.date}
                  title={`${pt.date}: 成功 ${pt.success} · 已签 ${pt.already} · 异常 ${pt.failed}`}
                  className="flex h-full flex-1 flex-col items-center justify-end gap-1"
                >
                  <div className="flex w-full flex-1 flex-col justify-end gap-0.5">
                    {pt.failed > 0 && (
                      <div
                        className="w-full rounded-t-[3px]"
                        style={{ height: `${Math.max(8, failPct)}%`, backgroundColor: "var(--mote-danger)" }}
                      />
                    )}
                    {okCount > 0 ? (
                      <div
                        className="w-full rounded-t-[3px]"
                        style={{ height: `${Math.max(10, okPct)}%`, backgroundColor: "var(--mote-success)" }}
                      />
                    ) : (
                      pt.failed === 0 && (
                        <div
                          className="h-1 w-full rounded-full"
                          style={{ backgroundColor: "var(--mote-border)" }}
                        />
                      )
                    )}
                  </div>
                  <span className="font-mono text-[9px]" style={{ color: "var(--mote-text-tertiary)" }}>
                    {(pt.date || "").slice(8)}
                  </span>
                </div>
              );
            })}
          </div>
        </MoteCard>
      </div>

      {/* 最新执行流水 */}
      <MoteCard className="p-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <span className="text-xs font-semibold">自动签到与巡检流水</span>
            <MoteFilterPills
              value={logFilter}
              onChange={setLogFilter}
              items={[
                { id: "all", label: "全部", count: snapshot?.logs?.length ?? 0 },
                { id: "ok", label: "成功" },
                { id: "issue", label: "异常/人工" },
              ]}
            />
          </div>
          {(snapshot?.logs?.length ?? 0) > 0 && (
            <MoteButton
              size="sm"
              variant="ghost"
              icon={<Trash2 size={12} />}
              onClick={() => void clearLogs()}
            >
              清空日志
            </MoteButton>
          )}
        </div>
        {filteredLogs.length === 0 ? (
          <div className="py-8 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
            暂无签到执行记录，前往「自动签到工坊」创建首个任务即可开始自动化守护
          </div>
        ) : (
          <div className="mt-3 flex flex-col divide-y" style={{ borderColor: "var(--mote-border)" }}>
            {filteredLogs.slice(0, 30).map((log) => {
              const sm = statusMeta(log.status);
              return (
                <div
                  key={log.id}
                  className="flex flex-wrap items-center justify-between gap-2 py-2 text-xs select-text"
                >
                  <div className="flex min-w-0 flex-1 items-center gap-2">
                    {log.status === "ok" || log.status === "already" ? (
                      <CheckCircle2 size={13} style={{ color: "var(--mote-success)" }} className="shrink-0" />
                    ) : (
                      <ShieldAlert size={13} style={{ color: "var(--mote-warning)" }} className="shrink-0" />
                    )}
                    <span className="truncate font-medium">{log.taskName}</span>
                    <span className="shrink-0 text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                      {log.accountLabel}
                    </span>
                    <MoteBadge tone={sm.tone}>{sm.label}</MoteBadge>
                    {log.rewardText && <MoteBadge tone="accent">{log.rewardText}</MoteBadge>}
                    {log.balanceText && (
                      <span className="font-mono text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
                        余额 {log.balanceText}
                      </span>
                    )}
                  </div>
                  <div className="flex items-center gap-3 text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                    <span className="max-w-[260px] truncate">{log.message}</span>
                    <span className="font-mono tabular-nums">{log.durationMs}ms</span>
                    <span className="font-mono tabular-nums">{formatShortTime(log.createdAt)}</span>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </MoteCard>
    </div>
  );
};
