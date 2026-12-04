import React, { useEffect, useMemo, useState } from "react";
import { diffLines } from "diff";
import {
  Copy,
  Cpu,
  FileCheck2,
  FileText,
  FolderOpen,
  Lock,
  ScanText,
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
  showMoteToast,
} from "@mote/core-design-system";

type DocTab = "pdf" | "ocr" | "convert" | "office_diff";

interface PDFActionResp {
  outputPath: string;
  beforeBytes: number;
  afterBytes: number;
  savedPct: number;
  pageCount: number;
  detail: string;
}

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

  // PDF 状态
  const [pdfPaths, setPdfPaths] = useState<string[]>([]);
  const [pdfManual, setPdfManual] = useState("");
  const [pdfOp, setPdfOp] = useState<"merge" | "split" | "extract" | "rotate" | "watermark" | "encrypt" | "decrypt" | "optimize" | "extract_images" | "img_to_pdf">("optimize");
  const [pageRanges, setPageRanges] = useState("1-3");
  const [splitSpan, setSplitSpan] = useState(1);
  const [rotation, setRotation] = useState(90);
  const [watermarkText, setWatermarkText] = useState("CONFIDENTIAL");
  const [pdfPassword, setPdfPassword] = useState("");
  const [pdfResult, setPdfResult] = useState<PDFActionResp | null>(null);
  const [busy, setBusy] = useState(false);

  // OCR 状态
  const [ocrPath, setOcrPath] = useState("");
  const [ocrText, setOcrText] = useState("");

  // 文档互转状态
  const [convInput, setConvInput] = useState("");
  const [convFormat, setConvFormat] = useState("pdf");
  const [convOutput, setConvOutput] = useState("");

  // Office 隐私清洗 + 双栏 Diff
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
      showMoteToast(`已生成脱敏文档：${res.outputPath}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "清洗失败");
    }
  };

  return (
    <div className="mx-auto flex w-full max-w-[1160px] flex-col gap-4 p-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <div className="flex items-center gap-2">
            <h1 className="text-[18px] font-bold">文档与 PDF 硬核工坊</h1>
            <MoteBadge tone="success">pdfcpu 纯 Go 内核已内置</MoteBadge>
          </div>
          <p className="mt-0.5 text-xs" style={{ color: "var(--mote-text-secondary)" }}>
            机密合同、标书与证件 100% 离线处理：PDF 编排加密水印、离线高精度 OCR、Pandoc/Typst/LibreOffice 互转与 Office 隐私清洗。
          </p>
        </div>

        <div
          className="inline-flex items-center gap-1 rounded-[10px] p-1"
          style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
        >
          {(
            [
              { id: "pdf", label: "PDF 全能编排" },
              { id: "ocr", label: "离线 OCR" },
              { id: "convert", label: "万能互转" },
              { id: "office_diff", label: "隐私清洗 & Diff" },
            ] as const
          ).map((t) => (
            <button
              key={t.id}
              type="button"
              data-testid={`doc-tab-${t.id}`}
              onClick={() => setTab(t.id)}
              className="h-7 rounded-[7px] px-3 text-xs font-medium cursor-pointer transition-colors"
              style={{
                backgroundColor: tab === t.id ? "var(--mote-accent)" : "transparent",
                color: tab === t.id ? "var(--mote-on-accent)" : "var(--mote-text-secondary)",
              }}
            >
              {t.label}
            </button>
          ))}
        </div>
      </div>

      {tab === "pdf" && (
        <div className="grid gap-4 lg:grid-cols-12">
          <MoteCard className="flex flex-col gap-3 p-4 lg:col-span-4">
            <div className="text-xs font-semibold" style={{ color: "var(--mote-text-tertiary)" }}>
              内置纯 Go pdfcpu 能力（零上传、毫秒执行）
            </div>
            <div className="grid grid-cols-2 gap-1.5 text-xs">
              {(
                [
                  { id: "optimize", label: "结构优化压缩" },
                  { id: "merge", label: "多 PDF 合并" },
                  { id: "split", label: "按页数拆分" },
                  { id: "extract", label: "抽取指定页" },
                  { id: "rotate", label: "页面旋转" },
                  { id: "watermark", label: "添加文字水印" },
                  { id: "encrypt", label: "AES-256 加密" },
                  { id: "decrypt", label: "解除密码加密" },
                  { id: "img_to_pdf", label: "图片合成 PDF" },
                  { id: "extract_images", label: "提取内嵌原图" },
                ] as const
              ).map((op) => (
                <button
                  key={op.id}
                  type="button"
                  onClick={() => setPdfOp(op.id)}
                  className="h-9 rounded-[8px] px-2.5 text-left font-medium cursor-pointer transition-colors"
                  style={{
                    backgroundColor: pdfOp === op.id ? "var(--mote-accent-soft)" : "var(--mote-app-bg)",
                    color: pdfOp === op.id ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                    border: pdfOp === op.id ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
                  }}
                >
                  {op.label}
                </button>
              ))}
            </div>
          </MoteCard>

          <MoteCard className="flex flex-col gap-4 p-5 lg:col-span-8">
            <div className="flex flex-wrap items-center gap-2">
              <MoteButton size="sm" variant="secondary" icon={<FileText size={13} />} onClick={() => void pickFilesForPDF()}>
                选择文件 ({pdfPaths.length})
              </MoteButton>
              <div className="min-w-[240px] flex-1">
                <MoteInput
                  value={pdfManual}
                  onChange={(e) => {
                    setPdfManual(e.target.value);
                    setPdfPaths([]);
                  }}
                  placeholder="输入本地 PDF 绝对路径（合并 / 图片合成 PDF 请点左侧多选）"
                />
              </div>
            </div>

            {pdfOp === "split" && (
              <label className="flex flex-col gap-1 text-xs max-w-[220px]">
                <span style={{ color: "var(--mote-text-secondary)" }}>每份页数 (Span)</span>
                <MoteInput type="number" min={1} value={splitSpan} onChange={(e) => setSplitSpan(Number(e.target.value) || 1)} />
              </label>
            )}
            {(pdfOp === "extract" || pdfOp === "rotate") && (
              <div className="grid gap-3 sm:grid-cols-2 text-xs">
                <label className="flex flex-col gap-1">
                  <span style={{ color: "var(--mote-text-secondary)" }}>页码范围（如 1-3,5）</span>
                  <MoteInput value={pageRanges} onChange={(e) => setPageRanges(e.target.value)} />
                </label>
                {pdfOp === "rotate" && (
                  <label className="flex flex-col gap-1">
                    <span style={{ color: "var(--mote-text-secondary)" }}>顺时针角度</span>
                    <select
                      value={rotation}
                      onChange={(e) => setRotation(Number(e.target.value))}
                      className="h-9 rounded-[8px] px-2.5"
                      style={{ backgroundColor: "var(--mote-app-bg)", color: "var(--mote-text-primary)", border: "1px solid var(--mote-border)" }}
                    >
                      <option value={90}>90°</option>
                      <option value={180}>180°</option>
                      <option value={270}>270°</option>
                    </select>
                  </label>
                )}
              </div>
            )}
            {pdfOp === "watermark" && (
              <label className="flex flex-col gap-1 text-xs max-w-[360px]">
                <span style={{ color: "var(--mote-text-secondary)" }}>水印文字（45° 对角铺排）</span>
                <MoteInput value={watermarkText} onChange={(e) => setWatermarkText(e.target.value)} />
              </label>
            )}
            {(pdfOp === "encrypt" || pdfOp === "decrypt") && (
              <label className="flex flex-col gap-1 text-xs max-w-[320px]">
                <span style={{ color: "var(--mote-text-secondary)" }}>
                  {pdfOp === "encrypt" ? "设置 AES-256 打开密码" : "输入原 PDF 解密密码"}
                </span>
                <MoteInput type="password" value={pdfPassword} onChange={(e) => setPdfPassword(e.target.value)} />
              </label>
            )}

            <div>
              <MoteButton
                variant="primary"
                disabled={busy}
                icon={pdfOp === "encrypt" ? <Lock size={14} /> : pdfOp === "decrypt" ? <Unlock size={14} /> : <FileCheck2 size={14} />}
                onClick={() => void runPDFAction()}
              >
                {busy ? "本地处理中..." : "立即执行 PDF 操作"}
              </MoteButton>
            </div>

            {pdfResult && (
              <div
                className="flex flex-wrap items-center justify-between gap-2 rounded-[10px] p-3.5 text-xs"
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
                  打开所在目录
                </MoteButton>
              </div>
            )}
          </MoteCard>
        </div>
      )}

      {tab === "ocr" && (
        <MoteCard className="flex flex-col gap-4 p-5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <ScanText size={16} style={{ color: "var(--mote-accent)" }} />
              <span className="text-[14px] font-semibold">PaddleOCR-json 100% 离线高精度中英识别</span>
              <MoteBadge tone={avail.paddleOcrReady ? "success" : "warning"} dot>
                {avail.paddleOcrReady ? "引擎就绪" : "未安装"}
              </MoteBadge>
            </div>
            {!avail.paddleOcrReady && (
              <MoteButton
                size="sm"
                variant="secondary"
                icon={<Cpu size={13} />}
                onClick={() => nav.navigate(MainRouteIds.engines, { highlightEngineId: "paddleocr-json" })}
              >
                前往引擎中心一键拉取 (~38 MB)
              </MoteButton>
            )}
          </div>
          <div className="flex items-center gap-2">
            <MoteInput value={ocrPath} onChange={(e) => setOcrPath(e.target.value)} placeholder="输入或选择待识别截图 / 扫描件图片路径" />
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
              开始离线识别
            </MoteButton>
          </div>
          <div className="relative">
            <textarea
              value={ocrText}
              onChange={(e) => setOcrText(e.target.value)}
              rows={10}
              placeholder="离线识别结果将显示在此（全本机推理，绝不上云）..."
              className="w-full rounded-[10px] p-3 font-mono text-xs outline-none"
              style={{ backgroundColor: "var(--mote-app-bg)", color: "var(--mote-text-primary)", border: "1px solid var(--mote-border)" }}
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
            <span className="text-[14px] font-semibold">全格式文档无损转换</span>
            <MoteBadge tone={avail.pandocReady ? "success" : "neutral"}>Pandoc {avail.pandocReady ? "就绪" : "未装"}</MoteBadge>
            <MoteBadge tone={avail.typstReady ? "success" : "neutral"}>Typst {avail.typstReady ? "就绪" : "未装"}</MoteBadge>
            <MoteBadge tone={avail.libreOfficeReady ? "success" : "neutral"}>LibreOffice {avail.libreOfficeReady ? "就绪" : "未探测"}</MoteBadge>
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
            <select
              value={convFormat}
              onChange={(e) => setConvFormat(e.target.value)}
              className="h-9 rounded-[8px] px-2.5 text-xs"
              style={{ backgroundColor: "var(--mote-app-bg)", color: "var(--mote-text-primary)", border: "1px solid var(--mote-border)" }}
            >
              <option value="pdf">转为 PDF</option>
              <option value="docx">转为 DOCX</option>
              <option value="markdown">转为 Markdown</option>
              <option value="html">转为 HTML</option>
              <option value="epub">转为 EPUB</option>
            </select>
            <MoteButton variant="primary" disabled={busy} onClick={() => void runConvert()}>
              本地转换
            </MoteButton>
          </div>
          {convOutput && (
            <div className="flex items-center justify-between rounded-[8px] px-3 py-2 text-xs" style={{ backgroundColor: "var(--mote-success-soft)", color: "var(--mote-success)" }}>
              <span className="truncate font-mono">{convOutput}</span>
              <MoteButton size="sm" variant="secondary" onClick={() => void env.backend.call("host.showInFolder", { path: convOutput })}>
                打开目录
              </MoteButton>
            </div>
          )}
        </MoteCard>
      )}

      {tab === "office_diff" && (
        <div className="flex flex-col gap-4">
          <MoteCard className="flex flex-col gap-3 p-5">
            <div className="flex items-center gap-2 text-[14px] font-semibold">
              <ShieldOff size={15} style={{ color: "var(--mote-accent)" }} />
              <span>Office 文档 (.docx / .xlsx / .pptx) 隐私元数据清洗（纯 Go 零依赖）</span>
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <div className="min-w-[240px] flex-1">
                <MoteInput value={officePath} onChange={(e) => setOfficePath(e.target.value)} placeholder="选择本地 Word / Excel / PPT 文件路径" />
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
                透视作者/公司属性
              </MoteButton>
              <MoteButton variant="primary" onClick={() => void scrubOffice()}>
                一键抹除生成脱敏副本
              </MoteButton>
            </div>
            {officeMeta && (
              <div className="grid gap-1.5 rounded-[8px] p-3 text-xs sm:grid-cols-2" style={{ backgroundColor: "var(--mote-app-bg)", border: "1px solid var(--mote-border)" }}>
                {Object.keys(officeMeta).length === 0 ? (
                  <span style={{ color: "var(--mote-success)" }}>该文档不含隐藏作者与公司元数据</span>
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
            <div className="text-[14px] font-semibold">本地双栏文档行级 Diff 对比</div>
            <div className="grid gap-3 md:grid-cols-2">
              <textarea
                value={diffLeft}
                onChange={(e) => setDiffLeft(e.target.value)}
                rows={5}
                className="w-full rounded-[8px] p-2.5 font-mono text-xs outline-none"
                style={{ backgroundColor: "var(--mote-app-bg)", color: "var(--mote-text-primary)", border: "1px solid var(--mote-border)" }}
              />
              <textarea
                value={diffRight}
                onChange={(e) => setDiffRight(e.target.value)}
                rows={5}
                className="w-full rounded-[8px] p-2.5 font-mono text-xs outline-none"
                style={{ backgroundColor: "var(--mote-app-bg)", color: "var(--mote-text-primary)", border: "1px solid var(--mote-border)" }}
              />
            </div>
            <div
              className="rounded-[8px] p-3 font-mono text-xs leading-6"
              style={{ backgroundColor: "var(--mote-app-bg)", border: "1px solid var(--mote-border)" }}
            >
              {diffChunks.map((part, idx) => (
                <div
                  key={idx}
                  className="whitespace-pre-wrap px-2"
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
