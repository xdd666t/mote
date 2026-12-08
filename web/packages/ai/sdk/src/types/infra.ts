export type AutoSwitchSelectionStrategy = "fefo" | "max_quota" | "priority";
export type TaskResumeMode = "auto" | "direct_only" | "handoff_only";

export interface TaskResumeResult {
  readonly attempted: boolean;
  readonly succeeded: boolean;
  readonly mode: "direct_resume" | "handoff_relay" | "circuit_open" | "skipped" | "failed" | string;
  readonly sessionId?: string;
  readonly workspaceDir?: string;
  readonly message?: string;
  readonly error?: string;
  readonly relayCount?: number;
  readonly executedAtMs?: number;
}

export interface AutoSwitchGuardTunables {
  readonly selectionStrategy?: AutoSwitchSelectionStrategy;
  readonly cooldownSeconds?: number;
  readonly urgentBypassCooldown?: boolean;
  readonly minCandidateRemaining?: number;
  readonly failQuarantineMinutes?: number;
  readonly autoResumeEnabled?: boolean;
  readonly autoResumeMode?: TaskResumeMode;
  readonly autoResumePrompt?: string;
  readonly autoResumeMaxRelays?: number;
  readonly autoResumeIncludeGit?: boolean;
}

export interface PercentAutoSwitchConfig extends AutoSwitchGuardTunables {
  readonly alertEnabled: boolean;
  readonly autoSwitchEnabled: boolean;
  readonly threshold: number;
  readonly scopeMode: "all" | "group" | "selected";
  readonly candidateGroupId?: string;
  readonly candidateAccountIds?: readonly string[];
  readonly restartOnAutoSwitch: boolean;
}

export interface AutoBackupSettings {
  readonly enabled: boolean;
  readonly intervalHours: number;
  readonly retentionDays: number;
  readonly maxCount: number;
  readonly format: "vault" | "encrypted";
  readonly lastBackupAt?: number;
}

export interface QuotaRefreshStrategySettings {
  readonly mode: "hybrid" | "local_first" | "remote_first" | "manual_only" | "custom";
  readonly activeRefreshMinutes: number;
  readonly autoRefreshMinutes: number;
  readonly foregroundRefreshEnabled: boolean;
  readonly quietHoursEnabled: boolean;
  readonly quietHoursStart: string;
  readonly quietHoursEnd: string;
  readonly resetDueAutoVerify: boolean;
  readonly localPollSeconds: number;
  readonly budgetSourceMode: "auto" | "ewma_prior" | "prior_only";
  readonly floorClampPct: number;
  readonly crossResetVirtualAnchor: boolean;
  readonly remoteGapAntiPollution: boolean;
  readonly lowQuotaPreGuardVerify: boolean;
  readonly localCalcDebugLog: boolean;
  readonly platformAutoRefresh?: Readonly<Record<string, boolean>>;
  readonly platformLiveProjection?: Readonly<Record<string, boolean>>;
}

export interface GlobalAISettings {
  readonly restartOnSwitch: boolean;
  readonly privacyMode: boolean;
  readonly customClientPaths?: Readonly<Record<string, string>>;
  readonly displayCurrency: string;
  readonly pricingMode: "standard" | "promo";
  readonly refreshStrategy: QuotaRefreshStrategySettings;
  readonly quotaRefreshCustomProfile?: QuotaRefreshStrategySettings;
  readonly autoBackup: AutoBackupSettings;
  readonly wakeupRiskAccepted: boolean;
}

export interface ProxyProbeResult {
  readonly reachable: boolean;
  readonly latencyMs: number;
  readonly exitIp?: string;
  readonly countryCode?: string;
  readonly countryName?: string;
  readonly region?: string;
  readonly city?: string;
  readonly isp?: string;
  readonly countryMatched: boolean;
  readonly error?: string;
  readonly checkedAt: number;
}

export interface ProxyProfileView {
  readonly id: string;
  readonly name: string;
  readonly scheme: string;
  readonly host: string;
  readonly port: number;
  readonly username?: string;
  readonly hasPassword: boolean;
  readonly displayEndpoint: string;
  readonly expectedCountry?: string;
  readonly bypassList?: string;
  readonly notes?: string;
  readonly lastProbe?: ProxyProbeResult;
  readonly createdAt: number;
  readonly updatedAt: number;
}

export interface ProxyBindingConfig {
  readonly mode?: "account" | "inherit" | "direct" | "profile" | "custom";
  readonly profileId?: string;
  readonly customUrl?: string;
  readonly customUrlRedacted?: string;
  readonly expectedCountry?: string;
  readonly bypassList?: string;
  readonly failClosed?: boolean;
  readonly strictDnsGuard?: boolean;
  readonly webrtcLeakGuard?: boolean;
}

