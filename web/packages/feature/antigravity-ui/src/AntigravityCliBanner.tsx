import React, { useCallback, useEffect, useState } from "react";
import { Download, Loader2, Terminal, X } from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { MoteBadge, MoteButton, MoteProgressBar, showMoteToast } from "@mote/core-design-system";
import type { ProgressEvent } from "@mote/ai-sdk";
import type { AgyCLIInstallStatus } from "./types";

function isBusyPhase(phase?: string): boolean {
  return phase === "checking" || phase === "downloading" || phase === "verifying" || phase === "installing";
}

export const AntigravityCliBanner: React.FC = () => {
  const env = useAppEnvironment();
  const [status, setStatus] = useState<AgyCLIInstallStatus | null>(null);
  const [dismissed, setDismissed] = useState(false);
  const [starting, setStarting] = useState(false);

  const fetchStatus = useCallback(
    async (force: boolean) => {
      try {
        const res = (await env.backend.call("antigravity.cliStatus", {
          force,
        })) as unknown as AgyCLIInstallStatus;
        if (res && typeof res === "object") setStatus(res);
      } catch {
        // ignore
      }
    },
    [env.backend],
  );

  useEffect(() => {
    void fetchStatus(false);
    const unsub = env.backend.subscribe("ai.progress", (raw) => {
      const ev = raw as unknown as ProgressEvent;
      if (ev?.kind === "install_agy_cli") {
        void fetchStatus(ev.status === "completed" || ev.status === "failed");
      }
    });
    return () => unsub();
  }, [env.backend, fetchStatus]);

  const busy = starting || isBusyPhase(status?.phase);
  useEffect(() => {
    if (!busy) return;
    const timer = setInterval(() => void fetchStatus(false), 1000);
    return () => clearInterval(timer);
  }, [busy, fetchStatus]);

  if (!status || !status.supported || status.ready || dismissed) return null;

  const pct =
    status.totalBytes && status.totalBytes > 0
      ? Math.min(100, Math.round((status.receivedBytes / status.totalBytes) * 100))
      : 0;

  const handleInstall = async () => {
    setStarting(true);
    try {
      const res = (await env.backend.call("antigravity.installCli", {})) as unknown as AgyCLIInstallStatus;
      if (res) setStatus(res);
      showMoteToast("已启动官方 agy CLI 下载安装");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "启动 agy CLI 安装失败");
    } finally {
      setStarting(false);
    }
  };

  const handleCancel = async () => {
    try {
      const res = (await env.backend.call("antigravity.cancelCliInstall", {})) as unknown as AgyCLIInstallStatus;
      if (res) setStatus(res);
    } catch {
      // ignore
    }
  };

  return (
    <div
      data-testid="antigravity-cli-banner"
      className="flex flex-col gap-2 rounded-[14px] px-4 py-3 text-xs"
      style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <Terminal size={14} style={{ color: "var(--mote-accent)" }} />
          <span className="font-semibold">官方 agy CLI {status.state === "outdated" ? "可升级" : "未安装"}</span>
          <MoteBadge tone="neutral">最低要求 v{status.minimumVersion}</MoteBadge>
          {status.error && <span style={{ color: "var(--mote-danger)" }}>{status.error}</span>}
        </div>
        <div className="flex items-center gap-1.5">
          {busy ? (
            <MoteButton size="sm" variant="secondary" icon={<Loader2 size={12} className="animate-spin" />} onClick={() => void handleCancel()}>
              取消安装 ({status.phase})
            </MoteButton>
          ) : (
            <MoteButton size="sm" variant="primary" icon={<Download size={12} />} onClick={() => void handleInstall()}>
              一键安装 agy CLI
            </MoteButton>
          )}
          <MoteButton size="sm" variant="ghost" icon={<X size={12} />} onClick={() => setDismissed(true)} />
        </div>
      </div>
      {busy && <MoteProgressBar percent={pct} tone="accent" />}
    </div>
  );
};
