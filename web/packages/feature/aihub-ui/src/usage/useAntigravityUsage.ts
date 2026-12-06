import { useCallback, useEffect, useRef, useState } from "react";
import type { AppEnvironment } from "@mote/app-desktop-ipc";
import type {
  AGAccountUsageSummary,
  AGSmartRefreshRuntimeStatus,
  AGUsageModalTab,
  AGUsageSummariesResponse,
} from "./types";

export interface UsageModalLaunchState {
  readonly open: boolean;
  readonly accountEmail: string;
  readonly initialTab: AGUsageModalTab;
}

export interface AntigravityUsageController {
  readonly summariesByAccountId: Readonly<Record<string, AGAccountUsageSummary>>;
  readonly currency: string;
  readonly fxRate: number;
  readonly pricingMode: string;
  readonly smartRefresh: AGSmartRefreshRuntimeStatus | null;
  readonly modal: UsageModalLaunchState;
  readonly refreshSummaries: (forceScan?: boolean) => Promise<void>;
  readonly openModal: (accountEmail?: string, initialTab?: AGUsageModalTab) => void;
  readonly closeModal: () => void;
}

export function useAntigravityUsage(
  env: AppEnvironment,
  enabled: boolean,
  activeAccountEmail?: string,
): AntigravityUsageController {
  const [data, setData] = useState<AGUsageSummariesResponse | null>(null);
  const [modal, setModal] = useState<UsageModalLaunchState>({
    open: false,
    accountEmail: "",
    initialTab: "overview",
  });
  const seqRef = useRef(0);

  const refreshSummaries = useCallback(
    async (forceScan = false) => {
      const seq = ++seqRef.current;
      try {
        const res = (await env.backend.call("aihub.antigravityUsageSummaries", {
          forceScan,
        })) as unknown as AGUsageSummariesResponse;
        if (seq === seqRef.current && res && typeof res === "object") {
          setData(res);
        }
      } catch {
        // 本地尚未初始化或后端未就绪时静默保持上一快照
      }
    },
    [env],
  );

  useEffect(() => {
    if (!enabled) return;
    void refreshSummaries(false);
    const offUsage = env.backend.subscribe("aihub.usageUpdated", () => {
      void refreshSummaries(false);
    });
    const offHub = env.backend.subscribe("aihub.updated", () => {
      void refreshSummaries(false);
    });
    return () => {
      offUsage();
      offHub();
    };
  }, [env, enabled, refreshSummaries]);

  const openModal = useCallback(
    (accountEmail?: string, initialTab: AGUsageModalTab = "overview") => {
      setModal({
        open: true,
        accountEmail: (accountEmail ?? activeAccountEmail ?? "").trim().toLowerCase(),
        initialTab,
      });
    },
    [activeAccountEmail],
  );

  const closeModal = useCallback(() => {
    setModal((prev) => ({ ...prev, open: false }));
  }, []);

  return {
    summariesByAccountId: data?.summaries ?? {},
    currency: data?.currency ?? "USD",
    fxRate: data?.fxRate ?? 1,
    pricingMode: data?.pricingMode ?? "standard",
    smartRefresh: data?.smartRefresh ?? null,
    modal,
    refreshSummaries,
    openModal,
    closeModal,
  };
}
