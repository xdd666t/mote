import React, { Suspense, lazy, useCallback, useEffect, useState } from "react";
import {
  Crop,
  FileImage,
  Layers,
  Palette,
  Sliders,
  Sparkles,
  Stamp,
} from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { MainRouteIds, useMoteNavigation } from "@mote/core-navigation";
import {
  MoteSegmentedTabs,
  OutputActionBar,
  showMoteToast,
} from "@mote/core-design-system";
import { VisionFilmstrip } from "./VisionFilmstrip";
import {
  loadImageElement,
  type VisionAvailability,
  type VisionImageItem,
  type VisionSavedOutput,
  type VisionStudioId,
} from "./visionTypes";

const CompressLabStudio = lazy(() =>
  import("./studios/CompressLabStudio").then((m) => ({ default: m.CompressLabStudio })),
);
const FormatFactoryStudio = lazy(() =>
  import("./studios/FormatFactoryStudio").then((m) => ({ default: m.FormatFactoryStudio })),
);
const CropResizeStudio = lazy(() =>
  import("./studios/CropResizeStudio").then((m) => ({ default: m.CropResizeStudio })),
);
const ColorRetouchStudio = lazy(() =>
  import("./studios/ColorRetouchStudio").then((m) => ({ default: m.ColorRetouchStudio })),
);
const MarkupStudio = lazy(() =>
  import("./studios/MarkupStudio").then((m) => ({ default: m.MarkupStudio })),
);
const ComposeToolboxStudio = lazy(() =>
  import("./studios/ComposeToolboxStudio").then((m) => ({ default: m.ComposeToolboxStudio })),
);
const UpscalePipelineStudio = lazy(() =>
  import("./studios/UpscalePipelineStudio").then((m) => ({ default: m.UpscalePipelineStudio })),
);

const STUDIO_TABS: readonly { id: VisionStudioId; label: string; icon: React.ReactNode }[] = [
  { id: "compress", label: "压缩竞技场", icon: <Sliders size={12} /> },
  { id: "format", label: "格式与图标", icon: <FileImage size={12} /> },
  { id: "crop", label: "裁剪与切图", icon: <Crop size={12} /> },
  { id: "color", label: "WebGL2 调色", icon: <Palette size={12} /> },
  { id: "markup", label: "标注与套壳", icon: <Stamp size={12} /> },
  { id: "compose", label: "拼图/GIF/EXIF", icon: <Layers size={12} /> },
  { id: "upscale", label: "GPU超分/流水线", icon: <Sparkles size={12} /> },
];

