import React, { useCallback, useEffect, useState } from "react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { useScopedStore, useStore } from "@mote/core-foundation";
import {
  createAIStore,
  getAllAIPlatformPlugins,
  getAIPlatformPlugin,
  type AIStoreApi,
  type GlobalAISettings,
} from "@mote/ai-sdk";
import { PlatformUsageView } from "./PlatformUsageView";

interface UsageTarget {
  readonly platform: string;
  readonly accountKey: string;
  readonly tab: string;
  readonly version: number;
}

function resolvePlatformId(raw: string | null | undefined): string {
  const clean = (raw ?? "").trim().toLowerCase();
  if (clean) return clean;
  return getAllAIPlatformPlugins()[0]?.id ?? "";
}

function readInitialTargetFromURL(): UsageTarget {
  if (typeof window === "undefined") {
    return { platform: resolvePlatformId(""), accountKey: "all", tab: "overview", version: 0 };
  }
  const params = new URLSearchParams(window.location.search);
  return {
    platform: resolvePlatformId(params.get("platform")),
    accountKey: (params.get("account") ?? "").trim() || "all",
    tab: (params.get("tab") ?? "").trim().toLowerCase() || "overview",
    version: 0,
  };
}

export interface PlatformUsageWindowAppProps {
  readonly renderSettingsDialog?: (props: {
    readonly open: boolean;
    readonly settings: GlobalAISettings | null;
    readonly store: AIStoreApi;
    readonly onClose: () => void;
  }) => React.ReactNode;
}

export const PlatformUsageWindowApp: React.FC<PlatformUsageWindowAppProps> = ({
  renderSettingsDialog,
}) => {
  const env = useAppEnvironment();
  const store = useScopedStore(() => createAIStore(env.backend));
  const overview = useStore(store, (s) => s.overview);
  const [target, setTarget] = useState<UsageTarget>(readInitialTargetFromURL);
  const [settingsOpen, setSettingsOpen] = useState(false);

  useEffect(() => {
    void store.getState().loadOverview();
  }, [store]);

  const effectivePlatform = target.platform || overview?.catalog[0]?.id || "";

  const closeWindow = useCallback(() => {
    void env.backend
      .call("ai.closeUsageWindow", {})
      .catch(() => {})
      .finally(() => {
        if (typeof window !== "undefined" && window.opener && typeof window.close === "function") {
          window.close();
        }
      });
  }, [env]);

  useEffect(() => {
    const label = getAIPlatformPlugin(effectivePlatform)?.displayName ?? effectivePlatform;
    if (label) {
      document.title = `${label} 用量统计 - Mote`;
    }
  }, [effectivePlatform]);

  useEffect(() => {
    const unsub = env.backend.subscribe("ai.usageWindowTarget", (payload) => {
      if (!payload || typeof payload !== "object") return;
      setTarget((prev) => ({
        platform: resolvePlatformId(payload.platform),
        accountKey: (payload.accountKey ?? "").trim() || "all",
        tab: (payload.tab ?? "").trim().toLowerCase() || "overview",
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

  return (
    <div data-testid="platform-usage-window" className="h-screen w-screen overflow-hidden">
      {effectivePlatform ? (
        <PlatformUsageView
          platform={effectivePlatform}
          env={env}
          initialAccountKey={target.accountKey}
          initialTab={target.tab}
          targetVersion={target.version}
          privacyMode={overview?.globalSettings.privacyMode ?? false}
          standaloneWindow
          onClose={closeWindow}
          onMinimize={() => void env.backend.call("ai.minimizeUsageWindow", {}).catch(() => {})}
          onMaximize={() => void env.backend.call("ai.maximizeUsageWindow", {}).catch(() => {})}
          onOpenSettings={renderSettingsDialog ? () => setSettingsOpen(true) : undefined}
        />
      ) : (
        <div className="flex h-full items-center justify-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
          正在加载平台目录...
        </div>
      )}

      {renderSettingsDialog?.({
        open: settingsOpen,
        settings: overview?.globalSettings ?? null,
        store,
        onClose: () => setSettingsOpen(false),
      })}
    </div>
  );
};
