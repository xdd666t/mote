import {
  DefaultOperationTraceValues,
  OperationTraceKeys,
  type OperationTraceKey,
} from "./OperationTraceKeys";

export { DefaultOperationTraceValues, OperationTraceKeys, type OperationTraceKey };

export interface TraceBackendTransport {
  call<T = unknown>(method: string, params?: unknown): Promise<T>;
}

const LOCAL_STORAGE_KEY = "mote.operation_trace.v1";

/**
 * 现场记忆管理器：即时落盘本地缓存 + 异步防抖同步至 Go SQLite，保障零闪烁首屏恢复。
 */
export class OperationTraceManager {
  private readonly backend: TraceBackendTransport;
  private readonly values: Record<string, string> = { ...DefaultOperationTraceValues };
  private readonly listeners = new Set<() => void>();
  private pending: Record<string, string> = {};
  private flushTimer: ReturnType<typeof setTimeout> | null = null;

  public constructor(opts: { backend: TraceBackendTransport }) {
    this.backend = opts.backend;
    this.hydrateFromLocalCache();
  }

  private hydrateFromLocalCache(): void {
    try {
      const raw = window.localStorage?.getItem(LOCAL_STORAGE_KEY);
      if (!raw) return;
      const parsed = JSON.parse(raw) as Record<string, unknown>;
      for (const key of Object.keys(DefaultOperationTraceValues)) {
        if (typeof parsed[key] === "string") {
          this.values[key] = parsed[key];
        }
      }
    } catch {
      // 忽略损坏缓存，由后端快照兜底
    }
  }

  private saveLocalCache(): void {
    try {
      window.localStorage?.setItem(LOCAL_STORAGE_KEY, JSON.stringify(this.values));
    } catch {
      // 忽略无存储环境
    }
  }

  public subscribe(listener: () => void): () => void {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  }

  private emit(): void {
    for (const listener of this.listeners) {
      listener();
    }
  }

  public get(key: OperationTraceKey): string {
    return this.values[key] ?? DefaultOperationTraceValues[key];
  }

  public set(key: OperationTraceKey, value: string): void {
    if (this.values[key] === value) return;
    this.values[key] = value;
    this.pending[key] = value;
    this.saveLocalCache();
    this.emit();
    this.scheduleFlush();
  }

  public async hydrateFromBackend(): Promise<void> {
    try {
      const remote = await this.backend.call<Record<string, string>>("trace.snapshot", {});
      if (!remote || typeof remote !== "object") return;
      let changed = false;
      for (const key of Object.keys(DefaultOperationTraceValues)) {
        if (typeof remote[key] === "string" && !(key in this.pending) && this.values[key] !== remote[key]) {
          this.values[key] = remote[key];
          changed = true;
        }
      }
      if (changed) {
        this.saveLocalCache();
        this.emit();
      }
    } catch {
      // 静默降级使用本地缓存
    }
  }

  private scheduleFlush(): void {
    if (this.flushTimer !== null) {
      clearTimeout(this.flushTimer);
    }
    this.flushTimer = setTimeout(() => {
      this.flushTimer = null;
      const batch = { ...this.pending };
      this.pending = {};
      if (Object.keys(batch).length === 0) return;
      void this.backend.call("trace.writeBatch", { updates: batch }).catch(() => {
        // 下次变更重新聚合写入
      });
    }, 100);
  }
}
