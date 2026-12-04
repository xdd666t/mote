import React, { Suspense, lazy, useEffect, useState } from "react";
import {
  FileDiff,
  FileImage,
  FileSpreadsheet,
  FileText,
  Layers,
  Lock,
  Presentation,
  Receipt,
  ScanText,
  Stamp,
} from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import type { LocalFileRef } from "@mote/core-foundation";
import { MainRouteIds, useMoteNavigation } from "@mote/core-navigation";
import {
  MoteBadge,
  OutputActionBar,
  SplitWorkbenchLayout,
  showMoteToast,
} from "@mote/core-design-system";
import type { DocAvailability, DocSavedOutput, DocStudioId } from "./docShared";

const PdfPagesStudio = lazy(() => import("./studios/PdfPagesStudio").then((m) => ({ default: m.PdfPagesStudio })));
const PdfImageStudio = lazy(() => import("./studios/PdfImageStudio").then((m) => ({ default: m.PdfImageStudio })));
const PdfWatermarkStampStudio = lazy(() =>
  import("./studios/PdfWatermarkStampStudio").then((m) => ({ default: m.PdfWatermarkStampStudio })),
);
const PdfSecurityOptimizeStudio = lazy(() =>
  import("./studios/PdfSecurityOptimizeStudio").then((m) => ({ default: m.PdfSecurityOptimizeStudio })),
);
const PdfInvoiceImpositionStudio = lazy(() =>
  import("./studios/PdfInvoiceImpositionStudio").then((m) => ({ default: m.PdfInvoiceImpositionStudio })),
);
const WordStudio = lazy(() => import("./studios/WordStudio").then((m) => ({ default: m.WordStudio })));
const ExcelStudio = lazy(() => import("./studios/ExcelStudio").then((m) => ({ default: m.ExcelStudio })));
const PptStudio = lazy(() => import("./studios/PptStudio").then((m) => ({ default: m.PptStudio })));
const DocDiffStudio = lazy(() => import("./studios/DocDiffStudio").then((m) => ({ default: m.DocDiffStudio })));
const PrivacyOcrConvertStudio = lazy(() =>
  import("./studios/PrivacyOcrConvertStudio").then((m) => ({ default: m.PrivacyOcrConvertStudio })),
);

const NAV_GROUPS: readonly {
  readonly group: string;
  readonly items: readonly { id: DocStudioId; label: string; icon: React.ReactNode }[];
}[] = [
  {
    group: "PDF 视觉工坊",
    items: [
      { id: "pdf-pages", label: "页面编排与拆分", icon: <Layers size={13} /> },
      { id: "pdf-image", label: "PDF↔图 / 证件A4", icon: <FileImage size={13} /> },
      { id: "pdf-stamp", label: "中文水印 / 骑缝章", icon: <Stamp size={13} /> },
      { id: "pdf-security", label: "4档压缩与加密", icon: <Lock size={13} /> },
      { id: "pdf-invoice", label: "电子发票拼版/报销", icon: <Receipt size={13} /> },
    ],
  },
  {
    group: "Office 三件套",
    items: [
      { id: "word", label: "Word 预览与互转", icon: <FileText size={13} /> },
      { id: "excel", label: "Excel 拆表与脱敏", icon: <FileSpreadsheet size={13} /> },
      { id: "ppt", label: "PPTX 瘦身与生成", icon: <Presentation size={13} /> },
    ],
  },
  {
    group: "比对与本地引擎",
    items: [
      { id: "diff", label: "跨格式合同红线对比", icon: <FileDiff size={13} /> },
      { id: "privacy-ocr", label: "OCR / 脱敏 / Typst", icon: <ScanText size={13} /> },
    ],
  },
];

