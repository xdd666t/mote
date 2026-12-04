import React, { useEffect, useState } from "react";
import { Archive, FileSpreadsheet, ShieldAlert, SplitSquareVertical, Unlock } from "lucide-react";
import ExcelJS from "exceljs";
import Papa from "papaparse";
import { unzipSync, zipSync } from "fflate";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import {
  MoteBadge,
  MoteButton,
  MoteSelect,
  showMoteToast,
} from "@mote/core-design-system";
import { readLocalBytes, saveDocBytes, stripFileExt, type DocStudioProps } from "../docShared";

function maskChinesePII(val: string): string {
  return val
    .replace(/\b(1[3-9]\d)\d{4}(\d{4})\b/g, "$1****$2")
    .replace(/\b(\d{6})\d{8}(\d{3}[\dXx])\b/g, "$1********$2")
    .replace(/\b([A-Za-z0-9._%+-]{2})[A-Za-z0-9._%+-]*(@[A-Za-z0-9.-]+\.[A-Za-z]{2,})\b/g, "$1***$2");
}

export const ExcelStudio: React.FC<DocStudioProps> = ({
  relayedFiles,
  onConsumeRelay,
  onSavedOutput,
}) => {
  const env = useAppEnvironment();
  const [filePath, setFilePath] = useState("");
  const [fileName, setFileName] = useState("");
  const [rawBytes, setRawBytes] = useState<Uint8Array | null>(null);
  const [headers, setHeaders] = useState<string[]>([]);
  const [rows, setRows] = useState<string[][]>([]);
  const [splitColIdx, setSplitColIdx] = useState(0);
  const [busy, setBusy] = useState(false);

  const loadSheetFile = async (path: string) => {
    setBusy(true);
    try {
      const { bytes, name } = await readLocalBytes(env, path);
      setFilePath(path);
      setFileName(name);
      setRawBytes(bytes);

      if (name.toLowerCase().endsWith(".csv")) {
        const text = new TextDecoder("utf-8").decode(bytes);
        const parsed = Papa.parse<string[]>(text, { skipEmptyLines: true });
        const data = parsed.data;
        setHeaders(data[0] ?? []);
        setRows(data.slice(1));
      } else {
        const wb = new ExcelJS.Workbook();
        await wb.xlsx.load(bytes.slice().buffer);
        const ws = wb.worksheets[0];
        if (!ws) throw new Error("工作簿内未找到工作表");
        const table: string[][] = [];
        ws.eachRow((row) => {
          const vals = Array.isArray(row.values) ? row.values.slice(1) : [];
          table.push(vals.map((v) => (v === null || v === undefined ? "" : typeof v === "object" && "text" in v ? String((v as { text: unknown }).text) : String(v))));
        });
        setHeaders(table[0] ?? []);
        setRows(table.slice(1));
      }
      setSplitColIdx(0);
      showMoteToast(`已加载表格：${name}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "解析表格失败");
    } finally {
      setBusy(false);
    }
  };

  useEffect(() => {
    const hit = relayedFiles.find((f) => f.ext === "xlsx" || f.ext === "csv");
    if (hit) {
      onConsumeRelay();
      void loadSheetFile(hit.path);
    }
  }, [relayedFiles]);

  const exportAs = async (fmt: "csv" | "json" | "md" | "xlsx", targetRows: string[][] = rows, suffix = "") => {
    if (headers.length === 0) return;
    setBusy(true);
    try {
      const stem = stripFileExt(fileName || "sheet") + suffix;
      if (fmt === "csv") {
        const csv = "\uFEFF" + Papa.unparse([headers, ...targetRows]);
        const out = await saveDocBytes(env, new TextEncoder().encode(csv), `${stem}.csv`, filePath, "UTF-8 BOM CSV 导出完成（Excel 打开绝不乱码）");
        onSavedOutput(out);
      } else if (fmt === "json") {
        const objs = targetRows.map((r) => Object.fromEntries(headers.map((h, i) => [h || `col_${i + 1}`, r[i] ?? ""])));
        const out = await saveDocBytes(env, new TextEncoder().encode(JSON.stringify(objs, null, 2)), `${stem}.json`, filePath, `已导出 ${objs.length} 条 JSON 记录`);
        onSavedOutput(out);
      } else if (fmt === "md") {
        const md = [
          `| ${headers.join(" | ")} |`,
          `| ${headers.map(() => "---").join(" | ")} |`,
          ...targetRows.map((r) => `| ${headers.map((_, i) => (r[i] ?? "").replace(/\|/g, "\\|")).join(" | ")} |`),
        ].join("\n");
        const out = await saveDocBytes(env, new TextEncoder().encode(md), `${stem}.md`, filePath, "Markdown 表格导出完成");
        onSavedOutput(out);
      } else {
        const wb = new ExcelJS.Workbook();
        const ws = wb.addWorksheet("Data");
        ws.addRow(headers);
        ws.getRow(1).font = { bold: true };
        targetRows.forEach((r) => ws.addRow(r));
        const buf = await wb.xlsx.writeBuffer();
        const out = await saveDocBytes(env, new Uint8Array(buf as ArrayBuffer), `${stem}.xlsx`, filePath, `Excel 导出完成 (${targetRows.length} 行)`);
        onSavedOutput(out);
      }
      showMoteToast(`导出 ${fmt.toUpperCase()} 成功`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "导出失败");
    } finally {
      setBusy(false);
    }
  };

  const handleDedupAndMask = async () => {
    if (rows.length === 0) return;
    const seen = new Set<string>();
    const cleaned: string[][] = [];
    for (const r of rows) {
      const key = JSON.stringify(r);
      if (seen.has(key)) continue;
      seen.add(key);
      cleaned.push(r.map((cell) => maskChinesePII(cell)));
    }
    setRows(cleaned);
    await exportAs("xlsx", cleaned, "_masked_dedup");
    showMoteToast(`已去重 ${rows.length - cleaned.length} 行并完成手机/身份证/邮箱脱敏`);
  };

  const handleSplitByColumnZip = async () => {
    if (headers.length === 0 || rows.length === 0) return;
    setBusy(true);
    try {
      const groups = new Map<string, string[][]>();
      for (const r of rows) {
        const key = (r[splitColIdx] || "未分类").trim() || "未分类";
        const list = groups.get(key) ?? [];
        list.push(r);
        groups.set(key, list);
      }
      const filesMap: Record<string, Uint8Array> = {};
      for (const [groupKey, groupRows] of groups.entries()) {
        const wb = new ExcelJS.Workbook();
        const ws = wb.addWorksheet("Sheet1");
        ws.addRow(headers);
        ws.getRow(1).font = { bold: true };
        groupRows.forEach((r) => ws.addRow(r));
        const buf = await wb.xlsx.writeBuffer();
        const safe = groupKey.replace(/[\\/:*?"<>|]/g, "_");
        filesMap[`${safe}.xlsx`] = new Uint8Array(buf as ArrayBuffer);
      }
      const zipped = zipSync(filesMap, { level: 2 });
      const copy = new Uint8Array(zipped.byteLength);
      copy.set(zipped);
      const out = await saveDocBytes(
        env,
        copy,
        `${stripFileExt(fileName)}_split_${groups.size}sheets.zip`,
        filePath,
        `已按「${headers[splitColIdx]}」列拆分为 ${groups.size} 份独立 Excel 并打包 ZIP`,
      );
      onSavedOutput(out);
      showMoteToast(`按列拆分完成：共 ${groups.size} 份 Excel`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "按列拆分失败");
    } finally {
      setBusy(false);
    }
  };

  const handleUnlockSheetProtection = async () => {
    if (!rawBytes || !fileName.toLowerCase().endsWith(".xlsx")) {
      showMoteToast("请先打开 .xlsx 工作簿");
      return;
    }
    setBusy(true);
    try {
      const files = unzipSync(rawBytes);
      const decoder = new TextDecoder("utf-8");
      const encoder = new TextEncoder();
      let unlockedCount = 0;
      for (const [k, v] of Object.entries(files)) {
        if (/^xl\/worksheets\/sheet\d+\.xml$/i.test(k)) {
          const xml = decoder.decode(v);
          const stripped = xml.replace(/<sheetProtection[^>]*\/>/g, "");
          if (stripped.length !== xml.length) {
            files[k] = encoder.encode(stripped);
            unlockedCount++;
          }
        }
      }
      const repacked = zipSync(files, { level: 3 });
      const copy = new Uint8Array(repacked.byteLength);
      copy.set(repacked);
      const out = await saveDocBytes(
        env,
        copy,
        `${stripFileExt(fileName)}_unlocked.xlsx`,
        filePath,
        unlockedCount > 0 ? `已移除 ${unlockedCount} 张工作表的编辑密码保护` : "未检测到工作表保护锁，已输出原样副本",
      );
      onSavedOutput(out);
      showMoteToast(unlockedCount > 0 ? `已解锁 ${unlockedCount} 张工作表` : "该工作簿无表级保护锁");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "解锁失败");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="flex h-full min-h-0 flex-col gap-3 p-4">
      <div
        className="flex flex-wrap items-center justify-between gap-2 rounded-[12px] p-3"
        style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
      >
        <div className="flex flex-wrap items-center gap-2">
          <MoteButton
            variant="primary"
            size="sm"
            icon={<FileSpreadsheet size={13} />}
            disabled={busy}
            onClick={async () => {
              const r = await env.backend.call("host.pickFile", { title: "选择 Excel (.xlsx) 或 CSV" });
              if (r.path) await loadSheetFile(r.path);
            }}
          >
            打开 XLSX / CSV
          </MoteButton>
          <MoteButton size="sm" variant="secondary" disabled={headers.length === 0 || busy} onClick={() => void exportAs("csv")}>
            转 CSV (UTF-8 BOM)
          </MoteButton>
          <MoteButton size="sm" variant="secondary" disabled={headers.length === 0 || busy} onClick={() => void exportAs("json")}>
            转 JSON
          </MoteButton>
          <MoteButton size="sm" variant="secondary" disabled={headers.length === 0 || busy} onClick={() => void exportAs("md")}>
            转 Markdown 表
          </MoteButton>
          <MoteButton size="sm" variant="soft" icon={<ShieldAlert size={12} />} disabled={rows.length === 0 || busy} onClick={() => void handleDedupAndMask()}>
            去重 + 敏感隐私脱敏
          </MoteButton>
          <MoteButton size="sm" variant="ghost" icon={<Unlock size={12} />} disabled={!rawBytes || busy} onClick={() => void handleUnlockSheetProtection()}>
            移除工作表锁定
          </MoteButton>
        </div>

        {headers.length > 0 && (
          <div className="flex items-center gap-1.5 text-xs">
            <SplitSquareVertical size={13} />
            <MoteSelect value={String(splitColIdx)} onChange={(e) => setSplitColIdx(Number(e.target.value))}>
              {headers.map((h, i) => (
                <option key={i} value={i}>
                  按「{h || `第${i + 1}列`}」拆表
                </option>
              ))}
            </MoteSelect>
            <MoteButton size="sm" variant="secondary" icon={<Archive size={12} />} disabled={busy} onClick={() => void handleSplitByColumnZip()}>
              拆分 ZIP
            </MoteButton>
          </div>
        )}
      </div>

      <div
        className="min-h-0 flex-1 overflow-auto rounded-[12px]"
        style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
      >
        {headers.length > 0 ? (
          <>
            <div className="flex items-center justify-between px-3 py-1.5 text-[11px]" style={{ borderBottom: "1px solid var(--mote-border)", color: "var(--mote-text-tertiary)" }}>
              <span>{fileName} · 预览前 100 行</span>
              <MoteBadge tone="neutral">{rows.length} 行 × {headers.length} 列</MoteBadge>
            </div>
            <table className="w-full border-collapse text-left text-xs">
              <thead>
                <tr style={{ backgroundColor: "var(--mote-surface-subtle)", borderBottom: "1px solid var(--mote-border)" }}>
                  {headers.map((h, i) => (
                    <th key={i} className="whitespace-nowrap px-3 py-2 font-semibold">{h || `Col ${i + 1}`}</th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {rows.slice(0, 100).map((r, ri) => (
                  <tr key={ri} style={{ borderBottom: "1px solid var(--mote-border)" }}>
                    {headers.map((_, ci) => (
                      <td key={ci} className="max-w-[240px] truncate px-3 py-1.5 font-mono text-[11px]">
                        {r[ci] ?? ""}
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </>
        ) : (
          <div className="flex h-full min-h-[300px] items-center justify-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
            打开 .xlsx / .csv：支持按列一键拆分为多个 Excel、去重与手机号/身份证脱敏、UTF-8 BOM 无乱码转换及移除工作表保护锁
          </div>
        )}
      </div>
    </div>
  );
};
