import React, { useRef, useState } from "react";
import {
  Archive,
  Crop as CropIcon,
  FlipHorizontal,
  FlipVertical,
  Maximize2,
  RotateCcw,
  RotateCw,
  Scissors,
} from "lucide-react";
import {
  CircleStencil,
  Cropper,
  RectangleStencil,
  type CropperRef,
} from "react-advanced-cropper";
import "react-advanced-cropper/dist/style.css";
import { zipSync } from "fflate";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { formatBytes } from "@mote/core-foundation";
import {
  MoteBadge,
  MoteButton,
  MoteIconButton,
  MoteInput,
  showMoteToast,
} from "@mote/core-design-system";
import {
  canvasToBlob,
  loadImageElement,
  saveBlobViaBackend,
  stripExt,
  type VisionStudioProps,
} from "../visionTypes";

interface AspectPreset {
  id: string;
  label: string;
  ratio?: number;
  outW?: number;
  outH?: number;
  circle?: boolean;
}

const ASPECT_PRESETS: readonly AspectPreset[] = [
  { id: "free", label: "自由裁剪" },
  { id: "1:1", label: "1:1 头像", ratio: 1 },
  { id: "circle", label: "圆形头像", ratio: 1, circle: true },
  { id: "16:9", label: "16:9 封面", ratio: 16 / 9 },
  { id: "4:3", label: "4:3 幻灯", ratio: 4 / 3 },
  { id: "9:16", label: "9:16 竖屏", ratio: 9 / 16 },
  { id: "id1", label: "1寸证件照", ratio: 295 / 413, outW: 295, outH: 413 },
  { id: "id2", label: "2寸证件照", ratio: 413 / 579, outW: 413, outH: 579 },
];

