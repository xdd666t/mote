// AI 额度看板与七平台切号中心 (Codex / Antigravity / WorkBuddy / Trae / Qoder / Kiro / Cursor) 私有领域契约与快照模型。
import {
  DefaultAntigravitySmartRefreshSettings,
  type AntigravitySmartRefreshSettings,
  type LiveQuotaWindowMeta,
} from "./usage/types";
import {
  DefaultPercentAutoSwitchConfig,
  type CursorAccountRecord,
  type KiroAccountRecord,
  type PercentAutoSwitchConfig,
  type QoderAccountRecord,
  type QoderAutoCheckinSettings,
  type TraeAccountRecord,
  type TraeAutoCheckinSettings,
} from "./typesPlatforms";

export * from "./typesPlatforms";
export * from "./typesInstances";
export { DefaultAntigravitySmartRefreshSettings, type AntigravitySmartRefreshSettings, type LiveQuotaWindowMeta };

export type AIPlatformId = "codex" | "antigravity" | "workbuddy" | "trae" | "qoder" | "kiro" | "cursor";
export type AIPlatformScope = "all" | AIPlatformId;

export interface WorkBuddyAutoCheckinSettings {
  readonly enabled: boolean;
  readonly startTime: string;
  readonly endTime: string;
}

export interface AutoBackupSettings {
  readonly enabled: boolean;
  readonly intervalHours: number;
  readonly retentionDays: number;
  readonly maxCount: number;
  readonly format: "vault" | "encrypted";
  readonly lastBackupAt?: number;
}

export interface CodexAutoSwitchConfig {
  readonly alertEnabled: boolean;
  readonly autoSwitchEnabled: boolean;
  readonly primaryThreshold: number;
  readonly secondaryThreshold: number;
  readonly scopeMode: "all" | "group" | "selected";
  readonly candidateGroupId?: string;
  readonly candidateAccountIds?: readonly string[];
  readonly restartOnAutoSwitch: boolean;
}

export interface AntigravityAutoSwitchConfig {
  readonly alertEnabled: boolean;
  readonly autoSwitchEnabled: boolean;
  readonly claudeEnabled: boolean;
  readonly claudeThreshold: number;
  readonly geminiEnabled: boolean;
  readonly geminiThreshold: number;
  readonly fiveHourThreshold: number;
  readonly weeklyThreshold: number;
  readonly scopeMode: "all" | "group" | "selected";
  readonly candidateGroupId?: string;
  readonly candidateAccountIds?: readonly string[];
  readonly restartOnAutoSwitch: boolean;
}

export interface WorkBuddyAlertConfig {
  readonly alertEnabled: boolean;
  readonly minCreditsThreshold: number;
  readonly expiring24hAlert: boolean;
}

export interface AutoGuardSettings {
  readonly codex: CodexAutoSwitchConfig;
  readonly antigravity: AntigravityAutoSwitchConfig;
  readonly workbuddy: WorkBuddyAlertConfig;
  readonly trae?: PercentAutoSwitchConfig;
  readonly qoder?: PercentAutoSwitchConfig;
  readonly kiro?: PercentAutoSwitchConfig;
  readonly cursor?: PercentAutoSwitchConfig;
}

export const DefaultAutoGuardSettings: AutoGuardSettings = {
  codex: {
    alertEnabled: false,
    autoSwitchEnabled: false,
    primaryThreshold: 15,
    secondaryThreshold: 10,
    scopeMode: "all",
    restartOnAutoSwitch: true,
  },
  antigravity: {
    alertEnabled: false,
    autoSwitchEnabled: false,
    claudeEnabled: false,
    claudeThreshold: 15,
    geminiEnabled: false,
    geminiThreshold: 15,
    fiveHourThreshold: 15,
    weeklyThreshold: 10,
    scopeMode: "all",
    restartOnAutoSwitch: true,
  },
  workbuddy: {
    alertEnabled: false,
    minCreditsThreshold: 20,
    expiring24hAlert: false,
  },
  trae: { ...DefaultPercentAutoSwitchConfig },
  qoder: { ...DefaultPercentAutoSwitchConfig },
  kiro: { ...DefaultPercentAutoSwitchConfig },
  cursor: { ...DefaultPercentAutoSwitchConfig },
};

import type {
  DeviceFingerprintProfile,
  ManagedInstance,
  ProxyBindingConfig,
  ProxyProfileView,
} from "./typesInstances";

export interface WakeupTask {
  readonly id: string;
  readonly platform: AIPlatformId;
  readonly name: string;
  readonly enabled: boolean;
  readonly mode: "schedule" | "on_reset";
  readonly times?: readonly string[];
  readonly accountIds?: readonly string[];
  readonly model?: string;
  readonly lastRunAt?: number;
  readonly lastStatus?: "ok" | "partial" | "failed" | string;
  readonly lastSummary?: string;
  readonly createdAt: number;
}

