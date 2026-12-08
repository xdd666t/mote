import type { AutoSwitchGuardTunables, LiveQuotaWindowMeta } from "@mote/ai-sdk";

export interface CodexPayload {
  readonly authMode?: "oauth" | "apikey";
  readonly userId?: string;
  readonly planType?: string;
  readonly accountId?: string;
  readonly organizationId?: string;
  readonly accountName?: string;
  readonly accountStructure?: string;
  readonly subscriptionActiveUntil?: string;
  readonly apiBaseUrl?: string;
  readonly apiModel?: string;
  readonly apiKeyMasked?: string;
  readonly tokenGeneration?: number;
  readonly tokenRevoked?: boolean;
  readonly disabled?: boolean;
  readonly disabledReason?: string;
  readonly deviceRestricted?: boolean;
  readonly deviceRestrictedReason?: string;
}

export interface CodexQuota {
  readonly hourlyPercentage: number;
  readonly hourlyPresent: boolean;
  readonly hourlyResetAt?: number;
  readonly weeklyPercentage: number;
  readonly weeklyPresent: boolean;
  readonly weeklyResetAt?: number;
  readonly codeReviewPercentage?: number;
  readonly codeReviewPresent?: boolean;
  readonly resetCreditsAvailable?: number;
  readonly hourlyLive?: LiveQuotaWindowMeta;
  readonly weeklyLive?: LiveQuotaWindowMeta;
  readonly updatedAt: number;
}

export interface CodexAutoSwitchConfig extends AutoSwitchGuardTunables {
  readonly alertEnabled: boolean;
  readonly autoSwitchEnabled: boolean;
  readonly primaryThreshold: number;
  readonly secondaryThreshold: number;
  readonly scopeMode: "all" | "group" | "selected";
  readonly candidateGroupId?: string;
  readonly candidateAccountIds?: readonly string[];
  readonly restartOnAutoSwitch: boolean;
}

export const CodexSmartRefreshMinCooldownSeconds = 90;

export interface CodexSmartRefreshSettings {
  readonly enabled: boolean;
  readonly drop5hPct: number;
  readonly dropWeeklyPct: number;
  readonly minCooldownSeconds: number;
  readonly maxHourlyRefreshes: number;
}

export const DefaultCodexSmartRefreshSettings: CodexSmartRefreshSettings = {
  enabled: true,
  drop5hPct: 12,
  dropWeeklyPct: 5,
  minCooldownSeconds: 180,
  maxHourlyRefreshes: 10,
};

export interface CodexSettings {
  readonly autoSwitch?: CodexAutoSwitchConfig;
  readonly smartRefresh?: CodexSmartRefreshSettings;
  readonly refreshPlanFilter?: readonly string[];
  readonly syncWsl?: boolean;
  readonly wslConfigDir?: string;
  readonly restartAppOnSwitch?: boolean;
  readonly specifiedAppPath?: string;
  readonly syncOpenCodeOnSwitch?: boolean;
  readonly restartOpenCodeOnSwitch?: boolean;
  readonly syncOpenClawOnSwitch?: boolean;
  readonly syncHermesOnSwitch?: boolean;
}

export type CodexWakeupEngine = "cli" | "api";

export interface CodexCLIStatus {
  readonly available: boolean;
  readonly binaryPath?: string;
  readonly version?: string;
  readonly source?: string;
  readonly message?: string;
  readonly installDir?: string;
  readonly installing?: boolean;
  readonly installPhase?: string;
  readonly targetVersion?: string;
  readonly receivedBytes?: number;
  readonly totalBytes?: number;
  readonly installError?: string;
}

export interface CodexWakeupRecord {
  readonly accountId: string;
  readonly email: string;
  readonly workspaceName?: string;
  readonly engine: CodexWakeupEngine;
  readonly success: boolean;
  readonly httpStatus?: number;
  readonly model: string;
  readonly reasoningEffort: string;
  readonly reply?: string;
  readonly error?: string;
  readonly quotaRefreshError?: string;
  readonly durationMs: number;
}

export interface CodexWakeupBatchResult {
  readonly total: number;
  readonly successCount: number;
  readonly failureCount: number;
  readonly cancelled?: boolean;
  readonly engine: CodexWakeupEngine;
  readonly model: string;
  readonly prompt: string;
  readonly durationMs: number;
  readonly records: readonly CodexWakeupRecord[];
}
