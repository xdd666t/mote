import { registerFeatureManifests, type FeatureManifest } from "@mote/core-navigation";
import { aiOverviewFeatureManifest } from "@mote/feature-ai-overview-ui";
import { antigravityFeatureManifest } from "@mote/feature-antigravity-ui";
import { codexFeatureManifest } from "@mote/feature-codex-ui";
import { cursorFeatureManifest } from "@mote/feature-cursor-ui";
import { kiroFeatureManifest } from "@mote/feature-kiro-ui";
import { qoderFeatureManifest } from "@mote/feature-qoder-ui";
import { settingsFeatureManifest } from "@mote/feature-settings-ui";
import { systoolsFeatureManifest } from "@mote/feature-systools-ui";
import { traeFeatureManifest } from "@mote/feature-trae-ui";
import { workbuddyFeatureManifest } from "@mote/feature-workbuddy-ui";

/**
 * 桌面应用静态内置侧边栏 Tab 清单装配表：
 * - AI 平台体系彻底按侧边栏 Tab 拆分为 8 个平级自治模块（AI 总览 + 7 个平台，默认固定总览与常用 3 平台）
 * - 系统工具常驻内置；重型非 AI 工坊由 BoundlessLifecycleSync 运行期动态挂载与卸载
 */
export const DESKTOP_FEATURE_MANIFESTS: readonly FeatureManifest[] = [
  aiOverviewFeatureManifest,
  codexFeatureManifest,
  antigravityFeatureManifest,
  workbuddyFeatureManifest,
  traeFeatureManifest,
  qoderFeatureManifest,
  kiroFeatureManifest,
  cursorFeatureManifest,
  systoolsFeatureManifest,
  settingsFeatureManifest,
];

let registered = false;

export function ensureDesktopFeaturesRegistered(): void {
  if (registered) return;
  registerFeatureManifests(DESKTOP_FEATURE_MANIFESTS);
  registered = true;
}

ensureDesktopFeaturesRegistered();
