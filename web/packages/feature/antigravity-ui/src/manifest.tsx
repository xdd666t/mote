import { createPlatformFeatureManifest } from "@mote/aihub-workbench";
import { AntigravityPage } from "./AntigravityPage";

export const ANTIGRAVITY_ROUTE_ID = "antigravity";

export const antigravityFeatureManifest = createPlatformFeatureManifest({
  platform: "antigravity",
  order: 14,
  defaultPinned: true,
  description: "Gemini & Claude 5h / Weekly 多模型组实时配额、agy CLI 一键安装与双目标切号",
  keywords: ["ag", "agy", "gemini", "claude", "cloud code", "ultra"],
  renderPage: () => <AntigravityPage />,
});
