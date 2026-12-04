import React, { useEffect, useState } from "react";
import {
  Archive,
  Copy,
  Film,
  Grid,
  GripVertical,
  Layers,
  Palette,
  QrCode,
  ShieldOff,
} from "lucide-react";
import { DndContext, closestCenter, PointerSensor, useSensor, useSensors, type DragEndEvent } from "@dnd-kit/core";
import { SortableContext, arrayMove, useSortable, verticalListSortingStrategy } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import exifr from "exifr";
import { zipSync } from "fflate";
import { GIFEncoder, applyPalette, quantize } from "gifenc";
import { decompressFrames, parseGIF } from "gifuct-js";
import QRCode from "qrcode";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { formatBytes } from "@mote/core-foundation";
import {
  MoteBadge,
  MoteButton,
  MoteInput,
  MoteSegmentedTabs,
  MoteSelect,
  showMoteToast,
} from "@mote/core-design-system";
import {
  canvasToBlob,
  fetchItemBlob,
  loadImageElement,
  saveBlobViaBackend,
  stripExt,
  type VisionImageItem,
  type VisionStudioProps,
} from "../visionTypes";

type ToolboxMode = "collage" | "slicer" | "gif" | "exif";

const SortableMiniItem: React.FC<{ readonly item: VisionImageItem }> = ({ item }) => {
  const { attributes, listeners, setNodeRef, transform, transition } = useSortable({ id: item.id });
  return (
    <div
      ref={setNodeRef}
      style={{
        transform: CSS.Transform.toString(transform),
        transition,
        backgroundColor: "var(--mote-surface)",
        border: "1px solid var(--mote-border)",
      }}
      className="flex items-center gap-2 rounded-[9px] px-2 py-1.5 text-xs"
    >
      <button
        type="button"
        {...attributes}
        {...listeners}
        className="cursor-grab p-0.5 text-[var(--mote-text-tertiary)]"
        aria-label="拖拽排序"
      >
        <GripVertical size={13} />
      </button>
      <img src={item.previewUrl} alt={item.name} className="h-7 w-7 rounded object-cover" />
      <span className="min-w-0 flex-1 truncate">{item.name}</span>
      <span className="font-mono text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
        {item.width}×{item.height}
      </span>
    </div>
  );
};