export const VisionPage: React.FC = () => {
  const env = useAppEnvironment();
  const nav = useMoteNavigation();

  const [studio, setStudio] = useState<VisionStudioId>("compress");
  const [avail, setAvail] = useState<VisionAvailability>({
    upscaylReady: false,
    upscaylModels: [],
    exifToolReady: false,
  });
  const [items, setItems] = useState<VisionImageItem[]>([]);
  const [activeId, setActiveId] = useState<string | null>(null);
  const [lastOutput, setLastOutput] = useState<VisionSavedOutput | null>(null);

  useEffect(() => {
    void env.backend
      .call("vision.availability", {})
      .then((res) => {
        const r = res as Partial<VisionAvailability>;
        setAvail({
          upscaylReady: Boolean(r.upscaylReady),
          upscaylPath: r.upscaylPath,
          upscaylModels: Array.isArray(r.upscaylModels) ? r.upscaylModels : [],
          exifToolReady: Boolean(r.exifToolReady),
          exifToolPath: r.exifToolPath,
        });
      })
      .catch(() => {});
  }, [env]);

  const appendPaths = useCallback(
    async (paths: string[]) => {
      if (paths.length === 0) return;
      try {
        const refs = await env.backend.registerLocalFiles(paths);
        const created: VisionImageItem[] = [];
        for (const ref of refs) {
          const url = env.backend.resolveStreamUrl(ref);
          let w = 0;
          let h = 0;
          try {
            const img = await loadImageElement(url);
            w = img.naturalWidth;
            h = img.naturalHeight;
          } catch {
            // fallback
          }
          created.push({
            id: `img-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`,
            name: ref.name,
            sourcePath: ref.path,
            previewUrl: url,
            width: w,
            height: h,
            sizeBytes: ref.sizeBytes,
            mimeType: ref.mimeType || "image/png",
          });
        }
        if (created.length > 0) {
          setItems((prev) => [...prev, ...created]);
          setActiveId((prev) => prev ?? created[0]!.id);
        }
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "加载本地图片失败");
      }
    },
    [env],
  );

  const appendBrowserFiles = useCallback(async (files: File[]) => {
    const imgFiles = files.filter((f) => f.type.startsWith("image/"));
    if (imgFiles.length === 0) return;
    const created: VisionImageItem[] = [];
    for (const file of imgFiles) {
      const objUrl = URL.createObjectURL(file);
      let w = 0;
      let h = 0;
      try {
        const img = await loadImageElement(objUrl);
        w = img.naturalWidth;
        h = img.naturalHeight;
      } catch {
        // ignore
      }
      created.push({
        id: `clip-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`,
        name: file.name || `clipboard_${Date.now()}.png`,
        previewUrl: objUrl,
        file,
        blob: file,
        width: w,
        height: h,
        sizeBytes: file.size,
        mimeType: file.type || "image/png",
        isObjectUrl: true,
      });
    }
    if (created.length > 0) {
      setItems((prev) => [...prev, ...created]);
      setActiveId((prev) => prev ?? created[0]!.id);
      showMoteToast(`已载入 ${created.length} 张图片`);
    }
  }, []);

  // 接收跨工坊文件接力
  useEffect(() => {
    const relay = nav.consumeRelay(MainRouteIds.vision);
    if (!relay) return;
    const sub = relay.subTab as VisionStudioId | undefined;
    if (sub && STUDIO_TABS.some((t) => t.id === sub)) {
      setStudio(sub);
    } else if (relay.subTab === "exif") {
      setStudio("compose");
    }
    if (relay.files.length > 0) {
      void appendPaths(relay.files.map((f) => f.path));
    }
  }, [nav, nav.pendingRelay, appendPaths]);

  // 全局 Ctrl+V 剪贴板图片秒粘贴
  useEffect(() => {
    const onPaste = (e: ClipboardEvent) => {
      const list = e.clipboardData?.items;
      if (!list) return;
      const pasted: File[] = [];
      for (let i = 0; i < list.length; i++) {
        const item = list[i];
        if (item && item.type.startsWith("image/")) {
          const f = item.getAsFile();
          if (f) pasted.push(f);
        }
      }
      if (pasted.length > 0) {
        e.preventDefault();
        void appendBrowserFiles(pasted);
      }
    };
    window.addEventListener("paste", onPaste);
    return () => window.removeEventListener("paste", onPaste);
  }, [appendBrowserFiles]);

  const handlePickNative = async () => {
    try {
      const res = await env.backend.call("host.pickFiles", {
        title: "选择本地图片（支持多选批处理）",
        extensions: ["png", "jpg", "jpeg", "webp", "avif", "bmp", "tif", "tiff", "gif", "svg"],
      });
      if (res.paths.length > 0) {
        await appendPaths(res.paths);
      }
    } catch {
      showMoteToast("请直接拖拽图片文件至窗口或按 Ctrl+V 粘贴截图");
    }
  };

  const handleRemoveItem = (id: string) => {
    setItems((prev) => {
      const target = prev.find((i) => i.id === id);
      if (target?.isObjectUrl) URL.revokeObjectURL(target.previewUrl);
      const next = prev.filter((i) => i.id !== id);
      if (activeId === id) {
        setActiveId(next[0]?.id ?? null);
      }
      return next;
    });
  };

  const handleClearItems = () => {
    items.forEach((i) => {
      if (i.isObjectUrl) URL.revokeObjectURL(i.previewUrl);
    });
    setItems([]);
    setActiveId(null);
  };

  const handleReorderItems = (orderedIds: string[]) => {
    setItems((prev) => {
      const map = new Map(prev.map((i) => [i.id, i]));
      return orderedIds.map((id) => map.get(id)).filter((x): x is VisionImageItem => Boolean(x));
    });
  };

  const activeItem = items.find((i) => i.id === activeId) ?? items[0] ?? null;

  const studioProps = {
    items,
    activeItem,
    avail,
    onSelectItem: setActiveId,
    onReorderItems: handleReorderItems,
    onAddLocalFiles: appendBrowserFiles,
    onSavedOutput: setLastOutput,
  };

  return (
    <div className="flex h-full w-full flex-col overflow-hidden">
      {/* 固定顶栏：7 合一专业图像子工坊导航 + 引擎状态微胶囊 */}
      <div
        className="flex shrink-0 flex-wrap items-center justify-between gap-2 px-4 py-2"
        style={{ backgroundColor: "var(--mote-surface)", borderBottom: "1px solid var(--mote-border)" }}
      >
        <MoteSegmentedTabs
          variant="subtle"
          value={studio}
          onChange={setStudio}
          items={STUDIO_TABS.map((t) => ({
            id: t.id,
            label: t.label,
            icon: t.icon,
            testId: `vision-tab-${t.id}`,
          }))}
        />

        <div className="flex items-center gap-1.5 shrink-0">
          {[
            { id: "upscayl-ncnn", label: "Upscayl GPU", ready: avail.upscaylReady },
            { id: "exiftool", label: "ExifTool", ready: avail.exifToolReady },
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
                style={{ backgroundColor: eng.ready ? "var(--mote-success)" : "var(--mote-warning)" }}
              />
              <span>{eng.label}</span>
            </button>
          ))}
        </div>
      </div>

      {/* 共享多图底片队列条 */}
      <VisionFilmstrip
        items={items}
        activeId={activeItem?.id ?? null}
        onSelect={setActiveId}
        onRemove={handleRemoveItem}
        onClear={handleClearItems}
        onPickNative={() => void handlePickNative()}
      />

      {/* 按需懒加载子工坊主画布 */}
      <div className="min-h-0 flex-1 overflow-hidden">
        <Suspense
          fallback={
            <div className="flex h-full items-center justify-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
              正在按需加载视觉工坊模块...
            </div>
          }
        >
          {studio === "compress" && <CompressLabStudio {...studioProps} />}
          {studio === "format" && <FormatFactoryStudio {...studioProps} />}
          {studio === "crop" && <CropResizeStudio {...studioProps} />}
          {studio === "color" && <ColorRetouchStudio {...studioProps} />}
          {studio === "markup" && <MarkupStudio {...studioProps} />}
          {studio === "compose" && <ComposeToolboxStudio {...studioProps} />}
          {studio === "upscale" && <UpscalePipelineStudio {...studioProps} />}
        </Suspense>
      </div>

      {/* 跨工坊统一产物接力条 */}
      {lastOutput && (
        <div className="shrink-0 px-4 py-2" style={{ backgroundColor: "var(--mote-surface)", borderTop: "1px solid var(--mote-border)" }}>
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
                nav.addToFileTray([lastOutput.fileRef], "视觉工坊");
                showMoteToast("已存入全局暂存箱");
              }
            }}
            relayTargets={
              lastOutput.fileRef
                ? [
                    {
                      id: "to-doc-pdf",
                      label: "送往 PDF 图转档",
                      onClick: () =>
                        nav.relayToWorkshop({
                          targetRoute: MainRouteIds.doc,
                          files: [lastOutput.fileRef!],
                          subTab: "pdf-image",
                          sourceLabel: "视觉工坊",
                        }),
                    },
                    {
                      id: "to-doc-ocr",
                      label: "送往离线 OCR",
                      onClick: () =>
                        nav.relayToWorkshop({
                          targetRoute: MainRouteIds.doc,
                          files: [lastOutput.fileRef!],
                          subTab: "ocr",
                          sourceLabel: "视觉工坊",
                        }),
                    },
                  ]
                : []
            }
          />
        </div>
      )}
    </div>
  );
};
