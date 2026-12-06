import type { PercentAutoSwitchConfig } from "@mote/ai-sdk";

export type QoderChannel = "qoder_cn" | "qoder";

export interface QoderQuotaBucket {
  readonly used: number;
  readonly total: number;
  readonly remaining: number;
  readonly percentage: number;
  readonly present: boolean;
}

export interface QoderPayload {
  readonly userId?: string;
  readonly displayName?: string;
  readonly channel: QoderChannel;
  readonly planType?: string;
  readonly verifiedOpenApiHost?: string;
  readonly checkin?: {
    readonly checkedInToday: boolean;
    readonly active: boolean;
    readonly amount?: number;
    readonly lastMessage?: string;
  };
}

export interface QoderQuota {
  readonly planTag: string;
  readonly userQuota: QoderQuotaBucket;
  readonly addOnQuota: QoderQuotaBucket;
  readonly totalUsagePercent: number;
  readonly remainingPercent: number;
  readonly hasUsage: boolean;
  readonly updatedAt: number;
}

export interface QoderSettings {
  readonly autoSwitch?: PercentAutoSwitchConfig;
  readonly autoCheckin?: {
    readonly enabled: boolean;
    readonly startTime: string;
    readonly endTime: string;
  };
}