export interface WakeupHistoryEntry {
  readonly id: string;
  readonly taskId: string;
  readonly taskName: string;
  readonly platform: AIPlatformId;
  readonly trigger: "schedule" | "on_reset" | "manual" | string;
  readonly total: number;
  readonly succeeded: number;
  readonly failed: number;
  readonly summary: string;
  readonly durationMs: number;
  readonly executedAt: number;
}

export type QuotaRefreshMode = "hybrid" | "local_first" | "remote_first" | "manual_only" | "custom";
export type BudgetSourceMode = "auto" | "ewma_prior" | "prior_only";

export interface QuotaRefreshStrategySettings {
  readonly mode: QuotaRefreshMode;
  readonly foregroundRefreshEnabled: boolean;
  readonly quietHoursEnabled: boolean;
  readonly quietHoursStart: string;
  readonly quietHoursEnd: string;
  readonly resetDueAutoVerify: boolean;
  readonly localProjectAntigravity: boolean;
  readonly localProjectCodex: boolean;
  readonly localPollSeconds: number;
  readonly budgetSourceMode: BudgetSourceMode;
  readonly floorClampPct: number;
  readonly crossResetVirtualAnchor: boolean;
  readonly remoteGapAntiPollution: boolean;
  readonly lowQuotaPreGuardVerify: boolean;
  readonly localCalcDebugLog: boolean;
  readonly platformAutoRefresh?: Readonly<Partial<Record<AIPlatformId, boolean>>>;
  readonly codexSmartRefreshEnabled: boolean;
  readonly codexDrop5hPct: number;
  readonly codexDropWeeklyPct: number;
  readonly codexMinCooldownSeconds: number;
  readonly codexMaxHourlyRefreshes: number;
}

export interface QuotaRefreshCustomProfile {
  readonly activeRefreshMinutes: number;
  readonly autoRefreshMinutes: number;
  readonly codexRefreshPlanFilter?: readonly string[];
  readonly antigravityStrictCliMode: boolean;
  readonly antigravitySmartRefresh: AntigravitySmartRefreshSettings;
  readonly liveQuotaProjectionEnabled: boolean;
  readonly quotaRefreshStrategy: QuotaRefreshStrategySettings;
}

export const DefaultQuotaRefreshStrategySettings: QuotaRefreshStrategySettings = {
  mode: "hybrid",
  foregroundRefreshEnabled: true,
  quietHoursEnabled: false,
  quietHoursStart: "00:00",
  quietHoursEnd: "07:00",
  resetDueAutoVerify: true,
  localProjectAntigravity: true,
  localProjectCodex: true,
  localPollSeconds: 20,
  budgetSourceMode: "auto",
  floorClampPct: 1,
  crossResetVirtualAnchor: true,
  remoteGapAntiPollution: true,
  lowQuotaPreGuardVerify: true,
  localCalcDebugLog: false,
  platformAutoRefresh: {
    antigravity: true,
    codex: true,
    workbuddy: true,
    trae: true,
    qoder: true,
    kiro: true,
    cursor: true,
  },
  codexSmartRefreshEnabled: false,
  codexDrop5hPct: 10,
  codexDropWeeklyPct: 3,
  codexMinCooldownSeconds: 120,
  codexMaxHourlyRefreshes: 12,
};

export interface AIHubSettings {
  readonly activeRefreshMinutes?: number;
  readonly autoRefreshMinutes: number;
  readonly codexRefreshPlanFilter?: readonly string[];
  readonly restartOnSwitch: boolean;
  readonly privacyMode: boolean;
  readonly customClientPaths?: Readonly<Record<string, string>>;
  readonly codexSyncWsl: boolean;
  readonly codexWslConfigDir?: string;
  readonly codexRestartAppOnSwitch: boolean;
  readonly codexSpecifiedAppPath?: string;
  readonly antigravitySyncIde: boolean;
  readonly antigravitySyncCli: boolean;
  readonly antigravityStrictCliMode?: boolean;
  readonly antigravitySmartRefresh?: AntigravitySmartRefreshSettings;
  readonly liveQuotaProjectionEnabled?: boolean;
  readonly quotaRefreshStrategy?: QuotaRefreshStrategySettings;
  readonly quotaRefreshCustomProfile?: QuotaRefreshCustomProfile;
  readonly workbuddyAutoCheckin: WorkBuddyAutoCheckinSettings;
  readonly traeAutoCheckin?: TraeAutoCheckinSettings;
  readonly qoderAutoCheckin?: QoderAutoCheckinSettings;
  readonly autoBackup: AutoBackupSettings;
  readonly autoGuard?: AutoGuardSettings;
  readonly wakeupRiskAccepted?: boolean;
}

