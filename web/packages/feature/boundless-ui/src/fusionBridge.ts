import React from "react";
import {
  classifyFileExt,
  type LocalFileKind,
  type LocalFileRef,
  type SmartSniffRule,
} from "@mote/core-foundation";
import type {
  DropActionSuggestion,
  FeatureCommandEntry,
  FeatureManifest,
  FileKindCounts,
  FileTrayTargetSuggestion,
} from "@mote/core-navigation";

export const BOUNDLESS_PROTOCOL_VERSION = "1.0" as const;

export type BoundlessThemeMode = "system" | "light" | "dark";

export interface BoundlessThemeTokens {
  readonly themeMode: BoundlessThemeMode;
  readonly resolvedDark: boolean;
  readonly accentColor: string;
  readonly fontSize: 14 | 16 | 18;
  readonly uiScale: number;
}

export interface BoundlessCapabilities {
  readonly nativeBackend: boolean;
  readonly fileStream: boolean;
  readonly engineHub: boolean;
}

export interface BoundlessCommandEntry {
  readonly id: string;
  readonly label: string;
  readonly shortLabel?: string;
  readonly description: string;
  readonly category: string;
  readonly keywords: readonly string[];
  readonly targetRoute: string;
  readonly subTab?: string;
}

export interface BoundlessDropRule {
  readonly id: string;
  readonly matchKinds: readonly string[];
  readonly titleTemplate: string;
  readonly subtitle: string;
  readonly subTab?: string;
  readonly engineId?: string;
  readonly badge: string;
  readonly requiresNative?: boolean;
}

export interface BoundlessFileTrayRule {
  readonly matchKinds: readonly string[];
  readonly subTab?: string;
  readonly label: string;
}

export interface BoundlessWorkshopManifest {
  readonly id: string;
  readonly label: string;
  readonly shortLabel: string;
  readonly description: string;
  readonly iconKey: string;
  readonly iconSvg?: string;
  readonly order: number;
  readonly defaultPinned: boolean;
  readonly engineCategory?: string;
  readonly requiresNativeBackend: boolean;
  readonly nativeEnhancedTools?: readonly string[];
  readonly keywords: readonly string[];
  readonly entryPath: string;
  readonly commandEntries?: readonly BoundlessCommandEntry[];
  readonly dropRules?: readonly BoundlessDropRule[];
  readonly fileTrayRules?: readonly BoundlessFileTrayRule[];
  readonly smartSniffPresets?: readonly string[];
}

export interface BoundlessManifest {
  readonly protocolVersion: string;
  readonly moduleId: string;
  readonly moduleName: string;
  readonly version: string;
  readonly capabilities: BoundlessCapabilities;
  readonly runtimeEntryUrl: string;
  readonly workshops: readonly BoundlessWorkshopManifest[];
}

export type BoundlessUpdatePhase =
  | "idle"
  | "checking"
  | "available"
  | "downloading"
  | "verifying"
  | "applying"
  | "failed";

export interface BoundlessUpdateStatus {
  readonly phase: BoundlessUpdatePhase;
  readonly currentVersion?: string;
  readonly latestVersion?: string;
  readonly hasUpdate: boolean;
  readonly canDirectUpgrade: boolean;
  readonly updateSource?: string;
  readonly releaseNotes?: string;
  readonly releaseUrl?: string;
  readonly publishedAt?: string;
  readonly assetSizeBytes?: number;
  readonly skippedVersion?: string;
  readonly progressPercent: number;
  readonly downloadedBytes: number;
  readonly totalBytes: number;
  readonly checkedAt?: number;
  readonly message?: string;
  readonly error?: string;
}

export interface BoundlessStatusSnapshot {
  readonly installed: boolean;
  readonly running: boolean;
  readonly mode: string;
  readonly installId?: string;
  readonly needsInitialPinReset?: boolean;
  readonly sourcePath: string;
  readonly endpointUrl: string;
  readonly sessionToken?: string;
  readonly version: string;
  readonly nativeBackend: boolean;
  readonly enabledWorkshops: readonly string[];
  readonly manifest?: BoundlessManifest | null;
  readonly lastError?: string;
  readonly managedDir: string;
  readonly update: BoundlessUpdateStatus;
}

