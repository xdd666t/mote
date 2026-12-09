import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  Activity,
  ChevronDown,
  ChevronRight,
  Cpu,
  FolderOpen,
  HardDrive,
  Loader2,
  RefreshCw,
  Shield,
  Sparkles,
  Unlock,
  X,
} from "lucide-react";
import { useAppEnvironment, useTraceState, useTraceString } from "@mote/app-desktop-ipc";
import { MoteBadge } from "@mote/core-design-system";
import { SysToolsTraceKeys } from "../generated/traceKeys";
import type {
  MemoryTrimResult,
  PerfRadarSnapshot,
  SystemMetricsSample,
} from "../types";
import { formatMemGb, formatMemMbCompact, formatUptime } from "../formatters";
import { MiniSparkline } from "./MiniSparkline";
import {
  PopoverFloatingNotice,
  PopoverPureHeader,
  SysToolsPopoverSkeleton,
  type PopoverNoticeState,
} from "./PopoverChrome";

const MAX_HISTORY_POINTS = 60;

// Stale-While-Revalidate 模块级快照缓存：切回性能浮窗首帧直出真实数据，零骨架屏闪烁
let cachedPerfSnap: PerfRadarSnapshot | null = null;

function heatToneColor(pct: number): string {
  if (pct >= 88) return "#DC2626";
  if (pct >= 70) return "#D97706";
  return "var(--mote-text-primary)";
}

function barHeatColor(pct: number, defaultColor: string): string {
  if (pct >= 88) return "#DC2626";
  if (pct >= 70) return "#D97706";
  return defaultColor;
}

const normalizePerfSort = (raw: string): "mem" | "cpu" => (raw === "cpu" ? "cpu" : "mem");

