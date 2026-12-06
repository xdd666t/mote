import React, { useEffect, useState } from "react";
import { RotateCcw, Trash2 } from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { MoteBadge, MoteButton, MoteDialogFrame, showMoteToast } from "@mote/core-design-system";
import {
  formatRelativeTime,
  useAIStore,
  type RecycledAccountView,
  type SwitchHistoryEntry,
} from "@mote/ai-sdk";

export interface RecycleBinDialogProps {
  readonly open: boolean;
  readonly platform?: string;
  readonly onClose: () => void;
}

export const RecycleBinDialog: React.FC<RecycleBinDialogProps> = ({ open, platform, onClose }) => {
  const env = useAppEnvironment();
  const loadPlatform = useAIStore((s) => s.loadPlatform);
  const loadOverview = useAIStore((s) => s.loadOverview);
  const [items, setItems] = useState<readonly RecycledAccountView[]>([]);
  const [busy, setBusy] = useState(false);

  const load = async () => {
    try {
      const res = (await env.backend.call("ai.listRecycled", {
        platform: platform || undefined,
      })) as unknown as RecycledAccountView[];
      setItems(res ?? []);
    } catch {
      setItems([]);
    }
  };

  useEffect(() => {
    if (open) void load();
  }, [open, platform]);

  const handleRestore = async (item: RecycledAccountView) => {
    setBusy(true);
    try {
      await env.backend.call("ai.restoreRecycled", { recycleId: item.recycleId });
      await load();
      await loadPlatform(item.platform);
      void loadOverview();
      showMoteToast(`已恢复 ${item.label}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "恢复失败");
    } finally {
      setBusy(false);
    }
  };

  const handlePurge = async (recycleIds: string[]) => {
    setBusy(true);
    try {
      await env.backend.call("ai.purgeRecycled", { recycleIds });
      await load();
      void loadOverview();
      showMoteToast("已彻底清理选中记录");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "清理失败");
    } finally {
      setBusy(false);
    }
  };

  const handleEmpty = async () => {
    setBusy(true);
    try {
      await env.backend.call("ai.emptyRecycleBin", { platform: platform || undefined });
      await load();
      void loadOverview();
      showMoteToast("回收站已清空");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "清空失败");
    } finally {
      setBusy(false);
    }
  };

  return (
    <MoteDialogFrame
      open={open}
      onClose={onClose}
      title="账号回收站"
      subtitle="删除账号默认先移入回收站，可随时一键还原或彻底清除"
      size="lg"
      testId="ai-recycle-bin-dialog"
      footer={
        items.length > 0 ? (
          <MoteButton variant="danger" disabled={busy} icon={<Trash2 size={13} />} onClick={() => void handleEmpty()}>
            清空当前回收站
          </MoteButton>
        ) : undefined
      }
    >
      {items.length === 0 ? (
        <div className="py-10 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
          回收站为空
        </div>
      ) : (
        <div className="flex flex-col gap-2 text-xs">
          {items.map((item) => (
            <div
              key={item.recycleId}
              className="flex items-center justify-between gap-2 rounded-[12px] px-3.5 py-2.5"
              style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
            >
              <div className="min-w-0">
                <div className="flex items-center gap-2">
                  <span className="truncate font-medium">{item.label}</span>
                  <MoteBadge tone="neutral">{item.platform}</MoteBadge>
                  {item.planLabel && <MoteBadge tone="neutral">{item.planLabel}</MoteBadge>}
                </div>
                <div className="mt-0.5 text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                  删除于 {formatRelativeTime(item.deletedAt)}
                </div>
              </div>
              <div className="flex items-center gap-1.5">
                <MoteButton
                  size="sm"
                  variant="secondary"
                  disabled={busy}
                  icon={<RotateCcw size={12} />}
                  onClick={() => void handleRestore(item)}
                >
                  还原
                </MoteButton>
                <MoteButton
                  size="sm"
                  variant="ghost"
                  disabled={busy}
                  icon={<Trash2 size={12} />}
                  onClick={() => void handlePurge([item.recycleId])}
                />
              </div>
            </div>
          ))}
        </div>
      )}
    </MoteDialogFrame>
  );
};

export interface SwitchHistoryDialogProps {
  readonly open: boolean;
  readonly platform?: string;
  readonly onClose: () => void;
}

export const SwitchHistoryDialog: React.FC<SwitchHistoryDialogProps> = ({ open, platform, onClose }) => {
  const env = useAppEnvironment();
  const loadPlatform = useAIStore((s) => s.loadPlatform);
  const [items, setItems] = useState<readonly SwitchHistoryEntry[]>([]);
  const [busyId, setBusyId] = useState<string | null>(null);

  const load = async () => {
    try {
      const res = (await env.backend.call("ai.listSwitchHistory", {
        platform: platform || undefined,
      })) as unknown as SwitchHistoryEntry[];
      setItems(res ?? []);
    } catch {
      setItems([]);
    }
  };

  useEffect(() => {
    if (open) void load();
  }, [open, platform]);

  const handleRollback = async (entry: SwitchHistoryEntry) => {
    if (!entry.snapshotId) return;
    setBusyId(entry.id);
    try {
      await env.backend.call("ai.rollbackSwitch", { snapshotId: entry.snapshotId });
      await loadPlatform(entry.platform);
      showMoteToast(`已回滚至切换前快照 (${entry.accountLabel})`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "回滚失败");
    } finally {
      setBusyId(null);
    }
  };

  return (
    <MoteDialogFrame
      open={open}
      onClose={onClose}
      title="切号历史与快照回滚"
      subtitle="每次切号前自动保留加密配置快照，支持一键回滚本机客户端状态"
      size="lg"
      testId="ai-switch-history-dialog"
    >
      {items.length === 0 ? (
        <div className="py-10 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
          暂无切号历史记录
        </div>
      ) : (
        <div className="flex flex-col gap-2 text-xs">
          {items.map((item) => (
            <div
              key={item.id}
              className="flex items-center justify-between gap-2 rounded-[12px] px-3.5 py-2.5"
              style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
            >
              <div className="min-w-0">
                <div className="flex items-center gap-2">
                  <span className="truncate font-medium">{item.accountLabel}</span>
                  <MoteBadge tone="neutral">{item.platform}</MoteBadge>
                  <MoteBadge tone="neutral">{item.trigger || "manual"}</MoteBadge>
                </div>
                <div className="mt-0.5 text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                  {formatRelativeTime(item.createdAt)}
                  {item.writtenTarget ? ` · 目标: ${item.writtenTarget}` : ""}
                </div>
              </div>
              {item.canRollback && item.snapshotId && (
                <MoteButton
                  size="sm"
                  variant="secondary"
                  disabled={busyId === item.id}
                  icon={<RotateCcw size={12} />}
                  onClick={() => void handleRollback(item)}
                >
                  回滚快照
                </MoteButton>
              )}
            </div>
          ))}
        </div>
      )}
    </MoteDialogFrame>
  );
};
