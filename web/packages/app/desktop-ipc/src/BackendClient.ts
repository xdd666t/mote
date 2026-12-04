import type {
  BackendEventTopicMap,
  KnownBackendEventTopic,
  KnownRpcMethod,
  RpcMethodMap,
} from "./RpcContractMap";

export interface MyGoRuntimeBridge {
  call<T = unknown>(serviceMethod: string, ...args: unknown[]): Promise<T>;
  on?(eventName: string, handler: (payload: unknown) => void): () => void;
  window?: {
    startDragging?: () => void;
    minimize?: () => void;
    toggleMaximize?: () => void;
    close?: () => void;
  };
}

interface RPCResponseEnvelope<T> {
  readonly requestId?: string;
  readonly ok: boolean;
  readonly result?: T;
  readonly error?: {
    readonly code?: string;
    readonly message?: string;
  };
}

export class BackendRpcError extends Error {
  public readonly code: string;
  public constructor(code: string, message: string) {
    super(message);
    this.name = "BackendRpcError";
    this.code = code;
  }
}

function resolveMyGoRuntime(): MyGoRuntimeBridge | null {
  if (typeof window === "undefined") return null;
  const candidate = (window as unknown as { mygo?: MyGoRuntimeBridge }).mygo;
  if (candidate && typeof candidate.call === "function") {
    return candidate;
  }
  return null;
}

export class BackendClient {
  private readonly baseUrl: string;
  private reqCounter = 0;
  private eventSource: EventSource | null = null;
  private mygoEventUnsub: (() => void) | null = null;
  private closed = false;
  private readonly topicListeners = new Map<string, Set<(payload: unknown) => void>>();

  public constructor(opts?: { baseUrl?: string }) {
    this.baseUrl = opts?.baseUrl ?? "";
  }

  public isUsingNativeIPC(): boolean {
    return resolveMyGoRuntime() !== null;
  }

  public startWindowDrag(): void {
    resolveMyGoRuntime()?.window?.startDragging?.();
  }

  public call<M extends KnownRpcMethod>(
    method: M,
    params?: RpcMethodMap[M]["req"],
  ): Promise<RpcMethodMap[M]["resp"]>;
  public call<T = unknown>(method: string, params?: unknown): Promise<T>;
  public async call<T = unknown>(method: string, params?: unknown): Promise<T> {
    const mygo = resolveMyGoRuntime();
    if (mygo) {
      return mygo.call<T>("Mote.Invoke", method, params ?? {});
    }

    this.reqCounter += 1;
    const requestId = `req-${Date.now()}-${this.reqCounter}`;
    const response = await fetch(`${this.baseUrl}/api/rpc`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        requestId,
        method,
        params: params ?? {},
      }),
    });

    const envelope = (await response.json().catch(() => null)) as RPCResponseEnvelope<T> | null;
    if (!response.ok || !envelope?.ok) {
      throw new BackendRpcError(
        envelope?.error?.code ?? `HTTP_${response.status}`,
        envelope?.error?.message ?? `RPC 调用失败 (${method})`,
      );
    }
    return envelope.result as T;
  }

  public subscribe<K extends KnownBackendEventTopic>(
    topic: K,
    listener: (payload: BackendEventTopicMap[K]) => void,
  ): () => void {
    this.ensureEventStream();
    let bucket = this.topicListeners.get(topic);
    if (!bucket) {
      bucket = new Set();
      this.topicListeners.set(topic, bucket);
    }
    const wrapped = listener as (payload: unknown) => void;
    bucket.add(wrapped);
    return () => {
      bucket?.delete(wrapped);
    };
  }

  private ensureEventStream(): void {
    if (this.closed || this.mygoEventUnsub || this.eventSource || typeof window === "undefined") {
      return;
    }
    const mygo = resolveMyGoRuntime();
    if (mygo?.on) {
      this.mygoEventUnsub = mygo.on("mote:event", (raw) => {
        if (!raw || typeof raw !== "object") return;
        const ev = raw as { topic?: string; payload?: unknown };
        if (typeof ev.topic === "string") {
          this.dispatchEvent(ev.topic, ev.payload);
        }
      });
      return;
    }
    if (typeof EventSource === "function") {
      const es = new EventSource(`${this.baseUrl}/api/events`);
      es.onmessage = (msg) => {
        try {
          const parsed = JSON.parse(msg.data) as { topic?: string; payload?: unknown };
          if (typeof parsed.topic === "string") {
            this.dispatchEvent(parsed.topic, parsed.payload);
          }
        } catch {
          // 忽略非 JSON 心跳
        }
      };
      this.eventSource = es;
    }
  }

  private dispatchEvent(topic: string, payload: unknown): void {
    const bucket = this.topicListeners.get(topic);
    if (!bucket) return;
    for (const fn of bucket) {
      try {
        fn(payload);
      } catch {
        // 单个监听器异常不影响其余订阅者
      }
    }
  }

  public close(): void {
    this.closed = true;
    this.mygoEventUnsub?.();
    this.mygoEventUnsub = null;
    this.eventSource?.close();
    this.eventSource = null;
    this.topicListeners.clear();
  }
}
