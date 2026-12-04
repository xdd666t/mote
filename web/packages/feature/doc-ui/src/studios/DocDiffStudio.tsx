import React, { useMemo, useState } from "react";
import { diffChars, diffLines } from "diff";
import { Download, FileDiff, FileUp, GitCompare } from "lucide-react";
import mammoth from "mammoth";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { MoteBadge, MoteButton, MoteSegmentedTabs, showMoteToast } from "@mote/core-design-system";
import { loadPdfJs, readLocalBytes, saveDocBytes, type DocStudioProps } from "../docShared";

async function extractAnyDocText(env: ReturnType<typeof useAppEnvironment>, path: string): Promise<{ name: string; text: string }> {
  const { bytes, name } = await readLocalBytes(env, path);
  const lower = name.toLowerCase();
  if (lower.endsWith(".docx")) {
    const { value } = await mammoth.extractRawText({ arrayBuffer: bytes.slice().buffer });
    return { name, text: value.trim() };
  }
  if (lower.endsWith(".pdf")) {
    const pdfjs = await loadPdfJs();
    const doc = await pdfjs.getDocument({ data: bytes.slice() }).promise;
    const chunks: string[] = [];
    for (let i = 1; i <= doc.numPages; i++) {
      const page = await doc.getPage(i);
      const tc = await page.getTextContent();
      chunks.push(tc.items.map((it) => ("str" in it ? it.str : "")).join(""));
    }
    await doc.destroy();
    return { name, text: chunks.join("\n") };
  }
  return { name, text: new TextDecoder("utf-8").decode(bytes) };
}

