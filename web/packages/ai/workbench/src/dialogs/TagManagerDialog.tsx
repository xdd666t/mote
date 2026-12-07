import React, { useEffect, useMemo, useState } from "react";
import { Check, Edit3, Plus, Trash2, X } from "lucide-react";
import type { AppEnvironment } from "@mote/app-desktop-ipc";
import { MoteButton, MoteDialogFrame, MoteIconButton, MoteInput } from "@mote/core-design-system";
import {
  AITraceKeys,
  getAIPlatformPlugin,
  getAllAIPlatformPlugins,
  type AccountTag,
} from "@mote/ai-sdk";

export interface TagManagerDialogProps {
  readonly open: boolean;
  readonly initialPlatform: string;
  readonly traceManager?: AppEnvironment["traceManager"];
  readonly tags: readonly AccountTag[];
  readonly tagUsageCountsByPlatform: Readonly<Record<string, Readonly<Record<string, number>>>>;
  readonly onClose: () => void;
  readonly onUpsertTag: (platform: string, name: string, id?: string) => Promise<string | null>;
  readonly onDeleteTag: (platform: string, id: string) => Promise<void>;
}

export const TagManagerDialog: React.FC<TagManagerDialogProps> = ({
  open,
  initialPlatform,
  traceManager,
  tags,
  tagUsageCountsByPlatform,
  onClose,
  onUpsertTag,
  onDeleteTag,
}) => {
  const plugins = getAllAIPlatformPlugins();
  const resolvePlatform = () => {
    const saved = traceManager?.get(AITraceKeys.aiTagManagerPlatform)?.trim().toLowerCase() ?? "";
    if (initialPlatform && plugins.some((p) => p.id === initialPlatform)) {
      return initialPlatform;
    }
    if (saved && plugins.some((p) => p.id === saved)) return saved;
    return plugins[0]?.id || "";
  };
  const [platform, setPlatformState] = useState<string>(resolvePlatform);
  const setPlatform = (next: string) => {
    setPlatformState(next);
    if (next) traceManager?.set(AITraceKeys.aiTagManagerPlatform, next);
  };
  const [newName, setNewName] = useState("");
  const [editingId, setEditingId] = useState<string | null>(null);
  const [editingName, setEditingName] = useState("");
  const [pendingDeleteId, setPendingDeleteId] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (!open) return;
    setPlatformState(resolvePlatform());
    setNewName("");
    setEditingId(null);
    setEditingName("");
    setPendingDeleteId(null);
  }, [open, initialPlatform]);

  const scoped = useMemo(
    () =>
      tags
        .filter((t) => t.platform === platform)
        .slice()
        .sort((a, b) => a.order - b.order || a.createdAt - b.createdAt),
    [tags, platform],
  );

  const counts = tagUsageCountsByPlatform[platform] ?? {};
  const activeLabel = getAIPlatformPlugin(platform)?.displayName ?? platform;

  const handleCreate = async () => {
    const trimmed = newName.trim().replace(/^#+/, "").trim();
    if (!trimmed || !platform) return;
    setSaving(true);
    try {
      const created = await onUpsertTag(platform, trimmed);
      if (created) setNewName("");
    } finally {
      setSaving(false);
    }
  };

  const handleRename = async (id: string) => {
    const trimmed = editingName.trim().replace(/^#+/, "").trim();
    if (!trimmed || !platform) return;
    setSaving(true);
    try {
      const saved = await onUpsertTag(platform, trimmed, id);
      if (saved) {
        setEditingId(null);
        setEditingName("");
      }
    } finally {
      setSaving(false);
    }
  };

  const handleConfirmDelete = async (id: string) => {
    if (!platform) return;
    setSaving(true);
    try {
      await onDeleteTag(platform, id);
      setPendingDeleteId(null);
    } finally {
      setSaving(false);
    }
  };

  return (
    <MoteDialogFrame
      open={open}
      onClose={onClose}
      title="自定义标签管理"
      subtitle="按平台维护标签库；新增即时可用，删除会从该平台所有账号一并移除标签（不删除账号）"
      size="sm"
      fixedHeight="460px"
    >
      <div className="flex flex-col gap-3.5" data-testid="tag-manager-dialog">
        <div className="flex flex-wrap gap-1.5">
          {plugins.map((p) => (
            <button
              key={p.id}
              type="button"
              data-testid={`tag-manager-platform-${p.id}`}
              onClick={() => {
                setPlatform(p.id);
                setEditingId(null);
                setPendingDeleteId(null);
              }}
              className="h-7 rounded-[8px] px-2.5 text-xs font-semibold cursor-pointer transition-colors"
              style={{
                backgroundColor:
                  platform === p.id ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                color: platform === p.id ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                border:
                  platform === p.id
                    ? "1px solid var(--mote-accent)"
                    : "1px solid var(--mote-border)",
              }}
            >
              {p.displayName}
            </button>
          ))}
        </div>

        <div className="flex items-center gap-2">
          <div className="flex-1">
            <MoteInput
              data-testid="tag-manager-create-input"
              value={newName}
              onChange={(e) => setNewName(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter" && !e.nativeEvent.isComposing) {
                  e.preventDefault();
                  void handleCreate();
                }
              }}
              placeholder={`新建 ${activeLabel} 标签名称`}
            />
          </div>
          <MoteButton
            variant="primary"
            size="sm"
            data-testid="tag-manager-create-btn"
            disabled={saving || !newName.trim().replace(/^#+/, "").trim()}
            icon={<Plus size={13} />}
            onClick={() => void handleCreate()}
          >
            新建
          </MoteButton>
        </div>

        {scoped.length === 0 ? (
          <div className="py-10 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
            该平台暂无自定义标签，可在上方新建后直接在编辑账号、批量打标与筛选中点选。
          </div>
        ) : (
          <div className="flex flex-col gap-1.5">
            {scoped.map((tag) => {
              const count = counts[tag.name] ?? 0;
              const isConfirming = pendingDeleteId === tag.id;
              return (
                <div
                  key={tag.id}
                  data-testid={`tag-manager-row-${tag.id}`}
                  className="flex items-center justify-between gap-2 rounded-[10px] px-3 py-2"
                  style={{
                    backgroundColor: "var(--mote-surface-subtle)",
                    border: "1px solid var(--mote-border)",
                  }}
                >
                  {editingId === tag.id ? (
                    <div className="flex flex-1 items-center gap-1.5">
                      <MoteInput
                        data-testid={`tag-manager-rename-input-${tag.id}`}
                        value={editingName}
                        onChange={(e) => setEditingName(e.target.value)}
                        onKeyDown={(e) => {
                          if (e.key === "Enter" && !e.nativeEvent.isComposing) {
                            e.preventDefault();
                            void handleRename(tag.id);
                          } else if (e.key === "Escape") {
                            setEditingId(null);
                            setEditingName("");
                          }
                        }}
                      />
                      <MoteIconButton
                        size="sm"
                        title="确认重命名"
                        aria-label="确认重命名"
                        data-testid={`tag-manager-rename-confirm-${tag.id}`}
                        onClick={() => void handleRename(tag.id)}
                      >
                        <Check size={13} />
                      </MoteIconButton>
                      <MoteIconButton
                        size="sm"
                        title="取消重命名"
                        aria-label="取消重命名"
                        onClick={() => {
                          setEditingId(null);
                          setEditingName("");
                        }}
                      >
                        <X size={13} />
                      </MoteIconButton>
                    </div>
                  ) : isConfirming ? (
                    <div
                      className="flex flex-1 items-center justify-between gap-2"
                      data-testid={`tag-manager-delete-confirm-${tag.id}`}
                    >
                      <span
                        className="truncate text-[11px] font-medium"
                        style={{ color: "var(--mote-danger)" }}
                      >
                        删除 #{tag.name} 并从 {count} 个账号移除？
                      </span>
                      <div className="flex shrink-0 items-center gap-1">
                        <MoteButton
                          size="sm"
                          variant="danger"
                          disabled={saving}
                          data-testid={`tag-manager-delete-yes-${tag.id}`}
                          onClick={() => void handleConfirmDelete(tag.id)}
                        >
                          确认删除
                        </MoteButton>
                        <MoteButton
                          size="sm"
                          variant="ghost"
                          disabled={saving}
                          onClick={() => setPendingDeleteId(null)}
                        >
                          取消
                        </MoteButton>
                      </div>
                    </div>
                  ) : (
                    <>
                      <div className="flex min-w-0 items-center gap-2">
                        <span
                          className="truncate text-xs font-semibold"
                          style={{ color: "var(--mote-text-primary)" }}
                        >
                          #{tag.name}
                        </span>
                        <span
                          data-testid={`tag-manager-count-${tag.id}`}
                          className="shrink-0 rounded-full px-1.5 py-0.5 font-mono text-[10px] font-medium tabular-nums"
                          style={{
                            backgroundColor: "var(--mote-surface)",
                            color:
                              count > 0
                                ? "var(--mote-text-secondary)"
                                : "var(--mote-text-tertiary)",
                            border: "1px solid var(--mote-border)",
                          }}
                        >
                          {count > 0 ? `${count} 个账号` : "未使用"}
                        </span>
                      </div>
                      <div className="flex shrink-0 items-center gap-1">
                        <MoteIconButton
                          size="sm"
                          title="重命名标签"
                          aria-label="重命名标签"
                          data-testid={`tag-manager-edit-${tag.id}`}
                          onClick={() => {
                            setPendingDeleteId(null);
                            setEditingId(tag.id);
                            setEditingName(tag.name);
                          }}
                        >
                          <Edit3 size={12} />
                        </MoteIconButton>
                        <MoteIconButton
                          size="sm"
                          variant="danger"
                          title={
                            count > 0 ? `删除标签（同时从 ${count} 个账号移除）` : "删除标签"
                          }
                          aria-label="删除标签"
                          data-testid={`tag-manager-delete-${tag.id}`}
                          onClick={() => {
                            if (count > 0) {
                              setPendingDeleteId(tag.id);
                            } else {
                              void handleConfirmDelete(tag.id);
                            }
                          }}
                        >
                          <Trash2 size={12} />
                        </MoteIconButton>
                      </div>
                    </>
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
