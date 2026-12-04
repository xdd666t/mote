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
import type { EngineHubSnapshot, QuotaSummary } from "@mote/domain";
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
  readonly quotaSummary: QuotaSummary | null;
  readonly activeJobCount: number;
  readonly onNavigate: (route: MainRouteId) => void;
  readonly onOpenJobs: () => void;
  readonly onFilesPicked: (names: string[]) => void;
}> = ({
  enginesSnapshot,
  quotaSummary,
  activeJobCount,
  onNavigate,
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
              图片超分压图、PDF/Office 无损编排、音视频剪辑转写、高权限系统工具与 AI 额度秒切，全部在您的本机安全闭环完成。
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
              AI 额度与切换
            </MoteButton>
          </div>
        </div>
      </MoteCard>

      {/* 三联全景状态卡片 */}
      <div
        className="grid gap-3"
        style={{ gridTemplateColumns: "repeat(auto-fill, minmax(240px, 1fr))" }}
      >
        <MoteCard className="flex flex-col justify-between gap-3 p-4">
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>
              AI 额度与配置状态
            </span>
            <MoteBadge tone="accent" dot>
              已探测 {quotaSummary?.detectedCliCount ?? 0} 个 CLI
            </MoteBadge>
          </div>
          <div>
            <div className="flex items-baseline gap-2">
              <span className="font-mono text-[22px] font-bold tabular-nums" style={{ color: "var(--mote-text-primary)" }}>
                {quotaSummary && quotaSummary.totalAccounts > 0
                  ? `${Math.round(quotaSummary.avgWindow5hPct)}%`
                  : "--"}
              </span>
              <span className="text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
                平均 5h 窗口余量 · {quotaSummary?.totalAccounts ?? 0} 个账号
              </span>
            </div>
            <div className="mt-1 text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
              直改本机 CLI 配置、自动备份回滚，零中间反代
            </div>
          </div>
          <div>
            <MoteButton size="sm" variant="primary" onClick={() => onNavigate(MainRouteIds.aihub)}>
              查看额度与切号
            </MoteButton>
          </div>
        </MoteCard>

        <MoteCard className="flex flex-col justify-between gap-3 p-4">
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>
              开源引擎中心 (Engine Hub)
            </span>
            <MoteBadge tone="success">
              {enginesSnapshot ? `${enginesSnapshot.readyCount}/${enginesSnapshot.totalCount} 就绪` : "扫描中"}
            </MoteBadge>
          </div>
          <div>
            <div className="font-mono text-[22px] font-bold tabular-nums" style={{ color: "var(--mote-text-primary)" }}>
              {enginesSnapshot ? formatBytes(enginesSnapshot.totalDiskBytes) : "0 B"}
            </div>
            <div className="mt-1 text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
              按需 SHA-256 校验拉取，自动复用本机 PATH 程序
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
              后台队列与隐私安全
            </span>
            <MoteBadge tone={activeJobCount > 0 ? "warning" : "success"} dot>
              {activeJobCount > 0 ? `${activeJobCount} 执行中` : "空闲"}
            </MoteBadge>
          </div>
          <div>
            <div className="flex items-center gap-1.5 text-[14px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
              <ShieldCheck size={16} style={{ color: "var(--mote-success)" }} />
              AES-256-GCM + age 零信任护盾
            </div>
            <div className="mt-1 text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
              关窗自动卸载渲染进程释放百兆内存，托盘无感保活
            </div>
          </div>
          <div>
            <MoteButton size="sm" variant="secondary" onClick={onOpenJobs}>
              查看任务队列
            </MoteButton>
          </div>
        </MoteCard>
      </div>

      {/* 全量硬核工坊矩阵 */}
      <div>
        <div className="mb-3 flex items-center justify-between">
          <h2 className="text-[14px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
            全部本地硬核工坊
          </h2>
          <span className="text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
            按 Ctrl+K 拼音首字母秒搜直达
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
                        backgroundColor: "var(--mote-accent-soft)",
                        color: "var(--mote-accent)",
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
                  <ArrowUpRight
                    size={16}
                    className="opacity-45 transition-all group-hover:translate-x-0.5 group-hover:-translate-y-0.5 group-hover:opacity-100"
                    style={{ color: "var(--mote-accent)" }}
                  />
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
