import React, { useEffect, useState } from "react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { useScopedStore } from "@mote/core-foundation";
import { OperationTraceKeys } from "@mote/core-persistence";
import {
  AI_OVERVIEW_ROUTE_ID,
  AIHubStoreContext,
  createAIHubStore,
  isAIPlatformRouteId,
  useForegroundActiveRefresh,
  type AIPlatformScope,
} from "@mote/aihub-core";
import { AIHubDialogsHost, AIHubProgressBannerHost } from "./AIHubDialogsHost";

function resolveForegroundRefreshScope(activeRoute: string): AIPlatformScope | null {
  const clean = activeRoute.trim();
  if (clean === AI_OVERVIEW_ROUTE_ID) return "all";
  if (isAIPlatformRouteId(clean)) return clean;
  return null;
}

const AIHubRuntimeShellChrome: React.FC<{
  readonly fallbackScope?: AIPlatformScope;
}> = ({ fallbackScope }) => {
  const env = useAppEnvironment();
  const store = AIHubStoreContext.useStoreApi();
  const [nowMs, setNowMs] = useState(() => Date.now());

  useEffect(() => {
    const timer = setInterval(() => setNowMs(Date.now()), 30_000);
    return () => clearInterval(timer);
  }, []);

  useForegroundActiveRefresh(() => {
    const route = env.traceManager.get(OperationTraceKeys.shellActiveRoute);
    const scope = resolveForegroundRefreshScope(route) ?? fallbackScope ?? null;
    if (scope) {
      void store.getState().refreshActiveOnForeground(scope);
    }
  });

  return (
    <>
      <div className="pointer-events-none fixed bottom-4 right-4 z-40 flex flex-col items-end gap-2">
        <AIHubProgressBannerHost />
      </div>
      <AIHubDialogsHost nowMs={nowMs} />
    </>
  );
};

/**
 * 挂载在应用壳顶层的唯一 AI 运行时宿主：
 * 8 个独立 AI 侧边栏 Tab（AI 总览 + 7 个平台）共享同一份 AIHubStore、SSE 订阅、前台顺手刷新与全局弹窗宿主，
 * 避免 Keep-Alive 多 Tab 造成重复 RPC 拉取与多份弹窗叠层。
 */
export const AIHubRuntimeProvider: React.FC<{
  readonly children: React.ReactNode;
}> = ({ children }) => {
  const env = useAppEnvironment();
  const store = useScopedStore(() => createAIHubStore(env));

  return (
    <AIHubStoreContext.Provider store={store}>
      {children}
      <AIHubRuntimeShellChrome />
    </AIHubStoreContext.Provider>
  );
};

const LocalFallbackAIHubRuntime: React.FC<{
  readonly fallbackScope: AIPlatformScope;
  readonly children: React.ReactNode;
}> = ({ fallbackScope, children }) => {
  const env = useAppEnvironment();
  const store = useScopedStore(() => createAIHubStore(env));

  return (
    <AIHubStoreContext.Provider store={store}>
      {children}
      <AIHubRuntimeShellChrome fallbackScope={fallbackScope} />
    </AIHubStoreContext.Provider>
  );
};

/**
 * 若上层已存在 AIHubRuntimeProvider 则零开销复用；
 * 若在单测中独立渲染某个平台 Tab 页面，自动降级为局部作用域 Store 与弹窗宿主。
 */
export const AIHubStoreBoundary: React.FC<{
  readonly fallbackScope: AIPlatformScope;
  readonly children: React.ReactNode;
}> = ({ fallbackScope, children }) => {
  const existing = AIHubStoreContext.useOptionalStoreApi();
  if (existing) {
    return <>{children}</>;
  }
  return <LocalFallbackAIHubRuntime fallbackScope={fallbackScope}>{children}</LocalFallbackAIHubRuntime>;
};
