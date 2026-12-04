import React, { useEffect, useState } from "react";
import { Archive, Flame, Gauge, Layers, Sparkles } from "lucide-react";
import { zipSync } from "fflate";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { formatBytes } from "@mote/core-foundation";
import {
  MoteBadge,
  MoteButton,
  MoteInput,
  MoteSelect,
  MoteSwitch,
  showMoteToast,
} from "@mote/core-design-system";
import { SplitCompareCurtain } from "../SplitCompareCurtain";
import {
  canvasToBlob,
  loadImageElement,
  saveBlobViaBackend,
  stripExt,
  type VisionStudioProps,
} from "../visionTypes";

interface ArenaEntry {
  format: string;
  mime: string;
  ext: string;
  sizeBytes: number;
  savedPct: number;
  blob: Blob;
  previewUrl: string;
  supported: boolean;
}

const FORMAT_OPTIONS = [
  { id: "webp", label: "WebP", mime: "image/webp", ext: "webp" },
  { id: "jpeg", label: "JPEG", mime: "image/jpeg", ext: "jpg" },
  { id: "avif", label: "AVIF", mime: "image/avif", ext: "avif" },
  { id: "png", label: "PNG (无损)", mime: "image/png", ext: "png" },
] as const;

export const CompressLabStudio: React.FC<VisionStudioProps> = ({
  items,
  activeItem,
  onSavedOutput,
}) => {
  const env = useAppEnvironment();
  const [targetMime, setTargetMime] = useState<string>("image/webp");
  const [quality, setQuality] = useState(82);
  const [maxWidth, setMaxWidth] = useState(0);
  const [targetKB, setTargetKB] = useState<number>(0);
  const [stripMeta, setStripMeta] = useState(true);
  const [busy, setBusy] = useState(false);

  const [arena, setArena] = useState<ArenaEntry[]>([]);
  const [previewBlob, setPreviewBlob] = useState<Blob | null>(null);
  const [previewUrl, setPreviewUrl] = useState<string>("");
  const [resolvedQuality, setResolvedQuality] = useState<number>(82);

  useEffect(() => {
    return () => {
      if (previewUrl) URL.revokeObjectURL(previewUrl);
      arena.forEach((a) => a.previewUrl && URL.revokeObjectURL(a.previewUrl));
    };
  }, [previewUrl, arena]);

  const drawScaledCanvas = async (
    srcUrl: string,
    limitW: number,
    mime: string,
  ): Promise<HTMLCanvasElement> => {
    const img = await loadImageElement(srcUrl);
    let w = img.naturalWidth;
    let h = img.naturalHeight;
    if (limitW > 0 && w > limitW) {
      const ratio = limitW / w;
      w = limitW;
      h = Math.max(1, Math.round(h * ratio));
    }
    const c = document.createElement("canvas");
    c.width = w;
    c.height = h;
    const ctx = c.getContext("2d");
    if (!ctx) throw new Error("Canvas 初始化失败");
    if (mime === "image/jpeg") {
      ctx.fillStyle = "#ffffff";
      ctx.fillRect(0, 0, w, h);
    }
    ctx.imageSmoothingEnabled = true;
    ctx.imageSmoothingQuality = "high";
    ctx.drawImage(img, 0, 0, w, h);
    return c;
  };

  const encodeWithTargetKB = async (
    canvas: HTMLCanvasElement,
    mime: string,
    qFallback: number,
    limitKB: number,
  ): Promise<{ blob: Blob; qualityUsed: number }> => {
    if (mime === "image/png" || limitKB <= 0) {
      const blob = await canvasToBlob(canvas, mime, qFallback / 100);
      return { blob, qualityUsed: qFallback };
    }
    const targetBytes = limitKB * 1024;
    let lo = 0.08;
    let hi = 0.96;
    let bestBlob = await canvasToBlob(canvas, mime, hi);
    let bestQ = hi;
    if (bestBlob.size <= targetBytes) {
      return { blob: bestBlob, qualityUsed: Math.round(hi * 100) };
    }
    for (let iter = 0; iter < 7; iter++) {
      const mid = (lo + hi) / 2;
      const b = await canvasToBlob(canvas, mime, mid);
      if (b.size <= targetBytes) {
        bestBlob = b;
        bestQ = mid;
        lo = mid;
      } else {
        hi = mid;
        if (iter === 6 && bestBlob.size > targetBytes) {
          bestBlob = b;
          bestQ = mid;
        }
      }
    }
    return { blob: bestBlob, qualityUsed: Math.round(bestQ * 100) };
  };

  // 实时刷新当前图压图预览
  useEffect(() => {
    if (!activeItem) {
      setPreviewBlob(null);
      setPreviewUrl("");
      return;
    }
    let cancelled = false;
    const timer = window.setTimeout(() => {
      void (async () => {
        try {
          const canvas = await drawScaledCanvas(activeItem.previewUrl, maxWidth, targetMime);
          const { blob, qualityUsed } = await encodeWithTargetKB(canvas, targetMime, quality, targetKB);
          if (cancelled) return;
          const nextUrl = URL.createObjectURL(blob);
          setPreviewUrl((prev) => {
            if (prev) URL.revokeObjectURL(prev);
            return nextUrl;
          });
          setPreviewBlob(blob);
          setResolvedQuality(qualityUsed);
        } catch {
          // 某些 WebView 尚未支持 AVIF 编码时静默降级
        }
      })();
    }, 120);
    return () => {
      cancelled = true;
      window.clearTimeout(timer);
    };
  }, [activeItem, targetMime, quality, maxWidth, targetKB]);

  const handleRunArena = async () => {
    if (!activeItem) {
      showMoteToast("请先添加图片");
      return;
    }
    setBusy(true);
    try {
      const results: ArenaEntry[] = [];
      for (const opt of FORMAT_OPTIONS) {
        try {
          const canvas = await drawScaledCanvas(activeItem.previewUrl, maxWidth, opt.mime);
          const blob = await canvasToBlob(canvas, opt.mime, quality / 100);
          const actualSupported = blob.type === opt.mime || opt.mime === "image/png";
          const savedPct =
            activeItem.sizeBytes > 0
              ? Math.round(((activeItem.sizeBytes - blob.size) / activeItem.sizeBytes) * 100)
              : 0;
          results.push({
            format: opt.label,
            mime: opt.mime,
            ext: opt.ext,
            sizeBytes: blob.size,
            savedPct,
            blob,
            previewUrl: URL.createObjectURL(blob),
            supported: actualSupported,
          });
        } catch {
          // skip unsupported format
        }
      }
      results.sort((a, b) => a.sizeBytes - b.sizeBytes);
      setArena((prev) => {
        prev.forEach((p) => URL.revokeObjectURL(p.previewUrl));
        return results;
      });
      if (results[0]) {
        setTargetMime(results[0].mime);
        showMoteToast(`竞技场对比完成：${results[0].format} 最省空间 (${formatBytes(results[0].sizeBytes)})`);
      }
    } finally {
      setBusy(false);
    }
  };

  const handleSaveCurrent = async () => {
    if (!activeItem || !previewBlob) return;
    setBusy(true);
    try {
      const ext = FORMAT_OPTIONS.find((f) => f.mime === targetMime)?.ext ?? "webp";
      const fileName = `${stripExt(activeItem.name)}_compressed.${ext}`;
      const savedPct =
        activeItem.sizeBytes > 0
          ? Math.round(((activeItem.sizeBytes - previewBlob.size) / activeItem.sizeBytes) * 100)
          : 0;
      const out = await saveBlobViaBackend(
        env,
        previewBlob,
        fileName,
        activeItem.sourcePath,
        `已压缩保存 (${savedPct >= 0 ? `瘦身 ${savedPct}%` : `体积 ${formatBytes(previewBlob.size)}`})`,
      );
      onSavedOutput(out);
      showMoteToast(`已保存：${out.fileName}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "保存失败");
    } finally {
      setBusy(false);
    }
  };

  const handleBatchZip = async () => {
    if (items.length === 0) return;
    setBusy(true);
    try {
      const ext = FORMAT_OPTIONS.find((f) => f.mime === targetMime)?.ext ?? "webp";
      const filesMap: Record<string, Uint8Array> = {};
      let beforeTotal = 0;
      let afterTotal = 0;
      for (let i = 0; i < items.length; i++) {
        const it = items[i]!;
        const canvas = await drawScaledCanvas(it.previewUrl, maxWidth, targetMime);
        const { blob } = await encodeWithTargetKB(canvas, targetMime, quality, targetKB);
        beforeTotal += it.sizeBytes;
        afterTotal += blob.size;
        filesMap[`${stripExt(it.name)}_${i + 1}.${ext}`] = new Uint8Array(await blob.arrayBuffer());
      }
      const zipped = zipSync(filesMap, { level: 1 });
      const zipCopy = new Uint8Array(zipped.byteLength);
      zipCopy.set(zipped);
      const zipBlob = new Blob([zipCopy.buffer], { type: "application/zip" });
      const saved = Math.max(0, beforeTotal - afterTotal);
      const out = await saveBlobViaBackend(
        env,
        zipBlob,
        `mote_compressed_${items.length}pics.zip`,
        items[0]?.sourcePath,
        `批量压缩 ${items.length} 张打包完成 · 节省 ${formatBytes(saved)}`,
      );
      onSavedOutput(out);
      showMoteToast(`批量 ZIP 已导出：${out.fileName}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "批量压缩失败");
    } finally {
      setBusy(false);
    }
  };

  const handleNativeGoBatch = async () => {
    const nativePaths = items.map((i) => i.sourcePath).filter((p): p is string => Boolean(p));
    if (nativePaths.length === 0) {
      showMoteToast("当前队列图片来自剪贴板/内存，请直接使用上方前端编码器保存");
      return;
    }
    setBusy(true);
    try {
      const goFmt = targetMime === "image/png" ? "png" : "jpeg";
      const res = (await env.backend.call("vision.processBatch", {
        inputPaths: nativePaths,
        targetFormat: goFmt,
        quality,
        maxWidth,
        stripMetadata: stripMeta,
      })) as unknown as {
        items: { outputPath: string; afterBytes: number }[];
        succeeded: number;
        totalSaved: number;
      };
      const first = res.items?.[0];
      if (first?.outputPath) {
        const regs = await env.backend.registerLocalFiles([first.outputPath]);
        onSavedOutput({
          path: first.outputPath,
          fileName: first.outputPath.split(/[\\/]/).pop() ?? "output",
          sizeBytes: first.afterBytes,
          summary: `Go 原生批处理 ${res.succeeded} 张完成 · 节省 ${formatBytes(res.totalSaved)}`,
          fileRef: regs[0],
        });
      }
      showMoteToast(`Go 原生批处理完成：成功 ${res.succeeded} 张`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "原生批处理失败");
    } finally {
      setBusy(false);
    }
  };

  const savedPct =
    activeItem && previewBlob && activeItem.sizeBytes > 0
      ? Math.round(((activeItem.sizeBytes - previewBlob.size) / activeItem.sizeBytes) * 100)
      : 0;

  return (
    <div className="flex h-full min-h-0 w-full flex-col lg:flex-row">
      {/* 左侧参数控制栏 */}
      <div
        className="flex w-full shrink-0 flex-col justify-between gap-4 overflow-y-auto p-4 lg:w-[300px]"
        style={{ backgroundColor: "var(--mote-rail-bg)", borderRight: "1px solid var(--mote-border)" }}
      >
        <div className="flex flex-col gap-3.5">
          <div className="flex items-center justify-between">
            <span className="text-[13px] font-semibold">多格式智能压缩实验室</span>
            <MoteBadge tone="accent">实时对比</MoteBadge>
          </div>

          <label className="flex flex-col gap-1.5 text-xs">
            <span style={{ color: "var(--mote-text-secondary)" }}>编码格式</span>
            <MoteSelect value={targetMime} onChange={(e) => setTargetMime(e.target.value)}>
              {FORMAT_OPTIONS.map((f) => (
                <option key={f.id} value={f.mime}>
                  {f.label}
                </option>
              ))}
            </MoteSelect>
          </label>

          <label className="flex flex-col gap-1.5 text-xs">
            <div className="flex justify-between">
              <span style={{ color: "var(--mote-text-secondary)" }}>
                压缩画质{targetKB > 0 ? "（自动二分）" : ""}
              </span>
              <span className="font-mono font-semibold tabular-nums" style={{ color: "var(--mote-accent)" }}>
                {targetKB > 0 ? `${resolvedQuality}%` : `${quality}%`}
              </span>
            </div>
            <input
              type="range"
              min={10}
              max={100}
              disabled={targetMime === "image/png" || targetKB > 0}
              value={quality}
              onChange={(e) => setQuality(Number(e.target.value))}
              className="w-full cursor-pointer"
            />
          </label>

          <div className="grid grid-cols-2 gap-2.5 text-xs">
            <label className="flex flex-col gap-1">
              <span style={{ color: "var(--mote-text-secondary)" }}>目标体积 KB（0 不限）</span>
              <MoteInput
                type="number"
                min={0}
                max={20000}
                value={targetKB}
                onChange={(e) => setTargetKB(Math.max(0, Number(e.target.value) || 0))}
              />
            </label>
            <label className="flex flex-col gap-1">
              <span style={{ color: "var(--mote-text-secondary)" }}>最大宽 px（0 原尺）</span>
              <MoteInput
                type="number"
                min={0}
                max={12000}
                value={maxWidth}
                onChange={(e) => setMaxWidth(Math.max(0, Number(e.target.value) || 0))}
              />
            </label>
          </div>

          <div
            className="flex items-center justify-between rounded-[10px] px-3 py-2 text-xs"
            style={{ backgroundColor: "var(--mote-surface)" }}
          >
            <span style={{ color: "var(--mote-text-secondary)" }}>抹除 EXIF / GPS 元数据</span>
            <MoteSwitch checked={stripMeta} onChange={setStripMeta} ariaLabel="抹除 EXIF 元数据" />
          </div>

          <MoteButton
            variant="soft"
            size="sm"
            icon={<Flame size={13} />}
            disabled={!activeItem || busy}
            onClick={() => void handleRunArena()}
          >
            一键启动 4 格式竞技场测速
          </MoteButton>

          {arena.length > 0 && (
            <div className="flex flex-col gap-1.5">
              <span className="text-[11px] font-medium" style={{ color: "var(--mote-text-tertiary)" }}>
                竞技场排名（点击切换该格式）
              </span>
              {arena.map((entry, idx) => (
                <button
                  key={entry.mime}
                  type="button"
                  onClick={() => setTargetMime(entry.mime)}
                  className="mote-focus-ring flex items-center justify-between rounded-[9px] px-2.5 py-2 text-xs cursor-pointer transition-colors"
                  style={{
                    backgroundColor:
                      targetMime === entry.mime ? "var(--mote-accent-soft)" : "var(--mote-surface)",
                    border:
                      targetMime === entry.mime
                        ? "1px solid var(--mote-accent-ring)"
                        : "1px solid var(--mote-border)",
                  }}
                >
                  <span className="flex items-center gap-1.5 font-medium">
                    {idx === 0 && <Sparkles size={11} style={{ color: "var(--mote-success)" }} />}
                    {entry.format}
                  </span>
                  <span className="font-mono text-[11px] tabular-nums">
                    {formatBytes(entry.sizeBytes)} ({entry.savedPct >= 0 ? `-${entry.savedPct}%` : `+${Math.abs(entry.savedPct)}%`})
                  </span>
                </button>
              ))}
            </div>
          )}
        </div>

        <div className="flex flex-col gap-2 pt-3" style={{ borderTop: "1px solid var(--mote-border)" }}>
          <MoteButton
            variant="primary"
            className="w-full"
            icon={<Gauge size={14} />}
            disabled={!previewBlob || busy}
            onClick={() => void handleSaveCurrent()}
          >
            保存当前图{previewBlob ? ` (${formatBytes(previewBlob.size)})` : ""}
          </MoteButton>
          {items.length > 1 && (
            <MoteButton
              variant="secondary"
              size="sm"
              className="w-full"
              icon={<Archive size={13} />}
              disabled={busy}
              onClick={() => void handleBatchZip()}
            >
              批量压缩全部 {items.length} 张打包 ZIP
            </MoteButton>
          )}
          <MoteButton
            variant="ghost"
            size="sm"
            className="w-full"
            icon={<Layers size={13} />}
            disabled={items.length === 0 || busy}
            onClick={() => void handleNativeGoBatch()}
          >
            改用 Go 原生引擎批量落盘
          </MoteButton>
        </div>
      </div>

      {/* 右侧画质对比主画布 */}
      <div className="flex min-w-0 flex-1 flex-col gap-3 overflow-y-auto p-4">
        {activeItem && previewUrl ? (
          <>
            <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
              <div className="flex items-center gap-2">
                <span className="font-semibold">{activeItem.name}</span>
                <MoteBadge tone="neutral">
                  {activeItem.width}×{activeItem.height}
                </MoteBadge>
              </div>
              <div className="flex items-center gap-2 font-mono tabular-nums">
                <span style={{ color: "var(--mote-text-tertiary)" }}>{formatBytes(activeItem.sizeBytes)}</span>
                <span>→</span>
                <MoteBadge tone={savedPct >= 0 ? "success" : "warning"}>
                  {previewBlob ? formatBytes(previewBlob.size) : "--"} ({savedPct >= 0 ? `-${savedPct}%` : `+${Math.abs(savedPct)}%`})
                </MoteBadge>
              </div>
            </div>
            <SplitCompareCurtain
              beforeSrc={activeItem.previewUrl}
              afterSrc={previewUrl}
              beforeLabel={`原图 · ${formatBytes(activeItem.sizeBytes)}`}
              afterLabel={`压缩后 · ${previewBlob ? formatBytes(previewBlob.size) : ""}`}
              className="h-[calc(100vh-290px)] min-h-[340px]"
            />
          </>
        ) : (
          <div
            className="flex h-full min-h-[360px] flex-col items-center justify-center gap-2 rounded-[14px] text-center text-xs"
            style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px dashed var(--mote-border-strong)", color: "var(--mote-text-secondary)" }}
          >
            <span>请从顶部点击「添加图片」、拖拽图片到窗口，或按 Ctrl+V 粘贴截图</span>
            <span style={{ color: "var(--mote-text-tertiary)" }}>支持 4 格式同屏测速、目标 KB 二分逼近、pixelmatch 差异热力图与 4× 放大镜检视</span>
          </div>
        )}
      </div>
    </div>
  );
};
