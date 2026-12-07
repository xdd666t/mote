import { useEffect, useRef } from "react";
import type { AppEnvironment } from "@mote/app-desktop-ipc";
import type { AIStoreApi, UsageRecoveryStatus } from "@mote/ai-sdk";

/**
 * 启动及导入账号后在后台静默探针本机历史用量记录：
 * 仅在检测到重装/首次冷启动存在可恢复本地记录且用户未忽略该指纹时，非侵入式弹出确认弹窗。
 */
export function useUsageRecoveryPrompt(
  env: AppEnvironment,
  store: AIStoreApi,
  totalAccounts: number,
): void {
  const promptedFingerprintsRef = useRef<Set<string>>(new Set());

  useEffect(() => {
    if (totalAccounts <= 0 || typeof env.backend?.call !== "function") return;
    let cancelled = false;
    const timer = setTimeout(() => {
      void env.backend
        .call("ai.getUsageRecoveryStatus", { scope: "all" })
        .then((raw) => {
          if (cancelled || !raw || typeof raw !== "object") return;
          const status = raw as unknown as UsageRecoveryStatus;
          if (!status.shouldPrompt || !status.promptFingerprint) return;
          if (promptedFingerprintsRef.current.has(status.promptFingerprint)) return;
          if (store.getState().activeDialog !== null) return;
          promptedFingerprintsRef.current.add(status.promptFingerprint);
          store.getState().openDialog({
            kind: "usage_recovery",
            scope: "all",
            autoPrompt: true,
            fingerprint: status.promptFingerprint,
          });
        })
        .catch(() => {
          // 静默忽略单测或旧版后端无此 RPC 的情况
        });
    }, 350);

    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [env, store, totalAccounts]);
}
