import { useCallback, useEffect, useMemo, useRef } from "react";
import {
  useQueries,
  useQueryClient,
  type AppEnvironment,
} from "@mote/app-desktop-ipc";
import type { AIPlatformId } from "@mote/aihub-core";
import type {
  AGSmartRefreshRuntimeStatus,
  PlatformAccountUsageSummary,
  PlatformUsageCapabilities,
  PlatformUsageSummariesResponse,
} from "@mote/aihub-core";

export interface PlatformUsageController {
  readonly summariesByPlatform: Readonly<
    Partial<Record<AIPlatformId, Readonly<Record<string, PlatformAccountUsageSummary>>>>
  >;
  readonly capabilitiesByPlatform: Readonly<Partial<Record<AIPlatformId, PlatformUsageCapabilities>>>;
  readonly currency: string;
  readonly fxRate: number;
  readonly pricingMode: string;
  readonly smartRefresh: AGSmartRefreshRuntimeStatus | null;
  readonly refreshPlatform: (platform: AIPlatformId, forceScan?: boolean) => Promise<void>;
  readonly refreshPlatforms: (platforms?: readonly AIPlatformId[], forceScan?: boolean) => Promise<void>;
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

export function platformUsageSummaryQueryKey(platform: AIPlatformId) {
  return ["mote", "aihub", "platformUsageSummaries", platform] as const;
}

export function usePlatformUsage(
  env: AppEnvironment,
  enabledPlatforms: readonly AIPlatformId[],
): PlatformUsageController {
  const queryClient = useQueryClient();
  const enabledKey = enabledPlatforms.join(",");
  const targets = useMemo(
    () => (enabledKey ? enabledKey.split(",").filter(isPlatformId) : []),
    [enabledKey],
  );
  const targetsRef = useRef<readonly AIPlatformId[]>(targets);
  targetsRef.current = targets;

  const results = useQueries({
    queries: targets.map((platform) => ({
      queryKey: platformUsageSummaryQueryKey(platform),
      queryFn: async () =>
        (await env.backend.call("aihub.platformUsageSummaries", {
          platform,
          forceScan: false,
        })) as unknown as PlatformUsageSummariesResponse,
      staleTime: 15_000,
    })),
  });

  const refreshPlatform = useCallback(
    async (platform: AIPlatformId, forceScan = false) => {
      try {
        if (forceScan) {
          const res = (await env.backend.call("aihub.platformUsageSummaries", {
            platform,
            forceScan: true,
          })) as unknown as PlatformUsageSummariesResponse;
          if (res && typeof res === "object") {
            queryClient.setQueryData(platformUsageSummaryQueryKey(platform), res);
          }
          return;
        }
        await queryClient.invalidateQueries({
          queryKey: platformUsageSummaryQueryKey(platform),
        });
      } catch {
        // 本地尚未初始化或后端未就绪时静默保持上一快照
      }
    },
    [env, queryClient],
  );

  const refreshPlatforms = useCallback(
    async (platforms?: readonly AIPlatformId[], forceScan = false) => {
      const list = platforms ?? targetsRef.current;
      await Promise.all(list.map((p) => refreshPlatform(p, forceScan)));
    },
    [refreshPlatform],
  );

  useEffect(() => {
    if (!enabledKey) return;
    if (typeof env.backend?.subscribe !== "function") return;
    const offUsage = env.backend.subscribe("aihub.usageUpdated", (payload) => {
      const evtPlatform =
        payload && typeof payload === "object" && "platform" in payload
          ? (payload as { platform?: unknown }).platform
          : undefined;
      if (isPlatformId(evtPlatform)) {
        if (targetsRef.current.includes(evtPlatform)) {
          void queryClient.invalidateQueries({
            queryKey: platformUsageSummaryQueryKey(evtPlatform),
          });
        }
        return;
      }
      for (const p of targetsRef.current) {
        void queryClient.invalidateQueries({ queryKey: platformUsageSummaryQueryKey(p) });
      }
    });
    const offHub = env.backend.subscribe("aihub.updated", () => {
      for (const p of targetsRef.current) {
        void queryClient.invalidateQueries({ queryKey: platformUsageSummaryQueryKey(p) });
      }
    });
    return () => {
      offUsage();
      offHub();
    };
  }, [env, enabledKey, queryClient]);

  const derived = useMemo(() => {
    const summariesByPlatform: Partial<
      Record<AIPlatformId, Readonly<Record<string, PlatformAccountUsageSummary>>>
    > = {};
    const capabilitiesByPlatform: Partial<Record<AIPlatformId, PlatformUsageCapabilities>> = {};
    let currency = "USD";
    let fxRate = 1;
    let pricingMode = "standard";
    let smartRefresh: AGSmartRefreshRuntimeStatus | null = null;

    for (let i = 0; i < targets.length; i++) {
      const platform = targets[i]!;
      const res = results[i]?.data;
      if (!res || typeof res !== "object") continue;
      summariesByPlatform[platform] = res.summaries ?? {};
      if (res.capabilities) {
        capabilitiesByPlatform[platform] = res.capabilities;
      }
      if (res.currency) currency = res.currency;
      if (res.fxRate) fxRate = res.fxRate;
      if (res.pricingMode) pricingMode = res.pricingMode;
      if (platform === "antigravity" && res.smartRefresh) {
        smartRefresh = res.smartRefresh;
      }
    }

    return {
      summariesByPlatform,
      capabilitiesByPlatform,
      currency,
      fxRate,
      pricingMode,
      smartRefresh,
    };
  }, [targets, results]);

  return {
    ...derived,
    refreshPlatform,
    refreshPlatforms,
  };
}
