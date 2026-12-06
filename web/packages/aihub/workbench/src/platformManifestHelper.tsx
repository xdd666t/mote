import React from "react";
import type { FeatureManifest } from "@mote/core-navigation";
import { PlatformLogoIcon, PlatformMetaMap, type AIPlatformId } from "@mote/aihub-core";

export interface PlatformManifestOptions {
  readonly platform: AIPlatformId;
  readonly order: number;
  readonly defaultPinned: boolean;
  readonly description: string;
  readonly keywords: readonly string[];
  readonly renderPage: () => React.ReactNode;
}

/**
 * 为单个 AI 平台生成标准一等侧边栏 Tab Manifest（含专属几何品牌图标与账号/多开/守护命令面板直达项）。
 */
export function createPlatformFeatureManifest(opts: PlatformManifestOptions): FeatureManifest {
  const meta = PlatformMetaMap[opts.platform];
  const PlatformNavIcon: React.FC<{ readonly size?: number; readonly strokeWidth?: number }> = ({
    size = 18,
  }) => <PlatformLogoIcon platform={opts.platform} size={size} />;

  return {
    id: opts.platform,
    order: opts.order,
    defaultPinned: opts.defaultPinned,
    route: {
      id: opts.platform,
      label: meta.label,
      shortLabel: meta.shortLabel,
      description: opts.description,
      phaseStatus: "live",
      keywords: [opts.platform, meta.label.toLowerCase(), "ai", "额度", "切号", ...opts.keywords],
      pinEligible: true,
      fixedSelectable: false,
      visibleInToolbox: true,
    },
    icon: PlatformNavIcon,
    renderPage: opts.renderPage,
    commandEntries: [
      {
        id: `cmd-${opts.platform}-accounts`,
        label: `${meta.label}：账号与配额`,
        description: `查看与切换 ${meta.label} 已纳管账号与实时剩余额度`,
        category: "AI 平台",
        keywords: [opts.platform, "账号", "配额", "切号", ...opts.keywords],
        targetRoute: opts.platform,
        subTab: "accounts",
      },
      {
        id: `cmd-${opts.platform}-instances`,
        label: `${meta.label}：多开隔离工作台`,
        description: `管理 ${meta.label} 独立 Profile 多开实例、代理与设备指纹`,
        category: "AI 平台",
        keywords: [opts.platform, "多开", "实例", "代理", "指纹", "instance"],
        targetRoute: opts.platform,
        subTab: "instances",
      },
      {
        id: `cmd-${opts.platform}-automation`,
        label: `${meta.label}：自动守护与定时唤醒`,
        description: `配置 ${meta.label} AutoGuard 自动切号阈值与定时唤醒任务`,
        category: "AI 平台",
        keywords: [opts.platform, "守护", "自动切号", "唤醒", "autoguard", "wakeup"],
        targetRoute: opts.platform,
        subTab: "automation",
      },
    ],
  };
}