export interface BoundlessLocalDetection {
  readonly found: boolean;
  readonly sourcePath: string;
  readonly binaryPath: string;
  readonly webDistDir: string;
  readonly kind: string;
}

export interface BoundlessRelayedFile {
  readonly token?: string;
  readonly path?: string;
  readonly name: string;
  readonly ext: string;
  readonly sizeBytes: number;
  readonly mimeType: string;
  readonly streamUrl?: string;
  readonly addedAt?: number;
  readonly sourceLabel?: string;
}

export interface BoundlessRelayPayload {
  readonly id: string;
  readonly targetWorkshopId: string;
  readonly subTab?: string;
  readonly files: readonly BoundlessRelayedFile[];
  readonly textPayload?: string;
  readonly sourceLabel?: string;
}

export type BoundlessHostAction =
  | "pickFile"
  | "pickFiles"
  | "pickDirectory"
  | "saveFileAs"
  | "openPath"
  | "showInFolder"
  | "openExternal"
  | "writeClipboard"
  | "readClipboard";

export type HostToWorkshopMessage =
  | {
      readonly type: "boundless:init";
      readonly protocolVersion: typeof BOUNDLESS_PROTOCOL_VERSION;
      readonly channel: string;
      readonly apiBaseUrl?: string;
      readonly sessionToken?: string;
      readonly nativeBackend: boolean;
      readonly theme: BoundlessThemeTokens;
      readonly active: boolean;
      readonly hostCapabilities: {
        readonly nativeDialogs?: boolean;
        readonly commandPalette?: boolean;
        readonly fileTray?: boolean;
        readonly settingsRoute?: boolean;
        readonly hostToast?: boolean;
      };
      readonly initialRelay?: BoundlessRelayPayload | null;
      readonly highlightEngineId?: string | null;
    }
  | {
      readonly type: "boundless:theme";
      readonly channel: string;
      readonly theme: BoundlessThemeTokens;
    }
  | {
      readonly type: "boundless:visibility";
      readonly channel: string;
      readonly active: boolean;
    }
  | {
      readonly type: "boundless:relay";
      readonly channel: string;
      readonly payload: BoundlessRelayPayload;
    }
  | {
      readonly type: "boundless:navigate-subtab";
      readonly channel: string;
      readonly subTab?: string;
      readonly highlightEngineId?: string | null;
    }
  | {
      readonly type: "boundless:host-response";
      readonly channel: string;
      readonly requestId: string;
      readonly ok: boolean;
      readonly result?: unknown;
      readonly error?: string;
    };

export type WorkshopToHostMessage =
  | { readonly type: "boundless:ready"; readonly channel: string; readonly workshopId: string }
  | {
      readonly type: "boundless:navigate-workshop";
      readonly channel: string;
      readonly workshopId: string;
      readonly subTab?: string;
      readonly highlightEngineId?: string;
    }
  | {
      readonly type: "boundless:relay-files";
      readonly channel: string;
      readonly payload: Omit<BoundlessRelayPayload, "id">;
    }
  | {
      readonly type: "boundless:add-to-file-tray";
      readonly channel: string;
      readonly files: readonly BoundlessRelayedFile[];
      readonly sourceLabel?: string;
    }
  | {
      readonly type: "boundless:toast";
      readonly channel: string;
      readonly message: string;
      readonly tone?: "info" | "success" | "warning" | "error";
    }
  | { readonly type: "boundless:open-command-palette"; readonly channel: string }
  | { readonly type: "boundless:open-settings"; readonly channel: string }
  | { readonly type: "boundless:job-status"; readonly channel: string; readonly activeCount: number }
  | {
      readonly type: "boundless:host-request";
      readonly channel: string;
      readonly requestId: string;
      readonly action: BoundlessHostAction;
      readonly params?: Record<string, unknown>;
    };

