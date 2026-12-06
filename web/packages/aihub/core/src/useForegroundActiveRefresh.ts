import { useEffect, useRef } from "react";

const FOREGROUND_CLIENT_DEBOUNCE_MS = 15_000;

/**
 * 监听桌面窗口从后台切换回前台可见（同时兼容 WebView2/桌面壳 blur->focus 与标准 Page Visibility），
 * 仅在确实经历过后台态且超过前端防抖间隔后触发一次回调，交由后端 riskGuard 做 60s 冷却与安全刷新。
 */
export function useForegroundActiveRefresh(onForegroundVisible: () => void): void {
  const callbackRef = useRef(onForegroundVisible);
  callbackRef.current = onForegroundVisible;

  const wasBackgroundRef = useRef(false);
  const lastTriggeredRef = useRef(0);

  useEffect(() => {
    if (typeof window === "undefined" || typeof document === "undefined") {
      return;
    }

    const triggerIfReady = () => {
      if (!wasBackgroundRef.current) return;
      if (document.visibilityState === "hidden") return;
      wasBackgroundRef.current = false;
      const now = Date.now();
      if (now - lastTriggeredRef.current < FOREGROUND_CLIENT_DEBOUNCE_MS) {
        return;
      }
      lastTriggeredRef.current = now;
      callbackRef.current();
    };

    const handleVisibilityChange = () => {
      if (document.visibilityState === "hidden") {
        wasBackgroundRef.current = true;
      } else if (document.visibilityState === "visible") {
        triggerIfReady();
      }
    };

    const handleBlur = () => {
      wasBackgroundRef.current = true;
    };

    const handleFocus = () => {
      triggerIfReady();
    };

    document.addEventListener("visibilitychange", handleVisibilityChange);
    window.addEventListener("blur", handleBlur);
    window.addEventListener("focus", handleFocus);
    return () => {
      document.removeEventListener("visibilitychange", handleVisibilityChange);
      window.removeEventListener("blur", handleBlur);
      window.removeEventListener("focus", handleFocus);
    };
  }, []);
}
