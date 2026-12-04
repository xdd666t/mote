import React, { createContext, useContext } from "react";
import type { LocalFileRef } from "@mote/core-foundation";

export const MainRouteIds = {
  hub: "hub",
  aihub: "aihub",
  vision: "vision",
  doc: "doc",
  media: "media",
  sysgeek: "sysgeek",
  engines: "engines",
  settings: "settings",
} as const;

export type MainRouteId = (typeof MainRouteIds)[keyof typeof MainRouteIds];

export interface RouteMeta {
  readonly id: MainRouteId;
  readonly label: string;
  readonly shortLabel: string;
  readonly description: string;
  readonly phaseStatus: "live" | "roadmap";
  readonly engineCategory?: string;
  readonly keywords: readonly string[];
}

export const MoteRoutes: readonly RouteMeta[] = [
  {
    id: MainRouteIds.hub,
    label: "工作台",
    shortLabel: "工作台",
    description: "万能文件投递台与系统运行总览",
    phaseStatus: "live",
    keywords: ["home", "hub", "drop", "工作台", "投递"],
  },
  {
    id: MainRouteIds.aihub,
    label: "AI 额度与切换",
    shortLabel: "AI 额度",
    description: "5h/周窗口实时余量看板、余额探针与 Claude/Codex/Gemini 配置一键秒切",
    phaseStatus: "live",
    keywords: ["ai", "quota", "claude", "codex", "gemini", "antigravity", "mcp", "额度", "切号", "配置"],
  },
  {
    id: MainRouteIds.vision,
    label: "视觉 AI 工坊",
    shortLabel: "视觉 AI",
    description: "实时卷帘画质对比、批量压图转码、GPU 4× 超分与 EXIF 隐私抹除",
    phaseStatus: "live",
    engineCategory: "vision",
    keywords: ["image", "picture", "upscale", "exif", "图片", "超分", "压缩"],
  },
  {
    id: MainRouteIds.doc,
    label: "文档 PDF 工坊",
    shortLabel: "文档 PDF",
    description: "纯 Go 合并拆分加密水印、离线高精度 OCR、格式互转与 Office 脱敏",
    phaseStatus: "live",
    engineCategory: "doc",
    keywords: ["pdf", "office", "word", "excel", "ocr", "pandoc", "typst", "文档"],
  },
  {
    id: MainRouteIds.media,
    label: "音视频转写",
    shortLabel: "音视频",
    description: "FFmpeg 无损快剪与调色板 GIF、yt-dlp 本地下载与离线语音转写",
    phaseStatus: "live",
    engineCategory: "media",
    keywords: ["video", "audio", "ffmpeg", "yt-dlp", "whisper", "asr", "视频", "字幕", "转写"],
  },
  {
    id: MainRouteIds.sysgeek,
    label: "系统与极客",
    shortLabel: "系统极客",
    description: "端口进程透视、Hosts 秒切、PATH 诊断、age 加密、扫码快传与极客工具",
    phaseStatus: "live",
    engineCategory: "system",
    keywords: ["hosts", "port", "age", "rename", "dedup", "lan", "json", "jwt", "cron", "系统", "极客", "加密"],
  },
  {
    id: MainRouteIds.engines,
    label: "引擎中心",
    shortLabel: "引擎中心",
    description: "SHA-256 校验按需拉取顶级开源原生引擎，自动复用本机已装工具",
    phaseStatus: "live",
    keywords: ["engine", "sidecar", "ffmpeg", "cliproxyapi", "download", "引擎", "下载"],
  },
  {
    id: MainRouteIds.settings,
    label: "设置",
    shortLabel: "设置",
    description: "冷浅灰/冷夜外观、360° WCAG 色轮、托盘保活与离线加密备份",
    phaseStatus: "live",
    keywords: ["settings", "theme", "backup", "appearance", "设置", "外观", "备份"],
  },
];

export interface DropActionSuggestion {
  readonly id: string;
  readonly title: string;
  readonly subtitle: string;
  readonly targetRoute: MainRouteId;
  readonly subTab?: string;
  readonly engineId?: string;
  readonly badge: string;
}

export interface FileRelayPayload {
  readonly id: string;
  readonly targetRoute: MainRouteId;
  readonly subTab?: string;
  readonly files: readonly LocalFileRef[];
  readonly textPayload?: string;
  readonly sourceLabel?: string;
}

const IMAGE_EXTS = new Set(["png", "jpg", "jpeg", "webp", "avif", "heic", "jxl", "bmp", "tiff", "svg", "gif"]);
const DOC_EXTS = new Set(["pdf", "docx", "doc", "xlsx", "xls", "pptx", "ppt", "md", "epub", "tex", "rtf"]);
const MEDIA_EXTS = new Set(["mp4", "mkv", "mov", "webm", "avi", "mp3", "m4a", "wav", "flac", "ogg"]);
const ARCHIVE_EXTS = new Set(["zip", "7z", "rar", "tar", "gz", "zst", "iso"]);

/**
 * 分析用户拖入的任意文件组合，零延迟推荐精准的本地处理工坊与对应开源引擎。
 */
