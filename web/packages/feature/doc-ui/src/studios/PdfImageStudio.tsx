import React, { useEffect, useState } from "react";
import { Archive, CreditCard, FileImage, FileText, GripVertical, Images, Plus, Trash2 } from "lucide-react";
import { DndContext, closestCenter, PointerSensor, useSensor, useSensors, type DragEndEvent } from "@dnd-kit/core";
import { SortableContext, arrayMove, useSortable, verticalListSortingStrategy } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { PDFDocument } from "@cantoo/pdf-lib";
import { zipSync } from "fflate";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { classifyFileExt, formatBytes } from "@mote/core-foundation";
import {
  MoteBadge,
  MoteButton,
  MoteIconButton,
  MoteInput,
  MoteSegmentedTabs,
  MoteSelect,
  showMoteToast,
} from "@mote/core-design-system";
import {
  loadPdfJs,
  readLocalBytes,
  saveDocBytes,
  stripFileExt,
  type DocStudioProps,
} from "../docShared";

interface QueuedImg {
  id: string;
  name: string;
  previewUrl: string;
  sourcePath?: string;
}

const SortableImgRow: React.FC<{
  readonly item: QueuedImg;
  readonly onRemove: (id: string) => void;
}> = ({ item, onRemove }) => {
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
      className="flex items-center gap-2 rounded-[9px] px-2.5 py-1.5 text-xs"
    >
      <button type="button" {...attributes} {...listeners} className="cursor-grab text-[var(--mote-text-tertiary)]" aria-label="拖拽排序">
        <GripVertical size={13} />
      </button>
      <img src={item.previewUrl} alt={item.name} className="h-9 w-9 rounded object-cover" />
      <span className="min-w-0 flex-1 truncate">{item.name}</span>
      <MoteIconButton size="sm" title="移除" onClick={() => onRemove(item.id)}>
        <Trash2 size={12} />
      </MoteIconButton>
    </div>
  );
};

