import React, { createContext, useContext } from "react";
import type { LocalFileRef } from "@mote/core-foundation";

export const MainRouteIds = {
  aihub: "aihub",
  vision: "vision",
  doc: "doc",
  media: "media",
  sysgeek: "sysgeek",
  engines: "engines",
  toolbox: "toolbox",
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
  readonly pinEligible: boolean;
  readonly fixedSelectable: boolean;
  readonly visibleInToolbox: boolean;
}

export const MoteRoutes: readonly RouteMeta[] = [
  {
    id: MainRouteIds.aihub,
    label: "AI 额度与切号",
    shortLabel: "AI 额度",
    description: "Codex、Antigravity 与 WorkBuddy（国内版）真实配额看板、积分签到与本机一键切号",
    phaseStatus: "live",
    keywords: ["ai", "quota", "codex", "antigravity", "workbuddy", "oauth", "额度", "切号", "签到", "积分"],
    pinEligible: true,
    fixedSelectable: false,
    visibleInToolbox: true,
  },
  {
    id: MainRouteIds.vision,
    label: "视觉 AI 工坊",
    shortLabel: "视觉 AI",
    description: "9 大专业视觉工坊：WASM 压缩竞技、全能格式工厂、WebGL2 调色、Konva 标注套壳、GPU 超分与全网搜图",
    phaseStatus: "live",
    engineCategory: "vision",
    keywords: ["image", "picture", "upscale", "exif", "search", "图片", "超分", "压缩", "调色", "搜图", "水印", "拼图"],
    pinEligible: true,
    fixedSelectable: false,
    visibleInToolbox: true,
  },
  {
    id: MainRouteIds.doc,
    label: "文档与 Office 深度工坊",
    shortLabel: "Office",
    description: "15 大离线工坊：PDF 页面编排/水印骑缝章/QPDF 压缩加密/发票拼版/转 Word·PPT、Word/Excel/PPT 工坊、合同差异、隐私复检与 OCR/Typst",
    phaseStatus: "live",
    engineCategory: "doc",
    keywords: ["pdf", "office", "word", "excel", "ppt", "ocr", "pandoc", "typst", "文档", "水印", "骑缝章", "发票", "拆表", "比对"],
    pinEligible: true,
    fixedSelectable: false,
    visibleInToolbox: true,
  },
  {
    id: MainRouteIds.media,
    label: "音视频转写",
    shortLabel: "音视频",
    description: "FFmpeg 无损快剪与调色板 GIF、yt-dlp 本地下载与离线语音转写",
    phaseStatus: "live",
    engineCategory: "media",
    keywords: ["video", "audio", "ffmpeg", "yt-dlp", "whisper", "asr", "视频", "字幕", "转写"],
    pinEligible: true,
    fixedSelectable: false,
    visibleInToolbox: true,
  },
  {
    id: MainRouteIds.sysgeek,
    label: "系统与极客",
    shortLabel: "系统极客",
    description: "端口进程透视、Hosts 秒切、PATH 诊断、age 加密、扫码快传与极客工具",
    phaseStatus: "live",
    engineCategory: "system",
    keywords: ["hosts", "port", "age", "rename", "dedup", "lan", "json", "jwt", "cron", "系统", "极客", "加密"],
    pinEligible: true,
    fixedSelectable: false,
    visibleInToolbox: true,
  },
  {
    id: MainRouteIds.engines,
    label: "引擎中心",
    shortLabel: "引擎中心",
    description: "SHA-256 校验按需拉取顶级开源原生引擎，自动复用本机已装工具",
    phaseStatus: "live",
    keywords: ["engine", "sidecar", "ffmpeg", "cliproxyapi", "download", "引擎", "下载"],
    pinEligible: true,
    fixedSelectable: false,
    visibleInToolbox: true,
  },
  {
    id: MainRouteIds.toolbox,
    label: "百宝箱",
    shortLabel: "百宝箱",
    description: "浏览、搜索全部本地工坊并自定义固定到侧边栏",
    phaseStatus: "live",
    keywords: ["toolbox", "all", "workshop", "pin", "百宝箱", "全部工坊", "侧边栏", "固定"],
    pinEligible: false,
    fixedSelectable: true,
    visibleInToolbox: false,
  },
  {
    id: MainRouteIds.settings,
    label: "设置",
    shortLabel: "设置",
    description: "冷浅灰/冷夜外观、360° WCAG 色轮、托盘保活与离线加密备份",
    phaseStatus: "live",
    keywords: ["settings", "theme", "backup", "appearance", "设置", "外观", "备份"],
    pinEligible: false,
    fixedSelectable: true,
    visibleInToolbox: false,
  },
];

