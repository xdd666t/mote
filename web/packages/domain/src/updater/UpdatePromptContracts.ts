// 纯无头更新状态契约与静默策略（严禁导入 react / react-dom / fe-smart-dialog）。

export type UpdaterPhase =
  | "Idle"
  | "Checking"
  | "Downloading"
  | "Ready"
  | "Installing"
  | "Failed"
  | "Unsupported";

export interface UpdaterStatus {
  readonly currentVersion: string;
  readonly latestVersion: string;
  readonly hasUpdate: boolean;
  readonly readyToInstall: boolean;
  readonly forceUpdate: boolean;
  readonly updateEnabled: boolean;
  readonly skippedVersion?: string;
  readonly phase: UpdaterPhase;
  readonly progress: number;
  readonly progressPercent: number;
  readonly downloadedBytes: number;
  readonly totalBytes?: number;
  readonly message: string;
  readonly unsignedDesktop: boolean;
  readonly releaseNotes: string;
}

export interface UpdaterPromptInfo {
  readonly currentVersion?: string;
  readonly latestVersion?: string;
  readonly hasUpdate?: boolean;
  readonly readyToInstall?: boolean;
  readonly forceUpdate?: boolean;
  readonly updateEnabled?: boolean;
  readonly skippedVersion?: string;
  readonly phase?: string;
  readonly progressPercent?: number;
  readonly downloadedBytes?: number;
  readonly totalBytes?: number;
  readonly message?: string;
  readonly releaseNotes?: string;
}

export interface UpdatePromptCallbacks {
  readonly onClose?: () => void;
  readonly onRetry?: () => void;
  readonly onSkipVersion?: (version: string) => void;
}

export interface UpdatePromptDialogOptions {
  readonly primaryLabel?: string;
  readonly width?: number | string;
}

export type UpdaterPromptDialogPresenter = (
  info: UpdaterPromptInfo,
  onInstall: () => void,
  callbacks?: UpdatePromptCallbacks,
  options?: UpdatePromptDialogOptions,
) => void;

export interface UpdaterPromptSession {
  readonly openOrUpdatePrompt: (info: UpdaterPromptInfo) => void;
  readonly checkOnStartup: (isCancelled?: () => boolean) => Promise<void>;
  readonly checkOnForeground: (isCancelled?: () => boolean, reason?: string) => Promise<void>;
  readonly attachForegroundListeners: (
    isCancelled?: () => boolean,
    shouldAutoCheck?: () => boolean,
  ) => () => void;
  readonly dispose: () => void;
}

const VALID_PHASES = new Set<string>([
  "Idle",
  "Checking",
  "Downloading",
  "Ready",
  "Installing",
  "Failed",
  "Unsupported",
]);

export function normalizeUpdaterStatus(raw: unknown): UpdaterStatus {
  const obj = (raw && typeof raw === "object" ? raw : {}) as Partial<UpdaterStatus>;
  const phase = typeof obj.phase === "string" && VALID_PHASES.has(obj.phase) ? (obj.phase as UpdaterPhase) : "Idle";
  const progress = typeof obj.progress === "number" && Number.isFinite(obj.progress) ? obj.progress : 0;
  const progressPercent =
    typeof obj.progressPercent === "number" && Number.isFinite(obj.progressPercent)
      ? Math.max(0, Math.min(100, Math.round(obj.progressPercent)))
      : Math.max(0, Math.min(100, Math.round(progress * 100)));
  return {
    currentVersion: typeof obj.currentVersion === "string" ? obj.currentVersion : "0.1.0",
    latestVersion: typeof obj.latestVersion === "string" ? obj.latestVersion : "0.1.0",
    hasUpdate: Boolean(obj.hasUpdate),
    readyToInstall: Boolean(obj.readyToInstall),
    forceUpdate: Boolean(obj.forceUpdate),
    updateEnabled: Boolean(obj.updateEnabled),
    skippedVersion: typeof obj.skippedVersion === "string" ? obj.skippedVersion : "",
    phase,
    progress,
    progressPercent,
    downloadedBytes: typeof obj.downloadedBytes === "number" ? obj.downloadedBytes : 0,
    totalBytes: typeof obj.totalBytes === "number" ? obj.totalBytes : 0,
    message: typeof obj.message === "string" ? obj.message : "",
    unsignedDesktop: obj.unsignedDesktop !== false,
    releaseNotes: typeof obj.releaseNotes === "string" ? obj.releaseNotes : "",
  };
}

const SNOOZE_STORAGE_KEY = "mote.updater.snoozed_versions";
const SNOOZE_TTL_MS = 24 * 60 * 60 * 1000;
const memorySnoozeMap = new Map<string, number>();

function readSnoozeRecord(): Record<string, number> {
  const result: Record<string, number> = {};
  for (const [ver, ts] of memorySnoozeMap.entries()) {
    result[ver] = ts;
  }
  if (typeof localStorage === "undefined") {
    return result;
  }
  try {
    const raw = localStorage.getItem(SNOOZE_STORAGE_KEY);
    if (!raw) return result;
    const parsed = JSON.parse(raw) as Record<string, unknown>;
    if (parsed && typeof parsed === "object") {
      for (const [k, v] of Object.entries(parsed)) {
        if (typeof v === "number" && Number.isFinite(v)) {
          result[k] = v;
        }
      }
    }
  } catch {
    // 忽略受限环境 localStorage 异常
  }
  return result;
}

function writeSnoozeRecord(record: Record<string, number>): void {
  if (typeof localStorage === "undefined") return;
  try {
    localStorage.setItem(SNOOZE_STORAGE_KEY, JSON.stringify(record));
  } catch {
    // 忽略存储写入异常
  }
}

export function snoozeUpdaterVersion(version: string, nowMs = Date.now()): void {
  const clean = version.trim().replace(/^v/i, "");
  if (!clean) return;
  const expiresAt = nowMs + SNOOZE_TTL_MS;
  memorySnoozeMap.set(clean, expiresAt);
  const rec = readSnoozeRecord();
  rec[clean] = expiresAt;
  writeSnoozeRecord(rec);
}

export function isUpdaterVersionSnoozed(version: string, nowMs = Date.now()): boolean {
  const clean = version.trim().replace(/^v/i, "");
  if (!clean) return false;
  const rec = readSnoozeRecord();
  const expiresAt = rec[clean];
  if (typeof expiresAt !== "number") return false;
  if (expiresAt <= nowMs) {
    memorySnoozeMap.delete(clean);
    delete rec[clean];
    writeSnoozeRecord(rec);
    return false;
  }
  return true;
}

export function clearSnoozedUpdaterVersions(): void {
  memorySnoozeMap.clear();
  if (typeof localStorage !== "undefined") {
    try {
      localStorage.removeItem(SNOOZE_STORAGE_KEY);
    } catch {
      // 忽略异常
    }
  }
}
