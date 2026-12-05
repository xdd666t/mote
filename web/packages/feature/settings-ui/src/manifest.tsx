import { Settings } from "lucide-react";
import { MainRouteIds, type FeatureManifest } from "@mote/core-navigation";
import { SettingsPage } from "./SettingsPage";

export const settingsFeatureManifest: FeatureManifest = {
  id: MainRouteIds.settings,
  order: 90,
  defaultPinned: false,
  route: {
    id: MainRouteIds.settings,
    label: "设置",
    shortLabel: "设置",
    description: "冷浅灰/冷夜外观、360° WCAG 色轮、托盘保活与离线加密备份",
    phaseStatus: "live",
    keywords: ["settings", "theme", "backup", "appearance", "设置", "外观", "备份"],
    pinEligible: false,
    fixedSelectable: true,
    visibleInToolbox: false,
  },
  icon: Settings,
  renderPage: () => <SettingsPage />,
};
