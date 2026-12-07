import { registerFeatureManifests, type FeatureManifest } from "@mote/core-navigation";
import { registerAIPlatformPlugins, type AIPlatformClientPlugin } from "@mote/ai-sdk";
import { aiOverviewFeatureManifest } from "@mote/feature-ai-overview-ui";
import { antigravityAIPlugin, antigravityFeatureManifest } from "@mote/feature-antigravity-ui";
import { codexAIPlugin, codexFeatureManifest } from "@mote/feature-codex-ui";
import { cursorAIPlugin, cursorFeatureManifest } from "@mote/feature-cursor-ui";
import { freebiesFeatureManifest } from "@mote/feature-freebies-ui";
import { kiroAIPlugin, kiroFeatureManifest } from "@mote/feature-kiro-ui";
import { qoderAIPlugin, qoderFeatureManifest } from "@mote/feature-qoder-ui";
import { settingsFeatureManifest } from "@mote/feature-settings-ui";
import { systoolsFeatureManifest } from "@mote/feature-systools-ui";
import { traeAIPlugin, traeFeatureManifest } from "@mote/feature-trae-ui";
import { workbuddyAIPlugin, workbuddyFeatureManifest } from "@mote/feature-workbuddy-ui";

/**
 * 桌面应用静态内置侧边栏 Tab 清单装配表：
 * - AI 平台体系彻底按侧边栏 Tab 拆分为 8 个平级自治模块（AI 总览 + 7 个平台，默认固定总览与常用 3 平台）
 * - 系统工具常驻内置；重型非 AI 扩展功能由 BoundlessLifecycleSync 运行期动态挂载与卸载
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
  freebiesFeatureManifest,
  settingsFeatureManifest,
];

/**
 * 7 大独立 AI 平台客户端插件注册表（唯一组合根）：
 * 新增第 8 个 AI 平台时只需在此处追加 1 行，共享核心与总览页 0 行改动。
 */
export const DESKTOP_AI_PLUGINS: readonly AIPlatformClientPlugin<any, any, any>[] = [
  codexAIPlugin,
  antigravityAIPlugin,
  workbuddyAIPlugin,
  traeAIPlugin,
  qoderAIPlugin,
  kiroAIPlugin,
  cursorAIPlugin,
];

let registered = false;

export function ensureDesktopFeaturesRegistered(): void {
  if (registered) return;
  registerFeatureManifests(DESKTOP_FEATURE_MANIFESTS);
  registerAIPlatformPlugins(DESKTOP_AI_PLUGINS);
  registered = true;
}

ensureDesktopFeaturesRegistered();
