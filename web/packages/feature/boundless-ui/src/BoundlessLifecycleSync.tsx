import React, { useEffect, useRef } from "react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import {
  registerToolboxExtensions,
  unregisterToolboxExtensions,
} from "@mote/core-navigation";
import { BoundlessToolboxSection } from "./BoundlessToolboxSection";
import { parseBoundlessStatusSnapshot, type BoundlessStatusSnapshot } from "./fusionBridge";
import { syncBoundlessSnapshotToRegistry } from "./registrySync";

const BOUNDLESS_TOOLBOX_EXT_ID = "boundless-module-manager";

export function registerBoundlessToolboxExtension(): void {
  registerToolboxExtensions([
    {
      id: BOUNDLESS_TOOLBOX_EXT_ID,
      order: 10,
      render: () => <BoundlessToolboxSection />,
    },
  ]);
}

/**
 * 挂载在应用根部（App.tsx）的无头同步器：
 * 1. 向百宝箱注册「无界融合模块」管理卡片；
 * 2. 等待 trace 与 boundless.status 就绪后动态装卸无界工坊节点，确保默认不自动占用侧边栏。
 */
export const BoundlessLifecycleSync: React.FC = () => {
  const env = useAppEnvironment();
  const traceHydratedRef = useRef(false);
  const latestSnapshotRef = useRef<BoundlessStatusSnapshot | null>(null);

  useEffect(() => {
    registerBoundlessToolboxExtension();
    let cancelled = false;
    let traceTimer: ReturnType<typeof setTimeout> | null = null;

    const ackInitialPins = (installId: string) => {
      void env.backend.call("boundless.ackInitialPins", { installId }).catch(() => {});
    };

    const syncSnapshot = (snap: BoundlessStatusSnapshot) => {
      latestSnapshotRef.current = snap;
      syncBoundlessSnapshotToRegistry(snap, traceHydratedRef.current ? ackInitialPins : undefined);
    };

    const hydrateTrace =
      typeof env.traceManager?.hydrateFromBackend === "function"
        ? env.traceManager.hydrateFromBackend().catch(() => {})
        : Promise.resolve();

    void Promise.all([hydrateTrace, env.backend.call("boundless.status", {})])
      .then(([, raw]) => {
        if (cancelled) return;
        traceHydratedRef.current = true;
        syncSnapshot(parseBoundlessStatusSnapshot(raw));
      })
      .catch(() => {
        traceHydratedRef.current = true;
      });

    const unsubEvent = env.backend.subscribe("boundless.updated", (payload) => {
      if (cancelled) return;
      syncSnapshot(parseBoundlessStatusSnapshot(payload));
    });

    // 若 SQLite trace 在后完成水合导致旧侧栏列表回流，再次确保未安装或待重置的无界节点保持不固定。
    const unsubTrace =
      typeof env.traceManager?.subscribe === "function"
        ? env.traceManager.subscribe(() => {
            const cur = latestSnapshotRef.current;
            if (!cur || (cur.installed && !cur.needsInitialPinReset)) return;
            if (traceTimer !== null) clearTimeout(traceTimer);
            traceTimer = setTimeout(() => {
              traceTimer = null;
              if (!cancelled && latestSnapshotRef.current) {
                syncSnapshot(latestSnapshotRef.current);
              }
            }, 0);
          })
        : () => {};

    return () => {
      cancelled = true;
      if (traceTimer !== null) clearTimeout(traceTimer);
      unsubEvent();
      unsubTrace();
      unregisterToolboxExtensions([BOUNDLESS_TOOLBOX_EXT_ID]);
    };
  }, [env]);

  return null;
};
