import React, { useState } from "react";
import {
  Copy,
  Edit3,
  ExternalLink,
  Play,
  Plus,
  RotateCcw,
  ShieldCheck,
  Square,
  Trash2,
} from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { MoteBadge, MoteButton, showMoteToast } from "@mote/core-design-system";
import type { InstancePreflightReport, ManagedInstance, PlatformSnapshot } from "@mote/ai-sdk";

export interface InstancesPanelProps {
  readonly snapshot: PlatformSnapshot;
  readonly onCreateInstance: () => void;
  readonly onEditInstance: (instanceId: string) => void;
  readonly onReload: () => Promise<void>;
}

export const InstancesPanel: React.FC<InstancesPanelProps> = ({
  snapshot,
  onCreateInstance,
  onEditInstance,
  onReload,
}) => {
  const env = useAppEnvironment();
  const [busyId, setBusyId] = useState<string | null>(null);
  const [preflights, setPreflights] = useState<Record<string, InstancePreflightReport>>({});

  const accountLabel = (id?: string) => {
    if (!id) return "未绑定账号（独立登录）";
    const found = snapshot.accounts.find((a) => a.id === id);
    return found ? found.projection.title : id;
  };

  const runAction = async (id: string, fn: () => Promise<void>, okMsg: string) => {
    setBusyId(id);
    try {
      await fn();
      await onReload();
      if (okMsg) showMoteToast(okMsg);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "实例操作失败");
    } finally {
      setBusyId(null);
    }
  };

  const handlePreflight = async (inst: ManagedInstance) => {
    setBusyId(inst.id);
    try {
      const rep = (await env.backend.call("ai.preflightInstance", {
        id: inst.id,
        probeNetwork: true,
      })) as unknown as InstancePreflightReport;
      setPreflights((prev) => ({ ...prev, [inst.id]: rep }));
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "预检失败");
    } finally {
      setBusyId(null);
    }
  };

  return (
    <div className="flex flex-col gap-3" data-testid="ai-instances-panel">
      <div className="flex items-center justify-between gap-2">
        <div className="text-xs" style={{ color: "var(--mote-text-secondary)" }}>
          为 {snapshot.descriptor.displayName} 创建独立 UserDataDir、专属代理出口与设备指纹的隔离多开实例。
        </div>
        <MoteButton size="sm" variant="primary" icon={<Plus size={13} />} onClick={onCreateInstance}>
          新建隔离实例
        </MoteButton>
      </div>

      {snapshot.instances.length === 0 ? (
        <div
          className="flex flex-col items-center justify-center gap-2 rounded-[14px] py-12 text-xs"
          style={{ backgroundColor: "var(--mote-surface)", border: "1px dashed var(--mote-border-strong)", color: "var(--mote-text-tertiary)" }}
        >
          <span>尚未创建 {snapshot.descriptor.displayName} 隔离多开实例</span>
          <MoteButton size="sm" variant="secondary" icon={<Plus size={12} />} onClick={onCreateInstance}>
            创建第一个实例
          </MoteButton>
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
          {snapshot.instances.map((inst) => {
            const busy = busyId === inst.id;
            const rep = preflights[inst.id];
            return (
              <div
                key={inst.id}
                className="flex flex-col justify-between gap-3 rounded-[14px] p-4"
                style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
              >
                <div className="flex flex-col gap-1.5">
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-sm font-semibold">{inst.name}</span>
                    <MoteBadge tone={inst.running ? "success" : "neutral"}>
                      {inst.running ? `运行中 (PID ${inst.lastPid})` : "已停止"}
                    </MoteBadge>
                  </div>
                  <div className="text-xs" style={{ color: "var(--mote-text-secondary)" }}>
                    绑定账号: {accountLabel(inst.bindAccountId)}
                  </div>
                  <div className="flex flex-wrap gap-1.5 text-[11px]">
                    {inst.effectiveProxyLabel && <MoteBadge tone="neutral">代理: {inst.effectiveProxyLabel}</MoteBadge>}
                    {inst.fingerprintLabel && <MoteBadge tone="neutral">指纹: {inst.fingerprintLabel}</MoteBadge>}
                    {inst.targetVariant && <MoteBadge tone="neutral">渠道: {inst.targetVariant}</MoteBadge>}
                  </div>
                  {rep && (
                    <div
                      className="mt-1 flex flex-col gap-1 rounded-[10px] p-2.5 text-[11px]"
                      style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
                    >
                      <div className="font-semibold" style={{ color: rep.canStart ? "var(--mote-success)" : "var(--mote-danger)" }}>
                        {rep.canStart ? "预检通过，可隔离启动" : rep.blockingError || "存在阻断项"}
                      </div>
                      {rep.checks.map((c) => (
                        <div key={c.key} className="flex items-center justify-between gap-2">
                          <span>{c.label}</span>
                          <span style={{ color: c.status === "block" ? "var(--mote-danger)" : c.status === "warn" ? "var(--mote-warning)" : "var(--mote-success)" }}>
                            {c.message}
                          </span>
                        </div>
                      ))}
                    </div>
                  )}
                </div>

                <div
                  className="flex flex-wrap items-center justify-between gap-1.5 pt-2"
                  style={{ borderTop: "1px solid var(--mote-border)" }}
                >
                  <div className="flex items-center gap-1.5">
                    {inst.running ? (
                      <>
                        <MoteButton
                          size="sm"
                          variant="secondary"
                          disabled={busy}
                          icon={<ExternalLink size={12} />}
                          onClick={() => void runAction(inst.id, async () => { await env.backend.call("ai.focusInstance", { id: inst.id }); }, "")}
                        >
                          唤起窗口
                        </MoteButton>
                        <MoteButton
                          size="sm"
                          variant="danger"
                          disabled={busy}
                          icon={<Square size={12} />}
                          onClick={() => void runAction(inst.id, async () => { await env.backend.call("ai.stopInstance", { id: inst.id }); }, "已停止实例")}
                        >
                          停止
                        </MoteButton>
                      </>
                    ) : (
                      <MoteButton
                        size="sm"
                        variant="primary"
                        disabled={busy}
                        icon={<Play size={12} />}
                        onClick={() => void runAction(inst.id, async () => { await env.backend.call("ai.startInstance", { id: inst.id }); }, "实例已启动")}
                      >
                        启动
                      </MoteButton>
                    )}
                    <MoteButton
                      size="sm"
                      variant="ghost"
                      disabled={busy}
                      icon={<ShieldCheck size={12} />}
                      onClick={() => void handlePreflight(inst)}
                    >
                      预检
                    </MoteButton>
                  </div>

                  <div className="flex items-center gap-0.5">
                    <MoteButton size="sm" variant="ghost" title="编辑实例" icon={<Edit3 size={12} />} onClick={() => onEditInstance(inst.id)} />
                    <MoteButton
                      size="sm"
                      variant="ghost"
                      title="克隆实例"
                      disabled={busy}
                      icon={<Copy size={12} />}
                      onClick={() => void runAction(inst.id, async () => { await env.backend.call("ai.cloneInstance", { id: inst.id }); }, "已克隆实例")}
                    />
                    <MoteButton
                      size="sm"
                      variant="ghost"
                      title="重置隔离目录"
                      disabled={busy}
                      icon={<RotateCcw size={12} />}
                      onClick={() => void runAction(inst.id, async () => { await env.backend.call("ai.resetInstanceProfile", { id: inst.id, preserveEditorPrefs: true }); }, "已重置实例配置")}
                    />
                    <MoteButton
                      size="sm"
                      variant="ghost"
                      title="删除实例"
                      disabled={busy}
                      icon={<Trash2 size={12} />}
                      onClick={() => void runAction(inst.id, async () => { await env.backend.call("ai.deleteInstance", { id: inst.id }); }, "已删除实例")}
                    />
                  </div>
                </div>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
};
