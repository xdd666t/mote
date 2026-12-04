import React, { useMemo } from "react";
import { diffLines } from "diff";
import { MoteBadge, MoteButton, MoteDialogFrame } from "@mote/core-design-system";

export interface SwitchDiffData {
  accountId: string;
  target: string;
  configPath: string;
  accountName: string;
  beforeContent: string;
  afterContent: string;
  changed: boolean;
}

export const SwitchDiffDialog: React.FC<{
  readonly diff: SwitchDiffData | null;
  readonly busy: boolean;
  readonly onClose: () => void;
  readonly onConfirm: (accountId: string) => void;
}> = ({ diff, busy, onClose, onConfirm }) => {
  const chunks = useMemo(() => {
    if (!diff) return [];
    return diffLines(diff.beforeContent, diff.afterContent);
  }, [diff]);

  return (
    <MoteDialogFrame
      open={diff !== null}
      onClose={onClose}
      title={diff ? `写盘前配置 Diff 审阅 · ${diff.accountName}` : "配置 Diff 审阅"}
      subtitle={diff ? `目标文件：${diff.configPath}（写入前自动创建原子回滚快照，无损保留其余字段与注释）` : undefined}
      size="lg"
      footer={
        <>
          <MoteButton variant="secondary" onClick={onClose}>
            取消
          </MoteButton>
          <MoteButton
            variant="primary"
            disabled={busy || !diff}
            onClick={() => diff && onConfirm(diff.accountId)}
          >
            {busy ? "原子写盘中..." : "确认原子写入并生效"}
          </MoteButton>
        </>
      }
    >
      {diff && (
        <div className="flex flex-col gap-2.5 text-xs">
          <div className="flex items-center gap-2">
            <MoteBadge tone="accent">{diff.target.toUpperCase()}</MoteBadge>
            <MoteBadge tone={diff.changed ? "warning" : "success"}>
              {diff.changed ? "检测到变更行（绿色为新增，红色为替换）" : "配置内容与当前磁盘完全一致"}
            </MoteBadge>
          </div>
          <div
            className="max-h-[380px] overflow-auto rounded-[10px] py-2 font-mono text-[11px] leading-5"
            style={{ backgroundColor: "var(--mote-app-bg)", border: "1px solid var(--mote-border)" }}
          >
            {chunks.map((part, idx) => (
              <div
                key={idx}
                className="whitespace-pre-wrap px-3"
                style={{
                  backgroundColor: part.added
                    ? "var(--mote-success-soft)"
                    : part.removed
                      ? "var(--mote-danger-soft)"
                      : "transparent",
                  color: part.added
                    ? "var(--mote-success)"
                    : part.removed
                      ? "var(--mote-danger)"
                      : "var(--mote-text-secondary)",
                }}
              >
                {part.value
                  .split("\n")
                  .filter((_, i, arr) => i < arr.length - 1 || part.value.slice(-1) !== "\n")
                  .map((line, li) => (
                    <div key={li}>
                      {part.added ? "+ " : part.removed ? "- " : "  "}
                      {line}
                    </div>
                  ))}
              </div>
            ))}
          </div>
        </div>
      )}
    </MoteDialogFrame>
  );
};
