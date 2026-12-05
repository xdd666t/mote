// 纯无头领域契约与快照模型（严禁导入 react / react-dom / fe-smart-dialog）。

export type ThemeMode = "system" | "light" | "dark";

export interface AppearanceSettings {
  readonly themeMode: ThemeMode;
  readonly accentColor: string;
  readonly fontSize: 14 | 16 | 18;
  readonly uiScale: number;
}

export interface BehaviorSettings {
  readonly closeToTray: boolean;
  readonly openAtLogin: boolean;
  readonly downloadMirrorPrefix: string;
}

export interface AppSettings {
  readonly appearance: AppearanceSettings;
  readonly behavior: BehaviorSettings;
}

export interface SettingsSnapshot {
  readonly settings: AppSettings;
  readonly dataDir: string;
  readonly enginesDir: string;
  readonly backupsDir: string;
  readonly appVersion: string;
  readonly nativeReady: boolean;
}

export type EngineCategory = "all" | "vision" | "doc" | "media" | "system";
export type EngineStatus = "builtin" | "ready" | "not_installed" | "installing" | "error";

export interface EngineSpec {
  readonly id: string;
  readonly name: string;
  readonly category: Exclude<EngineCategory, "all">;
  readonly tier: "builtin" | "sidecar" | "system_probe";
  readonly license: string;
  readonly summary: string;
  readonly repoUrl: string;
  readonly approxSizeMB: number;
}

export interface EngineStatusSnapshot {
  readonly spec: EngineSpec;
  readonly status: EngineStatus;
  readonly source: "builtin" | "managed" | "system_path" | "custom_path" | "";
  readonly binaryPath: string;
  readonly versionText: string;
  readonly diskBytes: number;
  readonly installJobId?: string;
  readonly lastError?: string;
  readonly canUninstall: boolean;
  readonly canInstallAuto: boolean;
}

export interface ModelSpec {
  readonly id: string;
  readonly name: string;
  readonly engineId: string;
  readonly category: "media" | "vision" | "doc";
  readonly summary: string;
  readonly license: string;
  readonly approxSizeMB: number;
  readonly downloadUrl: string;
  readonly archiveName: string;
  readonly requiredFiles: readonly string[];
}

export interface ModelStatusSnapshot {
  readonly spec: ModelSpec;
  readonly status: "ready" | "not_installed" | "installing" | "error";
  readonly modelDir: string;
  readonly diskBytes: number;
  readonly installJobId?: string;
  readonly lastError?: string;
  readonly canUninstall: boolean;
}

export interface EngineHubSnapshot {
  readonly platformKey: string;
  readonly enginesDir: string;
  readonly totalDiskBytes: number;
  readonly readyCount: number;
  readonly totalCount: number;
  readonly engines: readonly EngineStatusSnapshot[];
  readonly models?: readonly ModelStatusSnapshot[];
}

export interface BackupPreviewResult {
  readonly path: string;
  readonly fileName: string;
  readonly sizeBytes: number;
  readonly encrypted: boolean;
  readonly needsPassword: boolean;
  readonly format: string;
  readonly version: string;
  readonly exportedAt: string;
  readonly hasSettings: boolean;
  readonly accountCount: number;
  readonly mcpCount: number;
}

export interface JobRecord {
  readonly id: string;
  readonly kind: string;
  readonly title: string;
  readonly status: "queued" | "running" | "succeeded" | "failed" | "cancelled";
  readonly progress: number;
  readonly stage: string;
  readonly detail: string;
  readonly outputPath: string;
  readonly errorMessage: string;
  readonly createdAt: number;
  readonly updatedAt: number;
}

export interface LogEntry {
  readonly id: number;
  readonly timestamp: number;
  readonly level: string;
  readonly scope: string;
  readonly message: string;
}

// ===== AI 额度看板与三平台切号中心 (Codex / Antigravity / WorkBuddy) =====

export type AIPlatformId = "codex" | "antigravity" | "workbuddy";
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
};

export interface ManagedInstance {
  readonly id: string;
  readonly platform: AIPlatformId;
  readonly name: string;
  readonly isDefault?: boolean;
  readonly profileDir: string;
  readonly bindAccountId?: string;
  readonly launchMode: "app" | "cli";
  readonly workDir?: string;
  readonly extraArgs?: string;
  readonly lastPid?: number;
  readonly running: boolean;
  readonly createdAt: number;
  readonly lastLaunchedAt?: number;
}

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

