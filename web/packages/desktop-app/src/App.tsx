import React, { useEffect, useMemo } from "react";
import { SmartDialogProvider } from "fe-smart-dialog/react";
import { AppEnvironmentProvider, BackendClient, useAppEnvironment } from "@mote/app-desktop-ipc";
import { ShellPage, type RouteRendererMap } from "@mote/app-shell";
import { MoteThemeProvider, MoteToast, useMoteTheme } from "@mote/core-design-system";
import { MainRouteIds } from "@mote/core-navigation";
import { OperationTraceKeys, OperationTraceManager } from "@mote/core-persistence";
import {
  createUpdaterPromptSession,
  normalizeSettingsSnapshot,
  registerUpdaterPromptPresenter,
} from "@mote/domain";
import { AIHubPage, FloatingCardApp } from "@mote/feature-aihub-ui";
import { DocPage } from "@mote/feature-doc-ui";
import { EnginesPage } from "@mote/feature-engines-ui";
import { MediaPage } from "@mote/feature-media-ui";
import { SettingsPage } from "@mote/feature-settings-ui";
import { SysGeekPage } from "@mote/feature-sysgeek-ui";
import { registerDesktopUpdaterPresenter } from "@mote/feature-updater-ui";
import { VisionPage } from "@mote/feature-vision-ui";

const ThemeSynchronizer: React.FC<{ readonly children: React.ReactNode }> = ({ children }) => {
  const env = useAppEnvironment();
  const { applyAppearance } = useMoteTheme();

  useEffect(() => {
    let cancelled = false;
    void env.backend
      .call("settings.snapshot", {})
      .then((raw) => {
        if (cancelled) return;
        const norm = normalizeSettingsSnapshot(raw);
        applyAppearance(norm.settings.appearance);
      })
      .catch(() => {});

    const unsub = env.backend.subscribe("settings.updated", (payload) => {
      const norm = normalizeSettingsSnapshot(payload);
      applyAppearance(norm.settings.appearance);
    });
    return () => {
      cancelled = true;
      unsub();
    };
  }, [env, applyAppearance]);

  return <>{children}</>;
};

export const App: React.FC = () => {
  const isFloatingCard = useMemo(() => {
    if (typeof window === "undefined") return false;
    return new URLSearchParams(window.location.search).get("view") === "floating-card";
  }, []);

  const env = useMemo(() => {
    const backend = new BackendClient();
    const traceManager = new OperationTraceManager({ backend });
    return { backend, traceManager };
  }, []);

  useEffect(() => {
    if (isFloatingCard) {
      void env.traceManager.hydrateFromBackend().catch(() => {});
      return () => {
        env.traceManager.dispose?.();
        env.backend.close();
      };
    }

    registerDesktopUpdaterPresenter();
    let cancelled = false;
    const promptSession = createUpdaterPromptSession({
      backend: env.backend,
      onInstall: () => {
        void env.backend.call("updater.install", {}).catch(() => {});
      },
    });
    const shouldAutoCheck = () => env.traceManager.get(OperationTraceKeys.updaterAutoCheck) !== "false";
    const detachForeground = promptSession.attachForegroundListeners(() => cancelled, shouldAutoCheck);

    void (async () => {
      try {
        await env.traceManager.hydrateFromBackend();
        if (cancelled || !shouldAutoCheck()) return;
        await promptSession.checkOnStartup(() => cancelled);
      } catch {
        // 离线或单测环境下静默忽略启动自动检查异常
      }
    })();

    return () => {
      cancelled = true;
      detachForeground();
      promptSession.dispose();
      registerUpdaterPromptPresenter(null);
      env.traceManager.dispose?.();
      env.backend.close();
    };
  }, [env, isFloatingCard]);

  const initialAppearance = useMemo(() => {
    const mode = env.traceManager.get(OperationTraceKeys.settingsThemeMode);
    const accent = env.traceManager.get(OperationTraceKeys.settingsAccentColor);
    const fontSizeRaw = Number(env.traceManager.get(OperationTraceKeys.settingsFontSize));
    const uiScaleRaw = Number(env.traceManager.get(OperationTraceKeys.settingsUIScale));
    return {
      themeMode: (mode === "light" || mode === "dark" ? mode : "system") as "system" | "light" | "dark",
      accentColor: accent.startsWith("#") ? accent : "#2563EB",
      fontSize: (fontSizeRaw === 16 || fontSizeRaw === 18 ? fontSizeRaw : 14) as 14 | 16 | 18,
      uiScale: Number.isFinite(uiScaleRaw) && uiScaleRaw >= 85 && uiScaleRaw <= 130 ? uiScaleRaw : 100,
    };
  }, [env]);

  const routeRenderers = useMemo<RouteRendererMap>(
    () => ({
      [MainRouteIds.aihub]: () => <AIHubPage />,
      [MainRouteIds.vision]: () => <VisionPage />,
      [MainRouteIds.doc]: () => <DocPage />,
      [MainRouteIds.media]: () => <MediaPage />,
      [MainRouteIds.sysgeek]: () => <SysGeekPage />,
      [MainRouteIds.engines]: () => <EnginesPage />,
      [MainRouteIds.settings]: () => <SettingsPage />,
    }),
    [],
  );

  return (
    <AppEnvironmentProvider value={env}>
      <MoteThemeProvider
        initialThemeMode={initialAppearance.themeMode}
        initialAccentColor={initialAppearance.accentColor}
        initialFontSize={initialAppearance.fontSize}
        initialUIScale={initialAppearance.uiScale}
      >
        <ThemeSynchronizer>
          <SmartDialogProvider
            autoTrackHistory={false}
            toastBuilder={(message) => <MoteToast message={message} />}
          >
            {isFloatingCard ? <FloatingCardApp /> : <ShellPage routeRenderers={routeRenderers} />}
          </SmartDialogProvider>
        </ThemeSynchronizer>
      </MoteThemeProvider>
    </AppEnvironmentProvider>
  );
};
