import type { CoreBackendEventTopicMap, CoreRpcMethodMap } from "./RpcContractMap";

export interface RpcMethodMap extends CoreRpcMethodMap {}
export type KnownRpcMethod = keyof RpcMethodMap;

export interface BackendEventTopicMap extends CoreBackendEventTopicMap {}
export type KnownBackendEventTopic = keyof BackendEventTopicMap;

export * from "./BackendClient";
export * from "./AppEnvironmentProvider";
export * from "./queryClient";
export * from "./useRpcQuery";
export * from "./useTraceState";
export * from "./RpcContractMap";
