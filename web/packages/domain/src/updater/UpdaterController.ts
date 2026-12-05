import type { BackendClient } from "@mote/app-desktop-ipc";
import {
  isUpdaterVersionSnoozed,
  normalizeUpdaterStatus,
  type UpdatePromptCallbacks,
  type UpdatePromptDialogOptions,
  type UpdaterPromptDialogPresenter,
  type UpdaterPromptInfo,
  type UpdaterPromptSession,
} from "./UpdatePromptContracts";

let activePresenter: UpdaterPromptDialogPresenter | null = null;
const manualDispatchListeners = new Set<(info: UpdaterPromptInfo) => void>();

// registerUpdaterPromptPresenter 注册桌面端更新弹窗展示器，实现 domain 与 feature-updater-ui 的无头解耦。
export function registerUpdaterPromptPresenter(presenter: UpdaterPromptDialogPresenter | null): void {
  activePresenter = presenter;
}

// dispatchUpdaterPrompt 通过无头端口派发更新弹窗，不直接耦合 React 或 fe-smart-dialog。
export function dispatchUpdaterPrompt(
  info: UpdaterPromptInfo,
  onInstall: () => void,
  callbacks?: UpdatePromptCallbacks,
  options?: UpdatePromptDialogOptions,
): void {
  for (const listener of manualDispatchListeners) {
    listener(info);
  }
  if (activePresenter) {
    activePresenter(info, onInstall, callbacks, options);
  }
}

const FOREGROUND_CHECK_COOLDOWN_MS = 3_000;
const WINDOW_FOCUS_CHECK_COOLDOWN_MS = 15_000;

