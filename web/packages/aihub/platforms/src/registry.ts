import type { AIPlatformId } from "@mote/aihub-core";
import { CodexAccountCard } from "./codex/CodexAccountCard";
import { AntigravityAccountCard } from "./antigravity/AntigravityAccountCard";
import { WorkBuddyAccountCard } from "./workbuddy/WorkBuddyAccountCard";
import { TraeAccountCard } from "./trae/TraeAccountCard";
import { QoderAccountCard } from "./qoder/QoderAccountCard";
import { KiroAccountCard } from "./kiro/KiroAccountCard";
import { CursorAccountCard } from "./cursor/CursorAccountCard";

export interface PlatformUIPlugin {
  readonly id: AIPlatformId;
  readonly supportsCheckin: boolean;
  readonly supportsRegionFilter: boolean;
  readonly CardComponent: unknown;
}

export const PLATFORM_UI_REGISTRY: Record<AIPlatformId, PlatformUIPlugin> = {
  codex: { id: "codex", supportsCheckin: false, supportsRegionFilter: false, CardComponent: CodexAccountCard },
  antigravity: { id: "antigravity", supportsCheckin: false, supportsRegionFilter: false, CardComponent: AntigravityAccountCard },
  workbuddy: { id: "workbuddy", supportsCheckin: true, supportsRegionFilter: false, CardComponent: WorkBuddyAccountCard },
  trae: { id: "trae", supportsCheckin: true, supportsRegionFilter: true, CardComponent: TraeAccountCard },
  qoder: { id: "qoder", supportsCheckin: true, supportsRegionFilter: true, CardComponent: QoderAccountCard },
  kiro: { id: "kiro", supportsCheckin: false, supportsRegionFilter: false, CardComponent: KiroAccountCard },
  cursor: { id: "cursor", supportsCheckin: false, supportsRegionFilter: false, CardComponent: CursorAccountCard },
};
