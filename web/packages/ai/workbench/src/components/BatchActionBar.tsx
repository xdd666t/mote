import React from "react";
import { FolderInput, RefreshCw, Trash2, Upload, X } from "lucide-react";
import { MoteButton, MoteSelect } from "@mote/core-design-system";
import type { AccountGroup } from "@mote/ai-sdk";

export interface BatchActionBarProps {
  readonly selectedIds: readonly string[];
  readonly totalVisible: number;
  readonly groups: readonly AccountGroup[];
  readonly onSelectAll: () => void;
  readonly onClear: () => void;
  readonly onBatchRefresh: () => void;
  readonly onBatchAssignGroup: (groupId: string) => void;
  readonly onBatchExport: () => void;
  readonly onBatchDelete: () => void;
}

export const BatchActionBar: React.FC<BatchActionBarProps> = ({
  selectedIds,
  totalVisible,
  groups,
  onSelectAll,
  onClear,
  onBatchRefresh,
  onBatchAssignGroup,
  onBatchExport,
  onBatchDelete,
}) => {
  if (selectedIds.length === 0) return null;

  return (
    <div
      data-testid="ai-batch-action-bar"
      className="flex flex-wrap items-center justify-between gap-2 rounded-[12px] px-3.5 py-2 text-xs"
      style={{
        backgroundColor: "var(--mote-accent-soft)",
        border: "1px solid var(--mote-accent)",
      }}
    >
      <div className="flex items-center gap-2">
        <span className="font-semibold" style={{ color: "var(--mote-accent)" }}>
          已选 {selectedIds.length} / {totalVisible} 个账号
        </span>
        {selectedIds.length < totalVisible && (
          <MoteButton size="sm" variant="ghost" onClick={onSelectAll}>
            全选当前视图
          </MoteButton>
        )}
        <MoteButton size="sm" variant="ghost" icon={<X size={12} />} onClick={onClear}>
          取消选择
        </MoteButton>
      </div>

      <div className="flex flex-wrap items-center gap-1.5">
        <MoteButton size="sm" variant="secondary" icon={<RefreshCw size={12} />} onClick={onBatchRefresh}>
          批量刷新
        </MoteButton>
        {groups.length > 0 && (
          <div className="flex items-center gap-1">
            <FolderInput size={12} style={{ color: "var(--mote-text-secondary)" }} />
            <div className="w-28">
              <MoteSelect
                value=""
                placeholder="移入分组"
                options={[
                  { value: "__clear__", label: "移出分组" },
                  ...groups.map((g) => ({ value: g.id, label: g.name })),
                ]}
                onValueChange={(v) => onBatchAssignGroup(v === "__clear__" ? "" : v)}
              />
            </div>
          </div>
        )}
        <MoteButton size="sm" variant="secondary" icon={<Upload size={12} />} onClick={onBatchExport}>
          导出所选
        </MoteButton>
        <MoteButton size="sm" variant="danger" icon={<Trash2 size={12} />} onClick={onBatchDelete}>
          移入回收站
        </MoteButton>
      </div>
    </div>
  );
};
