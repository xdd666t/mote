import { useEffect, useRef, useSyncExternalStore } from "react";

export type StateListener = () => void;

/**
 * 极简响应式状态基类：配合 useObserveState / useObserveSelector 实现零冗余重渲染。
 */
export class ObservableStateBase {
  private readonly listeners = new Set<StateListener>();
  private version = 0;

  public subscribe = (listener: StateListener): (() => void) => {
    this.listeners.add(listener);
    return () => {
      this.listeners.delete(listener);
    };
  };

  public getVersion = (): number => this.version;

  protected notify(): void {
    this.version += 1;
    for (const listener of this.listeners) {
      listener();
    }
  }
}

export function useObserveState<T extends ObservableStateBase>(state: T): T {
  useSyncExternalStore(state.subscribe, state.getVersion, state.getVersion);
  return state;
}

export function useScopedViewModel<T extends { dispose?: () => void }>(
  factory: () => T,
): T {
  const ref = useRef<T | null>(null);
  if (ref.current === null) {
    ref.current = factory();
  }
  useEffect(() => {
    const instance = ref.current;
    return () => {
      instance?.dispose?.();
    };
  }, []);
  return ref.current;
}

export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return "0 B";
  const units = ["B", "KB", "MB", "GB"];
  let val = bytes;
  let idx = 0;
  while (val >= 1024 && idx < units.length - 1) {
    val /= 1024;
    idx += 1;
  }
  return `${val >= 100 || idx === 0 ? val.toFixed(0) : val.toFixed(1)} ${units[idx]}`;
}

export function formatCountdown(targetUnixMs: number, nowMs = Date.now()): string {
  if (!targetUnixMs || targetUnixMs <= nowMs) return "已就绪";
  const diffSec = Math.max(0, Math.floor((targetUnixMs - nowMs) / 1000));
  const days = Math.floor(diffSec / 86400);
  const hours = Math.floor((diffSec % 86400) / 3600);
  const mins = Math.floor((diffSec % 3600) / 60);
  const secs = diffSec % 60;
  if (days > 0) return `${days}天 ${hours}时`;
  if (hours > 0) return `${hours}时 ${mins}分`;
  if (mins > 0) return `${mins}分 ${secs}秒`;
  return `${secs}秒`;
}

export function formatTimeShort(unixMs: number): string {
  if (!unixMs) return "--:--:--";
  const d = new Date(unixMs);
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
}

export type LocalFileKind = "image" | "pdf" | "office" | "video" | "audio" | "archive" | "text" | "other";

export interface LocalFileRef {
  readonly token: string;
  readonly path: string;
  readonly name: string;
  readonly ext: string;
  readonly sizeBytes: number;
  readonly mimeType: string;
  readonly streamUrl: string;
  readonly addedAt: number;
  readonly sourceLabel?: string;
}

const IMG_EXTS = new Set(["png", "jpg", "jpeg", "webp", "avif", "heic", "jxl", "bmp", "tif", "tiff", "svg", "gif", "ico", "qoi"]);
const OFFICE_EXTS = new Set(["docx", "doc", "xlsx", "xls", "csv", "pptx", "ppt", "md", "epub", "html", "typ", "rtf"]);
const VIDEO_EXTS = new Set(["mp4", "mkv", "mov", "webm", "avi", "flv", "ts", "m4v", "wmv"]);
const AUDIO_EXTS = new Set(["mp3", "m4a", "wav", "flac", "ogg", "aac", "opus", "wma"]);
const ARCHIVE_EXTS = new Set(["zip", "7z", "rar", "tar", "gz", "tgz", "bz2", "xz", "zst", "iso"]);
const TEXT_EXTS = new Set(["txt", "json", "yaml", "yml", "toml", "xml", "sql", "log", "ini", "env", "js", "ts", "tsx", "go", "py", "css"]);

export function classifyFileExt(extOrName: string): LocalFileKind {
  const clean = extOrName.includes(".")
    ? extOrName.slice(extOrName.lastIndexOf(".") + 1).toLowerCase()
    : extOrName.toLowerCase().replace(/^\./, "");
  if (IMG_EXTS.has(clean)) return "image";
  if (clean === "pdf") return "pdf";
  if (OFFICE_EXTS.has(clean)) return "office";
  if (VIDEO_EXTS.has(clean)) return "video";
  if (AUDIO_EXTS.has(clean)) return "audio";
  if (ARCHIVE_EXTS.has(clean)) return "archive";
  if (TEXT_EXTS.has(clean)) return "text";
  return "other";
}

export interface SmartSniffHit {
  readonly id: string;
  readonly kind: "json" | "jwt" | "cron" | "url_media" | "timestamp" | "color" | "base64" | "path";
  readonly label: string;
  readonly confidence: number;
  readonly preview: string;
  readonly copyValue?: string;
  readonly targetRoute: "media" | "sysgeek" | "doc" | "vision";
  readonly targetSubTab?: string;
}

