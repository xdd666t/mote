import { registerFeatureManifests, type FeatureManifest } from "@mote/core-navigation";
import { aihubFeatureManifest } from "@mote/feature-aihub-ui";
import { docFeatureManifest } from "@mote/feature-doc-ui";
import { enginesFeatureManifest } from "@mote/feature-engines-ui";
import { mediaFeatureManifest } from "@mote/feature-media-ui";
import { settingsFeatureManifest } from "@mote/feature-settings-ui";
import { sysgeekFeatureManifest } from "@mote/feature-sysgeek-ui";
import { systoolsFeatureManifest } from "@mote/feature-systools-ui";
import { visionFeatureManifest } from "@mote/feature-vision-ui";

/**
 * 桌面应用唯一功能清单装配表（每项工坊仅 1 行）。
 * 日常在既有工坊内开发页面、子工具、命令面板、拖拽规则或悬浮窗时均无需修改本文件。
 */
export const DESKTOP_FEATURE_MANIFESTS: readonly FeatureManifest[] = [
  aihubFeatureManifest,
  visionFeatureManifest,
  docFeatureManifest,
  mediaFeatureManifest,
  systoolsFeatureManifest,
  sysgeekFeatureManifest,
  enginesFeatureManifest,
  settingsFeatureManifest,
];

let registered = false;

export function ensureDesktopFeaturesRegistered(): void {
  if (registered) return;
  registerFeatureManifests(DESKTOP_FEATURE_MANIFESTS);
  registered = true;
}

ensureDesktopFeaturesRegistered();
