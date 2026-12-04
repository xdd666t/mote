import React, { useEffect, useRef, useState } from "react";
import { Archive, Eye, Palette, RotateCcw, Save, Sliders } from "lucide-react";
import { zipSync } from "fflate";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { formatBytes } from "@mote/core-foundation";
import { MoteBadge, MoteButton, showMoteToast } from "@mote/core-design-system";
import {
  computeHistogram,
  DEFAULT_COLOR_PARAMS,
  FILM_PRESETS,
  renderColorAdjustedCanvas,
  type ColorAdjustParams,
  type HistogramBins,
} from "../webglColorEngine";
import {
  canvasToBlob,
  loadImageElement,
  saveBlobViaBackend,
  stripExt,
  type VisionStudioProps,
} from "../visionTypes";

const SLIDER_META: readonly { key: keyof ColorAdjustParams; label: string; min: number; max: number }[] = [
  { key: "exposure", label: "曝光", min: -100, max: 100 },
  { key: "brightness", label: "亮度", min: -100, max: 100 },
  { key: "contrast", label: "对比度", min: -100, max: 100 },
  { key: "highlights", label: "高光", min: -100, max: 100 },
  { key: "shadows", label: "阴影", min: -100, max: 100 },
  { key: "saturation", label: "饱和度", min: -100, max: 100 },
  { key: "vibrance", label: "自然饱和度", min: -100, max: 100 },
  { key: "temperature", label: "色温", min: -100, max: 100 },
  { key: "tint", label: "色调", min: -100, max: 100 },
  { key: "sharpen", label: "锐化", min: 0, max: 100 },
  { key: "vignette", label: "暗角", min: 0, max: 100 },
  { key: "grain", label: "胶片颗粒", min: 0, max: 100 },
];