export const DefaultPinnedRouteIds: readonly MainRouteId[] = [
  MainRouteIds.aihub,
  MainRouteIds.vision,
  MainRouteIds.doc,
  MainRouteIds.media,
  MainRouteIds.sysgeek,
  MainRouteIds.engines,
];

const ROUTE_BY_ID = new Map<string, RouteMeta>(MoteRoutes.map((route) => [route.id, route]));
const PIN_ELIGIBLE_SET = new Set<string>(
  MoteRoutes.filter((route) => route.pinEligible).map((route) => route.id),
);

export const PINNED_ROUTES_EMPTY_SENTINEL = "__empty__";

export function getRouteMetaById(id: string | null | undefined): RouteMeta | undefined {
  if (!id) return undefined;
  return ROUTE_BY_ID.get(id.trim());
}

export function normalizePinnedRouteIds(rawIds: readonly string[]): MainRouteId[] {
  const out: MainRouteId[] = [];
  for (const raw of rawIds) {
    const id = raw.trim();
    if (PIN_ELIGIBLE_SET.has(id) && !out.includes(id as MainRouteId)) {
      out.push(id as MainRouteId);
    }
  }
  return out;
}

export function parsePinnedRouteIds(raw: string | null | undefined): MainRouteId[] {
  const trimmed = (raw ?? "").trim();
  if (!trimmed) {
    return [...DefaultPinnedRouteIds];
  }
  if (trimmed === PINNED_ROUTES_EMPTY_SENTINEL) {
    return [];
  }
  if (trimmed.startsWith("[")) {
    try {
      const parsed = JSON.parse(trimmed);
      if (Array.isArray(parsed)) {
        return normalizePinnedRouteIds(parsed.map(String));
      }
    } catch {
      return [...DefaultPinnedRouteIds];
    }
  }
  return normalizePinnedRouteIds(trimmed.split(","));
}

export function serializePinnedRouteIds(ids: readonly MainRouteId[]): string {
  const normalized = normalizePinnedRouteIds(ids);
  return normalized.length === 0 ? PINNED_ROUTES_EMPTY_SENTINEL : normalized.join(",");
}

export function normalizeActiveRouteId(candidate: string | null | undefined): MainRouteId {
  const trimmed = (candidate ?? "").trim();
  if (ROUTE_BY_ID.has(trimmed)) {
    return trimmed as MainRouteId;
  }
  return MainRouteIds.aihub;
}

export interface DocSubToolMeta {
  readonly id: string;
  readonly name: string;
  readonly shortName: string;
  readonly category: "PDF" | "Word" | "表格" | "PPT/安全" | "本地引擎";
  readonly description: string;
  readonly keywords: readonly string[];
}

