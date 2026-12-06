import {
  keepPreviousData,
  QueryClient,
  QueryClientProvider,
  useMutation,
  useQueries,
  useQuery,
  useQueryClient,
  type QueryKey,
  type UseQueryOptions,
  type UseQueryResult,
} from "@tanstack/react-query";
import { useAppEnvironment } from "./AppEnvironmentProvider";
import type { KnownRpcMethod, RpcMethodMap } from "./index";
import { MoteQueryKeys } from "./queryClient";

export {
  keepPreviousData,
  QueryClient,
  QueryClientProvider,
  useMutation,
  useQueries,
  useQuery,
  useQueryClient,
};
export type { QueryKey, UseQueryOptions, UseQueryResult };

export type RpcQueryOptions<TResp, TData = TResp> = Omit<
  UseQueryOptions<TResp, Error, TData, QueryKey>,
  "queryKey" | "queryFn"
> & {
  readonly queryKey?: QueryKey;
};

/**
 * 面向「按需拉取 / 可轮询 / 远端网络读查询」的强类型 RPC Query Hook。
 * 高频后端推送快照（ai.platform.updated / jobs.updated / engines.updated 等）继续保留在 Zustand Vanilla Store 中。
 */
export function useRpcQuery<
  M extends KnownRpcMethod,
  TData = RpcMethodMap[M]["resp"],
>(
  method: M,
  params?: RpcMethodMap[M]["req"],
  options?: RpcQueryOptions<RpcMethodMap[M]["resp"], TData>,
): UseQueryResult<TData, Error> {
  const env = useAppEnvironment();
  const { queryKey, ...rest } = options ?? {};
  return useQuery<RpcMethodMap[M]["resp"], Error, TData, QueryKey>({
    queryKey: queryKey ?? MoteQueryKeys.rpc(method, params),
    queryFn: () => env.backend.call(method, params),
    ...rest,
  });
}

/**
 * 工坊本地引擎可用性查询（doc.availability / media.availability / sys.availability / vision.availability）：
 * 挂载在 `MoteQueryKeys.availabilityPrefix` 下，收到 `engines.updated` 自动失效重拉。
 */
export function useAvailabilityQuery<
  M extends KnownRpcMethod,
  TData = RpcMethodMap[M]["resp"],
>(
  method: M,
  options?: RpcQueryOptions<RpcMethodMap[M]["resp"], TData>,
): UseQueryResult<TData, Error> {
  const { queryKey, staleTime = 60_000, ...rest } = options ?? {};
  return useRpcQuery(method, {} as RpcMethodMap[M]["req"], {
    queryKey: queryKey ?? MoteQueryKeys.availability(method),
    staleTime,
    ...rest,
  });
}