export function isWorkshopToHostMessage(data: unknown): data is WorkshopToHostMessage {
  if (!data || typeof data !== "object") return false;
  const c = data as { type?: unknown; channel?: unknown };
  return typeof c.type === "string" && c.type.startsWith("boundless:") && typeof c.channel === "string";
}

export function resolveWorkshopEntryUrl(endpoint: string, entryPath: string, channel: string): string {
  const base = endpoint.trim().replace(/\/+$/, "");
  const url = new URL(entryPath.startsWith("/") ? `${base}${entryPath}` : entryPath, `${base}/`);
  url.searchParams.set("embedded", "1");
  url.searchParams.set("channel", channel);
  return url.toString();
}

const VALID_UPDATE_PHASES = new Set<BoundlessUpdatePhase>([
  "idle",
  "checking",
  "available",
  "downloading",
  "verifying",
  "applying",
  "failed",
]);

function parseUpdateStatus(raw: unknown): BoundlessUpdateStatus {
  const u = raw && typeof raw === "object" ? (raw as Record<string, unknown>) : {};
  const rawPhase = typeof u.phase === "string" ? (u.phase as BoundlessUpdatePhase) : "idle";
  return {
    phase: VALID_UPDATE_PHASES.has(rawPhase) ? rawPhase : "idle",
    currentVersion: typeof u.currentVersion === "string" ? u.currentVersion : undefined,
    latestVersion: typeof u.latestVersion === "string" ? u.latestVersion : undefined,
    hasUpdate: Boolean(u.hasUpdate),
    canDirectUpgrade: Boolean(u.canDirectUpgrade),
    updateSource: typeof u.updateSource === "string" ? u.updateSource : undefined,
    releaseNotes: typeof u.releaseNotes === "string" ? u.releaseNotes : undefined,
    releaseUrl: typeof u.releaseUrl === "string" ? u.releaseUrl : undefined,
    publishedAt: typeof u.publishedAt === "string" ? u.publishedAt : undefined,
    assetSizeBytes: typeof u.assetSizeBytes === "number" ? u.assetSizeBytes : undefined,
    skippedVersion: typeof u.skippedVersion === "string" ? u.skippedVersion : undefined,
    progressPercent: typeof u.progressPercent === "number" ? u.progressPercent : 0,
    downloadedBytes: typeof u.downloadedBytes === "number" ? u.downloadedBytes : 0,
    totalBytes: typeof u.totalBytes === "number" ? u.totalBytes : 0,
    checkedAt: typeof u.checkedAt === "number" ? u.checkedAt : undefined,
    message: typeof u.message === "string" ? u.message : undefined,
    error: typeof u.error === "string" ? u.error : undefined,
  };
}

export function parseBoundlessStatusSnapshot(raw: unknown): BoundlessStatusSnapshot {
  const obj = raw && typeof raw === "object" ? (raw as Record<string, unknown>) : {};
  const manifestCandidate = obj.manifest;
  let manifest: BoundlessManifest | null = null;
  if (
    manifestCandidate &&
    typeof manifestCandidate === "object" &&
    Array.isArray((manifestCandidate as BoundlessManifest).workshops)
  ) {
    manifest = manifestCandidate as BoundlessManifest;
  }
  return {
    installed: Boolean(obj.installed),
    running: Boolean(obj.running),
    mode: typeof obj.mode === "string" ? obj.mode : "uninstalled",
    installId: typeof obj.installId === "string" ? obj.installId : undefined,
    needsInitialPinReset: Boolean(obj.needsInitialPinReset),
    sourcePath: typeof obj.sourcePath === "string" ? obj.sourcePath : "",
    endpointUrl: typeof obj.endpointUrl === "string" ? obj.endpointUrl : "",
    sessionToken: typeof obj.sessionToken === "string" ? obj.sessionToken : undefined,
    version: typeof obj.version === "string" ? obj.version : "",
    nativeBackend: Boolean(obj.nativeBackend),
    enabledWorkshops: Array.isArray(obj.enabledWorkshops)
      ? obj.enabledWorkshops.map(String)
      : [],
    manifest,
    lastError: typeof obj.lastError === "string" ? obj.lastError : undefined,
    managedDir: typeof obj.managedDir === "string" ? obj.managedDir : "",
    update: parseUpdateStatus(obj.update),
  };
}

