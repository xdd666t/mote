import React, { useCallback, useEffect, useRef, useState } from "react";
import {
  ArrowUpCircle,
  Check,
  Download,
  FolderOpen,
  Globe,
  Layers,
  Loader2,
  MoreHorizontal,
  PackagePlus,
  Play,
  RefreshCw,
  Square,
  Trash2,
  X,
} from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import {
  MoteBadge,
  MoteConfirmDialog,
  MoteDropdownMenu,
  MoteDropdownMenuContent,
  MoteDropdownMenuItem,
  MoteDropdownMenuSeparator,
  MoteDropdownMenuTrigger,
  showMoteToast,
} from "@mote/core-design-system";
import { BoundlessUpgradeDialog } from "./BoundlessUpgradeDialog";
import {
  parseBoundlessStatusSnapshot,
  type BoundlessStatusSnapshot,
  type BoundlessUpdateStatus,
} from "./fusionBridge";
import { syncBoundlessSnapshotToRegistry } from "./registrySync";

interface PendingUpgradeParams {
  readonly source?: string;
  readonly expectedSha256?: string;
  readonly switchToManaged?: boolean;
}

function modeShortLabel(mode: string, nativeBackend: boolean): string {
  if (mode === "local-dir") return "本地";
  if (mode === "managed") return "托管包";
  if (mode === "remote-url") return nativeBackend ? "远程" : "纯Web";
  return "";
}