export const TaskbarPerfPopover: React.FC = () => {
  const env = useAppEnvironment();
  const [snap, setSnap] = useState<PerfRadarSnapshot | null>(() => cachedPerfSnap);
  const [sortBy, setSortBy] = useTraceState<"mem" | "cpu">(
    SysToolsTraceKeys.systoolsPerfSortBy,
    normalizePerfSort,
  );
  const [loading, setLoading] = useState(() => cachedPerfSnap === null);
  const [refreshing, setRefreshing] = useState(false);
  const [expandedGroup, setExpandedGroup] = useTraceString(SysToolsTraceKeys.systoolsPerfExpandedGroup);
  const [confirmKillPid, setConfirmKillPid] = useState<number | null>(null);
  const [killingPid, setKillingPid] = useState<number | null>(null);
  const [trimBusy, setTrimBusy] = useState(false);
  const [notice, setNotice] = useState<PopoverNoticeState | null>(null);
  const noticeTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const sortByRef = useRef<"mem" | "cpu">(sortBy);
  sortByRef.current = sortBy;

  const showNotice = useCallback((text: string, tone: "ok" | "err" = "ok") => {
    if (noticeTimerRef.current) clearTimeout(noticeTimerRef.current);
    setNotice({ text, tone });
    noticeTimerRef.current = setTimeout(() => setNotice(null), 3500);
  }, []);

  const loadSnapshot = useCallback(
    async (nextSort?: "mem" | "cpu", silent = false) => {
      const targetSort = nextSort ?? sortByRef.current;
      if (!silent) setRefreshing(true);
      try {
        const raw = await env.backend.call("systools.perfRadar", { sortBy: targetSort });
        const parsed = raw as unknown as PerfRadarSnapshot;
        if (parsed && typeof parsed === "object") {
          cachedPerfSnap = parsed;
          setSnap(parsed);
        }
      } catch (err) {
        if (!silent) {
          showNotice(err instanceof Error ? err.message : "读取性能数据失败", "err");
        }
      } finally {
        setLoading(false);
        setRefreshing(false);
      }
    },
    [env, showNotice],
  );

  useEffect(() => {
    let popoverVisible = typeof document === "undefined" ? true : !document.hidden;
    void loadSnapshot(sortByRef.current, cachedPerfSnap !== null);
    const pollTimer = setInterval(() => {
      if (!popoverVisible || (typeof document !== "undefined" && document.hidden)) return;
      void loadSnapshot(sortByRef.current, true);
    }, 2200);
    const unsubVis = env.backend.subscribe("host.popoverVisibility", (payload) => {
      const next = Boolean((payload as { visible?: unknown } | null)?.visible);
      const wasHidden = !popoverVisible;
      popoverVisible = next;
      if (next && wasHidden) {
        void loadSnapshot(sortByRef.current, true);
      }
    });
    const onDocVis = () => {
      if (typeof document !== "undefined" && !document.hidden && popoverVisible) {
        void loadSnapshot(sortByRef.current, true);
      }
    };
    if (typeof document !== "undefined") {
      document.addEventListener("visibilitychange", onDocVis);
    }
    const unsubMetrics = env.backend.subscribe("systools.metrics", (raw) => {
      if (!popoverVisible) return;
      const sample = raw as unknown as SystemMetricsSample;
      if (!sample || typeof sample.cpuPercent !== "number") return;
      setSnap((prev) => {
        if (!prev) return prev;
        const updated: PerfRadarSnapshot = {
          ...prev,
          latest: sample,
          uptimeSec: sample.uptimeSec ?? prev.uptimeSec,
          history: [...prev.history, sample].slice(-MAX_HISTORY_POINTS),
        };
        cachedPerfSnap = updated;
        return updated;
      });
    });
    const onKeyDown = (ev: KeyboardEvent) => {
      if (ev.key === "Escape" && !ev.defaultPrevented) {
        window.close();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => {
      clearInterval(pollTimer);
      unsubVis();
      unsubMetrics();
      if (typeof document !== "undefined") {
        document.removeEventListener("visibilitychange", onDocVis);
      }
      window.removeEventListener("keydown", onKeyDown);
      if (noticeTimerRef.current) clearTimeout(noticeTimerRef.current);
    };
  }, [env, loadSnapshot]);

  const cpuSeries = useMemo(() => (snap?.history ?? []).map((s) => s.cpuPercent), [snap?.history]);
  const memSeries = useMemo(() => (snap?.history ?? []).map((s) => s.memPercent), [snap?.history]);

  const handleSortChange = (next: "mem" | "cpu") => {
    setSortBy(next);
    setConfirmKillPid(null);
    void loadSnapshot(next, false);
  };

  const handleTrimMemory = async () => {
    setTrimBusy(true);
    try {
      const res = (await env.backend.call("systools.trimMemory", {})) as unknown as MemoryTrimResult;
      const freedText =
        res.freedMb > 0 ? `释放 ${formatMemMbCompact(res.freedMb)}` : "工作集已处于紧凑态";
      showNotice(`已整理 ${res.trimmedCount} 个进程 · ${freedText}`);
      void loadSnapshot(sortByRef.current, true);
    } catch (err) {
      showNotice(err instanceof Error ? err.message : "内存瘦身失败", "err");
    } finally {
      setTrimBusy(false);
    }
  };

  const handleKillPID = async (pid: number, label: string) => {
    setKillingPid(pid);
    try {
      await env.backend.call("systools.killProcess", { pid });
      setConfirmKillPid(null);
      showNotice(`已结束 ${label} (PID ${pid})`);
      void loadSnapshot(sortByRef.current, true);
    } catch (err) {
      showNotice(err instanceof Error ? err.message : "结束进程失败", "err");
    } finally {
      setKillingPid(null);
    }
  };

  const handleRevealExe = async (exePath: string) => {
    if (!exePath) return;
    try {
      await env.backend.call("systools.revealInExplorer", { targetPath: exePath });
    } catch (err) {
      showNotice(err instanceof Error ? err.message : "定位目录失败", "err");
    }
  };

  const commitPct = useMemo(() => {
    const used = snap?.latest.commitUsedMb ?? 0;
    const total = snap?.latest.commitTotalMb ?? 0;
    if (!total) return null;
    return Math.min(100, Math.round((used * 100) / total));
  }, [snap?.latest.commitUsedMb, snap?.latest.commitTotalMb]);

  const maxProcMem = useMemo(
    () => Math.max(256, ...(snap?.processGroups ?? []).map((g) => g.memoryMb)),
    [snap?.processGroups],
  );

  return (
    <div
      data-testid="taskbar-perf-popover"
      className="relative flex h-screen w-screen flex-col overflow-hidden select-none"
      style={{
        backgroundColor: "var(--mote-app-bg)",
        color: "var(--mote-text-primary)",
        border: "1px solid var(--mote-border)",
      }}
    >
      <PopoverPureHeader
        testId="perf-popover-header"
        icon={<Cpu size={13.5} />}
        title="性能与进程"
        badge={
          snap && snap.uptimeSec > 0 ? (
            <MoteBadge tone="neutral">运行 {formatUptime(snap.uptimeSec)}</MoteBadge>
          ) : undefined
        }
        refreshing={refreshing}
        onRefresh={() => void loadSnapshot(sortBy, false)}
        onOpenMainWindow={() =>
          void env.backend.call("systools.openMainTool", { tool: "taskbar-monitor" }).catch(() => {})
        }
        onClose={() => window.close()}
      />

      {loading && !snap ? (
        <SysToolsPopoverSkeleton />
      ) : !snap ? (
        <div className="flex min-h-0 flex-1 flex-col items-center justify-center gap-2 p-5 text-center">
          <p className="text-xs" style={{ color: "var(--mote-text-secondary)" }}>
            未能读取系统性能指标
          </p>
          <button
            type="button"
            onClick={() => void loadSnapshot(sortBy, false)}
            className="inline-flex h-7 items-center gap-1 rounded-[8px] px-2.5 text-xs font-medium cursor-pointer"
            style={{
              backgroundColor: "var(--mote-surface)",
              border: "1px solid var(--mote-border)",
            }}
          >
            <RefreshCw size={11} />
            重试
          </button>
        </div>
      ) : (
        <>
          <div className="mote-animate-fade flex min-h-0 flex-1 flex-col gap-2 overflow-y-auto p-2.5">
            {/* 1. CPU & RAM 双轨走势 + 分核心负载微柱 */}
            <div
              className="flex flex-col gap-2 rounded-[12px] p-2.5"
              style={{
                backgroundColor: "var(--mote-surface)",
                border: "1px solid var(--mote-border)",
                boxShadow: "var(--mote-shadow-card)",
              }}
            >
              <div className="flex items-baseline justify-between gap-2">
                <div className="flex items-baseline gap-1.5">
                  <span className="text-[10.5px] font-medium" style={{ color: "var(--mote-text-tertiary)" }}>
                    CPU
                  </span>
                  <span
                    className="font-mono text-[14px] font-bold tabular-nums"
                    style={{ color: heatToneColor(snap.latest.cpuPercent) }}
                  >
                    {Math.round(snap.latest.cpuPercent)}%
                  </span>
                  <span className="font-mono text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                    {snap.logicalCores}核
                  </span>
                </div>

                <div
                  className="flex items-baseline gap-1.5"
                  title={
                    commitPct !== null
                      ? `提交内存 ${formatMemGb(snap.latest.commitUsedMb ?? 0)} / ${formatMemGb(snap.latest.commitTotalMb ?? 0)} (${commitPct}%)`
                      : undefined
                  }
                >
                  <span className="text-[10.5px] font-medium" style={{ color: "var(--mote-text-tertiary)" }}>
                    RAM
                  </span>
                  <span
                    className="font-mono text-[14px] font-bold tabular-nums"
                    style={{ color: heatToneColor(snap.latest.memPercent) }}
                  >
                    {Math.round(snap.latest.memPercent)}%
                  </span>
                  <span className="font-mono text-[10px] tabular-nums" style={{ color: "var(--mote-text-tertiary)" }}>
                    {formatMemGb(snap.latest.memUsedMb)}/{formatMemGb(snap.latest.memTotalMb)}
                  </span>
                </div>
              </div>

              <MiniSparkline
                height={56}
                fixedMax={100}
                series={[
                  { id: "mem", values: memSeries, stroke: "#8B5CF6", fillOpacity: 0.14 },
                  { id: "cpu", values: cpuSeries, stroke: "#2563EB", fillOpacity: 0.2 },
                ]}
              />

              {snap.perCoreCpu.length > 0 && (
                <div className="flex flex-col gap-1">
                  <div className="flex items-center justify-between text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                    <span>分核心实时负载</span>
                    <span className="font-mono tabular-nums">
                      {commitPct !== null ? `提交 ${commitPct}% · ` : ""}
                      {snap.totalProcesses} 进程
                    </span>
                  </div>
                  <div
                    data-testid="perf-per-core-bars"
                    className="flex h-[22px] items-end gap-[2px] rounded-[7px] px-1.5 py-1"
                    style={{ backgroundColor: "var(--mote-surface-subtle)" }}
                  >
                    {snap.perCoreCpu.map((pct, idx) => (
                      <div
                        key={idx}
                        title={`核心 #${idx} · ${pct.toFixed(0)}%`}
                        className="flex h-full min-w-[3px] flex-1 items-end rounded-[2px]"
                        style={{ backgroundColor: "var(--mote-border)" }}
                      >
                        <div
                          className="w-full rounded-[2px] transition-all duration-300"
                          style={{
                            height: `${Math.max(10, Math.min(100, pct))}%`,
                            backgroundColor: barHeatColor(pct, "var(--mote-accent)"),
                          }}
                        />
                      </div>
                    ))}
                  </div>
                </div>
              )}
            </div>

            {/* 2. Top 进程智能聚合雷达 */}
            <div
              className="flex flex-col gap-1.5 rounded-[12px] p-2.5"
              style={{
                backgroundColor: "var(--mote-surface)",
                border: "1px solid var(--mote-border)",
                boxShadow: "var(--mote-shadow-card)",
              }}
            >
              <div className="flex items-center justify-between gap-2">
                <span className="text-[11px] font-semibold">Top 进程</span>
                <div
                  className="inline-flex items-center gap-0.5 rounded-[7px] p-[2px]"
                  style={{
                    backgroundColor: "var(--mote-surface-subtle)",
                    border: "1px solid var(--mote-border)",
                  }}
                >
                  {(
                    [
                      { id: "mem" as const, label: "按内存" },
                      { id: "cpu" as const, label: "按 CPU" },
                    ] as const
                  ).map((opt) => {
                    const active = sortBy === opt.id;
                    return (
                      <button
                        key={opt.id}
                        type="button"
                        data-testid={`perf-sort-${opt.id}`}
                        onClick={() => handleSortChange(opt.id)}
                        className="h-[20px] rounded-[5px] px-2 text-[10px] cursor-pointer transition-colors"
                        style={{
                          backgroundColor: active ? "var(--mote-surface)" : "transparent",
                          color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                          fontWeight: active ? 600 : 500,
                        }}
                      >
                        {opt.label}
                      </button>
                    );
                  })}
                </div>
              </div>

              <div className="flex flex-col gap-1">
                {snap.processGroups.length === 0 ? (
                  <div
                    className="rounded-[8px] py-3 text-center text-[11px]"
                    style={{
                      backgroundColor: "var(--mote-surface-subtle)",
                      color: "var(--mote-text-tertiary)",
                    }}
                  >
                    暂无进程采样数据
                  </div>
                ) : (
                  snap.processGroups.slice(0, 8).map((g) => {
                    const expanded = expandedGroup === g.name;
                    const confirmingGroup = confirmKillPid === g.primaryPid;
                    const ratio =
                      sortBy === "cpu"
                        ? Math.min(100, g.cpuPercent)
                        : Math.min(100, (g.memoryMb / maxProcMem) * 100);
                    return (
                      <div
                        key={g.name}
                        data-testid={`perf-proc-${g.displayName}`}
                        className="overflow-hidden rounded-[8px]"
                        style={{ backgroundColor: "var(--mote-surface-subtle)" }}
                      >
                        <div className="relative flex h-[32px] items-center justify-between gap-1.5 px-2">
                          <div
                            className="pointer-events-none absolute bottom-0 left-0 h-[1.5px] transition-all duration-300"
                            style={{
                              width: `${Math.max(4, ratio)}%`,
                              backgroundColor:
                                sortBy === "cpu"
                                  ? barHeatColor(g.cpuPercent, "var(--mote-accent)")
                                  : "#8B5CF6",
                              opacity: 0.72,
                            }}
                          />

                          <button
                            type="button"
                            onClick={() =>
                              setExpandedGroup((cur) => (cur === g.name ? "" : g.name))
                            }
                            className="flex min-w-0 flex-1 items-center gap-1 text-left cursor-pointer"
                            title={g.exePath || g.name}
                          >
                            {g.count > 1 ? (
                              <span style={{ color: "var(--mote-text-tertiary)" }}>
                                {expanded ? <ChevronDown size={11} /> : <ChevronRight size={11} />}
                              </span>
                            ) : (
                              <span className="w-[11px] shrink-0" />
                            )}
                            <span className="truncate text-[11.5px] font-medium">
                              {g.displayName}
                            </span>
                            {g.count > 1 && (
                              <span
                                className="shrink-0 rounded px-1 py-[0.5px] font-mono text-[9.5px] tabular-nums"
                                style={{
                                  backgroundColor: "var(--mote-surface)",
                                  color: "var(--mote-text-tertiary)",
                                }}
                              >
                                ×{g.count}
                              </span>
                            )}
                            {g.protected && (
                              <span
                                title="系统关键保护进程"
                                style={{ color: "var(--mote-text-tertiary)" }}
                              >
                                <Shield size={10} />
                              </span>
                            )}
                          </button>

                          <div className="flex shrink-0 items-center gap-1.5">
                            <span className="font-mono text-[10.5px] font-semibold tabular-nums">
                              {sortBy === "cpu"
                                ? `${g.cpuPercent.toFixed(1)}%`
                                : formatMemMbCompact(g.memoryMb)}
                            </span>

                            {!g.protected && confirmingGroup ? (
                              <div className="flex items-center gap-1">
                                <button
                                  type="button"
                                  data-testid={`perf-confirm-kill-${g.primaryPid}`}
                                  disabled={killingPid === g.primaryPid}
                                  onClick={() => void handleKillPID(g.primaryPid, g.displayName)}
                                  className="h-[20px] rounded px-1.5 text-[10px] font-semibold cursor-pointer"
                                  style={{ backgroundColor: "#DC2626", color: "#FFFFFF" }}
                                >
                                  {killingPid === g.primaryPid ? "..." : "结束"}
                                </button>
                                <button
                                  type="button"
                                  onClick={() => setConfirmKillPid(null)}
                                  className="h-[20px] rounded px-1 text-[10px] cursor-pointer"
                                  style={{ color: "var(--mote-text-secondary)" }}
                                >
                                  取消
                                </button>
                              </div>
                            ) : (
                              <div className="flex items-center gap-0.5">
                                {g.exePath && (
                                  <button
                                    type="button"
                                    title="在资源管理器中定位程序"
                                    onClick={() => void handleRevealExe(g.exePath!)}
                                    className="inline-flex h-5 w-5 items-center justify-center rounded cursor-pointer transition-colors hover:bg-[var(--mote-surface)]"
                                    style={{ color: "var(--mote-text-tertiary)" }}
                                  >
                                    <FolderOpen size={11} />
                                  </button>
                                )}
                                {!g.protected && (
                                  <button
                                    type="button"
                                    data-testid={`perf-kill-${g.primaryPid}`}
                                    title={`结束主进程 ${g.displayName} (PID ${g.primaryPid})`}
                                    onClick={() => setConfirmKillPid(g.primaryPid)}
                                    className="inline-flex h-5 w-5 items-center justify-center rounded cursor-pointer transition-colors hover:bg-[var(--mote-danger-soft)] hover:text-[var(--mote-danger)]"
                                    style={{ color: "var(--mote-text-tertiary)" }}
                                  >
                                    <X size={11.5} />
                                  </button>
                                )}
                              </div>
                            )}
                          </div>
                        </div>

                        {expanded && g.pids.length > 1 && (
                          <div
                            className="flex flex-col gap-0.5 px-2.5 pb-1.5 pt-1"
                            style={{ borderTop: "1px solid var(--mote-border)" }}
                          >
                            {g.pids.slice(0, 5).map((sub) => (
                              <div
                                key={sub.pid}
                                className="flex h-[22px] items-center justify-between gap-2 text-[10px]"
                              >
                                <span
                                  className="font-mono tabular-nums"
                                  style={{ color: "var(--mote-text-tertiary)" }}
                                >
                                  PID {sub.pid}
                                </span>
                                <div className="flex items-center gap-2">
                                  <span className="font-mono tabular-nums" style={{ color: "var(--mote-text-secondary)" }}>
                                    {sub.cpuPercent.toFixed(1)}% · {formatMemMbCompact(sub.memoryMb)}
                                  </span>
                                  {!g.protected && (
                                    <button
                                      type="button"
                                      onClick={() => void handleKillPID(sub.pid, g.displayName)}
                                      title={`结束 PID ${sub.pid}`}
                                      className="inline-flex h-4 w-4 items-center justify-center rounded cursor-pointer hover:bg-[var(--mote-danger-soft)] hover:text-[var(--mote-danger)]"
                                      style={{ color: "var(--mote-text-tertiary)" }}
                                    >
                                      <X size={10} />
                                    </button>
                                  )}
                                </div>
                              </div>
                            ))}
                          </div>
                        )}
                      </div>
                    );
                  })
                )}
              </div>
            </div>

            {/* 3. 本地磁盘余量微条 */}
            {snap.disks.length > 0 && (
              <div
                data-testid="perf-disk-strip"
                className="grid gap-1.5"
                style={{
                  gridTemplateColumns:
                    snap.disks.length === 1 ? "1fr" : "repeat(auto-fill, minmax(140px, 1fr))",
                }}
              >
                {snap.disks.slice(0, 4).map((d) => {
                  const warnCol =
                    d.usedPercent >= 92
                      ? "#DC2626"
                      : d.usedPercent >= 85
                        ? "#D97706"
                        : "var(--mote-accent)";
                  return (
                    <button
                      key={d.drive}
                      type="button"
                      data-testid={`perf-disk-${d.drive.replace(":", "")}`}
                      title={`打开 ${d.drive}\\ (${d.label || "本地磁盘"}) · 已用 ${d.usedGb} / ${d.totalGb} GB`}
                      onClick={() =>
                        void env.backend.call("systools.openDrive", { drive: d.drive }).catch(() => {})
                      }
                      className="mote-focus-ring flex flex-col gap-1 rounded-[10px] px-2.5 py-1.5 text-left cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
                      style={{
                        backgroundColor: "var(--mote-surface)",
                        border: "1px solid var(--mote-border)",
                      }}
                    >
                      <div className="flex items-center justify-between gap-1 text-[10.5px]">
                        <span className="inline-flex items-center gap-1 font-semibold">
                          <HardDrive size={11} style={{ color: warnCol }} />
                          <span>{d.drive}</span>
                        </span>
                        <span
                          className="font-mono text-[10px] tabular-nums"
                          style={{ color: "var(--mote-text-secondary)" }}
                        >
                          剩 {d.freeGb.toFixed(0)}G
                        </span>
                      </div>
                      <div
                        className="h-[3px] w-full overflow-hidden rounded-full"
                        style={{ backgroundColor: "var(--mote-surface-subtle)" }}
                      >
                        <div
                          className="h-full rounded-full"
                          style={{
                            width: `${Math.min(100, d.usedPercent)}%`,
                            backgroundColor: warnCol,
                          }}
                        />
                      </div>
                    </button>
                  );
                })}
              </div>
            )}
          </div>

          {/* 固定底栏：Windows 显示一键内存瘦身 / 解除占用 / 任务管理器；macOS/Linux 仅展示系统监视器 */}
          {(() => {
            const ua = typeof navigator !== "undefined" ? navigator.userAgent : "";
            const isMac = /Mac|Darwin/i.test(ua);
            const isLinux = /Linux/i.test(ua) && !/Android/i.test(ua);
            const isUnixDesktop = isMac || isLinux;
            const monitorLabel = isMac ? "活动监视器" : isLinux ? "系统监视器" : "任务管理器";
            return (
              <div
                className={`grid h-[42px] shrink-0 ${isUnixDesktop ? "grid-cols-1" : "grid-cols-3"} gap-1.5 px-2.5 py-1.5`}
                style={{
                  backgroundColor: "var(--mote-surface)",
                  borderTop: "1px solid var(--mote-border)",
                }}
              >
                {!isUnixDesktop && (
                  <button
                    type="button"
                    data-testid="perf-action-trim-memory"
                    disabled={trimBusy}
                    onClick={() => void handleTrimMemory()}
                    className="mote-focus-ring inline-flex items-center justify-center gap-1 rounded-[8px] text-[11px] font-semibold cursor-pointer transition-opacity hover:opacity-90"
                    style={{
                      backgroundColor: "var(--mote-accent-soft)",
                      border: "1px solid var(--mote-accent-ring, var(--mote-accent))",
                      color: "var(--mote-accent)",
                    }}
                  >
                    {trimBusy ? <Loader2 size={11.5} className="animate-spin" /> : <Sparkles size={11.5} />}
                    <span>内存瘦身</span>
                  </button>
                )}
                {!isUnixDesktop && (
                  <button
                    type="button"
                    data-testid="perf-action-unlocker"
                    onClick={() =>
                      void env.backend.call("systools.openUnlockerWindow", { targetPath: "" }).catch(() => {})
                    }
                    className="mote-focus-ring inline-flex items-center justify-center gap-1 rounded-[8px] text-[11px] font-medium cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
                    style={{
                      border: "1px solid var(--mote-border)",
                      color: "var(--mote-text-primary)",
                    }}
                  >
                    <Unlock size={11.5} />
                    <span>解除占用</span>
                  </button>
                )}
                <button
                  type="button"
                  data-testid="perf-action-taskmgr"
                  onClick={() =>
                    void env.backend.call("systools.openTaskManager", {}).catch(() => {})
                  }
                  className="mote-focus-ring inline-flex items-center justify-center gap-1 rounded-[8px] text-[11px] font-medium cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
                  style={{
                    border: "1px solid var(--mote-border)",
                    color: "var(--mote-text-primary)",
                  }}
                >
                  <Activity size={11.5} />
                  <span>{monitorLabel}</span>
                </button>
              </div>
            );
          })()}
          <PopoverFloatingNotice
            notice={notice}
            onDismiss={() => setNotice(null)}
            testId="perf-popover-notice"
          />
        </>
      )}
    </div>
  );
};