export function analyzeDroppedFiles(fileNames: readonly string[]): {
  readonly total: number;
  readonly summary: string;
  readonly suggestions: readonly DropActionSuggestion[];
} {
  let imgCount = 0;
  let docCount = 0;
  let mediaCount = 0;
  let archiveCount = 0;

  for (const name of fileNames) {
    const idx = name.lastIndexOf(".");
    const ext = idx >= 0 ? name.slice(idx + 1).toLowerCase() : "";
    if (IMAGE_EXTS.has(ext)) imgCount += 1;
    else if (DOC_EXTS.has(ext)) docCount += 1;
    else if (MEDIA_EXTS.has(ext)) mediaCount += 1;
    else if (ARCHIVE_EXTS.has(ext)) archiveCount += 1;
  }

  const suggestions: DropActionSuggestion[] = [];
  if (imgCount > 0) {
    suggestions.push(
      {
        id: "vision-compress",
        title: `视觉工坊 · 压图 / 裁剪 / 调色 / 标注 (${imgCount} 张)`,
        subtitle: "直入视觉队列，支持卷帘对比、目标体积二分、WebGL2 调色与套壳",
        targetRoute: MainRouteIds.vision,
        subTab: "compress",
        badge: "视觉工坊",
      },
      {
        id: "vision-upscale",
        title: `离线 GPU AI 2×/4× 无损超分 (${imgCount} 张)`,
        subtitle: "调用 Upscayl / Real-ESRGAN Vulkan GPU 引擎批量放大并回流对比",
        targetRoute: MainRouteIds.vision,
        subTab: "upscale",
        engineId: "upscayl-ncnn",
        badge: "GPU 超分",
      },
      {
        id: "doc-img-to-pdf",
        title: `图片合成 PDF / 离线 OCR (${imgCount} 张)`,
        subtitle: "无损拼合 PDF 或调用 PaddleOCR-json 离线提取文字",
        targetRoute: MainRouteIds.doc,
        subTab: "pdf",
        badge: "文档 PDF",
      },
    );
  }
  if (docCount > 0) {
    suggestions.push(
      {
        id: "doc-pdf-studio",
        title: `PDF / Office 编排与加密水印 (${docCount} 份)`,
        subtitle: "合并拆分、中文水印签章、无损压缩或隐私属性抹除",
        targetRoute: MainRouteIds.doc,
        subTab: "pdf",
        badge: "文档 PDF",
      },
      {
        id: "doc-convert",
        title: `Pandoc / Typst / LibreOffice 格式互转 (${docCount} 份)`,
        subtitle: "Markdown / DOCX / PDF / HTML / EPUB 离线无损转换",
        targetRoute: MainRouteIds.doc,
        subTab: "convert",
        engineId: "pandoc",
        badge: "万能互转",
      },
    );
  }
  if (mediaCount > 0) {
    suggestions.push(
      {
        id: "media-ffmpeg",
        title: `FFmpeg 可视时间轴快剪 / 压制 / GIF (${mediaCount} 个)`,
        subtitle: "本地播放器实时预览、硬件加速压制、无损截断与调色板 GIF",
        targetRoute: MainRouteIds.media,
        subTab: "ffmpeg",
        engineId: "ffmpeg",
        badge: "音视频",
      },
      {
        id: "media-transcribe",
        title: `Sherpa-ONNX 离线转写与 SRT 字幕 (${mediaCount} 个)`,
        subtitle: "SenseVoice / Whisper 本地识别并生成可编辑时间轴字幕",
        targetRoute: MainRouteIds.media,
        subTab: "sherpa",
        engineId: "sherpa-onnx",
        badge: "离线转写",
      },
    );
  }
  if (archiveCount > 0) {
    suggestions.push({
      id: "sys-archive",
      title: `7-Zip 本地安全浏览与解压 (${archiveCount} 个)`,
      subtitle: "树形结构预览、防路径穿越解压与 AES-256 加密打包",
      targetRoute: MainRouteIds.sysgeek,
      subTab: "archive",
      engineId: "7zz",
      badge: "归档安全",
    });
  }

  suggestions.push({
    id: "sys-age-encrypt",
    title: `age 零信任流式加密 (${fileNames.length} 项)`,
    subtitle: "纯 Go 内置现代加密算法，绝不上传任何云端服务器",
    targetRoute: MainRouteIds.sysgeek,
    subTab: "files:age",
    engineId: "age-builtin",
    badge: "零信任",
  });

  const parts: string[] = [];
  if (imgCount > 0) parts.push(`${imgCount} 张图片`);
  if (docCount > 0) parts.push(`${docCount} 份文档`);
  if (mediaCount > 0) parts.push(`${mediaCount} 个音视频`);
  if (archiveCount > 0) parts.push(`${archiveCount} 个归档`);
  const summary = parts.length > 0 ? parts.join(" · ") : `${fileNames.length} 个本地文件`;

  return { total: fileNames.length, summary, suggestions };
}

export interface NavigationContextValue {
  readonly activeRoute: MainRouteId;
  readonly navigate: (route: MainRouteId, opts?: { highlightEngineId?: string }) => void;
  readonly highlightEngineId: string | null;
  readonly clearHighlightEngine: () => void;
  readonly openJobDrawer: () => void;
  readonly openCommandPalette: () => void;
  readonly openFileTray: () => void;
  readonly fileTray: readonly LocalFileRef[];
  readonly addToFileTray: (files: readonly LocalFileRef[], sourceLabel?: string) => void;
  readonly removeFromFileTray: (token: string) => void;
  readonly clearFileTray: () => void;
  readonly pendingRelay: FileRelayPayload | null;
  readonly relayToWorkshop: (payload: Omit<FileRelayPayload, "id">) => void;
  readonly consumeRelay: (route: MainRouteId) => FileRelayPayload | null;
}

const NavigationContext = createContext<NavigationContextValue | null>(null);

export const NavigationProvider: React.FC<{
  readonly value: NavigationContextValue;
  readonly children: React.ReactNode;
}> = ({ value, children }) =>
  React.createElement(NavigationContext.Provider, { value }, children);

export function useMoteNavigation(): NavigationContextValue {
  const ctx = useContext(NavigationContext);
  if (!ctx) {
    throw new Error("useMoteNavigation must be used inside NavigationProvider");
  }
  return ctx;
}
