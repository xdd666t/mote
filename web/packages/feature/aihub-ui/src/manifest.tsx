import { Sparkles } from "lucide-react";
import type { FeatureManifest } from "@mote/core-navigation";
import { PlatformUsageWindowApp } from "@mote/aihub-usage";
import { AIHubPage } from "./AIHubPage";
import { AIHubSettingsDialog } from "./dialogs/AIHubSettingsDialog";
import { TaskbarQuickSwitcherPopover } from "./popover/TaskbarQuickSwitcherPopover";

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
