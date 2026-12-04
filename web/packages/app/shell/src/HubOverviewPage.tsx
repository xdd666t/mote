import React, { useRef } from "react";
import {
  Activity,
  ArrowUpRight,
  Cpu,
  FileText,
  Film,
  Image as ImageIcon,
  Layers,
  ShieldCheck,
  Sparkles,
  Terminal,
  Upload,
} from "lucide-react";
import { formatBytes } from "@mote/core-foundation";
import { MainRouteIds, MoteRoutes, type MainRouteId } from "@mote/core-navigation";
import type { EngineHubSnapshot, ProxyRuntimeStatus } from "@mote/domain";
import { MoteBadge, MoteButton, MoteCard } from "@mote/core-design-system";

const RouteIconMap: Record<MainRouteId, React.ReactNode> = {
  hub: <Layers size={18} strokeWidth={1.75} />,
  aihub: <Sparkles size={18} strokeWidth={1.75} />,
  vision: <ImageIcon size={18} strokeWidth={1.75} />,
  doc: <FileText size={18} strokeWidth={1.75} />,
  media: <Film size={18} strokeWidth={1.75} />,
  sysgeek: <Terminal size={18} strokeWidth={1.75} />,
  engines: <Cpu size={18} strokeWidth={1.75} />,
  settings: <Activity size={18} strokeWidth={1.75} />,
};

