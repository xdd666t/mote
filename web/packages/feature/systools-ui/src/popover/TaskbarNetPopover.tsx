import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  Activity,
  ArrowDown,
  ArrowUp,
  Cable,
  Check,
  Copy,
  Gauge,
  Loader2,
  Network,
  RefreshCw,
  ShieldCheck,
  Wifi,
  Zap,
} from "lucide-react";
import { useAppEnvironment, useTraceState, useTraceString } from "@mote/app-desktop-ipc";
import { MoteBadge, MoteSwitch } from "@mote/core-design-system";
import { SysToolsTraceKeys } from "../generated/traceKeys";
import type {
  LatencyProbeReport,
  NetworkRadarSnapshot,
  RadarPortEntry,
  SystemMetricsSample,
  TaskbarMonitorConfig,
  TaskbarSpeedUnit,
} from "../types";
import { formatFileSize, formatSpeed } from "../formatters";
import { MiniSparkline } from "./MiniSparkline";
import { NetRadarTabsCard, type NetTabId } from "./NetRadarTabsCard";
import {
  PopoverFloatingNotice,
  PopoverPureHeader,
  SysToolsPopoverSkeleton,
  type PopoverNoticeState,
} from "./PopoverChrome";

const MAX_HISTORY_POINTS = 60;

// Stale-While-Revalidate 模块级快照缓存：在三浮窗间高频切换时首帧直出真实数据，零骨架屏闪烁
let cachedNetSnap: NetworkRadarSnapshot | null = null;
let cachedNetCfg: TaskbarMonitorConfig | null = null;

function latencyToneColor(ok: boolean, ms: number): string {
  if (!ok || ms < 0) return "#DC2626";
  if (ms >= 180) return "#DC2626";
  if (ms >= 70) return "#D97706";
  return "#059669";
}

const normalizeNetTab = (raw: string): NetTabId =>
  raw === "ports" || raw === "hosts" ? raw : "conns";