export const DocDiffStudio: React.FC<DocStudioProps> = ({ onSavedOutput }) => {
  const env = useAppEnvironment();
  const [leftLabel, setLeftLabel] = useState("旧版文档 / 原稿");
  const [rightLabel, setRightLabel] = useState("新版文档 / 修订稿");
  const [leftText, setLeftText] = useState("甲方与乙方签署本技术服务合同。\n合同总金额：人民币 50,000 元整。\n交付周期：自签约日起 30 个自然日内完成。\n保密条款：双方须严格遵守三年保密义务。");
  const [rightText, setRightText] = useState("甲方与乙方签署本技术开发与维护合同。\n合同总金额：人民币 48,000 元整（含税 6%）。\n交付周期：自签约日起 25 个工作日内完成。\n保密条款：双方须严格遵守五年保密义务。");
  const [viewMode, setViewMode] = useState<"char" | "line">("char");
  const [busy, setBusy] = useState(false);

  const charParts = useMemo(() => diffChars(leftText, rightText), [leftText, rightText]);
  const lineParts = useMemo(() => diffLines(leftText, rightText), [leftText, rightText]);

  const stats = useMemo(() => {
    let added = 0;
    let removed = 0;
    charParts.forEach((p) => {
      if (p.added) added += p.value.length;
      if (p.removed) removed += p.value.length;
    });
    return { added, removed };
  }, [charParts]);

  const pickSide = async (side: "left" | "right") => {
    const r = await env.backend.call("host.pickFile", {
      title: `选择${side === "left" ? "原版" : "修订版"}文档 (DOCX / PDF / MD / TXT)`,
    });
    if (!r.path) return;
    setBusy(true);
    try {
      const { name, text } = await extractAnyDocText(env, r.path);
      if (side === "left") {
        setLeftLabel(name);
        setLeftText(text);
      } else {
        setRightLabel(name);
        setRightText(text);
      }
      showMoteToast(`已提取文档正文：${name} (${text.length} 字)`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "读取文档失败");
    } finally {
      setBusy(false);
    }
  };

  const handleExportHtmlReport = async () => {
    const htmlBody = charParts
      .map((p) => {
        const esc = p.value.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/\n/g, "<br/>");
        if (p.added) return `<ins style="background:#dcfce7;color:#166534;text-decoration:none;padding:0 2px">${esc}</ins>`;
        if (p.removed) return `<del style="background:#fee2e2;color:#991b1b;padding:0 2px">${esc}</del>`;
        return `<span>${esc}</span>`;
      })
      .join("");
    const fullHtml = `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><title>文档差异比对报告</title><style>body{font-family:"Microsoft YaHei",sans-serif;max-width:920px;margin:32px auto;line-height:1.85;padding:0 20px;color:#0f172a}</style></head><body><h2>跨格式文档差异红线报告</h2><p style="color:#64748b;font-size:13px">基准：${leftLabel} → 修订：${rightLabel}（+${stats.added} 字 / -${stats.removed} 字）</p><hr/><div>${htmlBody}</div></body></html>`;
    const out = await saveDocBytes(
      env,
      new TextEncoder().encode(fullHtml),
      "mote_contract_diff_report.html",
      undefined,
      `合同红线差异报告 HTML 已导出 (+${stats.added} / -${stats.removed} 字符)`,
    );
    onSavedOutput(out);
    showMoteToast("独立 HTML 差异报告已导出");
  };

  return (
    <div className="flex h-full min-h-0 flex-col gap-3 p-4">
      <div
        className="flex flex-wrap items-center justify-between gap-2 rounded-[12px] p-3"
        style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
      >
        <div className="flex flex-wrap items-center gap-2">
          <MoteButton size="sm" variant="secondary" icon={<FileUp size={12} />} disabled={busy} onClick={() => void pickSide("left")}>
            载入基准文档 (.docx/.pdf/.md)
          </MoteButton>
          <MoteButton size="sm" variant="secondary" icon={<FileUp size={12} />} disabled={busy} onClick={() => void pickSide("right")}>
            载入修订文档 (.docx/.pdf/.md)
          </MoteButton>
          <MoteSegmentedTabs
            variant="subtle"
            value={viewMode}
            onChange={setViewMode}
            items={[
              { id: "char", label: "中文逐字红线高亮", icon: <GitCompare size={12} /> },
              { id: "line", label: "段落行级 Diff", icon: <FileDiff size={12} /> },
            ]}
          />
        </div>

        <div className="flex items-center gap-2">
          <MoteBadge tone="success">+{stats.added} 字</MoteBadge>
          <MoteBadge tone="danger">-{stats.removed} 字</MoteBadge>
          <MoteButton size="sm" variant="primary" icon={<Download size={12} />} onClick={() => void handleExportHtmlReport()}>
            导出红线 HTML 报告
          </MoteButton>
        </div>
      </div>

      <div className="grid gap-3 md:grid-cols-2">
        <div className="flex flex-col gap-1">
          <span className="text-[11px] font-medium" style={{ color: "var(--mote-text-tertiary)" }}>{leftLabel}</span>
          <textarea
            value={leftText}
            onChange={(e) => setLeftText(e.target.value)}
            rows={6}
            className="rounded-[10px] p-2.5 font-mono text-xs leading-5 outline-none"
            style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
          />
        </div>
        <div className="flex flex-col gap-1">
          <span className="text-[11px] font-medium" style={{ color: "var(--mote-text-tertiary)" }}>{rightLabel}</span>
          <textarea
            value={rightText}
            onChange={(e) => setRightText(e.target.value)}
            rows={6}
            className="rounded-[10px] p-2.5 font-mono text-xs leading-5 outline-none"
            style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
          />
        </div>
      </div>

      <div
        className="min-h-0 flex-1 overflow-y-auto rounded-[12px] p-4 text-xs leading-7"
        style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
      >
        {viewMode === "char" ? (
          <div className="whitespace-pre-wrap break-words">
            {charParts.map((p, i) => (
              <span
                key={i}
                style={{
                  backgroundColor: p.added
                    ? "var(--mote-success-soft)"
                    : p.removed
                      ? "var(--mote-danger-soft)"
                      : "transparent",
                  color: p.added
                    ? "var(--mote-success)"
                    : p.removed
                      ? "var(--mote-danger)"
                      : "var(--mote-text-primary)",
                  textDecoration: p.removed ? "line-through" : "none",
                }}
              >
                {p.value}
              </span>
            ))}
          </div>
        ) : (
          <div className="flex flex-col font-mono text-xs leading-6">
            {lineParts.map((p, i) => (
              <div
                key={i}
                className="whitespace-pre-wrap px-2.5 py-0.5"
                style={{
                  backgroundColor: p.added
                    ? "var(--mote-success-soft)"
                    : p.removed
                      ? "var(--mote-danger-soft)"
                      : "transparent",
                  color: p.added
                    ? "var(--mote-success)"
                    : p.removed
                      ? "var(--mote-danger)"
                      : "var(--mote-text-secondary)",
                }}
              >
                {p.added ? "+ " : p.removed ? "- " : "  "}
                {p.value.trimEnd()}
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  );
};
