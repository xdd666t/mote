import React, { useEffect, useState } from "react";
import { FilePlus2, FileSpreadsheet, Printer, Receipt } from "lucide-react";
import { PDFDocument, rgb } from "@cantoo/pdf-lib";
import ExcelJS from "exceljs";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { formatBytes } from "@mote/core-foundation";
import { MoteBadge, MoteButton, MoteSelect, showMoteToast } from "@mote/core-design-system";
import { loadPdfJs, readLocalBytes, saveDocBytes, type DocStudioProps } from "../docShared";

interface ParsedInvoiceRow {
  fileName: string;
  path: string;
  bytes: Uint8Array;
  invoiceNo: string;
  date: string;
  seller: string;
  amount: string;
}

function parseChineseInvoiceText(text: string, fileName: string): Omit<ParsedInvoiceRow, "fileName" | "path" | "bytes"> {
  const flat = text.replace(/\s+/g, " ");
  const noMatch =
    flat.match(/发票号码[：:\s]*([0-9]{8,22})/) ||
    flat.match(/([0-9]{20})/) ||
    flat.match(/No\.?\s*([0-9]{8,12})/i);
  const dateMatch =
    flat.match(/(\d{4}\s*年\s*\d{1,2}\s*月\s*\d{1,2}\s*日)/) ||
    flat.match(/(\d{4}-\d{2}-\d{2})/);
  const amtMatches = Array.from(flat.matchAll(/[¥￥]\s*([0-9]+(?:\.[0-9]{1,2})?)/g)).map((m) => Number(m[1]));
  const maxAmt = amtMatches.length > 0 ? Math.max(...amtMatches).toFixed(2) : "";
  const sellerMatch =
    flat.match(/销售方[^名]*名称[：:\s]*([^\s销购税]{2,40})/) ||
    flat.match(/名\s*称[：:\s]*([^\s]{2,36}(?:公司|酒店|店|中心|商行|事务所))/);

  return {
    invoiceNo: noMatch?.[1] ?? "未自动识别",
    date: dateMatch?.[1]?.replace(/\s+/g, "") ?? "",
    seller: sellerMatch?.[1] ?? fileName.replace(/\.pdf$/i, ""),
    amount: maxAmt,
  };
}

