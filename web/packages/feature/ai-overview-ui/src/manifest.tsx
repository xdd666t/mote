import React, { useMemo } from "react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { showMoteToast } from "@mote/core-design-system";
import { useStore } from "@mote/core-foundation";
import type { FeatureManifest } from "@mote/core-navigation";
import {
  AI_OVERVIEW_ROUTE_ID,
  type CheckinLogRecord,
  type ClientStatus,
} from "@mote/ai-sdk";
import {
  PlatformUsageWindowApp,
  type PlatformUsageWindowSettingsSlotProps,
} from "@mote/ai-usage";
import { AIHubSettingsDialog } from "@mote/ai-workbench";
import { AIOverviewIcon } from "./AIOverviewIcon";
import { AIOverviewPage } from "./AIOverviewPage";
import { TaskbarQuickSwitcherPopover } from "./popover/TaskbarQuickSwitcherPopover";

export { AI_OVERVIEW_ROUTE_ID };

const UsageWindowSettingsBridge: React.FC<PlatformUsageWindowSettingsSlotProps> = ({
  open,
  settings,
  store,
  onClose,
}) => {
  const env = useAppEnvironment();
  const overview = useStore(store, (s) => s.overview);
  const platforms = useStore(store, (s) => s.platforms);

  const clients = useMemo<ClientStatus[]>(() => {
    const out: ClientStatus[] = [];
    const seen = new Set<string>();
    for (const card of overview?.platforms ?? []) {
      if (card.client && !seen.has(card.descriptor.id)) {
        seen.add(card.descriptor.id);
        out.push(card.client);
      }
    }
    return out;
  }, [overview?.platforms]);

  const platformSettingsByPlatform = useMemo(() => {
    const out: Record<string, Record<string, unknown>> = {};
    for (const [pid, snap] of Object.entries(platforms)) {
      out[pid] = (snap.platformSettings ?? {}) as Record<string, unknown>;
    }
    return out;
  }, [platforms]);

  return (
    <AIHubSettingsDialog
      open={open}
      settings={settings}
      catalog={overview?.catalog ?? []}
      clients={clients}
      platformSettingsByPlatform={platformSettingsByPlatform}
      onClose={onClose}
      onSaveGlobal={async (next) => {
        await store.getState().updateGlobalSettings(next);
        showMoteToast("全局设置已保存");
      }}
      onSavePlatformSettings={async (plat, next) => {
        await store.getState().updatePlatformSettings(plat, next);
      }}
      onPickClientExe={async (label) => {
        const res = await env.backend
          .call("host.pickFile", { title: `选择 ${label} 可执行文件` })
          .catch(() => null);
        return res?.path ?? null;
      }}
      onPickDirectory={async (title) => {
        const res = await env.backend.call("host.pickDirectory", { title }).catch(() => null);
        return res?.path ?? null;
      }}
      onCheckinAllPlatform={async (plat) => {
        const log = await store.getState().performCheckinAll(plat, "manual");
        showMoteToast(
          `签到完成：新签 ${log.successCount} · 已签 ${log.alreadyCheckedCount} · 失败 ${log.failedCount}`,
        );
      }}
      onListCheckinLogs={async (plat) => {
        const list = await env.backend.call("ai.listCheckinLogs", { platform: plat });
        return Array.isArray(list) ? (list as unknown as CheckinLogRecord[]) : [];
      }}
      onClearCheckinLogs={async (plat) => {
        const res = await env.backend.call("ai.clearCheckinLogs", { platform: plat });
        return Boolean(res?.ok);
      }}
    />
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
  renderPage: () => <AIOverviewPage />,
  extraViews: {
    "taskbar-popover": () => <TaskbarQuickSwitcherPopover />,
    "platform-usage": () => (
      <PlatformUsageWindowApp
        renderSettingsDialog={(props) => <UsageWindowSettingsBridge {...props} />}
      />
    ),
  },
};
