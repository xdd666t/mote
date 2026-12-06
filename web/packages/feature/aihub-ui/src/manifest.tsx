import { Sparkles } from "lucide-react";
import type { FeatureManifest } from "@mote/core-navigation";
import { AIHubPage } from "./AIHubPage";
import { TaskbarQuickSwitcherPopover } from "./popover/TaskbarQuickSwitcherPopover";
import { PlatformUsageWindowApp } from "./usage/PlatformUsageWindowApp";

export const AIHUB_ROUTE_ID = "aihub";

export const aihubFeatureManifest: FeatureManifest = {
  id: AIHUB_ROUTE_ID,
  order: 10,
  defaultPinned: true,
  route: {
    id: AIHUB_ROUTE_ID,
    label: "AI 额度与切号",
    shortLabel: "AI 额度",
    description: "Codex、Antigravity、WorkBuddy、Trae、Qoder、Kiro 与 Cursor 全平台真实配额看板、每日签到与本机一键切号",
    phaseStatus: "live",
    keywords: ["ai", "quota", "codex", "antigravity", "workbuddy", "trae", "qoder", "kiro", "cursor", "oauth", "额度", "切号", "签到", "积分"],
    pinEligible: true,
    fixedSelectable: false,
    visibleInToolbox: true,
  },
  icon: Sparkles,
  renderPage: () => <AIHubPage />,
  extraViews: {
    "taskbar-popover": () => <TaskbarQuickSwitcherPopover />,
    "platform-usage": () => <PlatformUsageWindowApp />,
  },
};
