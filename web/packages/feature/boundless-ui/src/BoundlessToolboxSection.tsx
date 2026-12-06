import React, { useCallback, useEffect, useState } from "react";
import {
  Check,
  FolderOpen,
  Globe,
  Layers,
  Loader2,
  PackagePlus,
  Play,
  RefreshCw,
  Square,
  Trash2,
  Zap,
} from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import {
  MoteBadge,
  MoteButton,
  MoteConfirmDialog,
  showMoteToast,
} from "@mote/core-design-system";
import {
  parseBoundlessStatusSnapshot,
  type BoundlessLocalDetection,
  type BoundlessStatusSnapshot,
} from "./fusionBridge";
import { syncBoundlessSnapshotToRegistry } from "./registrySync";

function modeLabel(mode: string, nativeBackend: boolean): string {
  if (mode === "local-dir") return nativeBackend ? "本地目录 · 原生引擎" : "本地目录";
  if (mode === "managed") return nativeBackend ? "受管扩展包 · 原生引擎" : "受管扩展包";
  if (mode === "remote-url") return nativeBackend ? "远程服务 · 引擎模式" : "纯 Web 融合模式";
  return "未挂载";
}

export const BoundlessToolboxSection: React.FC = () => {
  const env = useAppEnvironment();
  const [snapshot, setSnapshot] = useState<BoundlessStatusSnapshot | null>(null);
  const [localHint, setLocalHint] = useState<BoundlessLocalDetection | null>(null);
  const [busyAction, setBusyAction] = useState<string | null>(null);
  const [showRemoteForm, setShowRemoteForm] = useState(false);
  const [remoteUrl, setRemoteUrl] = useState("http://127.0.0.1:18280");
  const [remoteToken, setRemoteToken] = useState("");
  const [showArchiveForm, setShowArchiveForm] = useState(false);
  const [archiveSource, setArchiveSource] = useState("");
  const [confirmUninstallOpen, setConfirmUninstallOpen] = useState(false);

  const applySnapshot = useCallback((raw: unknown) => {
    const parsed = parseBoundlessStatusSnapshot(raw);
    setSnapshot(parsed);
    syncBoundlessSnapshotToRegistry(parsed);
    return parsed;
  }, []);

  const refreshStatus = useCallback(async () => {
    try {
      const raw = await env.backend.call("boundless.status", {});
      const parsed = applySnapshot(raw);
      if (!parsed.installed) {
        const detected = await env.backend
          .call("boundless.detectLocal", {})
          .catch(() => null);
        if (detected && typeof detected === "object") {
          setLocalHint(detected as BoundlessLocalDetection);
        }
      }
    } catch {
      // 忽略启动阶段网络/单测未就绪异常
    }
  }, [applySnapshot, env.backend]);

  useEffect(() => {
    void refreshStatus();
    const unsub = env.backend.subscribe("boundless.updated", (payload) => {
      applySnapshot(payload);
    });
    return () => unsub();
  }, [applySnapshot, env.backend, refreshStatus]);

  const runAction = async (
    actionKey: string,
    task: () => Promise<unknown>,
    successMsg?: string,
  ) => {
    setBusyAction(actionKey);
    try {
      const res = await task();
      applySnapshot(res);
      if (successMsg) {
        showMoteToast(successMsg, { tone: "success" });
      }
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      showMoteToast(`操作失败：${msg}`, { tone: "error" });
    } finally {
      setBusyAction(null);
    }
  };

  const handleMountLocalDir = async (presetPath?: string) => {
    let targetPath = presetPath ?? "";
    if (!targetPath) {
      const picked = await env.backend
        .call("host.pickDirectory", { title: "选择无界（Boundless）目录或扩展包目录" })
        .catch(() => null);
      targetPath = picked?.path ?? "";
    }
    if (!targetPath) return;
    await runAction(
      "mount-local",
      () => env.backend.call("boundless.mountLocal", { path: targetPath }),
      "无界工坊已成功挂载到百宝箱",
    );
  };

  const handlePickArchiveFile = async () => {
    const picked = await env.backend
      .call("host.pickFile", { title: "选择 Boundless 扩展包 (.zip)" })
      .catch(() => null);
    if (!picked?.path) return;
    setArchiveSource(picked.path);
    await runAction(
      "install-archive",
      () => env.backend.call("boundless.installArchive", { source: picked.path! }),
      "无界扩展包已安装并挂载",
    );
    setShowArchiveForm(false);
  };

  const handleInstallArchiveSource = async () => {
    const clean = archiveSource.trim();
    if (!clean) return;
    await runAction(
      "install-archive",
      () => env.backend.call("boundless.installArchive", { source: clean }),
      "无界扩展包已安装并挂载",
    );
    setShowArchiveForm(false);
  };

  const handleMountRemote = async () => {
    const clean = remoteUrl.trim();
    if (!clean) return;
    await runAction(
      "mount-remote",
      () =>
        env.backend.call("boundless.mountRemote", {
          url: clean,
          token: remoteToken.trim() || undefined,
        }),
      "已连接无界融合服务",
    );
    setShowRemoteForm(false);
  };

  const handleToggleWorkshop = async (workshopId: string) => {
    if (!snapshot?.manifest) return;
    const allIds = snapshot.manifest.workshops.map((w) => w.id);
    const currentEnabled =
      snapshot.enabledWorkshops.length > 0 ? new Set(snapshot.enabledWorkshops) : new Set(allIds);
    if (currentEnabled.has(workshopId)) {
      if (currentEnabled.size <= 1) {
        showMoteToast("至少保留 1 个工坊，或直接卸载无界模块", { tone: "warning" });
        return;
      }
      currentEnabled.delete(workshopId);
    } else {
      currentEnabled.add(workshopId);
    }
    await runAction("toggle-ws", () =>
      env.backend.call("boundless.setEnabledWorkshops", {
        workshopIds: Array.from(currentEnabled),
      }),
    );
  };

  const handleConfirmUninstall = async () => {
    setConfirmUninstallOpen(false);
    await runAction(
      "uninstall",
      () => env.backend.call("boundless.uninstall", {}),
      "已彻底卸载无界模块并移除全部挂载节点",
    );
    const detected = await env.backend.call("boundless.detectLocal", {}).catch(() => null);
    if (detected && typeof detected === "object") {
      setLocalHint(detected as BoundlessLocalDetection);
    }
  };

  const installed = Boolean(snapshot?.installed);
  const running = Boolean(snapshot?.running);
  const workshops = snapshot?.manifest?.workshops ?? [];
  const enabledSet = new Set(
    snapshot && snapshot.enabledWorkshops.length > 0
      ? snapshot.enabledWorkshops
      : workshops.map((w) => w.id),
  );

  return (
    <section
      data-testid="boundless-toolbox-section"
      className="rounded-[12px] p-4"
      style={{
        backgroundColor: "var(--mote-surface)",
        border: "1px solid var(--mote-border)",
        boxShadow: "var(--mote-shadow-card)",
      }}
    >
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex items-start gap-2.5 min-w-0">
          <span
            className="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-[9px]"
            style={{ backgroundColor: "var(--mote-accent-soft)", color: "var(--mote-accent)" }}
          >
            <Layers size={16} strokeWidth={1.85} />
          </span>
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="text-[14px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                无界融合模块 (Boundless)
              </h2>
              {installed ? (
                <MoteBadge tone={running ? "success" : "warning"} dot>
                  {running ? `运行中 v${snapshot?.version || "0.1.0"}` : "已暂停"}
                </MoteBadge>
              ) : (
                <MoteBadge tone="neutral">未挂载</MoteBadge>
              )}
              {installed && (
                <MoteBadge tone="accent">
                  {modeLabel(snapshot?.mode ?? "", Boolean(snapshot?.nativeBackend))}
                </MoteBadge>
              )}
            </div>
            <p className="mt-1 text-[12px] leading-[18px]" style={{ color: "var(--mote-text-secondary)" }}>
              {installed
                ? `已通过融合协议接入 ${workshops.length} 个独立重型工坊（视觉 / 文档 Office / 音视频 / 系统极客 / 引擎中心），支持按需固定到侧边栏或随时一键卸载。`
                : "将独立项目 Boundless（视觉 / 文档 Office / 音视频 / 系统极客 / 引擎中心）动态融合挂载进 Mote，零耦合、可按需固定侧栏与随时彻底卸载。"}
            </p>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-1.5 shrink-0">
          {!installed ? (
            <>
              {localHint?.found && (
                <MoteButton
                  size="sm"
                  variant="primary"
                  data-testid="boundless-quick-mount-btn"
                  disabled={busyAction !== null}
                  icon={
                    busyAction === "mount-local" ? (
                      <Loader2 size={12} className="animate-spin" />
                    ) : (
                      <Zap size={12} />
                    )
                  }
                  onClick={() => void handleMountLocalDir(localHint.sourcePath)}
                >
                  一键挂载本机无界
                </MoteButton>
              )}
              <MoteButton
                size="sm"
                variant="secondary"
                data-testid="boundless-mount-dir-btn"
                disabled={busyAction !== null}
                icon={<FolderOpen size={12} />}
                onClick={() => void handleMountLocalDir()}
              >
                选择本地目录
              </MoteButton>
              <MoteButton
                size="sm"
                variant="secondary"
                data-testid="boundless-archive-toggle-btn"
                disabled={busyAction !== null}
                icon={<PackagePlus size={12} />}
                onClick={() => {
                  setShowArchiveForm((v) => !v);
                  setShowRemoteForm(false);
                }}
              >
                安装扩展包
              </MoteButton>
              <MoteButton
                size="sm"
                variant="ghost"
                data-testid="boundless-remote-toggle-btn"
                disabled={busyAction !== null}
                icon={<Globe size={12} />}
                onClick={() => {
                  setShowRemoteForm((v) => !v);
                  setShowArchiveForm(false);
                }}
              >
                远程 / 开发地址
              </MoteButton>
            </>
          ) : (
            <>
              {running ? (
                <MoteButton
                  size="sm"
                  variant="secondary"
                  disabled={busyAction !== null}
                  icon={<Square size={11} />}
                  onClick={() =>
                    void runAction("stop", () => env.backend.call("boundless.stop", {}), "已暂停无界服务")
                  }
                >
                  暂停
                </MoteButton>
              ) : (
                <MoteButton
                  size="sm"
                  variant="primary"
                  disabled={busyAction !== null}
                  icon={<Play size={12} />}
                  onClick={() =>
                    void runAction("start", () => env.backend.call("boundless.start", {}), "无界服务已启动")
                  }
                >
                  启动引擎
                </MoteButton>
              )}
              <MoteButton
                size="sm"
                variant="ghost"
                disabled={busyAction !== null}
                icon={<RefreshCw size={12} className={busyAction === "restart" ? "animate-spin" : ""} />}
                onClick={() =>
                  void runAction("restart", () => env.backend.call("boundless.start", {}), "已刷新无界清单")
                }
              >
                重连
              </MoteButton>
              <MoteButton
                size="sm"
                variant="danger"
                data-testid="boundless-uninstall-btn"
                disabled={busyAction !== null}
                icon={<Trash2 size={12} />}
                onClick={() => setConfirmUninstallOpen(true)}
              >
                卸载无界模块
              </MoteButton>
            </>
          )}
        </div>
      </div>

      {snapshot?.lastError && (
        <div
          className="mt-3 rounded-[9px] px-3 py-2 text-[11px]"
          style={{
            backgroundColor: "var(--mote-danger-soft)",
            color: "var(--mote-danger)",
          }}
        >
          最近异常：{snapshot.lastError}
        </div>
      )}

      {!installed && localHint?.found && (
        <div
          className="mt-3 flex items-center justify-between gap-2 rounded-[9px] px-3 py-2 text-[11px]"
          style={{
            backgroundColor: "var(--mote-surface-subtle)",
            color: "var(--mote-text-secondary)",
          }}
        >
          <span className="truncate font-mono" title={localHint.sourcePath}>
            已自动探测本机 Boundless：{localHint.sourcePath}
          </span>
          <MoteBadge tone="accent">{localHint.kind === "pack" ? "已构建包" : "源码目录"}</MoteBadge>
        </div>
      )}

      {!installed && showArchiveForm && (
        <div
          className="mt-3 flex flex-wrap items-center gap-2 rounded-[10px] p-3"
          style={{
            backgroundColor: "var(--mote-surface-subtle)",
            border: "1px solid var(--mote-border)",
          }}
        >
          <input
            value={archiveSource}
            onChange={(e) => setArchiveSource(e.target.value)}
            placeholder="输入 .zip 本地路径或 https:// 下载地址..."
            className="h-8 min-w-[240px] flex-1 rounded-[8px] px-2.5 text-xs outline-none"
            style={{
              backgroundColor: "var(--mote-surface)",
              border: "1px solid var(--mote-border)",
              color: "var(--mote-text-primary)",
            }}
          />
          <MoteButton size="sm" variant="secondary" onClick={() => void handlePickArchiveFile()}>
            浏览 .zip
          </MoteButton>
          <MoteButton
            size="sm"
            variant="primary"
            disabled={!archiveSource.trim() || busyAction !== null}
            onClick={() => void handleInstallArchiveSource()}
          >
            安装并挂载
          </MoteButton>
        </div>
      )}

      {!installed && showRemoteForm && (
        <div
          className="mt-3 flex flex-wrap items-center gap-2 rounded-[10px] p-3"
          style={{
            backgroundColor: "var(--mote-surface-subtle)",
            border: "1px solid var(--mote-border)",
          }}
        >
          <input
            data-testid="boundless-remote-url-input"
            value={remoteUrl}
            onChange={(e) => setRemoteUrl(e.target.value)}
            placeholder="http://127.0.0.1:18280 或纯 Web 托管 URL"
            className="h-8 min-w-[220px] flex-1 rounded-[8px] px-2.5 font-mono text-xs outline-none"
            style={{
              backgroundColor: "var(--mote-surface)",
              border: "1px solid var(--mote-border)",
              color: "var(--mote-text-primary)",
            }}
          />
          <input
            value={remoteToken}
            onChange={(e) => setRemoteToken(e.target.value)}
            placeholder="可选会话 Token"
            className="h-8 w-[160px] rounded-[8px] px-2.5 font-mono text-xs outline-none"
            style={{
              backgroundColor: "var(--mote-surface)",
              border: "1px solid var(--mote-border)",
              color: "var(--mote-text-primary)",
            }}
          />
          <MoteButton
            size="sm"
            variant="primary"
            data-testid="boundless-remote-connect-btn"
            disabled={!remoteUrl.trim() || busyAction !== null}
            onClick={() => void handleMountRemote()}
          >
            连接挂载
          </MoteButton>
        </div>
      )}

      {installed && workshops.length > 0 && (
        <div className="mt-3 flex flex-wrap items-center gap-1.5">
          <span className="mr-1 text-[11px] font-medium" style={{ color: "var(--mote-text-tertiary)" }}>
            启用工坊：
          </span>
          {workshops.map((ws) => {
            const on = enabledSet.has(ws.id);
            return (
              <button
                key={ws.id}
                type="button"
                data-testid={`boundless-toggle-ws-${ws.id}`}
                aria-pressed={on}
                disabled={busyAction !== null}
                onClick={() => void handleToggleWorkshop(ws.id)}
                className="mote-focus-ring inline-flex h-7 items-center gap-1 rounded-full px-2.5 text-[11px] font-medium cursor-pointer transition-colors"
                style={{
                  backgroundColor: on ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                  color: on ? "var(--mote-accent)" : "var(--mote-text-tertiary)",
                  border: on ? "1px solid var(--mote-accent-ring)" : "1px solid var(--mote-border)",
                }}
              >
                {on && <Check size={11} strokeWidth={2.5} />}
                <span>{ws.shortLabel || ws.label}</span>
              </button>
            );
          })}
        </div>
      )}

      <MoteConfirmDialog
        open={confirmUninstallOpen}
        title="确认卸载无界融合模块？"
        description={
          snapshot?.mode === "local-dir"
            ? "卸载后将立即停止无界后台引擎，并从 Mote 侧边栏、百宝箱与命令面板彻底移除所有无界工坊节点（不会删除你硬盘上的外部本地仓库目录，也不会删除已下载的开源引擎二进制文件）。"
            : "卸载后将立即停止无界后台引擎、清理受管扩展包文件，并从 Mote 侧边栏、百宝箱与命令面板彻底移除所有无界工坊节点（已下载的开源引擎目录不受影响）。"
        }
        confirmLabel="彻底卸载"
        cancelLabel="取消"
        danger
        busy={busyAction === "uninstall"}
        onCancel={() => setConfirmUninstallOpen(false)}
        onConfirm={() => void handleConfirmUninstall()}
      />
    </section>
  );
};
