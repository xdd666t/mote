import React, { useEffect } from "react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import {
  registerToolboxExtensions,
  unregisterToolboxExtensions,
} from "@mote/core-navigation";
import { BoundlessToolboxSection } from "./BoundlessToolboxSection";
import { parseBoundlessStatusSnapshot } from "./fusionBridge";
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
 * 2. 启动时读取 boundless.status 并实时订阅 boundless.updated，动态装卸无界工坊节点。
 */
export const BoundlessLifecycleSync: React.FC = () => {
  const env = useAppEnvironment();

  useEffect(() => {
    registerBoundlessToolboxExtension();
    let cancelled = false;

    void env.backend
      .call("boundless.status", {})
      .then((raw) => {
        if (cancelled) return;
        syncBoundlessSnapshotToRegistry(parseBoundlessStatusSnapshot(raw));
      })
      .catch(() => {
        // 离线或精简单测环境忽略
      });

    const unsub = env.backend.subscribe("boundless.updated", (payload) => {
      syncBoundlessSnapshotToRegistry(parseBoundlessStatusSnapshot(payload));
    });

    return () => {
      cancelled = true;
      unsub();
      unregisterToolboxExtensions([BOUNDLESS_TOOLBOX_EXT_ID]);
    };
  }, [env]);

  return null;
};
