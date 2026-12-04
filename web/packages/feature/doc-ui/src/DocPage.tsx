import React, { useEffect, useMemo, useState } from "react";
import { diffLines } from "diff";
import {
  ArrowLeftRight,
  Copy,
  Cpu,
  Droplets,
  FileCheck2,
  FileImage,
  FileMinus2,
  FilePlus2,
  FileText,
  FolderOpen,
  Images,
  Lock,
  Minimize2,
  RotateCw,
  ScanText,
  Scissors,
  ShieldOff,
  Unlock,
} from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { formatBytes } from "@mote/core-foundation";
import { MainRouteIds, useMoteNavigation } from "@mote/core-navigation";
import {
  MoteBadge,
  MoteButton,
  MoteCard,
  MoteInput,
  MoteSegmentedTabs,
  MoteSelect,
  MoteToolbar,
  showMoteToast,
} from "@mote/core-design-system";

type DocTab = "pdf" | "ocr" | "convert" | "office_diff";
type PDFOpId =
  | "optimize"
  | "merge"
  | "split"
  | "extract"
  | "rotate"
  | "watermark"
  | "encrypt"
  | "decrypt"
  | "img_to_pdf"
  | "extract_images";

interface PDFActionResp {
  outputPath: string;
  beforeBytes: number;
  afterBytes: number;
  savedPct: number;
  pageCount: number;
  detail: string;
}

const PDFOperations: readonly {
  readonly id: PDFOpId;
  readonly label: string;
  readonly hint: string;
  readonly icon: React.ReactNode;
}[] = [
  { id: "optimize", label: "结构优化压缩", hint: "移除冗余交叉引用与未用对象，画质零损失瘦身", icon: <Minimize2 size={14} /> },
  { id: "merge", label: "多 PDF 合并", hint: "按选择顺序将多个 PDF 毫秒拼接为单份文档", icon: <FilePlus2 size={14} /> },
  { id: "split", label: "按页数拆分", hint: "按固定页数切片输出多个独立 PDF 文件", icon: <Scissors size={14} /> },
  { id: "extract", label: "抽取指定页", hint: "按页码区间精准提取所需章节，原文件不改动", icon: <FileMinus2 size={14} /> },
  { id: "rotate", label: "页面旋转", hint: "对指定页码执行 90°/180°/270° 无损旋转矫正", icon: <RotateCw size={14} /> },
  { id: "watermark", label: "添加文字水印", hint: "45° 对角铺排半透明防泄密水印层", icon: <Droplets size={14} /> },
  { id: "encrypt", label: "AES-256 加密", hint: "为机密合同与证件加上高强度打开密码", icon: <Lock size={14} /> },
  { id: "decrypt", label: "解除密码加密", hint: "使用已知口令移除密码保护并输出干净副本", icon: <Unlock size={14} /> },
  { id: "img_to_pdf", label: "图片合成 PDF", hint: "多张 PNG / JPG 无损封装为完整 PDF 文档", icon: <FileImage size={14} /> },
  { id: "extract_images", label: "提取内嵌原图", hint: "无损导出 PDF 内部所有原始图像资产", icon: <Images size={14} /> },
];

