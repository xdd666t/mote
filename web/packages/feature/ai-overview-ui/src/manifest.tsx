import React, { Suspense, useEffect, useMemo } from "react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { showMoteToast } from "@mote/core-design-system";
import { useStore } from "@mote/core-foundation";
import type { FeatureManifest } from "@mote/core-navigation";
import { AI_OVERVIEW_ROUTE_ID } from "@mote/ai-sdk";
import type { PlatformUsageWindowSettingsSlotProps } from "@mote/ai-usage";
import { AIOverviewIcon } from "./AIOverviewIcon";

const LazyAIOverviewPage = React.lazy(() =>
  import("./AIOverviewPage").then((m) => ({ default: m.AIOverviewPage })),
);
const LazyTaskbarQuickSwitcherPopover = React.lazy(() =>
  import("./popover/TaskbarQuickSwitcherPopover").then((m) => ({
    default: m.TaskbarQuickSwitcherPopover,
  })),
);
const LazyPlatformUsageWindowApp = React.lazy(() =>
  import("@mote/ai-usage").then((m) => ({ default: m.PlatformUsageWindowApp })),
);
const LazyQuotaRefreshStrategyDialog = React.lazy(() =>
  import("@mote/ai-workbench").then((m) => ({ default: m.QuotaRefreshStrategyDialog })),
);

export { AI_OVERVIEW_ROUTE_ID };

const UsageWindowSettingsBridge: React.FC<PlatformUsageWindowSettingsSlotProps> = ({
  open,
  platform,
  settings,
  store,
  onClose,
}) => {
  const env = useAppEnvironment();
  const overview = useStore(store, (s) => s.overview);
  const platforms = useStore(store, (s) => s.platforms);

  useEffect(() => {
    if (!open) return;
    const st = store.getState();
    const targetIds = new Set<string>();
    if (platform) targetIds.add(platform);
    for (const desc of overview?.catalog ?? []) {
      targetIds.add(desc.id);
    }
    for (const pid of targetIds) {
      if (!st.platforms[pid]) {
        void st.loadPlatform(pid);
      }
    }
  }, [open, platform, overview?.catalog, store]);

  const platformSettingsByPlatform = useMemo(() => {
    const out: Record<string, Record<string, unknown>> = {};
    for (const [pid, snap] of Object.entries(platforms)) {
      out[pid] = (snap.platformSettings ?? {}) as Record<string, unknown>;
    }
    return out;
  }, [platforms]);

  return (
    <Suspense fallback={null}>
      <LazyQuotaRefreshStrategyDialog
        open={open}
        initialPlatform={platform || undefined}
        initialTab={platform ? "platforms" : "global"}
        catalog={overview?.catalog ?? []}
        settings={settings}
        platformSettingsByPlatform={platformSettingsByPlatform}
        liveQuotaLogPath={overview?.liveQuotaLogPath}
        onClose={onClose}
        onSaveGlobal={async (next) => {
          await store.getState().updateGlobalSettings(next);
          showMoteToast("刷新与本地计算策略已保存");
        }}
        onSavePlatformSettings={async (plat, next) => {
          await store.getState().updatePlatformSettings(plat, next);
        }}
        onAfterSaveRecompute={() => {
          void store.getState().recomputeLiveQuota();
        }}
        onOpenPath={(path) => {
          void env.backend.call("host.openPath", { path }).catch(() => showMoteToast("打开路径失败"));
        }}
        onCopyText={(text, label = "内容") => {
          void env.backend
            .call("host.writeClipboard", { text })
            .then(() => showMoteToast(`已复制${label}`))
            .catch(() => showMoteToast("复制失败"));
        }}
      />
    </Suspense>
  );
};

export const aiOverviewFeatureManifest: FeatureManifest = {
  id: AI_OVERVIEW_ROUTE_ID,
  order: 10,
  defaultPinned: true,
  route: {
    id: AI_OVERVIEW_ROUTE_ID,
    label: "AI 总览",
    shortLabel: "AI 总览",
    description: "聚合全部 AI 编程平台的当前生效账号、智能推荐接棒、全局签到与跨平台检索",
    phaseStatus: "live",
    keywords: ["ai", "overview", "quota", "总览", "额度", "切号", "推荐", "全局"],
    pinEligible: true,
    fixedSelectable: false,
    visibleInToolbox: true,
  },
  icon: AIOverviewIcon,
  renderPage: () => (
    <Suspense fallback={null}>
      <LazyAIOverviewPage />
    </Suspense>
  ),
  extraViews: {
    "taskbar-popover": () => (
      <Suspense fallback={null}>
        <LazyTaskbarQuickSwitcherPopover />
      </Suspense>
    ),
    "platform-usage": () => (
      <Suspense fallback={null}>
        <LazyPlatformUsageWindowApp
          renderSettingsDialog={(props) => <UsageWindowSettingsBridge {...props} />}
        />
      </Suspense>
    ),
  },
};