// createUpdaterPromptSession 统一管理 updater.progress 订阅、启动与前台唤醒检查、进度原地刷新与防重弹策略。
export function createUpdaterPromptSession(options: {
  readonly backend: BackendClient;
  readonly onInstall: (info: UpdaterPromptInfo) => void;
  readonly dialogOptions?: UpdatePromptDialogOptions;
}): UpdaterPromptSession {
  let activePrompt: UpdaterPromptInfo | null = null;
  let lastDispatchedKey = "";
  let dispatchingFromSelf = false;
  const dismissedNonForceVersions = new Set<string>();
  let disposed = false;
  let checkInFlight = false;
  let lastCheckAt = 0;
  let detachForeground: (() => void) | null = null;

  const promptKeyOf = (info: UpdaterPromptInfo): string =>
    [
      info.currentVersion ?? "",
      info.latestVersion ?? "",
      info.phase ?? "",
      info.progressPercent ?? "",
      info.forceUpdate ? "1" : "0",
      info.readyToInstall ? "1" : "0",
      info.message ?? "",
      info.releaseNotes ?? "",
    ].join("|");

  const onExternalDispatch = (info: UpdaterPromptInfo): void => {
    if (dispatchingFromSelf || disposed) return;
    if (info.latestVersion) {
      dismissedNonForceVersions.delete(info.latestVersion);
    }
    activePrompt = info;
    lastDispatchedKey = promptKeyOf(info);
  };
  manualDispatchListeners.add(onExternalDispatch);

  const openOrUpdatePrompt = (info: UpdaterPromptInfo): void => {
    if (disposed) return;
    const mergedInfo: UpdaterPromptInfo = activePrompt?.forceUpdate
      ? { ...info, forceUpdate: true }
      : info;
    const nextKey = promptKeyOf(mergedInfo);
    if (activePrompt && nextKey === lastDispatchedKey) return;
    activePrompt = mergedInfo;
    lastDispatchedKey = nextKey;
    dispatchingFromSelf = true;
    try {
      dispatchUpdaterPrompt(
        mergedInfo,
        () => options.onInstall(mergedInfo),
        {
          onClose: () => {
            if (activePrompt?.forceUpdate) return;
            if (activePrompt?.latestVersion) {
              dismissedNonForceVersions.add(activePrompt.latestVersion);
            }
            activePrompt = null;
            lastDispatchedKey = "";
          },
          onRetry: () => {
            void options.backend.call("updater.check", { manual: true });
          },
          onSkipVersion: (ver) => {
            if (activePrompt?.forceUpdate) return;
            if (ver) {
              dismissedNonForceVersions.add(ver);
            }
            void options.backend.call("updater.skipVersion", { version: ver });
          },
        },
        options.dialogOptions,
      );
    } finally {
      dispatchingFromSelf = false;
    }
  };

  const unsubProgress = options.backend.subscribe("updater.progress", (raw) => {
    if (!raw || disposed) return;
    const progress = normalizeUpdaterStatus(raw);
    if (!activePrompt) {
      const isPromptablePhase = progress.phase === "Downloading" || progress.phase === "Ready";
      if (progress.hasUpdate && (progress.forceUpdate || isPromptablePhase)) {
        const ver = progress.latestVersion;
        if (
          !progress.forceUpdate &&
          (isUpdaterVersionSnoozed(ver) || (ver && dismissedNonForceVersions.has(ver)))
        ) {
          return;
        }
        openOrUpdatePrompt(progress);
      }
      return;
    }
    if (
      activePrompt.phase === "Ready" &&
      progress.phase !== "Ready" &&
      progress.phase !== "Installing" &&
      progress.phase !== "Failed"
    ) {
      return;
    }
    openOrUpdatePrompt({
      ...activePrompt,
      ...progress,
      forceUpdate: Boolean(activePrompt.forceUpdate || progress.forceUpdate),
    });
  });

  const runCheck = async (isCancelled?: () => boolean, cooldownMs = 0): Promise<void> => {
    if (disposed || isCancelled?.() || checkInFlight) return;
    const now = Date.now();
    if (cooldownMs > 0 && lastCheckAt > 0 && now - lastCheckAt < cooldownMs) return;
    checkInFlight = true;
    try {
      const raw = await options.backend.call("updater.check", { manual: false });
      lastCheckAt = Date.now();
      if (disposed || isCancelled?.()) return;
      const res = normalizeUpdaterStatus(raw);
      if (!res.hasUpdate) return;
      if (!res.forceUpdate) {
        const ver = res.latestVersion;
        if (isUpdaterVersionSnoozed(ver) || (ver && dismissedNonForceVersions.has(ver))) {
          return;
        }
      }
      openOrUpdatePrompt(res);
    } finally {
      checkInFlight = false;
    }
  };

  const checkOnStartup = async (isCancelled?: () => boolean): Promise<void> => {
    await runCheck(isCancelled, 0);
  };

  const checkOnForeground = async (isCancelled?: () => boolean, reason?: string): Promise<void> => {
    const cooldown = reason === "window_focus" ? WINDOW_FOCUS_CHECK_COOLDOWN_MS : FOREGROUND_CHECK_COOLDOWN_MS;
    await runCheck(isCancelled, cooldown);
  };

  const attachForegroundListeners = (
    isCancelled?: () => boolean,
    shouldAutoCheck?: () => boolean,
  ): (() => void) => {
    if (detachForeground) {
      detachForeground();
      detachForeground = null;
    }
    const triggerCheck = (reason: string): void => {
      if (disposed || isCancelled?.()) return;
      if (shouldAutoCheck && !shouldAutoCheck()) return;
      void checkOnForeground(isCancelled, reason).catch(() => {});
    };

    const unsubHostForeground = options.backend.subscribe("host.appForeground", (payload) => {
      triggerCheck(payload?.reason || "host_foreground");
    });

    let wasHidden = false;
    let wasBlurred = false;
    const onVisibilityChange = () => {
      if (typeof document === "undefined") return;
      if (document.visibilityState === "hidden") {
        wasHidden = true;
      } else if (document.visibilityState === "visible" && wasHidden) {
        wasHidden = false;
        triggerCheck("visibility_visible");
      }
    };
    const onWindowBlur = () => {
      wasBlurred = true;
    };
    const onWindowFocus = () => {
      if (!wasBlurred) return;
      wasBlurred = false;
      triggerCheck("window_focus");
    };

    if (typeof document !== "undefined") {
      document.addEventListener("visibilitychange", onVisibilityChange);
    }
    if (typeof window !== "undefined") {
      window.addEventListener("blur", onWindowBlur);
      window.addEventListener("focus", onWindowFocus);
    }

    const cleanup = () => {
      unsubHostForeground();
      if (typeof document !== "undefined") {
        document.removeEventListener("visibilitychange", onVisibilityChange);
      }
      if (typeof window !== "undefined") {
        window.removeEventListener("blur", onWindowBlur);
        window.removeEventListener("focus", onWindowFocus);
      }
    };
    detachForeground = cleanup;
    return () => {
      cleanup();
      if (detachForeground === cleanup) {
        detachForeground = null;
      }
    };
  };

  const dispose = (): void => {
    if (disposed) return;
    disposed = true;
    activePrompt = null;
    lastDispatchedKey = "";
    manualDispatchListeners.delete(onExternalDispatch);
    if (detachForeground) {
      detachForeground();
      detachForeground = null;
    }
    unsubProgress();
  };

  return {
    openOrUpdatePrompt,
    checkOnStartup,
    checkOnForeground,
    attachForegroundListeners,
    dispose,
  };
}
