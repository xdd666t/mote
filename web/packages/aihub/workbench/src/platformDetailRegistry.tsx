import React from "react";
import type {
  AIPlatformId,
  AntigravityAccountRecord,
  CodexAccountRecord,
  CursorAccountRecord,
  KiroAccountRecord,
  QoderAccountRecord,
  TraeAccountRecord,
  WorkBuddyAccountRecord,
} from "@mote/aihub-core";

export type PlatformAccountRecordMap = {
  readonly codex: CodexAccountRecord;
  readonly antigravity: AntigravityAccountRecord;
  readonly workbuddy: WorkBuddyAccountRecord;
  readonly trae: TraeAccountRecord;
  readonly qoder: QoderAccountRecord;
  readonly kiro: KiroAccountRecord;
  readonly cursor: CursorAccountRecord;
};

export type ResolvedDetailAccount = {
  readonly [K in AIPlatformId]: {
    readonly platform: K;
    readonly record: PlatformAccountRecordMap[K];
  };
}[AIPlatformId];

export interface PlatformDetailRenderContext<P extends AIPlatformId = AIPlatformId> {
  readonly record: PlatformAccountRecordMap[P];
  readonly section: "all" | "models";
  readonly nowMs: number;
  readonly onOpenExternal: (url: string) => void;
  readonly onCopyText: (text: string, label?: string) => void;
}

export interface PlatformDetailRegistration<P extends AIPlatformId = AIPlatformId> {
  readonly getTitle: (section: "all" | "models") => string;
  readonly getIdentity: (record: PlatformAccountRecordMap[P]) => string;
  readonly renderBody: (ctx: PlatformDetailRenderContext<P>) => React.ReactNode;
}

const detailRegistry = new Map<AIPlatformId, PlatformDetailRegistration<AIPlatformId>>();

/**
 * 供各独立 AI 平台侧边栏 Feature 包声明式注册自身账号详情渲染体，
 * 确保共享弹窗宿主与具体平台 UI 零耦合。
 */
export function registerPlatformDetailRenderer<P extends AIPlatformId>(
  platform: P,
  registration: PlatformDetailRegistration<P>,
): void {
  detailRegistry.set(platform, registration as unknown as PlatformDetailRegistration<AIPlatformId>);
}

export function getPlatformDetailRenderer(
  platform: AIPlatformId,
): PlatformDetailRegistration<AIPlatformId> | undefined {
  return detailRegistry.get(platform);
}

export const DetailMetaRow: React.FC<{
  readonly label: string;
  readonly value?: string;
}> = ({ label, value }) => {
  if (!value) return null;
  return (
    <div className="flex items-center justify-between gap-2 text-xs">
      <span className="shrink-0" style={{ color: "var(--mote-text-tertiary)" }}>
        {label}
      </span>
      <span className="truncate font-mono text-[11px]" style={{ color: "var(--mote-text-primary)" }}>
        {value}
      </span>
    </div>
  );
};