export const TaskbarNetPopover: React.FC = () => {
  const env = useAppEnvironment();
  const [snap, setSnap] = useState<NetworkRadarSnapshot | null>(() => cachedNetSnap);
  const [taskbarCfg, setTaskbarCfg] = useState<TaskbarMonitorConfig | null>(() => cachedNetCfg);
  const [loading, setLoading] = useState(() => cachedNetSnap === null);
  const [refreshing, setRefreshing] = useState(false);
  const [activeTab, setActiveTab] = useTraceState<NetTabId>(
    SysToolsTraceKeys.systoolsNetActiveTab,
    normalizeNetTab,
  );
  const [portQuery, setPortQuery] = useTraceString(SysToolsTraceKeys.systoolsNetPortQuery);
  const [confirmKillPid, setConfirmKillPid] = useState<number | null>(null);
  const [killingPid, setKillingPid] = useState<number | null>(null);
  const [copiedIp, setCopiedIp] = useState(false);
  const [proxyBusy, setProxyBusy] = useState(false);
  const [dnsBusy, setDnsBusy] = useState(false);
  const [probeBusy, setProbeBusy] = useState(false);
  const [probeReport, setProbeReport] = useState<LatencyProbeReport | null>(null);
  const [hostsBusyId, setHostsBusyId] = useState<string | null>(null);
  const [notice, setNotice] = useState<PopoverNoticeState | null>(null);
  const noticeTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  const showNotice = useCallback((text: string, tone: "ok" | "err" = "ok") => {
    if (noticeTimerRef.current) clearTimeout(noticeTimerRef.current);
    setNotice({ text, tone });
    noticeTimerRef.current = setTimeout(() => setNotice(null), 3200);
  }, []);

  const loadSnapshot = useCallback(
    async (silent = false) => {
      if (!silent) setRefreshing(true);
      try {
        const [radarRaw, statusRaw] = await Promise.all([
          env.backend.call("systools.netRadar", {}),
          env.backend.call("systools.taskbarStatus", {}),
        ]);
        const nextRadar = radarRaw as unknown as NetworkRadarSnapshot;
        if (nextRadar && typeof nextRadar === "object") {
          cachedNetSnap = nextRadar;
          setSnap(nextRadar);
        }
        const stObj = statusRaw as { state?: { config?: TaskbarMonitorConfig } } | null;
        if (stObj?.state?.config) {
          cachedNetCfg = stObj.state.config;
          setTaskbarCfg(stObj.state.config);
        }
      } catch (err) {
        if (!silent) {
          showNotice(err instanceof Error ? err.message : "加载网络信息失败", "err");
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
    void loadSnapshot(cachedNetSnap !== null);
    const pollTimer = setInterval(() => {
      if (!popoverVisible || (typeof document !== "undefined" && document.hidden)) return;
      void loadSnapshot(true);
    }, 4000);
    const unsubVis = env.backend.subscribe("host.popoverVisibility", (payload) => {
      const next = Boolean((payload as { visible?: unknown } | null)?.visible);
      const wasHidden = !popoverVisible;
      popoverVisible = next;
      if (next && wasHidden) {
        void loadSnapshot(true);
      }
    });
    const onDocVis = () => {
      if (typeof document !== "undefined" && !document.hidden && popoverVisible) {
        void loadSnapshot(true);
      }
    };
    if (typeof document !== "undefined") {
      document.addEventListener("visibilitychange", onDocVis);
    }
    const unsubMetrics = env.backend.subscribe("systools.metrics", (raw) => {
      if (!popoverVisible) return;
      const sample = raw as unknown as SystemMetricsSample;
      if (!sample || typeof sample.downloadBps !== "number") return;
      setSnap((prev) => {
        if (!prev) return prev;
        const nextHist = [...prev.history, sample].slice(-MAX_HISTORY_POINTS);
        const peakUp = Math.max(prev.peakUpBps, sample.uploadBps);
        const peakDown = Math.max(prev.peakDownBps, sample.downloadBps);
        const updated: NetworkRadarSnapshot = {
          ...prev,
          latest: sample,
          history: nextHist,
          sessionRxBytes: sample.sessionRxBytes ?? prev.sessionRxBytes,
          sessionTxBytes: sample.sessionTxBytes ?? prev.sessionTxBytes,
          peakUpBps: peakUp,
          peakDownBps: peakDown,
        };
        cachedNetSnap = updated;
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

  const unit: TaskbarSpeedUnit = snap?.unit === "bits" ? "bits" : "bytes";
  const upSeries = useMemo(() => (snap?.history ?? []).map((s) => s.uploadBps), [snap?.history]);
  const downSeries = useMemo(() => (snap?.history ?? []).map((s) => s.downloadBps), [snap?.history]);

  const filteredPorts = useMemo<RadarPortEntry[]>(() => {
    const list = snap?.listeningPorts ?? [];
    const q = portQuery.trim().toLowerCase();
    if (!q) return list.slice(0, 18);
    return list
      .filter(
        (p) =>
          String(p.port).includes(q) ||
          String(p.pid).includes(q) ||
          p.processName.toLowerCase().includes(q),
      )
      .slice(0, 18);
  }, [snap?.listeningPorts, portQuery]);

  const updateTaskbarConfigPatch = async (patch: Partial<TaskbarMonitorConfig>) => {
    if (!taskbarCfg) return;
    const nextCfg: TaskbarMonitorConfig = { ...taskbarCfg, ...patch };
    setTaskbarCfg(nextCfg);
    setSnap((prev) =>
      prev
        ? {
            ...prev,
            unit: nextCfg.unit,
            adapterName: nextCfg.adapterName,
          }
        : prev,
    );
    try {
      await env.backend.call("systools.setTaskbarConfig", nextCfg as unknown as Record<string, unknown>);
      void loadSnapshot(true);
    } catch (err) {
      showNotice(err instanceof Error ? err.message : "保存监控条设置失败", "err");
    }
  };

  const handleCopyIP = async () => {
    const ip = snap?.activeAdapter?.ipv4;
    if (!ip) return;
    try {
      await env.backend.call("host.writeClipboard", { text: ip });
    } catch {
      try {
        await navigator.clipboard.writeText(ip);
      } catch {
        // 忽略剪贴板降级异常
      }
    }
    setCopiedIp(true);
    setTimeout(() => setCopiedIp(false), 1500);
  };

  const handleToggleProxy = async (enabled: boolean) => {
    setProxyBusy(true);
    try {
      const nextProxy = (await env.backend.call("systools.setSystemProxy", {
        enabled,
      })) as unknown as NetworkRadarSnapshot["proxy"];
      setSnap((prev) => (prev ? { ...prev, proxy: nextProxy } : prev));
      showNotice(enabled ? "已开启 Windows 系统代理" : "已关闭 Windows 系统代理");
    } catch (err) {
      showNotice(err instanceof Error ? err.message : "切换系统代理失败", "err");
    } finally {
      setProxyBusy(false);
    }
  };

  const handleFlushDNS = async () => {
    setDnsBusy(true);
    try {
      await env.backend.call("systools.flushDNS", {});
      showNotice("DNS 缓存已刷新");
    } catch (err) {
      showNotice(err instanceof Error ? err.message : "刷新 DNS 失败", "err");
    } finally {
      setDnsBusy(false);
    }
  };

  const handleProbeLatency = async () => {
    setProbeBusy(true);
    try {
      const report = (await env.backend.call("systools.probeLatency", {})) as unknown as LatencyProbeReport;
      setProbeReport(report);
    } catch (err) {
      showNotice(err instanceof Error ? err.message : "延迟测速失败", "err");
    } finally {
      setProbeBusy(false);
    }
  };

  const handleKillPortProcess = async (pid: number) => {
    setKillingPid(pid);
    try {
      await env.backend.call("systools.killProcess", { pid });
      setConfirmKillPid(null);
      showNotice(`已安全结束进程 PID ${pid}`);
      void loadSnapshot(true);
    } catch (err) {
      showNotice(err instanceof Error ? err.message : "结束进程失败", "err");
    } finally {
      setKillingPid(null);
    }
  };

  const handleToggleHosts = async (id: string, enabled: boolean) => {
    setHostsBusyId(id);
    try {
      await env.backend.call("systools.toggleHostsProfile", { id, enabled });
      showNotice(enabled ? "Hosts 方案已启用并写入" : "Hosts 方案已关闭并写入");
      void loadSnapshot(true);
    } catch (err) {
      showNotice(err instanceof Error ? err.message : "应用 Hosts 方案失败", "err");
    } finally {
      setHostsBusyId(null);
    }
  };

  const proxyBadge = useMemo(() => {
    if (!snap) return null;
    if (snap.proxy.activeTunName) {
      return <MoteBadge tone="accent">TUN</MoteBadge>;
    }
    if (snap.proxy.enabled) {
      return <MoteBadge tone="warning">代理</MoteBadge>;
    }
    return <MoteBadge tone="success">直连</MoteBadge>;
  }, [snap]);

  const peakMax = Math.max(snap?.peakDownBps ?? 0, snap?.peakUpBps ?? 0);

  return (
    <div
      data-testid="taskbar-net-popover"
      className="relative flex h-screen w-screen flex-col overflow-hidden select-none"
      style={{
        backgroundColor: "var(--mote-app-bg)",
        color: "var(--mote-text-primary)",
        border: "1px solid var(--mote-border)",
      }}
    >
      <PopoverPureHeader
        testId="net-popover-header"
        icon={<Activity size={13.5} />}
        title="网络雷达"
        badge={proxyBadge}
        refreshing={refreshing}
        onRefresh={() => void loadSnapshot(false)}
        onOpenMainWindow={() => {
          const targetTool =
            activeTab === "ports" ? "ports" : activeTab === "hosts" ? "hosts" : "taskbar-monitor";
          void env.backend.call("systools.openMainTool", { tool: targetTool }).catch(() => {});
        }}
        onClose={() => window.close()}
      />

      {loading && !snap ? (
        <SysToolsPopoverSkeleton />
      ) : !snap ? (
        <div className="flex min-h-0 flex-1 flex-col items-center justify-center gap-2 p-5 text-center">
          <p className="text-xs" style={{ color: "var(--mote-text-secondary)" }}>
            未能读取实时网络状态
          </p>
          <button
            type="button"
            onClick={() => void loadSnapshot(false)}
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
            {/* 1. 双轨实时波形 + 网卡与单位快切 */}
            <div
              className="flex flex-col gap-2 rounded-[12px] p-2.5"
              style={{
                backgroundColor: "var(--mote-surface)",
                border: "1px solid var(--mote-border)",
                boxShadow: "var(--mote-shadow-card)",
              }}
            >
              <div className="flex items-center justify-between gap-2">
                <div className="flex items-center gap-3">
                  <div className="flex items-center gap-1">
                    <ArrowUp size={12.5} style={{ color: "#5B6EE1" }} />
                    <span className="font-mono text-[13px] font-semibold tabular-nums">
                      {formatSpeed(snap.latest.uploadBps, unit)}
                    </span>
                  </div>
                  <div className="flex items-center gap-1">
                    <ArrowDown size={12.5} style={{ color: "#0D946A" }} />
                    <span className="font-mono text-[13px] font-semibold tabular-nums">
                      {formatSpeed(snap.latest.downloadBps, unit)}
                    </span>
                  </div>
                </div>

                <button
                  type="button"
                  data-testid="net-unit-toggle"
                  title="切换速率单位 (B/s ↔ bps)"
                  onClick={() =>
                    void updateTaskbarConfigPatch({
                      unit: unit === "bytes" ? "bits" : "bytes",
                    })
                  }
                  className="mote-focus-ring inline-flex h-[22px] items-center rounded-[6px] px-1.5 font-mono text-[10px] font-medium cursor-pointer transition-colors hover:opacity-85"
                  style={{
                    backgroundColor: "var(--mote-surface-subtle)",
                    border: "1px solid var(--mote-border)",
                    color: "var(--mote-text-secondary)",
                  }}
                >
                  {unit === "bytes" ? "B/s" : "bps"}
                </button>
              </div>

              <MiniSparkline
                height={62}
                maxFloor={1024}
                maxLabel={peakMax > 0 ? `峰值 ${formatSpeed(peakMax, unit)}` : undefined}
                series={[
                  { id: "down", values: downSeries, stroke: "#0D946A", fillOpacity: 0.2 },
                  { id: "up", values: upSeries, stroke: "#5B6EE1", fillOpacity: 0.14 },
                ]}
              />

              <div className="flex items-center justify-between gap-2 text-[10.5px]">
                <span
                  className="truncate font-mono tabular-nums"
                  style={{ color: "var(--mote-text-tertiary)" }}
                  title="本次 Mote 运行会话累计流量"
                >
                  ↑ {formatFileSize(snap.sessionTxBytes)} · ↓ {formatFileSize(snap.sessionRxBytes)}
                </span>

                <select
                  aria-label="选择监听网卡"
                  data-testid="net-adapter-select"
                  value={snap.adapterName}
                  onChange={(e) => void updateTaskbarConfigPatch({ adapterName: e.target.value })}
                  className="mote-focus-ring h-[22px] max-w-[138px] truncate rounded-[6px] px-1.5 text-[10.5px] cursor-pointer outline-none"
                  style={{
                    backgroundColor: "var(--mote-surface-subtle)",
                    border: "1px solid var(--mote-border)",
                    color: "var(--mote-text-primary)",
                  }}
                >
                  <option value="">自动聚合网卡</option>
                  {snap.adapters.map((a) => (
                    <option key={a.name} value={a.name}>
                      {a.name}
                      {a.speedMbps > 0 ? ` (${a.speedMbps}M)` : ""}
                    </option>
                  ))}
                </select>
              </div>
            </div>

            {/* 2. 本机网络身份 + 系统代理开关 + 按需延迟探针 */}
            <div
              className="flex flex-col gap-1.5 rounded-[12px] p-2.5"
              style={{
                backgroundColor: "var(--mote-surface)",
                border: "1px solid var(--mote-border)",
                boxShadow: "var(--mote-shadow-card)",
              }}
            >
              <div className="flex items-center justify-between gap-2">
                <div className="flex min-w-0 items-center gap-1.5">
                  <span style={{ color: "var(--mote-text-tertiary)" }}>
                    {snap.activeAdapter.isWireless ? <Wifi size={12.5} /> : <Cable size={12.5} />}
                  </span>
                  <span className="truncate text-[11.5px] font-medium">
                    {snap.activeAdapter.name || "默认网卡"}
                  </span>
                  {snap.activeAdapter.speedMbps > 0 && (
                    <span
                      className="shrink-0 font-mono text-[10px] tabular-nums"
                      style={{ color: "var(--mote-text-tertiary)" }}
                    >
                      {snap.activeAdapter.speedMbps >= 1000
                        ? `${(snap.activeAdapter.speedMbps / 1000).toFixed(1)}G`
                        : `${snap.activeAdapter.speedMbps}M`}
                    </span>
                  )}
                </div>

                {snap.activeAdapter.ipv4 ? (
                  <button
                    type="button"
                    data-testid="net-copy-ip"
                    onClick={() => void handleCopyIP()}
                    title="点击复制局域网 IPv4 地址"
                    className="mote-focus-ring inline-flex h-[22px] shrink-0 items-center gap-1 rounded-[6px] px-1.5 font-mono text-[10.5px] tabular-nums cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
                    style={{
                      color: copiedIp ? "#059669" : "var(--mote-text-secondary)",
                      border: "1px solid var(--mote-border)",
                    }}
                  >
                    <span>{snap.activeAdapter.ipv4}</span>
                    {copiedIp ? <Check size={10.5} /> : <Copy size={10} />}
                  </button>
                ) : (
                  <span className="font-mono text-[10.5px]" style={{ color: "var(--mote-text-tertiary)" }}>
                    无 IPv4
                  </span>
                )}
              </div>

              <div
                className="flex items-center justify-between gap-2 pt-1"
                style={{ borderTop: "1px solid var(--mote-border)" }}
              >
                <div className="flex min-w-0 items-center gap-1.5 text-[11px]">
                  <ShieldCheck
                    size={12.5}
                    style={{
                      color:
                        snap.proxy.enabled || snap.proxy.activeTunName
                          ? "var(--mote-accent)"
                          : "var(--mote-text-tertiary)",
                    }}
                  />
                  <span className="truncate" style={{ color: "var(--mote-text-secondary)" }}>
                    {snap.proxy.enabled && snap.proxy.server
                      ? `代理 ${snap.proxy.server}`
                      : snap.proxy.activeTunName
                        ? `TUN 接管 · ${snap.proxy.activeTunName}`
                        : snap.proxy.server
                          ? `代理已停 (${snap.proxy.server})`
                          : "系统代理未配置"}
                  </span>
                </div>

                {snap.proxy.canToggle && (
                  <MoteSwitch
                    checked={snap.proxy.enabled}
                    disabled={proxyBusy}
                    onChange={(v) => void handleToggleProxy(v)}
                    ariaLabel="切换 Windows 系统代理"
                  />
                )}
              </div>

              {probeReport && probeReport.items.length > 0 && (
                <div
                  data-testid="net-latency-strip"
                  className="grid grid-cols-3 gap-1.5 pt-1.5"
                  style={{ borderTop: "1px solid var(--mote-border)" }}
                >
                  {probeReport.items.map((item) => (
                    <div
                      key={item.id}
                      title={item.target}
                      className="flex flex-col items-center rounded-[7px] px-1.5 py-1"
                      style={{ backgroundColor: "var(--mote-surface-subtle)" }}
                    >
                      <span className="text-[9.5px]" style={{ color: "var(--mote-text-tertiary)" }}>
                        {item.label}
                      </span>
                      <span
                        className="font-mono text-[11px] font-semibold tabular-nums"
                        style={{ color: latencyToneColor(item.ok, item.latencyMs) }}
                      >
                        {item.ok ? `${item.latencyMs}ms` : item.error || "超时"}
                      </span>
                    </div>
                  ))}
                </div>
              )}
            </div>

            {/* 3. 活跃外连 / 监听端口 / Hosts 快切 */}
            <NetRadarTabsCard
              activeTab={activeTab}
              onChangeTab={(tab) => {
                setActiveTab(tab);
                setConfirmKillPid(null);
              }}
              activeConns={snap.activeConns}
              totalListeningPorts={snap.listeningPorts.length}
              filteredPorts={filteredPorts}
              portQuery={portQuery}
              onPortQueryChange={setPortQuery}
              confirmKillPid={confirmKillPid}
              killingPid={killingPid}
              onRequestKillPid={setConfirmKillPid}
              onConfirmKillPid={(pid) => void handleKillPortProcess(pid)}
              hostsProfiles={snap.hostsProfiles}
              hostsBusyId={hostsBusyId}
              onToggleHosts={(id, enabled) => void handleToggleHosts(id, enabled)}
            />
          </div>

          {/* 固定底栏：高频极客快操作 */}
          <div
            className="grid h-[42px] shrink-0 grid-cols-3 gap-1.5 px-2.5 py-1.5"
            style={{
              backgroundColor: "var(--mote-surface)",
              borderTop: "1px solid var(--mote-border)",
            }}
          >
            <button
              type="button"
              data-testid="net-action-flush-dns"
              disabled={dnsBusy}
              onClick={() => void handleFlushDNS()}
              className="mote-focus-ring inline-flex items-center justify-center gap-1 rounded-[8px] text-[11px] font-medium cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
              style={{
                border: "1px solid var(--mote-border)",
                color: "var(--mote-text-primary)",
              }}
            >
              {dnsBusy ? <Loader2 size={11.5} className="animate-spin" /> : <Zap size={11.5} />}
              <span>刷 DNS</span>
            </button>
            <button
              type="button"
              data-testid="net-action-probe-latency"
              disabled={probeBusy}
              onClick={() => void handleProbeLatency()}
              className="mote-focus-ring inline-flex items-center justify-center gap-1 rounded-[8px] text-[11px] font-medium cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
              style={{
                border: "1px solid var(--mote-border)",
                color: "var(--mote-text-primary)",
              }}
            >
              {probeBusy ? <Loader2 size={11.5} className="animate-spin" /> : <Gauge size={11.5} />}
              <span>测延迟</span>
            </button>
            <button
              type="button"
              data-testid="net-action-open-ports"
              onClick={() =>
                void env.backend.call("systools.openMainTool", { tool: "ports" }).catch(() => {})
              }
              className="mote-focus-ring inline-flex items-center justify-center gap-1 rounded-[8px] text-[11px] font-medium cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
              style={{
                border: "1px solid var(--mote-border)",
                color: "var(--mote-text-primary)",
              }}
            >
              <Network size={11.5} />
              <span>端口管理</span>
            </button>
          </div>
          <PopoverFloatingNotice
            notice={notice}
            onDismiss={() => setNotice(null)}
            testId="net-popover-notice"
          />
        </>
      )}
    </div>
  );
};
