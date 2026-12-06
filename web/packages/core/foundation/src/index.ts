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

export * from "./scopedStore";
