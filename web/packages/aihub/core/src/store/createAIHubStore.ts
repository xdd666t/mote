import "../generated/rpcContract";
import "../generated/traceKeys";
import type { AppEnvironment } from "@mote/app-desktop-ipc";
import {
  createScopedStoreContext,
  createStore,
  type DisposableStoreApi,
} from "@mote/core-foundation";
import type { AIHubProgressEvent, AIHubSnapshot } from "../types";
import {
  createAIHubAccountActionsSlice,
  type AIHubAccountActionsSlice,
} from "./accountActionsSlice";
import {
  createAIHubCheckinImportSlice,
  type AIHubCheckinImportSlice,
} from "./checkinImportSlice";
import { createAIHubDialogSlice, type AIHubDialogSlice } from "./dialogSlice";
import { createAIHubFilterSlice, type AIHubFilterSlice } from "./filterSlice";
import { createAIHubInstanceSlice, type AIHubInstanceSlice } from "./instanceSlice";
import { createAIHubTransferSlice, type AIHubTransferSlice } from "./transferSlice";

export type AIHubStoreState = AIHubFilterSlice &
  AIHubDialogSlice &
  AIHubAccountActionsSlice &
  AIHubCheckinImportSlice &
  AIHubTransferSlice &
  AIHubInstanceSlice;

export type AIHubStore = DisposableStoreApi<AIHubStoreState>;

export function createAIHubStore(env: AppEnvironment): AIHubStore {
  let progressClearTimer: ReturnType<typeof setTimeout> | null = null;
  let disposed = false;

  const store = createStore<AIHubStoreState>()((set, get) => ({
    ...createAIHubFilterSlice(env, set, get),
    ...createAIHubDialogSlice(set),
    ...createAIHubAccountActionsSlice(env, set, get),
    ...createAIHubCheckinImportSlice(env, set, get),
    ...createAIHubTransferSlice(env, get),
    ...createAIHubInstanceSlice(env, set, get),
  }));

  store.getState().hydrateFromTrace();

  const unsubTrace =
    typeof env.traceManager.subscribe === "function"
      ? env.traceManager.subscribe(() => {
          if (!disposed) store.getState().hydrateFromTrace();
        })
      : () => {};

  const unsubRemoteTrace = env.backend.subscribe("trace.updated", (payload) => {
    if (disposed || !payload || typeof payload !== "object") return;
    const updates = (payload as { updates?: Record<string, string> }).updates;
    if (!updates) return;
    if (Object.keys(updates).some((k) => k.startsWith("aihub."))) {
      if (typeof env.traceManager.hydrateFromBackend === "function") {
        void env.traceManager.hydrateFromBackend();
      }
    }
  });

  const unsubUpdated = env.backend.subscribe("aihub.updated", (payload) => {
    if (!disposed && payload && typeof payload === "object") {
      store.getState().applySnapshot(payload as unknown as AIHubSnapshot);
    }
  });

  const unsubProgress = env.backend.subscribe("aihub.progress", (payload) => {
    if (disposed || !payload || typeof payload !== "object") return;
    const ev = payload as unknown as AIHubProgressEvent;
    if (ev.kind === "install_agy_cli") return;
    if (progressClearTimer) {
      clearTimeout(progressClearTimer);
      progressClearTimer = null;
    }
    store.getState().setProgress(ev);
    if (ev.status === "completed" || ev.status === "failed") {
      const delayMs = ev.tracks && ev.tracks.length > 1 ? 3800 : 3000;
      progressClearTimer = setTimeout(() => {
        if (!disposed) store.getState().setProgress(null);
      }, delayMs);
    }
  });

  void store.getState().load();

  return Object.assign(store, {
    dispose: () => {
      if (disposed) return;
      disposed = true;
      unsubTrace();
      unsubRemoteTrace();
      unsubUpdated();
      unsubProgress();
      if (progressClearTimer) {
        clearTimeout(progressClearTimer);
        progressClearTimer = null;
      }
    },
  });
}

export const AIHubStoreContext = createScopedStoreContext<AIHubStoreState, AIHubStore>(
  "AIHubStore",
);
