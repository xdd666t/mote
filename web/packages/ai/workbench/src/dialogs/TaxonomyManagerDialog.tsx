import React, { useState } from "react";
import { Plus, Trash2 } from "lucide-react";
import { MoteButton, MoteDialogFrame, MoteInput, showMoteToast } from "@mote/core-design-system";
import { useAIStore, type PlatformSnapshot } from "@mote/ai-sdk";

export interface TaxonomyManagerDialogProps {
  readonly open: boolean;
  readonly mode: "groups" | "tags";
  readonly snapshot?: PlatformSnapshot;
  readonly onClose: () => void;
}

export const TaxonomyManagerDialog: React.FC<TaxonomyManagerDialogProps> = ({
  open,
  mode,
  snapshot,
  onClose,
}) => {
  const upsertGroup = useAIStore((s) => s.upsertGroup);
  const deleteGroup = useAIStore((s) => s.deleteGroup);
  const upsertTag = useAIStore((s) => s.upsertTag);
  const deleteTag = useAIStore((s) => s.deleteTag);
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);

  if (!snapshot) return null;

  const isGroup = mode === "groups";
  const items = isGroup ? snapshot.groups : snapshot.tags;

  const handleAdd = async () => {
    const trimmed = name.trim();
    if (!trimmed) return;
    setBusy(true);
    try {
      if (isGroup) await upsertGroup(snapshot.platform, trimmed);
      else await upsertTag(snapshot.platform, trimmed);
      setName("");
      showMoteToast(isGroup ? "分组已创建" : "标签已创建");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "创建失败");
    } finally {
      setBusy(false);
    }
  };

  const handleDelete = async (id: string) => {
    setBusy(true);
    try {
      if (isGroup) await deleteGroup(snapshot.platform, id);
      else await deleteTag(snapshot.platform, id);
      showMoteToast(isGroup ? "已删除分组" : "已删除标签");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "删除失败");
    } finally {
      setBusy(false);
    }
  };

  return (
    <MoteDialogFrame
      open={open}
      onClose={onClose}
      title={isGroup ? `${snapshot.descriptor.displayName} 分组管理` : `${snapshot.descriptor.displayName} 标签管理`}
      size="sm"
      testId={`ai-taxonomy-${mode}-dialog`}
    >
      <div className="flex flex-col gap-3 text-xs">
        <div className="flex items-center gap-2">
          <div className="flex-1">
            <MoteInput
              value={name}
              onChange={(e) => setName(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter") void handleAdd();
              }}
              placeholder={isGroup ? "输入新分组名称..." : "输入新标签名称..."}
            />
          </div>
          <MoteButton size="sm" variant="primary" disabled={busy || !name.trim()} icon={<Plus size={12} />} onClick={() => void handleAdd()}>
            添加
          </MoteButton>
        </div>

        {items.length === 0 ? (
          <div className="py-6 text-center" style={{ color: "var(--mote-text-tertiary)" }}>
            暂无{isGroup ? "分组" : "标签"}
          </div>
        ) : (
          <div className="flex flex-col gap-1.5">
            {items.map((item) => (
              <div
                key={item.id}
                className="flex items-center justify-between rounded-[10px] px-3 py-2"
                style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
              >
                <span className="font-medium">{isGroup ? item.name : `#${item.name}`}</span>
                <MoteButton
                  size="sm"
                  variant="ghost"
                  disabled={busy}
                  icon={<Trash2 size={12} />}
                  onClick={() => void handleDelete(item.id)}
                />
              </div>
            ))}
          </div>
        )}
      </div>
    </MoteDialogFrame>
  );
};
