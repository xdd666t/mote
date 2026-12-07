export interface ZedPayload {
  readonly userId?: string;
  readonly githubLogin?: string;
  readonly displayName?: string;
  readonly avatarUrl?: string;
  readonly planRaw?: string;
  readonly subscriptionStatus?: string;
  readonly hasOverdueInvoices?: boolean;
  readonly billingPortalUrl?: string;
}

export interface ZedQuota {
  readonly plan: string;
  readonly tokenSpendUsedCents?: number;
  readonly tokenSpendLimitCents?: number;
  readonly tokenSpendRemainingCents?: number;
  readonly hasTokenSpend: boolean;
  readonly tokenSpendPercent: number;
  readonly editPredictionsUsed?: number;
  readonly editPredictionsLimitRaw?: string;
  readonly editPredictionsRemainingRaw?: string;
  readonly hasEditPredictions: boolean;
  readonly editPredictionsPercent: number;
  readonly editPredictionsUnlimited?: boolean;
  readonly remainingPercent: number;
  readonly isUnlimited?: boolean;
  readonly hasUsage: boolean;
  readonly billingPeriodStartMs?: number;
  readonly billingPeriodEndMs?: number;
  readonly spendingLimitCents?: number;
  readonly updatedAt: number;
}

export interface ZedSettings {
  readonly autoSwitch: {
    readonly enabled: boolean;
    readonly threshold: number;
    readonly scopeMode?: "all" | "group" | "selected";
    readonly groupId?: string;
    readonly accountIds?: readonly string[];
  };
}
