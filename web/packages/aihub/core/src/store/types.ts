import type {
  AIHubSnapshot,
  AIPlatformId,
  AIPlatformScope,
  AntigravitySmartRefreshSettings,
  AutoBackupSettings,
  AutoGuardSettings,
  CodexAccountRecord,
  ManagedInstanceForm,
  QoderAutoCheckinSettings,
  QuotaRefreshCustomProfile,
  QuotaRefreshStrategySettings,
  TraeAutoCheckinSettings,
  WorkBuddyAutoCheckinSettings,
} from "../types";

export type AIHubViewMode = "compact" | "list" | "grid";
export type PlatformSubTab = "accounts" | "instances" | "automation";
export type AIHubSortBy = "manual" | "quota_desc" | "quota_asc" | "reset_asc" | "recent";
export type AIHubHealthFilter = "healthy" | "low" | "abnormal" | "reauth" | "expiring";
export type ImportWizardTab = "file" | "local" | "oauth" | "token";
export type ExportMode = "cockpit_json" | "mote_json" | "encrypted" | "sanitized";
export type CheckinPlatformId = "workbuddy" | "trae" | "qoder";

export type { ManagedInstanceForm };

export const AIHubTabScopes: readonly AIPlatformScope[] = [
  "all",
  "codex",
  "antigravity",
  "workbuddy",
  "trae",
  "qoder",
  "kiro",
  "cursor",
];

export const AIHubPlatformIds: readonly AIPlatformId[] = [
  "codex",
  "antigravity",
  "workbuddy",
  "trae",
  "qoder",
  "kiro",
  "cursor",
];

export interface CodexAPIKeyForm {
  readonly id?: string;
  readonly name: string;
  readonly apiKey: string;
  readonly baseUrl: string;
  readonly model: string;
  readonly notes: string;
}

export interface SettingsUpdatePatch {
  readonly activeRefreshMinutes?: number;
  readonly autoRefreshMinutes?: number;
  readonly codexRefreshPlanFilter?: readonly string[];
  readonly restartOnSwitch?: boolean;
  readonly privacyMode?: boolean;
  readonly customClientPaths?: Record<string, string>;
  readonly codexSyncWsl?: boolean;
  readonly codexWslConfigDir?: string;
  readonly codexRestartAppOnSwitch?: boolean;
  readonly codexSpecifiedAppPath?: string;
  readonly antigravitySyncIde?: boolean;
  readonly antigravitySyncCli?: boolean;
  readonly antigravityStrictCliMode?: boolean;
  readonly antigravitySmartRefresh?: AntigravitySmartRefreshSettings;
  readonly liveQuotaProjectionEnabled?: boolean;
  readonly quotaRefreshStrategy?: QuotaRefreshStrategySettings;
  readonly quotaRefreshCustomProfile?: QuotaRefreshCustomProfile;
  readonly workbuddyAutoCheckin?: WorkBuddyAutoCheckinSettings;
  readonly traeAutoCheckin?: TraeAutoCheckinSettings;
  readonly qoderAutoCheckin?: QoderAutoCheckinSettings;
  readonly autoBackup?: AutoBackupSettings;
  readonly autoGuard?: AutoGuardSettings;
  readonly wakeupRiskAccepted?: boolean;
}

export interface SwitchAccountCallOptions {
  readonly restartClient?: boolean;
  readonly target?: string;
  readonly workDir?: string;
  readonly instanceId?: string;
  readonly trigger?: string;
}

export interface WakeupTaskForm {
  readonly id?: string;
  readonly platform: AIPlatformId;
  readonly name: string;
  readonly enabled: boolean;
  readonly mode: "schedule" | "on_reset";
  readonly times?: readonly string[];
  readonly accountIds?: readonly string[];
  readonly model?: string;
}

export interface PreviewImportParams {
  readonly filePaths?: string[];
  readonly rawText?: string;
  readonly fileName?: string;
  readonly fileBytesBase64?: string;
  readonly platformHint?: string;
  readonly passphrase?: string;
}

