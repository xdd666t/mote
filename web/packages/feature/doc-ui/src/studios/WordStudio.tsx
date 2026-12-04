import React, { useEffect, useRef, useState } from "react";
import { Archive, FileCode2, FileText, FileUp, Layers } from "lucide-react";
import { renderAsync } from "docx-preview";
import mammoth from "mammoth";
import TurndownService from "turndown";
import DOMPurify from "dompurify";
import { Document, HeadingLevel, Packer, Paragraph, TextRun } from "docx";
import { unzipSync, zipSync } from "fflate";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { formatBytes } from "@mote/core-foundation";
import {
  MoteBadge,
  MoteButton,
  MoteSegmentedTabs,
  MoteSelect,
  showMoteToast,
} from "@mote/core-design-system";
import { readLocalBytes, saveDocBytes, stripFileExt, type DocStudioProps } from "../docShared";

export const WordStudio: React.FC<DocStudioProps> = ({
  relayedFiles,
  onConsumeRelay,
  onSavedOutput,
}) => {
  const env = useAppEnvironment();
  const previewRef = useRef<HTMLDivElement | null>(null);
  const [subMode, setSubMode] = useState<"preview" | "md2docx">("preview");
  const [docxPath, setDocxPath] = useState("");
  const [docxName, setDocxName] = useState("");
  const [docxBytes, setDocxBytes] = useState<Uint8Array | null>(null);
  const [mdText, setMdText] = useState("# 项目季度总结报告\n\n## 核心进展\n\n- 完成本地桌面端全套离线工具引擎建设\n- 全部数据 100% 本地闭环处理\n\n## 后续计划\n\n持续打磨稳定性与批处理效率。");
  const [templateStyle, setTemplateStyle] = useState<"business" | "tech" | "minimal">("business");
  const [busy, setBusy] = useState(false);

  const openDocx = async (path: string) => {
    setBusy(true);
    try {
      const { bytes, name } = await readLocalBytes(env, path);
      setDocxPath(path);
      setDocxName(name);
      setDocxBytes(bytes);
      setSubMode("preview");
      if (previewRef.current) {
        previewRef.current.innerHTML = "";
        await renderAsync(bytes.slice().buffer, previewRef.current, undefined, {
          inWrapper: true,
          ignoreWidth: false,
        });
      }
      showMoteToast(`已加载 Word 预览：${name}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "预览 DOCX 失败");
    } finally {
      setBusy(false);
    }
  };

  useEffect(() => {
    const docFile = relayedFiles.find((f) => f.ext === "docx");
    if (docFile) {
      onConsumeRelay();
      void openDocx(docFile.path);
    }
  }, [relayedFiles]);

  const handleExportMarkdown = async () => {
    if (!docxBytes) return;
    setBusy(true);
    try {
      const { value: html } = await mammoth.convertToHtml({ arrayBuffer: docxBytes.slice().buffer });
      const cleanHtml = DOMPurify.sanitize(html);
      const td = new TurndownService({ headingStyle: "atx", codeBlockStyle: "fenced" });
      const md = td.turndown(cleanHtml);
      const out = await saveDocBytes(
        env,
        new TextEncoder().encode(md),
        `${stripFileExt(docxName)}.md`,
        docxPath,
        `Word → Markdown 导出完成 (${md.length} 字符)`,
      );
      onSavedOutput(out);
      showMoteToast(`已导出 Markdown：${out.fileName}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "转 Markdown 失败");
    } finally {
      setBusy(false);
    }
  };

  const handleExtractMedia = async () => {
    if (!docxBytes) return;
    setBusy(true);
    try {
      const files = unzipSync(docxBytes);
      const media: Record<string, Uint8Array> = {};
      for (const [k, v] of Object.entries(files)) {
        if (k.startsWith("word/media/") && v.byteLength > 0) {
          media[k.replace("word/media/", "")] = v;
        }
      }
      const count = Object.keys(media).length;
      if (count === 0) {
        showMoteToast("该 Word 文档中未包含内嵌图片");
        return;
      }
      const zipped = zipSync(media, { level: 1 });
      const copy = new Uint8Array(zipped.byteLength);
      copy.set(zipped);
      const out = await saveDocBytes(
        env,
        copy,
        `${stripFileExt(docxName)}_media_${count}files.zip`,
        docxPath,
        `已无损提取 Word 内嵌媒体资源 ${count} 个并打包 ZIP`,
      );
      onSavedOutput(out);
      showMoteToast(`已提取 ${count} 个原图资源`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "提取媒体失败");
    } finally {
      setBusy(false);
    }
  };

  const handleMergeWordDocs = async () => {
    const r = await env.backend.call("host.pickFiles", {
      title: "选择多份 Word (.docx) 合并",
      extensions: ["docx"],
    });
    if (r.paths.length < 2) {
      showMoteToast("请至少选择 2 份 .docx 文档进行合并");
      return;
    }
    setBusy(true);
    try {
      const paragraphs: Paragraph[] = [];
      for (const p of r.paths) {
        const { bytes, name } = await readLocalBytes(env, p);
        const { value: text } = await mammoth.extractRawText({ arrayBuffer: bytes.slice().buffer });
        paragraphs.push(new Paragraph({ text: stripFileExt(name), heading: HeadingLevel.HEADING_1 }));
        text.split(/\r?\n/).forEach((line) => {
          if (line.trim()) paragraphs.push(new Paragraph({ text: line.trim() }));
        });
      }
      const doc = new Document({ sections: [{ children: paragraphs }] });
      const blob = await Packer.toBlob(doc);
      const out = await saveDocBytes(
        env,
        blob,
        `mote_merged_${r.paths.length}docs.docx`,
        r.paths[0],
        `已合并 ${r.paths.length} 份 Word 文档 (${formatBytes(blob.size)})`,
      );
      onSavedOutput(out);
      showMoteToast(`合并 Word 完成：${out.fileName}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "合并失败");
    } finally {
      setBusy(false);
    }
  };

  const handleBuildDocxFromMd = async () => {
    if (!mdText.trim()) return;
    setBusy(true);
    try {
      const fontMap = { business: "Microsoft YaHei", tech: "Segoe UI", minimal: "SimSun" };
      const font = fontMap[templateStyle];
      const children: Paragraph[] = [];
      for (const rawLine of mdText.split(/\r?\n/)) {
        const line = rawLine.trim();
        if (!line) continue;
        if (line.startsWith("### ")) {
          children.push(new Paragraph({ heading: HeadingLevel.HEADING_3, children: [new TextRun({ text: line.slice(4), font, bold: true })] }));
        } else if (line.startsWith("## ")) {
          children.push(new Paragraph({ heading: HeadingLevel.HEADING_2, children: [new TextRun({ text: line.slice(3), font, bold: true })] }));
        } else if (line.startsWith("# ")) {
          children.push(new Paragraph({ heading: HeadingLevel.HEADING_1, children: [new TextRun({ text: line.slice(2), font, bold: true })] }));
        } else if (line.startsWith("- ") || line.startsWith("* ")) {
          children.push(new Paragraph({ bullet: { level: 0 }, children: [new TextRun({ text: line.slice(2), font })] }));
        } else {
          children.push(new Paragraph({ children: [new TextRun({ text: line, font })] }));
        }
      }
      const doc = new Document({ sections: [{ children }] });
      const blob = await Packer.toBlob(doc);
      const out = await saveDocBytes(
        env,
        blob,
        `mote_${templateStyle}.docx`,
        undefined,
        `Markdown 已排版生成 Word 文档 (${formatBytes(blob.size)})`,
      );
      onSavedOutput(out);
      showMoteToast(`Word 文档已生成：${out.fileName}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "生成 Word 失败");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="flex h-full min-h-0 flex-col gap-3 p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <MoteSegmentedTabs
          variant="subtle"
          value={subMode}
          onChange={setSubMode}
          items={[
            { id: "preview", label: "Word 拟真预览 / 转 MD / 提图 / 合并", icon: <FileText size={12} /> },
            { id: "md2docx", label: "Markdown → 排版 Word (.docx)", icon: <FileCode2 size={12} /> },
          ]}
        />
        <MoteBadge tone="success">docx-preview + docx 原生</MoteBadge>
      </div>

      {subMode === "preview" ? (
        <>
          <div
            className="flex flex-wrap items-center gap-2 rounded-[12px] p-3"
            style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
          >
            <MoteButton
              variant="primary"
              size="sm"
              icon={<FileUp size={13} />}
              disabled={busy}
              onClick={async () => {
                const r = await env.backend.call("host.pickFile", { title: "选择 Word (.docx) 文档" });
                if (r.path) await openDocx(r.path);
              }}
            >
              打开 .docx 文档
            </MoteButton>
            <MoteButton variant="secondary" size="sm" disabled={!docxBytes || busy} onClick={() => void handleExportMarkdown()}>
              导出 Markdown (.md)
            </MoteButton>
            <MoteButton variant="secondary" size="sm" icon={<Archive size={12} />} disabled={!docxBytes || busy} onClick={() => void handleExtractMedia()}>
              提取所有内嵌原图 ZIP
            </MoteButton>
            <MoteButton variant="soft" size="sm" icon={<Layers size={12} />} disabled={busy} onClick={() => void handleMergeWordDocs()}>
              多份 Word 合并
            </MoteButton>
          </div>
          <div
            className="min-h-0 flex-1 overflow-auto rounded-[12px] p-4"
            style={{ backgroundColor: "var(--mote-app-bg)", border: "1px solid var(--mote-border)" }}
          >
            <div ref={previewRef} className="min-h-[300px]" />
            {!docxBytes && (
              <div className="flex h-64 items-center justify-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
                选择本地 .docx 文档即可享受纸张级排版预览、一键转 Markdown 与批量提取内嵌原图
              </div>
            )}
          </div>
        </>
      ) : (
        <div className="flex min-h-0 flex-1 flex-col gap-3">
          <div className="flex items-center justify-between gap-2">
            <MoteSelect value={templateStyle} onChange={(e) => setTemplateStyle(e.target.value as "business" | "tech" | "minimal")}>
              <option value="business">商务公文风格（微软雅黑）</option>
              <option value="tech">技术方案风格（Segoe UI）</option>
              <option value="minimal">传统宋体印刷风格</option>
            </MoteSelect>
            <MoteButton variant="primary" size="sm" disabled={busy} onClick={() => void handleBuildDocxFromMd()}>
              生成并保存 .docx
            </MoteButton>
          </div>
          <textarea
            value={mdText}
            onChange={(e) => setMdText(e.target.value)}
            className="min-h-0 flex-1 rounded-[12px] p-4 font-mono text-xs leading-6 outline-none"
            style={{ backgroundColor: "var(--mote-surface)", color: "var(--mote-text-primary)", border: "1px solid var(--mote-border)" }}
          />
        </div>
      )}
    </div>
  );
};
