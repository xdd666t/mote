import { createPlatformFeatureManifest } from "@mote/aihub-workbench";
import { TraePage } from "./TraePage";

export const TRAE_ROUTE_ID = "trae";

export const traeFeatureManifest = createPlatformFeatureManifest({
  platform: "trae",
  order: 18,
  defaultPinned: false,
  description: "国内 / 国际 / SOLO 四变体配额看板、区域筛选、云端账单归档与 CN 每日签到",
  keywords: ["solo", "bytedance", "国内", "国际", "签到"],
  renderPage: () => <TraePage />,
});