export const HubOverviewPage: React.FC<{
  readonly enginesSnapshot: EngineHubSnapshot | null;
  readonly proxyStatus: ProxyRuntimeStatus | null;
  readonly activeJobCount: number;
  readonly onNavigate: (route: MainRouteId) => void;
  readonly onToggleProxy: () => void;
  readonly onOpenJobs: () => void;
  readonly onFilesPicked: (names: string[]) => void;
}> = ({
  enginesSnapshot,
  proxyStatus,
  activeJobCount,
  onNavigate,
  onToggleProxy,
  onOpenJobs,
  onFilesPicked,
}) => {
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const workshops = MoteRoutes.filter(
    (r) => r.id !== MainRouteIds.hub && r.id !== MainRouteIds.settings,
  );

  const countCategoryReady = (cat?: string) => {
    if (!cat || !enginesSnapshot) return { ready: 0, total: 0 };
    const matched = enginesSnapshot.engines.filter((e) => e.spec.category === cat);
    const ready = matched.filter((e) => e.status === "ready" || e.status === "builtin").length;
    return { ready, total: matched.length };
  };

  return (
    <div className="mx-auto flex w-full max-w-[1160px] flex-col gap-5 p-6">
      {/* 万能文件投递台 Hero */}
      <MoteCard
        className="relative overflow-hidden p-5"
        style={{
          background:
            "linear-gradient(135deg, var(--mote-surface) 0%, var(--mote-surface) 64%, var(--mote-accent-soft) 100%)",
        }}
      >
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div className="min-w-[260px] flex-1">
            <div className="flex items-center gap-2">
              <MoteBadge tone="accent" dot>
                100% 本地离线优先
              </MoteBadge>
              <MoteBadge tone="neutral">零上传 · 权威开源内核</MoteBadge>
            </div>
            <h1 className="mt-2.5 text-[20px] font-bold tracking-tight" style={{ color: "var(--mote-text-primary)" }}>
              拖入任意本地文件，即刻匹配顶级开源引擎
            </h1>
            <p className="mt-1 text-[13px] leading-relaxed" style={{ color: "var(--mote-text-secondary)" }}>
              图片、扫描 PDF、会议录音、视频或压缩包均可直接拖放至窗口任意位置；AI 多账号代理与后台队列关窗托盘常驻。
            </p>
          </div>

          <div className="flex items-center gap-2.5 shrink-0">
            <input
              ref={fileInputRef}
              type="file"
              multiple
              className="hidden"
              onChange={(e) => {
                const list = Array.from(e.target.files ?? []).map((f) => f.name);
                if (list.length > 0) onFilesPicked(list);
                e.target.value = "";
              }}
            />
            <MoteButton
              variant="primary"
              icon={<Upload size={15} />}
              onClick={() => fileInputRef.current?.click()}
            >
              选择文件投递
            </MoteButton>
            <MoteButton
              variant="secondary"
              icon={<Sparkles size={15} />}
              onClick={() => onNavigate(MainRouteIds.aihub)}
            >
              进入 AI 额度中心
            </MoteButton>
          </div>
        </div>
      </MoteCard>

      {/* 实时本地状态脉冲三卡 */}
      <div
        className="grid gap-3"
        style={{ gridTemplateColumns: "repeat(auto-fill, minmax(240px, 1fr))" }}
      >
        <MoteCard className="flex flex-col justify-between gap-3 p-4">
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>
              本地 AI 故障转移网关
            </span>
            <MoteBadge tone={proxyStatus?.running ? "success" : "neutral"} dot>
              {proxyStatus?.running ? "运行中" : "未启动"}
            </MoteBadge>
          </div>
          <div>
            <div className="truncate font-mono text-[14px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
              {proxyStatus?.endpointUrl || "http://127.0.0.1:8317"}
            </div>
            <div className="mt-1 text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
              就绪账号 {proxyStatus?.readyAccountCount ?? 0} · 累计切号 {proxyStatus?.totalFailovers ?? 0} 次
            </div>
          </div>
          <div className="flex items-center gap-2">
            <MoteButton size="sm" variant={proxyStatus?.running ? "secondary" : "primary"} onClick={onToggleProxy}>
              {proxyStatus?.running ? "停止网关" : "一键启动"}
            </MoteButton>
            <MoteButton size="sm" variant="ghost" onClick={() => onNavigate(MainRouteIds.aihub)}>
              管理账号池
            </MoteButton>
          </div>
        </MoteCard>

        <MoteCard className="flex flex-col justify-between gap-3 p-4">
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>
              开源引擎中心 (Engine Hub)
            </span>
            <MoteBadge tone="accent">
              {enginesSnapshot ? `${enginesSnapshot.readyCount}/${enginesSnapshot.totalCount} 就绪` : "扫描中"}
            </MoteBadge>
          </div>
          <div>
            <div className="text-[18px] font-bold" style={{ color: "var(--mote-text-primary)" }}>
              {enginesSnapshot ? formatBytes(enginesSnapshot.totalDiskBytes) : "0 B"}
            </div>
            <div className="mt-1 text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
              按需 SHA-256 校验拉取，自动复用系统 PATH 已有程序
            </div>
          </div>
          <div>
            <MoteButton size="sm" variant="secondary" onClick={() => onNavigate(MainRouteIds.engines)}>
              管理全部引擎
            </MoteButton>
          </div>
        </MoteCard>

        <MoteCard className="flex flex-col justify-between gap-3 p-4">
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>
              后台任务与数据隐私
            </span>
            <MoteBadge tone={activeJobCount > 0 ? "warning" : "success"} dot>
              {activeJobCount > 0 ? `${activeJobCount} 进行中` : "空闲"}
            </MoteBadge>
          </div>
          <div>
            <div className="flex items-center gap-1.5 text-[14px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
              <ShieldCheck size={16} style={{ color: "var(--mote-success)" }} />
              AES-256-GCM 凭据加密就绪
            </div>
            <div className="mt-1 text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
              关窗自动卸载渲染进程释放百兆内存，托盘持续保活
            </div>
          </div>
          <div>
            <MoteButton size="sm" variant="secondary" onClick={onOpenJobs}>
              查看任务队列
            </MoteButton>
          </div>
        </MoteCard>
      </div>

      {/* 工坊快捷矩阵 */}
      <div>
        <div className="mb-3 flex items-center justify-between">
          <h2 className="text-[14px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
            全部硬核工坊
          </h2>
          <span className="text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
            按 Ctrl+K 快速检索直达
          </span>
        </div>

        <div
          className="grid gap-3"
          style={{ gridTemplateColumns: "repeat(auto-fill, minmax(280px, 1fr))" }}
        >
          {workshops.map((w) => {
            const eng = countCategoryReady(w.engineCategory);
            return (
              <button
                key={w.id}
                type="button"
                onClick={() => onNavigate(w.id)}
                className="mote-focus-ring group flex flex-col justify-between gap-3 rounded-[12px] p-4 text-left cursor-pointer transition-colors hover:border-[var(--mote-accent)]"
                style={{
                  backgroundColor: "var(--mote-surface)",
                  border: "1px solid var(--mote-border)",
                }}
              >
                <div className="flex items-start justify-between gap-2">
                  <div className="flex items-center gap-2.5">
                    <span
                      className="flex h-9 w-9 shrink-0 items-center justify-center rounded-[10px]"
                      style={{
                        backgroundColor:
                          w.phaseStatus === "live"
                            ? "var(--mote-accent-soft)"
                            : "var(--mote-surface-subtle)",
                        color:
                          w.phaseStatus === "live"
                            ? "var(--mote-accent)"
                            : "var(--mote-text-secondary)",
                      }}
                    >
                      {RouteIconMap[w.id]}
                    </span>
                    <div>
                      <div className="text-[14px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                        {w.label}
                      </div>
                      {w.engineCategory && eng.total > 0 && (
                        <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                          引擎就绪 {eng.ready}/{eng.total}
                        </div>
                      )}
                    </div>
                  </div>
                  <div className="flex items-center gap-1.5">
                    <MoteBadge tone={w.phaseStatus === "live" ? "success" : "neutral"}>
                      {w.phaseStatus === "live" ? "已上线" : "引擎预备"}
                    </MoteBadge>
                    <ArrowUpRight
                      size={15}
                      className="opacity-40 transition-opacity group-hover:opacity-100"
                      style={{ color: "var(--mote-accent)" }}
                    />
                  </div>
                </div>
                <p className="line-clamp-2 text-xs leading-5" style={{ color: "var(--mote-text-secondary)" }}>
                  {w.description}
                </p>
              </button>
            );
          })}
        </div>
      </div>
    </div>
  );
};
