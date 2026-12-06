export type SmartRefreshProfile = "balanced" | "sensitive" | "conservative" | "custom";

export interface AntigravitySmartRefreshSettings {
  readonly enabled: boolean;
  readonly profile: SmartRefreshProfile;
  readonly minCooldownSeconds: number;
  readonly maxHourlyRefreshes: number;
  readonly ultraLite5hDropPct: number;
  readonly ultraLiteWeeklyDropPct: number;
  readonly ultra5hDropPct: number;
  readonly ultraWeeklyDropPct: number;
  readonly pro5hDropPct: number;
  readonly proWeeklyDropPct: number;
  readonly free5hDropPct: number;
  readonly freeWeeklyDropPct: number;
  readonly lowQuotaAccelerate: boolean;
  readonly displayCurrency: string;
  readonly pricingMode: "standard" | "promo";
}

export const DefaultAntigravitySmartRefreshSettings: AntigravitySmartRefreshSettings = {
  enabled: true,
  profile: "balanced",
  minCooldownSeconds: 90,
  maxHourlyRefreshes: 20,
  ultraLite5hDropPct: 5,
  ultraLiteWeeklyDropPct: 1,
  ultra5hDropPct: 3,
  ultraWeeklyDropPct: 1,
  pro5hDropPct: 10,
  proWeeklyDropPct: 3,
  free5hDropPct: 15,
  freeWeeklyDropPct: 5,
  lowQuotaAccelerate: true,
  displayCurrency: "USD",
  pricingMode: "standard",
};

export interface AGCacheAnomaly {
  readonly kind: "cleared" | "dropped" | "missed";
  readonly gapMs: number;
  readonly prevHit: number;
  readonly curHit: number;
  readonly prevCache: number;
  readonly curCache: number;
  readonly prevTotalIn: number;
}

export interface AGUsageEvent {
  readonly id: string;
  readonly conversationId: string;
  readonly stepIndex: number;
  readonly projectName?: string;
  readonly projectPath?: string;
  readonly timestampMs: number;
  readonly model: string;
  readonly role?: string;
  readonly kind?: string;
  readonly accountEmail?: string;
  readonly inputTokens: number;
  readonly cacheReadTokens: number;
  readonly outputTokens: number;
  readonly thinkingTokens?: number;
  readonly responseTokens?: number;
  readonly cacheHitPercent?: number | null;
  readonly ttftMs?: number | null;
  readonly streamingMs?: number | null;
  readonly durationMs?: number | null;
  readonly tps?: number | null;
  readonly wholeTps?: number | null;
  readonly tpsMode?: string;
  readonly costUsd?: number | null;
  readonly status: "success" | "error" | "recorded" | string;
  readonly error?: string;
  readonly retries?: number;
  readonly retryErrors?: readonly string[];
  readonly cacheAnomaly?: AGCacheAnomaly | null;
}

export interface LiveQuotaWindowMeta {
  readonly projected: boolean;
  readonly anchorPercentage: number;
  readonly anchorFraction: number;
  readonly anchorAtMs: number;
  readonly anchorFromReset?: boolean;
  readonly estimatedDropPct: number;
  readonly deltaCostUsd: number;
  readonly deltaRequests: number;
  readonly budgetUsd: number;
  readonly budgetSource: "calibrated" | "ewma" | "prior" | string;
  readonly budgetConfidence: "high" | "medium" | "low" | "prior" | string;
  readonly floorClamped?: boolean;
  readonly unpricedRequests?: number;
  readonly lastReconciledAtMs?: number;
  readonly lastCorrectionDeltaPct?: number;
  readonly lastReconcileKind?: "aligned" | "remote_gap" | "suspected_remote_gap" | "reset_aligned" | string;
}

export interface AGBucketEstimate {
  readonly bucketKey: string;
  readonly poolKey: string;
  readonly period: "5h" | "weekly" | string;
  readonly label: string;
  readonly remainingFraction: number;
  readonly cycleStartMs: number;
  readonly resetTimeMs?: number;
  readonly predictedTotalUsd: number;
  readonly remainingUsd: number;
  readonly observedCostUsd: number;
  readonly observedTokens: number;
  readonly observedRequests: number;
  readonly confidence: "high" | "medium" | "low" | "prior" | string;
  readonly source: "calibrated" | "ewma" | "prior" | string;
  readonly hasRemoteGap?: boolean;
  readonly expectedPacePct?: number | null;
  readonly live?: LiveQuotaWindowMeta;
}

