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
 * 将 Go 后端核心平台事件桥接为 TanStack Query 缓存失效。
 */
export function bindCoreBackendQueryInvalidations(
  backend: Pick<BackendClient, "subscribe">,
  _queryClient: QueryClient,
): () => void {
  if (typeof backend?.subscribe !== "function") {
    return () => {};
  }
  return () => {};
}
