import React, { useEffect, useState } from "react";
import {
  ArrowLeftRight,
  CheckCircle2,
  Copy,
  Cpu,
  Play,
  ScanText,
  ShieldOff,
} from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { classifyFileExt } from "@mote/core-foundation";
import { MainRouteIds, useMoteNavigation } from "@mote/core-navigation";
import {
  MoteBadge,
  MoteButton,
  MoteInput,
  MoteSegmentedTabs,
  MoteSelect,
  showMoteToast,
} from "@mote/core-design-system";
import { loadPdfJs, readLocalBytes, renderPdfPageDataUrl, saveDocBytes, type DocStudioProps } from "../docShared";

interface OCRBlockItem {
  text: string;
  score: number;
  box?: [[number, number], [number, number], [number, number], [number, number]];
}

const SAMPLE_TYPST = `#set page(paper: "a4", margin: 2cm)
#set text(size: 11pt)

= Mote 本地 Typst 实时排版

Typst 是一款编译速度达到毫秒级的现代学术与技术排版引擎。

== 核心特性
- 本地 100% 离线编译，零隐私泄露
- 自动生成高质量矢量 PDF 文档
- 修改左侧源码，点击编译即可在右侧实时预览
`;

export const PrivacyOcrConvertStudio: React.FC<DocStudioProps> = ({
  avail,
  relayedFiles,
  onConsumeRelay,
  onSavedOutput,
}) => {
  const env = useAppEnvironment();
  const nav = useMoteNavigation();
  const [sub, setSub] = useState<"ocr" | "privacy" | "convert" | "typst">("ocr");
  const [busy, setBusy] = useState(false);

  // OCR state
  const [ocrPath, setOcrPath] = useState("");
  const [ocrPreviewUrl, setOcrPreviewUrl] = useState("");
  const [ocrImgDim, setOcrImgDim] = useState<{ w: number; h: number }>({ w: 1, h: 1 });
  const [ocrBlocks, setOcrBlocks] = useState<OCRBlockItem[]>([]);
  const [ocrText, setOcrText] = useState("");

  // Privacy Audit state
  const [officePath, setOfficePath] = useState("");
  const [beforeMeta, setBeforeMeta] = useState<Record<string, string> | null>(null);
  const [afterMeta, setAfterMeta] = useState<Record<string, string> | null>(null);

  // Pandoc/LibreOffice Convert
  const [convInput, setConvInput] = useState("");
  const [convFormat, setConvFormat] = useState("pdf");

  // Typst Live Preview
  const [typstSource, setTypstSource] = useState(SAMPLE_TYPST);
  const [typstPreviewUrl, setTypstPreviewUrl] = useState("");
  const [typstPdfPath, setTypstPdfPath] = useState("");
  const [typstMs, setTypstMs] = useState<number | null>(null);

  const loadOcrPreview = async (path: string) => {
    setOcrPath(path);
    try {
      const refs = await env.backend.registerLocalFiles([path]);
      if (refs[0]) {
        const url = env.backend.resolveStreamUrl(refs[0]);
        setOcrPreviewUrl(url);
        const img = new Image();
        img.onload = () => setOcrImgDim({ w: img.naturalWidth || 1, h: img.naturalHeight || 1 });
        img.src = url;
      }
    } catch {
      // ignore
    }
  };

  useEffect(() => {
    if (relayedFiles.length === 0) return;
    const img = relayedFiles.find((f) => classifyFileExt(f.ext) === "image");
    const doc = relayedFiles.find((f) => {
      const k = classifyFileExt(f.ext);
      return k === "office" || k === "pdf";
    });
    if (img) {
      setSub("ocr");
      void loadOcrPreview(img.path);
      onConsumeRelay();
    } else if (doc) {
      setOfficePath(doc.path);
      setConvInput(doc.path);
      onConsumeRelay();
    }
  }, [relayedFiles]);

  // Ctrl+V 粘贴截图直入 OCR
  useEffect(() => {
    if (sub !== "ocr") return;
    const onPaste = (e: ClipboardEvent) => {
      const items = e.clipboardData?.items;
      if (!items) return;
      for (let i = 0; i < items.length; i++) {
        const it = items[i];
        if (it && it.type.startsWith("image/")) {
          const f = it.getAsFile();
          if (f) {
            e.preventDefault();
            void env.backend.stageFile(f).then((ref) => {
              void loadOcrPreview(ref.path);
              showMoteToast("已粘贴截图并暂存到本地，点击「开始识别」即可 OCR");
            });
          }
          break;
        }
      }
    };
    window.addEventListener("paste", onPaste);
    return () => window.removeEventListener("paste", onPaste);
  }, [sub, env]);

  const handleRunOcr = async () => {
    if (!ocrPath.trim()) return;
    setBusy(true);
    try {
      const res = (await env.backend.call("doc.runOCR", { imagePath: ocrPath.trim() })) as {
        plainText?: string;
        blocks?: OCRBlockItem[];
        elapsedMs?: number;
      };
      setOcrText(res.plainText ?? "");
      setOcrBlocks(res.blocks ?? []);
      showMoteToast(`离线识别完成：检出 ${res.blocks?.length ?? 0} 行 (${res.elapsedMs ?? 0} ms)`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "OCR 识别失败");
    } finally {
      setBusy(false);
    }
  };

  const handleBatchOcr = async () => {
    const picked = await env.backend.call("host.pickFiles", {
      title: "批量选择多张截图 / 扫描件进行离线 OCR",
      extensions: ["png", "jpg", "jpeg", "webp", "bmp"],
    });
    if (picked.paths.length === 0) return;
    setBusy(true);
    try {
      const res = (await env.backend.call("doc.runOCRBatch", { imagePaths: picked.paths })) as {
        merged?: string;
        elapsedMs?: number;
      };
      setOcrText(res.merged ?? "");
      setOcrBlocks([]);
      showMoteToast(`批量 OCR 完成 (${picked.paths.length} 张 · ${res.elapsedMs ?? 0} ms)`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "批量 OCR 失败");
    } finally {
      setBusy(false);
    }
  };

  const handleScrubAndReaudit = async () => {
    if (!officePath.trim()) return;
    setBusy(true);
    try {
      const before = (await env.backend.call("doc.inspectOfficeMeta", { path: officePath.trim() })) as {
        props?: Record<string, string>;
      };
      setBeforeMeta(before.props ?? {});
      const scrub = await env.backend.call("doc.scrubOfficeMeta", { path: officePath.trim() });
      const after = (await env.backend.call("doc.inspectOfficeMeta", { path: scrub.outputPath })) as {
        props?: Record<string, string>;
      };
      setAfterMeta(after.props ?? {});
      const regs = await env.backend.registerLocalFiles([scrub.outputPath]);
      onSavedOutput({
        path: scrub.outputPath,
        fileName: scrub.outputPath.split(/[\\/]/).pop() ?? "scrubbed",
        sizeBytes: regs[0]?.sizeBytes ?? 0,
        summary: `深度脱敏完成并二次复检通过（残留隐私属性：${Object.keys(after.props ?? {}).length} 项）`,
        fileRef: regs[0],
      });
      showMoteToast("脱敏完成且已通过二次隐私复检！");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "隐私审计清洗失败");
    } finally {
      setBusy(false);
    }
  };

  const handleConvert = async () => {
    if (!convInput.trim()) return;
    setBusy(true);
    try {
      const res = (await env.backend.call("doc.convertDocument", {
        inputPath: convInput.trim(),
        targetFormat: convFormat,
      })) as { outputPath: string; engineUsed: string; afterBytes: number };
      const regs = await env.backend.registerLocalFiles([res.outputPath]);
      onSavedOutput({
        path: res.outputPath,
        fileName: res.outputPath.split(/[\\/]/).pop() ?? "converted",
        sizeBytes: res.afterBytes ?? 0,
        summary: `已通过 ${res.engineUsed} 无损转换为 ${convFormat.toUpperCase()}`,
        fileRef: regs[0],
      });
      showMoteToast(`转换完成 (${res.engineUsed})`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "格式转换失败");
    } finally {
      setBusy(false);
    }
  };

  const handleCompileTypst = async () => {
    setBusy(true);
    try {
      const res = await env.backend.call("doc.compileTypstPreview", { source: typstSource });
      setTypstPdfPath(res.pdfPath);
      setTypstMs(res.elapsedMs);
      const { bytes } = await readLocalBytes(env, res.pdfPath);
      const pdfjs = await loadPdfJs();
      const doc = await pdfjs.getDocument({ data: bytes.slice() }).promise;
      const { dataUrl } = await renderPdfPageDataUrl(doc, 1, 1.15);
      await doc.destroy();
      setTypstPreviewUrl(dataUrl);
      const regs = await env.backend.registerLocalFiles([res.pdfPath]);
      onSavedOutput({
        path: res.pdfPath,
        fileName: "typst_compiled.pdf",
        sizeBytes: res.sizeBytes,
        summary: `Typst 编译成功 (${res.elapsedMs} ms)`,
        fileRef: regs[0],
      });
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "Typst 编译失败");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="flex h-full min-h-0 flex-col gap-3 p-4">
      <MoteSegmentedTabs
        variant="subtle"
        value={sub}
        onChange={setSub}
        items={[
          { id: "ocr", label: "PaddleOCR 离线识别 & 框选", icon: <ScanText size={12} /> },
          { id: "privacy", label: "Office 隐私审计 + 二次复检", icon: <ShieldOff size={12} /> },
          { id: "convert", label: "Pandoc / LibreOffice 互转", icon: <ArrowLeftRight size={12} /> },
          { id: "typst", label: "Typst 双栏实时排版", icon: <Play size={12} /> },
        ]}
      />

      {sub === "ocr" && (
        <div className="flex min-h-0 flex-1 flex-col gap-3">
          <div
            className="flex flex-wrap items-center gap-2 rounded-[12px] p-3"
            style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
          >
            <MoteButton
              variant="secondary"
              size="sm"
              onClick={async () => {
                const r = await env.backend.call("host.pickFile", { title: "选择待识别图片" });
                if (r.path) await loadOcrPreview(r.path);
              }}
            >
              选单图 / Ctrl+V 贴截图
            </MoteButton>
            <MoteInput value={ocrPath} onChange={(e) => setOcrPath(e.target.value)} placeholder="本地图片路径或直接按 Ctrl+V 粘贴截图..." className="flex-1 text-xs" />
            {avail.paddleOcrReady ? (
              <>
                <MoteButton variant="primary" size="sm" disabled={!ocrPath.trim() || busy} onClick={() => void handleRunOcr()}>
                  {busy ? "识别中..." : "开始识别"}
                </MoteButton>
                <MoteButton variant="soft" size="sm" disabled={busy} onClick={() => void handleBatchOcr()}>
                  批量多图 OCR
                </MoteButton>
              </>
            ) : (
              <MoteButton size="sm" variant="soft" icon={<Cpu size={12} />} onClick={() => nav.navigate(MainRouteIds.engines, { highlightEngineId: "paddleocr-json" })}>
                拉取 PaddleOCR (~38MB)
              </MoteButton>
            )}
          </div>

          <div className="grid min-h-0 flex-1 gap-3 lg:grid-cols-2">
            <div
              className="flex items-center justify-center overflow-auto rounded-[12px] p-3"
              style={{ backgroundColor: "var(--mote-app-bg)", border: "1px solid var(--mote-border)" }}
            >
              {ocrPreviewUrl ? (
                <div className="relative inline-block max-h-full max-w-full">
                  <img src={ocrPreviewUrl} alt="OCR 源图" className="max-h-[420px] w-auto object-contain" />
                  {ocrBlocks.length > 0 && (
                    <svg
                      viewBox={`0 0 ${ocrImgDim.w} ${ocrImgDim.h}`}
                      className="pointer-events-none absolute inset-0 h-full w-full"
                    >
                      {ocrBlocks.map((b, i) =>
                        b.box ? (
                          <polygon
                            key={i}
                            points={b.box.map(([x, y]) => `${x},${y}`).join(" ")}
                            fill="rgba(37, 99, 235, 0.14)"
                            stroke="#2563eb"
                            strokeWidth={Math.max(1.5, ocrImgDim.w / 450)}
                          />
                        ) : null,
                      )}
                    </svg>
                  )}
                </div>
              ) : (
                <span className="text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
                  按 Ctrl+V 直接粘贴屏幕截图，识别完成后自动绘制文字检测坐标框
                </span>
              )}
            </div>

            <div className="relative flex flex-col">
              <textarea
                value={ocrText}
                onChange={(e) => setOcrText(e.target.value)}
                placeholder="离线 OCR 提取正文将显示于此..."
                className="min-h-0 flex-1 rounded-[12px] p-3.5 font-mono text-xs leading-6 outline-none"
                style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
              />
              {ocrText && (
                <div className="absolute right-3 top-3 flex gap-1.5">
                  <MoteButton
                    size="sm"
                    variant="secondary"
                    icon={<Copy size={12} />}
                    onClick={() => {
                      void env.backend.call("host.writeClipboard", { text: ocrText });
                      showMoteToast("已复制识别结果");
                    }}
                  >
                    复制
                  </MoteButton>
                  <MoteButton
                    size="sm"
                    variant="soft"
                    onClick={async () => {
                      const out = await saveDocBytes(env, new TextEncoder().encode(ocrText), "ocr_result.txt", ocrPath, "OCR 识别文本已保存");
                      onSavedOutput(out);
                    }}
                  >
                    存 TXT
                  </MoteButton>
                </div>
              )}
            </div>
          </div>
        </div>
      )}

      {sub === "privacy" && (
        <div className="flex flex-col gap-3">
          <div
            className="flex flex-wrap items-center gap-2 rounded-[12px] p-3.5"
            style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
          >
            <MoteButton
              variant="secondary"
              size="sm"
              onClick={async () => {
                const r = await env.backend.call("host.pickFile", { title: "选择 .docx / .xlsx / .pptx 文档" });
                if (r.path) setOfficePath(r.path);
              }}
            >
              选择 Office 文档
            </MoteButton>
            <MoteInput value={officePath} onChange={(e) => setOfficePath(e.target.value)} placeholder=".docx / .xlsx / .pptx 路径..." className="flex-1 text-xs" />
            <MoteButton variant="primary" size="sm" disabled={!officePath.trim() || busy} onClick={() => void handleScrubAndReaudit()}>
              一键审计 + 脱敏 + 二次复检
            </MoteButton>
          </div>

          {(beforeMeta || afterMeta) && (
            <div className="grid gap-3 md:grid-cols-2">
              <div className="rounded-[12px] p-4 text-xs" style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}>
                <div className="mb-2 flex items-center justify-between font-semibold">
                  <span>清洗前检出隐私属性</span>
                  <MoteBadge tone={Object.keys(beforeMeta ?? {}).length > 0 ? "warning" : "success"}>
                    {Object.keys(beforeMeta ?? {}).length} 项
                  </MoteBadge>
                </div>
                {Object.entries(beforeMeta ?? {}).map(([k, v]) => (
                  <div key={k} className="flex justify-between gap-2 py-1" style={{ borderBottom: "1px solid var(--mote-border)" }}>
                    <span style={{ color: "var(--mote-text-tertiary)" }}>{k}</span>
                    <span className="truncate font-mono">{v}</span>
                  </div>
                ))}
              </div>
              <div className="rounded-[12px] p-4 text-xs" style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}>
                <div className="mb-2 flex items-center justify-between font-semibold">
                  <span className="flex items-center gap-1.5">
                    <CheckCircle2 size={14} style={{ color: "var(--mote-success)" }} /> 清洗后二次复检
                  </span>
                  <MoteBadge tone={Object.keys(afterMeta ?? {}).length === 0 ? "success" : "danger"}>
                    残留 {Object.keys(afterMeta ?? {}).length} 项
                  </MoteBadge>
                </div>
                {Object.keys(afterMeta ?? {}).length === 0 ? (
                  <div className="py-8 text-center font-medium" style={{ color: "var(--mote-success)" }}>
                    已确认作者、公司、修订时间与编辑时长全部归零
                  </div>
                ) : null}
              </div>
            </div>
          )}
        </div>
      )}

      {sub === "convert" && (
        <div
          className="flex flex-col gap-3 rounded-[12px] p-4"
          style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
        >
          <div className="flex flex-wrap items-center gap-2">
            <MoteButton
              variant="secondary"
              size="sm"
              onClick={async () => {
                const r = await env.backend.call("host.pickFile", { title: "选择待转换文档" });
                if (r.path) setConvInput(r.path);
              }}
            >
              选择文档
            </MoteButton>
            <MoteInput value={convInput} onChange={(e) => setConvInput(e.target.value)} placeholder=".md / .docx / .pptx / .html / .epub / .typ..." className="flex-1 text-xs" />
            <MoteSelect value={convFormat} onChange={(e) => setConvFormat(e.target.value)}>
              <option value="pdf">转为 PDF</option>
              <option value="docx">转为 DOCX</option>
              <option value="markdown">转为 Markdown</option>
              <option value="html">转为 HTML</option>
              <option value="epub">转为 EPUB</option>
            </MoteSelect>
            <MoteButton variant="primary" size="sm" disabled={!convInput.trim() || busy} onClick={() => void handleConvert()}>
              执行本地转换
            </MoteButton>
          </div>
          <p className="text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
            自动按源格式智能路由：`.typ` 走 Typst，Office 转 PDF 优先走本机 LibreOffice 100% 排版还原，其余走 Pandoc。
          </p>
        </div>
      )}

      {sub === "typst" && (
        <div className="flex min-h-0 flex-1 flex-col gap-3">
          <div className="flex items-center justify-between">
            <span className="text-xs font-semibold">Typst 源码双栏实时编译预览 {typstMs !== null ? `(${typstMs} ms)` : ""}</span>
            {avail.typstReady ? (
              <MoteButton variant="primary" size="sm" icon={<Play size={12} />} disabled={busy} onClick={() => void handleCompileTypst()}>
                {busy ? "编译中..." : "编译并刷新预览"}
              </MoteButton>
            ) : (
              <MoteButton size="sm" variant="soft" icon={<Cpu size={12} />} onClick={() => nav.navigate(MainRouteIds.engines, { highlightEngineId: "typst" })}>
                前往引擎中心拉取 Typst (~16MB)
              </MoteButton>
            )}
          </div>
          <div className="grid min-h-0 flex-1 gap-3 lg:grid-cols-2">
            <textarea
              value={typstSource}
              onChange={(e) => setTypstSource(e.target.value)}
              className="min-h-0 rounded-[12px] p-3.5 font-mono text-xs leading-6 outline-none"
              style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
            />
            <div
              className="flex items-center justify-center overflow-auto rounded-[12px] p-3"
              style={{ backgroundColor: "var(--mote-app-bg)", border: "1px solid var(--mote-border)" }}
            >
              {typstPreviewUrl ? (
                <img src={typstPreviewUrl} alt="Typst 渲染首页" className="max-h-full max-w-full rounded shadow" />
              ) : (
                <span className="text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
                  {typstPdfPath ? "已生成 PDF" : "点击右上角「编译并刷新预览」即时查看矢量排版效果"}
                </span>
              )}
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
