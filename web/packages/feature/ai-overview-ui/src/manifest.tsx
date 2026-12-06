import type { FeatureManifest } from "@mote/core-navigation";
import { AI_OVERVIEW_ROUTE_ID } from "@mote/aihub-core";
import { PlatformUsageWindowApp } from "@mote/aihub-usage";
import { AIHubSettingsDialog } from "@mote/aihub-workbench";
import { AIOverviewIcon } from "./AIOverviewIcon";
import { AIOverviewPage } from "./AIOverviewPage";
import { TaskbarQuickSwitcherPopover } from "./popover/TaskbarQuickSwitcherPopover";

export { AI_OVERVIEW_ROUTE_ID };

export const aiOverviewFeatureManifest: FeatureManifest = {
  id: AI_OVERVIEW_ROUTE_ID,
  order: 10,
  defaultPinned: true,
  route: {
    id: AI_OVERVIEW_ROUTE_ID,
    label: "AI 总览",
    shortLabel: "AI 总览",
    description: "聚合 7 大 AI 编程平台的当前生效账号、智能推荐接棒、全局签到与跨平台检索",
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
      <PlatformUsageWindowApp
        renderSettingsDialog={({ open, settings, clients, store, onClose }) => (
          <AIHubSettingsDialog
            open={open}
            settings={settings}
            clients={clients}
            onClose={onClose}
            onSave={(patch) => store.getState().updateSettings(patch)}
            onPickClientExe={(lbl) => store.getState().pickClientExecutable(lbl)}
            onPickDirectory={(t) => store.getState().pickDirectory(t)}
            onCheckinAllWorkBuddy={() => store.getState().performWorkBuddyCheckinAll()}
            onCheckinAllPlatform={(p) => store.getState().performPlatformCheckinAll(p)}
            onListCheckinLogs={(p) => store.getState().listCheckinLogs(p)}
            onClearCheckinLogs={(p) => store.getState().clearCheckinLogs(p)}
          />
        )}
      />
    ),
  },
};
