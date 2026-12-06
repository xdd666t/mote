import { createPlatformFeatureManifest } from "@mote/aihub-workbench";
import { KiroPage } from "./KiroPage";

export const KIRO_ROUTE_ID = "kiro";

export const kiroFeatureManifest = createPlatformFeatureManifest({
  platform: "kiro",
  order: 22,
  defaultPinned: false,
  description: "AWS Social / IdC 登录、Prompt Credits 余额刷新与专属 Credits 扣减账本",
  keywords: ["aws", "idc", "credits", "amazon"],
  renderPage: () => <KiroPage />,
});
