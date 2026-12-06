import { createPlatformFeatureManifest } from "@mote/aihub-workbench";
import { QoderPage } from "./QoderPage";

export const QODER_ROUTE_ID = "qoder";

export const qoderFeatureManifest = createPlatformFeatureManifest({
  platform: "qoder",
  order: 20,
  defaultPinned: false,
  description: "国内 / 国际严格渠道隔离配额、CN 活动签到与多开实例一键初始化",
  keywords: ["alibaba", "国内", "国际", "签到"],
  renderPage: () => <QoderPage />,
});
