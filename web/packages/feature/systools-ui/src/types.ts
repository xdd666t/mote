export type TaskbarMonitorStyle = "trio" | "capsule" | "minimal";
export type TaskbarMonitorDock = "left" | "tray-left" | "floating";
export type TaskbarMonitorTheme = "auto" | "light" | "dark";
export type TaskbarSpeedUnit = "bytes" | "bits";

export interface TaskbarMonitorConfig {
  enabled: boolean;
  style: TaskbarMonitorStyle;
  dock: TaskbarMonitorDock;
  theme: TaskbarMonitorTheme;
  unit: TaskbarSpeedUnit;
  adapterName: string;
  offsetX: number;
  floatX: number;
  floatY: number;
  locked: boolean;
  clickThrough: boolean;
  hideOnFullscreen: boolean;
  autoStart: boolean;
}

export interface TaskbarMonitorState {
  config: TaskbarMonitorConfig;
  visible: boolean;
  supported: boolean;
  systemLightTheme: boolean;
  hiddenByFullscreen: boolean;
}

export interface SystemMetricsSample {
  uploadBps: number;
  downloadBps: number;
  cpuPercent: number;
  memPercent: number;
  memUsedMb: number;
  memTotalMb: number;
  adapterName: string;
  timestampMs: number;
}

export interface NetworkAdapterInfo {
  name: string;
  description: string;
  up: boolean;
  physical: boolean;
  speedMbps: number;
}

export interface TaskbarMonitorSnapshot {
  state: TaskbarMonitorState;
  latest: SystemMetricsSample;
  history: SystemMetricsSample[];
  adapters: NetworkAdapterInfo[];
}

export interface ContextMenuStatus {
  supported: boolean;
  registered: boolean;
  pathMatches: boolean;
  currentExePath: string;
  registeredExePath: string;
  scope: string;
  win11Hint: string;
}

export interface LockedHandleInfo {
  handleValue: number;
  objectPath: string;
  accessMask: number;
  canCloseDirectly: boolean;
}

export interface LockingProcessInfo {
  pid: number;
  name: string;
  displayName?: string;
  exePath?: string;
  appType: "application" | "service" | "explorer" | "system" | "console" | string;
  memoryKb?: number;
  handles: LockedHandleInfo[];
  handleCount: number;
  canUnlockWithoutAdmin: boolean;
  requiresAdmin: boolean;
  isCriticalSystem: boolean;
  isExplorer: boolean;
  source: string;
}

export interface UnlockerScanResult {
  targetPath: string;
  exists: boolean;
  isDir: boolean;
  isReadOnly: boolean;
  sizeBytes: number;
  isElevated: boolean;
  hasProtectedLocks: boolean;
  scanDurationMs: number;
  processes: LockingProcessInfo[];
  notice?: string;
}

export interface UnlockerActionResult {
  success: boolean;
  message: string;
  closedHandles: number;
  terminatedPids?: number[];
  remainingLockedPids?: number[];
  needsAdminForResidual: boolean;
  usedElevation: boolean;
  deleted: boolean;
  scheduledRebootDelete: boolean;
  newPath?: string;
  warnings?: string[];
}

export const DEFAULT_TASKBAR_CONFIG: TaskbarMonitorConfig = {
  enabled: false,
  style: "trio",
  dock: "left",
  theme: "auto",
  unit: "bytes",
  adapterName: "",
  offsetX: 10,
  floatX: 0,
  floatY: 0,
  locked: false,
  clickThrough: false,
  hideOnFullscreen: true,
  autoStart: true,
};
