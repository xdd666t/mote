export interface GeminiDesktopPayload {
  readonly email?: string;
  readonly gaiaId?: string;
  readonly profileName?: string;
  readonly profilePhotoUrl?: string;
  readonly hostedDomain?: string;
  readonly alias?: string;
  readonly scopes?: readonly string[];
  readonly planType?: string;
  readonly isWorkspace?: boolean;
  readonly expiresAt?: number;
}

export interface GeminiUsageWindow {
  readonly poolType: number;
  readonly title?: string;
  readonly tooltip?: string;
  readonly pctUsed: number;
  readonly remainingPct: number;
  readonly remaining?: number;
  readonly cap?: number;
  readonly refreshesAtMs?: number;
}

export interface GeminiOverageCredits {
  readonly creditsRemaining: number;
  readonly useOverage?: boolean;
  readonly title?: string;
  readonly description?: string;
  readonly expiresAtMs?: number;
}

export interface GeminiDesktopQuota {
  readonly userTier?: string;
  readonly userTierCode?: number;
  readonly hasUsage?: boolean;
  readonly fiveHour?: GeminiUsageWindow;
  readonly weekly?: GeminiUsageWindow;
  readonly overageCredits?: GeminiOverageCredits;
  readonly isWorkspace?: boolean;
  readonly smartModelSelection?: boolean;
  readonly remainingPercent?: number;
  readonly updatedAt?: number;
}

export interface GeminiDesktopSettings {
  readonly autoSwitch?: {
    readonly enabled: boolean;
    readonly threshold: number;
    readonly scopeMode?: string;
  };
}

export function formatGeminiPlanBadge(
  planLabel?: string,
  userTier?: string,
  planType?: string,
): string {
  const raw = (planLabel || userTier || planType || "").trim();
  const low = raw.toLowerCase();
  if (!low || low === "unknown" || low === "未知") return "未知";
  if (low.includes("ultra") || low === "tier2") return "ULTRA";
  if (low.includes("neon")) return "NEON";
  if (low.includes("pro") || low === "tier1") return "PRO";
  if (low.includes("plus") || low.includes("lite_user")) return "PLUS";
  if (low.includes("free") || low.includes("basic_user")) return "FREE";
  return raw.toUpperCase();
}