export const PdfInvoiceImpositionStudio: React.FC<DocStudioProps> = ({
  relayedFiles,
  onConsumeRelay,
  onSavedOutput,
}) => {
  const env = useAppEnvironment();
  const [rows, setRows] = useState<ParsedInvoiceRow[]>([]);
  const [layoutMode, setLayoutMode] = useState<"2in1" | "4in1">("2in1");
  const [busy, setBusy] = useState(false);

  const loadInvoices = async (paths: string[]) => {
    const pdfs = paths.filter((p) => p.toLowerCase().endsWith(".pdf"));
    if (pdfs.length === 0) return;
    setBusy(true);
    try {
      const pdfjs = await loadPdfJs();
      const parsed: ParsedInvoiceRow[] = [];
      for (const p of pdfs) {
        const { bytes, name } = await readLocalBytes(env, p);
        let text = "";
        try {
          const doc = await pdfjs.getDocument({ data: bytes.slice() }).promise;
          const page = await doc.getPage(1);
          const content = await page.getTextContent();
          text = content.items.map((it) => ("str" in it ? it.str : "")).join(" ");
          await doc.destroy();
        } catch {
          // fallback
        }
        parsed.push({
          fileName: name,
          path: p,
          bytes,
          ...parseChineseInvoiceText(text, name),
        });
      }
      setRows((prev) => [...prev, ...parsed]);
      showMoteToast(`已解析 ${parsed.length} 张电子发票`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "解析发票失败");
    } finally {
      setBusy(false);
    }
  };

  useEffect(() => {
    const pdfs = relayedFiles.filter((f) => f.ext === "pdf").map((f) => f.path);
    if (pdfs.length > 0) {
      onConsumeRelay();
      void loadInvoices(pdfs);
    }
  }, [relayedFiles]);

  const handleImposePdf = async () => {
    if (rows.length === 0) return;
    setBusy(true);
    try {
      const outDoc = await PDFDocument.create();
      const perSheet = layoutMode === "2in1" ? 2 : 4;
      const a4W = layoutMode === "2in1" ? 595.28 : 841.89;
      const a4H = layoutMode === "2in1" ? 841.89 : 595.28;
      const margin = 18;

      for (let i = 0; i < rows.length; i += perSheet) {
        const sheet = outDoc.addPage([a4W, a4H]);
        const chunk = rows.slice(i, i + perSheet);

        // 虚线裁剪线
        if (layoutMode === "2in1") {
          sheet.drawLine({
            start: { x: margin, y: a4H / 2 },
            end: { x: a4W - margin, y: a4H / 2 },
            thickness: 0.6,
            color: rgb(0.7, 0.72, 0.76),
            dashArray: [5, 4],
          });
        } else {
          sheet.drawLine({
            start: { x: margin, y: a4H / 2 },
            end: { x: a4W - margin, y: a4H / 2 },
            thickness: 0.6,
            color: rgb(0.7, 0.72, 0.76),
            dashArray: [5, 4],
          });
          sheet.drawLine({
            start: { x: a4W / 2, y: margin },
            end: { x: a4W / 2, y: a4H - margin },
            thickness: 0.6,
            color: rgb(0.7, 0.72, 0.76),
            dashArray: [5, 4],
          });
        }

        for (let slot = 0; slot < chunk.length; slot++) {
          const inv = chunk[slot]!;
          const srcDoc = await PDFDocument.load(inv.bytes, { ignoreEncryption: true });
          const [embedded] = await outDoc.embedPages([srcDoc.getPage(0)]);
          if (!embedded) continue;

          const boxW = layoutMode === "2in1" ? a4W - margin * 2 : a4W / 2 - margin * 2;
          const boxH = a4H / 2 - margin * 2;
          const scale = Math.min(boxW / embedded.width, boxH / embedded.height);
          const dw = embedded.width * scale;
          const dh = embedded.height * scale;

          let ox = margin;
          let oy = margin;
          if (layoutMode === "2in1") {
            ox = (a4W - dw) / 2;
            oy = slot === 0 ? a4H / 2 + (boxH - dh) / 2 + margin : (boxH - dh) / 2 + margin;
          } else {
            const col = slot % 2;
            const row = Math.floor(slot / 2);
            ox = col * (a4W / 2) + margin + (boxW - dw) / 2;
            oy = (1 - row) * (a4H / 2) + margin + (boxH - dh) / 2;
          }
          sheet.drawPage(embedded, { x: ox, y: oy, width: dw, height: dh });
        }
      }

      const bytes = await outDoc.save();
      const out = await saveDocBytes(
        env,
        bytes,
        `mote_invoices_${layoutMode}_${rows.length}pcs.pdf`,
        rows[0]?.path,
        `电子发票 ${layoutMode === "2in1" ? "2合1 纵向" : "4合1 横向"} 矢量拼版完成 (${rows.length} 张 · ${formatBytes(bytes.byteLength)})`,
      );
      onSavedOutput(out);
      showMoteToast("电子发票 A4 拼版 PDF 已导出");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "拼版失败");
    } finally {
      setBusy(false);
    }
  };

  const handleExportExcelLedger = async () => {
    if (rows.length === 0) return;
    setBusy(true);
    try {
      const wb = new ExcelJS.Workbook();
      const ws = wb.addWorksheet("发票报销台账");
      ws.columns = [
        { header: "序号", key: "idx", width: 8 },
        { header: "文件名", key: "fileName", width: 28 },
        { header: "发票号码", key: "invoiceNo", width: 24 },
        { header: "开票日期", key: "date", width: 16 },
        { header: "销售方", key: "seller", width: 32 },
        { header: "价税合计 (元)", key: "amount", width: 16 },
      ];
      ws.getRow(1).font = { bold: true };
      let total = 0;
      rows.forEach((r, idx) => {
        const num = Number(r.amount) || 0;
        total += num;
        ws.addRow({
          idx: idx + 1,
          fileName: r.fileName,
          invoiceNo: r.invoiceNo,
          date: r.date,
          seller: r.seller,
          amount: num || r.amount,
        });
      });
      const sumRow = ws.addRow({ idx: "合计", amount: Number(total.toFixed(2)) });
      sumRow.font = { bold: true };
      const buf = await wb.xlsx.writeBuffer();
      const out = await saveDocBytes(
        env,
        new Uint8Array(buf as ArrayBuffer),
        `mote_invoice_reimbursement_${rows.length}pcs.xlsx`,
        rows[0]?.path,
        `报销台账 Excel 已导出（共 ${rows.length} 张，合计 ￥${total.toFixed(2)}）`,
      );
      onSavedOutput(out);
      showMoteToast(`报销汇总表已导出：${out.fileName}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "导出报销台账失败");
    } finally {
      setBusy(false);
    }
  };

  const totalAmount = rows.reduce((acc, r) => acc + (Number(r.amount) || 0), 0);

  return (
    <div className="flex h-full min-h-0 flex-col gap-3 overflow-y-auto p-4">
      <div
        className="flex flex-wrap items-center justify-between gap-2 rounded-[12px] p-3.5"
        style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
      >
        <div className="flex items-center gap-2">
          <MoteButton
            variant="primary"
            size="sm"
            icon={<FilePlus2 size={13} />}
            disabled={busy}
            onClick={async () => {
              const r = await env.backend.call("host.pickFiles", {
                title: "选择多张电子发票 PDF",
                extensions: ["pdf"],
              });
              if (r.paths.length > 0) await loadInvoices(r.paths);
            }}
          >
            导入电子发票 PDF ({rows.length})
          </MoteButton>
          <MoteSelect value={layoutMode} onChange={(e) => setLayoutMode(e.target.value as "2in1" | "4in1")}>
            <option value="2in1">A4 纵向 2 合 1（带虚线裁剪）</option>
            <option value="4in1">A4 横向 4 合 1（省纸紧凑）</option>
          </MoteSelect>
        </div>

        <div className="flex items-center gap-2">
          {rows.length > 0 && (
            <MoteBadge tone="accent">合计 ￥{totalAmount.toFixed(2)}</MoteBadge>
          )}
          <MoteButton size="sm" variant="secondary" icon={<FileSpreadsheet size={13} />} disabled={rows.length === 0 || busy} onClick={() => void handleExportExcelLedger()}>
            导出报销台账 .xlsx
          </MoteButton>
          <MoteButton size="sm" variant="primary" icon={<Printer size={13} />} disabled={rows.length === 0 || busy} onClick={() => void handleImposePdf()}>
            生成 A4 矢量拼版 PDF
          </MoteButton>
        </div>
      </div>

      <div
        className="min-h-0 flex-1 overflow-auto rounded-[12px]"
        style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
      >
        {rows.length > 0 ? (
          <table className="w-full border-collapse text-left text-xs">
            <thead>
              <tr style={{ backgroundColor: "var(--mote-surface-subtle)", borderBottom: "1px solid var(--mote-border)" }}>
                <th className="px-3 py-2">#</th>
                <th className="px-3 py-2">文件名</th>
                <th className="px-3 py-2">发票号码</th>
                <th className="px-3 py-2">开票日期</th>
                <th className="px-3 py-2">销售方</th>
                <th className="px-3 py-2 text-right">金额 (元)</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((r, i) => (
                <tr key={r.path + i} style={{ borderBottom: "1px solid var(--mote-border)" }}>
                  <td className="px-3 py-2 font-mono">{i + 1}</td>
                  <td className="max-w-[180px] truncate px-3 py-2">{r.fileName}</td>
                  <td className="px-3 py-2 font-mono">{r.invoiceNo}</td>
                  <td className="px-3 py-2 font-mono">{r.date || "-"}</td>
                  <td className="max-w-[220px] truncate px-3 py-2">{r.seller}</td>
                  <td className="px-3 py-2 text-right font-mono font-semibold">{r.amount ? `￥${r.amount}` : "-"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        ) : (
          <div className="flex h-full min-h-[300px] flex-col items-center justify-center gap-2 text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
            <Receipt size={22} />
            <span>批量导入多张 PDF 电子发票：矢量 2 合 1 / 4 合 1 拼版打印，自动提取金额导出报销 Excel 台账</span>
          </div>
        )}
      </div>
    </div>
  );
};
