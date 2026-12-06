import { QueryClient } from "@tanstack/react-query";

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
} as const;