export interface AGSmartRefreshRuntimeStatus {
  readonly enabled: boolean;
  readonly profile: string;
  readonly activeAccountId?: string;
  readonly activeEmail?: string;
  readonly tier?: string;
  readonly activePool?: string;
  readonly deltaCostUsd: number;
  readonly deltaRequests: number;
  readonly estDrop5hPct: number;
  readonly threshold5hPct: number;
  readonly estDropWeeklyPct: number;
  readonly thresholdWeeklyPct: number;
  readonly budget5hUsd: number;
  readonly budgetWeeklyUsd: number;
  readonly driftMultiplier: number;
  readonly cooldownRemainingSec: number;
  readonly hourlyRefreshesUsed: number;
  readonly hourlyRefreshesMax: number;
  readonly lastCheckAtMs?: number;
  readonly lastTriggeredAtMs?: number;
  readonly lastTriggerReason?: string;
  readonly lastSkipReason?: string;
}

export interface AGAccountUsageSummary {
  readonly accountId: string;
  readonly email: string;
  readonly tier: string;
  readonly windowStatus: "active" | "unstarted" | "expired" | "fallback" | string;
  readonly windowStartMs: number;
  readonly windowResetMs?: number;
  readonly requestCount: number;
  readonly successCount: number;
  readonly errorCount: number;
  readonly totalTokens: number;
  readonly inputTokens: number;
  readonly cacheReadTokens: number;
  readonly outputTokens: number;
  readonly cacheHitPercent?: number | null;
  readonly costUsd: number;
  readonly cacheSavingsUsd: number;
  readonly predictedWeeklyUsd: number;
  readonly remainingWeeklyUsd: number;
  readonly predicted5hUsd: number;
  readonly predictionSource: "calibrated" | "ewma" | "prior" | string;
  readonly predictionConfidence: "high" | "medium" | "low" | "prior" | string;
  readonly buckets?: readonly AGBucketEstimate[];
}

export interface AGUsageSummariesResponse {
  readonly updatedAtMs: number;
  readonly currency: string;
  readonly fxRate: number;
  readonly pricingMode: "standard" | "promo" | string;
  readonly summaries: Readonly<Record<string, AGAccountUsageSummary>>;
  readonly smartRefresh: AGSmartRefreshRuntimeStatus;
}

export interface AGHealthBucket {
  readonly good: number;
  readonly errors: number;
  readonly recorded: number;
  readonly retryErrorCount: number;
}

export interface AGSeriesPoint {
  readonly requests: number;
  readonly tokens: number;
  readonly costUsd: number;
}

export interface AGHeatmapCell {
  readonly startMs: number;
  readonly endMs: number;
  readonly requests: number;
  readonly tokens: number;
  readonly costUsd: number;
}

export interface AGModelStat {
  readonly id: string;
  readonly requests: number;
  readonly success: number;
  readonly errors: number;
  readonly recorded: number;
  readonly retryErrorCount: number;
  readonly tokens: number;
  readonly inputTokens: number;
  readonly cacheReadTokens: number;
  readonly outputTokens: number;
  readonly thinkingTokens: number;
  readonly cacheHitPercent?: number | null;
  readonly costUsd?: number | null;
  readonly priced: number;
  readonly avgTtftMs?: number | null;
  readonly p50TtftMs?: number | null;
  readonly p90TtftMs?: number | null;
  readonly avgTps?: number | null;
  readonly peakTps?: number | null;
  readonly healthBuckets: readonly AGHealthBucket[];
}

export type AGUsageDatePreset = "weeklyQuota" | "today" | "24h" | "yesterday" | "week" | "30d" | "all";
export type AGUsageModalTab = "overview" | "requests" | "errors" | "quota";

export interface AGUsageDashboardResult {
  readonly updatedAtMs: number;
  readonly preset: AGUsageDatePreset | string;
  readonly rangeStartMs: number;
  readonly rangeEndMs: number;
  readonly rangeResetMs?: number;
  readonly rangeStatus: string;
  readonly activeAccountEmail?: string;
  readonly selectedAccount: string;
  readonly availableAccounts: readonly string[];
  readonly hasUnattributed: boolean;
  readonly totalRequests: number;
  readonly successCount: number;
  readonly errorCount: number;
  readonly recordedCount: number;
  readonly retryErrorCount: number;
  readonly totalTokens: number;
  readonly inputTokens: number;
  readonly cacheReadTokens: number;
  readonly outputTokens: number;
  readonly thinkingTokens: number;
  readonly cacheHitPercent?: number | null;
  readonly costUsd?: number | null;
  readonly pricedCount: number;
  readonly avgCostUsd?: number | null;
  readonly cacheSavingsUsd: number;
  readonly currency: string;
  readonly fxRate: number;
  readonly pricingMode: string;
  readonly series: readonly AGSeriesPoint[];
  readonly heatmap: readonly AGHeatmapCell[];
  readonly models: readonly AGModelStat[];
  readonly bucketEstimates?: readonly AGBucketEstimate[];
  readonly smartRefresh: AGSmartRefreshRuntimeStatus;
}

