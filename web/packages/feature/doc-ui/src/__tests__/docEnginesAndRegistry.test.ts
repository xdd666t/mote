import { describe, expect, it } from "vitest";
import { PDFDocument } from "@cantoo/pdf-lib";
import { unzipSync } from "fflate";
import {
  ALL_TOOL_IDS,
  createOfficeFileFromBytes,
  getRecommendedNextTools,
  OFFICE_TOOLS,
  parsePageRanges,
  searchTools,
} from "../office/business";
import { pushLruKeepAliveSlot, resolveRelayToolId } from "../host/useDocWorkspaceController";
import { computeDocumentDiff } from "../office/features/doc-diff/services/docDiffEngine";
import { parseInvoiceMetadataFromText, sumInvoiceAmounts } from "../office/features/pdf-imposition/services/invoiceParser";
import { buildDocxFromMarkdown } from "../office/features/word-studio/services/markdownToDocx";
import { auditDocumentPrivacy, scrubAndReAuditDocument } from "../office/features/privacy-scrub/services/privacyScrubEngine";

describe("Mote Doc 15-workshop registry, routing, and offline engines", () => {
  it("registers all 15 production workshops including Mote native OCR and engine-convert", () => {
    expect(OFFICE_TOOLS.length).toBe(15);
    expect(ALL_TOOL_IDS.length).toBe(15);
    const ids = new Set(OFFICE_TOOLS.map((t) => t.id));
    expect(ids.has("pdf-pages")).toBe(true);
    expect(ids.has("pdf-watermark-stamp")).toBe(true);
    expect(ids.has("pdf-convert")).toBe(true);
    expect(ids.has("word-studio")).toBe(true);
    expect(ids.has("excel-studio")).toBe(true);
    expect(ids.has("ppt-studio")).toBe(true);
    expect(ids.has("doc-diff")).toBe(true);
    expect(ids.has("privacy-scrub")).toBe(true);
    expect(ids.has("doc-ocr")).toBe(true);
    expect(ids.has("doc-engine-convert")).toBe(true);
  });

  it("supports fuzzy Chinese/pinyin/extension search and smart workflow recommendations", () => {
    expect(searchTools("qfz")[0]?.id).toBe("pdf-watermark-stamp");
    expect(searchTools("fp")[0]?.id).toBe("pdf-imposition");
    expect(searchTools("ocr")[0]?.id).toBe("doc-ocr");
    expect(searchTools("typst")[0]?.id).toBe("doc-engine-convert");

    const pdfNext = getRecommendedNextTools([{ extension: "pdf" }], "pdf-pages");
    expect(pdfNext[0]?.id).toBe("pdf-compress");
    expect(pdfNext.some((t) => t.id === "pdf-watermark-stamp")).toBe(true);

    const ocrNext = getRecommendedNextTools([{ extension: "md" }], "doc-ocr");
    expect(ocrNext[0]?.id).toBe("word-studio");
  });

  it("maps legacy and new relay subTabs accurately and enforces 3-slot LRU keep-alive", () => {
    expect(resolveRelayToolId("pdf-watermark-stamp")).toBe("pdf-watermark-stamp");
    expect(resolveRelayToolId("ocr")).toBe("doc-ocr");
    expect(resolveRelayToolId("convert")).toBe("doc-engine-convert");
    expect(resolveRelayToolId(undefined, "docx")).toBe("word-studio");
    expect(resolveRelayToolId(undefined, "xlsx")).toBe("excel-studio");
    expect(resolveRelayToolId(undefined, "pptx")).toBe("ppt-studio");

    let slots = pushLruKeepAliveSlot(["pdf-pages"], "word-studio");
    slots = pushLruKeepAliveSlot(slots, "excel-studio");
    slots = pushLruKeepAliveSlot(slots, "doc-ocr");
    expect(slots).toEqual(["word-studio", "excel-studio", "doc-ocr"]);
  });

  it("parses page ranges with validation and deduplication", () => {
    const valid = parsePageRanges("1-3, 5, 2, 8-10", 10);
    expect(valid.error).toBeNull();
    expect(valid.pages).toEqual([1, 2, 3, 5, 8, 9, 10]);

    const invalid = parsePageRanges("1-99", 5);
    expect(invalid.error).toBeTruthy();
  });

  it("computes CJK word-level contract diff and flags high-risk numeric/amount changes", async () => {
    const res = await computeDocumentDiff(
      "甲方支付合同金额 50,000 元，交付周期 30 天。",
      "甲方支付合同金额 48,000 元，交付周期 25 天。",
      {
        granularity: "word-cjk",
        ignoreWhitespace: false,
        ignoreCase: false,
        ignorePunctuation: false,
        onlyChanged: false,
      },
    );
    expect(res.rowChangeCount).toBeGreaterThan(0);
    expect(res.numericChangeIndices.length).toBeGreaterThan(0);
    expect(res.similarityPct).toBeLessThan(100);
  });

  it("extracts structured Chinese e-invoice metadata and sums amounts accurately", () => {
    const meta = parseInvoiceMetadataFromText(
      "电子发票（普通发票） 发票号码：24312000000123456789 开票日期：2026年08月15日 购买方名称：星尘科技有限公司 销售方名称：云帆商旅服务有限公司 价税合计（小写）￥1,288.50",
      "inv_01.pdf",
    );
    expect(meta.invoiceNo).toBe("24312000000123456789");
    expect(meta.invoiceDate).toBe("2026-08-15");
    expect(meta.amount).toBeCloseTo(1288.5, 2);
    expect(sumInvoiceAmounts([meta, { amount: 11.5 }])).toBeCloseTo(1300, 2);
  });

  it("builds valid formatted .docx from Markdown with Chinese headings and tables", async () => {
    const bytes = await buildDocxFromMarkdown(
      "# 季度汇报\n\n## 核心指标\n\n| 指标 | 数值 |\n| --- | --- |\n| 离线率 | 100% |\n\n- **重点**：本地零上传",
      "modern",
      "季度汇报",
    );
    expect(bytes.byteLength).toBeGreaterThan(1000);
    const entries = unzipSync(bytes);
    expect(entries["word/document.xml"]).toBeDefined();
    const xml = new TextDecoder("utf-8").decode(entries["word/document.xml"]);
    expect(xml).toContain("季度汇报");
    expect(xml).toContain("离线率");
  });

  it("audits, scrubs, and re-verifies PDF privacy metadata down to zero findings", async () => {
    const doc = await PDFDocument.create();
    doc.addPage([595, 842]);
    doc.setTitle("机密报价单");
    doc.setAuthor("张三（财务部）");
    doc.setCreator("Internal ERP");
    doc.setProducer("Custom PDF Maker");
    const rawBytes = await doc.save();

    const file = createOfficeFileFromBytes({ name: "secret.pdf", bytes: rawBytes });
    const before = await auditDocumentPrivacy(file);
    expect(before.length).toBeGreaterThanOrEqual(3);

    const { cleanedFile, postFindings } = await scrubAndReAuditDocument(file, {
      clearCoreProps: true,
      clearAppAndHistory: true,
      clearCommentsAndRevisions: true,
    });
    expect(cleanedFile.bytes.byteLength).toBeGreaterThan(100);
    expect(postFindings.length).toBe(0);
  });
});
