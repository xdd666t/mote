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

export type EngineCategory = "all" | "ai" | "vision" | "doc" | "media" | "system";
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

export interface EngineHubSnapshot {
  readonly platformKey: string;
  readonly enginesDir: string;
  readonly totalDiskBytes: number;
  readonly readyCount: number;
  readonly totalCount: number;
  readonly engines: readonly EngineStatusSnapshot[];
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

export interface ProxyConfig {
  readonly engineMode: "builtin_gateway" | "cliproxyapi";
  readonly host: string;
  readonly port: number;
  readonly localApiKey: string;
  readonly routingStrategy: "priority" | "round_robin" | "quota_drain";
  readonly failoverOn429: boolean;
  readonly cooldownSeconds: number;
  readonly autoStart: boolean;
}

export interface AccountEntry {
  readonly id: string;
  readonly name: string;
  readonly provider: string;
  readonly authMode: "api_key" | "oauth_cli";
  readonly baseUrl: string;
  readonly apiKeyMasked: string;
  readonly models: readonly string[];
  readonly enabled: boolean;
  readonly priority: number;
  readonly quotaWindow5h: number;
  readonly quotaWeekly: number;
  readonly reset5hAt: number;
  readonly resetWeeklyAt: number;
  readonly status: "ready" | "cooldown" | "exhausted" | "disabled" | "error";
  readonly cooldownUntil: number;
  readonly requestCount: number;
  readonly failoverCount: number;
  readonly lastError: string;
  readonly updatedAt: number;
}

export interface CLIProfile {
  readonly id: string;
  readonly target: "claude" | "codex" | "gemini" | "opencode";
  readonly name: string;
  readonly mode: "direct" | "mote_proxy";
  readonly baseUrl: string;
  readonly model: string;
  readonly apiKeyMasked: string;
  readonly updatedAt: number;
}

export interface CLITargetStatus {
  readonly target: "claude" | "codex" | "gemini" | "opencode";
  readonly displayName: string;
  readonly configPath: string;
  readonly configExists: boolean;
  readonly activeProfileId: string;
  readonly currentBaseUrl: string;
  readonly currentModel: string;
  readonly usingMoteProxy: boolean;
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

export interface ProxyRequestLog {
  readonly id: string;
  readonly timestamp: number;
  readonly method: string;
  readonly path: string;
  readonly model: string;
  readonly accountId: string;
  readonly accountName: string;
  readonly provider: string;
  readonly statusCode: number;
  readonly latencyMs: number;
  readonly failoverFrom?: string;
  readonly errorSummary?: string;
}

export interface ProxyRuntimeStatus {
  readonly running: boolean;
  readonly activeEngineMode: "builtin_gateway" | "cliproxyapi";
  readonly endpointUrl: string;
  readonly cliProxyInstalled: boolean;
  readonly cliProxyBinaryPath: string;
  readonly pid: number;
  readonly startedAt: number;
  readonly totalRequests: number;
  readonly totalFailovers: number;
  readonly readyAccountCount: number;
  readonly cooldownAccountCount: number;
  readonly lastError?: string;
}

export interface AIHubSnapshot {
  readonly config: ProxyConfig;
  readonly proxyStatus: ProxyRuntimeStatus;
  readonly accounts: readonly AccountEntry[];
  readonly cliTargets: readonly CLITargetStatus[];
  readonly profiles: readonly CLIProfile[];
  readonly mcpServers: readonly MCPServerSpec[];
  readonly snapshots: readonly ConfigSnapshotRecord[];
  readonly requestLogs: readonly ProxyRequestLog[];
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
