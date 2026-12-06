import React from "react";
import { Copy, Edit3 } from "lucide-react";
import { maskIdentity, PlatformMetaMap } from "@mote/aihub-core";
import { MoteButton, MoteDialogFrame } from "@mote/core-design-system";
import {
  getPlatformDetailRenderer,
  type ResolvedDetailAccount,
} from "../platformDetailRegistry";

export type { ResolvedDetailAccount };

function resolveFallbackIdentity(detail: ResolvedDetailAccount): string {
  switch (detail.platform) {
    case "workbuddy":
      return detail.record.nickname || detail.record.email || detail.record.uid || detail.record.id;
    case "trae":
      return detail.record.nickname || detail.record.email || detail.record.userId || detail.record.id;
    case "qoder":
      return detail.record.displayName || detail.record.email || detail.record.userId || detail.record.id;
    case "kiro":
      return detail.record.email || detail.record.userId || detail.record.id;
    case "cursor":
      return detail.record.email || detail.record.name || detail.record.authId || detail.record.id;
    default:
      return detail.record.email || detail.record.displayName || detail.record.id;
  }
}

export const AccountDetailDialog: React.FC<{
  readonly detail: ResolvedDetailAccount | null;
  readonly section?: "all" | "models";
  readonly groupName?: string;
  readonly privacyMode: boolean;
  readonly nowMs: number;
  readonly onClose: () => void;
  readonly onCopyText: (text: string, label?: string) => void;
  readonly onOpenExternal: (url: string) => void;
  readonly onOpenEdit: () => void;
}> = ({
  detail,
  section = "all",
  groupName,
  privacyMode,
  nowMs,
  onClose,
  onCopyText,
  onOpenExternal,
  onOpenEdit,
}) => {
  const registered = detail ? getPlatformDetailRenderer(detail.platform) : undefined;
  const title = detail
    ? registered
      ? registered.getTitle(section)
      : `${PlatformMetaMap[detail.platform].label} 账号详情`
    : "账号详情";

  const identity = detail
    ? registered
      ? registered.getIdentity(detail.record)
      : resolveFallbackIdentity(detail)
    : "";

  return (
    <MoteDialogFrame
      open={Boolean(detail)}
      onClose={onClose}
      title={title}
      subtitle={
        detail
          ? `${maskIdentity(identity, privacyMode)}${groupName ? ` · ${groupName}` : ""}`
          : undefined
      }
      size="md"
      fixedHeight="520px"
      footer={
        <>
          <MoteButton
            variant="secondary"
            icon={<Copy size={13} />}
            onClick={() => onCopyText(identity, "账号标识")}
          >
            复制账号
          </MoteButton>
          <MoteButton variant="primary" icon={<Edit3 size={13} />} onClick={onOpenEdit}>
            编辑资料
          </MoteButton>
        </>
      }
    >
      {detail && registered
        ? registered.renderBody({
            record: detail.record,
            section,
            nowMs,
            onOpenExternal,
            onCopyText,
          })
        : null}
    </MoteDialogFrame>
  );
};