export const PdfImageStudio: React.FC<DocStudioProps> = ({
  relayedFiles,
  onConsumeRelay,
  onSavedOutput,
}) => {
  const env = useAppEnvironment();
  const [mode, setMode] = useState<"pdf2img" | "img2pdf" | "idcard">("pdf2img");
  const [busy, setBusy] = useState(false);

  // PDF -> Image
  const [pdfPath, setPdfPath] = useState("");
  const [dpi, setDpi] = useState(150);
  const [imgFmt, setImgFmt] = useState<"png" | "jpeg" | "webp">("png");
  const [longImage, setLongImage] = useState(false);

  // Image -> PDF
  const [imgs, setImgs] = useState<QueuedImg[]>([]);

  // ID Card A4
  const [idFront, setIdFront] = useState<string>("");
  const [idBack, setIdBack] = useState<string>("");
  const [idWatermark, setIdWatermark] = useState("仅限办理入职/签约业务使用，他用无效");

  const sensors = useSensors(useSensor(PointerSensor, { activationConstraint: { distance: 4 } }));

  useEffect(() => {
    if (relayedFiles.length === 0) return;
    const pdfs = relayedFiles.filter((f) => f.ext === "pdf");
    const pictures = relayedFiles.filter((f) => classifyFileExt(f.ext) === "image");
    if (pdfs[0]) {
      setPdfPath(pdfs[0].path);
      setMode("pdf2img");
      onConsumeRelay();
    } else if (pictures.length > 0) {
      setMode("img2pdf");
      setImgs((prev) => [
        ...prev,
        ...pictures.map((p) => ({
          id: `rel-${p.token}`,
          name: p.name,
          previewUrl: env.backend.resolveStreamUrl(p),
          sourcePath: p.path,
        })),
      ]);
      onConsumeRelay();
    }
  }, [relayedFiles, env]);

  const handleRenderPdfToImages = async () => {
    if (!pdfPath.trim()) {
      showMoteToast("请先选择源 PDF");
      return;
    }
    setBusy(true);
    try {
      const { bytes, name } = await readLocalBytes(env, pdfPath);
      const pdfjs = await loadPdfJs();
      const doc = await pdfjs.getDocument({ data: bytes.slice() }).promise;
      const scale = dpi / 72;
      const mime = imgFmt === "png" ? "image/png" : imgFmt === "webp" ? "image/webp" : "image/jpeg";
      const ext = imgFmt === "jpeg" ? "jpg" : imgFmt;

      if (longImage) {
        const canvases: HTMLCanvasElement[] = [];
        let maxW = 0;
        let totalH = 0;
        for (let i = 1; i <= doc.numPages; i++) {
          const page = await doc.getPage(i);
          const vp = page.getViewport({ scale });
          const c = document.createElement("canvas");
          c.width = Math.round(vp.width);
          c.height = Math.round(vp.height);
          const ctx = c.getContext("2d")!;
          ctx.fillStyle = "#ffffff";
          ctx.fillRect(0, 0, c.width, c.height);
          await page.render({ canvasContext: ctx, viewport: vp }).promise;
          canvases.push(c);
          maxW = Math.max(maxW, c.width);
          totalH += c.height;
        }
        await doc.destroy();

        const maxSafeH = 16000;
        const shrink = totalH > maxSafeH ? maxSafeH / totalH : 1;
        const stitch = document.createElement("canvas");
        stitch.width = Math.max(1, Math.round(maxW * shrink));
        stitch.height = Math.max(1, Math.round(totalH * shrink));
        const sctx = stitch.getContext("2d")!;
        sctx.fillStyle = "#ffffff";
        sctx.fillRect(0, 0, stitch.width, stitch.height);
        let y = 0;
        for (const c of canvases) {
          const dw = Math.round(c.width * shrink);
          const dh = Math.round(c.height * shrink);
          sctx.drawImage(c, 0, y, dw, dh);
          y += dh;
        }
        const blob = await new Promise<Blob>((res, rej) =>
          stitch.toBlob((b) => (b ? res(b) : rej(new Error("编码失败"))), mime, 0.9),
        );
        const out = await saveDocBytes(
          env,
          blob,
          `${stripFileExt(name)}_long.${ext}`,
          pdfPath,
          `PDF ${canvases.length} 页拼合长图完成 (${stitch.width}×${stitch.height})`,
        );
        onSavedOutput(out);
        showMoteToast(`PDF 长图已导出：${out.fileName}`);
      } else {
        const filesMap: Record<string, Uint8Array> = {};
        const stem = stripFileExt(name);
        for (let i = 1; i <= doc.numPages; i++) {
          const page = await doc.getPage(i);
          const vp = page.getViewport({ scale });
          const c = document.createElement("canvas");
          c.width = Math.round(vp.width);
          c.height = Math.round(vp.height);
          const ctx = c.getContext("2d")!;
          ctx.fillStyle = "#ffffff";
          ctx.fillRect(0, 0, c.width, c.height);
          await page.render({ canvasContext: ctx, viewport: vp }).promise;
          const blob = await new Promise<Blob>((res, rej) =>
            c.toBlob((b) => (b ? res(b) : rej(new Error("编码失败"))), mime, 0.92),
          );
          filesMap[`${stem}_p${String(i).padStart(3, "0")}.${ext}`] = new Uint8Array(await blob.arrayBuffer());
        }
        await doc.destroy();
        const zipped = zipSync(filesMap, { level: 1 });
        const copy = new Uint8Array(zipped.byteLength);
        copy.set(zipped);
        const out = await saveDocBytes(
          env,
          copy,
          `${stem}_${dpi}dpi_images.zip`,
          pdfPath,
          `PDF 逐页渲染为 ${Object.keys(filesMap).length} 张 ${dpi} DPI 图片并打包 ZIP`,
        );
        onSavedOutput(out);
        showMoteToast(`渲染 ZIP 已保存：${out.fileName}`);
      }
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "PDF 转图片失败");
    } finally {
      setBusy(false);
    }
  };

  const handlePickQueueImages = async () => {
    const res = await env.backend.call("host.pickFiles", {
      title: "选择多张图片合成 PDF",
      extensions: ["png", "jpg", "jpeg", "webp"],
    });
    if (res.paths.length === 0) return;
    const refs = await env.backend.registerLocalFiles(res.paths);
    setImgs((prev) => [
      ...prev,
      ...refs.map((r) => ({
        id: `img-${r.token}`,
        name: r.name,
        previewUrl: env.backend.resolveStreamUrl(r),
        sourcePath: r.path,
      })),
    ]);
  };

  const handleBuildImagesPdf = async () => {
    if (imgs.length === 0) return;
    setBusy(true);
    try {
      const pdfDoc = await PDFDocument.create();
      for (const item of imgs) {
        const imgEl = await new Promise<HTMLImageElement>((res, rej) => {
          const i = new Image();
          i.crossOrigin = "anonymous";
          i.onload = () => res(i);
          i.onerror = () => rej(new Error(`加载 ${item.name} 失败`));
          i.src = item.previewUrl;
        });
        const c = document.createElement("canvas");
        c.width = imgEl.naturalWidth;
        c.height = imgEl.naturalHeight;
        const ctx = c.getContext("2d")!;
        ctx.fillStyle = "#ffffff";
        ctx.fillRect(0, 0, c.width, c.height);
        ctx.drawImage(imgEl, 0, 0);
        const jpgBlob = await new Promise<Blob>((res, rej) =>
          c.toBlob((b) => (b ? res(b) : rej(new Error("编码 JPG 失败"))), "image/jpeg", 0.92),
        );
        const embedded = await pdfDoc.embedJpg(new Uint8Array(await jpgBlob.arrayBuffer()));
        const a4W = 595.28;
        const a4H = 841.89;
        const page = pdfDoc.addPage([a4W, a4H]);
        const scale = Math.min((a4W - 48) / embedded.width, (a4H - 48) / embedded.height);
        const dw = embedded.width * scale;
        const dh = embedded.height * scale;
        page.drawImage(embedded, { x: (a4W - dw) / 2, y: (a4H - dh) / 2, width: dw, height: dh });
      }
      const bytes = await pdfDoc.save();
      const out = await saveDocBytes(
        env,
        bytes,
        `mote_images_${imgs.length}p.pdf`,
        imgs[0]?.sourcePath,
        `已将 ${imgs.length} 张图片排版为标准 A4 PDF (${formatBytes(bytes.byteLength)})`,
      );
      onSavedOutput(out);
      showMoteToast(`合成 PDF 完成：${out.fileName}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "图片合成 PDF 失败");
    } finally {
      setBusy(false);
    }
  };

  const handleBuildIdCardA4 = async () => {
    if (!idFront || !idBack) {
      showMoteToast("请分别选择身份证正面与反面照片");
      return;
    }
    setBusy(true);
    try {
      const load = (src: string) =>
        new Promise<HTMLImageElement>((res, rej) => {
          const i = new Image();
          i.crossOrigin = "anonymous";
          i.onload = () => res(i);
          i.onerror = () => rej(new Error("加载证件照片失败"));
          i.src = src;
        });
      const [frontImg, backImg] = await Promise.all([load(idFront), load(idBack)]);
      // 300 DPI 标准 A4 (2480 x 3508) → 高清排版 1240 x 1754
      const c = document.createElement("canvas");
      c.width = 1240;
      c.height = 1754;
      const ctx = c.getContext("2d")!;
      ctx.fillStyle = "#ffffff";
      ctx.fillRect(0, 0, c.width, c.height);

      // 身份证真实比例 85.6mm × 54mm -> A4 宽 210mm 约占 506px × 319px
      const cardW = 520;
      const cardH = 328;
      const cx = Math.round((c.width - cardW) / 2);
      ctx.drawImage(frontImg, cx, 360, cardW, cardH);
      ctx.strokeStyle = "#cbd5e1";
      ctx.lineWidth = 2;
      ctx.strokeRect(cx, 360, cardW, cardH);

      ctx.drawImage(backImg, cx, 920, cardW, cardH);
      ctx.strokeRect(cx, 920, cardW, cardH);

      if (idWatermark.trim()) {
        ctx.save();
        ctx.font = "600 28px 'Microsoft YaHei', sans-serif";
        ctx.fillStyle = "rgba(100, 116, 139, 0.28)";
        ctx.rotate((-28 * Math.PI) / 180);
        for (let y = -400; y < 2200; y += 220) {
          for (let x = -600; x < 1800; x += 520) {
            ctx.fillText(idWatermark.trim(), x, y);
          }
        }
        ctx.restore();
      }

      const jpgBlob = await new Promise<Blob>((res, rej) =>
        c.toBlob((b) => (b ? res(b) : rej(new Error("生成失败"))), "image/jpeg", 0.94),
      );
      const pdfDoc = await PDFDocument.create();
      const embedded = await pdfDoc.embedJpg(new Uint8Array(await jpgBlob.arrayBuffer()));
      const page = pdfDoc.addPage([595.28, 841.89]);
      page.drawImage(embedded, { x: 0, y: 0, width: 595.28, height: 841.89 });
      const bytes = await pdfDoc.save();
      const out = await saveDocBytes(env, bytes, "id_card_a4_watermarked.pdf", undefined, "证件正反面 1:1 A4 防盗水印复印件 PDF 已生成");
      onSavedOutput(out);
      showMoteToast("证件 A4 复印件 PDF 已保存");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "生成证件 A4 失败");
    } finally {
      setBusy(false);
    }
  };

  const handleDragEnd = (e: DragEndEvent) => {
    const { active, over } = e;
    if (!over || active.id === over.id) return;
    const oldIdx = imgs.findIndex((i) => i.id === active.id);
    const newIdx = imgs.findIndex((i) => i.id === over.id);
    if (oldIdx < 0 || newIdx < 0) return;
    setImgs((prev) => arrayMove(prev, oldIdx, newIdx));
  };

  return (
    <div className="flex h-full min-h-0 flex-col gap-3 overflow-y-auto p-4">
      <MoteSegmentedTabs
        variant="subtle"
        value={mode}
        onChange={setMode}
        items={[
          { id: "pdf2img", label: "PDF 渲染转图片 / 长图", icon: <Images size={12} /> },
          { id: "img2pdf", label: "多图排版合成 A4 PDF", icon: <FileImage size={12} /> },
          { id: "idcard", label: "身份证正反面 A4 + 中文防盗水印", icon: <CreditCard size={12} /> },
        ]}
      />

      {mode === "pdf2img" && (
        <div
          className="flex flex-col gap-4 rounded-[12px] p-4"
          style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
        >
          <div className="flex flex-wrap items-center gap-2">
            <MoteButton
              variant="secondary"
              size="sm"
              icon={<FileText size={13} />}
              onClick={async () => {
                const r = await env.backend.call("host.pickFile", { title: "选择 PDF 文件" });
                if (r.path) setPdfPath(r.path);
              }}
            >
              选择 PDF
            </MoteButton>
            <MoteInput value={pdfPath} onChange={(e) => setPdfPath(e.target.value)} placeholder="本地 PDF 绝对路径..." className="flex-1 text-xs" />
          </div>
          <div className="grid gap-3 text-xs sm:grid-cols-3">
            <label className="flex flex-col gap-1">
              <span>渲染清晰度 DPI</span>
              <MoteSelect value={String(dpi)} onChange={(e) => setDpi(Number(e.target.value))}>
                <option value="100">100 DPI（快速预览）</option>
                <option value="150">150 DPI（高清阅读）</option>
                <option value="200">200 DPI（打印推荐）</option>
                <option value="300">300 DPI（印刷超清）</option>
              </MoteSelect>
            </label>
            <label className="flex flex-col gap-1">
              <span>输出格式</span>
              <MoteSelect value={imgFmt} onChange={(e) => setImgFmt(e.target.value as "png" | "jpeg" | "webp")}>
                <option value="png">PNG（无损锐利）</option>
                <option value="jpeg">JPEG（小体积）</option>
                <option value="webp">WebP（高压缩）</option>
              </MoteSelect>
            </label>
            <label className="flex flex-col gap-1">
              <span>导出方式</span>
              <MoteSelect value={longImage ? "long" : "zip"} onChange={(e) => setLongImage(e.target.value === "long")}>
                <option value="zip">逐页导出打包 ZIP</option>
                <option value="long">垂直拼接为单张长图（自动 16000px 保护）</option>
              </MoteSelect>
            </label>
          </div>
          <div className="flex flex-wrap gap-2">
            <MoteButton variant="primary" icon={<Archive size={14} />} disabled={!pdfPath.trim() || busy} onClick={() => void handleRenderPdfToImages()}>
              {busy ? "逐页渲染中..." : longImage ? "渲染并拼合长图" : "逐页渲染并导出 ZIP"}
            </MoteButton>
            <MoteButton
              variant="secondary"
              disabled={!pdfPath.trim() || busy}
              onClick={async () => {
                setBusy(true);
                try {
                  const res = (await env.backend.call("doc.extractPDFImages", { inputPath: pdfPath })) as { outputPath: string; detail: string };
                  onSavedOutput({ path: res.outputPath, fileName: "extracted_images", sizeBytes: 0, summary: res.detail });
                  showMoteToast("已无损提取 PDF 内嵌原图");
                } catch (err) {
                  showMoteToast(err instanceof Error ? err.message : "提取失败");
                } finally {
                  setBusy(false);
                }
              }}
            >
              改用 Go pdfcpu 无损提取内嵌原图
            </MoteButton>
          </div>
        </div>
      )}

      {mode === "img2pdf" && (
        <div
          className="flex flex-col gap-3 rounded-[12px] p-4"
          style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
        >
          <div className="flex items-center justify-between">
            <MoteButton variant="secondary" size="sm" icon={<Plus size={13} />} onClick={() => void handlePickQueueImages()}>
              添加图片 ({imgs.length})
            </MoteButton>
            <MoteButton variant="primary" size="sm" disabled={imgs.length === 0 || busy} onClick={() => void handleBuildImagesPdf()}>
              合成为标准 A4 PDF
            </MoteButton>
          </div>
          <DndContext sensors={sensors} collisionDetection={closestCenter} onDragEnd={handleDragEnd}>
            <SortableContext items={imgs.map((i) => i.id)} strategy={verticalListSortingStrategy}>
              <div className="flex flex-col gap-1.5">
                {imgs.map((it) => (
                  <SortableImgRow key={it.id} item={it} onRemove={(id) => setImgs((prev) => prev.filter((x) => x.id !== id))} />
                ))}
              </div>
            </SortableContext>
          </DndContext>
        </div>
      )}

      {mode === "idcard" && (
        <div className="grid gap-4 lg:grid-cols-12">
          <div
            className="flex flex-col gap-3 rounded-[12px] p-4 lg:col-span-5"
            style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
          >
            <div className="flex items-center justify-between">
              <span className="text-xs font-semibold">身份证 1:1 A4 防盗水印排版</span>
              <MoteBadge tone="success">支持任意中文</MoteBadge>
            </div>
            <div className="grid grid-cols-2 gap-2">
              <MoteButton
                variant="secondary"
                size="sm"
                onClick={async () => {
                  const r = await env.backend.call("host.pickFile", { title: "选择身份证人像面" });
                  if (r.path) {
                    const refs = await env.backend.registerLocalFiles([r.path]);
                    if (refs[0]) setIdFront(env.backend.resolveStreamUrl(refs[0]));
                  }
                }}
              >
                {idFront ? "更换人像面 ✓" : "选择人像面"}
              </MoteButton>
              <MoteButton
                variant="secondary"
                size="sm"
                onClick={async () => {
                  const r = await env.backend.call("host.pickFile", { title: "选择身份证国徽面" });
                  if (r.path) {
                    const refs = await env.backend.registerLocalFiles([r.path]);
                    if (refs[0]) setIdBack(env.backend.resolveStreamUrl(refs[0]));
                  }
                }}
              >
                {idBack ? "更换国徽面 ✓" : "选择国徽面"}
              </MoteButton>
            </div>
            <label className="flex flex-col gap-1 text-xs">
              <span>防盗斜向声明水印</span>
              <MoteInput value={idWatermark} onChange={(e) => setIdWatermark(e.target.value)} />
            </label>
            <MoteButton variant="primary" disabled={!idFront || !idBack || busy} onClick={() => void handleBuildIdCardA4()}>
              生成可直接打印的 A4 PDF 复印件
            </MoteButton>
          </div>

          <div
            className="flex items-center justify-center rounded-[12px] p-4 lg:col-span-7"
            style={{ backgroundColor: "var(--mote-app-bg)", border: "1px solid var(--mote-border)" }}
          >
            <div className="relative flex h-[380px] w-[268px] flex-col items-center justify-center gap-6 overflow-hidden rounded bg-white p-6 shadow-md">
              <div className="flex h-24 w-40 items-center justify-center overflow-hidden rounded border border-slate-200 bg-slate-50 text-[11px] text-slate-400">
                {idFront ? <img src={idFront} alt="正面" className="h-full w-full object-cover" /> : "人像面"}
              </div>
              <div className="flex h-24 w-40 items-center justify-center overflow-hidden rounded border border-slate-200 bg-slate-50 text-[11px] text-slate-400">
                {idBack ? <img src={idBack} alt="反面" className="h-full w-full object-cover" /> : "国徽面"}
              </div>
              {idWatermark && (
                <div className="pointer-events-none absolute inset-0 flex items-center justify-center">
                  <span className="-rotate-25 text-center text-[11px] font-semibold text-slate-500/45">{idWatermark}</span>
                </div>
              )}
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