export const DocPage: React.FC = () => {
  const env = useAppEnvironment();
  const nav = useMoteNavigation();

  const [studio, setStudio] = useState<DocStudioId>("pdf-pages");
  const [relayedFiles, setRelayedFiles] = useState<LocalFileRef[]>([]);
  const [lastOutput, setLastOutput] = useState<DocSavedOutput | null>(null);
  const [avail, setAvail] = useState<DocAvailability>({
    pdfcpuBuiltin: true,
    paddleOcrReady: false,
    pandocReady: false,
    typstReady: false,
    libreOfficeReady: false,
  });

  useEffect(() => {
    void env.backend
      .call("doc.availability", {})
      .then((res) => {
        const r = res as Partial<DocAvailability>;
        setAvail({
          pdfcpuBuiltin: true,
          paddleOcrReady: Boolean(r.paddleOcrReady),
          pandocReady: Boolean(r.pandocReady),
          typstReady: Boolean(r.typstReady),
          libreOfficeReady: Boolean(r.libreOfficeReady),
        });
      })
      .catch(() => {});
  }, [env]);

  useEffect(() => {
    const relay = nav.consumeRelay(MainRouteIds.doc);
    if (!relay) return;
    if (relay.subTab === "ocr" || relay.subTab === "convert") setStudio("privacy-ocr");
    else if (relay.subTab === "pdf-image") setStudio("pdf-image");
    else if (relay.subTab === "office_diff") setStudio("diff");
    else if (relay.files[0]?.ext === "docx") setStudio("word");
    else if (relay.files[0]?.ext === "xlsx" || relay.files[0]?.ext === "csv") setStudio("excel");
    else if (relay.files[0]?.ext === "pptx") setStudio("ppt");
    else setStudio("pdf-pages");

    if (relay.files.length > 0) {
      setRelayedFiles([...relay.files]);
    }
  }, [nav, nav.pendingRelay]);

  const commonProps = {
    avail,
    relayedFiles,
    onConsumeRelay: () => setRelayedFiles([]),
    onSavedOutput: setLastOutput,
  };

  return (
    <SplitWorkbenchLayout
      sidebarWidthClass="w-[205px]"
      header={
        <>
          <div className="flex items-center gap-2 text-xs font-semibold">
            <span>文档与 PDF 深度工坊</span>
            <MoteBadge tone="success" dot>
              pdf.js + pdf-lib + pdfcpu
            </MoteBadge>
          </div>
          <div className="flex flex-wrap items-center gap-1.5">
            {[
              { id: "paddleocr-json", label: "PaddleOCR", ready: avail.paddleOcrReady },
              { id: "pandoc", label: "Pandoc", ready: avail.pandocReady },
              { id: "typst", label: "Typst", ready: avail.typstReady },
              { id: "libreoffice", label: "LibreOffice", ready: avail.libreOfficeReady },
            ].map((eng) => (
              <button
                key={eng.id}
                type="button"
                onClick={() => nav.navigate(MainRouteIds.engines, { highlightEngineId: eng.id })}
                className="mote-focus-ring inline-flex h-6 items-center gap-1.5 rounded-full px-2.5 text-[11px] font-medium cursor-pointer transition-colors hover:bg-[var(--mote-surface-hover)]"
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
        </>
      }
      sidebar={
        <div className="flex flex-col gap-3.5 p-2.5">
          {NAV_GROUPS.map((g) => (
            <div key={g.group} className="flex flex-col gap-0.5">
              <span
                className="px-2.5 py-1 text-[10px] font-semibold uppercase tracking-wider"
                style={{ color: "var(--mote-text-tertiary)" }}
              >
                {g.group}
              </span>
              {g.items.map((item) => {
                const active = studio === item.id;
                return (
                  <button
                    key={item.id}
                    type="button"
                    data-testid={`doc-studio-${item.id}`}
                    onClick={() => setStudio(item.id)}
                    className="mote-focus-ring flex h-8 items-center gap-2 rounded-[9px] px-2.5 text-xs font-medium cursor-pointer transition-colors"
                    style={{
                      backgroundColor: active ? "var(--mote-accent-soft)" : "transparent",
                      color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                    }}
                  >
                    <span className="shrink-0">{item.icon}</span>
                    <span className="truncate">{item.label}</span>
                  </button>
                );
              })}
            </div>
          ))}
        </div>
      }
      footer={
        lastOutput ? (
          <OutputActionBar
            file={lastOutput.fileRef}
            outputPath={lastOutput.path}
            summary={lastOutput.summary}
            onShowInFolder={() => void env.backend.call("host.showInFolder", { path: lastOutput.path })}
            onSaveAs={() =>
              void env.backend
                .call("host.saveFileAs", { sourcePath: lastOutput.path, defaultName: lastOutput.fileName })
                .then((res) => {
                  if (res.savedPath) showMoteToast(`已另存至：${res.savedPath}`);
                })
            }
            onPinToTray={() => {
              if (lastOutput.fileRef) {
                nav.addToFileTray([lastOutput.fileRef], "文档工坊");
                showMoteToast("已存入全局暂存箱");
              }
            }}
            relayTargets={
              lastOutput.fileRef
                ? [
                    {
                      id: "to-age",
                      label: "age 加密归档",
                      onClick: () =>
                        nav.relayToWorkshop({
                          targetRoute: MainRouteIds.sysgeek,
                          files: [lastOutput.fileRef!],
                          subTab: "files:age",
                          sourceLabel: "文档工坊",
                        }),
                    },
                  ]
                : []
            }
          />
        ) : undefined
      }
    >
      <Suspense
        fallback={
          <div className="flex h-full items-center justify-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
            正在按需加载文档处理模块...
          </div>
        }
      >
        {studio === "pdf-pages" && <PdfPagesStudio {...commonProps} />}
        {studio === "pdf-image" && <PdfImageStudio {...commonProps} />}
        {studio === "pdf-stamp" && <PdfWatermarkStampStudio {...commonProps} />}
        {studio === "pdf-security" && <PdfSecurityOptimizeStudio {...commonProps} />}
        {studio === "pdf-invoice" && <PdfInvoiceImpositionStudio {...commonProps} />}
        {studio === "word" && <WordStudio {...commonProps} />}
        {studio === "excel" && <ExcelStudio {...commonProps} />}
        {studio === "ppt" && <PptStudio {...commonProps} />}
        {studio === "diff" && <DocDiffStudio {...commonProps} />}
        {studio === "privacy-ocr" && <PrivacyOcrConvertStudio {...commonProps} />}
      </Suspense>
    </SplitWorkbenchLayout>
  );
};