export interface CommitImportParams {
  readonly previewId: string;
  readonly platforms?: AIPlatformId[];
  readonly importGroups?: boolean;
  readonly refreshAfter?: boolean;
}

export interface ExportDataParams {
  readonly mode: ExportMode;
  readonly platform?: AIPlatformScope;
  readonly accountIds?: readonly string[];
  readonly passphrase?: string;
  readonly savePath?: string;
  readonly stripPersonalMeta?: boolean;
}

export interface AIHubConfigPreset {
  readonly id: string;
  readonly name: string;
  readonly sortBy: AIHubSortBy;
  readonly currentFirst: boolean;
  readonly groupFilters: readonly string[];
  readonly tierFilters: readonly string[];
  readonly healthFilters: readonly AIHubHealthFilter[];
  readonly tagFilters: readonly string[];
}

export interface AIHubTabFilterState {
  readonly sortBy: AIHubSortBy;
  readonly searchQuery: string;
  readonly groupFilters: readonly string[];
  readonly tierFilters: readonly string[];
  readonly healthFilters: readonly AIHubHealthFilter[];
  readonly tagFilters: readonly string[];
  readonly activePresetId?: string;
  readonly presets?: readonly AIHubConfigPreset[];
}

export interface MetaEditTarget {
  readonly platform: AIPlatformId;
  readonly id: string;
  readonly label: string;
  readonly notes: string;
  readonly tags: readonly string[];
  readonly groupId: string;
  readonly codexApiKeyRecord?: CodexAccountRecord;
}

export interface DeleteConfirmTarget {
  readonly platform: AIPlatformId;
  readonly ids: readonly string[];
  readonly label: string;
}

export interface AccountDetailTarget {
  readonly platform: AIPlatformId;
  readonly id: string;
  readonly section?: "all" | "models";
}

export interface LaunchDialogTarget {
  readonly platform: AIPlatformId;
  readonly accountId: string;
  readonly accountLabel: string;
}

export interface BackupDialogOptions {
  readonly initialTab?: "export" | "backups";
  readonly initialMode?: ExportMode;
  readonly platform?: AIPlatformScope;
  readonly accountIds?: readonly string[];
  readonly singleAccountLabel?: string;
}

export function sameStringArray(a: readonly string[], b: readonly string[]): boolean {
  if (a.length !== b.length) return false;
  for (let i = 0; i < a.length; i++) {
    if (a[i] !== b[i]) return false;
  }
  return true;
}

export function samePresets(
  a: readonly AIHubConfigPreset[] | undefined,
  b: readonly AIHubConfigPreset[] | undefined,
): boolean {
  const la = a ?? [];
  const lb = b ?? [];
  if (la.length !== lb.length) return false;
  for (let i = 0; i < la.length; i++) {
    const x = la[i]!;
    const y = lb[i]!;
    if (
      x.id !== y.id ||
      x.name !== y.name ||
      x.sortBy !== y.sortBy ||
      x.currentFirst !== y.currentFirst ||
      !sameStringArray(x.groupFilters, y.groupFilters) ||
      !sameStringArray(x.tierFilters, y.tierFilters) ||
      !sameStringArray(x.healthFilters, y.healthFilters) ||
      !sameStringArray(x.tagFilters, y.tagFilters)
    ) {
      return false;
    }
  }
  return true;
}

export function parseHiddenPlatforms(raw: string | undefined): AIPlatformId[] {
  if (!raw || !raw.trim()) return [];
  try {
    const parsed = JSON.parse(raw) as unknown;
    if (!Array.isArray(parsed)) return [];
    const allowed = new Set<string>(AIHubPlatformIds);
    const seen = new Set<AIPlatformId>();
    const out: AIPlatformId[] = [];
    for (const item of parsed) {
      if (typeof item === "string" && allowed.has(item)) {
        const pid = item as AIPlatformId;
        if (!seen.has(pid)) {
          seen.add(pid);
          out.push(pid);
        }
      }
    }
    return out;
  } catch {
    return [];
  }
}

