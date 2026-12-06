// Trae / Qoder / Kiro / Cursor 四平台前端零凭据类型契约与格式化工具。

export type TraeVariant = "trae_cn" | "trae" | "trae_solo_cn" | "trae_solo";
export type QoderChannel = "qoder_cn" | "qoder";
export type RegionFilterValue = "all" | "cn" | "global";

export interface TraeAutoCheckinSettings {
  readonly enabled: boolean;
  readonly startTime: string;
  readonly endTime: string;
}

export interface QoderAutoCheckinSettings {
  readonly enabled: boolean;
  readonly startTime: string;
  readonly endTime: string;
}

export interface PercentAutoSwitchConfig {
  readonly alertEnabled: boolean;
  readonly autoSwitchEnabled: boolean;
  readonly threshold: number;
  readonly scopeMode: "all" | "group" | "selected";
  readonly candidateGroupId?: string;
  readonly candidateAccountIds?: readonly string[];
  readonly restartOnAutoSwitch: boolean;
}

export const DefaultPercentAutoSwitchConfig: PercentAutoSwitchConfig = {
  alertEnabled: false,
  autoSwitchEnabled: false,
  threshold: 15,
  scopeMode: "all",
  restartOnAutoSwitch: true,
};

export interface StartOAuthExtraOptions {
  readonly variant?: TraeVariant | string;
  readonly channel?: QoderChannel | string;
  readonly region?: string;
  readonly startUrl?: string;
}

export interface ImportTokensExtraOptions {
  readonly variant?: TraeVariant | string;
  readonly channel?: QoderChannel | string;
}

export interface TraeCheckinState {
  readonly checkedInToday: boolean;
  readonly active: boolean;
  readonly totalCredits?: number;
  readonly lastCheckinAt?: number;
  readonly lastMessage?: string;
}

export interface TraeQuota {
  readonly planLabel: string;
  readonly identityStr?: string;
  readonly usageModel: "credits" | "fast_request" | "usd" | "unknown" | string;
  readonly usedPercent: number;
  readonly remainingPercent: number;
  readonly hasUsage: boolean;
  readonly spentUsd?: number;
  readonly totalUsd?: number;
  readonly basicQuota?: number;
  readonly basicUsage?: number;
  readonly bonusQuota?: number;
  readonly bonusUsage?: number;
  readonly creditsUsed?: number;
  readonly creditsLimit?: number;
  readonly creditsRemaining?: number;
  readonly creditsUnlimited?: boolean;
  readonly fastRequestAvailable?: number;
  readonly fastRequestLimit?: number;
  readonly fastRequestUsed?: number;
  readonly payAsYouGoOpen?: boolean;
  readonly payAsYouGoUsd?: number;
  readonly usageExhausted?: boolean;
  readonly resetAt?: number;
  readonly nextBillingAt?: number;
  readonly isCanceled?: boolean;
  readonly updatedAt: number;
}

export interface TraeAccountRecord {
  readonly id: string;
  readonly email: string;
  readonly userId?: string;
  readonly nickname?: string;
  readonly variant: TraeVariant | string;
  readonly region?: string;
  readonly planType?: string;
  readonly planResetAt?: number;
  readonly status?: string;
  readonly statusReason?: string;
  readonly hasRefreshToken?: boolean;
  readonly hasAccessToken?: boolean;
  readonly expiresAt?: number;
  readonly quota?: TraeQuota;
  readonly checkin?: TraeCheckinState;
  readonly quotaError?: string;
  readonly requiresReauth: boolean;
  readonly reauthReason?: string;
  readonly groupId?: string;
  readonly tags?: readonly string[];
  readonly notes?: string;
  readonly priority: number;
  readonly createdAt: number;
  readonly lastUsedAt: number;
  readonly lastSwitchedAt?: number;
  readonly lastRefreshedAt: number;
}

export interface QoderQuotaBucket {
  readonly used: number;
  readonly total: number;
  readonly remaining: number;
  readonly percentage: number;
  readonly present: boolean;
}

export interface QoderCheckinState {
  readonly checkedInToday: boolean;
  readonly active: boolean;
  readonly amount?: number;
  readonly validityDays?: number;
  readonly nextRefreshAt?: number;
  readonly campaignKey?: string;
  readonly lastCheckinAt?: number;
  readonly lastMessage?: string;
}

export interface QoderQuota {
  readonly planTag: string;
  readonly userType?: string;
  readonly isPersonalVersion?: boolean;
  readonly isEnterpriseManaged?: boolean;
  readonly userQuota: QoderQuotaBucket;
  readonly addOnQuota: QoderQuotaBucket;
  readonly sharedCreditPackageUsed?: number;
  readonly totalUsagePercent: number;
  readonly remainingPercent: number;
  readonly hasUsage: boolean;
  readonly expiresAt?: number;
  readonly detailUrl?: string;
  readonly upgradeUrl?: string;
  readonly addCreditsUrl?: string;
  readonly updatedAt: number;
}

export interface QoderAccountRecord {
  readonly id: string;
  readonly email: string;
  readonly userId?: string;
  readonly displayName?: string;
  readonly channel: QoderChannel | string;
  readonly planType?: string;
  readonly hasRefreshToken?: boolean;
  readonly hasAccessToken?: boolean;
  readonly expiresAt?: number;
  readonly quota?: QoderQuota;
  readonly checkin?: QoderCheckinState;
  readonly quotaError?: string;
  readonly requiresReauth: boolean;
  readonly reauthReason?: string;
  readonly groupId?: string;
  readonly tags?: readonly string[];
  readonly notes?: string;
  readonly priority: number;
  readonly createdAt: number;
  readonly lastUsedAt: number;
  readonly lastSwitchedAt?: number;
  readonly lastRefreshedAt: number;
}