export function sniffSmartText(rawInput: string): SmartSniffHit[] {
  const text = rawInput.trim();
  if (!text) return [];
  const hits: SmartSniffHit[] = [];

  // 1. 视频/播客链接 (yt-dlp)
  if (/^https?:\/\/(?:www\.|m\.)?(?:youtube\.com|youtu\.be|bilibili\.com|b23\.tv|vimeo\.com|twitter\.com|x\.com|tiktok\.com|douyin\.com|twitch\.tv|soundcloud\.com)\//i.test(text)) {
    hits.push({
      id: "sniff-media-url",
      kind: "url_media",
      label: "流媒体视频链接",
      confidence: 98,
      preview: `可直送 yt-dlp 解析真实格式并离线下载：${text.slice(0, 72)}`,
      targetRoute: "media",
      targetSubTab: "ytdlp",
    });
  }

  // 2. JWT Token
  if (/^[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]*$/.test(text)) {
    try {
      const seg = text.split(".")[1]!;
      const padded = seg.replace(/-/g, "+").replace(/_/g, "/") + "===".slice((seg.length + 3) % 4);
      const bytes = Uint8Array.from(atob(padded), (c) => c.charCodeAt(0));
      const payload = JSON.parse(new TextDecoder().decode(bytes)) as Record<string, unknown>;
      const expStr = typeof payload.exp === "number" ? ` · 过期 ${new Date(payload.exp * 1000).toLocaleString()}` : "";
      const summary = JSON.stringify(payload);
      hits.push({
        id: "sniff-jwt",
        kind: "jwt",
        label: "JWT 令牌",
        confidence: 99,
        preview: `${summary.slice(0, 88)}${summary.length > 88 ? "…" : ""}${expStr}`,
        copyValue: JSON.stringify(payload, null, 2),
        targetRoute: "sysgeek",
        targetSubTab: "devtools:jwt",
      });
    } catch {
      // ignore non-JWT
    }
  }

  // 3. JSON 对象或数组
  if ((text.startsWith("{") && text.endsWith("}")) || (text.startsWith("[") && text.endsWith("]"))) {
    try {
      const parsed = JSON.parse(text);
      const keys = Array.isArray(parsed) ? `数组 (${parsed.length} 项)` : `对象 (${Object.keys(parsed as object).length} 字段)`;
      hits.push({
        id: "sniff-json",
        kind: "json",
        label: "JSON 数据",
        confidence: 96,
        preview: `合法 ${keys}，可直达 JSON 工作台美化/查 JSONPath/生成类型`,
        copyValue: JSON.stringify(parsed, null, 2),
        targetRoute: "sysgeek",
        targetSubTab: "devtools:json",
      });
    } catch {
      if (text.includes(":") && text.length < 200_000) {
        hits.push({
          id: "sniff-json-broken",
          kind: "json",
          label: "疑似残缺 JSON",
          confidence: 78,
          preview: "检测到类 JSON 结构但含语法瑕疵，可直送 jsonrepair 自动修复",
          targetRoute: "sysgeek",
          targetSubTab: "devtools:json",
        });
      }
    }
  }

  // 4. Unix 时间戳 (10位秒 / 13位毫秒)
  if (/^\d{10}$/.test(text) || /^\d{13}$/.test(text)) {
    const ms = text.length === 10 ? Number(text) * 1000 : Number(text);
    const dt = new Date(ms);
    if (dt.getFullYear() >= 1990 && dt.getFullYear() <= 2100) {
      const iso = dt.toLocaleString("zh-CN", { hour12: false });
      hits.push({
        id: "sniff-timestamp",
        kind: "timestamp",
        label: text.length === 10 ? "Unix 秒级时间戳" : "Unix 毫秒时间戳",
        confidence: 94,
        preview: `${iso} (${dt.toISOString()})`,
        copyValue: iso,
        targetRoute: "sysgeek",
        targetSubTab: "devtools:cron",
      });
    }
  }

  // 5. Cron 表达式 (5段/6段)
  if (/^([*\d/,LW?-]+\s+){4,5}[*\d/,LW?-]+$/.test(text) && !text.includes("://")) {
    hits.push({
      id: "sniff-cron",
      kind: "cron",
      label: "Cron 定时表达式",
      confidence: 88,
      preview: `表达式「${text}」，可解析中文语义与未来 10 次触发时间`,
      targetRoute: "sysgeek",
      targetSubTab: "devtools:cron",
    });
  }

  // 6. HEX 色值
  if (/^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$/.test(text)) {
    hits.push({
      id: "sniff-color",
      kind: "color",
      label: "HEX 色彩代码",
      confidence: 95,
      preview: `色值 ${text.toUpperCase()}`,
      copyValue: text.toUpperCase(),
      targetRoute: "sysgeek",
      targetSubTab: "devtools:qr_hash",
    });
  }

  // 7. 本地路径识别
  if (/^[a-zA-Z]:\\[^\n<>|"?*]+$/.test(text)) {
    const kind = classifyFileExt(text);
    const route =
      kind === "image" ? "vision" : kind === "pdf" || kind === "office" ? "doc" : kind === "video" || kind === "audio" ? "media" : "sysgeek";
    hits.push({
      id: "sniff-path",
      kind: "path",
      label: "本机文件路径",
      confidence: 92,
      preview: `已识别为本机${kind === "image" ? "图片" : kind === "pdf" ? "PDF" : kind === "video" || kind === "audio" ? "音视频" : "文件"}路径`,
      targetRoute: route,
    });
  }

  // 8. Base64 纯文本片段
  if (hits.length === 0 && text.length >= 16 && text.length <= 4096 && text.length % 4 === 0 && /^[A-Za-z0-9+/]+=*$/.test(text)) {
    try {
      const bin = atob(text);
      const bytes = Uint8Array.from(bin, (c) => c.charCodeAt(0));
      const decoded = new TextDecoder("utf-8", { fatal: true }).decode(bytes);
      if (/^[\x20-\x7E\r\n\t\u4e00-\u9fff]+$/.test(decoded)) {
        hits.push({
          id: "sniff-base64",
          kind: "base64",
          label: "Base64 编码文本",
          confidence: 86,
          preview: decoded.slice(0, 96),
          copyValue: decoded,
          targetRoute: "sysgeek",
          targetSubTab: "devtools:json",
        });
      }
    } catch {
      // ignore binary base64
    }
  }

  return hits.sort((a, b) => b.confidence - a.confidence);
}