export interface DeviceFingerprintProfile {
  readonly id: string;
  readonly name: string;
  readonly source: "generated" | "captured_host" | "manual";
  readonly platformHint?: string;
  readonly machineId: string;
  readonly macMachineId: string;
  readonly devDeviceId: string;
  readonly sqmId: string;
  readonly serviceMachineId: string;
  readonly cliMachineId: string;
  readonly notes?: string;
  readonly createdAt: number;
  readonly updatedAt: number;
}

export interface ManagedInstance {
  readonly id: string;
  readonly platform: string;
  readonly name: string;
  readonly isDefault?: boolean;
  readonly profileDir: string;
  readonly bindAccountId?: string;
  readonly launchMode: string;
  readonly targetVariant?: string;
  readonly extensionsMode?: string;
  readonly syncEditorPrefs?: boolean;
  readonly workDir?: string;
  readonly extraArgs?: string;
  readonly fingerprintMode?: string;
  readonly fingerprintId?: string;
  readonly inlineFingerprint?: DeviceFingerprintProfile;
  readonly disableTelemetry?: boolean;
  readonly proxy?: ProxyBindingConfig;
  readonly lastPid?: number;
  readonly running: boolean;
  readonly createdAt: number;
  readonly lastLaunchedAt?: number;
  readonly lastExitIp?: string;
  readonly lastExitCountry?: string;
  readonly effectiveProxyLabel?: string;
  readonly activeBridgeAddr?: string;
  readonly localStateReady?: boolean;
  readonly fingerprintLabel?: string;
  readonly fingerprintShort?: string;
  readonly isolationWarnings?: readonly string[];
}

export interface InstancePreflightCheck {
  readonly key: string;
  readonly label: string;
  readonly status: "pass" | "warn" | "block";
  readonly message: string;
  readonly detail?: string;
}

export interface InstancePreflightReport {
  readonly instanceId: string;
  readonly canStart: boolean;
  readonly blockingError?: string;
  readonly effectiveProxyLabel?: string;
  readonly proxyProbe?: ProxyProbeResult;
  readonly checks: readonly InstancePreflightCheck[];
  readonly checkedAt: number;
}

export interface WakeupTask {
  readonly id: string;
  readonly platform: string;
  readonly name: string;
  readonly enabled: boolean;
  readonly mode: "schedule" | "on_reset";
  readonly times?: readonly string[];
  readonly accountIds?: readonly string[];
  readonly model?: string;
  readonly lastRunAt?: number;
  readonly lastStatus?: string;
  readonly lastSummary?: string;
  readonly createdAt: number;
}

export interface WakeupHistoryEntry {
  readonly id: string;
  readonly taskId: string;
  readonly taskName: string;
  readonly platform: string;
  readonly trigger: string;
  readonly total: number;
  readonly succeeded: number;
  readonly failed: number;
  readonly summary: string;
  readonly durationMs: number;
  readonly executedAt: number;
}

export interface ImportPlatformPreview {
  readonly platform: string;
  readonly label: string;
  readonly count: number;
  readonly newCount: number;
  readonly mergeCount: number;
  readonly samples?: readonly string[];
}

export interface ImportSkippedPlatform {
  readonly platform: string;
  readonly count: number;
  readonly reason: string;
}

export interface ImportPreviewResult {
  readonly previewId: string;
  readonly detectedFormat: string;
  readonly sourceLabel: string;
  readonly exportedAt?: string;
  readonly encrypted: boolean;
  readonly needsPassphrase: boolean;
  readonly totalAccounts: number;
  readonly groupCount: number;
  readonly platforms: readonly ImportPlatformPreview[];
  readonly skippedPlatforms?: readonly ImportSkippedPlatform[];
  readonly warnings?: readonly string[];
}

export interface ImportCommitResult {
  readonly importedCount: number;
  readonly updatedCount: number;
  readonly groupCount: number;
  readonly skippedCount: number;
  readonly platforms: readonly string[];
}

export interface ExportRequest {
  readonly mode: "encrypted" | "sanitized";
  readonly platform?: string;
  readonly accountIds?: readonly string[];
  readonly passphrase?: string;
  readonly savePath?: string;
  readonly stripPersonalMeta?: boolean;
}

export interface ExportResult {
  readonly mode: string;
  readonly format: string;
  readonly accountCount: number;
  readonly encrypted: boolean;
  readonly savedPath?: string;
  readonly decryptorPath?: string;
  readonly content?: string;
}

export interface AutoBackupEntry {
  readonly fileName: string;
  readonly filePath: string;
  readonly format: string;
  readonly trigger: string;
  readonly sizeBytes: number;
  readonly accountCount: number;
  readonly createdAt: number;
}