export interface KiroQuota {
  readonly planName: string;
  readonly planTier?: string;
  readonly creditsTotal: number;
  readonly creditsUsed: number;
  readonly creditsRemaining: number;
  readonly remainingPercent: number;
  readonly hasCredits: boolean;
  readonly bonusTotal?: number;
  readonly bonusUsed?: number;
  readonly bonusRemaining?: number;
  readonly hasBonus?: boolean;
  readonly bonusExpireDays?: number;
  readonly usageResetAt?: number;
  readonly updatedAt: number;
}

export interface KiroAccountRecord {
  readonly id: string;
  readonly email: string;
  readonly userId?: string;
  readonly loginProvider?: string;
  readonly authMethod?: string;
  readonly idcRegion?: string;
  readonly issuerUrl?: string;
  readonly clientId?: string;
  readonly status?: string;
  readonly statusReason?: string;
  readonly isBanned: boolean;
  readonly hasRefreshToken?: boolean;
  readonly hasAccessToken?: boolean;
  readonly expiresAt?: number;
  readonly quota?: KiroQuota;
  readonly quotaError?: string;
  readonly requiresReauth: boolean;
  readonly reauthReason?: string;
  readonly groupId?: string;
  readonly tags?: readonly string[];
  readonly notes?: string;
  readonly priority: number;
  readonly createdAt: number;
  readonly lastUsedAt: number;
  readonly lastSwitchedAt?: number;
  readonly lastRefreshedAt: number;
}

export interface CursorCreditsSnapshot {
  readonly balanceCents?: number;
  readonly monthlyUsedCents?: number;
  readonly monthlyLimitCents?: number;
  readonly hasUnlimitedMonthlyCap?: boolean;
  readonly autoTopUpEnabled?: boolean;
  readonly autoTopUpThresholdCents?: number;
  readonly autoTopUpAmountCents?: number;
}

export interface CursorSandUsage {
  readonly percentUsed: number;
  readonly resetAt?: number;
  readonly stale: boolean;
}

export interface CursorQuota {
  readonly planLabel: string;
  readonly planBadge: string;
  readonly allowancePeriod?: "weekly" | "monthly" | string;
  readonly unifiedBilling?: boolean;
  readonly usedPercent: number;
  readonly remainingPercent: number;
  readonly hasUsage: boolean;
  readonly autoPercentUsed?: number;
  readonly apiPercentUsed?: number;
  readonly planUsedCents?: number;
  readonly planLimitCents?: number;
  readonly onDemandUsedCents?: number;
  readonly onDemandLimitCents?: number;
  readonly teamOnDemandUsedCents?: number;
  readonly teamOnDemandLimitCents?: number;
  readonly onDemandEnabled?: boolean;
  readonly onDemandLimitType?: string;
  readonly isUnlimited?: boolean;
  readonly allowanceResetAt?: number;
  readonly credits?: CursorCreditsSnapshot;
  readonly sandUsage?: CursorSandUsage;
  readonly updatedAt: number;
}

export interface CursorAccountRecord {
  readonly id: string;
  readonly email: string;
  readonly authId?: string;
  readonly name?: string;
  readonly membershipType?: string;
  readonly subscriptionStatus?: string;
  readonly signUpType?: string;
  readonly isEnterprise?: boolean;
  readonly isTeamMember?: boolean;
  readonly status?: string;
  readonly statusReason?: string;
  readonly isBanned: boolean;
  readonly hasRefreshToken?: boolean;
  readonly hasAccessToken?: boolean;
  readonly quota?: CursorQuota;
  readonly quotaError?: string;
  readonly requiresReauth: boolean;
  readonly reauthReason?: string;
  readonly groupId?: string;
  readonly tags?: readonly string[];
  readonly notes?: string;
  readonly priority: number;
  readonly createdAt: number;
  readonly lastUsedAt: number;
  readonly lastSwitchedAt?: number;
  readonly lastRefreshedAt: number;
}

export function isTraeCNVariant(variant: string | undefined): boolean {
  return variant === "trae_cn" || variant === "trae_solo_cn";
}

export function formatTraeVariantLabel(variant: string | undefined): string {
  switch (variant) {
    case "trae_cn":
      return "国内版";
    case "trae_solo_cn":
      return "SOLO 国内";
    case "trae_solo":
      return "SOLO 国际";
    default:
      return "国际版";
  }
}

export function isQoderCNChannel(channel: string | undefined): boolean {
  return channel === "qoder_cn";
}

export function formatQoderChannelLabel(channel: string | undefined): string {
  return channel === "qoder_cn" ? "国内版" : "国际版";
}

export function formatCentsUSD(cents: number | undefined): string {
  if (cents === undefined || !Number.isFinite(cents)) return "--";
  const sign = cents < 0 ? "-" : "";
  return `${sign}$${(Math.abs(cents) / 100).toFixed(2)}`;
}

export function formatUSD(amount: number | undefined): string {
  if (amount === undefined || !Number.isFinite(amount)) return "--";
  const sign = amount < 0 ? "-" : "";
  return `${sign}$${Math.abs(amount).toFixed(2)}`;
}