export function serializeHiddenPlatforms(hidden: readonly AIPlatformId[]): string {
  const allowed = new Set<string>(AIHubPlatformIds);
  const seen = new Set<AIPlatformId>();
  const normalized: AIPlatformId[] = [];
  for (const id of hidden) {
    if (allowed.has(id) && !seen.has(id)) {
      seen.add(id);
      normalized.push(id);
    }
  }
  return normalized.length === 0 ? "" : JSON.stringify(normalized);
}

export function createDefaultTabFilterState(): AIHubTabFilterState {
  return {
    sortBy: "manual",
    searchQuery: "",
    groupFilters: [],
    tierFilters: [],
    healthFilters: [],
    tagFilters: [],
    activePresetId: "",
    presets: [],
  };
}

function dedupeStrings(items: readonly string[]): string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const raw of items) {
    const t = raw.trim();
    if (!t || seen.has(t)) continue;
    seen.add(t);
    out.push(t);
  }
  return out;
}

function normalizeStringList(arrayVal: unknown, legacySingle: unknown): string[] {
  if (Array.isArray(arrayVal)) {
    return dedupeStrings(arrayVal.filter((v): v is string => typeof v === "string"));
  }
  if (typeof legacySingle === "string" && legacySingle.trim()) {
    return [legacySingle.trim()];
  }
  return [];
}

function normalizeHealthList(
  scope: AIPlatformScope,
  arrayVal: unknown,
  legacySingle: unknown,
): AIHubHealthFilter[] {
  const candidates: string[] = [];
  if (Array.isArray(arrayVal)) {
    for (const v of arrayVal) {
      if (typeof v === "string") candidates.push(v);
    }
  } else if (typeof legacySingle === "string" && legacySingle && legacySingle !== "all") {
    candidates.push(legacySingle);
  }
  const seen = new Set<AIHubHealthFilter>();
  const out: AIHubHealthFilter[] = [];
  for (const h of candidates) {
    if (h !== "healthy" && h !== "low" && h !== "abnormal" && h !== "reauth" && h !== "expiring")
      continue;
    if (h === "expiring" && scope !== "all" && scope !== "workbuddy") continue;
    if (seen.has(h)) continue;
    seen.add(h);
    out.push(h);
  }
  return out;
}

function normalizeSortBy(raw: unknown): AIHubSortBy {
  return raw === "manual" ||
    raw === "quota_desc" ||
    raw === "quota_asc" ||
    raw === "reset_asc" ||
    raw === "recent"
    ? raw
    : "manual";
}

function normalizePresets(scope: AIPlatformScope, raw: unknown): AIHubConfigPreset[] {
  if (!Array.isArray(raw)) return [];
  const seen = new Set<string>();
  const out: AIHubConfigPreset[] = [];
  for (const item of raw) {
    if (!item || typeof item !== "object") continue;
    const rec = item as Record<string, unknown>;
    const id = typeof rec.id === "string" ? rec.id.trim() : "";
    const name = typeof rec.name === "string" ? rec.name.trim() : "";
    if (!id || !name || seen.has(id)) continue;
    seen.add(id);
    out.push({
      id,
      name,
      sortBy: normalizeSortBy(rec.sortBy),
      currentFirst: typeof rec.currentFirst === "boolean" ? rec.currentFirst : true,
      groupFilters: normalizeStringList(rec.groupFilters, undefined),
      tierFilters: normalizeStringList(rec.tierFilters, undefined),
      healthFilters: normalizeHealthList(scope, rec.healthFilters, undefined),
      tagFilters: normalizeStringList(rec.tagFilters, undefined),
    });
  }
  return out;
}

