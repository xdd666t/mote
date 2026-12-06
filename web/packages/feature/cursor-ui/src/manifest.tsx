import { createPlatformFeatureManifest } from "@mote/aihub-workbench";
import { CursorPage } from "./CursorPage";

export const CURSOR_ROUTE_ID = "cursor";

export const cursorFeatureManifest = createPlatformFeatureManifest({
  platform: "cursor",
  order: 24,
  defaultPinned: false,
  description: "订阅周期窗口、Auto / API 配额、统一计费钱包透视与独立 Profile 多开隔离",
  keywords: ["anysphere", "ide", "billing", "钱包"],
  renderPage: () => <CursorPage />,
});
