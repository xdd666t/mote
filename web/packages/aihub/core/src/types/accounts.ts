// Codex / Antigravity / WorkBuddy 账号与配额契约模型。
import type { LiveQuotaWindowMeta } from "./usage";

export interface CodexQuota {
  readonly hourlyPercentage: number;
  readonly hourlyResetAt?: number;
  readonly hourlyWindowMinutes?: number;
  readonly hourlyPresent: boolean;
  readonly hourlyLive?: LiveQuotaWindowMeta;
  readonly weeklyPercentage: number;
  readonly weeklyResetAt?: number;
  readonly weeklyWindowMinutes?: number;
  readonly weeklyPresent: boolean;
  readonly weeklyLive?: LiveQuotaWindowMeta;
  readonly resetCreditsAvailable?: number;
  readonly codeReviewPercentage?: number;
  readonly codeReviewPresent?: boolean;
  readonly updatedAt: number;
}

export interface CodexAccountRecord {
  readonly id: string;
  readonly email: string;
  readonly displayName?: string;
  readonly accountName?: string;
  readonly accountStructure?: string;
  readonly authMode: "oauth" | "apikey";
  readonly apiProviderMode?: string;
  readonly planType?: string;
  readonly subscriptionActiveUntil?: string;
  readonly accountId?: string;
  readonly organizationId?: string;
  readonly userId?: string;
  readonly apiBaseUrl?: string;
  readonly apiModel?: string;
  readonly apiKeyMasked?: string;
  readonly hasRefreshToken?: boolean;
  readonly hasAccessToken?: boolean;
  readonly tokenGeneration?: number;
  readonly tokenUpdatedAt?: number;
  readonly quota?: CodexQuota;
  readonly quotaError?: string;
  readonly requiresReauth: boolean;
  readonly reauthReason?: string;
  readonly tokenRevoked?: boolean;
  readonly disabled?: boolean;
  readonly disabledReason?: string;
  readonly deviceRestricted?: boolean;
  readonly deviceRestrictedReason?: string;
  readonly groupId?: string;
  readonly tags?: readonly string[];
  readonly notes?: string;
  readonly priority: number;
  readonly createdAt: number;
  readonly lastUsedAt: number;
  readonly lastSwitchedAt?: number;
  readonly lastRefreshedAt: number;
}

export interface AntigravityCredit {
  readonly creditType: string;
  readonly amount: string;
  readonly minUsage?: string;
}

export interface AntigravityQuotaBucket {
  readonly key: string;
  readonly group: string;
  readonly period: string;
  readonly label: string;
  readonly percentage: number;
  readonly remainingFraction?: number;
  readonly resetAt?: number;
  readonly resetRaw?: string;
  readonly exhausted: boolean;
  readonly live?: LiveQuotaWindowMeta;
}

export interface AntigravityModelQuota {
  readonly name: string;
  readonly displayName: string;
  readonly percentage: number;
  readonly resetAt?: number;
  readonly resetRaw?: string;
}

export interface AntigravityQuota {
  readonly subscriptionTier?: string;
  readonly tierId?: string;
  readonly projectId?: string;
  readonly isGcpTos: boolean;
  readonly isForbidden: boolean;
  readonly stale: boolean;
  readonly credits?: readonly AntigravityCredit[];
  readonly buckets?: readonly AntigravityQuotaBucket[];
  readonly models?: readonly AntigravityModelQuota[];
  readonly updatedAt: number;
}

export interface AntigravityAccountRecord {
  readonly id: string;
  readonly email: string;
  readonly displayName?: string;
  readonly projectId?: string;
  readonly isGcpTos: boolean;
  readonly pendingOAuth?: boolean;
  readonly disabled?: boolean;
  readonly disabledReason?: string;
  readonly hasRefreshToken?: boolean;
  readonly hasAccessToken?: boolean;
  readonly tokenExpirySec?: number;
  readonly scopeWarning?: string;
  readonly quota?: AntigravityQuota;
  readonly quotaError?: string;
  readonly quotaErrorCode?: number;
  readonly errorReason?: string;
  readonly validationUrl?: string;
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

export interface WorkBuddyCreditGroup {
  readonly kind: "planBase" | "planBonus" | "benefit" | "addon";
  readonly label: string;
  readonly total: number;
  readonly used: number;
  readonly left: number;
  readonly remainPct: number;
  readonly usedPct: number;
  readonly timeMs?: number;
  readonly usesExpiry: boolean;
  readonly expiring: boolean;
  readonly unlimited: boolean;
}

export interface WorkBuddyCreditPackage {
  readonly id: string;
  readonly packageCode: string;
  readonly groupKind: string;
  readonly name: string;
  readonly total: number;
  readonly used: number;
  readonly left: number;
  readonly expireAt?: number;
  readonly refreshAt?: number;
  readonly unlimited: boolean;
}

export interface WorkBuddyCheckinState {
  readonly checkedInToday: boolean;
  readonly active: boolean;
  readonly streakDays: number;
  readonly dailyCredit?: number;
  readonly todayCredit?: number;
  readonly nextStreakDay?: number;
  readonly streakBonusCredit?: number;
  readonly lastCheckinAt?: number;
  readonly lastMessage?: string;
}

export interface WorkBuddyQuota {
  readonly planBadge: string;
  readonly planLabel: string;
  readonly totalLeft: number;
  readonly hasTotalLeft: boolean;
  readonly unlimited: boolean;
  readonly expiring24h: number;
  readonly nextExpiryAt?: number;
  readonly groups?: readonly WorkBuddyCreditGroup[];
  readonly packages?: readonly WorkBuddyCreditPackage[];
  readonly dosageCode?: string;
  readonly dosageMessage?: string;
  readonly dosageNormal: boolean;
  readonly paymentType?: string;
  readonly updatedAt: number;
}

export interface WorkBuddyAccountRecord {
  readonly id: string;
  readonly email: string;
  readonly uid?: string;
  readonly nickname?: string;
  readonly enterpriseId?: string;
  readonly enterpriseName?: string;
  readonly domain?: string;
  readonly paymentType?: string;
  readonly planType?: string;
  readonly hasRefreshToken?: boolean;
  readonly hasAccessToken?: boolean;
  readonly tokenType?: string;
  readonly expiresAt?: number;
  readonly quota?: WorkBuddyQuota;
  readonly checkin?: WorkBuddyCheckinState;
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

export interface QuotaSummary {
  readonly totalAccounts: number;
  readonly codexCount: number;
  readonly antigravityCount: number;
  readonly workBuddyCount: number;
  readonly traeCount?: number;
  readonly qoderCount?: number;
  readonly kiroCount?: number;
  readonly cursorCount?: number;
  readonly healthyAccounts: number;
  readonly lowQuotaAccounts: number;
  readonly needsReauthAccounts: number;
  readonly recycledCount: number;
  readonly workBuddyTotalLeft: number;
  readonly workBuddyExpiring: number;
  readonly workBuddyCheckedIn: number;
  readonly traeCheckedIn?: number;
  readonly qoderCheckedIn?: number;
  readonly detectedClients: number;
}
