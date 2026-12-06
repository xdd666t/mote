import React, { useCallback, useEffect, useState } from "react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { useObserveState, useScopedViewModel } from "@mote/core-foundation";
import {
  DefaultAIHubSettings,
  DefaultAntigravitySmartRefreshSettings,
  type AIPlatformId,
} from "../types";
import { AIHubViewModel } from "../AIHubViewModel";
import { PlatformMetaMap } from "../platformMeta";
import { AIHubSettingsDialog } from "../dialogs/AIHubSettingsDialog";
import type { AGUsageModalTab } from "./types";
import { PlatformUsageView } from "./PlatformUsageView";

const VALID_PLATFORMS: readonly AIPlatformId[] = [
  "antigravity",
  "codex",
  "workbuddy",
  "trae",
  "qoder",
  "kiro",
  "cursor",
];

function parsePlatform(raw: string | null | undefined): AIPlatformId {
  const lower = (raw ?? "").trim().toLowerCase();
  if ((VALID_PLATFORMS as readonly string[]).includes(lower)) {
    return lower as AIPlatformId;
  }
  return "antigravity";
}

function parseTab(raw: string | null | undefined): AGUsageModalTab {
  const lower = (raw ?? "").trim().toLowerCase();
  if (lower === "overview" || lower === "requests" || lower === "errors" || lower === "quota") {
    return lower;
  }
  return "overview";
}

interface UsageWindowTargetState {
  readonly platform: AIPlatformId;
  readonly accountKey: string;
  readonly tab: AGUsageModalTab;
  readonly version: number;
}

function readInitialTargetFromURL(): UsageWindowTargetState {
  if (typeof window === "undefined") {
    return { platform: "antigravity", accountKey: "all", tab: "overview", version: 0 };
  }
  const params = new URLSearchParams(window.location.search);
  return {
    platform: parsePlatform(params.get("platform")),
    accountKey: (params.get("account") ?? "").trim() || "all",
    tab: parseTab(params.get("tab")),
    version: 0,
  };
}

export const PlatformUsageWindowApp: React.FC = () => {
  const env = useAppEnvironment();
  const vm = useScopedViewModel(() => new AIHubViewModel(env));
  const state = useObserveState(vm.state);
  const [target, setTarget] = useState<UsageWindowTargetState>(readInitialTargetFromURL);
  const [settingsOpen, setSettingsOpen] = useState(false);

  const closeWindow = useCallback(() => {
    void env.backend
      .call("aihub.closeUsageWindow", {})
      .then(() => {
        if (typeof window !== "undefined" && window.opener && typeof window.close === "function") {
          window.close();
        }
      })
      .catch(() => {
        if (typeof window !== "undefined" && window.opener && typeof window.close === "function") {
          window.close();
        }
      });
  }, [env]);

  useEffect(() => {
    const label = PlatformMetaMap[target.platform]?.label ?? target.platform;
    document.title = `${label} 用量统计 - Mote`;
  }, [target.platform]);

  useEffect(() => {
    const unsub = env.backend.subscribe("aihub.usageWindowTarget", (payload) => {
      if (!payload || typeof payload !== "object") return;
      const p = payload as { platform?: string; accountKey?: string; tab?: string };
      setTarget((prev) => ({
        platform: parsePlatform(p.platform),
        accountKey: (p.accountKey ?? "").trim() || "all",
        tab: parseTab(p.tab),
        version: prev.version + 1,
      }));
    });
    return () => unsub();
  }, [env]);

  useEffect(() => {
    const onKeyDown = (ev: KeyboardEvent) => {
      if (ev.key !== "Escape" || ev.defaultPrevented) return;
      if (settingsOpen || document.querySelector('[role="dialog"]')) return;
      closeWindow();
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [closeWindow, settingsOpen]);

  const snap = state.snapshot;
  const settings = snap?.settings ?? DefaultAIHubSettings;

  return (
    <div data-testid="platform-usage-window" className="h-screen w-screen overflow-hidden">
      <PlatformUsageView
        platform={target.platform}
        env={env}
        initialAccountKey={target.accountKey}
        initialTab={target.tab}
        targetVersion={target.version}
        smartRefreshSettings={settings.antigravitySmartRefresh ?? DefaultAntigravitySmartRefreshSettings}
        privacyMode={settings.privacyMode}
        standaloneWindow
        onClose={closeWindow}
        onMinimize={() => void env.backend.call("aihub.minimizeUsageWindow", {}).catch(() => {})}
        onMaximize={() => void env.backend.call("aihub.maximizeUsageWindow", {}).catch(() => {})}
        onUpdateSmartRefresh={async (next) => {
          await vm.updateSettings({ antigravitySmartRefresh: next });
        }}
        onOpenSettings={() => setSettingsOpen(true)}
      />

      <AIHubSettingsDialog
        open={settingsOpen}
        settings={settings}
        clients={snap?.clients ?? []}
        onClose={() => setSettingsOpen(false)}
        onSave={(patch) => vm.updateSettings(patch)}
        onPickClientExe={(lbl) => vm.pickClientExecutable(lbl)}
        onPickDirectory={(t) => vm.transfer.pickDirectory(t)}
        onCheckinAllWorkBuddy={() => vm.performWorkBuddyCheckinAll()}
        onCheckinAllPlatform={(p) => vm.performPlatformCheckinAll(p)}
        onListCheckinLogs={(p) => vm.transfer.listCheckinLogs(p)}
        onClearCheckinLogs={(p) => vm.transfer.clearCheckinLogs(p)}
      />
    </div>
  );
};
