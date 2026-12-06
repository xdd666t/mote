// AIHub 核心配置、风控策略、刷新调度与客户端状态类型。
import {
  DefaultAntigravitySmartRefreshSettings,
  type AntigravitySmartRefreshSettings,
} from "./usage";
import {
  DefaultPercentAutoSwitchConfig,
  type PercentAutoSwitchConfig,
  type QoderAutoCheckinSettings,
  type TraeAutoCheckinSettings,
} from "./platforms";

export { DefaultAntigravitySmartRefreshSettings, type AntigravitySmartRefreshSettings };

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
