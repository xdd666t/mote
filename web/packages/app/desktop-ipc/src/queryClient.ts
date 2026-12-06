import { QueryClient } from "@tanstack/react-query";
import type { BackendClient } from "./BackendClient";

export function createMoteQueryClient(): QueryClient {
  return new QueryClient({
    defaultOptions: {
      queries: {
        staleTime: 15_000,
        gcTime: 5 * 60_000,
        retry: false,
        refetchOnWindowFocus: false,
        refetchOnReconnect: false,
      },
      mutations: {
        retry: false,
      },
    },
  });
}

export const MoteQueryKeys = {
  rpcRoot: ["mote", "rpc"] as const,
  rpc: (method: string, params?: unknown) =>
    params === undefined
      ? (["mote", "rpc", method] as const)
      : (["mote", "rpc", method, params] as const),
  availabilityPrefix: ["mote", "availability"] as const,
  availability: (method: string) => ["mote", "availability", method] as const,
} as const;

/**
 * 将 Go 后端核心平台事件桥接为 TanStack Query 缓存失效：
 * 当本地引擎安装/卸载/重扫完成推送 `engines.updated` 时，自动失效所有工坊的可用性查询。
 */
export function bindCoreBackendQueryInvalidations(
  backend: Pick<BackendClient, "subscribe">,
  queryClient: QueryClient,
): () => void {
  if (typeof backend?.subscribe !== "function") {
    return () => {};
  }
  const unsubEngines = backend.subscribe("engines.updated", () => {
    void queryClient.invalidateQueries({ queryKey: MoteQueryKeys.availabilityPrefix });
  });
  return () => {
    unsubEngines();
  };
}
