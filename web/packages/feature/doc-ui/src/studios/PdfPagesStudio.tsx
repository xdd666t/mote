import React, { useEffect, useState } from "react";
import {
  Archive,
  CopyPlus,
  FilePlus2,
  GripVertical,
  RotateCw,
  Save,
  Scissors,
  Trash2,
} from "lucide-react";
import { DndContext, closestCenter, PointerSensor, useSensor, useSensors, type DragEndEvent } from "@dnd-kit/core";
import { SortableContext, arrayMove, rectSortingStrategy, useSortable } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { PDFDocument, degrees } from "@cantoo/pdf-lib";
import { zipSync } from "fflate";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { formatBytes } from "@mote/core-foundation";
import { MoteBadge, MoteButton, MoteIconButton, MoteInput, showMoteToast } from "@mote/core-design-system";
import {
  loadPdfJs,
  readLocalBytes,
  renderPdfPageDataUrl,
  saveDocBytes,
  stripFileExt,
  type DocStudioProps,
} from "../docShared";

interface LoadedSource {
  id: string;
  name: string;
  path?: string;
  bytes: Uint8Array;
  color: string;
}

interface PageCardItem {
  uid: string;
  sourceId: string; // "__blank__" for inserted blank A4 page
  sourceName: string;
  sourceColor: string;
  pageIndex: number; // 0-based
  rotation: number;
  thumbUrl: string;
  selected: boolean;
}

const DOC_COLORS = ["#2563eb", "#16a34a", "#9333ea", "#ea580c", "#0891b2", "#db2777"];

const SortablePageCard: React.FC<{
  readonly item: PageCardItem;
  readonly displayNum: number;
  readonly onToggleSelect: (uid: string) => void;
  readonly onRotate: (uid: string) => void;
  readonly onDuplicate: (uid: string) => void;
  readonly onDelete: (uid: string) => void;
}> = ({ item, displayNum, onToggleSelect, onRotate, onDuplicate, onDelete }) => {
  const { attributes, listeners, setNodeRef, transform, transition } = useSortable({ id: item.uid });
  return (
    <div
      ref={setNodeRef}
      style={{
        transform: CSS.Transform.toString(transform),
        transition,
        backgroundColor: "var(--mote-surface)",
        border: item.selected ? "2px solid var(--mote-accent)" : "1px solid var(--mote-border)",
      }}
      onClick={() => onToggleSelect(item.uid)}
      className="group flex cursor-pointer flex-col gap-1.5 rounded-[11px] p-2 transition-colors"
    >
      <div className="flex items-center justify-between gap-1 text-[10px]">
        <div className="flex items-center gap-1 min-w-0">
          <button
            type="button"
            {...attributes}
            {...listeners}
            onClick={(e) => e.stopPropagation()}
            className="cursor-grab text-[var(--mote-text-tertiary)]"
            aria-label="拖拽排序页码"
          >
            <GripVertical size={12} />
          </button>
          <span
            className="h-2 w-2 shrink-0 rounded-full"
            style={{ backgroundColor: item.sourceColor }}
            title={item.sourceName}
          />
          <span className="font-mono font-semibold">P{displayNum}</span>
        </div>
        <div className="flex items-center gap-0.5 opacity-80 group-hover:opacity-100" onClick={(e) => e.stopPropagation()}>
          <MoteIconButton size="sm" title="顺时针旋转 90°" onClick={() => onRotate(item.uid)}>
            <RotateCw size={11} />
          </MoteIconButton>
          <MoteIconButton size="sm" title="复制该页" onClick={() => onDuplicate(item.uid)}>
            <CopyPlus size={11} />
          </MoteIconButton>
          <MoteIconButton size="sm" title="删除该页" onClick={() => onDelete(item.uid)}>
            <Trash2 size={11} />
          </MoteIconButton>
        </div>
      </div>

      <div
        className="flex h-36 items-center justify-center overflow-hidden rounded-[8px]"
        style={{ backgroundColor: "var(--mote-app-bg)" }}
      >
        {item.thumbUrl ? (
          <img
            src={item.thumbUrl}
            alt={`第 ${displayNum} 页`}
            style={{ transform: `rotate(${item.rotation}deg)` }}
            className="max-h-full max-w-full object-contain transition-transform"
          />
        ) : (
          <span className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
            空白 A4 页
          </span>
        )}
      </div>

      <span className="truncate text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
        {item.sourceName} · 原第 {item.pageIndex + 1} 页
      </span>
    </div>
  );
};