function formatProgressMB(bytes: number): string {
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

function buildCompactActionProgress(update?: BoundlessUpdateStatus, fallback = "处理中..."): string {
  if (!update) return fallback;
  switch (update.phase) {
    case "downloading":
      return update.progressPercent > 0 ? `${update.progressPercent}%` : "下载中...";
    case "verifying":
      return "校验中...";
    case "applying":
      return "切换中...";
    default:
      return fallback;
  }
}

function buildLiveUpgradeLabel(update: BoundlessUpdateStatus): string {
  switch (update.phase) {
    case "downloading":
      if (update.totalBytes > 0) {
        return `下载中 ${update.progressPercent}% (${formatProgressMB(update.downloadedBytes)} / ${formatProgressMB(update.totalBytes)})`;
      }
      if (update.downloadedBytes > 0) {
        return `下载中 ${formatProgressMB(update.downloadedBytes)}...`;
      }
      return "正在下载无界扩展包...";
    case "verifying":
      return "正在校验新版本运行态...";
    case "applying":
      return "正在热切换无界版本...";
    default:
      return "";
  }
}

export const BoundlessToolboxSection: React.FC = () => {
  const env = useAppEnvironment();
  const [snapshot, setSnapshot] = useState<BoundlessStatusSnapshot | null>(null);
  const [busyAction, setBusyAction] = useState<string | null>(null);
  const [showRemoteForm, setShowRemoteForm] = useState(false);
  const [remoteUrl, setRemoteUrl] = useState("http://127.0.0.1:18280");
  const [confirmUninstallOpen, setConfirmUninstallOpen] = useState(false);
  const [upgradeDialogOpen, setUpgradeDialogOpen] = useState(false);
  const [pendingForceUpgrade, setPendingForceUpgrade] = useState<PendingUpgradeParams | null>(null);
  const suppressBroadcastErrRef = useRef(false);
  const lastToastedErrRef = useRef("");

  const ackInitialPins = useCallback(
    (installId: string) => {
      void env.backend.call("boundless.ackInitialPins", { installId }).catch(() => {});
    },
    [env.backend],
  );

  const applySnapshot = useCallback((raw: unknown, toastAsyncError = false) => {
    const parsed = parseBoundlessStatusSnapshot(raw);
    setSnapshot(parsed);
    syncBoundlessSnapshotToRegistry(parsed, ackInitialPins);
    if (toastAsyncError && !suppressBroadcastErrRef.current && parsed.lastError) {
      if (parsed.lastError !== lastToastedErrRef.current) {
        lastToastedErrRef.current = parsed.lastError;
        showMoteToast(parsed.lastError, { tone: "error" });
      }
    } else if (!parsed.lastError) {
      lastToastedErrRef.current = "";
    }
    return parsed;
  }, [ackInitialPins]);

  useEffect(() => {
    let cancelled = false;
    void env.backend
      .call("boundless.status", {})
      .then((raw) => {
        if (!cancelled) applySnapshot(raw, false);
      })
      .catch(() => {});

    const unsub = env.backend.subscribe("boundless.updated", (payload) => {
      applySnapshot(payload, true);
    });
    return () => {
      cancelled = true;
      unsub();
    };
  }, [applySnapshot, env.backend]);

  const runAction = async (
    actionKey: string,
    task: () => Promise<unknown>,
    successMsg?: string,
  ): Promise<BoundlessStatusSnapshot | null> => {
    setBusyAction(actionKey);
    suppressBroadcastErrRef.current = true;
    try {
      const res = await task();
      const parsed = applySnapshot(res, false);
      if (successMsg) {
        showMoteToast(successMsg, { tone: "success" });
      }
      return parsed;
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      lastToastedErrRef.current = msg;
      showMoteToast(`操作失败：${msg}`, { tone: "error" });
      return null;
    } finally {
      suppressBroadcastErrRef.current = false;
      setBusyAction(null);
    }
  };

  const executeUpgrade = async (params: PendingUpgradeParams, force = false) => {
    setUpgradeDialogOpen(false);
    setPendingForceUpgrade(null);
    setBusyAction("upgrade");
    suppressBroadcastErrRef.current = true;
    try {
      const res = await env.backend.call("boundless.upgrade", {
        source: params.source,
        expectedSha256: params.expectedSha256,
        switchToManaged: params.switchToManaged,
        force,
      });
      const parsed = applySnapshot(res, false);
      showMoteToast(
        parsed.version ? `无界工坊已更新至 v${parsed.version}` : "无界工坊已完成升级",
        { tone: "success" },
      );
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      if (!force && msg.includes("BOUNDLESS_ACTIVE_JOBS")) {
        setPendingForceUpgrade(params);
        return;
      }
      lastToastedErrRef.current = msg;
      showMoteToast(`升级失败：${msg}`, { tone: "error" });
    } finally {
      suppressBroadcastErrRef.current = false;
      setBusyAction(null);
    }
  };

  const handleDirectInstall = async () => {
    await runAction(
      "install",
      () => env.backend.call("boundless.install", {}),
      "无界工坊已安装并挂载至百宝箱",
    );
  };

  const handleCheckUpdate = async () => {
    const parsed = await runAction("check-update", () =>
      env.backend.call("boundless.checkUpdate", { manual: true }),
    );
    if (!parsed) return;
    if (parsed.update.hasUpdate) {
      setUpgradeDialogOpen(true);
    } else {
      showMoteToast(
        parsed.update.message || `无界工坊已是最新版本 (v${parsed.version || "0.1.0"})`,
        { tone: "info" },
      );
    }
  };

  const handleSkipUpdate = async (version: string) => {
    const parsed = await runAction(
      "skip-update",
      () => env.backend.call("boundless.skipUpdate", { version }),
      `已跳过无界 v${version} 更新`,
    );
    if (parsed) {
      setUpgradeDialogOpen(false);
    }
  };

  const handlePickLocalDir = async () => {
    const picked = await env.backend
      .call("host.pickDirectory", { title: "选择无界（Boundless）本地目录" })
      .catch(() => null);
    if (!picked?.path) return;
    await runAction(
      "mount-local",
      () => env.backend.call("boundless.mountLocal", { path: picked.path! }),
      "无界工坊已挂载至百宝箱",
    );
  };

  const handlePickArchiveFile = async (forUpgrade: boolean) => {
    const picked = await env.backend
      .call("host.pickFile", {
        title: forUpgrade ? "选择无界新版本扩展包 (.zip)" : "选择无界扩展包 (.zip)",
      })
      .catch(() => null);
    if (!picked?.path) return;
    if (forUpgrade) {
      await executeUpgrade({ source: picked.path }, false);
      return;
    }
    await runAction(
      "install-archive",
      () => env.backend.call("boundless.installArchive", { source: picked.path! }),
      "无界扩展包已安装并挂载",
    );
  };

  const handleMountRemote = async () => {
    const clean = remoteUrl.trim();
    if (!clean) return;
    await runAction(
      "mount-remote",
      () => env.backend.call("boundless.mountRemote", { url: clean }),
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
      "已彻底卸载无界模块并移除全部节点",
    );
  };

  const installed = Boolean(snapshot?.installed);
  const running = Boolean(snapshot?.running);
  const workshops = snapshot?.manifest?.workshops ?? [];
  const enabledSet = new Set(
    snapshot && snapshot.enabledWorkshops.length > 0
      ? snapshot.enabledWorkshops
      : workshops.map((w) => w.id),
  );
  const update = snapshot?.update;
  const isUpgrading =
    update?.phase === "downloading" || update?.phase === "verifying" || update?.phase === "applying";
  const hasActionableUpdate =
    installed && !isUpgrading && Boolean(update?.hasUpdate) && update?.phase === "available";
  const liveProgressText = isUpgrading && update ? buildLiveUpgradeLabel(update) : "";
  const isBusy = busyAction !== null || isUpgrading;

  return (
    <section
      data-testid="boundless-toolbox-section"
      className="relative overflow-hidden rounded-[10px] px-3 py-2"
      style={{
        backgroundColor: "var(--mote-surface)",
        border: "1px solid var(--mote-border)",
        boxShadow: "var(--mote-shadow-card)",
      }}
    >
      <div className="flex h-7 items-center justify-between gap-3">
        <div className="flex min-w-0 flex-1 items-center gap-2">
          <span
            className="inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-[7px]"
            style={{ backgroundColor: "var(--mote-accent-soft)", color: "var(--mote-accent)" }}
          >
            <Layers size={13} strokeWidth={2} />
          </span>
          <span
            className="shrink-0 whitespace-nowrap text-[13px] font-semibold leading-none"
            style={{ color: "var(--mote-text-primary)" }}
          >
            无界工坊
          </span>
          <span className="shrink-0">
            {installed ? (
              <MoteBadge tone={running ? "success" : "warning"} dot>
                {running ? `v${snapshot?.version || "0.1.0"}` : "已暂停"}
              </MoteBadge>
            ) : (
              <MoteBadge tone="neutral">未安装</MoteBadge>
            )}
          </span>
          <span
            className="hidden min-w-0 truncate whitespace-nowrap tabular-nums text-[11px] leading-none sm:inline"
            style={{ color: isUpgrading ? "var(--mote-accent)" : "var(--mote-text-tertiary)" }}
          >
            {liveProgressText
              ? liveProgressText
              : installed
                ? `${enabledSet.size}/${workshops.length} 个工坊 · ${modeShortLabel(snapshot?.mode ?? "", Boolean(snapshot?.nativeBackend))}`
                : "视觉 · Office · 音视频 · 极客 · 引擎中心，按需安装与卸载"}
          </span>
        </div>

        <div className="flex h-7 shrink-0 items-center gap-1">
          {!installed ? (
            <>
              <button
                type="button"
                data-testid="boundless-install-btn"
                disabled={isBusy}
                onClick={() => void handleDirectInstall()}
                className="mote-focus-ring inline-flex h-7 shrink-0 items-center gap-1 whitespace-nowrap tabular-nums rounded-[7px] px-2.5 text-[11px] font-medium cursor-pointer transition-all hover:brightness-95 active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-50"
                style={{
                  backgroundColor: "var(--mote-accent)",
                  color: "var(--mote-on-accent)",
                }}
              >
                {busyAction === "install" || isUpgrading ? (
                  <Loader2 size={11} className="animate-spin" />
                ) : (
                  <Download size={11} strokeWidth={2.2} />
                )}
                <span>
                  {busyAction === "install" || isUpgrading
                    ? buildCompactActionProgress(update, "安装中...")
                    : "安装"}
                </span>
              </button>

              <MoteDropdownMenu>
                <MoteDropdownMenuTrigger asChild>
                  <button
                    type="button"
                    aria-label="更多安装方式"
                    title="更多安装方式"
                    disabled={isBusy}
                    className="mote-focus-ring inline-flex h-7 w-7 items-center justify-center rounded-[7px] cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)] disabled:opacity-45"
                    style={{ color: "var(--mote-text-tertiary)" }}
                  >
                    <MoreHorizontal size={14} />
                  </button>
                </MoteDropdownMenuTrigger>
                <MoteDropdownMenuContent align="end">
                  <MoteDropdownMenuItem onSelect={() => void handlePickLocalDir()}>
                    <span className="flex items-center gap-2">
                      <FolderOpen size={12} /> 选择本地目录
                    </span>
                  </MoteDropdownMenuItem>
                  <MoteDropdownMenuItem onSelect={() => void handlePickArchiveFile(false)}>
                    <span className="flex items-center gap-2">
                      <PackagePlus size={12} /> 导入 .zip 扩展包
                    </span>
                  </MoteDropdownMenuItem>
                  <MoteDropdownMenuItem onSelect={() => setShowRemoteForm((v) => !v)}>
                    <span className="flex items-center gap-2">
                      <Globe size={12} /> 连接远程地址
                    </span>
                  </MoteDropdownMenuItem>
                </MoteDropdownMenuContent>
              </MoteDropdownMenu>
            </>
          ) : (
            <>
              {hasActionableUpdate && update?.latestVersion && (
                <button
                  type="button"
                  data-testid="boundless-upgrade-btn"
                  disabled={isBusy}
                  onClick={() => setUpgradeDialogOpen(true)}
                  className="mote-focus-ring inline-flex h-7 items-center gap-1 rounded-[7px] px-2 text-[11px] font-medium cursor-pointer transition-all hover:brightness-95 active:scale-[0.98] disabled:opacity-50"
                  style={{
                    backgroundColor: "var(--mote-accent)",
                    color: "var(--mote-on-accent)",
                  }}
                >
                  <ArrowUpCircle size={11} strokeWidth={2.2} />
                  <span>升级 v{update.latestVersion}</span>
                </button>
              )}

              {!running && !isUpgrading && (
                <button
                  type="button"
                  disabled={isBusy}
                  onClick={() =>
                    void runAction("start", () => env.backend.call("boundless.start", {}), "无界服务已启动")
                  }
                  className="mote-focus-ring inline-flex h-7 items-center gap-1 rounded-[7px] px-2.5 text-[11px] font-medium cursor-pointer transition-all hover:brightness-95 disabled:opacity-50"
                  style={{
                    backgroundColor: "var(--mote-accent)",
                    color: "var(--mote-on-accent)",
                  }}
                >
                  <Play size={11} />
                  <span>启动</span>
                </button>
              )}

              <MoteDropdownMenu>
                <MoteDropdownMenuTrigger asChild>
                  <button
                    type="button"
                    data-testid="boundless-manage-menu-btn"
                    aria-label="管理无界工坊"
                    title="管理启用的无界工坊、检查更新与服务"
                    disabled={isBusy}
                    className="mote-focus-ring inline-flex h-7 w-7 items-center justify-center rounded-[7px] cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)] disabled:opacity-45"
                    style={{ color: "var(--mote-text-secondary)" }}
                  >
                    {busyAction === "check-update" || isUpgrading ? (
                      <Loader2 size={13} className="animate-spin" />
                    ) : (
                      <MoreHorizontal size={14} />
                    )}
                  </button>
                </MoteDropdownMenuTrigger>
                <MoteDropdownMenuContent align="end">
                  {workshops.map((ws) => {
                    const on = enabledSet.has(ws.id);
                    return (
                      <MoteDropdownMenuItem
                        key={ws.id}
                        onSelect={() => void handleToggleWorkshop(ws.id)}
                      >
                        <span>{ws.shortLabel || ws.label}</span>
                        {on && <Check size={12} style={{ color: "var(--mote-accent)" }} />}
                      </MoteDropdownMenuItem>
                    );
                  })}
                  {workshops.length > 0 && <MoteDropdownMenuSeparator />}
                  <MoteDropdownMenuItem onSelect={() => void handleCheckUpdate()}>
                    <span className="flex items-center gap-2">
                      <ArrowUpCircle size={11} /> 检查更新
                    </span>
                  </MoteDropdownMenuItem>
                  <MoteDropdownMenuItem onSelect={() => void handlePickArchiveFile(true)}>
                    <span className="flex items-center gap-2">
                      <PackagePlus size={11} /> 导入 .zip 升级
                    </span>
                  </MoteDropdownMenuItem>
                  <MoteDropdownMenuSeparator />
                  {running && (
                    <MoteDropdownMenuItem
                      onSelect={() =>
                        void runAction("stop", () => env.backend.call("boundless.stop", {}), "已暂停无界服务")
                      }
                    >
                      <span className="flex items-center gap-2">
                        <Square size={11} /> 暂停引擎
                      </span>
                    </MoteDropdownMenuItem>
                  )}
                  <MoteDropdownMenuItem
                    onSelect={() =>
                      void runAction("restart", () => env.backend.call("boundless.start", {}), "已刷新无界清单")
                    }
                  >
                    <span className="flex items-center gap-2">
                      <RefreshCw size={11} /> 重连刷新
                    </span>
                  </MoteDropdownMenuItem>
                </MoteDropdownMenuContent>
              </MoteDropdownMenu>

              <button
                type="button"
                data-testid="boundless-uninstall-btn"
                disabled={isBusy}
                onClick={() => setConfirmUninstallOpen(true)}
                className="mote-focus-ring inline-flex h-7 items-center gap-1 rounded-[7px] px-2 text-[11px] font-medium cursor-pointer transition-colors hover:brightness-95 disabled:opacity-50"
                style={{
                  backgroundColor: "var(--mote-danger-soft)",
                  color: "var(--mote-danger)",
                }}
              >
                <Trash2 size={11} />
                <span>卸载</span>
              </button>
            </>
          )}
        </div>
      </div>

      {isUpgrading && update && (
        <div
          data-testid="boundless-progress-bar"
          aria-hidden="true"
          className="pointer-events-none absolute inset-x-0 bottom-0 h-[2px] overflow-hidden"
          style={{ backgroundColor: "var(--mote-border)" }}
        >
          <div
            className="h-full transition-[width] duration-150"
            style={{
              backgroundColor: "var(--mote-accent)",
              width: `${update.phase === "downloading" ? Math.max(6, update.progressPercent) : 100}%`,
            }}
          />
        </div>
      )}

      {!installed && showRemoteForm && (
        <div
          className="mt-2 flex items-center gap-1.5 border-t pt-2"
          style={{ borderColor: "var(--mote-border)" }}
        >
          <input
            data-testid="boundless-remote-url-input"
            value={remoteUrl}
            onChange={(e) => setRemoteUrl(e.target.value)}
            placeholder="http://127.0.0.1:18280"
            className="h-7 min-w-0 flex-1 rounded-[7px] px-2 font-mono text-[11px] outline-none"
            style={{
              backgroundColor: "var(--mote-surface-subtle)",
              border: "1px solid var(--mote-border)",
              color: "var(--mote-text-primary)",
            }}
          />
          <button
            type="button"
            disabled={!remoteUrl.trim() || isBusy}
            onClick={() => void handleMountRemote()}
            className="mote-focus-ring inline-flex h-7 items-center rounded-[7px] px-2.5 text-[11px] font-medium cursor-pointer disabled:opacity-45"
            style={{ backgroundColor: "var(--mote-accent)", color: "var(--mote-on-accent)" }}
          >
            连接
          </button>
          <button
            type="button"
            aria-label="关闭"
            onClick={() => setShowRemoteForm(false)}
            className="inline-flex h-7 w-7 items-center justify-center rounded-[7px] cursor-pointer hover:bg-[var(--mote-surface-subtle)]"
            style={{ color: "var(--mote-text-tertiary)" }}
          >
            <X size={12} />
          </button>
        </div>
      )}

      {update && (
        <BoundlessUpgradeDialog
          open={upgradeDialogOpen}
          mode={snapshot?.mode ?? "managed"}
          currentVersion={snapshot?.version ?? ""}
          update={update}
          busy={busyAction === "upgrade" || isUpgrading}
          onClose={() => setUpgradeDialogOpen(false)}
          onConfirmUpgrade={(switchToManaged) => void executeUpgrade({ switchToManaged }, false)}
          onSkipVersion={(ver) => void handleSkipUpdate(ver)}
          onOpenReleaseUrl={(url) => void env.backend.call("host.openExternal", { url }).catch(() => {})}
        />
      )}

      <MoteConfirmDialog
        open={pendingForceUpgrade !== null}
        title="无界工坊有运行中的后台任务"
        description="检测到无界工坊正在执行任务（如音视频压制、OCR 或引擎下载）。强制升级将中断当前任务并重启无界引擎，确认继续吗？"
        confirmLabel="强制升级"
        cancelLabel="暂不升级"
        danger
        busy={busyAction === "upgrade"}
        onCancel={() => setPendingForceUpgrade(null)}
        onConfirm={() => {
          if (pendingForceUpgrade) {
            void executeUpgrade(pendingForceUpgrade, true);
          }
        }}
      />

      <MoteConfirmDialog
        open={confirmUninstallOpen}
        title="确认卸载无界工坊？"
        description={
          snapshot?.mode === "local-dir"
            ? "卸载后将停止无界引擎，并立即移除侧边栏、百宝箱与命令面板中的全部无界节点（不删除外部本地仓库与已下载的开源引擎）。"
            : "卸载后将停止无界引擎、清理受管扩展包，并立即移除侧边栏、百宝箱与命令面板中的全部无界节点（已下载的开源引擎不受影响）。"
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
