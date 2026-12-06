import { createPlatformFeatureManifest } from "@mote/aihub-workbench";
import { WorkBuddyPage } from "./WorkBuddyPage";

export const WORKBUDDY_ROUTE_ID = "workbuddy";

export const workbuddyFeatureManifest = createPlatformFeatureManifest({
  platform: "workbuddy",
  order: 16,
  defaultPinned: true,
  description: "国内版个人/企业积分包到期预警、5.6+ 加密回写校验与每日自动签到",
  keywords: ["wb", "积分", "签到", "tencent", "国内版"],
  renderPage: () => <WorkBuddyPage />,
});