export function sanitizeTabFilterState(
  scope: AIPlatformScope,
  raw: Record<string, unknown>,
): AIHubTabFilterState {
  const sortBy = normalizeSortBy(raw.sortBy);
  const presets = normalizePresets(scope, raw.presets);
  const rawActiveId = typeof raw.activePresetId === "string" ? raw.activePresetId.trim() : "";
  const activePresetId =
    rawActiveId && presets.some((p) => p.id === rawActiveId) ? rawActiveId : "";

  return {
    sortBy,
    searchQuery: typeof raw.searchQuery === "string" ? raw.searchQuery : "",
    groupFilters: normalizeStringList(raw.groupFilters, raw.groupFilter),
    tierFilters: normalizeStringList(raw.tierFilters, raw.tierFilter),
    healthFilters: normalizeHealthList(scope, raw.healthFilters, raw.healthFilter),
    tagFilters: normalizeStringList(raw.tagFilters, raw.tagFilter),
    activePresetId,
    presets,
  };
}

export function isDefaultTabFilterState(s: AIHubTabFilterState): boolean {
  return (
    s.sortBy === "manual" &&
    s.searchQuery === "" &&
    s.groupFilters.length === 0 &&
    s.tierFilters.length === 0 &&
    s.healthFilters.length === 0 &&
    s.tagFilters.length === 0 &&
    !s.activePresetId &&
    (s.presets?.length ?? 0) === 0
  );
}

export function serializeTabFilterState(s: AIHubTabFilterState): string {
  return isDefaultTabFilterState(s) ? "" : JSON.stringify(s);
}

export function parseTabFilterState(scope: AIPlatformScope, raw: string): AIHubTabFilterState {
  if (!raw) return createDefaultTabFilterState();
  try {
    const parsed = JSON.parse(raw) as unknown;
    if (!parsed || typeof parsed !== "object") return createDefaultTabFilterState();
    return sanitizeTabFilterState(scope, parsed as Record<string, unknown>);
  } catch {
    return createDefaultTabFilterState();
  }
}

export function resolveMetaEditTarget(
  snap: AIHubSnapshot | null,
  platform: AIPlatformId,
  id: string,
): MetaEditTarget | null {
  if (!snap) return null;
  if (platform === "codex") {
    const acc = snap.codexAccounts.find((a) => a.id === id);
    if (!acc) return null;
    return {
      platform,
      id: acc.id,
      label: acc.displayName || acc.email,
      notes: acc.notes ?? "",
      tags: acc.tags ?? [],
      groupId: acc.groupId ?? "",
      codexApiKeyRecord: acc.authMode === "apikey" ? acc : undefined,
    };
  }
  const pick = (
    acc:
      | {
          readonly id: string;
          readonly notes?: string;
          readonly tags?: readonly string[];
          readonly groupId?: string;
        }
      | undefined,
    label: string,
  ): MetaEditTarget | null =>
    acc
      ? {
          platform,
          id: acc.id,
          label,
          notes: acc.notes ?? "",
          tags: acc.tags ?? [],
          groupId: acc.groupId ?? "",
        }
      : null;
  if (platform === "antigravity") {
    const acc = snap.antigravityAccounts.find((a) => a.id === id);
    return pick(acc, acc?.email || acc?.displayName || id);
  }
  if (platform === "workbuddy") {
    const acc = snap.workBuddyAccounts.find((a) => a.id === id);
    return pick(acc, acc?.nickname || acc?.email || acc?.uid || id);
  }
  if (platform === "trae") {
    const acc = (snap.traeAccounts ?? []).find((a) => a.id === id);
    return pick(acc, acc?.nickname || acc?.email || acc?.userId || id);
  }
  if (platform === "qoder") {
    const acc = (snap.qoderAccounts ?? []).find((a) => a.id === id);
    return pick(acc, acc?.displayName || acc?.email || acc?.userId || id);
  }
  if (platform === "kiro") {
    const acc = (snap.kiroAccounts ?? []).find((a) => a.id === id);
    return pick(acc, acc?.email || acc?.userId || id);
  }
  const acc = (snap.cursorAccounts ?? []).find((a) => a.id === id);
  return pick(acc, acc?.email || acc?.name || acc?.authId || id);
}