export interface AGUsageEventsPage {
  readonly updatedAtMs: number;
  readonly total: number;
  readonly offset: number;
  readonly limit: number;
  readonly hasMore: boolean;
  readonly currency: string;
  readonly fxRate: number;
  readonly pricingMode: string;
  readonly availableAccounts: readonly string[];
  readonly availableModels: readonly string[];
  readonly hasUnattributed: boolean;
  readonly anomalyCount: number;
  readonly items: readonly AGUsageEvent[];
}

export interface AGPricingRate {
  readonly model: string;
  readonly input: number;
  readonly cache: number;
  readonly output: number;
  readonly cacheWrite?: number;
  readonly cacheWriteTtl?: string;
  readonly until?: string;
  readonly nextInput?: number;
  readonly nextCache?: number;
  readonly nextOutput?: number;
  readonly source: string;
  readonly verifiedAt: string;
}

export interface AGPricingState {
  readonly rates: readonly AGPricingRate[];
  readonly checkedAt: string;
  readonly source: string;
  readonly status: string;
  readonly currency: string;
  readonly pricingMode: string;
  readonly fxRates: Readonly<Record<string, number>>;
  readonly fxUpdatedAt?: number;
  readonly fxSource?: string;
}

export interface PlatformUsageCapabilities {
  readonly platform: string;
  readonly mode: "token_full" | "token_session" | "token_conditional" | "credits_snapshot" | string;
  readonly sourceKind: "local" | "cloud" | "hybrid" | string;
  readonly sourceLabel: string;
  readonly hasCacheMetrics: boolean;
  readonly hasLatencyMetrics: boolean;
  readonly hasErrorEvents: boolean;
  readonly hasBucketPrediction: boolean;
  readonly hasPricingTable: boolean;
  readonly hasSmartRefresh: boolean;
  readonly canManualSync: boolean;
  readonly dataSourceHint: string;
  readonly limitationNotice?: string;
}

export interface KiroCreditsDeltaEntry {
  readonly id: string;
  readonly accountId: string;
  readonly accountLabel: string;
  readonly timestampMs: number;
  readonly creditsUsed: number;
  readonly deltaCredits: number;
  readonly creditsTotal: number;
  readonly bonusUsed?: number;
  readonly remainingPercent: number;
  readonly resetAtMs?: number;
}

export interface PlatformAccountUsageSummary extends AGAccountUsageSummary {
  readonly accountKey?: string;
  readonly metricMode?: "usd_budget" | "usd_spent_only" | "credits_ledger" | string;
  readonly periodLabel?: string;
  readonly officialCostUsd?: number | null;
  readonly officialLimitUsd?: number | null;
  readonly creditsUsed?: number | null;
  readonly creditsTotal?: number | null;
  readonly dailyBurnCredits?: number | null;
  readonly estDaysLeft?: number | null;
  readonly syncStatus?: "ready" | "no_local_logs" | "cloud_unfetched" | "cloud_unavailable" | string;
  readonly syncHint?: string;
}

export interface PlatformUsageSummariesResponse {
  readonly platform: string;
  readonly updatedAtMs: number;
  readonly currency: string;
  readonly fxRate: number;
  readonly pricingMode: "standard" | "promo" | string;
  readonly capabilities: PlatformUsageCapabilities;
  readonly summaries: Readonly<Record<string, PlatformAccountUsageSummary>>;
  readonly smartRefresh?: AGSmartRefreshRuntimeStatus | null;
}

export interface PlatformUsageDashboardResult extends Omit<AGUsageDashboardResult, "smartRefresh"> {
  readonly platform: string;
  readonly capabilities: PlatformUsageCapabilities;
  readonly smartRefresh?: AGSmartRefreshRuntimeStatus | null;
  readonly syncStatus?: string;
  readonly syncHint?: string;
  readonly creditsUsed?: number | null;
  readonly creditsTotal?: number | null;
  readonly dailyBurnCredits?: number | null;
  readonly estDaysLeft?: number | null;
  readonly creditsLedger?: readonly KiroCreditsDeltaEntry[];
}

export interface PlatformUsageEventsPage extends AGUsageEventsPage {
  readonly platform: string;
  readonly capabilities: PlatformUsageCapabilities;
  readonly syncStatus?: string;
  readonly syncHint?: string;
}

export interface PlatformPricingState extends AGPricingState {
  readonly platform: string;
}
