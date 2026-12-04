import type { AppEnvironment } from "@mote/app-desktop-ipc";
import type { LocalFileRef } from "@mote/core-foundation";

export type VisionStudioId =
  | "compress"
  | "format"
  | "crop"
  | "color"
  | "markup"
  | "compose"
  | "upscale";

export interface VisionAvailability {
  upscaylReady: boolean;
  upscaylPath?: string;
  upscaylModels: string[];
  exifToolReady: boolean;
  exifToolPath?: string;
}

export interface VisionImageItem {
  id: string;
  name: string;
  sourcePath?: string;
  previewUrl: string;
  file?: File;
  blob?: Blob;
  width: number;
  height: number;
  sizeBytes: number;
  mimeType: string;
  isObjectUrl?: boolean;
}

export interface VisionSavedOutput {
  path: string;
  fileName: string;
  sizeBytes: number;
  summary: string;
  previewUrl?: string;
  fileRef?: LocalFileRef;
}

export interface VisionStudioProps {
  readonly items: readonly VisionImageItem[];
  readonly activeItem: VisionImageItem | null;
  readonly avail: VisionAvailability;
  readonly onSelectItem: (id: string) => void;
  readonly onReorderItems: (orderedIds: string[]) => void;
  readonly onAddLocalFiles: (files: File[]) => Promise<void>;
  readonly onSavedOutput: (out: VisionSavedOutput) => void;
  readonly onUpdateActivePreview?: (blob: Blob, nameSuffix?: string) => Promise<void>;
}

export function loadImageElement(src: string): Promise<HTMLImageElement> {
  return new Promise((resolve, reject) => {
    const img = new Image();
    img.crossOrigin = "anonymous";
    img.onload = () => resolve(img);
    img.onerror = () => reject(new Error("无法加载图像像素数据"));
    img.src = src;
  });
}

export async function fetchItemBlob(item: VisionImageItem): Promise<Blob> {
  if (item.blob) return item.blob;
  if (item.file) return item.file;
  const resp = await fetch(item.previewUrl);
  if (!resp.ok) throw new Error(`读取本地图片失败 (${resp.status})`);
  return resp.blob();
}

export function canvasToBlob(
  canvas: HTMLCanvasElement,
  mime: string,
  quality?: number,
): Promise<Blob> {
  return new Promise((resolve, reject) => {
    canvas.toBlob(
      (b) => {
        if (!b) reject(new Error(`浏览器不支持编码格式 ${mime}`));
        else resolve(b);
      },
      mime,
      quality,
    );
  });
}

export function blobToBase64(blob: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => {
      const res = typeof reader.result === "string" ? reader.result : "";
      resolve(res);
    };
    reader.onerror = () => reject(new Error("读取导出数据失败"));
    reader.readAsDataURL(blob);
  });
}

export function stripExt(fileName: string): string {
  const idx = fileName.lastIndexOf(".");
  return idx > 0 ? fileName.slice(0, idx) : fileName;
}

export async function saveBlobViaBackend(
  env: AppEnvironment,
  blob: Blob,
  fileName: string,
  sourcePath?: string,
  summary = "本地处理完成",
): Promise<VisionSavedOutput> {
  const dataBase64 = await blobToBase64(blob);
  const res = (await env.backend.call("vision.saveBlob", {
    dataBase64,
    fileName,
    sourcePath,
  })) as { path: string; fileName: string; sizeBytes: number };

  let fileRef: LocalFileRef | undefined;
  let previewUrl: string | undefined;
  try {
    const regs = await env.backend.registerLocalFiles([res.path]);
    if (regs[0]) {
      fileRef = regs[0];
      previewUrl = env.backend.resolveStreamUrl(regs[0]);
    }
  } catch {
    // 保留回退 Blob 预览
  }
  if (!previewUrl && blob.type.startsWith("image/")) {
    previewUrl = URL.createObjectURL(blob);
  }
  return {
    path: res.path,
    fileName: res.fileName,
    sizeBytes: res.sizeBytes,
    summary,
    previewUrl,
    fileRef,
  };
}

/**
 * 构建真正的 Windows .ico 容器（内嵌 PNG 帧，支持 16/32/48/64/128/256px 多分辨率合集）。
 */
export async function encodeIcoBlob(
  img: HTMLImageElement,
  sizes: number[] = [16, 32, 48, 64, 128, 256],
): Promise<Blob> {
  const pngFrames: { size: number; data: Uint8Array }[] = [];
  for (const size of sizes) {
    const c = document.createElement("canvas");
    c.width = size;
    c.height = size;
    const ctx = c.getContext("2d");
    if (!ctx) continue;
    ctx.imageSmoothingEnabled = true;
    ctx.imageSmoothingQuality = "high";
    const scale = Math.min(size / img.naturalWidth, size / img.naturalHeight);
    const dw = Math.max(1, Math.round(img.naturalWidth * scale));
    const dh = Math.max(1, Math.round(img.naturalHeight * scale));
    ctx.drawImage(img, Math.round((size - dw) / 2), Math.round((size - dh) / 2), dw, dh);
    const b = await canvasToBlob(c, "image/png");
    pngFrames.push({ size, data: new Uint8Array(await b.arrayBuffer()) });
  }

  const headerSize = 6;
  const dirEntrySize = 16;
  let offset = headerSize + pngFrames.length * dirEntrySize;
  const totalBytes = offset + pngFrames.reduce((acc, f) => acc + f.data.byteLength, 0);
  const buf = new ArrayBuffer(totalBytes);
  const view = new DataView(buf);
  const out = new Uint8Array(buf);

  view.setUint16(0, 0, true); // Reserved
  view.setUint16(2, 1, true); // Type 1 = ICO
  view.setUint16(4, pngFrames.length, true);

  pngFrames.forEach((frame, idx) => {
    const entryOffset = headerSize + idx * dirEntrySize;
    view.setUint8(entryOffset + 0, frame.size >= 256 ? 0 : frame.size);
    view.setUint8(entryOffset + 1, frame.size >= 256 ? 0 : frame.size);
    view.setUint8(entryOffset + 2, 0);
    view.setUint8(entryOffset + 3, 0);
    view.setUint16(entryOffset + 4, 1, true);
    view.setUint16(entryOffset + 6, 32, true);
    view.setUint32(entryOffset + 8, frame.data.byteLength, true);
    view.setUint32(entryOffset + 12, offset, true);
    out.set(frame.data, offset);
    offset += frame.data.byteLength;
  });

  return new Blob([out], { type: "image/x-icon" });
}
