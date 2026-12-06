import { useCallback, useEffect, useRef, useState } from "react";
import type { AppEnvironment } from "@mote/app-desktop-ipc";
import type { AIPlatformId } from "../types";
import type {
  AGSmartRefreshRuntimeStatus,
  AGUsageModalTab,
  PlatformAccountUsageSummary,
  PlatformUsageCapabilities,
  PlatformUsageSummariesResponse,
} from "./types";

export interface PlatformUsageModalState {
  readonly open: boolean;
  readonly platform: AIPlatformId;
  readonly accountKey: string;
  readonly initialTab: AGUsageModalTab;
}

export interface PlatformUsageController {
  readonly summariesByPlatform: Readonly<
    Partial<Record<AIPlatformId, Readonly<Record<string, PlatformAccountUsageSummary>>>>
  >;
  readonly capabilitiesByPlatform: Readonly<Partial<Record<AIPlatformId, PlatformUsageCapabilities>>>;
  readonly currency: string;
  readonly fxRate: number;
  readonly pricingMode: string;
  readonly smartRefresh: AGSmartRefreshRuntimeStatus | null;
  readonly modal: PlatformUsageModalState;
  readonly refreshPlatform: (platform: AIPlatformId, forceScan?: boolean) => Promise<void>;
  readonly refreshPlatforms: (platforms?: readonly AIPlatformId[], forceScan?: boolean) => Promise<void>;
  readonly openModal: (
    platform: AIPlatformId,
    accountKey?: string,
    initialTab?: AGUsageModalTab,
  ) => void;
  readonly closeModal: () => void;
}

const ALL_USAGE_PLATFORMS: readonly AIPlatformId[] = [
  "antigravity",
  "codex",
  "trae",
  "qoder",
  "cursor",
  "workbuddy",
  "kiro",
];

function isPlatformId(val: unknown): val is AIPlatformId {
  return typeof val === "string" && (ALL_USAGE_PLATFORMS as readonly string[]).includes(val);
}

export function usePlatformUsage(
  env: AppEnvironment,
  enabledPlatforms: readonly AIPlatformId[],
): PlatformUsageController {
  const [summariesByPlatform, setSummariesByPlatform] = useState<
    Partial<Record<AIPlatformId, Readonly<Record<string, PlatformAccountUsageSummary>>>>
  >({});
  const [capabilitiesByPlatform, setCapabilitiesByPlatform] = useState<
    Partial<Record<AIPlatformId, PlatformUsageCapabilities>>
  >({});
  const [meta, setMeta] = useState<{
    currency: string;
    fxRate: number;
    pricingMode: string;
    smartRefresh: AGSmartRefreshRuntimeStatus | null;
  }>({
    currency: "USD",
    fxRate: 1,
    pricingMode: "standard",
    smartRefresh: null,
  });
  const [modal, setModal] = useState<PlatformUsageModalState>({
    open: false,
    platform: "antigravity",
    accountKey: "",
    initialTab: "overview",
  });

  const seqByPlatformRef = useRef<Partial<Record<AIPlatformId, number>>>({});
  const enabledKey = enabledPlatforms.join(",");
  const enabledRef = useRef<readonly AIPlatformId[]>(enabledPlatforms);
  enabledRef.current = enabledPlatforms;

  const refreshPlatform = useCallback(
    async (platform: AIPlatformId, forceScan = false) => {
      const nextSeq = (seqByPlatformRef.current[platform] ?? 0) + 1;
      seqByPlatformRef.current[platform] = nextSeq;
      try {
        const res = (await env.backend.call("aihub.platformUsageSummaries", {
          platform,
          forceScan,
        })) as unknown as PlatformUsageSummariesResponse;
        if (seqByPlatformRef.current[platform] !== nextSeq || !res || typeof res !== "object") {
          return;
        }
        setSummariesByPlatform((prev) => ({
          ...prev,
          [platform]: res.summaries ?? {},
        }));
        if (res.capabilities) {
          setCapabilitiesByPlatform((prev) => ({
            ...prev,
            [platform]: res.capabilities,
          }));
        }
        setMeta((prev) => ({
          currency: res.currency || prev.currency,
          fxRate: res.fxRate || prev.fxRate,
          pricingMode: res.pricingMode || prev.pricingMode,
          smartRefresh:
            platform === "antigravity"
              ? (res.smartRefresh ?? prev.smartRefresh)
              : prev.smartRefresh,
        }));
      } catch {
        // 本地尚未初始化或后端未就绪时静默保持上一快照
      }
    },
    [env],
  );

  const refreshPlatforms = useCallback(
    async (platforms?: readonly AIPlatformId[], forceScan = false) => {
      const targets = platforms ?? enabledRef.current;
      await Promise.all(targets.map((p) => refreshPlatform(p, forceScan)));
    },
    [refreshPlatform],
  );

  useEffect(() => {
    if (!enabledKey) return;
    const targets = enabledKey.split(",").filter(isPlatformId);
    if (targets.length === 0) return;
    void Promise.all(targets.map((p) => refreshPlatform(p, false)));

    const offUsage = env.backend.subscribe("aihub.usageUpdated", (payload) => {
      const evtPlatform =
        payload && typeof payload === "object" && "platform" in payload
          ? (payload as { platform?: unknown }).platform
          : undefined;
      if (isPlatformId(evtPlatform)) {
        if (enabledRef.current.includes(evtPlatform)) {
          void refreshPlatform(evtPlatform, false);
        }
        return;
      }
      void Promise.all(enabledRef.current.map((p) => refreshPlatform(p, false)));
    });
    const offHub = env.backend.subscribe("aihub.updated", () => {
      void Promise.all(enabledRef.current.map((p) => refreshPlatform(p, false)));
    });
    return () => {
      offUsage();
      offHub();
    };
  }, [env, enabledKey, refreshPlatform]);

  const openModal = useCallback(
    (platform: AIPlatformId, accountKey?: string, initialTab: AGUsageModalTab = "overview") => {
      setModal({
        open: true,
        platform,
        accountKey: (accountKey ?? "").trim(),
        initialTab,
      });
    },
    [],
  );

  const closeModal = useCallback(() => {
    setModal((prev) => ({ ...prev, open: false }));
  }, []);

  return {
    summariesByPlatform,
    capabilitiesByPlatform,
    currency: meta.currency,
    fxRate: meta.fxRate,
    pricingMode: meta.pricingMode,
    smartRefresh: meta.smartRefresh,
    modal,
    refreshPlatform,
    refreshPlatforms,
    openModal,
    closeModal,
  };
}
