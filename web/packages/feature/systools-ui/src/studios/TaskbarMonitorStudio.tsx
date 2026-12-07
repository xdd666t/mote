import React, { useCallback, useEffect, useRef, useState } from "react";
import {
  Activity,
  ArrowDown,
  ArrowUp,
  Check,
  Cpu,
  Gauge,
  HardDrive,
  Layers,
  Lock,
  MonitorOff,
  MousePointerClick,
  RotateCcw,
  Sparkles,
  Wifi,
} from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import {
  MoteBadge,
  MoteButton,
  MoteCard,
  MoteFilterPills,
  MoteSelect,
  MoteSwitch,
  showMoteToast,
} from "@mote/core-design-system";
import { formatMemGb, formatSpeed } from "../formatters";
import {
  DEFAULT_TASKBAR_CONFIG,
  type NetworkAdapterInfo,
  type SystemMetricsSample,
  type TaskbarAIQuotaSnapshot,
  type TaskbarAiQuotaMode,
  type TaskbarMonitorConfig,
  type TaskbarMonitorDock,
  type TaskbarMonitorSnapshot,
  type TaskbarMonitorState,
  type TaskbarMonitorStyle,
  type TaskbarMonitorSurface,
  type TaskbarMonitorTheme,
  type TaskbarSpeedUnit,
} from "../types";
import {
  TaskbarPreviewStage,
  ThroughputSparkline,
  type PreviewBackdropTone,
} from "./TaskbarPreviewStage";

const EMPTY_SAMPLE: SystemMetricsSample = {
  uploadBps: 0,
  downloadBps: 0,
  cpuPercent: 0,
  memPercent: 0,
  memUsedMb: 0,
  memTotalMb: 0,
  adapterName: "自动聚合",
  timestampMs: 0,
};

const EMPTY_QUOTA: TaskbarAIQuotaSnapshot = {
  platforms: [],
  updatedAt: 0,
};

const QUICK_PRESETS: readonly {
  readonly id: TaskbarMonitorStyle;
  readonly title: string;
  readonly desc: string;
  readonly patch: Partial<TaskbarMonitorConfig>;
}[] = [
  {
    id: "trio",
    title: "全能融合（推荐）",
    desc: "网速 + 极简 CPU/内存 + AI 额度微圆环",
    patch: { style: "trio", surface: "seamless", showNet: true, showCpuRam: true, showAiQuota: true },
  },
  {
    id: "capsule",
    title: "通透玻璃网速",
    desc: "低透明度微玻璃双行网速",
    patch: { style: "capsule", surface: "glass", showNet: true, showCpuRam: false, showAiQuota: false },
  },
  {
    id: "minimal",
    title: "极简纯网速",
    desc: "零底板紧凑双行网速，最小宽度",
    patch: { style: "minimal", surface: "seamless", showNet: true, showCpuRam: false, showAiQuota: false },
  },
];

const DEFAULT_AI_PLATFORM_FALLBACK: readonly { readonly id: string; readonly label: string }[] = [];

