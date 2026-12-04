import React, { useEffect, useRef, useState } from "react";
import { Droplets, Eraser, FileText, PenTool, Save, Stamp } from "lucide-react";
import { PDFDocument } from "@cantoo/pdf-lib";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { formatBytes } from "@mote/core-foundation";
import {
  MoteBadge,
  MoteButton,
  MoteInput,
  MoteSwitch,
  showMoteToast,
} from "@mote/core-design-system";
import {
  loadPdfJs,
  readLocalBytes,
  renderPdfPageDataUrl,
  saveDocBytes,
  stripFileExt,
  type DocStudioProps,
} from "../docShared";

export const PdfWatermarkStampStudio: React.FC<DocStudioProps> = ({
  relayedFiles,
  onConsumeRelay,
  onSavedOutput,
}) => {
  const env = useAppEnvironment();
  const [pdfPath, setPdfPath] = useState("");
  const [pdfBytes, setPdfBytes] = useState<Uint8Array | null>(null);
  const [pdfName, setPdfName] = useState("");
  const [pageCount, setPageCount] = useState(0);
  const [previewImg, setPreviewImg] = useState("");
  const [busy, setBusy] = useState(false);

  // 中文全屏水印
  const [wmEnabled, setWmEnabled] = useState(true);
  const [wmText, setWmText] = useState("机密文件 · 仅供内部审阅");
  const [wmColor, setWmColor] = useState("#64748b");
  const [wmOpacity, setWmOpacity] = useState(0.24);
  const [wmSize, setWmSize] = useState(28);

  // 页眉页脚与页码
  const [headerText, setHeaderText] = useState("");
  const [footerPageNum, setFooterPageNum] = useState(true);

  // 手写签字板 + 透明骑缝章
  const signCanvasRef = useRef<HTMLCanvasElement | null>(null);
  const drawingRef = useRef(false);
  const [stampEnabled, setStampEnabled] = useState(false);
  const [stampX, setStampX] = useState(72); // %
  const [stampY, setStampY] = useState(80); // %
  const [perforatedSeal, setPerforatedSeal] = useState(false);
  const [sealTitle, setSealTitle] = useState("星尘科技有限公司");
  const [sealSub, setSealSub] = useState("合同专用章");

  const loadPdfFile = async (path: string) => {
    setBusy(true);
    try {
      const { bytes, name } = await readLocalBytes(env, path);
      const pdfjs = await loadPdfJs();
      const doc = await pdfjs.getDocument({ data: bytes.slice() }).promise;
      const { dataUrl } = await renderPdfPageDataUrl(doc, 1, 0.85);
      setPdfPath(path);
      setPdfBytes(bytes);
      setPdfName(name);
      setPageCount(doc.numPages);
      setPreviewImg(dataUrl);
      await doc.destroy();
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "读取 PDF 预览失败");
    } finally {
      setBusy(false);
    }
  };

  useEffect(() => {
    const first = relayedFiles.find((f) => f.ext === "pdf");
    if (first) {
      onConsumeRelay();
      void loadPdfFile(first.path);
    }
  }, [relayedFiles]);

  const clearSignature = () => {
    const c = signCanvasRef.current;
    if (!c) return;
    c.getContext("2d")?.clearRect(0, 0, c.width, c.height);
  };

  const renderRoundSealCanvas = (): HTMLCanvasElement => {
    const size = 320;
    const c = document.createElement("canvas");
    c.width = size;
    c.height = size;
    const ctx = c.getContext("2d")!;
    const cx = size / 2;
    const cy = size / 2;
    ctx.strokeStyle = "#dc2626";
    ctx.fillStyle = "#dc2626";
    ctx.lineWidth = 8;
    ctx.beginPath();
    ctx.arc(cx, cy, 144, 0, Math.PI * 2);
    ctx.stroke();

    // 五角星
    ctx.save();
    ctx.translate(cx, cy - 6);
    ctx.beginPath();
    for (let i = 0; i < 5; i++) {
      const a = ((18 + i * 72) * Math.PI) / 180;
      const b = ((54 + i * 72) * Math.PI) / 180;
      ctx.lineTo(Math.cos(a) * 34, -Math.sin(a) * 34);
      ctx.lineTo(Math.cos(b) * 14, -Math.sin(b) * 14);
    }
    ctx.closePath();
    ctx.fill();
    ctx.restore();

    // 环绕公司名
    const chars = Array.from(sealTitle.trim() || "专用印章");
    ctx.font = "bold 28px 'SimSun', 'Microsoft YaHei', serif";
    ctx.textAlign = "center";
    ctx.textBaseline = "middle";
    const totalArc = Math.min(Math.PI * 1.35, chars.length * 0.24);
    const startAngle = -Math.PI / 2 - totalArc / 2;
    chars.forEach((ch, idx) => {
      const ang = chars.length === 1 ? -Math.PI / 2 : startAngle + (idx / (chars.length - 1)) * totalArc;
      ctx.save();
      ctx.translate(cx + Math.cos(ang) * 110, cy + Math.sin(ang) * 110);
      ctx.rotate(ang + Math.PI / 2);
      ctx.fillText(ch, 0, 0);
      ctx.restore();
    });

    ctx.font = "bold 24px 'Microsoft YaHei', sans-serif";
    ctx.fillText(sealSub.trim(), cx, cy + 72);
    return c;
  };

  const handleApplyAndExport = async () => {
    if (!pdfBytes) {
      showMoteToast("请先选择一份 PDF 文档");
      return;
    }
    setBusy(true);
    try {
      const pdfDoc = await PDFDocument.load(pdfBytes, { ignoreEncryption: true });
      const pages = pdfDoc.getPages();
      const total = pages.length;

      // 预备透明手写签名 PNG
      let signEmbed: Awaited<ReturnType<typeof pdfDoc.embedPng>> | null = null;
      if (stampEnabled && signCanvasRef.current) {
        const signBlob = await new Promise<Blob | null>((r) => signCanvasRef.current!.toBlob(r, "image/png"));
        if (signBlob) signEmbed = await pdfDoc.embedPng(new Uint8Array(await signBlob.arrayBuffer()));
      }

      // 预备骑缝章整圆画布
      const sealCanvas = perforatedSeal ? renderRoundSealCanvas() : null;

      for (let i = 0; i < total; i++) {
        const page = pages[i]!;
        const { width, height } = page.getSize();

        // 1. 合成全页高清透明中文水印 + 页眉页脚图层（彻底支持任意中文/Emoji！）
        if ((wmEnabled && wmText.trim()) || headerText.trim() || footerPageNum) {
          const overlay = document.createElement("canvas");
          const scale = 1.5;
          overlay.width = Math.round(width * scale);
          overlay.height = Math.round(height * scale);
          const ctx = overlay.getContext("2d")!;
          ctx.scale(scale, scale);

          if (wmEnabled && wmText.trim()) {
            ctx.save();
            ctx.globalAlpha = wmOpacity;
            ctx.fillStyle = wmColor;
            ctx.font = `600 ${wmSize}px 'Microsoft YaHei', sans-serif`;
            ctx.rotate((-32 * Math.PI) / 180);
            const stepX = Math.max(200, wmText.length * wmSize * 1.25);
            const stepY = Math.max(130, wmSize * 4.5);
            for (let y = -height; y < height * 2; y += stepY) {
              for (let x = -width; x < width * 2; x += stepX) {
                ctx.fillText(wmText, x, y);
              }
            }
            ctx.restore();
          }
          if (headerText.trim()) {
            ctx.font = "11px 'Microsoft YaHei', sans-serif";
            ctx.fillStyle = "#64748b";
            ctx.textAlign = "right";
            ctx.fillText(headerText.trim(), width - 32, 26);
          }
          if (footerPageNum) {
            ctx.font = "11px 'Microsoft YaHei', sans-serif";
            ctx.fillStyle = "#64748b";
            ctx.textAlign = "center";
            ctx.fillText(`第 ${i + 1} 页 / 共 ${total} 页`, width / 2, height - 20);
          }
          const overlayBlob = await new Promise<Blob>((res, rej) =>
            overlay.toBlob((b) => (b ? res(b) : rej(new Error("编码水印图层失败"))), "image/png"),
          );
          const overlayImg = await pdfDoc.embedPng(new Uint8Array(await overlayBlob.arrayBuffer()));
          page.drawImage(overlayImg, { x: 0, y: 0, width, height });
        }

        // 2. 叠印手写签名
        if (signEmbed) {
          const sw = 135;
          const sh = 64;
          const px = (stampX / 100) * width - sw / 2;
          const py = height - (stampY / 100) * height - sh / 2;
          page.drawImage(signEmbed, { x: Math.max(0, px), y: Math.max(0, py), width: sw, height: sh });
        }

        // 3. 叠印电子骑缝章（按总页数精准竖向切片贴右侧页边！）
        if (sealCanvas) {
          const sliceW = Math.max(1, sealCanvas.width / total);
          const sc = document.createElement("canvas");
          sc.width = Math.max(1, Math.round(sliceW));
          sc.height = sealCanvas.height;
          sc.getContext("2d")!.drawImage(
            sealCanvas,
            i * sliceW,
            0,
            sliceW,
            sealCanvas.height,
            0,
            0,
            sc.width,
            sc.height,
          );
          const sBlob = await new Promise<Blob>((res, rej) =>
            sc.toBlob((b) => (b ? res(b) : rej(new Error("骑缝章切片失败"))), "image/png"),
          );
          const sImg = await pdfDoc.embedPng(new Uint8Array(await sBlob.arrayBuffer()));
          const targetH = 112;
          const targetW = targetH * (sc.width / sc.height);
          page.drawImage(sImg, {
            x: width - targetW,
            y: height * 0.42,
            width: targetW,
            height: targetH,
            opacity: 0.88,
          });
        }
      }

      const outBytes = await pdfDoc.save();
      const out = await saveDocBytes(
        env,
        outBytes,
        `${stripFileExt(pdfName)}_stamped.pdf`,
        pdfPath,
        `已完成中文水印 / 页码 / 签章与骑缝章合成 (${total} 页 · ${formatBytes(outBytes.byteLength)})`,
      );
      onSavedOutput(out);
      showMoteToast(`PDF 签章水印导出完成：${out.fileName}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "水印签章合成失败");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="flex h-full min-h-0 flex-col lg:flex-row">
      {/* 左侧参数控制区 */}
      <div
        className="flex w-full shrink-0 flex-col justify-between gap-3.5 overflow-y-auto p-4 lg:w-[330px]"
        style={{ backgroundColor: "var(--mote-rail-bg)", borderRight: "1px solid var(--mote-border)" }}
      >
        <div className="flex flex-col gap-3">
          <div className="flex items-center justify-between">
            <span className="text-[13px] font-semibold">中文水印 / 页眉页码 / 签章骑缝章</span>
            <MoteBadge tone="success">实时预览</MoteBadge>
          </div>

          <MoteButton
            variant="secondary"
            size="sm"
            icon={<FileText size={13} />}
            onClick={async () => {
              const r = await env.backend.call("host.pickFile", { title: "选择 PDF 文档" });
              if (r.path) await loadPdfFile(r.path);
            }}
          >
            {pdfName ? `${pdfName} (${pageCount}页)` : "选择本地 PDF"}
          </MoteButton>

          {/* 中文平铺水印 */}
          <div
            className="flex flex-col gap-2 rounded-[10px] p-3 text-xs"
            style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
          >
            <div className="flex items-center justify-between">
              <span className="flex items-center gap-1.5 font-semibold"><Droplets size={12} /> 全屏斜向中文水印</span>
              <MoteSwitch checked={wmEnabled} onChange={setWmEnabled} ariaLabel="启用水印" />
            </div>
            {wmEnabled && (
              <>
                <MoteInput value={wmText} onChange={(e) => setWmText(e.target.value)} placeholder="任意中文/英文/Emoji..." />
                <div className="grid grid-cols-2 gap-2 text-[11px]">
                  <label className="flex flex-col gap-0.5">
                    <span>字号 {wmSize}px</span>
                    <input type="range" min={14} max={56} value={wmSize} onChange={(e) => setWmSize(Number(e.target.value))} />
                  </label>
                  <label className="flex flex-col gap-0.5">
                    <span>透明度 {Math.round(wmOpacity * 100)}%</span>
                    <input type="range" min={5} max={75} value={Math.round(wmOpacity * 100)} onChange={(e) => setWmOpacity(Number(e.target.value) / 100)} />
                  </label>
                </div>
                <div className="flex items-center gap-2 text-[11px]">
                  <span>颜色</span>
                  <input type="color" value={wmColor} onChange={(e) => setWmColor(e.target.value)} className="h-6 w-8 cursor-pointer rounded" />
                </div>
              </>
            )}
          </div>

          {/* 页眉与自动页码 */}
          <div
            className="flex flex-col gap-2 rounded-[10px] p-3 text-xs"
            style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
          >
            <MoteInput value={headerText} onChange={(e) => setHeaderText(e.target.value)} placeholder="可选页眉文字（右上角）..." className="h-7 text-xs" />
            <div className="flex items-center justify-between text-[11px]">
              <span>页脚自动添加「第 N 页 / 共 M 页」</span>
              <MoteSwitch checked={footerPageNum} onChange={setFooterPageNum} ariaLabel="添加页码" />
            </div>
          </div>

          {/* 手写签字板 */}
          <div
            className="flex flex-col gap-2 rounded-[10px] p-3 text-xs"
            style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
          >
            <div className="flex items-center justify-between">
              <span className="flex items-center gap-1.5 font-semibold"><PenTool size={12} /> 手写电子签名</span>
              <MoteSwitch checked={stampEnabled} onChange={setStampEnabled} ariaLabel="叠加手写签名" />
            </div>
            {stampEnabled && (
              <>
                <canvas
                  ref={signCanvasRef}
                  width={260}
                  height={92}
                  onPointerDown={(e) => {
                    drawingRef.current = true;
                    const rect = e.currentTarget.getBoundingClientRect();
                    const ctx = e.currentTarget.getContext("2d")!;
                    ctx.strokeStyle = "#0f172a";
                    ctx.lineWidth = 2.6;
                    ctx.lineCap = "round";
                    ctx.beginPath();
                    ctx.moveTo(e.clientX - rect.left, e.clientY - rect.top);
                  }}
                  onPointerMove={(e) => {
                    if (!drawingRef.current) return;
                    const rect = e.currentTarget.getBoundingClientRect();
                    const ctx = e.currentTarget.getContext("2d")!;
                    ctx.lineTo(e.clientX - rect.left, e.clientY - rect.top);
                    ctx.stroke();
                  }}
                  onPointerUp={() => {
                    drawingRef.current = false;
                  }}
                  className="w-full cursor-crosshair rounded border border-[var(--mote-border)] bg-white"
                />
                <div className="flex items-center justify-between text-[11px]">
                  <span>点击右侧 PDF 预览定位落点 ({stampX}%, {stampY}%)</span>
                  <MoteButton size="sm" variant="ghost" icon={<Eraser size={11} />} onClick={clearSignature}>
                    重签
                  </MoteButton>
                </div>
              </>
            )}
          </div>

          {/* 电子骑缝章 */}
          <div
            className="flex flex-col gap-2 rounded-[10px] p-3 text-xs"
            style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
          >
            <div className="flex items-center justify-between">
              <span className="flex items-center gap-1.5 font-semibold"><Stamp size={12} /> 跨页骑缝章（自动竖切 N 页）</span>
              <MoteSwitch checked={perforatedSeal} onChange={setPerforatedSeal} ariaLabel="启用骑缝章" />
            </div>
            {perforatedSeal && (
              <div className="grid grid-cols-2 gap-1.5">
                <MoteInput value={sealTitle} onChange={(e) => setSealTitle(e.target.value)} placeholder="单位名称" className="h-7 text-xs" />
                <MoteInput value={sealSub} onChange={(e) => setSealSub(e.target.value)} placeholder="印章类型" className="h-7 text-xs" />
              </div>
            )}
          </div>
        </div>

        <MoteButton variant="primary" icon={<Save size={14} />} disabled={!pdfBytes || busy} onClick={() => void handleApplyAndExport()}>
          {busy ? "矢量合成中..." : "合成并导出成品 PDF"}
        </MoteButton>
      </div>

      {/* 右侧实时可视化预览画布 */}
      <div className="flex min-w-0 flex-1 items-center justify-center overflow-auto p-4">
        {previewImg ? (
          <div
            onClick={(e) => {
              if (!stampEnabled) return;
              const rect = e.currentTarget.getBoundingClientRect();
              setStampX(Math.round(((e.clientX - rect.left) / rect.width) * 100));
              setStampY(Math.round(((e.clientY - rect.top) / rect.height) * 100));
            }}
            className="relative inline-block max-h-[calc(100vh-200px)] overflow-hidden rounded-[10px] shadow-lg"
            style={{ border: "1px solid var(--mote-border)", cursor: stampEnabled ? "crosshair" : "default" }}
          >
            <img src={previewImg} alt="PDF 首页预览" className="max-h-[calc(100vh-200px)] w-auto select-none object-contain" />
            {wmEnabled && wmText.trim() && (
              <div className="pointer-events-none absolute inset-0 flex items-center justify-center overflow-hidden">
                <span
                  style={{ color: wmColor, opacity: wmOpacity, fontSize: `${Math.max(12, wmSize * 0.65)}px` }}
                  className="-rotate-30 font-semibold whitespace-nowrap"
                >
                  {wmText} · {wmText}
                </span>
              </div>
            )}
            {stampEnabled && (
              <div
                style={{ left: `${stampX}%`, top: `${stampY}%` }}
                className="pointer-events-none absolute -translate-x-1/2 -translate-y-1/2 rounded border border-dashed border-blue-500 bg-blue-500/10 px-2 py-0.5 text-[10px] font-medium text-blue-700"
              >
                签名落点
              </div>
            )}
            {perforatedSeal && (
              <div className="pointer-events-none absolute right-0 top-[42%] flex h-24 w-5 items-center justify-center rounded-l-full border-2 border-r-0 border-red-600 bg-red-500/15 text-[9px] font-bold text-red-700">
                骑缝
              </div>
            )}
          </div>
        ) : (
          <div
            className="flex h-full min-h-[360px] w-full items-center justify-center rounded-[14px] text-xs"
            style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px dashed var(--mote-border-strong)", color: "var(--mote-text-secondary)" }}
          >
            选择一份本地 PDF 即刻预览首页效果，支持中文/Emoji 平铺水印、手写签字定位与自动分页骑缝章
          </div>
        )}
      </div>
    </div>
  );
};
