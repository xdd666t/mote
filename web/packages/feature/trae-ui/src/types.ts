import type { PercentAutoSwitchConfig } from "@mote/ai-sdk";

export type TraeVariant = "trae_cn" | "trae" | "trae_solo_cn" | "trae_solo";

export interface TraePayload {
  readonly userId?: string;
  readonly nickname?: string;
  readonly variant: TraeVariant;
  readonly region?: string;
  readonly planType?: string;
  readonly checkin?: {
    readonly checkedInToday: boolean;
    readonly active: boolean;
    readonly totalCredits?: number;
    readonly lastMessage?: string;
  };
}

export interface TraeQuota {
  readonly planLabel: string;
  readonly usageModel: "credits" | "fast_request" | "usd" | "unknown";
  readonly usedPercent: number;
  readonly remainingPercent: number;
  readonly hasUsage: boolean;
  readonly spentUsd?: number;
  readonly totalUsd?: number;
  readonly fastRequestUsed?: number;
  readonly fastRequestLimit?: number;
  readonly creditsUsed?: number;
  readonly creditsLimit?: number;
  readonly creditsRemaining?: number;
  readonly creditsUnlimited?: boolean;
  readonly resetAt?: number;
  readonly updatedAt: number;
}

export interface TraeSettings {
  readonly autoSwitch?: PercentAutoSwitchConfig;
  readonly autoCheckin?: {
    readonly enabled: boolean;
    readonly startTime: string;
    readonly endTime: string;
  };
}