export const TaskbarMonitorStudio: React.FC = () => {
  const env = useAppEnvironment();
  const [state, setState] = useState<TaskbarMonitorState>({
    config: DEFAULT_TASKBAR_CONFIG,
    visible: false,
    supported: true,
    systemLightTheme: true,
    hiddenByFullscreen: false,
  });
  const [latest, setLatest] = useState<SystemMetricsSample>(EMPTY_SAMPLE);
  const [history, setHistory] = useState<SystemMetricsSample[]>([]);
  const [adapters, setAdapters] = useState<NetworkAdapterInfo[]>([]);
  const [aiQuota, setAiQuota] = useState<TaskbarAIQuotaSnapshot>(EMPTY_QUOTA);
  const [backdrop, setBackdrop] = useState<PreviewBackdropTone>("cool");
  const [saving, setSaving] = useState(false);
  const configRef = useRef<TaskbarMonitorConfig>(DEFAULT_TASKBAR_CONFIG);
  const saveSeqRef = useRef(0);
  const debounceTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  configRef.current = state.config;

  useEffect(() => {
    let active = true;
    void env.backend
      .call("systools.taskbarStatus", {})
      .then((raw) => {
        if (!active) return;
        const snap = raw as unknown as TaskbarMonitorSnapshot;
        if (snap?.state) {
          setState(snap.state);
          setBackdrop(snap.state.systemLightTheme ? "cool" : "dark");
        }
        if (snap?.latest) setLatest(snap.latest);
        if (Array.isArray(snap?.history)) setHistory(snap.history);
        if (Array.isArray(snap?.adapters)) setAdapters(snap.adapters);
        if (snap?.aiQuota && Array.isArray(snap.aiQuota.platforms)) {
          setAiQuota(snap.aiQuota);
        }
      })
      .catch(() => {});

    const unsubMetrics = env.backend.subscribe("systools.metrics", (raw) => {
      const sample = raw as unknown as SystemMetricsSample;
      if (!sample || typeof sample.timestampMs !== "number") return;
      setLatest(sample);
      setHistory((prev) => {
        const next = [...prev, sample];
        return next.length > 60 ? next.slice(next.length - 60) : next;
      });
    });

    const unsubState = env.backend.subscribe("systools.taskbarState", (raw) => {
      const st = raw as unknown as TaskbarMonitorState;
      if (st?.config) setState(st);
    });

    const unsubQuota = env.backend.subscribe("systools.taskbarQuota", (raw) => {
      const q = raw as unknown as TaskbarAIQuotaSnapshot;
      if (q && Array.isArray(q.platforms)) setAiQuota(q);
    });

    return () => {
      active = false;
      if (debounceTimerRef.current) {
        clearTimeout(debounceTimerRef.current);
        debounceTimerRef.current = null;
      }
      unsubMetrics();
      unsubState();
      unsubQuota();
    };
  }, [env]);

  const applyPatch = useCallback(
    async (patch: Partial<TaskbarMonitorConfig>, toastMsg?: string) => {
      if (debounceTimerRef.current) {
        clearTimeout(debounceTimerRef.current);
        debounceTimerRef.current = null;
      }
      const nextCfg: TaskbarMonitorConfig = { ...configRef.current, ...patch };
      configRef.current = nextCfg;
      const seq = ++saveSeqRef.current;
      setState((prev) => ({ ...prev, config: nextCfg }));
      setSaving(true);
      try {
        const res = (await env.backend.call(
          "systools.setTaskbarConfig",
          nextCfg as unknown as Record<string, unknown>,
        )) as unknown as TaskbarMonitorState;
        if (seq === saveSeqRef.current && res?.config) {
          configRef.current = res.config;
          setState(res);
        }
        if (toastMsg) showMoteToast(toastMsg);
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "保存任务栏配置失败");
      } finally {
        if (seq === saveSeqRef.current) {
          setSaving(false);
        }
      }
    },
    [env],
  );

  const schedulePatch = useCallback(
    (patch: Partial<TaskbarMonitorConfig>) => {
      const nextCfg: TaskbarMonitorConfig = { ...configRef.current, ...patch };
      configRef.current = nextCfg;
      setState((prev) => ({ ...prev, config: nextCfg }));
      if (debounceTimerRef.current) {
        clearTimeout(debounceTimerRef.current);
      }
      debounceTimerRef.current = setTimeout(() => {
        debounceTimerRef.current = null;
        void applyPatch({});
      }, 120);
    },
    [applyPatch],
  );

  const cfg = state.config;
  const showNet = cfg.showNet ?? true;
  const showCpuRam = cfg.showCpuRam ?? cfg.style === "trio";
  const showAiQuota = cfg.showAiQuota ?? cfg.style === "trio";
  const surface: TaskbarMonitorSurface = cfg.surface ?? (cfg.style === "capsule" ? "glass" : "seamless");
  const aiQuotaMode: TaskbarAiQuotaMode = cfg.aiQuotaMode ?? "compact";
  const pinnedPlatforms = cfg.aiPlatforms ?? [];

  const toggleModule = (key: "showNet" | "showCpuRam" | "showAiQuota") => {
    const next = { showNet, showCpuRam, showAiQuota, [key]: !({ showNet, showCpuRam, showAiQuota }[key]) };
    if (!next.showNet && !next.showCpuRam && !next.showAiQuota) {
      showMoteToast("请至少保留一个任务栏显示模块");
      return;
    }
    void applyPatch(next);
  };

  const togglePinnedPlatform = (platformId: string) => {
    if (pinnedPlatforms.includes(platformId)) {
      void applyPatch({ aiPlatforms: pinnedPlatforms.filter((p) => p !== platformId) });
      return;
    }
    if (pinnedPlatforms.length >= 2) {
      showMoteToast("任务栏最多同时固定 2 个 AI 平台（超出可通过鼠标滚轮切换）");
      return;
    }
    void applyPatch({ aiPlatforms: [...pinnedPlatforms, platformId] });
  };

  const cpuPct = Math.round(latest.cpuPercent || 0);
  const memPct = Math.round(latest.memPercent || 0);
  const availablePlatformSet = new Set(aiQuota.platforms.map((p) => p.platform));
  const platformOptions = React.useMemo(() => {
    const map = new Map<string, string>();
    for (const item of aiQuota.catalog ?? []) {
      map.set(item.platform, item.displayName || item.shortName || item.platform);
    }
    for (const item of aiQuota.platforms ?? []) {
      if (!map.has(item.platform)) {
        map.set(item.platform, item.shortName || item.platform);
      }
    }
    for (const id of pinnedPlatforms) {
      if (!map.has(id)) {
        map.set(id, id);
      }
    }
    if (map.size === 0) {
      return DEFAULT_AI_PLATFORM_FALLBACK;
    }
    return Array.from(map.entries()).map(([id, label]) => ({ id, label }));
  }, [aiQuota.catalog, aiQuota.platforms, pinnedPlatforms]);

  const statusBadge = () => {
    if (!cfg.enabled) return <MoteBadge tone="neutral">未启用</MoteBadge>;
    if (state.hiddenByFullscreen) return <MoteBadge tone="warning">全屏已自动隐藏</MoteBadge>;
    if (state.visible) {
      return (
        <MoteBadge tone="success">
          {state.ownerBound ? "运行中 · Win11 内核融合" : "运行中 · <2MB 内存"}
        </MoteBadge>
      );
    }
    return <MoteBadge tone="warning">等待桌面就绪</MoteBadge>;
  };

  return (
    <div className="flex h-full min-h-0 flex-col gap-3.5 overflow-y-auto p-4">
      {/* 顶栏总开关 */}
      <MoteCard className="flex shrink-0 flex-wrap items-center justify-between gap-3 px-4 py-3">
        <div className="flex items-center gap-3">
          <div
            className="flex h-9 w-9 shrink-0 items-center justify-center rounded-[10px]"
            style={{ backgroundColor: "var(--mote-accent-soft)", color: "var(--mote-accent)" }}
          >
            <Gauge size={18} />
          </div>
          <div className="flex flex-col gap-0.5">
            <div className="flex items-center gap-2">
              <span className="text-[13.5px] font-semibold">任务栏监控</span>
              {statusBadge()}
            </div>
            <span className="text-[11.5px]" style={{ color: "var(--mote-text-tertiary)" }}>
              自由组合网速、极简 CPU/内存与 AI 额度微圆环 · 单击额度即弹 Fluent 快捷切号浮层
            </span>
          </div>
        </div>

        <div className="flex items-center gap-2.5">
          <span className="text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>
            {cfg.enabled ? "已开启显示" : "点击开启"}
          </span>
          <MoteSwitch
            checked={cfg.enabled}
            disabled={saving}
            ariaLabel="开启任务栏监控"
            onChange={(checked) =>
              void applyPatch(
                { enabled: checked },
                checked ? "任务栏监控已开启（单击 AI 额度可直切账号）" : "任务栏监控已隐藏",
              )
            }
          />
        </div>
      </MoteCard>

      {/* 实时 Win11 任务栏预览舞台 */}
      <TaskbarPreviewStage
        config={cfg}
        sample={latest}
        aiQuota={aiQuota}
        backdrop={backdrop}
        onChangeBackdrop={setBackdrop}
      />

      {/* 实时吞吐波形 + 四项核心指标 */}
      <div className="grid shrink-0 grid-cols-1 gap-3.5 lg:grid-cols-12">
        <MoteCard className="flex flex-col gap-2.5 p-4 lg:col-span-7">
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-2 text-xs font-semibold">
              <Activity size={13} style={{ color: "var(--mote-accent)" }} />
              <span>近 60 秒实时吞吐曲线</span>
            </div>
            <div className="flex items-center gap-3 text-[11px]">
              <span className="inline-flex items-center gap-1" style={{ color: "#10B981" }}>
                <ArrowDown size={11} /> 下载
              </span>
              <span className="inline-flex items-center gap-1" style={{ color: "#6366F1" }}>
                <ArrowUp size={11} /> 上传
              </span>
              <MoteBadge tone="neutral">{latest.adapterName || "自动聚合"}</MoteBadge>
            </div>
          </div>
          <ThroughputSparkline history={history} />
        </MoteCard>

        <div className="grid grid-cols-2 gap-2.5 lg:col-span-5">
          <MoteCard className="flex flex-col justify-between p-3.5">
            <div className="flex items-center justify-between text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
              <span>实时下载</span>
              <ArrowDown size={13} style={{ color: "#10B981" }} />
            </div>
            <span className="font-mono text-[16px] font-bold tabular-nums">
              {formatSpeed(latest.downloadBps, cfg.unit)}
            </span>
          </MoteCard>

          <MoteCard className="flex flex-col justify-between p-3.5">
            <div className="flex items-center justify-between text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
              <span>实时上传</span>
              <ArrowUp size={13} style={{ color: "#6366F1" }} />
            </div>
            <span className="font-mono text-[16px] font-bold tabular-nums">
              {formatSpeed(latest.uploadBps, cfg.unit)}
            </span>
          </MoteCard>

          <MoteCard className="flex flex-col justify-between gap-1.5 p-3.5">
            <div className="flex items-center justify-between text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
              <span>处理器 CPU</span>
              <Cpu size={13} style={{ color: "var(--mote-accent)" }} />
            </div>
            <span className="font-mono text-[15px] font-bold tabular-nums">{cpuPct}%</span>
          </MoteCard>

          <MoteCard className="flex flex-col justify-between gap-1.5 p-3.5">
            <div className="flex items-center justify-between text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
              <span>物理内存</span>
              <HardDrive size={13} style={{ color: "var(--mote-accent)" }} />
            </div>
            <div className="flex items-baseline justify-between gap-1">
              <span className="font-mono text-[15px] font-bold tabular-nums">{memPct}%</span>
              <span className="truncate font-mono text-[10px] tabular-nums" style={{ color: "var(--mote-text-tertiary)" }}>
                {formatMemGb(latest.memUsedMb)} / {formatMemGb(latest.memTotalMb)}
              </span>
            </div>
          </MoteCard>
        </div>
      </div>

      {/* 模块化自定义 & 行为策略双栏 */}
      <div className="grid shrink-0 grid-cols-1 gap-3.5 lg:grid-cols-12">
        <MoteCard className="flex flex-col gap-3.5 p-4 lg:col-span-7">
          <div className="flex items-center justify-between gap-2">
            <div className="flex items-center gap-2 text-xs font-semibold">
              <Layers size={13} style={{ color: "var(--mote-accent)" }} />
              <span>自定义显示模块与 AI 额度</span>
            </div>
            <div className="flex items-center gap-1.5">
              {QUICK_PRESETS.map((preset) => (
                <button
                  key={preset.id}
                  type="button"
                  data-testid={`taskbar-style-${preset.id}`}
                  onClick={() => void applyPatch(preset.patch)}
                  className="rounded-[6px] px-2 py-0.5 text-[10.5px] font-medium cursor-pointer transition-colors hover:bg-[var(--mote-accent-soft)]"
                  style={{
                    backgroundColor: cfg.style === preset.id ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                    color: cfg.style === preset.id ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                  }}
                >
                  {preset.title.replace("（推荐）", "")}
                </button>
              ))}
            </div>
          </div>

          {/* 三大模块自由勾选卡片 */}
          <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
            {(
              [
                { key: "showNet", title: "实时网速", desc: "双行纤细矢量箭头与分列速率", active: showNet },
                { key: "showCpuRam", title: "CPU & 内存", desc: "去进度条极简双行，省 ~50px 空间", active: showCpuRam },
                { key: "showAiQuota", title: "AI 额度仪表", desc: "矢量微圆环，单击直接切号", active: showAiQuota },
              ] as const
            ).map((mod) => (
              <button
                key={mod.key}
                type="button"
                data-testid={`taskbar-module-${mod.key}`}
                onClick={() => toggleModule(mod.key)}
                className="mote-focus-ring flex flex-col items-start gap-1 rounded-[10px] p-3 text-left cursor-pointer transition-all"
                style={{
                  backgroundColor: mod.active ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                  border: mod.active ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
                }}
              >
                <div className="flex w-full items-center justify-between">
                  <span
                    className="text-xs font-semibold"
                    style={{ color: mod.active ? "var(--mote-accent)" : "var(--mote-text-primary)" }}
                  >
                    {mod.title}
                  </span>
                  <span
                    className="inline-flex h-4 w-4 items-center justify-center rounded-full"
                    style={{
                      backgroundColor: mod.active ? "var(--mote-accent)" : "transparent",
                      border: mod.active ? "none" : "1px solid var(--mote-border)",
                      color: "var(--mote-on-accent)",
                    }}
                  >
                    {mod.active && <Check size={10} strokeWidth={3} />}
                  </span>
                </div>
                <span className="text-[10.5px] leading-4" style={{ color: "var(--mote-text-tertiary)" }}>
                  {mod.desc}
                </span>
              </button>
            ))}
          </div>

          {/* AI 平台固定与仪表样式 */}
          {showAiQuota && (
            <div
              className="flex flex-col gap-2.5 rounded-[10px] p-3"
              style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
            >
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="flex items-center gap-1.5 text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                  <Sparkles size={12} style={{ color: "var(--mote-accent)" }} />
                  展示 AI 平台（最多固定 2 个，留空自动轮换）
                </span>
                <MoteFilterPills<TaskbarAiQuotaMode>
                  value={aiQuotaMode}
                  onChange={(mode) => void applyPatch({ aiQuotaMode: mode })}
                  items={[
                    { id: "compact", label: "超紧凑微点" },
                    { id: "ring", label: "微圆环仪表" },
                  ]}
                />
              </div>

              <div className="flex flex-wrap items-center gap-1.5">
                <button
                  type="button"
                  onClick={() => void applyPatch({ aiPlatforms: [] })}
                  className="rounded-[7px] px-2.5 py-1 text-[11px] font-medium cursor-pointer transition-colors"
                  style={{
                    backgroundColor: pinnedPlatforms.length === 0 ? "var(--mote-accent)" : "var(--mote-surface)",
                    color: pinnedPlatforms.length === 0 ? "var(--mote-on-accent)" : "var(--mote-text-secondary)",
                    border: "1px solid var(--mote-border)",
                  }}
                >
                  自动活跃（滚轮切换）
                </button>
                {platformOptions.map((p) => {
                  const selected = pinnedPlatforms.includes(p.id);
                  const hasAcc = availablePlatformSet.has(p.id);
                  return (
                    <button
                      key={p.id}
                      type="button"
                      data-testid={`taskbar-ai-platform-${p.id}`}
                      onClick={() => togglePinnedPlatform(p.id)}
                      className="inline-flex items-center gap-1 rounded-[7px] px-2.5 py-1 text-[11px] font-medium cursor-pointer transition-colors"
                      style={{
                        backgroundColor: selected ? "var(--mote-accent-soft)" : "var(--mote-surface)",
                        color: selected ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                        border: selected ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
                        opacity: hasAcc || selected ? 1 : 0.6,
                      }}
                    >
                      <span>{p.label}</span>
                      {hasAcc && <span className="h-1.5 w-1.5 rounded-full bg-emerald-500" />}
                    </button>
                  );
                })}
              </div>
            </div>
          )}

          <div className="flex flex-wrap items-center justify-between gap-2.5">
            <span className="text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>
              外观材质
            </span>
            <MoteFilterPills<TaskbarMonitorSurface>
              value={surface}
              onChange={(s) => void applyPatch({ surface: s })}
              items={[
                { id: "seamless", label: "原生无缝融合" },
                { id: "glass", label: "通透微玻璃" },
              ]}
            />
          </div>

          <div className="flex flex-wrap items-center justify-between gap-2.5">
            <span className="text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>
              停靠位置
            </span>
            <MoteFilterPills<TaskbarMonitorDock>
              value={cfg.dock}
              onChange={(dock) => void applyPatch({ dock })}
              items={[
                { id: "left", label: "任务栏左下角" },
                { id: "tray-left", label: "托盘区左侧" },
                { id: "floating", label: "桌面自由悬浮" },
              ]}
            />
          </div>

          {cfg.dock !== "floating" && (
            <div className="flex items-center gap-3">
              <span className="w-20 shrink-0 text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                水平偏移
              </span>
              <input
                type="range"
                min={0}
                max={480}
                step={2}
                value={cfg.offsetX}
                onChange={(e) => schedulePatch({ offsetX: Number(e.target.value) })}
                className="flex-1 cursor-pointer accent-[var(--mote-accent)]"
              />
              <span className="w-12 text-right font-mono text-xs tabular-nums" style={{ color: "var(--mote-text-secondary)" }}>
                {cfg.offsetX}px
              </span>
              <MoteButton size="sm" variant="ghost" icon={<RotateCcw size={11} />} onClick={() => void applyPatch({ offsetX: 10 })}>
                重置
              </MoteButton>
            </div>
          )}

          <div className="flex flex-wrap items-center justify-between gap-2.5">
            <span className="text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>
              浅深主题适配
            </span>
            <MoteFilterPills<TaskbarMonitorTheme>
              value={cfg.theme}
              onChange={(theme) => void applyPatch({ theme })}
              items={[
                { id: "auto", label: "跟随系统任务栏" },
                { id: "light", label: "浅色墨" },
                { id: "dark", label: "深色墨" },
              ]}
            />
          </div>

          <div className="flex flex-wrap items-center justify-between gap-2.5">
            <span className="text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>
              速率单位
            </span>
            <MoteFilterPills<TaskbarSpeedUnit>
              value={cfg.unit}
              onChange={(unit) => void applyPatch({ unit })}
              items={[
                { id: "bytes", label: "KB/s · MB/s" },
                { id: "bits", label: "Kbps · Mbps" },
              ]}
            />
          </div>
        </MoteCard>

        <MoteCard className="flex flex-col gap-3 p-4 lg:col-span-5">
          <div className="flex items-center gap-2 text-xs font-semibold">
            <Wifi size={13} style={{ color: "var(--mote-accent)" }} />
            <span>监听网卡与交互策略</span>
          </div>

          <div className="flex flex-col gap-1.5">
            <span className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
              网络接口
            </span>
            <MoteSelect value={cfg.adapterName} onChange={(e) => void applyPatch({ adapterName: e.target.value })}>
              <option value="">自动聚合活跃物理网卡（推荐）</option>
              {adapters.map((a) => (
                <option key={a.name} value={a.name}>
                  {`${a.name}${a.up ? "" : " (未连接)"}${a.speedMbps ? ` · ${a.speedMbps} Mbps` : ""}`}
                </option>
              ))}
            </MoteSelect>
          </div>

          <div className="flex flex-col divide-y" style={{ borderColor: "var(--mote-border)" }}>
            {[
              {
                icon: <MonitorOff size={13} />,
                label: "全屏自动隐藏",
                sub: "玩游戏或全屏播放视频时自动避让",
                checked: cfg.hideOnFullscreen,
                onChange: (v: boolean) => void applyPatch({ hideOnFullscreen: v }),
              },
              {
                icon: <Lock size={13} />,
                label: "锁定位置",
                sub: "防止鼠标误拖拽改变停靠偏移",
                checked: cfg.locked,
                onChange: (v: boolean) => void applyPatch({ locked: v }),
              },
              {
                icon: <MousePointerClick size={13} />,
                label: "鼠标穿透",
                sub: "点击直接穿透到底层任务栏",
                checked: cfg.clickThrough,
                onChange: (v: boolean) => void applyPatch({ clickThrough: v }),
              },
              {
                icon: <Gauge size={13} />,
                label: "随 Mote 启动自动显示",
                sub: "桌面就绪后自动恢复任务栏监控",
                checked: cfg.autoStart,
                onChange: (v: boolean) => void applyPatch({ autoStart: v }),
              },
            ].map((row) => (
              <div key={row.label} className="flex items-center justify-between gap-3 py-2.5 first:pt-1 last:pb-0">
                <div className="flex min-w-0 items-center gap-2.5">
                  <span style={{ color: "var(--mote-text-tertiary)" }}>{row.icon}</span>
                  <div className="flex min-w-0 flex-col">
                    <span className="text-xs font-medium">{row.label}</span>
                    <span className="truncate text-[10.5px]" style={{ color: "var(--mote-text-tertiary)" }}>
                      {row.sub}
                    </span>
                  </div>
                </div>
                <MoteSwitch checked={row.checked} onChange={row.onChange} ariaLabel={row.label} />
              </div>
            ))}
          </div>

          <p
            className="rounded-[9px] px-3 py-2 text-[11px] leading-4"
            style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-tertiary)" }}
          >
            交互提示：单击 AI 额度位弹出快捷切号浮层；滚轮在额度位滚动切平台；右键弹出零延迟原生切号菜单与模块开关；未锁定时可直接拖拽微调位置。
          </p>
        </MoteCard>
      </div>
    </div>
  );
};
