import type { FeatureManifest } from "@mote/core-navigation";
import { CursorIcon } from "./CursorIcon";
import { CursorPage } from "./CursorPage";

export const CURSOR_ROUTE_ID = "cursor";

export const cursorFeatureManifest: FeatureManifest = {
  id: CURSOR_ROUTE_ID,
  order: 24,
  defaultPinned: false,
  route: {
    id: CURSOR_ROUTE_ID,
    label: "Cursor",
    shortLabel: "Cursor",
    description: "订阅周期窗口、Auto / API 配额、统一计费钱包透视与独立 Profile 多开隔离",
    phaseStatus: "live",
    keywords: ["cursor", "anysphere", "ide", "billing", "钱包"],
    pinEligible: true,
    fixedSelectable: false,
    visibleInToolbox: true,
  },
  icon: ({ size }) => <CursorIcon size={size} />,
  renderPage: () => <CursorPage />,
};
