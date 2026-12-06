import type { AIPlatformClientPlugin } from "@mote/ai-sdk";
import { CursorAccountCard, CursorDetailSections, CursorTokenImportTab } from "./CursorAccountCard";
import { CursorIcon } from "./CursorIcon";
import type { CursorPayload, CursorQuota, CursorSettings } from "./types";

export const cursorAIPlugin: AIPlatformClientPlugin<CursorPayload, CursorQuota, CursorSettings> = {
  id: "cursor",
  displayName: "Cursor",
  shortName: "Cursor",
  route: "cursor",
  brandColorLight: "#0891B2",
  brandColorDark: "#38BDF8",
  order: 70,
  defaultPinned: false,
  renderIcon: (props) => <CursorIcon {...props} />,
  renderAccountCard: (ctx) => <CursorAccountCard ctx={ctx} />,
  renderDetailSections: (acc) => <CursorDetailSections account={acc} />,
  renderImportTab: (ctx) => <CursorTokenImportTab ctx={ctx} />,
};
