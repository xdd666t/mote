import { registerFeatureManifests, type FeatureManifest } from "@mote/core-navigation";
import { aihubFeatureManifest } from "@mote/feature-aihub-ui";
import { settingsFeatureManifest } from "@mote/feature-settings-ui";
import { systoolsFeatureManifest } from "@mote/feature-systools-ui";

/**
 * 桌面应用静态内置核心清单装配表：
 * 非 AI 重型工坊（视觉 / 文档 Office / 音视频 / 系统极客 / 引擎中心）已拆出为独立无界项目（Boundless），
 * 在运行期由 BoundlessLifecycleSync 动态挂载与卸载。
 */
export const DESKTOP_FEATURE_MANIFESTS: readonly FeatureManifest[] = [
  aihubFeatureManifest,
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
