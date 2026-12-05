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
  private detachLifecycle: (() => void) | null = null;

  public constructor(opts: { backend: TraceBackendTransport }) {
    this.backend = opts.backend;
    this.hydrateFromLocalCache();
    this.attachLifecycleFlush();
  }

  private attachLifecycleFlush(): void {
    if (typeof window === "undefined") return;
    const onHide = () => {
      this.flush();
    };
    const onVisChange = () => {
      if (typeof document !== "undefined" && document.visibilityState === "hidden") {
        this.flush();
      }
    };
    window.addEventListener("pagehide", onHide);
    window.addEventListener("beforeunload", onHide);
    if (typeof document !== "undefined") {
      document.addEventListener("visibilitychange", onVisChange);
    }
    this.detachLifecycle = () => {
      window.removeEventListener("pagehide", onHide);
      window.removeEventListener("beforeunload", onHide);
      if (typeof document !== "undefined") {
        document.removeEventListener("visibilitychange", onVisChange);
      }
    };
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
      this.migrateLegacyAIHubFilters(parsed);
      this.migrateLegacySidebarTrace(parsed);
    } catch {
      // 忽略损坏缓存，由后端快照兜底
    }
  }

  private migrateLegacySidebarTrace(parsed: Record<string, unknown>): void {
    // 一次性从旧版 60px 纯图标侧栏迁移：若旧缓存存在 shell.sidebar_collapsed 且未记录新键 shell.sidebar_hidden，
    // 清除历史未启用的 196px 默认宽度，让用户首开直接享受全新 208px/178px 响应式展开侧栏。
    if (
      typeof parsed["shell.sidebar_collapsed"] === "string" &&
      typeof parsed["shell.sidebar_hidden"] !== "string"
    ) {
      if (this.values[OperationTraceKeys.shellSidebarWidth] === "196") {
        this.values[OperationTraceKeys.shellSidebarWidth] = "";
      }
    }
  }

  private migrateLegacyAIHubFilters(parsed: Record<string, unknown>): void {
    const scopeRaw = this.values[OperationTraceKeys.aihubActivePlatform];
    const scope =
      scopeRaw === "all" || scopeRaw === "codex" || scopeRaw === "antigravity" || scopeRaw === "workbuddy"
        ? scopeRaw
        : "all";
    const targetKey = `aihub.tab_filter_${scope}`;
    if (this.values[targetKey]) return;
    const sortBy = typeof parsed["aihub.sort_by"] === "string" && parsed["aihub.sort_by"] ? parsed["aihub.sort_by"] : "manual";
    const searchQuery = typeof parsed["aihub.search_query"] === "string" ? parsed["aihub.search_query"] : "";
    const groupFilter = typeof parsed["aihub.group_filter"] === "string" ? parsed["aihub.group_filter"] : "";
    const tierFilter = typeof parsed["aihub.tier_filter"] === "string" ? parsed["aihub.tier_filter"] : "";
    const rawHealth = typeof parsed["aihub.health_filter"] === "string" && parsed["aihub.health_filter"] ? parsed["aihub.health_filter"] : "all";
    const healthFilter = rawHealth === "expiring" && scope !== "all" && scope !== "workbuddy" ? "all" : rawHealth;
    const tagFilter = typeof parsed["aihub.tag_filter"] === "string" ? parsed["aihub.tag_filter"] : "";
    if (
      sortBy === "manual" &&
      searchQuery === "" &&
      groupFilter === "" &&
      tierFilter === "" &&
      healthFilter === "all" &&
      tagFilter === ""
    ) {
      return;
    }
    this.values[targetKey] = JSON.stringify({
      sortBy,
      searchQuery,
      groupFilter,
      tierFilter,
      healthFilter,
      tagFilter,
    });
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

  public setBatch(updates: Partial<Record<OperationTraceKey, string>>): void {
    let changed = false;
    for (const [k, v] of Object.entries(updates)) {
      if (typeof v !== "string") continue;
      if (this.values[k] === v) continue;
      this.values[k] = v;
      this.pending[k] = v;
      changed = true;
    }
    if (!changed) return;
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

  public flush(): void {
    if (this.flushTimer !== null) {
      clearTimeout(this.flushTimer);
      this.flushTimer = null;
    }
    const batch = { ...this.pending };
    this.pending = {};
    if (Object.keys(batch).length === 0) return;
    void this.backend.call("trace.writeBatch", { updates: batch }).catch(() => {
      // 若窗口销毁或离线导致失败，合并回 pending 并在本地缓存中保留最新值
      this.pending = { ...batch, ...this.pending };
    });
  }

  public dispose(): void {
    this.flush();
    this.detachLifecycle?.();
    this.detachLifecycle = null;
  }

  private scheduleFlush(): void {
    if (this.flushTimer !== null) {
      clearTimeout(this.flushTimer);
    }
    this.flushTimer = setTimeout(() => {
      this.flushTimer = null;
      this.flush();
    }, 80);
  }
}