export const CropResizeStudio: React.FC<VisionStudioProps> = ({
  activeItem,
  onSavedOutput,
}) => {
  const env = useAppEnvironment();
  const cropperRef = useRef<CropperRef>(null);
  const [presetId, setPresetId] = useState("free");
  const [targetW, setTargetW] = useState<number>(0);
  const [targetH, setTargetH] = useState<number>(0);
  const [cornerRadius, setCornerRadius] = useState<number>(0);
  const [padPx, setPadPx] = useState<number>(0);
  const [padColor, setPadColor] = useState("#ffffff");
  const [busy, setBusy] = useState(false);

  const activePreset = ASPECT_PRESETS.find((p) => p.id === presetId) ?? ASPECT_PRESETS[0]!;

  const applyPreset = (p: AspectPreset) => {
    setPresetId(p.id);
    if (p.outW && p.outH) {
      setTargetW(p.outW);
      setTargetH(p.outH);
    } else {
      setTargetW(0);
      setTargetH(0);
    }
  };

  const buildOutputCanvas = (sourceCanvas: HTMLCanvasElement): HTMLCanvasElement => {
    const outW = targetW > 0 ? targetW : sourceCanvas.width;
    const outH = targetH > 0 ? targetH : sourceCanvas.height;
    const finalW = outW + padPx * 2;
    const finalH = outH + padPx * 2;

    const out = document.createElement("canvas");
    out.width = finalW;
    out.height = finalH;
    const ctx = out.getContext("2d")!;
    if (padPx > 0) {
      ctx.fillStyle = padColor;
      ctx.fillRect(0, 0, finalW, finalH);
    }
    ctx.save();
    if (activePreset.circle) {
      ctx.beginPath();
      ctx.arc(finalW / 2, finalH / 2, Math.min(outW, outH) / 2, 0, Math.PI * 2);
      ctx.closePath();
      ctx.clip();
    } else if (cornerRadius > 0) {
      const r = Math.min(cornerRadius, outW / 2, outH / 2);
      ctx.beginPath();
      ctx.roundRect(padPx, padPx, outW, outH, r);
      ctx.closePath();
      ctx.clip();
    }
    ctx.imageSmoothingEnabled = true;
    ctx.imageSmoothingQuality = "high";
    ctx.drawImage(sourceCanvas, padPx, padPx, outW, outH);
    ctx.restore();
    return out;
  };

  const handleExportCrop = async () => {
    if (!activeItem || !cropperRef.current) return;
    const rawCanvas = cropperRef.current.getCanvas();
    if (!rawCanvas) {
      showMoteToast("请先调整裁剪选区");
      return;
    }
    setBusy(true);
    try {
      const finalCanvas = buildOutputCanvas(rawCanvas);
      const blob = await canvasToBlob(finalCanvas, "image/png");
      const out = await saveBlobViaBackend(
        env,
        blob,
        `${stripExt(activeItem.name)}_crop_${finalCanvas.width}x${finalCanvas.height}.png`,
        activeItem.sourcePath,
        `裁剪导出完成 (${finalCanvas.width}×${finalCanvas.height} · ${formatBytes(blob.size)})`,
      );
      onSavedOutput(out);
      showMoteToast(`裁剪已保存：${out.fileName}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "裁剪导出失败");
    } finally {
      setBusy(false);
    }
  };

  const handleAutoTrim = async () => {
    if (!activeItem) return;
    setBusy(true);
    try {
      const img = await loadImageElement(activeItem.previewUrl);
      const c = document.createElement("canvas");
      c.width = img.naturalWidth;
      c.height = img.naturalHeight;
      const ctx = c.getContext("2d")!;
      ctx.drawImage(img, 0, 0);
      const { data, width, height } = ctx.getImageData(0, 0, c.width, c.height);
      const bgR = data[0]!, bgG = data[1]!, bgB = data[2]!, bgA = data[3]!;
      const isBg = (idx: number) => {
        const a = data[idx + 3]!;
        if (bgA < 10) return a < 10;
        return (
          Math.abs(data[idx]! - bgR) <= 12 &&
          Math.abs(data[idx + 1]! - bgG) <= 12 &&
          Math.abs(data[idx + 2]! - bgB) <= 12 &&
          Math.abs(a - bgA) <= 12
        );
      };
      let minX = width, minY = height, maxX = -1, maxY = -1;
      for (let y = 0; y < height; y++) {
        for (let x = 0; x < width; x++) {
          if (!isBg((y * width + x) * 4)) {
            if (x < minX) minX = x;
            if (x > maxX) maxX = x;
            if (y < minY) minY = y;
            if (y > maxY) maxY = y;
          }
        }
      }
      if (maxX < minX || maxY < minY) {
        showMoteToast("未检测到可裁除的纯色/透明留白边缘");
        return;
      }
      const tw = maxX - minX + 1;
      const th = maxY - minY + 1;
      const outCanvas = document.createElement("canvas");
      outCanvas.width = tw;
      outCanvas.height = th;
      outCanvas.getContext("2d")!.drawImage(c, minX, minY, tw, th, 0, 0, tw, th);
      const blob = await canvasToBlob(outCanvas, "image/png");
      const out = await saveBlobViaBackend(
        env,
        blob,
        `${stripExt(activeItem.name)}_trimmed.png`,
        activeItem.sourcePath,
        `自动去白边完成：${width}×${height} → ${tw}×${th}`,
      );
      onSavedOutput(out);
      showMoteToast(`自动去边完成：${tw}×${th}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "自动去边失败");
    } finally {
      setBusy(false);
    }
  };

  const handleExportSlicePack = async () => {
    if (!activeItem || !cropperRef.current) return;
    const rawCanvas = cropperRef.current.getCanvas();
    if (!rawCanvas) return;
    setBusy(true);
    try {
      const base = buildOutputCanvas(rawCanvas);
      const files: Record<string, Uint8Array> = {};
      const stem = stripExt(activeItem.name);
      for (const mult of [1, 2, 3]) {
        const w = Math.max(1, Math.round((base.width * mult) / 3));
        const h = Math.max(1, Math.round((base.height * mult) / 3));
        const c = document.createElement("canvas");
        c.width = w;
        c.height = h;
        const ctx = c.getContext("2d")!;
        ctx.imageSmoothingEnabled = true;
        ctx.imageSmoothingQuality = "high";
        ctx.drawImage(base, 0, 0, w, h);
        const b = await canvasToBlob(c, "image/png");
        files[`${stem}@${mult}x.png`] = new Uint8Array(await b.arrayBuffer());
      }
      const zipped = zipSync(files, { level: 3 });
      const copy = new Uint8Array(zipped.byteLength);
      copy.set(zipped);
      const out = await saveBlobViaBackend(
        env,
        new Blob([copy.buffer], { type: "application/zip" }),
        `${stem}_slices_1x_2x_3x.zip`,
        activeItem.sourcePath,
        "设计切图包 (@1x / @2x / @3x) 已打包导出",
      );
      onSavedOutput(out);
      showMoteToast("切图包 @1x/@2x/@3x 已导出");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "导出切图包失败");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="flex h-full min-h-0 w-full flex-col lg:flex-row">
      <div
        className="flex w-full shrink-0 flex-col justify-between gap-4 overflow-y-auto p-4 lg:w-[300px]"
        style={{ backgroundColor: "var(--mote-rail-bg)", borderRight: "1px solid var(--mote-border)" }}
      >
        <div className="flex flex-col gap-3.5">
          <div className="flex items-center justify-between">
            <span className="text-[13px] font-semibold">精准裁剪与尺寸缩放</span>
            <MoteBadge tone="accent">证件照 / 切图</MoteBadge>
          </div>

          <div className="grid grid-cols-2 gap-1.5 text-xs">
            {ASPECT_PRESETS.map((p) => (
              <button
                key={p.id}
                type="button"
                onClick={() => applyPreset(p)}
                className="mote-focus-ring rounded-[8px] px-2 py-1.5 text-left text-[11px] font-medium cursor-pointer transition-colors"
                style={{
                  backgroundColor: presetId === p.id ? "var(--mote-accent-soft)" : "var(--mote-surface)",
                  color: presetId === p.id ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                  border: presetId === p.id ? "1px solid var(--mote-accent-ring)" : "1px solid var(--mote-border)",
                }}
              >
                {p.label}
              </button>
            ))}
          </div>

          <div className="flex items-center gap-1.5">
            <MoteIconButton size="sm" title="逆时针旋转 90°" onClick={() => cropperRef.current?.rotateImage(-90)}>
              <RotateCcw size={13} />
            </MoteIconButton>
            <MoteIconButton size="sm" title="顺时针旋转 90°" onClick={() => cropperRef.current?.rotateImage(90)}>
              <RotateCw size={13} />
            </MoteIconButton>
            <MoteIconButton size="sm" title="水平镜像" onClick={() => cropperRef.current?.flipImage(true, false)}>
              <FlipHorizontal size={13} />
            </MoteIconButton>
            <MoteIconButton size="sm" title="垂直镜像" onClick={() => cropperRef.current?.flipImage(false, true)}>
              <FlipVertical size={13} />
            </MoteIconButton>
          </div>

          <div className="grid grid-cols-2 gap-2 text-xs">
            <label className="flex flex-col gap-1">
              <span style={{ color: "var(--mote-text-secondary)" }}>输出宽 px (0自动)</span>
              <MoteInput
                type="number"
                min={0}
                max={12000}
                value={targetW}
                onChange={(e) => setTargetW(Math.max(0, Number(e.target.value) || 0))}
              />
            </label>
            <label className="flex flex-col gap-1">
              <span style={{ color: "var(--mote-text-secondary)" }}>输出高 px (0自动)</span>
              <MoteInput
                type="number"
                min={0}
                max={12000}
                value={targetH}
                onChange={(e) => setTargetH(Math.max(0, Number(e.target.value) || 0))}
              />
            </label>
          </div>

          <div className="grid grid-cols-2 gap-2 text-xs">
            <label className="flex flex-col gap-1">
              <span style={{ color: "var(--mote-text-secondary)" }}>圆角半径 px</span>
              <MoteInput
                type="number"
                min={0}
                max={500}
                value={cornerRadius}
                onChange={(e) => setCornerRadius(Math.max(0, Number(e.target.value) || 0))}
              />
            </label>
            <label className="flex flex-col gap-1">
              <span style={{ color: "var(--mote-text-secondary)" }}>留白边距 px</span>
              <div className="flex items-center gap-1.5">
                <MoteInput
                  type="number"
                  min={0}
                  max={400}
                  value={padPx}
                  onChange={(e) => setPadPx(Math.max(0, Number(e.target.value) || 0))}
                />
                <input
                  type="color"
                  value={padColor}
                  onChange={(e) => setPadColor(e.target.value)}
                  className="h-8 w-8 shrink-0 cursor-pointer rounded border border-[var(--mote-border)]"
                />
              </div>
            </label>
          </div>
        </div>

        <div className="flex flex-col gap-2 pt-3" style={{ borderTop: "1px solid var(--mote-border)" }}>
          <MoteButton
            variant="primary"
            icon={<CropIcon size={14} />}
            disabled={!activeItem || busy}
            onClick={() => void handleExportCrop()}
          >
            导出裁剪结果 PNG
          </MoteButton>
          <MoteButton
            variant="secondary"
            size="sm"
            icon={<Scissors size={13} />}
            disabled={!activeItem || busy}
            onClick={() => void handleAutoTrim()}
          >
            智能去透明/纯色留白边 (Auto-Trim)
          </MoteButton>
          <MoteButton
            variant="soft"
            size="sm"
            icon={<Archive size={13} />}
            disabled={!activeItem || busy}
            onClick={() => void handleExportSlicePack()}
          >
            导出 @1x / @2x / @3x 设计切图包
          </MoteButton>
        </div>
      </div>

      <div className="flex min-w-0 flex-1 items-center justify-center overflow-hidden p-4">
        {activeItem ? (
          <div
            className="h-full min-h-[380px] w-full overflow-hidden rounded-[12px]"
            style={{ backgroundColor: "var(--mote-app-bg)", border: "1px solid var(--mote-border)" }}
          >
            <Cropper
              ref={cropperRef}
              src={activeItem.previewUrl}
              stencilComponent={activePreset.circle ? CircleStencil : RectangleStencil}
              stencilProps={{
                aspectRatio: activePreset.ratio,
              }}
              className="h-full w-full"
            />
          </div>
        ) : (
          <div
            className="flex h-full min-h-[360px] w-full flex-col items-center justify-center gap-2 rounded-[14px] text-xs"
            style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px dashed var(--mote-border-strong)", color: "var(--mote-text-secondary)" }}
          >
            <Maximize2 size={20} style={{ color: "var(--mote-text-tertiary)" }} />
            <span>请添加图片进入交互式裁剪、旋转、证件照比例与切图工坊</span>
          </div>
        )}
      </div>
    </div>
  );
};