export const DocSubTools: readonly DocSubToolMeta[] = [
  { id: "pdf-pages", name: "PDF 页面工坊", shortName: "PDF 合并拆分", category: "PDF", description: "多文档色标混排、拖拽重排/旋转/插空白页、5 大智能拆分", keywords: ["pdf", "merge", "split", "hb", "cf", "合并", "拆分", "重排"] },
  { id: "pdf-to-image", name: "PDF 转图片与长图", shortName: "PDF 转图片", category: "PDF", description: "缩略图双向选页、最高 300 DPI 高清导出与自动分段超长图", keywords: ["pdf", "image", "png", "jpg", "ztp", "转图片", "长图"] },
  { id: "image-to-pdf", name: "图片转 PDF 与证件 A4", shortName: "图片转 PDF", category: "PDF", description: "拖拽排序与 Ctrl+V 贴图、身份证正反面 A4 防盗水印实时预览", keywords: ["img", "pdf", "tpzpdf", "证件", "身份证", "图片转pdf"] },
  { id: "pdf-watermark-stamp", name: "PDF 水印与骑缝章", shortName: "水印与骑缝章", category: "PDF", description: "所见即所得实时预览、全汉字/Logo 水印、页码、白底抠章与骑缝章切片", keywords: ["watermark", "stamp", "seal", "sy", "qfz", "水印", "骑缝章", "盖章", "页码"] },
  { id: "pdf-compress", name: "PDF 压缩与修复", shortName: "PDF 压缩", category: "PDF", description: "QPDF 无损瘦身、均衡/极限压缩、结构修复线性化与画质对比", keywords: ["compress", "qpdf", "repair", "ys", "压缩", "瘦身", "修复"] },
  { id: "pdf-security", name: "PDF 加密与解密", shortName: "PDF 安全锁", category: "PDF", description: "AES-256 强加密、打印/复制/修改权限锁与加密态自动探测解锁", keywords: ["encrypt", "decrypt", "password", "jm", "加密", "解密", "密码"] },
  { id: "pdf-imposition", name: "发票拼版与报销汇总", shortName: "发票拼版", category: "PDF", description: "电子发票 2合1/4合1 矢量无损拼版、自动识别金额导出 Excel 台账", keywords: ["invoice", "nup", "fp", "pb", "发票", "拼版", "报销"] },
  { id: "pdf-convert", name: "PDF 转换与原图提取", shortName: "PDF 转换", category: "PDF", description: "PDF 转可编辑/高保真 Word、转 PPT 含演讲备注、MD 提取与去重原图", keywords: ["convert", "word", "ppt", "md", "zh", "转word", "转ppt", "提取原图"] },
  { id: "word-studio", name: "Word 文档工坊", shortName: "Word 工坊", category: "Word", description: "纸张预览打印、导 MD/HTML、MD 转三套排版 Word、保图合并与提图", keywords: ["word", "docx", "markdown", "wd", "预览", "公文", "合并"] },
  { id: "excel-studio", name: "Excel / CSV 数据工坊", shortName: "Excel 拆合洗", category: "表格", description: "多表对齐合并、按列拆表 ZIP、UTF-8 BOM 互转、去重脱敏与解锁保护", keywords: ["excel", "xlsx", "csv", "cb", "拆表", "合并表格", "脱敏", "解锁"] },
  { id: "ppt-studio", name: "PPT 演示工坊", shortName: "PPT 工坊", category: "PPT/安全", description: "三档图片深度瘦身、全媒体画廊与演讲者备注提取、图片生成 PPTX", keywords: ["ppt", "pptx", "slides", "瘦身", "演讲备注", "图转ppt"] },
  { id: "doc-diff", name: "合同与文档差异比对", shortName: "差异比对", category: "PPT/安全", description: "DOCX/PDF/MD/TXT 跨格式并排与行内修订、高危数值变更筛选与导出", keywords: ["diff", "compare", "contract", "bd", "cy", "合同", "差异", "比对"] },
  { id: "privacy-scrub", name: "文档隐私体检与抹除", shortName: "隐私体检", category: "PPT/安全", description: "批量体检 PDF/Office 作者、公司、批注与修订痕迹，抹除后二次复检", keywords: ["privacy", "scrub", "metadata", "ys", "tm", "隐私", "脱敏", "元数据"] },
  { id: "doc-ocr", name: "PaddleOCR 离线识字", shortName: "离线 OCR", category: "本地引擎", description: "100% 离线高精度中英日韩 OCR、支持粘贴截图与扫描件 PDF 逐页识字", keywords: ["ocr", "paddleocr", "text", "识字", "识别", "扫描件"] },
  { id: "doc-engine-convert", name: "万能引擎互转与 Typst", shortName: "引擎互转/Typst", category: "本地引擎", description: "本机 LibreOffice/Pandoc 批转与 Typst 双栏毫秒级实时排版预览", keywords: ["pandoc", "libreoffice", "typst", "convert", "排版", "互转"] },
] as const;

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
        title: `图片合成 PDF / 证件 A4 / 离线 OCR (${imgCount} 张)`,
        subtitle: "无损排版合成 PDF、制作证件防盗复印件或调用 PaddleOCR 离线识字",
        targetRoute: MainRouteIds.doc,
        subTab: "image-to-pdf",
        badge: "文档 Office",
      },
    );
  }
  if (docCount > 0) {
    const exts = fileNames.map((n) => (n.includes(".") ? n.slice(n.lastIndexOf(".") + 1).toLowerCase() : ""));
    const primarySubTab = exts.some((e) => e === "docx")
      ? "word-studio"
      : exts.some((e) => e === "xlsx" || e === "csv")
        ? "excel-studio"
        : exts.some((e) => e === "pptx")
          ? "ppt-studio"
          : "pdf-pages";
    suggestions.push(
      {
        id: "doc-pdf-studio",
        title: `文档与 Office 深度工坊 (${docCount} 份)`,
        subtitle: "PDF 页面编排/水印骑缝章/QPDF 压缩加密，Word/Excel/PPT 专业工坊",
        targetRoute: MainRouteIds.doc,
        subTab: primarySubTab,
        badge: "文档 Office",
      },
      {
        id: "doc-convert",
        title: `Pandoc / Typst / LibreOffice 本地互转 (${docCount} 份)`,
        subtitle: "Office 高保真转 PDF 及 Markdown / DOCX / HTML / EPUB 离线无损转换",
        targetRoute: MainRouteIds.doc,
        subTab: "doc-engine-convert",
        engineId: "pandoc",
        badge: "本地引擎",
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