const ICON_PATHS: Readonly<Record<string, readonly string[]>> = {
  image: [
    "M5 3h14a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2z",
    "M9 9a1.5 1.5 0 1 0 0 .01",
    "M21 15l-5-5L5 21",
  ],
  "file-text": [
    "M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z",
    "M14 2v6h6",
    "M16 13H8",
    "M16 17H8",
    "M10 9H8",
  ],
  film: [
    "M4 4h16a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2z",
    "M7 4v16",
    "M17 4v16",
    "M2 12h20",
    "M2 8h5",
    "M17 8h5",
    "M2 16h5",
    "M17 16h5",
  ],
  terminal: ["M4 17l6-6-6-6", "M12 19h8"],
  cpu: [
    "M6 6h12v12H6z",
    "M9 9h6v6H9z",
    "M9 2v4",
    "M15 2v4",
    "M9 18v4",
    "M15 18v4",
    "M2 9h4",
    "M2 15h4",
    "M18 9h4",
    "M18 15h4",
  ],
  layers: ["M12 2L2 7l10 5 10-5-10-5z", "M2 17l10 5 10-5", "M2 12l10 5 10-5"],
};

export function createBoundlessIconComponent(
  iconKey: string,
): React.ComponentType<{ readonly size?: number; readonly strokeWidth?: number }> {
  const paths = ICON_PATHS[iconKey] ?? ICON_PATHS.layers!;
  const BoundlessIcon: React.FC<{ readonly size?: number; readonly strokeWidth?: number }> = ({
    size = 18,
    strokeWidth = 1.75,
  }) =>
    React.createElement(
      "svg",
      {
        width: size,
        height: size,
        viewBox: "0 0 24 24",
        fill: "none",
        stroke: "currentColor",
        strokeWidth,
        strokeLinecap: "round",
        strokeLinejoin: "round",
        "aria-hidden": true,
      },
      paths.map((d, i) => React.createElement("path", { key: i, d })),
    );
  BoundlessIcon.displayName = `BoundlessIcon(${iconKey})`;
  return BoundlessIcon;
}

function resolveDocAutoSubTab(fileNames: readonly string[]): string {
  const exts = fileNames.map((n) => (n.includes(".") ? n.slice(n.lastIndexOf(".") + 1).toLowerCase() : ""));
  if (exts.some((e) => e === "docx")) return "word-studio";
  if (exts.some((e) => e === "xlsx" || e === "csv")) return "excel-studio";
  if (exts.some((e) => e === "pptx")) return "ppt-studio";
  if (exts.some((e) => e === "pdf")) return "pdf-pages";
  return "image-to-pdf";
}