export const DocPage: React.FC = () => {
  const env = useAppEnvironment();
  const nav = useMoteNavigation();
  const [tab, setTab] = useState<DocTab>("pdf");
  const [avail, setAvail] = useState({
    paddleOcrReady: false,
    pandocReady: false,
    typstReady: false,
    libreOfficeReady: false,
  });

  const [pdfPaths, setPdfPaths] = useState<string[]>([]);
  const [pdfManual, setPdfManual] = useState("");
  const [pdfOp, setPdfOp] = useState<PDFOpId>("optimize");
  const [pageRanges, setPageRanges] = useState("1-3");
  const [splitSpan, setSplitSpan] = useState(1);
  const [rotation, setRotation] = useState(90);
  const [watermarkText, setWatermarkText] = useState("CONFIDENTIAL");
  const [pdfPassword, setPdfPassword] = useState("");
  const [pdfResult, setPdfResult] = useState<PDFActionResp | null>(null);
  const [busy, setBusy] = useState(false);

  const [ocrPath, setOcrPath] = useState("");
  const [ocrText, setOcrText] = useState("");

  const [convInput, setConvInput] = useState("");
  const [convFormat, setConvFormat] = useState("pdf");
  const [convOutput, setConvOutput] = useState("");

  const [officePath, setOfficePath] = useState("");
  const [officeMeta, setOfficeMeta] = useState<Record<string, string> | null>(null);
  const [diffLeft, setDiffLeft] = useState("第一行原文\n合同金额：￥50,000\n交付日期：2026-12-01");
  const [diffRight, setDiffRight] = useState("第一行原文\n合同金额：￥48,000\n交付日期：2026-12-10");

  useEffect(() => {
    void env.backend
      .call("doc.availability", {})
      .then((res) => {
        const r = res as Partial<typeof avail>;
        setAvail({
          paddleOcrReady: Boolean(r.paddleOcrReady),
          pandocReady: Boolean(r.pandocReady),
          typstReady: Boolean(r.typstReady),
          libreOfficeReady: Boolean(r.libreOfficeReady),
        });
      })
      .catch(() => {});
  }, [env]);

  const diffChunks = useMemo(() => diffLines(diffLeft, diffRight), [diffLeft, diffRight]);

  const pickFilesForPDF = async () => {
    const exts = pdfOp === "img_to_pdf" ? ["png", "jpg", "jpeg"] : ["pdf"];
    const res = await env.backend.call("host.pickFiles", { title: "选择 PDF 或图片文件", extensions: exts });
    if (res.paths.length > 0) {
      setPdfPaths(res.paths);
      setPdfManual(res.paths[0]!);
    }
  };

  const runPDFAction = async () => {
    const paths = pdfPaths.length > 0 ? pdfPaths : pdfManual.trim() ? [pdfManual.trim()] : [];
    if (paths.length === 0) {
      showMoteToast("请先选择或输入本地文件路径");
      return;
    }
    setBusy(true);
    try {
      let resp: unknown;
      switch (pdfOp) {
        case "merge":
          resp = await env.backend.call("doc.mergePDFs", { inputPaths: paths });
          break;
        case "split":
          resp = await env.backend.call("doc.splitPDF", { inputPath: paths[0]!, span: splitSpan });
          break;
        case "extract":
          resp = await env.backend.call("doc.extractPages", { inputPath: paths[0]!, pageRanges });
          break;
        case "rotate":
          resp = await env.backend.call("doc.rotatePDF", { inputPath: paths[0]!, rotation, pageRanges });
          break;
        case "watermark":
          resp = await env.backend.call("doc.watermarkPDF", { inputPath: paths[0]!, text: watermarkText, opacity: 0.25 });
          break;
        case "encrypt":
          resp = await env.backend.call("doc.encryptPDF", { inputPath: paths[0]!, userPw: pdfPassword });
          break;
        case "decrypt":
          resp = await env.backend.call("doc.decryptPDF", { inputPath: paths[0]!, password: pdfPassword });
          break;
        case "extract_images":
          resp = await env.backend.call("doc.extractPDFImages", { inputPath: paths[0]! });
          break;
        case "img_to_pdf":
          resp = await env.backend.call("doc.imagesToPDF", { imagePaths: paths });
          break;
        default:
          resp = await env.backend.call("doc.optimizePDF", { inputPath: paths[0]! });
      }
      const typed = resp as PDFActionResp;
      setPdfResult(typed);
      showMoteToast(typed.detail || "PDF 本地处理完成");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "PDF 处理失败");
    } finally {
      setBusy(false);
    }
  };

  const runOCR = async () => {
    if (!ocrPath.trim()) {
      showMoteToast("请先选择或输入待识别图片路径");
      return;
    }
    setBusy(true);
    try {
      const res = (await env.backend.call("doc.runOCR", { imagePath: ocrPath.trim() })) as {
        plainText?: string;
        elapsedMs?: number;
      };
      setOcrText(res.plainText ?? "");
      showMoteToast(`离线识别完成 (${res.elapsedMs ?? 0} ms)`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "离线 OCR 失败");
    } finally {
      setBusy(false);
    }
  };

  const runConvert = async () => {
    if (!convInput.trim()) {
      showMoteToast("请先选择源文档");
      return;
    }
    setBusy(true);
    try {
      const res = (await env.backend.call("doc.convertDocument", {
        inputPath: convInput.trim(),
        targetFormat: convFormat,
      })) as { outputPath?: string; engineUsed?: string };
      setConvOutput(res.outputPath ?? "");
      showMoteToast(`已通过 ${res.engineUsed ?? "本地引擎"} 完成无损转换`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "转换失败");
    } finally {
      setBusy(false);
    }
  };

  const inspectOffice = async () => {
    if (!officePath.trim()) return;
    try {
      const res = (await env.backend.call("doc.inspectOfficeMeta", { path: officePath.trim() })) as {
        props?: Record<string, string>;
      };
      setOfficeMeta(res.props ?? {});
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "读取 Office 元数据失败");
    }
  };

  const scrubOffice = async () => {
    if (!officePath.trim()) return;
    try {
      const res = await env.backend.call("doc.scrubOfficeMeta", { path: officePath.trim() });
      showMoteToast(`已生成脱敏副本：${res.outputPath}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "清洗失败");
    }
  };

  const currentOpMeta = PDFOperations.find((o) => o.id === pdfOp)!;

  return (
    <div className="mx-auto flex w-full max-w-[1280px] flex-col gap-3.5 p-5">
      {/* 单行极简顶栏 */}
      <MoteToolbar>
        <MoteSegmentedTabs
          variant="subtle"
          value={tab}
          onChange={setTab}
          items={[
            { id: "pdf", label: "PDF 编排", icon: <FileText size={13} />, testId: "doc-tab-pdf" },
            { id: "ocr", label: "离线 OCR", icon: <ScanText size={13} />, testId: "doc-tab-ocr" },
            { id: "convert", label: "万能互转", icon: <ArrowLeftRight size={13} />, testId: "doc-tab-convert" },
            { id: "office_diff", label: "隐私 & Diff", icon: <ShieldOff size={13} />, testId: "doc-tab-office_diff" },
          ]}
        />

        <div className="flex flex-wrap items-center gap-1.5 shrink-0">
          <MoteBadge tone="success" dot>
            pdfcpu 内置
          </MoteBadge>
          {[
            { id: "paddleocr-json", label: "OCR", ready: avail.paddleOcrReady },
            { id: "pandoc", label: "Pandoc", ready: avail.pandocReady },
            { id: "typst", label: "Typst", ready: avail.typstReady },
          ].map((eng) => (
            <button
              key={eng.id}
              type="button"
              onClick={() => nav.navigate(MainRouteIds.engines, { highlightEngineId: eng.id })}
              className="mote-focus-ring inline-flex h-7 items-center gap-1.5 rounded-full px-2.5 text-[11px] font-medium cursor-pointer transition-colors hover:bg-[var(--mote-surface-hover)]"
              style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-secondary)" }}
            >
              <span
                className="h-1.5 w-1.5 rounded-full"
                style={{ backgroundColor: eng.ready ? "var(--mote-success)" : "var(--mote-border-strong)" }}
              />
              <span>{eng.label}</span>
            </button>
          ))}
        </div>
      </MoteToolbar>

      {tab === "pdf" && (
        <div className="grid gap-3.5 lg:grid-cols-12">
          {/* 左侧纤细功能清单 */}
          <MoteCard className="flex flex-col gap-1 p-2.5 lg:col-span-3">
            {PDFOperations.map((op) => {
              const active = pdfOp === op.id;
              return (
                <button
                  key={op.id}
                  type="button"
                  onClick={() => setPdfOp(op.id)}
                  className="mote-focus-ring flex h-9 items-center gap-2.5 rounded-[10px] px-3 text-xs font-medium cursor-pointer transition-all"
                  style={{
                    backgroundColor: active ? "var(--mote-accent-soft)" : "transparent",
                    color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                  }}
                >
                  <span className="shrink-0 opacity-90">{op.icon}</span>
                  <span className="truncate">{op.label}</span>
                </button>
              );
            })}
          </MoteCard>

          {/* 右侧纯净执行台 */}
          <MoteCard className="flex flex-col justify-between gap-5 p-5 lg:col-span-9">
            <div className="flex flex-col gap-4">
              <div className="flex items-center justify-between">
                <div className="flex items-center gap-2 text-[14px] font-semibold">
                  <span style={{ color: "var(--mote-accent)" }}>{currentOpMeta.icon}</span>
                  <span>{currentOpMeta.label}</span>
                </div>
                {pdfPaths.length > 0 && <MoteBadge tone="accent">已选 {pdfPaths.length} 个文件</MoteBadge>}
              </div>

              <div className="flex flex-wrap items-center gap-2">
                <MoteButton variant="secondary" icon={<FileText size={14} />} onClick={() => void pickFilesForPDF()}>
                  选择文件
                </MoteButton>
                <div className="min-w-[240px] flex-1">
                  <MoteInput
                    value={pdfManual}
                    onChange={(e) => {
                      setPdfManual(e.target.value);
                      setPdfPaths([]);
                    }}
                    placeholder="输入本地 PDF 绝对路径（合并 / 图转 PDF 请点击左侧多选）"
                  />
                </div>
              </div>

              <button
                type="button"
                onClick={() => void pickFilesForPDF()}
                className="mote-focus-ring flex flex-col items-center justify-center gap-2 rounded-[13px] px-4 py-8 text-center cursor-pointer transition-colors hover:border-[var(--mote-accent)]"
                style={{
                  backgroundColor: "var(--mote-surface-subtle)",
                  border: "1px dashed var(--mote-border-strong)",
                }}
              >
                <span
                  className="flex h-10 w-10 items-center justify-center rounded-[11px]"
                  style={{ backgroundColor: "var(--mote-surface)", color: "var(--mote-accent)" }}
                >
                  {currentOpMeta.icon}
                </span>
                <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                  {pdfPaths.length > 0
                    ? `已就绪 ${pdfPaths.length} 个本地文件（点此重新选择）`
                    : pdfManual.trim()
                      ? pdfManual.trim()
                      : `点击选择待处理的 ${pdfOp === "img_to_pdf" ? "图片文件" : "PDF 文档"}`}
                </div>
                <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                  {currentOpMeta.hint}
                </div>
              </button>

              {pdfOp === "split" && (
                <label className="flex max-w-[220px] flex-col gap-1.5 text-xs">
                  <span style={{ color: "var(--mote-text-secondary)" }}>每份页数 (Span)</span>
                  <MoteInput type="number" min={1} value={splitSpan} onChange={(e) => setSplitSpan(Number(e.target.value) || 1)} />
                </label>
              )}

              {(pdfOp === "extract" || pdfOp === "rotate") && (
                <div className="grid gap-3 text-xs sm:grid-cols-2">
                  <label className="flex flex-col gap-1.5">
                    <span style={{ color: "var(--mote-text-secondary)" }}>页码范围（如 1-3,5）</span>
                    <MoteInput value={pageRanges} onChange={(e) => setPageRanges(e.target.value)} />
                  </label>
                  {pdfOp === "rotate" && (
                    <label className="flex flex-col gap-1.5">
                      <span style={{ color: "var(--mote-text-secondary)" }}>顺时针角度</span>
                      <MoteSelect value={rotation} onChange={(e) => setRotation(Number(e.target.value))} className="w-full">
                        <option value={90}>90°</option>
                        <option value={180}>180°</option>
                        <option value={270}>270°</option>
                      </MoteSelect>
                    </label>
                  )}
                </div>
              )}

              {pdfOp === "watermark" && (
                <label className="flex max-w-[360px] flex-col gap-1.5 text-xs">
                  <span style={{ color: "var(--mote-text-secondary)" }}>水印文字（45° 对角铺排）</span>
                  <MoteInput value={watermarkText} onChange={(e) => setWatermarkText(e.target.value)} />
                </label>
              )}

              {(pdfOp === "encrypt" || pdfOp === "decrypt") && (
                <label className="flex max-w-[320px] flex-col gap-1.5 text-xs">
                  <span style={{ color: "var(--mote-text-secondary)" }}>
                    {pdfOp === "encrypt" ? "设置 AES-256 打开密码" : "输入原 PDF 解密密码"}
                  </span>
                  <MoteInput type="password" value={pdfPassword} onChange={(e) => setPdfPassword(e.target.value)} />
                </label>
              )}

              {pdfResult && (
                <div
                  className="flex flex-wrap items-center justify-between gap-2 rounded-[12px] px-4 py-3 text-xs"
                  style={{ backgroundColor: "var(--mote-success-soft)", color: "var(--mote-success)" }}
                >
                  <div className="min-w-0">
                    <div className="font-semibold">{pdfResult.detail}</div>
                    <div className="mt-0.5 truncate font-mono text-[11px]">{pdfResult.outputPath}</div>
                    {pdfResult.afterBytes > 0 && (
                      <div className="mt-0.5 font-mono text-[11px]">
                        输出体积：{formatBytes(pdfResult.afterBytes)} · 共 {pdfResult.pageCount} 页
                      </div>
                    )}
                  </div>
                  <MoteButton
                    size="sm"
                    variant="secondary"
                    icon={<FolderOpen size={13} />}
                    onClick={() => void env.backend.call("host.showInFolder", { path: pdfResult.outputPath })}
                  >
                    定位产物
                  </MoteButton>
                </div>
              )}
            </div>

            <div className="flex justify-end pt-3" style={{ borderTop: "1px solid var(--mote-border)" }}>
              <MoteButton
                variant="primary"
                disabled={busy}
                icon={pdfOp === "encrypt" ? <Lock size={14} /> : pdfOp === "decrypt" ? <Unlock size={14} /> : <FileCheck2 size={14} />}
                onClick={() => void runPDFAction()}
              >
                {busy ? "本地处理中..." : `执行${currentOpMeta.label}`}
              </MoteButton>
            </div>
          </MoteCard>
        </div>
      )}

      {tab === "ocr" && (
        <MoteCard className="flex flex-col gap-4 p-5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <ScanText size={15} style={{ color: "var(--mote-accent)" }} />
              <span className="text-[13px] font-semibold">PaddleOCR-json 离线中英识别</span>
              <MoteBadge tone={avail.paddleOcrReady ? "success" : "warning"} dot>
                {avail.paddleOcrReady ? "引擎就绪" : "未安装"}
              </MoteBadge>
            </div>
            {!avail.paddleOcrReady && (
              <MoteButton
                size="sm"
                variant="soft"
                icon={<Cpu size={13} />}
                onClick={() => nav.navigate(MainRouteIds.engines, { highlightEngineId: "paddleocr-json" })}
              >
                拉取引擎 (~38 MB)
              </MoteButton>
            )}
          </div>
          <div className="flex items-center gap-2">
            <MoteInput value={ocrPath} onChange={(e) => setOcrPath(e.target.value)} placeholder="输入或选择待识别截图 / 扫描件路径..." />
            <MoteButton
              variant="secondary"
              onClick={async () => {
                const res = await env.backend.call("host.pickFile", { title: "选择待 OCR 识别的图片" });
                if (res.path) setOcrPath(res.path);
              }}
            >
              浏览
            </MoteButton>
            <MoteButton variant="primary" disabled={busy || !avail.paddleOcrReady} onClick={() => void runOCR()}>
              {busy ? "识别中..." : "开始识别"}
            </MoteButton>
          </div>
          <div className="relative">
            <textarea
              value={ocrText}
              onChange={(e) => setOcrText(e.target.value)}
              rows={12}
              placeholder="离线识别结果将显示在此..."
              className="mote-focus-ring w-full rounded-[12px] p-3.5 font-mono text-xs leading-6 outline-none"
              style={{
                backgroundColor: "var(--mote-surface-subtle)",
                color: "var(--mote-text-primary)",
                border: "1px solid var(--mote-border)",
              }}
            />
            {ocrText && (
              <MoteButton
                size="sm"
                variant="secondary"
                icon={<Copy size={12} />}
                className="absolute right-3 top-3"
                onClick={() => {
                  void navigator.clipboard?.writeText(ocrText);
                  showMoteToast("已复制识别文本");
                }}
              >
                复制
              </MoteButton>
            )}
          </div>
        </MoteCard>
      )}

      {tab === "convert" && (
        <MoteCard className="flex flex-col gap-4 p-5">
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-[13px] font-semibold">全格式文档本地无损互转</span>
            <MoteBadge tone={avail.pandocReady ? "success" : "neutral"}>Pandoc</MoteBadge>
            <MoteBadge tone={avail.typstReady ? "success" : "neutral"}>Typst</MoteBadge>
            <MoteBadge tone={avail.libreOfficeReady ? "success" : "neutral"}>LibreOffice</MoteBadge>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <div className="min-w-[240px] flex-1">
              <MoteInput value={convInput} onChange={(e) => setConvInput(e.target.value)} placeholder="源文档路径（.md / .docx / .pptx / .typ / .html / .epub）" />
            </div>
            <MoteButton
              variant="secondary"
              onClick={async () => {
                const res = await env.backend.call("host.pickFile", { title: "选择待转换文档" });
                if (res.path) setConvInput(res.path);
              }}
            >
              浏览
            </MoteButton>
            <MoteSelect value={convFormat} onChange={(e) => setConvFormat(e.target.value)}>
              <option value="pdf">转为 PDF</option>
              <option value="docx">转为 DOCX</option>
              <option value="markdown">转为 Markdown</option>
              <option value="html">转为 HTML</option>
              <option value="epub">转为 EPUB</option>
            </MoteSelect>
            <MoteButton variant="primary" disabled={busy} onClick={() => void runConvert()}>
              {busy ? "转换中..." : "开始转换"}
            </MoteButton>
          </div>
          {convOutput && (
            <div
              className="flex items-center justify-between rounded-[11px] px-3.5 py-2.5 text-xs"
              style={{ backgroundColor: "var(--mote-success-soft)", color: "var(--mote-success)" }}
            >
              <span className="truncate font-mono">{convOutput}</span>
              <MoteButton size="sm" variant="secondary" onClick={() => void env.backend.call("host.showInFolder", { path: convOutput })}>
                定位目录
              </MoteButton>
            </div>
          )}
        </MoteCard>
      )}

      {tab === "office_diff" && (
        <div className="flex flex-col gap-3.5">
          <MoteCard className="flex flex-col gap-3 p-5">
            <div className="flex items-center justify-between">
              <div className="flex items-center gap-2 text-[13px] font-semibold">
                <ShieldOff size={15} style={{ color: "var(--mote-accent)" }} />
                <span>Office (.docx / .xlsx / .pptx) 隐私元数据清洗</span>
              </div>
              <MoteBadge tone="success">内置纯 Go</MoteBadge>
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <div className="min-w-[240px] flex-1">
                <MoteInput value={officePath} onChange={(e) => setOfficePath(e.target.value)} placeholder="选择本地 Word / Excel / PPT 文件路径..." />
              </div>
              <MoteButton
                variant="secondary"
                onClick={async () => {
                  const res = await env.backend.call("host.pickFile", { title: "选择 Office 文档" });
                  if (res.path) setOfficePath(res.path);
                }}
              >
                浏览
              </MoteButton>
              <MoteButton variant="secondary" onClick={() => void inspectOffice()}>
                检视属性
              </MoteButton>
              <MoteButton variant="primary" onClick={() => void scrubOffice()}>
                生成脱敏副本
              </MoteButton>
            </div>
            {officeMeta && (
              <div
                className="grid gap-1.5 rounded-[11px] p-3 text-xs sm:grid-cols-2"
                style={{ backgroundColor: "var(--mote-surface-subtle)" }}
              >
                {Object.keys(officeMeta).length === 0 ? (
                  <span style={{ color: "var(--mote-success)" }}>该文档不含隐藏作者与公司属性</span>
                ) : (
                  Object.entries(officeMeta).map(([k, v]) => (
                    <div key={k} className="flex justify-between gap-2">
                      <span style={{ color: "var(--mote-text-tertiary)" }}>{k}</span>
                      <span className="truncate font-mono">{v}</span>
                    </div>
                  ))
                )}
              </div>
            )}
          </MoteCard>

          <MoteCard className="flex flex-col gap-3 p-5">
            <div className="text-[13px] font-semibold">双栏行级文本 Diff 对比</div>
            <div className="grid gap-3 md:grid-cols-2">
              <textarea
                value={diffLeft}
                onChange={(e) => setDiffLeft(e.target.value)}
                rows={5}
                className="mote-focus-ring w-full rounded-[11px] p-3 font-mono text-xs leading-6 outline-none"
                style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-primary)", border: "1px solid var(--mote-border)" }}
              />
              <textarea
                value={diffRight}
                onChange={(e) => setDiffRight(e.target.value)}
                rows={5}
                className="mote-focus-ring w-full rounded-[11px] p-3 font-mono text-xs leading-6 outline-none"
                style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-primary)", border: "1px solid var(--mote-border)" }}
              />
            </div>
            <div
              className="overflow-hidden rounded-[11px] py-2 font-mono text-xs leading-6"
              style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
            >
              {diffChunks.map((part, idx) => (
                <div
                  key={idx}
                  className="whitespace-pre-wrap px-3"
                  style={{
                    backgroundColor: part.added
                      ? "var(--mote-success-soft)"
                      : part.removed
                        ? "var(--mote-danger-soft)"
                        : "transparent",
                    color: part.added
                      ? "var(--mote-success)"
                      : part.removed
                        ? "var(--mote-danger)"
                        : "var(--mote-text-secondary)",
                  }}
                >
                  {part.added ? "+ " : part.removed ? "- " : "  "}
                  {part.value.trimEnd()}
                </div>
              ))}
            </div>
          </MoteCard>
        </div>
      )}
    </div>
  );
};
