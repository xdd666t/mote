import React, { useEffect, useMemo, useRef, useState } from "react";
import { AlertTriangle, Loader2, RefreshCw } from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { MoteButton, showMoteToast, useMoteTheme } from "@mote/core-design-system";
import type { LocalFileRef } from "@mote/core-foundation";
import { MainRouteIds, useMoteNavigation } from "@mote/core-navigation";
import {
  BOUNDLESS_PROTOCOL_VERSION,
  isWorkshopToHostMessage,
  resolveWorkshopEntryUrl,
  type BoundlessHostAction,
  type BoundlessRelayedFile,
  type BoundlessRelayPayload,
  type BoundlessThemeTokens,
  type BoundlessWorkshopManifest,
  type HostToWorkshopMessage,
} from "./fusionBridge";

function randomChannelId(): string {
  if (typeof crypto !== "undefined" && typeof crypto.randomUUID === "function") {
    return crypto.randomUUID();
  }
  return `mote-bl-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
}

function toMoteLocalFileRefs(files: readonly BoundlessRelayedFile[]): LocalFileRef[] {
  return files.map((f, idx) => ({
    token: f.token || `bl-${Date.now()}-${idx}`,
    path: f.path || "",
    name: f.name,
    ext: f.ext,
    sizeBytes: f.sizeBytes,
    mimeType: f.mimeType,
    streamUrl: f.streamUrl || "",
    addedAt: f.addedAt ?? Date.now(),
    sourceLabel: f.sourceLabel,
  }));
}

export interface BoundlessWorkshopHostProps {
  readonly workshop: BoundlessWorkshopManifest;
  readonly endpointUrl: string;
  readonly sessionToken?: string;
  readonly nativeBackend: boolean;
  readonly version?: string;
}

export const BoundlessWorkshopHost: React.FC<BoundlessWorkshopHostProps> = ({
  workshop,
  endpointUrl,
  sessionToken,
  nativeBackend,
  version,
}) => {
  const env = useAppEnvironment();
  const theme = useMoteTheme();
  const nav = useMoteNavigation();

  const [reloadSeed, setReloadSeed] = useState(0);
  const [ready, setReady] = useState(false);
  const [timedOut, setTimedOut] = useState(false);

  const iframeRef = useRef<HTMLIFrameElement | null>(null);
  const readyRef = useRef(false);
  const queuedRelayRef = useRef<BoundlessRelayPayload | null>(null);

  const channel = useMemo(() => randomChannelId(), [workshop.id, endpointUrl, version, reloadSeed]);
  const entryUrl = useMemo(() => {
    if (!endpointUrl) return "";
    return resolveWorkshopEntryUrl(endpointUrl, workshop.entryPath, channel);
  }, [endpointUrl, workshop.entryPath, channel]);

  const expectedOrigin = useMemo(() => {
    if (!entryUrl) return "";
    try {
      return new URL(entryUrl).origin;
    } catch {
      return "";
    }
  }, [entryUrl]);

  const themeTokens = useMemo<BoundlessThemeTokens>(
    () => ({
      themeMode: theme.themeMode,
      resolvedDark: theme.resolvedDark,
      accentColor: theme.accentColor,
      fontSize: theme.fontSize,
      uiScale: theme.uiScale,
    }),
    [theme.themeMode, theme.resolvedDark, theme.accentColor, theme.fontSize, theme.uiScale],
  );

  const isActive = nav.activeRoute === workshop.id;

  const latestRef = useRef({
    env,
    nav,
    themeTokens,
    isActive,
    endpointUrl,
    sessionToken,
    nativeBackend,
  });
  latestRef.current = {
    env,
    nav,
    themeTokens,
    isActive,
    endpointUrl,
    sessionToken,
    nativeBackend,
  };

  const postToIframe = (msg: HostToWorkshopMessage) => {
    const win = iframeRef.current?.contentWindow;
    if (!win || !expectedOrigin) return;
    win.postMessage(msg, expectedOrigin);
  };

  useEffect(() => {
    readyRef.current = false;
    setReady(false);
    setTimedOut(false);
    if (!entryUrl || !expectedOrigin) return;

    const timer = window.setTimeout(() => {
      if (!readyRef.current) setTimedOut(true);
    }, 10000);

    const dispatchHostAction = async (
      action: BoundlessHostAction,
      params?: Record<string, unknown>,
    ): Promise<unknown> => {
      const backend = latestRef.current.env.backend;
      const p = params ?? {};
      switch (action) {
        case "pickFile":
          return backend.call("host.pickFile", p as { title?: string; defaultDir?: string });
        case "pickFiles":
          return backend.call("host.pickFiles", p as { title?: string; defaultDir?: string; extensions?: string[] });
        case "pickDirectory":
          return backend.call("host.pickDirectory", p as { title?: string; defaultDir?: string });
        case "saveFileAs":
          return backend.call("host.saveFileAs", p as { sourcePath: string; title?: string; defaultName?: string });
        case "openPath":
          return backend.call("host.openPath", p as { path: string });
        case "showInFolder":
          return backend.call("host.showInFolder", p as { path: string });
        case "openExternal":
          return backend.call("host.openExternal", p as { url: string });
        case "writeClipboard":
          return backend.call("host.writeClipboard", p as { text: string });
        case "readClipboard":
          return backend.call("host.readClipboard", {});
        default:
          throw new Error(`UNSUPPORTED_HOST_ACTION:${action}`);
      }
    };

    const onMessage = (event: MessageEvent) => {
      if (event.source !== iframeRef.current?.contentWindow) return;
      if (event.origin !== expectedOrigin) return;
      if (!isWorkshopToHostMessage(event.data)) return;
      const msg = event.data;
      if (msg.channel !== channel) return;

      const cur = latestRef.current;

      switch (msg.type) {
        case "boundless:ready": {
          readyRef.current = true;
          window.clearTimeout(timer);
          setReady(true);
          setTimedOut(false);
          const pending = cur.nav.consumeRelay(workshop.id);
          const initRelay: BoundlessRelayPayload | null = pending
            ? {
                id: pending.id,
                targetWorkshopId: workshop.id,
                subTab: pending.subTab,
                textPayload: pending.textPayload,
                sourceLabel: pending.sourceLabel,
                files: pending.files.map((f) => ({
                  ...f,
                  streamUrl: cur.env.backend.resolveStreamUrl(f),
                })),
              }
            : queuedRelayRef.current;
          queuedRelayRef.current = null;
          const highlight = cur.nav.highlightEngineId;
          if (highlight && cur.isActive) {
            cur.nav.clearHighlightEngine();
          }
          postToIframe({
            type: "boundless:init",
            protocolVersion: BOUNDLESS_PROTOCOL_VERSION,
            channel,
            apiBaseUrl: cur.endpointUrl.replace(/\/+$/, ""),
            sessionToken: cur.sessionToken,
            nativeBackend: cur.nativeBackend,
            theme: cur.themeTokens,
            active: cur.isActive,
            hostCapabilities: {
              nativeDialogs: true,
              commandPalette: true,
              fileTray: true,
              settingsRoute: true,
              hostToast: true,
            },
            initialRelay: initRelay,
            highlightEngineId: highlight,
          });
          break;
        }
        case "boundless:navigate-workshop":
          if (msg.subTab) {
            cur.nav.relayToWorkshop({
              targetRoute: msg.workshopId,
              subTab: msg.subTab,
              files: [],
            });
          } else {
            cur.nav.navigate(msg.workshopId, { highlightEngineId: msg.highlightEngineId });
          }
          break;
        case "boundless:relay-files":
          cur.nav.relayToWorkshop({
            targetRoute: msg.payload.targetWorkshopId,
            subTab: msg.payload.subTab,
            files: toMoteLocalFileRefs(msg.payload.files),
            textPayload: msg.payload.textPayload,
            sourceLabel: msg.payload.sourceLabel,
          });
          break;
        case "boundless:add-to-file-tray":
          cur.nav.addToFileTray(toMoteLocalFileRefs(msg.files), msg.sourceLabel);
          break;
        case "boundless:toast":
          showMoteToast(msg.message, { tone: msg.tone });
          break;
        case "boundless:open-command-palette":
          cur.nav.openCommandPalette();
          break;
        case "boundless:open-settings":
          cur.nav.navigate(MainRouteIds.settings);
          break;
        case "boundless:host-request":
          void dispatchHostAction(msg.action, msg.params)
            .then((result) => {
              postToIframe({
                type: "boundless:host-response",
                channel,
                requestId: msg.requestId,
                ok: true,
                result,
              });
            })
            .catch((err) => {
              postToIframe({
                type: "boundless:host-response",
                channel,
                requestId: msg.requestId,
                ok: false,
                error: err instanceof Error ? err.message : String(err),
              });
            });
          break;
      }
    };

    window.addEventListener("message", onMessage);
    return () => {
      window.clearTimeout(timer);
      window.removeEventListener("message", onMessage);
    };
  }, [channel, entryUrl, expectedOrigin, workshop.id]);

  // 实时同步 Mote 主题、强调色与缩放
  useEffect(() => {
    if (!readyRef.current) return;
    postToIframe({ type: "boundless:theme", channel, theme: themeTokens });
  }, [channel, themeTokens]);

  // 实时同步 Keep-Alive 显隐状态
  useEffect(() => {
    if (!readyRef.current) return;
    postToIframe({ type: "boundless:visibility", channel, active: isActive });
  }, [channel, isActive]);

  // 消费来自 Mote 壳层的文件/子标签接力
  useEffect(() => {
    if (!isActive || !nav.pendingRelay || nav.pendingRelay.targetRoute !== workshop.id) return;
    const consumed = nav.consumeRelay(workshop.id);
    if (!consumed) return;
    const payload: BoundlessRelayPayload = {
      id: consumed.id,
      targetWorkshopId: workshop.id,
      subTab: consumed.subTab,
      textPayload: consumed.textPayload,
      sourceLabel: consumed.sourceLabel,
      files: consumed.files.map((f) => ({
        ...f,
        streamUrl: env.backend.resolveStreamUrl(f),
      })),
    };
    if (readyRef.current) {
      postToIframe({ type: "boundless:relay", channel, payload });
    } else {
      queuedRelayRef.current = payload;
    }
  }, [channel, env.backend, isActive, nav, workshop.id]);

  // 高亮特定开源引擎 ID
  useEffect(() => {
    if (!isActive || !nav.highlightEngineId || !readyRef.current) return;
    postToIframe({
      type: "boundless:navigate-subtab",
      channel,
      highlightEngineId: nav.highlightEngineId,
    });
    nav.clearHighlightEngine();
  }, [channel, isActive, nav]);

  if (!entryUrl) {
    return (
      <div
        className="flex h-full w-full flex-col items-center justify-center gap-3 p-6 text-center"
        style={{ backgroundColor: "var(--mote-app-bg)" }}
      >
        <AlertTriangle size={24} style={{ color: "var(--mote-warning)" }} />
        <div className="text-sm font-semibold">无界融合服务未运行</div>
        <p className="max-w-[360px] text-xs" style={{ color: "var(--mote-text-secondary)" }}>
          请前往「百宝箱 → 无界融合模块」重新启动或挂载无界服务。
        </p>
        <MoteButton size="sm" variant="primary" onClick={() => nav.navigate(MainRouteIds.toolbox)}>
          前往百宝箱
        </MoteButton>
      </div>
    );
  }

  return (
    <div
      data-testid={`boundless-workshop-host-${workshop.id}`}
      className="relative h-full w-full overflow-hidden"
      style={{ backgroundColor: "var(--mote-app-bg)" }}
    >
      <iframe
        ref={iframeRef}
        src={entryUrl}
        title={workshop.label}
        data-boundless-workshop={workshop.id}
        allow="clipboard-read; clipboard-write"
        className="block h-full w-full border-0 transition-opacity duration-150"
        style={{ opacity: ready ? 1 : 0 }}
      />

      {!ready && (
        <div
          className="absolute inset-0 flex flex-col items-center justify-center gap-3 p-6 text-center"
          style={{ backgroundColor: "var(--mote-app-bg)" }}
        >
          {timedOut ? (
            <>
              <AlertTriangle size={22} style={{ color: "var(--mote-warning)" }} />
              <div className="text-xs font-semibold">
                加载无界工坊「{workshop.label}」超时
              </div>
              <p className="max-w-[380px] text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                请检查无界服务（{endpointUrl}）是否正常响应，或点击重试。
              </p>
              <MoteButton
                size="sm"
                variant="secondary"
                icon={<RefreshCw size={12} />}
                onClick={() => setReloadSeed((s) => s + 1)}
              >
                重新连接
              </MoteButton>
            </>
          ) : (
            <>
              <Loader2 size={20} className="animate-spin" style={{ color: "var(--mote-accent)" }} />
              <div className="text-xs font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                正在无缝融合「{workshop.label}」...
              </div>
            </>
          )}
        </div>
      )}
    </div>
  );
};
