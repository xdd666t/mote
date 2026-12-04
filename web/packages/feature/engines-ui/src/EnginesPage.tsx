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
  MoteFilterPills,
  MoteIconButton,
  MoteInput,
  MoteSearchInput,
  MoteToolbar,
} from "@mote/core-design-system";
import { EnginesViewModel } from "./EnginesViewModel";

const CategoryDefs: readonly { readonly id: EngineCategory; readonly label: string }[] = [
  { id: "all", label: "全部" },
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

  const allEngines = state.snapshot?.engines ?? [];
  const allModels = state.snapshot?.models ?? [];

  const categoryItems = useMemo(() => {
    const counts = new Map<string, number>();
    for (const e of allEngines) {
      counts.set(e.spec.category, (counts.get(e.spec.category) ?? 0) + 1);
    }
    return CategoryDefs.map((c) => ({
      id: c.id,
      label: c.label,
      count: c.id === "all" ? allEngines.length : (counts.get(c.id) ?? 0),
    }));
  }, [allEngines]);

  const filteredEngines = useMemo(() => {
    const kw = state.searchKeyword.trim().toLowerCase();
    return allEngines.filter((item) => {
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
  }, [allEngines, state.activeCategory, state.searchKeyword]);

  const statusMeta = (item: EngineStatusSnapshot) => {
    switch (item.status) {
      case "builtin":
        return { label: "内置", tone: "success" as const };
      case "ready":
        return {
          label:
            item.source === "system_path"
              ? "本机复用"
              : item.source === "custom_path"
                ? "已绑定"
                : "就绪",
          tone: "success" as const,
        };
      case "installing":
        return { label: "拉取中", tone: "accent" as const };
      case "error":
        return { label: "异常", tone: "danger" as const };
      default:
        return { label: "未安装", tone: "neutral" as const };
    }
  };

  return (
    <div className="flex w-full flex-col gap-3.5 p-4">
      {/* 单行极简顶栏：分类胶囊 + 搜索 + 浓缩状态与快捷图标 */}
      <MoteToolbar>
        <MoteFilterPills
          items={categoryItems}
          value={state.activeCategory}
          onChange={(id) => vm.selectCategory(id)}
        />

        <div className="flex flex-wrap items-center gap-2 shrink-0">
          <MoteSearchInput
            value={state.searchKeyword}
            onChange={(v) => state.setSearchKeyword(v)}
            placeholder="搜索引擎..."
            ariaLabel="筛选开源引擎"
            className="w-[180px]"
          />
          <div
            className="hidden h-8 items-center gap-1.5 rounded-full px-3 font-mono text-[11px] font-semibold tabular-nums md:inline-flex"
            style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-secondary)" }}
          >
            <span className="h-1.5 w-1.5 rounded-full" style={{ backgroundColor: "var(--mote-success)" }} />
            <span>
              {state.snapshot?.readyCount ?? 0}/{state.snapshot?.totalCount ?? 0}
            </span>
            <span style={{ color: "var(--mote-border-strong)" }}>·</span>
            <span>{formatBytes(state.snapshot?.totalDiskBytes ?? 0)}</span>
          </div>
          <MoteIconButton title="打开受管引擎目录" onClick={() => vm.openEnginesDir()}>
            <FolderOpen size={14} />
          </MoteIconButton>
          <MoteIconButton
            title="重新探测本机 PATH"
            disabled={state.rescanning}
            onClick={() => void vm.rescan()}
          >
            <RefreshCw size={14} className={state.rescanning ? "animate-spin" : ""} />
          </MoteIconButton>
        </div>
      </MoteToolbar>

      {/* 三列极净开源引擎网格 */}
      <div
        className="grid gap-3.5"
        style={{ gridTemplateColumns: "repeat(auto-fill, minmax(308px, 1fr))" }}
      >
        {filteredEngines.map((item) => {
          const st = statusMeta(item);
          const highlighted = nav.highlightEngineId === item.spec.id;
          const isReady = item.status === "ready" || item.status === "builtin";

          return (
            <MoteCard
              key={item.spec.id}
              active={highlighted}
              interactive
              className="flex flex-col justify-between gap-3 p-4"
            >
              <div className="flex flex-col gap-2">
                <div className="flex items-start justify-between gap-2">
                  <div className="min-w-0">
                    <div className="flex items-center gap-2">
                      <span className="truncate text-[14px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                        {item.spec.name}
                      </span>
                      <MoteBadge tone={st.tone} dot>
                        {st.label}
                      </MoteBadge>
                    </div>
                    <div className="mt-1.5 flex flex-wrap items-center gap-1.5 text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                      <span
                        className="rounded-[5px] px-1.5 py-0.5 font-mono text-[10px]"
                        style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-secondary)" }}
                      >
                        {item.spec.license}
                      </span>
                      {item.diskBytes > 0 ? (
                        <span className="font-mono">{formatBytes(item.diskBytes)}</span>
                      ) : item.spec.approxSizeMB > 0 ? (
                        <span className="font-mono">~{item.spec.approxSizeMB} MB</span>
                      ) : null}
                    </div>
                  </div>
                  <MoteIconButton
                    size="sm"
                    variant="ghost"
                    title="打开官方开源仓库"
                    aria-label={`打开 ${item.spec.name} 官方仓库`}
                    onClick={() => vm.openRepo(item.spec.repoUrl)}
                  >
                    <ExternalLink size={13} />
                  </MoteIconButton>
                </div>

                <p className="line-clamp-2 text-xs leading-5" style={{ color: "var(--mote-text-secondary)" }}>
                  {item.spec.summary}
                </p>

                {item.binaryPath && (
                  <div
                    className="truncate rounded-[8px] px-2.5 py-1 font-mono text-[11px]"
                    title={item.binaryPath}
                    style={{
                      backgroundColor: "var(--mote-surface-subtle)",
                      color: "var(--mote-text-tertiary)",
                    }}
                  >
                    {item.binaryPath}
                  </div>
                )}

                {item.lastError && (
                  <div
                    className="rounded-[8px] px-2.5 py-1 text-[11px]"
                    style={{ backgroundColor: "var(--mote-danger-soft)", color: "var(--mote-danger)" }}
                  >
                    {item.lastError}
                  </div>
                )}
              </div>

              <div
                className="flex items-center justify-between gap-2 pt-2.5"
                style={{ borderTop: "1px solid var(--mote-border)" }}
              >
                <span className="truncate font-mono text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                  {item.versionText || (item.spec.tier === "system_probe" ? "探测本机安装" : "按需校验拉取")}
                </span>

                <div className="flex items-center gap-1 shrink-0">
                  {item.spec.tier !== "builtin" && (
                    <MoteIconButton
                      size="sm"
                      title="绑定本机自定义路径"
                      onClick={() => vm.state.openBindModal(item.spec.id, item.binaryPath)}
                    >
                      <Link2 size={13} />
                    </MoteIconButton>
                  )}

                  {item.canUninstall && (
                    <MoteIconButton
                      size="sm"
                      variant="danger"
                      title="卸载托管引擎"
                      onClick={() => vm.state.setUninstallTarget(item.spec.id)}
                    >
                      <Trash2 size={13} />
                    </MoteIconButton>
                  )}

                  {item.status === "installing" ? (
                    <MoteButton size="sm" variant="secondary" disabled icon={<Loader2 size={12} className="animate-spin" />}>
                      拉取中
                    </MoteButton>
                  ) : !isReady && item.canInstallAuto ? (
                    <MoteButton
                      size="sm"
                      variant="primary"
                      icon={<Download size={12} />}
                      onClick={() => void vm.installEngine(item.spec.id, () => nav.openJobDrawer())}
                    >
                      安装
                    </MoteButton>
                  ) : isReady ? (
                    <span
                      className="inline-flex h-7 items-center gap-1 rounded-[8px] px-2 text-[11px] font-semibold"
                      style={{ backgroundColor: "var(--mote-success-soft)", color: "var(--mote-success)" }}
                    >
                      <CheckCircle2 size={12} />
                      可用
                    </span>
                  ) : null}
                </div>
              </div>
            </MoteCard>
          );
        })}
      </div>

      {/* 受管离线 AI 权重模型清单（如 SenseVoice / Silero VAD） */}
      {allModels.length > 0 && (
        <div className="flex flex-col gap-2.5 pt-1">
          <div className="flex items-center justify-between">
            <span className="text-[13px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
              离线 AI 推理权重模型 ({allModels.filter((m) => m.status === "ready").length}/{allModels.length} 就绪)
            </span>
            <span className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
              配合 Sherpa-ONNX 实现 100% 本地无网语音转文字与字幕打轴
            </span>
          </div>
          <div className="grid gap-3" style={{ gridTemplateColumns: "repeat(auto-fill, minmax(340px, 1fr))" }}>
            {allModels.map((m) => {
              const ready = m.status === "ready";
              const installing = m.status === "installing";
              return (
                <MoteCard key={m.spec.id} className="flex flex-col justify-between gap-2.5 p-4">
                  <div className="flex flex-col gap-1.5">
                    <div className="flex items-center justify-between gap-2">
                      <span className="truncate text-[13px] font-semibold">{m.spec.name}</span>
                      <MoteBadge tone={ready ? "success" : installing ? "accent" : m.status === "error" ? "danger" : "neutral"} dot>
                        {ready ? "就绪" : installing ? "下载中" : m.status === "error" ? "异常" : `~${m.spec.approxSizeMB} MB`}
                      </MoteBadge>
                    </div>
                    <p className="text-xs leading-5" style={{ color: "var(--mote-text-secondary)" }}>
                      {m.spec.summary}
                    </p>
                    {m.modelDir && (
                      <div
                        className="truncate rounded-[7px] px-2 py-1 font-mono text-[10px]"
                        title={m.modelDir}
                        style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-tertiary)" }}
                      >
                        {m.modelDir}
                      </div>
                    )}
                    {m.lastError && (
                      <div className="rounded-[7px] px-2 py-1 text-[11px]" style={{ backgroundColor: "var(--mote-danger-soft)", color: "var(--mote-danger)" }}>
                        {m.lastError}
                      </div>
                    )}
                  </div>
                  <div className="flex items-center justify-between pt-2" style={{ borderTop: "1px solid var(--mote-border)" }}>
                    <span className="font-mono text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                      {m.spec.license} {m.diskBytes > 0 ? `· ${formatBytes(m.diskBytes)}` : ""}
                    </span>
                    <div className="flex items-center gap-1.5">
                      {m.canUninstall && (
                        <MoteIconButton size="sm" variant="danger" title="卸载模型" onClick={() => void vm.uninstallModel(m.spec.id)}>
                          <Trash2 size={12} />
                        </MoteIconButton>
                      )}
                      {installing ? (
                        <MoteButton size="sm" variant="secondary" disabled icon={<Loader2 size={12} className="animate-spin" />}>
                          拉取中
                        </MoteButton>
                      ) : !ready ? (
                        <MoteButton
                          size="sm"
                          variant="primary"
                          icon={<Download size={12} />}
                          onClick={() => void vm.installModel(m.spec.id, () => nav.openJobDrawer())}
                        >
                          一键下载模型
                        </MoteButton>
                      ) : (
                        <span
                          className="inline-flex h-7 items-center gap-1 rounded-[8px] px-2 text-[11px] font-semibold"
                          style={{ backgroundColor: "var(--mote-success-soft)", color: "var(--mote-success)" }}
                        >
                          <CheckCircle2 size={12} />
                          已就绪
                        </span>
                      )}
                    </div>
                  </div>
                </MoteCard>
              );
            })}
          </div>
        </div>
      )}

      <MoteDialogFrame
        open={state.bindModalEngineId !== null}
        onClose={() => state.closeBindModal()}
        title="绑定本机已安装引擎路径"
        subtitle="指向本机已部署的可执行文件，零重复下载直接复用。"
        size="sm"
        footer={
          <>
            <MoteButton variant="secondary" onClick={() => state.closeBindModal()}>
              取消
            </MoteButton>
            <MoteButton variant="primary" onClick={() => void vm.submitCustomPath()}>
              保存验证
            </MoteButton>
          </>
        }
      >
        <div className="flex items-center gap-2">
          <MoteInput
            value={state.bindPathDraft}
            onChange={(e) => state.setBindPathDraft(e.target.value)}
            placeholder="例如 C:\Tools\ffmpeg.exe（留空清除绑定）"
          />
          <MoteButton variant="secondary" onClick={() => void vm.pickBinaryAndFill()}>
            浏览
          </MoteButton>
        </div>
      </MoteDialogFrame>

      <MoteConfirmDialog
        open={state.uninstallTargetId !== null}
        title="卸载 Mote 托管引擎"
        description="仅删除 Mote 受管引擎目录文件，不影响系统 PATH 中的自有程序。"
        confirmLabel="确认卸载"
        danger
        onCancel={() => state.setUninstallTarget(null)}
        onConfirm={() => void vm.confirmUninstall()}
      />
    </div>
  );
};