export const DefaultAIHubSettings: AIHubSettings = {
  activeRefreshMinutes: 0,
  autoRefreshMinutes: 30,
  restartOnSwitch: true,
  privacyMode: false,
  codexSyncWsl: false,
  codexRestartAppOnSwitch: false,
  antigravitySyncIde: true,
  antigravitySyncCli: true,
  antigravityStrictCliMode: false,
  antigravitySmartRefresh: DefaultAntigravitySmartRefreshSettings,
  liveQuotaProjectionEnabled: true,
  quotaRefreshStrategy: DefaultQuotaRefreshStrategySettings,
  workbuddyAutoCheckin: { enabled: false, startTime: "08:30", endTime: "10:30" },
  traeAutoCheckin: { enabled: false, startTime: "08:30", endTime: "10:30" },
  qoderAutoCheckin: { enabled: false, startTime: "08:30", endTime: "10:30" },
  autoBackup: { enabled: false, intervalHours: 24, retentionDays: 15, maxCount: 20, format: "vault" },
  autoGuard: DefaultAutoGuardSettings,
  wakeupRiskAccepted: false,
};

export interface ClientTargetStatus {
  readonly id: string;
  readonly label: string;
  readonly detected: boolean;
  readonly running: boolean;
  readonly path?: string;
  readonly activeAccountId?: string;
  readonly activeLabel?: string;
  readonly synced: boolean;
  readonly detail?: string;
}

export interface PlatformClientStatus {
  readonly platform: AIPlatformId;
  readonly displayName: string;
  readonly detected: boolean;
  readonly running: boolean;
  readonly credentialPath: string;
  readonly clientExePath?: string;
  readonly clientExeExists: boolean;
  readonly installKind?: "msix" | "exe" | "none" | string;
  readonly storeAppId?: string;
  readonly installedVersion?: string;
  readonly activeAccountId?: string;
  readonly activeLabel?: string;
  readonly diskMatched: boolean;
  readonly syncWarning?: string;
  readonly detail?: string;
  readonly targets?: readonly ClientTargetStatus[];
}

export interface AccountGroup {
  readonly id: string;
  readonly platform: AIPlatformId;
  readonly name: string;
  readonly order: number;
  readonly createdAt: number;
}

export interface AccountTag {
  readonly id: string;
  readonly platform: AIPlatformId;
  readonly name: string;
  readonly order: number;
  readonly createdAt: number;
}

export interface OAuthSessionView {
  readonly platform: AIPlatformId;
  readonly mode: "browser" | "device";
  readonly loginId: string;
  readonly authUrl: string;
  readonly userCode?: string;
  readonly callbackHint?: string;
  readonly reauthAccountId?: string;
  readonly status: "pending" | "completed" | "failed" | "cancelled";
  readonly error?: string;
  readonly warning?: string;
  readonly validationUrl?: string;
  readonly expiresAt: number;
}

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

export interface RecycledAccountView {
  readonly recycleId: string;
  readonly platform: AIPlatformId;
  readonly accountId: string;
  readonly label: string;
  readonly planLabel?: string;
  readonly deletedAt: number;
}

export interface SwitchHistoryEntry {
  readonly id: string;
  readonly platform: AIPlatformId;
  readonly accountId: string;
  readonly accountLabel: string;
  readonly snapshotId?: string;
  readonly writtenTarget: string;
  readonly targets?: readonly string[];
  readonly trigger?: "manual" | "auto" | "tray" | "floating" | string;
  readonly autoReason?: string;
  readonly restarted: boolean;
  readonly wslSynced?: boolean;
  readonly warning?: string;
  readonly error?: string;
  readonly switchedAt: number;
  readonly durationMs: number;
}

export interface AutoBackupEntry {
  readonly fileName: string;
  readonly filePath: string;
  readonly format: "vault" | "encrypted" | "cockpit_zip" | "json";
  readonly trigger: "auto" | "manual" | "guard";
  readonly sizeBytes: number;
  readonly createdAt: number;
  readonly accountCount: number;
  readonly platforms?: Readonly<Record<string, number>>;
}

export interface ImportPlatformPreview {
  readonly platform: AIPlatformId;
  readonly total: number;
  readonly newCount: number;
  readonly updateCount: number;
  readonly groupCount: number;
}

export interface ImportSkippedPlatform {
  readonly platform: string;
  readonly count: number;
}

export interface ImportPreviewResult {
  readonly previewId: string;
  readonly detectedFormat: string;
  readonly sourceLabel: string;
  readonly encrypted: boolean;
  readonly needsPassphrase: boolean;
  readonly exportedAt?: string;
  readonly platforms: readonly ImportPlatformPreview[];
  readonly skippedPlatforms?: readonly ImportSkippedPlatform[];
  readonly warnings?: readonly string[];
  readonly totalAccounts: number;
  readonly totalGroups: number;
}

