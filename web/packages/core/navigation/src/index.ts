import React, { createContext, useContext } from "react";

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
    label: "AI 额度中心",
    shortLabel: "AI 调度",
    description: "多账号 429 自动故障转移代理、CLI 配置与 MCP 秒切、额度重置监控",
    phaseStatus: "live",
    engineCategory: "ai",
    keywords: ["ai", "quota", "claude", "codex", "gemini", "proxy", "mcp", "额度", "切号", "代理"],
  },
  {
    id: MainRouteIds.vision,
    label: "视觉 AI 工坊",
    shortLabel: "视觉 AI",
    description: "离线 AI 抠图、Vulkan GPU 4× 超分、AVIF/WebP 批量压图与 EXIF 隐私抹除",
    phaseStatus: "roadmap",
    engineCategory: "vision",
    keywords: ["image", "picture", "ocr", "upscale", "exif", "图片", "抠图", "超分"],
  },
  {
    id: MainRouteIds.doc,
    label: "文档 PDF 工坊",
    shortLabel: "文档 PDF",
    description: "pdfcpu 纯 Go 编排加密、离线高精度 OCR 转双层可搜索 PDF、Pandoc/Typst 互转",
    phaseStatus: "roadmap",
    engineCategory: "doc",
    keywords: ["pdf", "office", "word", "excel", "ocr", "pandoc", "typst", "文档"],
  },
  {
    id: MainRouteIds.media,
    label: "音视频转写",
    shortLabel: "音视频",
    description: "FFmpeg 毫秒无损快剪与高画质 GIF、yt-dlp 下载、SenseVoice 离线语音转字幕",
    phaseStatus: "roadmap",
    engineCategory: "media",
    keywords: ["video", "audio", "ffmpeg", "yt-dlp", "whisper", "asr", "视频", "字幕", "转写"],
  },
  {
    id: MainRouteIds.sysgeek,
    label: "系统与极客",
    shortLabel: "系统极客",
    description: "Hosts 秒切、端口占用 Kill、age 零信任加密、7-Zip、Czkawka 去重与开发工具集",
    phaseStatus: "roadmap",
    engineCategory: "system",
    keywords: ["hosts", "port", "age", "7z", "czkawka", "json", "jwt", "系统", "极客", "加密"],
  },
  {
    id: MainRouteIds.engines,
    label: "引擎中心",
    shortLabel: "引擎中心",
    description: "一键拉取 SHA-256 校验顶级开源原生引擎或自动复用本机已有工具",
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
  readonly engineId?: string;
  readonly badge: string;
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
        id: "vision-upscale",
        title: `离线 AI 4× 无损超分 (${imgCount} 张)`,
        subtitle: "调用 Upscayl / Real-ESRGAN Vulkan GPU 引擎放大",
        targetRoute: MainRouteIds.vision,
        engineId: "upscayl-ncnn",
        badge: "视觉 AI",
      },
      {
        id: "vision-exif",
        title: `批量抹除 GPS 与拍摄元数据 (${imgCount} 张)`,
        subtitle: "经 ExifTool 彻底剥离隐私信息，原画质无损",
        targetRoute: MainRouteIds.vision,
        engineId: "exiftool",
        badge: "隐私护盾",
      },
    );
  }
  if (docCount > 0) {
    suggestions.push(
      {
        id: "doc-ocr",
        title: `离线高精度 OCR 转可搜索 PDF (${docCount} 份)`,
        subtitle: "使用 PaddleOCR-json 100% 本地识别文字层",
        targetRoute: MainRouteIds.doc,
        engineId: "paddleocr-json",
        badge: "文档 PDF",
      },
      {
        id: "doc-convert",
        title: `Pandoc / pdfcpu 本地转换与编排 (${docCount} 份)`,
        subtitle: "合并拆分、加密水印或跨格式无损互转",
        targetRoute: MainRouteIds.doc,
        engineId: "pandoc",
        badge: "文档 PDF",
      },
    );
  }
  if (mediaCount > 0) {
    suggestions.push(
      {
        id: "media-transcribe",
        title: `离线语音转文字与 SRT 字幕 (${mediaCount} 个)`,
        subtitle: "SenseVoice / Whisper 本地转写，私密录音绝不上云",
        targetRoute: MainRouteIds.media,
        engineId: "sherpa-onnx",
        badge: "离线转写",
      },
      {
        id: "media-ffmpeg",
        title: `FFmpeg 无损快剪 / 压制 / 动图 (${mediaCount} 个)`,
        subtitle: "关键帧毫秒截断、硬件编码压缩或两遍调色板 GIF",
        targetRoute: MainRouteIds.media,
        engineId: "ffmpeg",
        badge: "音视频",
      },
    );
  }
  if (archiveCount > 0) {
    suggestions.push({
      id: "sys-archive",
      title: `7-Zip 本地安全预览与解压 (${archiveCount} 个)`,
      subtitle: "防路径穿越解压与分卷校验",
      targetRoute: MainRouteIds.sysgeek,
      engineId: "7zz",
      badge: "归档安全",
    });
  }

  suggestions.push({
    id: "sys-age-encrypt",
    title: `age 零信任本地加密 (${fileNames.length} 项)`,
    subtitle: "纯 Go 内置加密并可生成离线 HTML 解密器",
    targetRoute: MainRouteIds.sysgeek,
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
