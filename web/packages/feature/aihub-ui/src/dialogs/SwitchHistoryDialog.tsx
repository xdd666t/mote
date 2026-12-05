import React, { useEffect, useState } from "react";
import { AlertTriangle, RotateCcw } from "lucide-react";
import type { AIPlatformScope, SwitchHistoryEntry } from "../types";
import { MoteBadge, MoteButton, MoteDialogFrame } from "@mote/core-design-system";
import { AIHubTabScopes } from "../AIHubState";
import { PlatformLogoIcon, PlatformMetaMap, formatShortDateTime, maskIdentity } from "../platformMeta";

export interface SwitchHistoryDialogProps {
  readonly open: boolean;
  readonly privacyMode: boolean;
  readonly onClose: () => void;
  readonly onListHistory: (platform: AIPlatformScope) => Promise<readonly SwitchHistoryEntry[]>;
  readonly onRollback: (snapshotId: string) => Promise<boolean>;
}

export const SwitchHistoryDialog: React.FC<SwitchHistoryDialogProps> = ({
  open,
  privacyMode,
  onClose,
  onListHistory,
  onRollback,
}) => {
  const [filter, setFilter] = useState<AIPlatformScope>("all");
  const [entries, setEntries] = useState<readonly SwitchHistoryEntry[]>([]);
  const [loading, setLoading] = useState(false);
  const [confirmId, setConfirmId] = useState<string | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);

  const reload = async (plat: AIPlatformScope = filter) => {
    setLoading(true);
    try {
      setEntries(await onListHistory(plat));
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    if (!open) return;
    setConfirmId(null);
    void reload(filter);
  }, [open, filter]);

  return (
    <MoteDialogFrame
      open={open}
      onClose={onClose}
      title="切号审计历史与切前快照回滚"
      subtitle="每次切号覆盖本机凭据前都会自动留存滚动快照（最多 20 份），支持一键原子回滚"
      size="md"
      fixedHeight="490px"
      footer={
        <MoteButton variant="primary" onClick={onClose}>
          关闭
        </MoteButton>
      }
    >
      <div className="flex flex-col gap-3">
        <div className="flex flex-wrap items-center gap-1.5">
          {AIHubTabScopes.map((p) => (
            <button
              key={p}
              type="button"
              onClick={() => setFilter(p)}
              className="h-6 rounded-full px-2.5 text-[11px] font-medium cursor-pointer transition-colors"
              style={{
                backgroundColor: filter === p ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                color: filter === p ? "var(--mote-accent)" : "var(--mote-text-secondary)",
              }}
            >
              {p === "all" ? "全部平台" : PlatformMetaMap[p].label}
            </button>
          ))}
        </div>

        {loading ? (
          <div className="py-10 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
            正在加载切号记录...
          </div>
        ) : entries.length === 0 ? (
          <div className="py-12 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
            暂无切号记录
          </div>
        ) : (
          <div className="flex flex-col gap-2">
            {entries.map((h) => {
              const meta = PlatformMetaMap[h.platform] ?? PlatformMetaMap.codex;
              const isRolling = busyId === h.snapshotId;
              return (
                <div
                  key={h.id}
                  className="flex flex-col gap-1.5 rounded-[11px] px-3 py-2.5"
                  style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
                >
                  <div className="flex items-center justify-between gap-2">
                    <div className="flex min-w-0 items-center gap-2">
                      <span
                        className="flex h-6 w-6 shrink-0 items-center justify-center rounded-[7px]"
                        style={{ backgroundColor: meta.softBg, color: meta.accent }}
                      >
                        <PlatformLogoIcon platform={h.platform} size={13} />
                      </span>
                      <span className="truncate text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                        {maskIdentity(h.accountLabel, privacyMode)}
                      </span>
                      {h.trigger === "auto" && <MoteBadge tone="purple">自动守护</MoteBadge>}
                      {h.trigger === "tray" && <MoteBadge tone="accent">托盘切换</MoteBadge>}
                      {h.trigger === "floating" && <MoteBadge tone="accent">悬浮卡</MoteBadge>}
                      {h.restarted && <MoteBadge tone="success">已重启</MoteBadge>}
                      {h.wslSynced && <MoteBadge tone="accent">WSL已同步</MoteBadge>}
                    </div>
                    <span className="shrink-0 font-mono text-[10px] tabular-nums" style={{ color: "var(--mote-text-tertiary)" }}>
                      {formatShortDateTime(h.switchedAt)} ({h.durationMs}ms)
                    </span>
                  </div>

                  {h.autoReason && (
                    <div className="text-[11px] font-medium" style={{ color: "var(--mote-accent)" }}>
                      触发原因：{h.autoReason}
                    </div>
                  )}

                  <div className="truncate font-mono text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                    {h.writtenTarget}
                  </div>

                  {h.warning && (
                    <div className="flex items-center gap-1 text-[11px]" style={{ color: "var(--mote-warning)" }}>
                      <AlertTriangle size={11} className="shrink-0" />
                      <span>{h.warning}</span>
                    </div>
                  )}

                  {h.snapshotId && (
                    <div className="flex items-center justify-end gap-1.5 pt-0.5">
                      {confirmId === h.id ? (
                        <>
                          <MoteButton
                            size="sm"
                            variant="danger"
                            disabled={isRolling}
                            onClick={async () => {
                              setBusyId(h.snapshotId!);
                              try {
                                const ok = await onRollback(h.snapshotId!);
                                if (ok) {
                                  setConfirmId(null);
                                  await reload(filter);
                                }
                              } finally {
                                setBusyId(null);
                              }
                            }}
                          >
                            确认回滚本机凭据
                          </MoteButton>
                          <MoteButton size="sm" variant="ghost" onClick={() => setConfirmId(null)}>
                            取消
                          </MoteButton>
                        </>
                      ) : (
                        <MoteButton size="sm" variant="secondary" icon={<RotateCcw size={11} />} onClick={() => setConfirmId(h.id)}>
                          回滚切前状态
                        </MoteButton>
                      )}
                    </div>
                  )}
                </div>
              );
            })}
          </div>
        )}
      </div>
    </MoteDialogFrame>
  );
};