export interface ImportCommitResult {
  readonly snapshot: AIHubSnapshot;
  readonly importedCount: number;
  readonly updatedCount: number;
  readonly importedGroups: number;
  readonly byPlatform: Readonly<Record<string, number>>;
  readonly refreshTaskId?: string;
  readonly warnings?: readonly string[];
}

export interface ExportDataResult {
  readonly mode: string;
  readonly savedPath?: string;
  readonly content?: string;
  readonly fileName: string;
  readonly sizeBytes: number;
  readonly accountCount: number;
}

export interface AgyCLIInstallStatus {
  readonly supported: boolean;
  readonly minimumVersion: string;
  readonly ready: boolean;
  readonly state: "ready" | "missing" | "outdated" | "probe_failed" | string;
  readonly resolvedPath?: string;
  readonly configuredPath?: string;
  readonly usesConfiguredPath: boolean;
  readonly defaultInstallPath?: string;
  readonly installCommand: string;
  readonly guideUrl: string;
  readonly installedVersion?: string;
  readonly targetVersion?: string;
  readonly jobId?: string;
  readonly phase: "idle" | "checking" | "downloading" | "verifying" | "installing" | "installed" | "failed" | "cancelled" | string;
  readonly receivedBytes: number;
  readonly totalBytes?: number;
  readonly error?: string;
  readonly errorDetail?: string;
}

export interface AIHubProgressTrack {
  readonly key: "visible" | "hidden" | string;
  readonly label: string;
  readonly status: "pending" | "running" | "completed" | "skipped";
  readonly completed: number;
  readonly total: number;
  readonly succeeded: number;
  readonly failed: number;
  readonly currentLabel?: string;
}

export interface AIHubProgressEvent {
  readonly taskId: string;
  readonly kind: "import_refresh" | "refresh_all" | "batch_checkin" | "switch_account" | "install_agy_cli";
  readonly status: "running" | "completed" | "failed";
  readonly completed: number;
  readonly total: number;
  readonly succeeded: number;
  readonly failed: number;
  readonly currentKey?: string;
  readonly currentLabel?: string;
  readonly message?: string;
  readonly activeTrack?: "visible" | "hidden" | string;
  readonly tracks?: readonly AIHubProgressTrack[];
}

export interface WorkBuddyCheckinAccountLog {
  readonly accountId: string;
  readonly label: string;
  readonly status: "success" | "already_checked" | "failed";
  readonly credit?: number;
  readonly message?: string;
  readonly time: string;
}

export interface WorkBuddyCheckinLogRecord {
  readonly date: string;
  readonly timestamp: number;
  readonly trigger: "auto" | "manual";
  readonly totalAccounts: number;
  readonly successCount: number;
  readonly alreadyCheckedCount: number;
  readonly failedCount: number;
  readonly details: readonly WorkBuddyCheckinAccountLog[];
}

export type PlatformCheckinLogRecord = WorkBuddyCheckinLogRecord;

export interface AIHubSnapshot {
  readonly summary: QuotaSummary;
  readonly settings: AIHubSettings;
  readonly clients: readonly PlatformClientStatus[];
  readonly groups: readonly AccountGroup[];
  readonly tags?: readonly AccountTag[];
  readonly activeAccountIds: Readonly<Record<string, string>>;
  readonly codexAccounts: readonly CodexAccountRecord[];
  readonly antigravityAccounts: readonly AntigravityAccountRecord[];
  readonly workBuddyAccounts: readonly WorkBuddyAccountRecord[];
  readonly traeAccounts?: readonly TraeAccountRecord[];
  readonly qoderAccounts?: readonly QoderAccountRecord[];
  readonly kiroAccounts?: readonly KiroAccountRecord[];
  readonly cursorAccounts?: readonly CursorAccountRecord[];
  readonly instances?: readonly ManagedInstance[];
  readonly proxyProfiles?: readonly ProxyProfileView[];
  readonly fingerprintProfiles?: readonly DeviceFingerprintProfile[];
  readonly accountProxyBindings?: Readonly<Record<string, ProxyBindingConfig>>;
  readonly platformDefaultProxies?: Readonly<Record<string, ProxyBindingConfig>>;
  readonly accountFingerprints?: Readonly<Record<string, string>>;
  readonly wakeupTasks?: readonly WakeupTask[];
  readonly oauthSession?: OAuthSessionView;
  readonly liveQuotaLogPath?: string;
}

export interface SwitchAccountResult {
  readonly snapshot: AIHubSnapshot;
  readonly platform: AIPlatformId;
  readonly accountId: string;
  readonly accountLabel: string;
  readonly snapshotId?: string;
  readonly restarted: boolean;
  readonly wslSynced?: boolean;
  readonly restartWarn?: string;
  readonly writtenTarget: string;
}
