import React, { useEffect, useState } from "react";
import { Download, RotateCcw, Trash2 } from "lucide-react";
import type { AIPlatformScope, RecycledAccountView } from "../types";
import { MoteBadge, MoteButton, MoteDialogFrame, MoteIconButton } from "@mote/core-design-system";
import { AIHubTabScopes } from "../AIHubState";
import { PlatformLogoIcon, PlatformMetaMap, formatShortDateTime, maskIdentity } from "../platformMeta";

export interface RecycleBinDialogProps {
  readonly open: boolean;
  readonly privacyMode: boolean;
  readonly onClose: () => void;
  readonly onListRecycled: (platform: AIPlatformScope) => Promise<readonly RecycledAccountView[]>;
  readonly onRestore: (recycleId: string) => Promise<boolean>;
  readonly onExportRecycled: (recycleIds?: string[]) => Promise<boolean>;
  readonly onPurge: (recycleIds: string[]) => Promise<boolean>;
  readonly onEmpty: (platform: AIPlatformScope) => Promise<boolean>;
}

export const RecycleBinDialog: React.FC<RecycleBinDialogProps> = ({
  open,
  privacyMode,
  onClose,
  onListRecycled,
  onRestore,
  onExportRecycled,
  onPurge,
  onEmpty,
}) => {
  const [filter, setFilter] = useState<AIPlatformScope>("all");
  const [entries, setEntries] = useState<readonly RecycledAccountView[]>([]);
  const [loading, setLoading] = useState(false);
  const [confirmEmpty, setConfirmEmpty] = useState(false);

  const reload = async (plat: AIPlatformScope = filter) => {
    setLoading(true);
    try {
      setEntries(await onListRecycled(plat));
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    if (!open) return;
    setConfirmEmpty(false);
    void reload(filter);
  }, [open, filter]);

  return (
    <MoteDialogFrame
      open={open}
      onClose={onClose}
      title="加密回收站"
      subtitle="删除的账号会保留完整加密凭据副本，可随时无损恢复；导出按钮默认仅复制零凭据脱敏清单"
      size="md"
      fixedHeight="490px"
      footer={
        <div className="flex w-full items-center justify-between gap-2">
          <div className="flex items-center gap-1.5">
            {entries.length > 0 && (
              <>
                <MoteButton size="sm" variant="secondary" icon={<Download size={12} />} onClick={() => void onExportRecycled()}>
                  复制脱敏清单
                </MoteButton>
                {confirmEmpty ? (
                  <MoteButton
                    size="sm"
                    variant="danger"
                    onClick={async () => {
                      await onEmpty(filter);
                      setConfirmEmpty(false);
                      await reload(filter);
                    }}
                  >
                    确认永久清空 ({entries.length})
                  </MoteButton>
                ) : (
                  <MoteButton size="sm" variant="ghost" onClick={() => setConfirmEmpty(true)}>
                    清空回收站
                  </MoteButton>
                )}
              </>
            )}
          </div>
          <MoteButton variant="primary" onClick={onClose}>
            关闭
          </MoteButton>
        </div>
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
            正在加载回收站...
          </div>
        ) : entries.length === 0 ? (
          <div
            data-testid="recycle-bin-empty"
            className="py-12 text-center text-xs"
            style={{ color: "var(--mote-text-tertiary)" }}
          >
            回收站为空
          </div>
        ) : (
          <div className="flex flex-col gap-2">
            {entries.map((item) => {
              const meta = PlatformMetaMap[item.platform];
              return (
                <div
                  key={item.recycleId}
                  data-testid={`recycle-item-${item.accountId}`}
                  className="flex items-center justify-between gap-2 rounded-[11px] px-3 py-2.5"
                  style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
                >
                  <div className="flex min-w-0 items-center gap-2.5">
                    <span
                      className="flex h-7 w-7 shrink-0 items-center justify-center rounded-[8px]"
                      style={{ backgroundColor: meta.softBg, color: meta.accent }}
                    >
                      <PlatformLogoIcon platform={item.platform} size={14} />
                    </span>
                    <div className="min-w-0">
                      <div className="flex items-center gap-1.5">
                        <span className="truncate text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                          {maskIdentity(item.label, privacyMode)}
                        </span>
                        {item.planLabel && <MoteBadge tone="neutral">{item.planLabel}</MoteBadge>}
                      </div>
                      <div className="font-mono text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                        {meta.label} · 移入于 {formatShortDateTime(item.deletedAt)}
                      </div>
                    </div>
                  </div>
                  <div className="flex shrink-0 items-center gap-1">
                    <MoteButton
                      size="sm"
                      variant="secondary"
                      icon={<RotateCcw size={11} />}
                      onClick={() => void onRestore(item.recycleId).then((ok) => { if (ok) void reload(filter); })}
                    >
                      恢复
                    </MoteButton>
                    <MoteIconButton
                      size="sm"
                      title="复制脱敏清单并永久销毁"
                      aria-label="复制脱敏清单并永久销毁"
                      onClick={async () => {
                        const exported = await onExportRecycled([item.recycleId]);
                        if (exported) {
                          await onPurge([item.recycleId]);
                          await reload(filter);
                        }
                      }}
                    >
                      <Download size={12} />
                    </MoteIconButton>
                    <MoteIconButton
                      size="sm"
                      variant="danger"
                      title="永久销毁"
                      aria-label="永久销毁"
                      onClick={() => void onPurge([item.recycleId]).then((ok) => { if (ok) void reload(filter); })}
                    >
                      <Trash2 size={12} />
                    </MoteIconButton>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </div>
    </MoteDialogFrame>
  );
};
