import React, { useMemo } from "react";
import {
  CheckCircle2,
  Download,
  ExternalLink,
  FolderOpen,
  Link2,
  Loader2,
  RefreshCw,
  Trash2,
} from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { formatBytes, useObserveState, useScopedViewModel } from "@mote/core-foundation";
import { useMoteNavigation } from "@mote/core-navigation";
import type { EngineCategory, EngineStatusSnapshot } from "@mote/domain";
import {
  MoteBadge,
  MoteButton,
  MoteCard,
  MoteConfirmDialog,
  MoteDialogFrame,
  MoteInput,
} from "@mote/core-design-system";
import { EnginesViewModel } from "./EnginesViewModel";

const CategoryTabs: readonly { readonly id: EngineCategory; readonly label: string }[] = [
  { id: "all", label: "全部" },
  { id: "ai", label: "AI 调度" },
  { id: "vision", label: "视觉 AI" },
  { id: "doc", label: "文档 PDF" },
  { id: "media", label: "音视频" },
  { id: "system", label: "系统极客" },
];

export const EnginesPage: React.FC = () => {
  const env = useAppEnvironment();
  const nav = useMoteNavigation();
  const vm = useScopedViewModel(() => new EnginesViewModel(env));
  const state = useObserveState(vm.state);

  const filteredEngines = useMemo(() => {
    const list = state.snapshot?.engines ?? [];
    const kw = state.searchKeyword.trim().toLowerCase();
    return list.filter((item) => {
      if (state.activeCategory !== "all" && item.spec.category !== state.activeCategory) {
        return false;
      }
      if (!kw) return true;
      return (
        item.spec.name.toLowerCase().includes(kw) ||
        item.spec.summary.toLowerCase().includes(kw) ||
        item.spec.id.toLowerCase().includes(kw)
      );
    });
  }, [state.snapshot, state.activeCategory, state.searchKeyword]);

  const statusMeta = (item: EngineStatusSnapshot) => {
    switch (item.status) {
      case "builtin":
        return { label: "已内置", tone: "success" as const };
      case "ready":
        return {
          label:
            item.source === "system_path"
              ? "本机复用"
              : item.source === "custom_path"
                ? "自定义绑定"
                : "托管就绪",
          tone: "success" as const,
        };
      case "installing":
        return { label: "拉取中", tone: "accent" as const };
      case "error":
        return { label: "安装异常", tone: "danger" as const };
      default:
        return { label: "未安装", tone: "neutral" as const };
    }
  };

  return (
    <div className="mx-auto flex w-full max-w-[1160px] flex-col gap-4 p-6">
      {/* 顶部单行控制区 */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-[18px] font-bold" style={{ color: "var(--mote-text-primary)" }}>
            开源引擎中心 (Engine Hub)
          </h1>
          <p className="mt-0.5 text-xs" style={{ color: "var(--mote-text-secondary)" }}>
            核心功能全量封装权威开源库：按需拉取校验、自动复用本机 PATH，零污染、零重复造轮子。
          </p>
        </div>

        <div className="flex items-center gap-2 shrink-0">
          <MoteBadge tone="accent">
            已就绪 {state.snapshot?.readyCount ?? 0}/{state.snapshot?.totalCount ?? 0}
          </MoteBadge>
          <MoteBadge tone="neutral">
            托管占用 {formatBytes(state.snapshot?.totalDiskBytes ?? 0)}
          </MoteBadge>
          <MoteButton
            size="sm"
            variant="secondary"
            icon={<FolderOpen size={13} />}
            onClick={() => vm.openEnginesDir()}
          >
            打开目录
          </MoteButton>
          <MoteButton
            size="sm"
            variant="secondary"
            icon={<RefreshCw size={13} className={state.rescanning ? "animate-spin" : ""} />}
            disabled={state.rescanning}
            onClick={() => void vm.rescan()}
          >
            重新探测
          </MoteButton>
        </div>
      </div>

      {/* 分类分段 + 搜索 */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div
          className="inline-flex items-center gap-1 rounded-[10px] p-1"
          style={{
            backgroundColor: "var(--mote-surface)",
            border: "1px solid var(--mote-border)",
          }}
        >
          {CategoryTabs.map((tab) => {
            const active = state.activeCategory === tab.id;
            return (
              <button
                key={tab.id}
                type="button"
                onClick={() => vm.selectCategory(tab.id)}
                className="h-7 rounded-[7px] px-3 text-xs font-medium cursor-pointer transition-colors"
                style={{
                  backgroundColor: active ? "var(--mote-accent)" : "transparent",
                  color: active ? "var(--mote-on-accent)" : "var(--mote-text-secondary)",
                }}
              >
                {tab.label}
              </button>
            );
          })}
        </div>

        <div className="w-full max-w-[260px]">
          <MoteInput
            value={state.searchKeyword}
            onChange={(e) => state.setSearchKeyword(e.target.value)}
            placeholder="筛选引擎名称或能力..."
            aria-label="筛选开源引擎"
          />
        </div>
      </div>

      {/* 引擎响应式网格 */}
      <div
        className="grid gap-3"
        style={{ gridTemplateColumns: "repeat(auto-fill, minmax(320px, 1fr))" }}
      >
        {filteredEngines.map((item) => {
          const st = statusMeta(item);
          const highlighted = nav.highlightEngineId === item.spec.id;
          const isReady = item.status === "ready" || item.status === "builtin";

          return (
            <MoteCard
              key={item.spec.id}
              className="flex flex-col justify-between gap-3 p-4"
              style={
                highlighted
                  ? { boxShadow: "inset 0 0 0 2px var(--mote-accent)" }
                  : undefined
              }
            >
              <div>
                <div className="flex items-start justify-between gap-2">
                  <div className="min-w-0">
                    <div className="flex items-center gap-2">
                      <span className="truncate text-[14px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                        {item.spec.name}
                      </span>
                    </div>
                    <div className="mt-1 flex flex-wrap items-center gap-1.5">
                      <MoteBadge tone={st.tone} dot>
                        {st.label}
                      </MoteBadge>
                      <MoteBadge tone="neutral">{item.spec.license}</MoteBadge>
                      {item.spec.approxSizeMB > 0 && item.diskBytes === 0 && (
                        <span className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                          约 {item.spec.approxSizeMB} MB
                        </span>
                      )}
                      {item.diskBytes > 0 && (
                        <span className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                          {formatBytes(item.diskBytes)}
                        </span>
                      )}
                    </div>
                  </div>
                  <button
                    type="button"
                    title="打开官方开源仓库"
                    aria-label={`打开 ${item.spec.name} 官方仓库`}
                    onClick={() => vm.openRepo(item.spec.repoUrl)}
                    className="inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-[7px] cursor-pointer hover:bg-[var(--mote-surface-subtle)]"
                    style={{ color: "var(--mote-text-tertiary)" }}
                  >
                    <ExternalLink size={14} />
                  </button>
                </div>

                <p className="mt-2.5 text-xs leading-5" style={{ color: "var(--mote-text-secondary)" }}>
                  {item.spec.summary}
                </p>

                {item.binaryPath && (
                  <div
                    className="mt-2 truncate rounded-[6px] px-2 py-1 font-mono text-[11px]"
                    title={item.binaryPath}
                    style={{
                      backgroundColor: "var(--mote-app-bg)",
                      color: "var(--mote-text-tertiary)",
                    }}
                  >
                    {item.binaryPath}
                  </div>
                )}

                {item.lastError && (
                  <div className="mt-2 text-[11px]" style={{ color: "var(--mote-danger)" }}>
                    {item.lastError}
                  </div>
                )}
              </div>

              <div
                className="flex items-center justify-between gap-2 pt-2.5"
                style={{ borderTop: "1px solid var(--mote-border)" }}
              >
                <span className="truncate text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                  {item.versionText || (item.spec.tier === "system_probe" ? "探测本机安装" : "按需下载")}
                </span>

                <div className="flex items-center gap-1.5 shrink-0">
                  {item.spec.tier !== "builtin" && (
                    <MoteButton
                      size="sm"
                      variant="ghost"
                      icon={<Link2 size={13} />}
                      onClick={() => vm.state.openBindModal(item.spec.id, item.binaryPath)}
                    >
                      路径
                    </MoteButton>
                  )}

                  {item.canUninstall && (
                    <MoteButton
                      size="sm"
                      variant="danger"
                      icon={<Trash2 size={13} />}
                      onClick={() => vm.state.setUninstallTarget(item.spec.id)}
                    >
                      卸载
                    </MoteButton>
                  )}

                  {item.status === "installing" ? (
                    <MoteButton size="sm" variant="secondary" disabled icon={<Loader2 size={13} className="animate-spin" />}>
                      安装中
                    </MoteButton>
                  ) : !isReady && item.canInstallAuto ? (
                    <MoteButton
                      size="sm"
                      variant="primary"
                      icon={<Download size={13} />}
                      onClick={() => void vm.installEngine(item.spec.id, () => nav.openJobDrawer())}
                    >
                      一键拉取
                    </MoteButton>
                  ) : isReady ? (
                    <span className="inline-flex items-center gap-1 px-1.5 text-xs font-medium" style={{ color: "var(--mote-success)" }}>
                      <CheckCircle2 size={14} />
                      可用
                    </span>
                  ) : null}
                </div>
              </div>
            </MoteCard>
          );
        })}
      </div>

      {/* 绑定本机路径弹窗 */}
      <MoteDialogFrame
        open={state.bindModalEngineId !== null}
        onClose={() => state.closeBindModal()}
        title="绑定本机已安装引擎路径"
        subtitle="若本机已通过 Scoop / Winget / 官方安装包部署该工具，直接指向可执行文件即可零下载复用。"
        size="sm"
        footer={
          <>
            <MoteButton variant="secondary" onClick={() => state.closeBindModal()}>
              取消
            </MoteButton>
            <MoteButton variant="primary" onClick={() => void vm.submitCustomPath()}>
              保存并验证
            </MoteButton>
          </>
        }
      >
        <div className="flex flex-col gap-3">
          <div className="flex items-center gap-2">
            <MoteInput
              value={state.bindPathDraft}
              onChange={(e) => state.setBindPathDraft(e.target.value)}
              placeholder="例如 C:\Tools\ffmpeg.exe（留空可清除自定义绑定）"
            />
            <MoteButton variant="secondary" onClick={() => void vm.pickBinaryAndFill()}>
              浏览
            </MoteButton>
          </div>
        </div>
      </MoteDialogFrame>

      {/* 安全卸载确认弹窗 */}
      <MoteConfirmDialog
        open={state.uninstallTargetId !== null}
        title="卸载 Mote 托管引擎"
        description="仅删除 Mote 引擎目录下的受管文件以释放硬盘空间，不会影响您系统 PATH 中的任何自有程序。"
        confirmLabel="确认卸载"
        danger
        onCancel={() => state.setUninstallTarget(null)}
        onConfirm={() => void vm.confirmUninstall()}
      />
    </div>
  );
};
