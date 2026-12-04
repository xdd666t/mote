import React, { useMemo, useState } from "react";
import { Archive, Code2, Copy, FileImage, PackageCheck, Sparkles } from "lucide-react";
import { zipSync } from "fflate";
import { optimize as optimizeSvg } from "svgo";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { formatBytes } from "@mote/core-foundation";
import {
  MoteBadge,
  MoteButton,
  MoteSelect,
  showMoteToast,
} from "@mote/core-design-system";
import {
  blobToBase64,
  canvasToBlob,
  encodeIcoBlob,
  fetchItemBlob,
  loadImageElement,
  saveBlobViaBackend,
  stripExt,
  type VisionStudioProps,
} from "../visionTypes";

type TargetFmt = "png" | "jpeg" | "webp" | "avif" | "ico";

const FAVICON_HTML_SNIPPET = `<link rel="icon" href="/favicon.ico" sizes="any">
<link rel="icon" type="image/png" sizes="32x32" href="/favicon-32x32.png">
<link rel="apple-touch-icon" sizes="180x180" href="/apple-touch-icon.png">
<link rel="manifest" href="/site.webmanifest">`;

export const FormatFactoryStudio: React.FC<VisionStudioProps> = ({
  items,
  activeItem,
  onSavedOutput,
}) => {
  const env = useAppEnvironment();
  const [targetFmt, setTargetFmt] = useState<TargetFmt>("ico");
  const [quality, setQuality] = useState(90);
  const [busy, setBusy] = useState(false);
  const [dataUriOutput, setDataUriOutput] = useState("");
  const [svgInput, setSvgInput] = useState("");
  const [svgOptimized, setSvgOptimized] = useState("");

  const icoSizes = useMemo(() => [16, 32, 48, 64, 128, 256], []);

  const convertSingleImage = async (
    previewUrl: string,
    fmt: TargetFmt,
  ): Promise<{ blob: Blob; ext: string }> => {
    const img = await loadImageElement(previewUrl);
    if (fmt === "ico") {
      return { blob: await encodeIcoBlob(img, icoSizes), ext: "ico" };
    }
    const c = document.createElement("canvas");
    c.width = img.naturalWidth;
    c.height = img.naturalHeight;
    const ctx = c.getContext("2d");
    if (!ctx) throw new Error("Canvas 初始化失败");
    if (fmt === "jpeg") {
      ctx.fillStyle = "#ffffff";
      ctx.fillRect(0, 0, c.width, c.height);
    }
    ctx.drawImage(img, 0, 0);
    const mimeMap: Record<Exclude<TargetFmt, "ico">, string> = {
      png: "image/png",
      jpeg: "image/jpeg",
      webp: "image/webp",
      avif: "image/avif",
    };
    const blob = await canvasToBlob(c, mimeMap[fmt], quality / 100);
    return { blob, ext: fmt === "jpeg" ? "jpg" : fmt };
  };

  const handleConvertActive = async () => {
    if (!activeItem) return;
    setBusy(true);
    try {
      const { blob, ext } = await convertSingleImage(activeItem.previewUrl, targetFmt);
      const out = await saveBlobViaBackend(
        env,
        blob,
        `${stripExt(activeItem.name)}.${ext}`,
        activeItem.sourcePath,
        `已转换为 ${ext.toUpperCase()} (${formatBytes(blob.size)})`,
      );
      onSavedOutput(out);
      showMoteToast(`转换完成：${out.fileName}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "格式转换失败");
    } finally {
      setBusy(false);
    }
  };

  const handleBatchConvertZip = async () => {
    if (items.length === 0) return;
    setBusy(true);
    try {
      const map: Record<string, Uint8Array> = {};
      for (let i = 0; i < items.length; i++) {
        const it = items[i]!;
        const { blob, ext } = await convertSingleImage(it.previewUrl, targetFmt);
        map[`${stripExt(it.name)}.${ext}`] = new Uint8Array(await blob.arrayBuffer());
      }
      const zipped = zipSync(map, { level: 1 });
      const copy = new Uint8Array(zipped.byteLength);
      copy.set(zipped);
      const out = await saveBlobViaBackend(
        env,
        new Blob([copy.buffer], { type: "application/zip" }),
        `mote_converted_${targetFmt}_${items.length}pics.zip`,
        items[0]?.sourcePath,
        `批量转换 ${items.length} 张为 ${targetFmt.toUpperCase()} 并打包 ZIP`,
      );
      onSavedOutput(out);
      showMoteToast(`批量转换 ZIP 已保存：${out.fileName}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "批量转换失败");
    } finally {
      setBusy(false);
    }
  };

  const handleGenerateFaviconSuite = async () => {
    if (!activeItem) return;
    setBusy(true);
    try {
      const img = await loadImageElement(activeItem.previewUrl);
      const renderSquare = async (size: number): Promise<Uint8Array> => {
        const c = document.createElement("canvas");
        c.width = size;
        c.height = size;
        const ctx = c.getContext("2d")!;
        ctx.imageSmoothingEnabled = true;
        ctx.imageSmoothingQuality = "high";
        const scale = Math.min(size / img.naturalWidth, size / img.naturalHeight);
        const dw = Math.max(1, Math.round(img.naturalWidth * scale));
        const dh = Math.max(1, Math.round(img.naturalHeight * scale));
        ctx.drawImage(img, Math.round((size - dw) / 2), Math.round((size - dh) / 2), dw, dh);
        const b = await canvasToBlob(c, "image/png");
        return new Uint8Array(await b.arrayBuffer());
      };

      const icoBlob = await encodeIcoBlob(img, [16, 32, 48]);
      const encoder = new TextEncoder();
      const manifest = JSON.stringify(
        {
          name: stripExt(activeItem.name),
          short_name: stripExt(activeItem.name),
          icons: [
            { src: "/android-chrome-192x192.png", sizes: "192x192", type: "image/png" },
            { src: "/android-chrome-512x512.png", sizes: "512x512", type: "image/png" },
          ],
          display: "standalone",
        },
        null,
        2,
      );

      const files: Record<string, Uint8Array> = {
        "favicon.ico": new Uint8Array(await icoBlob.arrayBuffer()),
        "favicon-16x16.png": await renderSquare(16),
        "favicon-32x32.png": await renderSquare(32),
        "apple-touch-icon.png": await renderSquare(180),
        "android-chrome-192x192.png": await renderSquare(192),
        "android-chrome-512x512.png": await renderSquare(512),
        "site.webmanifest": encoder.encode(manifest),
        "head-snippet.html": encoder.encode(FAVICON_HTML_SNIPPET),
      };

      const zipped = zipSync(files, { level: 6 });
      const copy = new Uint8Array(zipped.byteLength);
      copy.set(zipped);
      const out = await saveBlobViaBackend(
        env,
        new Blob([copy.buffer], { type: "application/zip" }),
        `${stripExt(activeItem.name)}_favicon_suite.zip`,
        activeItem.sourcePath,
        "全套 Favicon + PWA 图标合集（含 ICO / Apple / Android / manifest）已生成",
      );
      onSavedOutput(out);
      showMoteToast("全套 Favicon 图标套件已导出");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "生成 Favicon 套件失败");
    } finally {
      setBusy(false);
    }
  };

  const handleGenerateDataUri = async () => {
    if (!activeItem) return;
    try {
      const blob = await fetchItemBlob(activeItem);
      const uri = await blobToBase64(blob);
      setDataUriOutput(uri);
      await env.backend.call("host.writeClipboard", { text: uri });
      showMoteToast(`Data URI 已复制 (${formatBytes(uri.length)})`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "编码 Base64 失败");
    }
  };

  const handleOptimizeSvg = () => {
    if (!svgInput.trim()) return;
    try {
      const res = optimizeSvg(svgInput, { multipass: true });
      setSvgOptimized(res.data);
      const saved = Math.round(((svgInput.length - res.data.length) / Math.max(1, svgInput.length)) * 100);
      showMoteToast(`SVGO 深度精简完成：瘦身 ${saved}%`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "SVG 解析失败");
    }
  };

  return (
    <div className="flex h-full min-h-0 w-full flex-col lg:flex-row">
      <div
        className="flex w-full shrink-0 flex-col gap-4 overflow-y-auto p-4 lg:w-[310px]"
        style={{ backgroundColor: "var(--mote-rail-bg)", borderRight: "1px solid var(--mote-border)" }}
      >
        <div className="flex items-center justify-between">
          <span className="text-[13px] font-semibold">格式工厂与图标套件</span>
          <MoteBadge tone="success">真二进制 ICO</MoteBadge>
        </div>

        <label className="flex flex-col gap-1.5 text-xs">
          <span style={{ color: "var(--mote-text-secondary)" }}>目标格式</span>
          <MoteSelect value={targetFmt} onChange={(e) => setTargetFmt(e.target.value as TargetFmt)}>
            <option value="ico">Windows ICO（含 16–256px 6 帧）</option>
            <option value="webp">WebP（网页高压缩）</option>
            <option value="png">PNG（无损透明）</option>
            <option value="jpeg">JPEG（通用兼容）</option>
            <option value="avif">AVIF（极致压缩）</option>
          </MoteSelect>
        </label>

        {targetFmt !== "png" && targetFmt !== "ico" && (
          <label className="flex flex-col gap-1.5 text-xs">
            <div className="flex justify-between">
              <span style={{ color: "var(--mote-text-secondary)" }}>导出品质</span>
              <span className="font-mono font-semibold tabular-nums">{quality}%</span>
            </div>
            <input
              type="range"
              min={30}
              max={100}
              value={quality}
              onChange={(e) => setQuality(Number(e.target.value))}
              className="w-full cursor-pointer"
            />
          </label>
        )}

        <MoteButton
          variant="primary"
          icon={<FileImage size={14} />}
          disabled={!activeItem || busy}
          onClick={() => void handleConvertActive()}
        >
          转换当前图片为 {targetFmt.toUpperCase()}
        </MoteButton>

        {items.length > 1 && (
          <MoteButton
            variant="secondary"
            size="sm"
            icon={<Archive size={13} />}
            disabled={busy}
            onClick={() => void handleBatchConvertZip()}
          >
            批量转换全部 {items.length} 张打包 ZIP
          </MoteButton>
        )}

        <div className="my-1" style={{ borderTop: "1px solid var(--mote-border)" }} />

        <div className="flex flex-col gap-2">
          <span className="text-xs font-semibold">站点 Favicon & PWA 全套图标</span>
          <p className="text-[11px] leading-relaxed" style={{ color: "var(--mote-text-tertiary)" }}>
            一键生成 favicon.ico (16/32/48px)、apple-touch-icon (180px)、192/512px PNG、site.webmanifest 及 HTML 引入代码。
          </p>
          <MoteButton
            variant="soft"
            size="sm"
            icon={<PackageCheck size={14} />}
            disabled={!activeItem || busy}
            onClick={() => void handleGenerateFaviconSuite()}
          >
            一键生成 Favicon 全套 ZIP
          </MoteButton>
        </div>

        <div className="my-1" style={{ borderTop: "1px solid var(--mote-border)" }} />

        <MoteButton
          variant="secondary"
          size="sm"
          icon={<Code2 size={13} />}
          disabled={!activeItem}
          onClick={() => void handleGenerateDataUri()}
        >
          编码当前图为 Base64 Data URI 并复制
        </MoteButton>
      </div>

      <div className="flex min-w-0 flex-1 flex-col gap-4 overflow-y-auto p-4">
        {activeItem && (
          <div
            className="flex items-center gap-4 rounded-[12px] p-4"
            style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
          >
            <div className="flex items-end gap-3">
              {[64, 48, 32, 16].map((sz) => (
                <div key={sz} className="flex flex-col items-center gap-1">
                  <img
                    src={activeItem.previewUrl}
                    alt={`${sz}px`}
                    style={{ width: sz, height: sz }}
                    className="rounded-[6px] object-contain border border-[var(--mote-border)]"
                  />
                  <span className="font-mono text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                    {sz}px
                  </span>
                </div>
              ))}
            </div>
            <div className="min-w-0 flex-1 text-xs">
              <div className="truncate font-semibold">{activeItem.name}</div>
              <div className="mt-1 font-mono text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
                原始尺寸：{activeItem.width}×{activeItem.height} px · {formatBytes(activeItem.sizeBytes)}
              </div>
            </div>
          </div>
        )}

        {dataUriOutput && (
          <div
            className="flex flex-col gap-2 rounded-[12px] p-3.5"
            style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
          >
            <div className="flex items-center justify-between text-xs">
              <span className="font-semibold">Base64 Data URI ({formatBytes(dataUriOutput.length)})</span>
              <MoteButton
                size="sm"
                variant="ghost"
                icon={<Copy size={12} />}
                onClick={() => {
                  void env.backend.call("host.writeClipboard", { text: dataUriOutput });
                  showMoteToast("已复制 Data URI");
                }}
              >
                复制
              </MoteButton>
            </div>
            <textarea
              readOnly
              value={dataUriOutput}
              rows={3}
              className="w-full rounded-[8px] p-2 font-mono text-[11px]"
              style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
            />
          </div>
        )}

        {/* SVGO 矢量代码深度优化器 */}
        <div
          className="flex flex-1 flex-col gap-2.5 rounded-[12px] p-4"
          style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
        >
          <div className="flex items-center justify-between">
            <span className="text-xs font-semibold">SVG 矢量深度精简器（SVGO Multipass）</span>
            <MoteButton
              size="sm"
              variant="soft"
              icon={<Sparkles size={12} />}
              disabled={!svgInput.trim()}
              onClick={handleOptimizeSvg}
            >
              执行 SVGO 压缩
            </MoteButton>
          </div>
          <div className="grid flex-1 gap-3 md:grid-cols-2">
            <textarea
              value={svgInput}
              onChange={(e) => setSvgInput(e.target.value)}
              placeholder="粘贴 <svg>...</svg> 源码，自动清理编辑器冗余注释、空分组与无效路径小数..."
              className="min-h-[160px] w-full rounded-[10px] p-2.5 font-mono text-[11px]"
              style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
            />
            <div className="flex flex-col gap-1.5">
              <textarea
                readOnly
                value={svgOptimized}
                placeholder="精简后的 SVG 输出..."
                className="min-h-[160px] w-full flex-1 rounded-[10px] p-2.5 font-mono text-[11px]"
                style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
              />
              {svgOptimized && (
                <MoteButton
                  size="sm"
                  variant="secondary"
                  icon={<Copy size={12} />}
                  onClick={() => {
                    void env.backend.call("host.writeClipboard", { text: svgOptimized });
                    showMoteToast("已复制精简后的 SVG");
                  }}
                >
                  复制优化结果 ({svgOptimized.length} chars)
                </MoteButton>
              )}
            </div>
          </div>
        </div>
      </div>
    </div>
  );
};