export const ComposeToolboxStudio: React.FC<VisionStudioProps> = ({
  items,
  activeItem,
  avail,
  onReorderItems,
  onSavedOutput,
}) => {
  const env = useAppEnvironment();
  const [mode, setMode] = useState<ToolboxMode>("collage");
  const [busy, setBusy] = useState(false);

  // Collage state
  const [collageLayout, setCollageLayout] = useState<"vertical" | "horizontal" | "grid">("vertical");
  const [collageGap, setCollageGap] = useState(12);
  const [collageCols, setCollageCols] = useState(2);
  const [collageBg, setCollageBg] = useState("#ffffff");

  // Slicer state
  const [sliceRows, setSliceRows] = useState(3);
  const [sliceCols, setSliceCols] = useState(3);

  // GIF state
  const [gifDelayMs, setGifDelayMs] = useState(350);
  const [gifWidth, setGifWidth] = useState(640);
  const [gifFrames, setGifFrames] = useState<string[]>([]);

  // EXIF + Palette + QR state
  const [exifEntries, setExifEntries] = useState<[string, string][]>([]);
  const [paletteColors, setPaletteColors] = useState<string[]>([]);
  const [qrText, setQrText] = useState("https://github.com");
  const [qrDataUrl, setQrDataUrl] = useState("");

  const sensors = useSensors(useSensor(PointerSensor, { activationConstraint: { distance: 4 } }));

  const handleDragEnd = (event: DragEndEvent) => {
    const { active, over } = event;
    if (!over || active.id === over.id) return;
    const oldIdx = items.findIndex((i) => i.id === active.id);
    const newIdx = items.findIndex((i) => i.id === over.id);
    if (oldIdx < 0 || newIdx < 0) return;
    const nextIds = arrayMove(items.map((i) => i.id), oldIdx, newIdx);
    onReorderItems(nextIds);
  };

  // 自动提取当前图的 EXIF 与 8 色主调色板
  useEffect(() => {
    if (mode !== "exif" || !activeItem) return;
    let cancelled = false;
    void (async () => {
      try {
        const blob = await fetchItemBlob(activeItem);
        const parsed = await exifr.parse(blob, true).catch(() => null);
        if (!cancelled && parsed && typeof parsed === "object") {
          const rows = Object.entries(parsed)
            .filter(([, v]) => v !== undefined && v !== null && typeof v !== "object")
            .map(([k, v]) => [k, String(v)] as [string, string]);
          setExifEntries(rows);
        } else if (!cancelled) {
          setExifEntries([]);
        }

        // 取色板：利用 gifenc quantize 精准聚类 8 主色
        const img = await loadImageElement(activeItem.previewUrl);
        const c = document.createElement("canvas");
        c.width = 96;
        c.height = 96;
        c.getContext("2d")!.drawImage(img, 0, 0, 96, 96);
        const rgba = c.getContext("2d")!.getImageData(0, 0, 96, 96).data;
        const pal = quantize(rgba, 8);
        if (!cancelled) {
          setPaletteColors(
            pal.map(
              ([r, g, b]) =>
                `#${[r, g, b].map((n) => Math.max(0, Math.min(255, n)).toString(16).padStart(2, "0")).join("")}`,
            ),
          );
        }
      } catch {
        // ignore
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [mode, activeItem]);

  const handleBuildCollage = async () => {
    if (items.length < 2) {
      showMoteToast("请至少添加 2 张图片以拼接长图或网格");
      return;
    }
    setBusy(true);
    try {
      const imgs = await Promise.all(items.map((i) => loadImageElement(i.previewUrl)));
      const c = document.createElement("canvas");
      const ctx = c.getContext("2d")!;

      if (collageLayout === "vertical") {
        const targetW = Math.min(2400, Math.max(...imgs.map((i) => i.naturalWidth)));
        const heights = imgs.map((i) => Math.round((i.naturalHeight * targetW) / Math.max(1, i.naturalWidth)));
        const totalH = heights.reduce((a, b) => a + b, 0) + collageGap * (imgs.length + 1);
        c.width = targetW + collageGap * 2;
        c.height = totalH;
        ctx.fillStyle = collageBg;
        ctx.fillRect(0, 0, c.width, c.height);
        let y = collageGap;
        imgs.forEach((im, idx) => {
          ctx.drawImage(im, collageGap, y, targetW, heights[idx]!);
          y += heights[idx]! + collageGap;
        });
      } else if (collageLayout === "horizontal") {
        const targetH = Math.min(1800, Math.max(...imgs.map((i) => i.naturalHeight)));
        const widths = imgs.map((i) => Math.round((i.naturalWidth * targetH) / Math.max(1, i.naturalHeight)));
        const totalW = widths.reduce((a, b) => a + b, 0) + collageGap * (imgs.length + 1);
        c.width = totalW;
        c.height = targetH + collageGap * 2;
        ctx.fillStyle = collageBg;
        ctx.fillRect(0, 0, c.width, c.height);
        let x = collageGap;
        imgs.forEach((im, idx) => {
          ctx.drawImage(im, x, collageGap, widths[idx]!, targetH);
          x += widths[idx]! + collageGap;
        });
      } else {
        const cols = Math.max(1, Math.min(6, collageCols));
        const rows = Math.ceil(imgs.length / cols);
        const cell = 640;
        c.width = cols * cell + (cols + 1) * collageGap;
        c.height = rows * cell + (rows + 1) * collageGap;
        ctx.fillStyle = collageBg;
        ctx.fillRect(0, 0, c.width, c.height);
        imgs.forEach((im, idx) => {
          const r = Math.floor(idx / cols);
          const col = idx % cols;
          const x = collageGap + col * (cell + collageGap);
          const y = collageGap + r * (cell + collageGap);
          const scale = Math.max(cell / im.naturalWidth, cell / im.naturalHeight);
          const sw = cell / scale;
          const sh = cell / scale;
          ctx.drawImage(im, (im.naturalWidth - sw) / 2, (im.naturalHeight - sh) / 2, sw, sh, x, y, cell, cell);
        });
      }

      const blob = await canvasToBlob(c, "image/png");
      const out = await saveBlobViaBackend(
        env,
        blob,
        `mote_collage_${collageLayout}_${items.length}pics.png`,
        items[0]?.sourcePath,
        `拼图完成 (${c.width}×${c.height} · ${formatBytes(blob.size)})`,
      );
      onSavedOutput(out);
      showMoteToast(`拼图已导出：${out.fileName}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "拼图失败");
    } finally {
      setBusy(false);
    }
  };

  const handleSliceToZip = async () => {
    if (!activeItem) return;
    setBusy(true);
    try {
      const img = await loadImageElement(activeItem.previewUrl);
      const cellW = Math.floor(img.naturalWidth / sliceCols);
      const cellH = Math.floor(img.naturalHeight / sliceRows);
      const files: Record<string, Uint8Array> = {};
      const stem = stripExt(activeItem.name);
      let idx = 1;
      for (let r = 0; r < sliceRows; r++) {
        for (let col = 0; col < sliceCols; col++) {
          const c = document.createElement("canvas");
          c.width = cellW;
          c.height = cellH;
          c.getContext("2d")!.drawImage(img, col * cellW, r * cellH, cellW, cellH, 0, 0, cellW, cellH);
          const b = await canvasToBlob(c, "image/png");
          files[`${stem}_${String(idx).padStart(2, "0")}_r${r + 1}c${col + 1}.png`] = new Uint8Array(await b.arrayBuffer());
          idx++;
        }
      }
      const zipped = zipSync(files, { level: 3 });
      const copy = new Uint8Array(zipped.byteLength);
      copy.set(zipped);
      const out = await saveBlobViaBackend(
        env,
        new Blob([copy.buffer], { type: "application/zip" }),
        `${stem}_grid_${sliceRows}x${sliceCols}.zip`,
        activeItem.sourcePath,
        `${sliceRows}×${sliceCols} 九宫格切图 (${sliceRows * sliceCols} 张) 已打包 ZIP`,
      );
      onSavedOutput(out);
      showMoteToast(`切图 ZIP 已保存：${out.fileName}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "九宫格切图失败");
    } finally {
      setBusy(false);
    }
  };

  const handleMakeGifFromQueue = async () => {
    if (items.length < 2) {
      showMoteToast("请至少添加 2 张图片以合成动画 GIF");
      return;
    }
    setBusy(true);
    try {
      const imgs = await Promise.all(items.map((i) => loadImageElement(i.previewUrl)));
      const w = Math.min(gifWidth, Math.max(64, imgs[0]!.naturalWidth));
      const h = Math.max(64, Math.round((imgs[0]!.naturalHeight / Math.max(1, imgs[0]!.naturalWidth)) * w));
      const gif = GIFEncoder();
      const c = document.createElement("canvas");
      c.width = w;
      c.height = h;
      const ctx = c.getContext("2d")!;
      for (const im of imgs) {
        ctx.fillStyle = "#ffffff";
        ctx.fillRect(0, 0, w, h);
        ctx.drawImage(im, 0, 0, w, h);
        const rgba = ctx.getImageData(0, 0, w, h).data;
        const palette = quantize(rgba, 256);
        const index = applyPalette(rgba, palette);
        gif.writeFrame(index, w, h, { palette, delay: gifDelayMs });
      }
      gif.finish();
      const rawBytes = gif.bytes();
      const copy = new Uint8Array(rawBytes.byteLength);
      copy.set(rawBytes);
      const blob = new Blob([copy.buffer], { type: "image/gif" });
      const out = await saveBlobViaBackend(
        env,
        blob,
        `mote_anim_${items.length}frames.gif`,
        items[0]?.sourcePath,
        `已合成 ${items.length} 帧动态 GIF (${formatBytes(blob.size)})`,
      );
      onSavedOutput(out);
      showMoteToast(`GIF 动图已保存：${out.fileName}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "GIF 合成失败");
    } finally {
      setBusy(false);
    }
  };

  const handleDecomposeGif = async () => {
    if (!activeItem) return;
    setBusy(true);
    try {
      const blob = await fetchItemBlob(activeItem);
      const buf = await blob.arrayBuffer();
      const parsed = parseGIF(buf);
      const frames = decompressFrames(parsed, true);
      if (frames.length === 0) {
        showMoteToast("当前图片不是多帧 GIF 文件");
        return;
      }
      const urls: string[] = [];
      const w = parsed.lsd.width;
      const h = parsed.lsd.height;
      const comp = document.createElement("canvas");
      comp.width = w;
      comp.height = h;
      const ctx = comp.getContext("2d")!;
      for (const frame of frames.slice(0, 36)) {
        const tmp = document.createElement("canvas");
        tmp.width = frame.dims.width;
        tmp.height = frame.dims.height;
        const tctx = tmp.getContext("2d")!;
        const imgData = tctx.createImageData(frame.dims.width, frame.dims.height);
        imgData.data.set(frame.patch);
        tctx.putImageData(imgData, 0, 0);
        ctx.drawImage(tmp, frame.dims.left, frame.dims.top);
        urls.push(comp.toDataURL("image/png"));
      }
      setGifFrames(urls);
      showMoteToast(`已拆解出 ${frames.length} 帧（预览前 ${urls.length} 帧）`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "拆解 GIF 失败（请确保选中 .gif 文件）");
    } finally {
      setBusy(false);
    }
  };

  const handleScrubExifNative = async () => {
    const paths = items.map((i) => i.sourcePath).filter((p): p is string => Boolean(p));
    if (paths.length === 0) {
      showMoteToast("请先选择本地磁盘图片路径再执行 ExifTool 抹除");
      return;
    }
    setBusy(true);
    try {
      const res = (await env.backend.call("vision.scrubExif", { paths })) as unknown as {
        items: { outputPath: string; afterBytes: number }[];
        succeeded: number;
      };
      const first = res.items?.[0];
      if (first?.outputPath) {
        const regs = await env.backend.registerLocalFiles([first.outputPath]);
        onSavedOutput({
          path: first.outputPath,
          fileName: first.outputPath.split(/[\\/]/).pop() ?? "clean",
          sizeBytes: first.afterBytes,
          summary: `已抹除 ${res.succeeded} 张图片 GPS 与拍摄设备元数据`,
          fileRef: regs[0],
        });
      }
      showMoteToast(`隐私清洗完成：成功 ${res.succeeded} 张`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "隐私清洗失败");
    } finally {
      setBusy(false);
    }
  };

  const handleBuildQr = async () => {
    if (!qrText.trim()) return;
    try {
      const dataUrl = await QRCode.toDataURL(qrText, { width: 512, margin: 2, errorCorrectionLevel: "H" });
      setQrDataUrl(dataUrl);
      const res = await fetch(dataUrl);
      const blob = await res.blob();
      const out = await saveBlobViaBackend(env, blob, "mote_qrcode.png", activeItem?.sourcePath, "高清二维码 PNG 已生成");
      onSavedOutput(out);
      showMoteToast("高清二维码已保存");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "生成二维码失败");
    }
  };

  return (
    <div className="flex h-full min-h-0 w-full flex-col gap-3 overflow-y-auto p-4">
      <div className="flex items-center justify-between">
        <MoteSegmentedTabs
          variant="subtle"
          value={mode}
          onChange={setMode}
          items={[
            { id: "collage", label: "长图与拼图", icon: <Layers size={12} /> },
            { id: "slicer", label: "九宫格切图", icon: <Grid size={12} /> },
            { id: "gif", label: "GIF 合成/拆帧", icon: <Film size={12} /> },
            { id: "exif", label: "EXIF / 取色 / 二维码", icon: <Palette size={12} /> },
          ]}
        />
      </div>

      {mode === "collage" && (
        <div className="grid gap-4 lg:grid-cols-12">
          <div
            className="flex flex-col gap-3 rounded-[12px] p-4 lg:col-span-5"
            style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
          >
            <span className="text-xs font-semibold">拼接模式与间距</span>
            <MoteSelect value={collageLayout} onChange={(e) => setCollageLayout(e.target.value as "vertical" | "horizontal" | "grid")}>
              <option value="vertical">纵向拼接长图</option>
              <option value="horizontal">横向拼接长图</option>
              <option value="grid">等宽网格拼图</option>
            </MoteSelect>
            <div className="grid grid-cols-2 gap-2 text-xs">
              <label className="flex flex-col gap-1">
                <span style={{ color: "var(--mote-text-secondary)" }}>间距 px</span>
                <MoteInput type="number" min={0} max={100} value={collageGap} onChange={(e) => setCollageGap(Number(e.target.value) || 0)} />
              </label>
              {collageLayout === "grid" ? (
                <label className="flex flex-col gap-1">
                  <span style={{ color: "var(--mote-text-secondary)" }}>列数</span>
                  <MoteInput type="number" min={1} max={6} value={collageCols} onChange={(e) => setCollageCols(Math.max(1, Number(e.target.value) || 2))} />
                </label>
              ) : (
                <label className="flex flex-col gap-1">
                  <span style={{ color: "var(--mote-text-secondary)" }}>背景色</span>
                  <input type="color" value={collageBg} onChange={(e) => setCollageBg(e.target.value)} className="h-8 w-full cursor-pointer rounded" />
                </label>
              )}
            </div>
            <MoteButton variant="primary" disabled={items.length < 2 || busy} onClick={() => void handleBuildCollage()}>
              合并队列中的 {items.length} 张图片
            </MoteButton>
          </div>

          <div
            className="flex flex-col gap-2 rounded-[12px] p-4 lg:col-span-7"
            style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
          >
            <span className="text-xs font-semibold">拖拽调整拼接顺序（支持鼠标拖拽手柄）</span>
            <DndContext sensors={sensors} collisionDetection={closestCenter} onDragEnd={handleDragEnd}>
              <SortableContext items={items.map((i) => i.id)} strategy={verticalListSortingStrategy}>
                <div className="flex flex-col gap-1.5">
                  {items.map((it) => (
                    <SortableMiniItem key={it.id} item={it} />
                  ))}
                </div>
              </SortableContext>
            </DndContext>
          </div>
        </div>
      )}

      {mode === "slicer" && (
        <div className="grid gap-4 lg:grid-cols-12">
          <div
            className="flex flex-col gap-3 rounded-[12px] p-4 lg:col-span-4"
            style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
          >
            <span className="text-xs font-semibold">M × N 均匀宫格切图</span>
            <div className="grid grid-cols-2 gap-2 text-xs">
              <label className="flex flex-col gap-1">
                <span>行数 (Rows)</span>
                <MoteInput type="number" min={1} max={8} value={sliceRows} onChange={(e) => setSliceRows(Math.max(1, Math.min(8, Number(e.target.value) || 3)))} />
              </label>
              <label className="flex flex-col gap-1">
                <span>列数 (Cols)</span>
                <MoteInput type="number" min={1} max={8} value={sliceCols} onChange={(e) => setSliceCols(Math.max(1, Math.min(8, Number(e.target.value) || 3)))} />
              </label>
            </div>
            <div className="flex flex-wrap gap-1.5">
              {[[3, 3, "朋友圈 9 宫格"], [2, 2, "4 宫格"], [1, 3, "3 联横图"], [3, 1, "3 联长图"]].map(([r, c, label]) => (
                <MoteButton
                  key={String(label)}
                  size="sm"
                  variant="soft"
                  onClick={() => {
                    setSliceRows(Number(r));
                    setSliceCols(Number(c));
                  }}
                >
                  {label}
                </MoteButton>
              ))}
            </div>
            <MoteButton variant="primary" icon={<Archive size={14} />} disabled={!activeItem || busy} onClick={() => void handleSliceToZip()}>
              切分为 {sliceRows * sliceCols} 张并导出 ZIP
            </MoteButton>
          </div>

          <div
            className="flex items-center justify-center rounded-[12px] p-4 lg:col-span-8"
            style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
          >
            {activeItem ? (
              <div className="relative inline-block max-h-[380px] overflow-hidden rounded-[8px]">
                <img src={activeItem.previewUrl} alt={activeItem.name} className="max-h-[380px] object-contain" />
                <div
                  className="pointer-events-none absolute inset-0 grid"
                  style={{
                    gridTemplateRows: `repeat(${sliceRows}, 1fr)`,
                    gridTemplateColumns: `repeat(${sliceCols}, 1fr)`,
                  }}
                >
                  {Array.from({ length: sliceRows * sliceCols }).map((_, i) => (
                    <div key={i} className="border border-dashed border-white/85 shadow-inner" />
                  ))}
                </div>
              </div>
            ) : (
              <span className="text-xs" style={{ color: "var(--mote-text-tertiary)" }}>请先选中图片</span>
            )}
          </div>
        </div>
      )}

      {mode === "gif" && (
        <div className="grid gap-4 lg:grid-cols-12">
          <div
            className="flex flex-col gap-3 rounded-[12px] p-4 lg:col-span-5"
            style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
          >
            <span className="text-xs font-semibold">多图合成动态 GIF (gifenc)</span>
            <div className="grid grid-cols-2 gap-2 text-xs">
              <label className="flex flex-col gap-1">
                <span>帧间隔 ms</span>
                <MoteInput type="number" min={50} max={3000} value={gifDelayMs} onChange={(e) => setGifDelayMs(Math.max(50, Number(e.target.value) || 350))} />
              </label>
              <label className="flex flex-col gap-1">
                <span>导出宽 px</span>
                <MoteInput type="number" min={120} max={1280} value={gifWidth} onChange={(e) => setGifWidth(Math.max(120, Number(e.target.value) || 640))} />
              </label>
            </div>
            <MoteButton variant="primary" disabled={items.length < 2 || busy} onClick={() => void handleMakeGifFromQueue()}>
              将队列 {items.length} 张合成为 GIF
            </MoteButton>
            <div className="my-1" style={{ borderTop: "1px solid var(--mote-border)" }} />
            <MoteButton variant="secondary" size="sm" disabled={!activeItem || busy} onClick={() => void handleDecomposeGif()}>
              拆解当前 GIF 逐帧预览 (gifuct-js)
            </MoteButton>
          </div>

          <div
            className="flex flex-col gap-2 rounded-[12px] p-4 lg:col-span-7"
            style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
          >
            <span className="text-xs font-semibold">拆解帧预览 ({gifFrames.length})</span>
            {gifFrames.length > 0 ? (
              <div className="grid grid-cols-4 gap-2 sm:grid-cols-6">
                {gifFrames.map((src, i) => (
                  <div key={i} className="flex flex-col items-center gap-1 rounded-[8px] border border-[var(--mote-border)] p-1">
                    <img src={src} alt={`frame-${i + 1}`} className="h-16 w-full object-contain" />
                    <span className="font-mono text-[10px]">#{i + 1}</span>
                  </div>
                ))}
              </div>
            ) : (
              <span className="py-12 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
                点击「拆解当前 GIF」查看全部逐帧画面，或在左侧将队列多图合成为动态 GIF
              </span>
            )}
          </div>
        </div>
      )}

      {mode === "exif" && (
        <div className="grid gap-4 lg:grid-cols-12">
          <div
            className="flex flex-col gap-3 rounded-[12px] p-4 lg:col-span-6"
            style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
          >
            <div className="flex items-center justify-between">
              <span className="text-xs font-semibold">深度 EXIF / GPS 元数据审查与抹除</span>
              <MoteBadge tone={avail.exifToolReady ? "success" : "neutral"}>
                {avail.exifToolReady ? "ExifTool 无损引擎" : "内置剥离"}
              </MoteBadge>
            </div>
            <div
              className="max-h-[240px] overflow-y-auto rounded-[10px] p-2.5 text-xs"
              style={{ backgroundColor: "var(--mote-surface-subtle)" }}
            >
              {exifEntries.length === 0 ? (
                <div className="py-6 text-center" style={{ color: "var(--mote-text-tertiary)" }}>
                  当前图片未检出 EXIF / GPS 拍摄信息
                </div>
              ) : (
                exifEntries.map(([k, v]) => (
                  <div key={k} className="flex justify-between gap-3 py-1" style={{ borderBottom: "1px solid var(--mote-border)" }}>
                    <span style={{ color: "var(--mote-text-tertiary)" }}>{k}</span>
                    <span className="truncate font-mono">{v}</span>
                  </div>
                ))
              )}
            </div>
            <MoteButton variant="primary" size="sm" icon={<ShieldOff size={13} />} disabled={items.length === 0 || busy} onClick={() => void handleScrubExifNative()}>
              一键无损剥离队列图片全部隐私元数据
            </MoteButton>
          </div>

          <div className="flex flex-col gap-4 lg:col-span-6">
            <div
              className="flex flex-col gap-2.5 rounded-[12px] p-4"
              style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
            >
              <span className="text-xs font-semibold">8 主色调色板提取（点击复制 HEX）</span>
              <div className="grid grid-cols-4 gap-2">
                {paletteColors.map((hex) => (
                  <button
                    key={hex}
                    type="button"
                    onClick={() => {
                      void env.backend.call("host.writeClipboard", { text: hex });
                      showMoteToast(`已复制色值 ${hex}`);
                    }}
                    className="mote-focus-ring flex items-center gap-1.5 rounded-[8px] p-1.5 text-[11px] font-mono cursor-pointer"
                    style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
                  >
                    <span className="h-4 w-4 shrink-0 rounded" style={{ backgroundColor: hex }} />
                    <span>{hex}</span>
                  </button>
                ))}
              </div>
            </div>

            <div
              className="flex flex-col gap-2.5 rounded-[12px] p-4"
              style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
            >
              <span className="flex items-center gap-1.5 text-xs font-semibold">
                <QrCode size={13} /> 高容错二维码生成
              </span>
              <div className="flex gap-2">
                <MoteInput value={qrText} onChange={(e) => setQrText(e.target.value)} placeholder="输入网址或文本..." className="flex-1 text-xs" />
                <MoteButton variant="soft" size="sm" onClick={() => void handleBuildQr()}>
                  生成并保存
                </MoteButton>
              </div>
              {qrDataUrl && (
                <div className="flex items-center gap-3 pt-1">
                  <img src={qrDataUrl} alt="QR" className="h-24 w-24 rounded border border-[var(--mote-border)]" />
                  <MoteButton
                    size="sm"
                    variant="ghost"
                    icon={<Copy size={12} />}
                    onClick={() => {
                      void env.backend.call("host.writeClipboard", { text: qrText });
                      showMoteToast("已复制二维码文本");
                    }}
                  >
                    复制内容
                  </MoteButton>
                </div>
              )}
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
