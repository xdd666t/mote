import { useEffect, useRef, useSyncExternalStore } from "react";

export type StateListener = () => void;

/**
 * 极简响应式状态基类：配合 useObserveState / useObserveSelector 实现零冗余重渲染。
 */
export class ObservableStateBase {
  private readonly listeners = new Set<StateListener>();
  private version = 0;

  public subscribe = (listener: StateListener): (() => void) => {
    this.listeners.add(listener);
    return () => {
      this.listeners.delete(listener);
    };
  };

  public getVersion = (): number => this.version;

  protected notify(): void {
    this.version += 1;
    for (const listener of this.listeners) {
      listener();
    }
  }
}

export function useObserveState<T extends ObservableStateBase>(state: T): T {
  useSyncExternalStore(state.subscribe, state.getVersion, state.getVersion);
  return state;
}

export function useScopedViewModel<T extends { dispose?: () => void }>(
  factory: () => T,
): T {
  const ref = useRef<T | null>(null);
  if (ref.current === null) {
    ref.current = factory();
  }
  useEffect(() => {
    const instance = ref.current;
    return () => {
      instance?.dispose?.();
    };
  }, []);
  return ref.current;
}

export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return "0 B";
  const units = ["B", "KB", "MB", "GB"];
  let val = bytes;
  let idx = 0;
  while (val >= 1024 && idx < units.length - 1) {
    val /= 1024;
    idx += 1;
  }
  return `${val >= 100 || idx === 0 ? val.toFixed(0) : val.toFixed(1)} ${units[idx]}`;
}

export function formatCountdown(targetUnixMs: number, nowMs = Date.now()): string {
  if (!targetUnixMs || targetUnixMs <= nowMs) return "已就绪";
  const diffSec = Math.max(0, Math.floor((targetUnixMs - nowMs) / 1000));
  const days = Math.floor(diffSec / 86400);
  const hours = Math.floor((diffSec % 86400) / 3600);
  const mins = Math.floor((diffSec % 3600) / 60);
  const secs = diffSec % 60;
  if (days > 0) return `${days}天 ${hours}时`;
  if (hours > 0) return `${hours}时 ${mins}分`;
  if (mins > 0) return `${mins}分 ${secs}秒`;
  return `${secs}秒`;
}

export function formatTimeShort(unixMs: number): string {
  if (!unixMs) return "--:--:--";
  const d = new Date(unixMs);
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
}