function buildSniffRulesForWorkshop(ws: BoundlessWorkshopManifest): SmartSniffRule[] {
  const presets = new Set(ws.smartSniffPresets ?? []);
  const rules: SmartSniffRule[] = [];

  if (presets.has("url-media")) {
    rules.push({
      id: `boundless:${ws.id}:url-media`,
      match: (text) =>
        /^https?:\/\/(?:www\.|m\.)?(?:youtube\.com|youtu\.be|bilibili\.com|b23\.tv|vimeo\.com|twitter\.com|x\.com|tiktok\.com|douyin\.com|twitch\.tv|soundcloud\.com)\//i.test(
          text,
        )
          ? {
              id: "sniff-media-url",
              kind: "url_media",
              label: "流媒体视频链接",
              confidence: 98,
              preview: `可直送 yt-dlp 解析真实格式并离线下载：${text.slice(0, 72)}`,
              targetRoute: ws.id,
              targetSubTab: "ytdlp",
            }
          : null,
    });
  }
  if (presets.has("jwt")) {
    rules.push({
      id: `boundless:${ws.id}:jwt`,
      match: (text) => {
        if (!/^[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]*$/.test(text)) return null;
        try {
          const seg = text.split(".")[1]!;
          const padded = seg.replace(/-/g, "+").replace(/_/g, "/") + "===".slice((seg.length + 3) % 4);
          const bytes = Uint8Array.from(atob(padded), (c) => c.charCodeAt(0));
          const payload = JSON.parse(new TextDecoder().decode(bytes)) as Record<string, unknown>;
          const summary = JSON.stringify(payload);
          return {
            id: "sniff-jwt",
            kind: "jwt",
            label: "JWT 令牌",
            confidence: 99,
            preview: `${summary.slice(0, 88)}${summary.length > 88 ? "…" : ""}`,
            copyValue: JSON.stringify(payload, null, 2),
            targetRoute: ws.id,
            targetSubTab: "devtools:jwt",
          };
        } catch {
          return null;
        }
      },
    });
  }
  if (presets.has("json")) {
    rules.push({
      id: `boundless:${ws.id}:json`,
      match: (text) => {
        if (!((text.startsWith("{") && text.endsWith("}")) || (text.startsWith("[") && text.endsWith("]")))) {
          return null;
        }
        try {
          const parsed = JSON.parse(text);
          const keys = Array.isArray(parsed)
            ? `数组 (${parsed.length} 项)`
            : `对象 (${Object.keys(parsed as object).length} 字段)`;
          return {
            id: "sniff-json",
            kind: "json",
            label: "JSON 数据",
            confidence: 96,
            preview: `合法 ${keys}，可直达 JSON 工作台美化/查 JSONPath`,
            copyValue: JSON.stringify(parsed, null, 2),
            targetRoute: ws.id,
            targetSubTab: "devtools:json",
          };
        } catch {
          return null;
        }
      },
    });
  }
  if (presets.has("timestamp")) {
    rules.push({
      id: `boundless:${ws.id}:timestamp`,
      match: (text) => {
        if (!/^\d{10}$/.test(text) && !/^\d{13}$/.test(text)) return null;
        const ms = text.length === 10 ? Number(text) * 1000 : Number(text);
        const dt = new Date(ms);
        if (dt.getFullYear() < 1990 || dt.getFullYear() > 2100) return null;
        const iso = dt.toLocaleString("zh-CN", { hour12: false });
        return {
          id: "sniff-timestamp",
          kind: "timestamp",
          label: text.length === 10 ? "Unix 秒级时间戳" : "Unix 毫秒时间戳",
          confidence: 94,
          preview: `${iso} (${dt.toISOString()})`,
          copyValue: iso,
          targetRoute: ws.id,
          targetSubTab: "devtools:cron",
        };
      },
    });
  }
  if (presets.has("cron")) {
    rules.push({
      id: `boundless:${ws.id}:cron`,
      match: (text) =>
        /^([*\d/,LW?-]+\s+){4,5}[*\d/,LW?-]+$/.test(text) && !text.includes("://")
          ? {
              id: "sniff-cron",
              kind: "cron",
              label: "Cron 定时表达式",
              confidence: 88,
              preview: `表达式「${text}」，可解析中文语义与触发时间`,
              targetRoute: ws.id,
              targetSubTab: "devtools:cron",
            }
          : null,
    });
  }
  const pathMatchers: Array<{ preset: string; test: (k: LocalFileKind) => boolean; fallback?: boolean }> = [
    { preset: "path-image", test: (k) => k === "image" },
    { preset: "path-doc", test: (k) => k === "pdf" || k === "office" },
    { preset: "path-media", test: (k) => k === "video" || k === "audio" },
    {
      preset: "path-other",
      test: (k) => k !== "image" && k !== "pdf" && k !== "office" && k !== "video" && k !== "audio",
      fallback: true,
    },
  ];
  for (const pm of pathMatchers) {
    if (!presets.has(pm.preset)) continue;
    rules.push({
      id: `boundless:${ws.id}:${pm.preset}`,
      fallbackOnly: pm.fallback,
      match: (text) => {
        if (!/^[a-zA-Z]:\\[^\n<>|"?*]+$/.test(text)) return null;
        if (!pm.test(classifyFileExt(text))) return null;
        return {
          id: `sniff-path-${ws.id}`,
          kind: "path",
          label: "本机文件路径",
          confidence: 92,
          preview: "已识别为本机文件路径",
          targetRoute: ws.id,
        };
      },
    });
  }
  return rules;
}

export function buildBoundlessFeatureManifest(
  ws: BoundlessWorkshopManifest,
  opts: {
    readonly nativeBackend: boolean;
    readonly renderPage: () => React.ReactNode;
  },
): FeatureManifest {
  const commandEntries: FeatureCommandEntry[] | undefined = ws.commandEntries?.map((c) => ({
    id: c.id,
    label: c.label,
    shortLabel: c.shortLabel,
    description: c.description,
    category: c.category,
    keywords: c.keywords,
    targetRoute: c.targetRoute || ws.id,
    subTab: c.subTab,
  }));

  return {
    id: ws.id,
    order: 20 + (ws.order ?? 100),
    defaultPinned: false,
    route: {
      id: ws.id,
      label: ws.label,
      shortLabel: ws.shortLabel,
      description: ws.description,
      phaseStatus: "live",
      engineCategory: ws.engineCategory,
      sourceModuleId: "boundless",
      sourceBadge: "无界",
      keywords: [...ws.keywords, "boundless", "无界"],
      pinEligible: true,
      fixedSelectable: false,
      visibleInToolbox: true,
    },
    icon: createBoundlessIconComponent(ws.iconKey),
    renderPage: opts.renderPage,
    commandEntries,
    matchDroppedFiles: (fileNames: readonly string[], counts: FileKindCounts): DropActionSuggestion[] => {
      if (!ws.dropRules?.length) return [];
      const countMap: Record<string, number> = {
        image: counts.image,
        doc: counts.doc,
        media: counts.media,
        archive: counts.archive,
        any: counts.total,
      };
      const out: DropActionSuggestion[] = [];
      for (const rule of ws.dropRules) {
        if (rule.requiresNative && !opts.nativeBackend) continue;
        const matched = rule.matchKinds.reduce((sum, mk) => sum + (countMap[mk] ?? 0), 0);
        if (matched <= 0) continue;
        out.push({
          id: rule.id,
          title: rule.titleTemplate.replace("{count}", String(matched)),
          subtitle: rule.subtitle,
          targetRoute: ws.id,
          subTab: rule.subTab === "auto-doc" ? resolveDocAutoSubTab(fileNames) : rule.subTab,
          engineId: rule.engineId,
          badge: rule.badge,
        });
      }
      return out;
    },
    matchFileTrayTargets: (
      files: readonly LocalFileRef[],
      kinds: ReadonlySet<LocalFileKind>,
    ): FileTrayTargetSuggestion[] => {
      if (ws.requiresNativeBackend && !opts.nativeBackend) return [];
      if (!ws.fileTrayRules?.length) return [];
      const names = files.map((f) => f.name);
      const out: FileTrayTargetSuggestion[] = [];
      for (const rule of ws.fileTrayRules) {
        const matched = rule.matchKinds.some((mk) => mk === "any" || kinds.has(mk as LocalFileKind));
        if (!matched) continue;
        out.push({
          route: ws.id,
          subTab: rule.subTab === "auto-doc" ? resolveDocAutoSubTab(names) : rule.subTab,
          label: rule.label,
        });
      }
      return out;
    },
    smartSniffRules: buildSniffRulesForWorkshop(ws),
  };
}