export interface FloatingCardState {
  readonly visible: boolean;
  readonly alwaysOnTop: boolean;
  readonly opacity: number;
  readonly supported: boolean;
}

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
  readonly workbuddyAutoCheckin: WorkBuddyAutoCheckinSettings;
  readonly autoBackup: AutoBackupSettings;
  readonly autoGuard?: AutoGuardSettings;
  readonly wakeupRiskAccepted?: boolean;
}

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
  readonly expiresAt: number;
}

export interface CodexQuota {
  readonly hourlyPercentage: number;
  readonly hourlyResetAt?: number;
  readonly hourlyWindowMinutes?: number;
  readonly hourlyPresent: boolean;
  readonly weeklyPercentage: number;
  readonly weeklyResetAt?: number;
  readonly weeklyWindowMinutes?: number;
  readonly weeklyPresent: boolean;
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
  readonly resetAt?: number;
  readonly resetRaw?: string;
  readonly exhausted: boolean;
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
  readonly healthyAccounts: number;
  readonly lowQuotaAccounts: number;
  readonly needsReauthAccounts: number;
  readonly recycledCount: number;
  readonly workBuddyTotalLeft: number;
  readonly workBuddyExpiring: number;
  readonly workBuddyCheckedIn: number;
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

export interface AIHubProgressEvent {
  readonly taskId: string;
  readonly kind: "import_refresh" | "refresh_all" | "batch_checkin" | "switch_account";
  readonly status: "running" | "completed" | "failed";
  readonly completed: number;
  readonly total: number;
  readonly succeeded: number;
  readonly failed: number;
  readonly currentLabel?: string;
  readonly message?: string;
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

export interface AIHubSnapshot {
  readonly summary: QuotaSummary;
  readonly settings: AIHubSettings;
  readonly clients: readonly PlatformClientStatus[];
  readonly groups: readonly AccountGroup[];
  readonly activeAccountIds: Readonly<Record<string, string>>;
  readonly codexAccounts: readonly CodexAccountRecord[];
  readonly antigravityAccounts: readonly AntigravityAccountRecord[];
  readonly workBuddyAccounts: readonly WorkBuddyAccountRecord[];
  readonly instances?: readonly ManagedInstance[];
  readonly wakeupTasks?: readonly WakeupTask[];
  readonly oauthSession?: OAuthSessionView;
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

export const DefaultAppSettings: AppSettings = {
  appearance: {
    themeMode: "system",
    accentColor: "#2563EB",
    fontSize: 14,
    uiScale: 100,
  },
  behavior: {
    closeToTray: true,
    openAtLogin: false,
    downloadMirrorPrefix: "",
  },
};

export function normalizeSettingsSnapshot(raw: unknown): SettingsSnapshot {
  const obj = (raw && typeof raw === "object" ? raw : {}) as Partial<SettingsSnapshot>;
  const s = (obj.settings && typeof obj.settings === "object" ? obj.settings : {}) as Partial<AppSettings>;
  const app = s.appearance ?? DefaultAppSettings.appearance;
  const beh = s.behavior ?? DefaultAppSettings.behavior;
  return {
    settings: {
      appearance: {
        themeMode: app.themeMode === "light" || app.themeMode === "dark" ? app.themeMode : "system",
        accentColor: typeof app.accentColor === "string" && app.accentColor.startsWith("#") ? app.accentColor : "#2563EB",
        fontSize: app.fontSize === 16 || app.fontSize === 18 ? app.fontSize : 14,
        uiScale: typeof app.uiScale === "number" && app.uiScale >= 85 && app.uiScale <= 130 ? app.uiScale : 100,
      },
      behavior: {
        closeToTray: typeof beh.closeToTray === "boolean" ? beh.closeToTray : true,
        openAtLogin: typeof beh.openAtLogin === "boolean" ? beh.openAtLogin : false,
        downloadMirrorPrefix: typeof beh.downloadMirrorPrefix === "string" ? beh.downloadMirrorPrefix : "",
      },
    },
    dataDir: typeof obj.dataDir === "string" ? obj.dataDir : "",
    enginesDir: typeof obj.enginesDir === "string" ? obj.enginesDir : "",
    backupsDir: typeof obj.backupsDir === "string" ? obj.backupsDir : "",
    appVersion: typeof obj.appVersion === "string" ? obj.appVersion : "0.1.0",
    nativeReady: Boolean(obj.nativeReady),
  };
}

export * from "./updater/UpdatePromptContracts";
export * from "./updater/UpdaterController";
export * from "./webdav";
