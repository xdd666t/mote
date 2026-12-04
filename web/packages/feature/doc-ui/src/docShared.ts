import type { PDFDocumentProxy } from "pdfjs-dist";
import type { AppEnvironment } from "@mote/app-desktop-ipc";
import type { LocalFileRef } from "@mote/core-foundation";

export type DocStudioId =
  | "pdf-pages"
  | "pdf-image"
  | "pdf-stamp"
  | "pdf-security"
  | "pdf-invoice"
  | "word"
  | "excel"
  | "ppt"
  | "diff"
  | "privacy-ocr";

export interface DocAvailability {
  pdfcpuBuiltin: boolean;
  paddleOcrReady: boolean;
  pandocReady: boolean;
  typstReady: boolean;
  libreOfficeReady: boolean;
}

export interface DocSavedOutput {
  path: string;
  fileName: string;
  sizeBytes: number;
  summary: string;
  fileRef?: LocalFileRef;
}

export interface DocStudioProps {
  readonly avail: DocAvailability;
  readonly relayedFiles: readonly LocalFileRef[];
  readonly onConsumeRelay: () => void;
  readonly onSavedOutput: (out: DocSavedOutput) => void;
}

let pdfjsLoaded: Promise<typeof import("pdfjs-dist")> | null = null;

export function loadPdfJs(): Promise<typeof import("pdfjs-dist")> {
  if (!pdfjsLoaded) {
    pdfjsLoaded = import("pdfjs-dist").then((mod) => {
      if (typeof window !== "undefined" && !mod.GlobalWorkerOptions.workerSrc) {
        mod.GlobalWorkerOptions.workerSrc = new URL(
          "pdfjs-dist/build/pdf.worker.min.mjs",
          import.meta.url,
        ).toString();
      }
      return mod;
    });
  }
  return pdfjsLoaded;
}

export async function renderPdfPageDataUrl(
  pdfDoc: PDFDocumentProxy,
  pageNum: number,
  scale = 0.45,
): Promise<{ dataUrl: string; width: number; height: number }> {
  const page = await pdfDoc.getPage(pageNum);
  const viewport = page.getViewport({ scale });
  const canvas = document.createElement("canvas");
  canvas.width = Math.max(1, Math.round(viewport.width));
  canvas.height = Math.max(1, Math.round(viewport.height));
  const ctx = canvas.getContext("2d");
  if (!ctx) throw new Error("Canvas 初始化失败");
  ctx.fillStyle = "#ffffff";
  ctx.fillRect(0, 0, canvas.width, canvas.height);
  await page.render({ canvasContext: ctx, viewport }).promise;
  return {
    dataUrl: canvas.toDataURL("image/jpeg", 0.86),
    width: canvas.width,
    height: canvas.height,
  };
}

export async function readLocalBytes(env: AppEnvironment, path: string): Promise<{ bytes: Uint8Array; name: string }> {
  const refs = await env.backend.registerLocalFiles([path]);
  const ref = refs[0];
  if (!ref) throw new Error("无法注册本地文件读取令牌");
  const url = env.backend.resolveStreamUrl(ref);
  const resp = await fetch(url);
  if (!resp.ok) throw new Error(`读取本地文件失败 (${resp.status})`);
  return { bytes: new Uint8Array(await resp.arrayBuffer()), name: ref.name };
}

export function uint8ToBase64(bytes: Uint8Array): string {
  let binary = "";
  const chunk = 0x8000;
  for (let i = 0; i < bytes.length; i += chunk) {
    binary += String.fromCharCode(...bytes.subarray(i, i + chunk));
  }
  return btoa(binary);
}

export function stripFileExt(name: string): string {
  const idx = name.lastIndexOf(".");
  return idx > 0 ? name.slice(0, idx) : name;
}

export async function saveDocBytes(
  env: AppEnvironment,
  input: Uint8Array | Blob,
  fileName: string,
  sourcePath?: string,
  summary = "文档处理完成",
): Promise<DocSavedOutput> {
  const bytes = input instanceof Uint8Array ? input : new Uint8Array(await input.arrayBuffer());
  const dataBase64 = uint8ToBase64(bytes);
  const res = (await env.backend.call("doc.saveBlob", {
    dataBase64,
    fileName,
    sourcePath,
  })) as { path: string; fileName: string; sizeBytes: number };

  let fileRef: LocalFileRef | undefined;
  try {
    const regs = await env.backend.registerLocalFiles([res.path]);
    fileRef = regs[0];
  } catch {
    // ignore
  }
  return {
    path: res.path,
    fileName: res.fileName,
    sizeBytes: res.sizeBytes,
    summary,
    fileRef,
  };
}
