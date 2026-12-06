// 回收站、切号历史、备份导入导出、任务进度与全局快照类型。
import type {
  AIHubSettings,
  AIPlatformId,
  AccountGroup,
  AccountTag,
  OAuthSessionView,
  PlatformClientStatus,
  WakeupTask,
} from "./settings";
import type {
  AntigravityAccountRecord,
  CodexAccountRecord,
  QuotaSummary,
  WorkBuddyAccountRecord,
} from "./accounts";
import type {
  CursorAccountRecord,
  KiroAccountRecord,
  QoderAccountRecord,
  TraeAccountRecord,
} from "./platforms";
import type {
  DeviceFingerprintProfile,
  ManagedInstance,
  ProxyBindingConfig,
  ProxyProfileView,
} from "./instances";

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