export const PdfPagesStudio: React.FC<DocStudioProps> = ({
  relayedFiles,
  onConsumeRelay,
  onSavedOutput,
}) => {
  const env = useAppEnvironment();
  const [sources, setSources] = useState<LoadedSource[]>([]);
  const [pages, setPages] = useState<PageCardItem[]>([]);
  const [splitSpan, setSplitSpan] = useState(1);
  const [busy, setBusy] = useState(false);

  const sensors = useSensors(useSensor(PointerSensor, { activationConstraint: { distance: 4 } }));

  const appendPdfPaths = async (paths: string[]) => {
    const pdfPaths = paths.filter((p) => p.toLowerCase().endsWith(".pdf"));
    if (pdfPaths.length === 0) return;
    setBusy(true);
    try {
      const pdfjs = await loadPdfJs();
      const newSources: LoadedSource[] = [];
      const newPages: PageCardItem[] = [];
      let colorCursor = sources.length;

      for (const p of pdfPaths) {
        const { bytes, name } = await readLocalBytes(env, p);
        const srcId = `src-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`;
        const color = DOC_COLORS[colorCursor % DOC_COLORS.length]!;
        colorCursor++;
        newSources.push({ id: srcId, name, path: p, bytes, color });

        const doc = await pdfjs.getDocument({ data: bytes.slice() }).promise;
        for (let i = 1; i <= doc.numPages; i++) {
          const { dataUrl } = await renderPdfPageDataUrl(doc, i, 0.35);
          newPages.push({
            uid: `pg-${srcId}-${i}-${Math.random().toString(36).slice(2, 5)}`,
            sourceId: srcId,
            sourceName: name,
            sourceColor: color,
            pageIndex: i - 1,
            rotation: 0,
            thumbUrl: dataUrl,
            selected: false,
          });
        }
        await doc.destroy();
      }
      setSources((prev) => [...prev, ...newSources]);
      setPages((prev) => [...prev, ...newPages]);
      showMoteToast(`已载入 ${newSources.length} 份 PDF，共 ${newPages.length} 页缩略图`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "解析 PDF 页面失败");
    } finally {
      setBusy(false);
    }
  };

  useEffect(() => {
    const pdfs = relayedFiles.filter((f) => f.ext === "pdf").map((f) => f.path);
    if (pdfs.length > 0) {
      onConsumeRelay();
      void appendPdfPaths(pdfs);
    }
  }, [relayedFiles]);

  const handlePickPdfs = async () => {
    try {
      const res = await env.backend.call("host.pickFiles", {
        title: "选择一份或多份 PDF 文档",
        extensions: ["pdf"],
      });
      if (res.paths.length > 0) await appendPdfPaths(res.paths);
    } catch {
      showMoteToast("请从全局拖拽 PDF 文件到窗口");
    }
  };

  const handleDragEnd = (event: DragEndEvent) => {
    const { active, over } = event;
    if (!over || active.id === over.id) return;
    const oldIdx = pages.findIndex((p) => p.uid === active.id);
    const newIdx = pages.findIndex((p) => p.uid === over.id);
    if (oldIdx < 0 || newIdx < 0) return;
    setPages((prev) => arrayMove(prev, oldIdx, newIdx));
  };

  const buildPdfFromPageList = async (targetPages: PageCardItem[]): Promise<Uint8Array> => {
    const outDoc = await PDFDocument.create();
    const loadedCache = new Map<string, PDFDocument>();

    for (const pg of targetPages) {
      if (pg.sourceId === "__blank__") {
        outDoc.addPage([595.28, 841.89]);
        continue;
      }
      let srcDoc = loadedCache.get(pg.sourceId);
      if (!srcDoc) {
        const src = sources.find((s) => s.id === pg.sourceId);
        if (!src) continue;
        srcDoc = await PDFDocument.load(src.bytes, { ignoreEncryption: true });
        loadedCache.set(pg.sourceId, srcDoc);
      }
      const [copied] = await outDoc.copyPages(srcDoc, [pg.pageIndex]);
      if (copied) {
        if (pg.rotation !== 0) {
          const cur = copied.getRotation().angle;
          copied.setRotation(degrees((cur + pg.rotation) % 360));
        }
        outDoc.addPage(copied);
      }
    }
    return outDoc.save();
  };

  const handleExportMerged = async (onlySelected: boolean) => {
    const list = onlySelected ? pages.filter((p) => p.selected) : pages;
    if (list.length === 0) {
      showMoteToast(onlySelected ? "请先点击勾选需要提取的页面" : "请先载入至少一份 PDF");
      return;
    }
    setBusy(true);
    try {
      const bytes = await buildPdfFromPageList(list);
      const base = sources[0] ? stripFileExt(sources[0].name) : "mote";
      const fileName = onlySelected ? `${base}_extracted_${list.length}p.pdf` : `${base}_organized_${list.length}p.pdf`;
      const out = await saveDocBytes(
        env,
        bytes,
        fileName,
        sources[0]?.path,
        `${onlySelected ? "已提取选中" : "已重排合并"} ${list.length} 页 (${formatBytes(bytes.byteLength)})`,
      );
      onSavedOutput(out);
      showMoteToast(`PDF 已导出：${out.fileName}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "导出 PDF 失败");
    } finally {
      setBusy(false);
    }
  };

  const handleSplitZip = async () => {
    if (pages.length === 0) return;
    setBusy(true);
    try {
      const span = Math.max(1, splitSpan);
      const map: Record<string, Uint8Array> = {};
      const base = sources[0] ? stripFileExt(sources[0].name) : "split";
      let part = 1;
      for (let i = 0; i < pages.length; i += span) {
        const slice = pages.slice(i, i + span);
        const bytes = await buildPdfFromPageList(slice);
        map[`${base}_part${String(part).padStart(2, "0")}_p${i + 1}-${i + slice.length}.pdf`] = bytes;
        part++;
      }
      const zipped = zipSync(map, { level: 1 });
      const copy = new Uint8Array(zipped.byteLength);
      copy.set(zipped);
      const out = await saveDocBytes(
        env,
        copy,
        `${base}_split_${part - 1}files.zip`,
        sources[0]?.path,
        `已按每 ${span} 页拆分为 ${part - 1} 份 PDF 并打包 ZIP`,
      );
      onSavedOutput(out);
      showMoteToast(`拆分 ZIP 已导出：${out.fileName}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "拆分失败");
    } finally {
      setBusy(false);
    }
  };

  const selectedCount = pages.filter((p) => p.selected).length;

  return (
    <div className="flex h-full min-h-0 flex-col gap-3 p-4">
      {/* 顶部编排工具条 */}
      <div
        className="flex flex-wrap items-center justify-between gap-2 rounded-[12px] px-3.5 py-2.5"
        style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
      >
        <div className="flex flex-wrap items-center gap-2">
          <MoteButton variant="primary" size="sm" icon={<FilePlus2 size={13} />} disabled={busy} onClick={() => void handlePickPdfs()}>
            添加 PDF（支持多份跨文档混排）
          </MoteButton>
          <MoteButton
            variant="secondary"
            size="sm"
            disabled={pages.length === 0}
            onClick={() =>
              setPages((prev) => [
                ...prev,
                {
                  uid: `blank-${Date.now()}`,
                  sourceId: "__blank__",
                  sourceName: "空白页",
                  sourceColor: "#94a3b8",
                  pageIndex: 0,
                  rotation: 0,
                  thumbUrl: "",
                  selected: false,
                },
              ])
            }
          >
            + 插入空白 A4 页
          </MoteButton>
          <MoteButton
            variant="ghost"
            size="sm"
            disabled={pages.length === 0}
            onClick={() => setPages((prev) => prev.map((p, idx) => ({ ...p, selected: idx % 2 === 0 })))}
          >
            选奇数页
          </MoteButton>
          <MoteButton
            variant="ghost"
            size="sm"
            disabled={pages.length === 0}
            onClick={() => setPages((prev) => prev.map((p, idx) => ({ ...p, selected: idx % 2 === 1 })))}
          >
            选偶数页
          </MoteButton>
          <MoteButton
            variant="ghost"
            size="sm"
            disabled={pages.length === 0}
            onClick={() => setPages((prev) => [...prev].reverse())}
          >
            整卷倒序
          </MoteButton>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <div className="flex items-center gap-1 text-xs">
            <span style={{ color: "var(--mote-text-tertiary)" }}>每</span>
            <MoteInput
              type="number"
              min={1}
              max={999}
              value={splitSpan}
              onChange={(e) => setSplitSpan(Math.max(1, Number(e.target.value) || 1))}
              className="h-7 w-14 text-center text-xs"
            />
            <span style={{ color: "var(--mote-text-tertiary)" }}>页拆</span>
            <MoteButton size="sm" variant="secondary" icon={<Scissors size={12} />} disabled={pages.length === 0 || busy} onClick={() => void handleSplitZip()}>
              拆分 ZIP
            </MoteButton>
          </div>
          {selectedCount > 0 && (
            <MoteButton size="sm" variant="soft" icon={<Archive size={12} />} disabled={busy} onClick={() => void handleExportMerged(true)}>
              提取选中 {selectedCount} 页
            </MoteButton>
          )}
          <MoteButton size="sm" variant="primary" icon={<Save size={12} />} disabled={pages.length === 0 || busy} onClick={() => void handleExportMerged(false)}>
            导出编排 PDF ({pages.length}页)
          </MoteButton>
        </div>
      </div>

      {/* 源文档色标提示 */}
      {sources.length > 0 && (
        <div className="flex flex-wrap items-center gap-2 text-xs">
          {sources.map((s) => (
            <MoteBadge key={s.id} tone="neutral">
              <span className="mr-1.5 inline-block h-2 w-2 rounded-full" style={{ backgroundColor: s.color }} />
              {s.name}
            </MoteBadge>
          ))}
          <MoteButton
            size="sm"
            variant="ghost"
            onClick={() => {
              setSources([]);
              setPages([]);
            }}
          >
            清空画板
          </MoteButton>
        </div>
      )}

      {/* 真缩略图可拖拽页面网格 */}
      <div className="min-h-0 flex-1 overflow-y-auto">
        {pages.length > 0 ? (
          <DndContext sensors={sensors} collisionDetection={closestCenter} onDragEnd={handleDragEnd}>
            <SortableContext items={pages.map((p) => p.uid)} strategy={rectSortingStrategy}>
              <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 md:grid-cols-4 xl:grid-cols-6">
                {pages.map((pg, idx) => (
                  <SortablePageCard
                    key={pg.uid}
                    item={pg}
                    displayNum={idx + 1}
                    onToggleSelect={(uid) =>
                      setPages((prev) => prev.map((x) => (x.uid === uid ? { ...x, selected: !x.selected } : x)))
                    }
                    onRotate={(uid) =>
                      setPages((prev) =>
                        prev.map((x) => (x.uid === uid ? { ...x, rotation: (x.rotation + 90) % 360 } : x)),
                      )
                    }
                    onDuplicate={(uid) => {
                      const pos = pages.findIndex((x) => x.uid === uid);
                      if (pos < 0) return;
                      const clone = { ...pages[pos]!, uid: `dup-${Date.now()}-${Math.random().toString(36).slice(2, 5)}` };
                      setPages((prev) => [...prev.slice(0, pos + 1), clone, ...prev.slice(pos + 1)]);
                    }}
                    onDelete={(uid) => setPages((prev) => prev.filter((x) => x.uid !== uid))}
                  />
                ))}
              </div>
            </SortableContext>
          </DndContext>
        ) : (
          <div
            className="flex h-full min-h-[340px] flex-col items-center justify-center gap-2 rounded-[14px] text-center text-xs"
            style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px dashed var(--mote-border-strong)", color: "var(--mote-text-secondary)" }}
          >
            <span>点击「添加 PDF」加载真实页面缩略图（支持跨多份 PDF 彩色分组混排）</span>
            <span style={{ color: "var(--mote-text-tertiary)" }}>支持鼠标直接拖拽重排页序、单页 90° 旋转、复制/删除/插入空白页与多策略拆分</span>
          </div>
        )}
      </div>
    </div>
  );
};
