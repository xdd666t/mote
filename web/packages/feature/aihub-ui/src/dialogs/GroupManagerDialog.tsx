import React, { useEffect, useState } from "react";
import { Check, Edit3, Plus, Trash2 } from "lucide-react";
import type { AIPlatformId, AccountGroup } from "../types";
import { MoteButton, MoteDialogFrame, MoteIconButton, MoteInput } from "@mote/core-design-system";
import { PlatformList, PlatformMetaMap } from "../platformMeta";

export interface GroupManagerDialogProps {
  readonly open: boolean;
  readonly initialPlatform: AIPlatformId;
  readonly groups: readonly AccountGroup[];
  readonly onClose: () => void;
  readonly onUpsertGroup: (platform: AIPlatformId, name: string, id?: string) => Promise<boolean>;
  readonly onDeleteGroup: (id: string) => Promise<void>;
}

export const GroupManagerDialog: React.FC<GroupManagerDialogProps> = ({
  open,
  initialPlatform,
  groups,
  onClose,
  onUpsertGroup,
  onDeleteGroup,
}) => {
  const [platform, setPlatform] = useState<AIPlatformId>(initialPlatform);
  const [newName, setNewName] = useState("");
  const [editingId, setEditingId] = useState<string | null>(null);
  const [editingName, setEditingName] = useState("");
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (!open) return;
    setPlatform(initialPlatform);
    setNewName("");
    setEditingId(null);
    setEditingName("");
  }, [open, initialPlatform]);

  const scoped = groups.filter((g) => g.platform === platform);

  const handleCreate = async () => {
    const trimmed = newName.trim();
    if (!trimmed) return;
    setSaving(true);
    try {
      const ok = await onUpsertGroup(platform, trimmed);
      if (ok) setNewName("");
    } finally {
      setSaving(false);
    }
  };

  const handleRename = async (id: string) => {
    const trimmed = editingName.trim();
    if (!trimmed) return;
    setSaving(true);
    try {
      const ok = await onUpsertGroup(platform, trimmed, id);
      if (ok) {
        setEditingId(null);
        setEditingName("");
      }
    } finally {
      setSaving(false);
    }
  };

  return (
    <MoteDialogFrame
      open={open}
      onClose={onClose}
      title="账号分组管理"
      subtitle="按平台管理自定义分组；删除分组不会移除组内账号"
      size="sm"
      fixedHeight="460px"
      footer={
        <MoteButton variant="primary" onClick={onClose}>
          完成
        </MoteButton>
      }
    >
      <div className="flex flex-col gap-3.5">
        <div className="flex flex-wrap gap-1.5">
          {PlatformList.map((pid) => (
            <button
              key={pid}
              type="button"
              onClick={() => {
                setPlatform(pid);
                setEditingId(null);
              }}
              className="h-7 rounded-[8px] px-2.5 text-xs font-semibold cursor-pointer transition-colors"
              style={{
                backgroundColor: platform === pid ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                color: platform === pid ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                border: platform === pid ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
              }}
            >
              {PlatformMetaMap[pid].label}
            </button>
          ))}
        </div>

        <div className="flex items-center gap-2">
          <div className="flex-1">
            <MoteInput
              value={newName}
              onChange={(e) => setNewName(e.target.value)}
              placeholder={`新建 ${PlatformMetaMap[platform].label} 分组名称`}
            />
          </div>
          <MoteButton variant="primary" size="sm" disabled={saving || !newName.trim()} icon={<Plus size={13} />} onClick={() => void handleCreate()}>
            新建
          </MoteButton>
        </div>

        {scoped.length === 0 ? (
          <div className="py-10 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
            该平台暂无分组，可上方新建或导入 cockpit-tools 备份自动同步分组。
          </div>
        ) : (
          <div className="flex flex-col gap-1.5">
            {scoped.map((g) => (
              <div
                key={g.id}
                className="flex items-center justify-between gap-2 rounded-[10px] px-3 py-2"
                style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
              >
                {editingId === g.id ? (
                  <div className="flex flex-1 items-center gap-1.5">
                    <MoteInput value={editingName} onChange={(e) => setEditingName(e.target.value)} />
                    <MoteIconButton size="sm" title="确认重命名" aria-label="确认重命名" onClick={() => void handleRename(g.id)}>
                      <Check size={13} />
                    </MoteIconButton>
                  </div>
                ) : (
                  <>
                    <span className="truncate text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                      {g.name}
                    </span>
                    <div className="flex shrink-0 items-center gap-1">
                      <MoteIconButton
                        size="sm"
                        title="重命名"
                        aria-label="重命名"
                        onClick={() => {
                          setEditingId(g.id);
                          setEditingName(g.name);
                        }}
                      >
                        <Edit3 size={12} />
                      </MoteIconButton>
                      <MoteIconButton size="sm" variant="danger" title="删除分组" aria-label="删除分组" onClick={() => void onDeleteGroup(g.id)}>
                        <Trash2 size={12} />
                      </MoteIconButton>
                    </div>
                  </>
                )}
              </div>
            ))}
          </div>
        )}
      </div>
    </MoteDialogFrame>
  );
};