export const ColorRetouchStudio: React.FC<VisionStudioProps> = ({
  items,
  activeItem,
  onSavedOutput,
}) => {
  const env = useAppEnvironment();
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const imgRef = useRef<HTMLImageElement | null>(null);
  const [params, setParams] = useState<ColorAdjustParams>({ ...DEFAULT_COLOR_PARAMS });
  const [activePreset, setActivePreset] = useState("reset");
  const [peekingOriginal, setPeekingOriginal] = useState(false);
  const [usingWebGL, setUsingWebGL] = useState(true);
  const [hist, setHist] = useState<HistogramBins | null>(null);
  const [busy, setBusy] = useState(false);

  // 加载原图元素
  useEffect(() => {
    if (!activeItem) {
      imgRef.current = null;
      return;
    }
    let cancelled = false;
    void loadImageElement(activeItem.previewUrl)
      .then((img) => {
        if (cancelled) return;
        imgRef.current = img;
        drawPreview(img, peekingOriginal ? DEFAULT_COLOR_PARAMS : params);
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [activeItem]);

  const drawPreview = (img: HTMLImageElement, p: ColorAdjustParams) => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const maxPreview = 1400;
    const scale = Math.min(1, maxPreview / Math.max(1, img.naturalWidth, img.naturalHeight));
    const w = Math.max(1, Math.round(img.naturalWidth * scale));
    const h = Math.max(1, Math.round(img.naturalHeight * scale));
    const usedGL = renderColorAdjustedCanvas(canvas, img, p, w, h);
    setUsingWebGL(usedGL);
    setHist(computeHistogram(canvas));
  };

  useEffect(() => {
    if (!imgRef.current) return;
    const raf = requestAnimationFrame(() => {
      if (imgRef.current) {
        drawPreview(imgRef.current, peekingOriginal ? DEFAULT_COLOR_PARAMS : params);
      }
    });
    return () => cancelAnimationFrame(raf);
  }, [params, peekingOriginal]);

  // 按住空格键实时对比原图
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.code === "Space" && !(e.target instanceof HTMLInputElement) && !(e.target instanceof HTMLTextAreaElement)) {
        e.preventDefault();
        setPeekingOriginal(true);
      }
    };
    const onKeyUp = (e: KeyboardEvent) => {
      if (e.code === "Space") setPeekingOriginal(false);
    };
    window.addEventListener("keydown", onKeyDown);
    window.addEventListener("keyup", onKeyUp);
    return () => {
      window.removeEventListener("keydown", onKeyDown);
      window.removeEventListener("keyup", onKeyUp);
    };
  }, []);

  const applyPreset = (id: string) => {
    const found = FILM_PRESETS.find((f) => f.id === id);
    if (!found) return;
    setActivePreset(id);
    setParams({ ...DEFAULT_COLOR_PARAMS, ...found.params });
  };

  const renderFullResBlob = async (srcUrl: string): Promise<Blob> => {
    const img = await loadImageElement(srcUrl);
    const off = document.createElement("canvas");
    renderColorAdjustedCanvas(off, img, params, img.naturalWidth, img.naturalHeight);
    return canvasToBlob(off, "image/jpeg", 0.94);
  };

  const handleSaveCurrent = async () => {
    if (!activeItem) return;
    setBusy(true);
    try {
      const blob = await renderFullResBlob(activeItem.previewUrl);
      const out = await saveBlobViaBackend(
        env,
        blob,
        `${stripExt(activeItem.name)}_${activePreset}.jpg`,
        activeItem.sourcePath,
        `调色导出完成 (${formatBytes(blob.size)})`,
      );
      onSavedOutput(out);
      showMoteToast(`已保存调色图：${out.fileName}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "导出失败");
    } finally {
      setBusy(false);
    }
  };

  const handleBatchApplyZip = async () => {
    if (items.length === 0) return;
    setBusy(true);
    try {
      const map: Record<string, Uint8Array> = {};
      for (const it of items) {
        const blob = await renderFullResBlob(it.previewUrl);
        map[`${stripExt(it.name)}_${activePreset}.jpg`] = new Uint8Array(await blob.arrayBuffer());
      }
      const zipped = zipSync(map, { level: 1 });
      const copy = new Uint8Array(zipped.byteLength);
      copy.set(zipped);
      const out = await saveBlobViaBackend(
        env,
        new Blob([copy.buffer], { type: "application/zip" }),
        `mote_retouched_${items.length}pics.zip`,
        items[0]?.sourcePath,
        `已批量应用调色预设到 ${items.length} 张图并打包 ZIP`,
      );
      onSavedOutput(out);
      showMoteToast(`批量调色 ZIP 已保存：${out.fileName}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "批量调色失败");
    } finally {
      setBusy(false);
    }
  };

  const renderHistPath = (bins: number[], maxVal: number) => {
    if (bins.length === 0 || maxVal <= 0) return "";
    const step = 240 / (bins.length - 1);
    const pts = bins.map((v, i) => `${(i * step).toFixed(1)},${(58 - (v / maxVal) * 54).toFixed(1)}`);
    return `M0,58 L${pts.join(" L")} L240,58 Z`;
  };

  const histMax = hist
    ? Math.max(1, ...hist.r, ...hist.g, ...hist.b, ...hist.luma)
    : 1;

  return (
    <div className="flex h-full min-h-0 w-full flex-col lg:flex-row">
      <div
        className="flex w-full shrink-0 flex-col justify-between gap-3 overflow-y-auto p-4 lg:w-[320px]"
        style={{ backgroundColor: "var(--mote-rail-bg)", borderRight: "1px solid var(--mote-border)" }}
      >
        <div className="flex flex-col gap-3">
          <div className="flex items-center justify-between">
            <span className="text-[13px] font-semibold">GPU 实时调色与胶片预设</span>
            <MoteBadge tone={usingWebGL ? "success" : "neutral"}>
              {usingWebGL ? "WebGL2 60fps" : "Canvas 2D"}
            </MoteBadge>
          </div>

          {/* 实时 RGB + 亮度直方图 */}
          {hist && (
            <div
              className="rounded-[10px] p-2"
              style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
            >
              <svg viewBox="0 0 240 60" className="h-14 w-full" aria-label="RGB 直方图">
                <path d={renderHistPath(hist.luma, histMax)} fill="rgba(148,163,184,0.28)" />
                <path d={renderHistPath(hist.r, histMax)} fill="rgba(239,68,68,0.28)" />
                <path d={renderHistPath(hist.g, histMax)} fill="rgba(34,197,94,0.26)" />
                <path d={renderHistPath(hist.b, histMax)} fill="rgba(59,130,246,0.28)" />
              </svg>
            </div>
          )}

          {/* 10 组胶片预设 */}
          <div className="flex flex-wrap gap-1.5">
            {FILM_PRESETS.map((preset) => (
              <button
                key={preset.id}
                type="button"
                onClick={() => applyPreset(preset.id)}
                className="mote-focus-ring rounded-full px-2.5 py-1 text-[11px] font-medium cursor-pointer transition-colors"
                style={{
                  backgroundColor:
                    activePreset === preset.id ? "var(--mote-accent-soft)" : "var(--mote-surface)",
                  color: activePreset === preset.id ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                  border:
                    activePreset === preset.id
                      ? "1px solid var(--mote-accent-ring)"
                      : "1px solid var(--mote-border)",
                }}
              >
                {preset.label}
              </button>
            ))}
          </div>

          {/* 12 维精密调色滑杆 */}
          <div className="flex flex-col gap-2">
            {SLIDER_META.map((s) => (
              <label key={s.key} className="flex flex-col gap-0.5 text-[11px]">
                <div className="flex justify-between">
                  <span style={{ color: "var(--mote-text-secondary)" }}>{s.label}</span>
                  <span className="font-mono tabular-nums" style={{ color: params[s.key] !== 0 ? "var(--mote-accent)" : "var(--mote-text-tertiary)" }}>
                    {params[s.key] > 0 ? `+${params[s.key]}` : params[s.key]}
                  </span>
                </div>
                <input
                  type="range"
                  min={s.min}
                  max={s.max}
                  value={params[s.key]}
                  onChange={(e) => {
                    setActivePreset("custom");
                    setParams((prev) => ({ ...prev, [s.key]: Number(e.target.value) }));
                  }}
                  className="w-full cursor-pointer"
                />
              </label>
            ))}
          </div>
        </div>

        <div className="flex flex-col gap-2 pt-3" style={{ borderTop: "1px solid var(--mote-border)" }}>
          <div className="flex gap-2">
            <MoteButton
              variant="secondary"
              size="sm"
              className="flex-1"
              icon={<RotateCcw size={12} />}
              onClick={() => applyPreset("reset")}
            >
              重置参数
            </MoteButton>
            <MoteButton
              variant="soft"
              size="sm"
              className="flex-1"
              icon={<Eye size={12} />}
              onMouseDown={() => setPeekingOriginal(true)}
              onMouseUp={() => setPeekingOriginal(false)}
              onMouseLeave={() => setPeekingOriginal(false)}
            >
              按住看原图 (Space)
            </MoteButton>
          </div>
          <MoteButton
            variant="primary"
            icon={<Save size={14} />}
            disabled={!activeItem || busy}
            onClick={() => void handleSaveCurrent()}
          >
            导出全分辨率调色图
          </MoteButton>
          {items.length > 1 && (
            <MoteButton
              variant="secondary"
              size="sm"
              icon={<Archive size={13} />}
              disabled={busy}
              onClick={() => void handleBatchApplyZip()}
            >
              批量套用当前调色至全部 {items.length} 张
            </MoteButton>
          )}
        </div>
      </div>

      <div className="flex min-w-0 flex-1 flex-col items-center justify-center overflow-hidden p-4">
        {activeItem ? (
          <div
            className="relative flex h-full min-h-[380px] w-full items-center justify-center overflow-hidden rounded-[12px]"
            style={{ backgroundColor: "var(--mote-app-bg)", border: "1px solid var(--mote-border)" }}
          >
            <canvas ref={canvasRef} className="max-h-full max-w-full object-contain" />
            <span className="pointer-events-none absolute left-3 top-3 rounded-full bg-black/65 px-2.5 py-0.5 text-[11px] font-medium text-white">
              {peekingOriginal ? "正在查看原图（松开恢复）" : "实时调色预览 · 按住 Space 对比原图"}
            </span>
          </div>
        ) : (
          <div
            className="flex h-full min-h-[360px] w-full flex-col items-center justify-center gap-2 rounded-[14px] text-xs"
            style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px dashed var(--mote-border-strong)", color: "var(--mote-text-secondary)" }}
          >
            <Palette size={20} style={{ color: "var(--mote-text-tertiary)" }} />
            <Sliders size={16} className="hidden" />
            <span>添加图片即刻进入 60fps WebGL2 调色与实时直方图画布</span>
          </div>
        )}
      </div>
    </div>
  );
};
