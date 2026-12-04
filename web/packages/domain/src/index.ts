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

// ===== AI 额度看板与账号配置切换（零反代） =====

export type AITargetKind = "claude" | "codex" | "gemini" | "antigravity" | "opencode" | "api";
export type QuotaDisplayMode = "window" | "balance" | "both";

export interface AccountProfile {
  readonly id: string;
  readonly name: string;
  readonly target: AITargetKind;
  readonly provider: string;
  readonly planLabel: string;
  readonly baseUrl: string;
  readonly model: string;
  readonly apiKeyMasked: string;
  readonly rawSnapshotPath?: string;
  readonly priority: number;
  readonly quotaMode: QuotaDisplayMode;
  readonly quota5hPct: number;
  readonly quotaWeeklyPct: number;
  readonly reset5hAt: number;
  readonly resetWeeklyAt: number;
  readonly balanceAmount: number;
  readonly balanceCurrency: "USD" | "CNY";
  readonly balanceTotal: number;
  readonly lastProbedAt: number;
  readonly probeStatus: "idle" | "ok" | "error";
  readonly probeMessage?: string;
  readonly notes?: string;
  readonly updatedAt: number;
}

export interface CLITargetStatus {
  readonly target: "claude" | "codex" | "gemini" | "opencode";
  readonly displayName: string;
  readonly configPath: string;
  readonly configExists: boolean;
  readonly activeAccountId: string;
  readonly activeName: string;
  readonly currentBaseUrl: string;
  readonly currentModel: string;
  readonly mcpCount: number;
}

export interface MCPServerSpec {
  readonly id: string;
  readonly name: string;
  readonly command: string;
  readonly args: readonly string[];
  readonly targets: readonly string[];
  readonly enabled: boolean;
}

export interface ConfigSnapshotRecord {
  readonly id: string;
  readonly target: string;
  readonly filePath: string;
  readonly backupPath: string;
  readonly reason: string;
  readonly byteSize: number;
  readonly createdAt: number;
}

export interface QuotaSummary {
  readonly totalAccounts: number;
  readonly healthyAccounts: number;
  readonly lowQuotaAccounts: number;
  readonly avgWindow5hPct: number;
  readonly totalBalanceUsd: number;
  readonly totalBalanceCny: number;
  readonly detectedCliCount: number;
}

export interface AIHubSnapshot {
  readonly summary: QuotaSummary;
  readonly accounts: readonly AccountProfile[];
  readonly cliTargets: readonly CLITargetStatus[];
  readonly mcpServers: readonly MCPServerSpec[];
  readonly snapshots: readonly ConfigSnapshotRecord[];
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
