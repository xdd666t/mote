import React, { useCallback, useEffect, useState } from "react";
import {
  Activity,
  ArrowDown,
  ArrowUp,
  Cpu,
  Gauge,
  HardDrive,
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
  type TaskbarMonitorConfig,
  type TaskbarMonitorDock,
  type TaskbarMonitorSnapshot,
  type TaskbarMonitorState,
  type TaskbarMonitorStyle,
  type TaskbarMonitorTheme,
  type TaskbarSpeedUnit,
} from "../types";
import { TaskbarPreviewStage, ThroughputSparkline } from "./TaskbarPreviewStage";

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

const STYLE_PRESETS: readonly {
  readonly id: TaskbarMonitorStyle;
  readonly title: string;
  readonly desc: string;
}[] = [
  { id: "trio", title: "三联状态胶囊", desc: "网速 + CPU + 内存一体显示" },
  { id: "capsule", title: "精致网速胶囊", desc: "半透明微描边双行网速" },
  { id: "minimal", title: "极简原生文字", desc: "零底板通透融入任务栏" },
];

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
  const [previewLight, setPreviewLight] = useState(true);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    let active = true;
    void env.backend
      .call("systools.taskbarStatus", {})
      .then((raw) => {
        if (!active) return;
        const snap = raw as unknown as TaskbarMonitorSnapshot;
        if (snap?.state) {
          setState(snap.state);
          setPreviewLight(snap.state.systemLightTheme);
        }
        if (snap?.latest) setLatest(snap.latest);
        if (Array.isArray(snap?.history)) setHistory(snap.history);
        if (Array.isArray(snap?.adapters)) setAdapters(snap.adapters);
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

    return () => {
      active = false;
      unsubMetrics();
      unsubState();
    };
  }, [env]);

  const applyPatch = useCallback(
    async (patch: Partial<TaskbarMonitorConfig>, toastMsg?: string) => {
      const nextCfg: TaskbarMonitorConfig = { ...state.config, ...patch };
      setState((prev) => ({ ...prev, config: nextCfg }));
      setSaving(true);
      try {
        const res = (await env.backend.call(
          "systools.setTaskbarConfig",
          nextCfg as unknown as Record<string, unknown>,
        )) as unknown as TaskbarMonitorState;
        if (res?.config) setState(res);
        if (toastMsg) showMoteToast(toastMsg);
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "保存任务栏配置失败");
      } finally {
        setSaving(false);
      }
    },
    [env, state.config],
  );

  const cfg = state.config;
  const cpuPct = Math.round(latest.cpuPercent || 0);
  const memPct = Math.round(latest.memPercent || 0);

  return (
    <div className="flex h-full min-h-0 flex-col gap-3.5 overflow-y-auto p-4">
      {/* 顶栏总开关 + 状态徽章 */}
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
              <span className="text-[13.5px] font-semibold">任务栏网速状态胶囊</span>
              {cfg.enabled ? (
                <MoteBadge tone={state.hiddenByFullscreen ? "warning" : "success"}>
                  {state.hiddenByFullscreen ? "全屏已自动隐藏" : "运行中 · <2MB 内存"}
                </MoteBadge>
              ) : (
                <MoteBadge tone="neutral">未启用</MoteBadge>
              )}
            </div>
            <span className="text-[11.5px]" style={{ color: "var(--mote-text-tertiary)" }}>
              独立原生 Win32 透明置顶叠加层，零 Explorer 注入，关主窗口进托盘仍常驻显示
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
            ariaLabel="开启任务栏网速状态胶囊"
            onChange={(checked) =>
              void applyPatch(
                { enabled: checked },
                checked ? "任务栏状态胶囊已开启（可直接在任务栏上拖动微调位置）" : "任务栏状态胶囊已隐藏",
              )
            }
          />
        </div>
      </MoteCard>

      {/* 实时 Win11 任务栏预览舞台 */}
      <TaskbarPreviewStage
        config={cfg}
        sample={latest}
        previewLight={previewLight}
        onTogglePreviewLight={setPreviewLight}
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
            <div className="flex items-baseline justify-between">
              <span className="font-mono text-[15px] font-bold tabular-nums">{cpuPct}%</span>
            </div>
            <div className="h-1.5 w-full overflow-hidden rounded-full" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
              <div
                className="h-full rounded-full transition-all duration-300"
                style={{
                  width: `${Math.max(3, cpuPct)}%`,
                  backgroundColor: cpuPct >= 90 ? "var(--mote-danger)" : cpuPct >= 75 ? "#D97706" : "var(--mote-accent)",
                }}
              />
            </div>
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
            <div className="h-1.5 w-full overflow-hidden rounded-full" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
              <div
                className="h-full rounded-full transition-all duration-300"
                style={{
                  width: `${Math.max(3, memPct)}%`,
                  backgroundColor: memPct >= 90 ? "var(--mote-danger)" : memPct >= 75 ? "#D97706" : "var(--mote-accent)",
                }}
              />
            </div>
          </MoteCard>
        </div>
      </div>

      {/* 外观风格 & 行为定制双栏 */}
      <div className="grid shrink-0 grid-cols-1 gap-3.5 lg:grid-cols-12">
        <MoteCard className="flex flex-col gap-3.5 p-4 lg:col-span-7">
          <div className="flex items-center gap-2 text-xs font-semibold">
            <Sparkles size={13} style={{ color: "var(--mote-accent)" }} />
            <span>外观风格与停靠定位</span>
          </div>

          <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
            {STYLE_PRESETS.map((preset) => {
              const active = cfg.style === preset.id;
              return (
                <button
                  key={preset.id}
                  type="button"
                  data-testid={`taskbar-style-${preset.id}`}
                  onClick={() => void applyPatch({ style: preset.id })}
                  className="mote-focus-ring flex flex-col items-start gap-1 rounded-[10px] p-3 text-left cursor-pointer transition-all"
                  style={{
                    backgroundColor: active ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                    border: active ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
                  }}
                >
                  <span
                    className="text-xs font-semibold"
                    style={{ color: active ? "var(--mote-accent)" : "var(--mote-text-primary)" }}
                  >
                    {preset.title}
                  </span>
                  <span className="text-[11px] leading-4" style={{ color: "var(--mote-text-tertiary)" }}>
                    {preset.desc}
                  </span>
                </button>
              );
            })}
          </div>

          <div className="flex flex-wrap items-center justify-between gap-2.5 pt-1">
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
                onChange={(e) => void applyPatch({ offsetX: Number(e.target.value) })}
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
                { id: "light", label: "浅色玻璃" },
                { id: "dark", label: "冷夜玻璃" },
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
            <MoteSelect
              value={cfg.adapterName}
              onChange={(e) => void applyPatch({ adapterName: e.target.value })}
            >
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
                sub: "下次启动自动恢复任务栏状态胶囊",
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

          <p className="rounded-[9px] px-3 py-2 text-[11px] leading-4" style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-tertiary)" }}>
            提示：未锁定时可在任务栏上直接拖动胶囊微调位置；右键胶囊可快捷切风格或隐藏；双击直达本设置页。
          </p>
        </MoteCard>
      </div>
    </div>
  );
};
