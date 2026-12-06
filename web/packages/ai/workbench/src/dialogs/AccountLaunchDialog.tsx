import React, { useState } from "react";
import { ArrowRightLeft, Play, Plus } from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { MoteBadge, MoteButton, MoteDialogFrame, MoteSwitch, showMoteToast } from "@mote/core-design-system";
import {
  useAIStore,
  type PlatformSnapshot,
  type PublicAccountEnvelope,
} from "@mote/ai-sdk";

export interface AccountLaunchDialogProps {
  readonly open: boolean;
  readonly snapshot?: PlatformSnapshot;
  readonly account?: PublicAccountEnvelope;
  readonly onCreateInstance: () => void;
  readonly onClose: () => void;
}

export const AccountLaunchDialog: React.FC<AccountLaunchDialogProps> = ({
  open,
  snapshot,
  account,
  onCreateInstance,
  onClose,
}) => {
  const env = useAppEnvironment();
  const switchAccount = useAIStore((s) => s.switchAccount);
  const loadPlatform = useAIStore((s) => s.loadPlatform);
  const [restartClient, setRestartClient] = useState(snapshot?.globalSettings.restartOnSwitch ?? true);
  const [busy, setBusy] = useState(false);

  if (!account || !snapshot) return null;

  const boundInstances = snapshot.instances.filter((i) => i.bindAccountId === account.id);

  const handleSwitchTarget = async (target?: string) => {
    setBusy(true);
    try {
      const res = await switchAccount({
        platform: account.platform,
        id: account.id,
        target,
        restartClient,
      });
      showMoteToast(res.message || `已切换至 ${res.accountLabel}`);
      onClose();
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "切号失败");
    } finally {
      setBusy(false);
    }
  };

  const handleStartInstance = async (instanceId: string) => {
    setBusy(true);
    try {
      await env.backend.call("ai.startInstance", { id: instanceId });
      await loadPlatform(account.platform);
      showMoteToast("隔离多开实例已启动");
      onClose();
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "启动实例失败");
    } finally {
      setBusy(false);
    }
  };

  return (
    <MoteDialogFrame
      open={open}
      onClose={onClose}
      title="切换或独立启动账号"
      subtitle={`${snapshot.descriptor.displayName} · ${account.projection.title}`}
      size="md"
      testId="ai-account-launch-dialog"
    >
      <div className="flex flex-col gap-4 text-xs">
        <section
          className="flex flex-col gap-3 rounded-[14px] p-3.5"
          style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
        >
          <div className="flex items-center justify-between">
            <span className="font-semibold">本机主客户端切号</span>
            <label className="flex items-center gap-2">
              <span style={{ color: "var(--mote-text-secondary)" }}>切号后自动重启客户端</span>
              <MoteSwitch checked={restartClient} onChange={setRestartClient} ariaLabel="切号后自动重启客户端" />
            </label>
          </div>
          <div className="flex flex-wrap gap-2">
            <MoteButton
              variant="primary"
              disabled={busy}
              icon={<ArrowRightLeft size={13} />}
              onClick={() => void handleSwitchTarget()}
            >
              写入默认客户端
            </MoteButton>
            {(snapshot.client.targets ?? []).map((t) => (
              <MoteButton
                key={t.id}
                variant="secondary"
                disabled={busy}
                onClick={() => void handleSwitchTarget(t.id)}
              >
                写入 {t.label}
              </MoteButton>
            ))}
          </div>
        </section>

        {snapshot.descriptor.supportsMulti && (
          <section
            className="flex flex-col gap-2.5 rounded-[14px] p-3.5"
            style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
          >
            <div className="flex items-center justify-between">
              <span className="font-semibold">绑定的隔离多开实例 ({boundInstances.length})</span>
              <MoteButton size="sm" variant="ghost" icon={<Plus size={12} />} onClick={onCreateInstance}>
                新建实例
              </MoteButton>
            </div>
            {boundInstances.length === 0 ? (
              <p style={{ color: "var(--mote-text-tertiary)" }}>
                此账号暂未绑定独立隔离实例。
              </p>
            ) : (
              boundInstances.map((inst) => (
                <div
                  key={inst.id}
                  className="flex items-center justify-between rounded-[10px] px-3 py-2"
                  style={{ backgroundColor: "var(--mote-surface)" }}
                >
                  <div className="flex items-center gap-2">
                    <span className="font-medium">{inst.name}</span>
                    <MoteBadge tone={inst.running ? "success" : "neutral"}>
                      {inst.running ? "运行中" : "已停止"}
                    </MoteBadge>
                  </div>
                  <MoteButton
                    size="sm"
                    variant="secondary"
                    disabled={busy}
                    icon={<Play size={12} />}
                    onClick={() => void handleStartInstance(inst.id)}
                  >
                    {inst.running ? "重新唤起" : "独立启动"}
                  </MoteButton>
                </div>
              ))
            )}
          </section>
        )}
      </div>
    </MoteDialogFrame>
  );
};
