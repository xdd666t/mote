import type { FeatureManifest } from "@mote/core-navigation";
import { PlatformUsageWindowApp } from "@mote/ai-usage";
import { AIRuntimeProvider } from "@mote/ai-workbench";
import { AIOverviewIcon } from "./AIOverviewIcon";
import { AIOverviewPage } from "./AIOverviewPage";
import { TaskbarQuickSwitcherPopover } from "./popover/TaskbarQuickSwitcherPopover";

export const AI_OVERVIEW_ROUTE_ID = "ai-overview";

export const aiOverviewFeatureManifest: FeatureManifest = {
  id: AI_OVERVIEW_ROUTE_ID,
  order: 10,
  defaultPinned: true,
  route: {
    id: AI_OVERVIEW_ROUTE_ID,
    label: "AI 总览",
    shortLabel: "AI 总览",
    description: "聚合全部 AI 编程平台的当前生效账号、智能推荐接棒、一键签到与跨平台检索",
    phaseStatus: "live",
    keywords: ["ai", "overview", "quota", "总览", "额度", "切号", "推荐", "全局"],
    pinEligible: true,
    fixedSelectable: false,
    visibleInToolbox: true,
  },
  icon: AIOverviewIcon,
  renderPage: () => <AIOverviewPage />,
  extraViews: {
    "taskbar-popover": () => <TaskbarQuickSwitcherPopover />,
    "platform-usage": () => (
      <AIRuntimeProvider>
        <PlatformUsageWindowApp />
      </AIRuntimeProvider>
    ),
  },
};
