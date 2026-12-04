import React, { useEffect, useState } from "react";
import { Archive, Cpu, GripVertical, Play, Sparkles, Workflow } from "lucide-react";
import { DndContext, closestCenter, PointerSensor, useSensor, useSensors, type DragEndEvent } from "@dnd-kit/core";
import { SortableContext, arrayMove, useSortable, verticalListSortingStrategy } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { zipSync } from "fflate";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { formatBytes } from "@mote/core-foundation";
import { MainRouteIds, useMoteNavigation } from "@mote/core-navigation";
import {
  MoteBadge,
  MoteButton,
  MoteInput,
  MoteSelect,
  MoteSwitch,
  showMoteToast,
} from "@mote/core-design-system";
import { SplitCompareCurtain } from "../SplitCompareCurtain";
import { DEFAULT_COLOR_PARAMS, FILM_PRESETS, renderColorAdjustedCanvas } from "../webglColorEngine";
import {
  canvasToBlob,
  loadImageElement,
  saveBlobViaBackend,
  stripExt,
  type VisionStudioProps,
} from "../visionTypes";

interface PipelineStep {
  id: string;
  label: string;
  enabled: boolean;
}

const DEFAULT_STEPS: PipelineStep[] = [
  { id: "resize", label: "限制最大宽（等比缩放）", enabled: true },
  { id: "color", label: "套用胶片调色预设", enabled: false },
  { id: "watermark", label: "叠加强制斜向防盗水印", enabled: false },
  { id: "compress", label: "WebP / JPEG 压缩并清除 EXIF", enabled: true },
];

const SortableStepRow: React.FC<{
  readonly step: PipelineStep;
  readonly onToggle: (id: string, checked: boolean) => void;
}> = ({ step, onToggle }) => {
  const { attributes, listeners, setNodeRef, transform, transition } = useSortable({ id: step.id });
  return (
    <div
      ref={setNodeRef}
      style={{
        transform: CSS.Transform.toString(transform),
        transition,
        backgroundColor: "var(--mote-surface)",
        border: "1px solid var(--mote-border)",
      }}
      className="flex items-center justify-between gap-2 rounded-[9px] px-2.5 py-2 text-xs"
    >
      <div className="flex items-center gap-2">
        <button
          type="button"
          {...attributes}
          {...listeners}
          className="cursor-grab text-[var(--mote-text-tertiary)]"
          aria-label="拖拽调整流水线步骤顺序"
        >
          <GripVertical size={13} />
        </button>
        <span style={{ color: step.enabled ? "var(--mote-text-primary)" : "var(--mote-text-tertiary)" }}>
          {step.label}
        </span>
      </div>
      <MoteSwitch checked={step.enabled} onChange={(v) => onToggle(step.id, v)} ariaLabel={step.label} />
    </div>
  );
};

export const UpscalePipelineStudio: React.FC<VisionStudioProps> = ({
  items,
  activeItem,
  avail,
  onSavedOutput,
}) => {
  const env = useAppEnvironment();
  const nav = useMoteNavigation();

  // GPU 超分参数
  const [scale, setScale] = useState<2 | 4>(4);
  const [modelName, setModelName] = useState(avail.upscaylModels[0] ?? "realesrgan-x4plus");
  const [tileSize, setTileSize] = useState(0);
  const [outFormat, setOutFormat] = useState<"png" | "jpg" | "webp">("png");
  const [trackedJobId, setTrackedJobId] = useState<string | null>(null);
  const [upscaleProgress, setUpscaleProgress] = useState<{ pct: number; detail: string } | null>(null);
  const [upscaledPreviewUrl, setUpscaledPreviewUrl] = useState<string>("");
  const [upscaledBeforeUrl, setUpscaledBeforeUrl] = useState<string>("");

  // 批量流水线配方
  const [steps, setSteps] = useState<PipelineStep[]>(DEFAULT_STEPS);
  const [pipeMaxW, setPipeMaxW] = useState(1920);
  const [pipePreset, setPipePreset] = useState("portra");
  const [pipeWmText, setPipeWmText] = useState("Mote Studio");
  const [pipeMime, setPipeMime] = useState<"image/webp" | "image/jpeg">("image/webp");
  const [pipeQuality, setPipeQuality] = useState(85);
  const [pipeBusy, setPipeBusy] = useState(false);

  const sensors = useSensors(useSensor(PointerSensor, { activationConstraint: { distance: 4 } }));

  // 监听 SSE 任务完成自动把超分图回流至画质对比画布
  useEffect(() => {
    if (!trackedJobId) return;
    const unsub = env.backend.subscribe("jobs.updated", (payload) => {
      const rec = payload as {
        id?: string;
        status?: string;
        progress?: number;
        detail?: string;
        outputPath?: string;
        error?: string;
      };
      if (rec.id !== trackedJobId) return;
      if (rec.status === "running") {
        setUpscaleProgress({ pct: rec.progress ?? 0, detail: rec.detail ?? "Vulkan GPU 渲染中" });
      } else if (rec.status === "succeeded" && rec.outputPath) {
        setUpscaleProgress(null);
        setTrackedJobId(null);
        void env.backend.registerLocalFiles([rec.outputPath]).then((regs) => {
          const ref = regs[0];
          if (ref) {
            const url = env.backend.resolveStreamUrl(ref);
            setUpscaledPreviewUrl(url);
            onSavedOutput({
              path: ref.path,
              fileName: ref.name,
              sizeBytes: ref.sizeBytes,
              summary: `Vulkan GPU ${scale}× AI 超分完成，已自动回流画质对比画布`,
              previewUrl: url,
              fileRef: ref,
            });
          }
        });
        showMoteToast("GPU 超分完成！可直接拖动卷帘或 4× 放大镜检视纹理细节");
      } else if (rec.status === "failed" || rec.status === "cancelled") {
        setUpscaleProgress(null);
        setTrackedJobId(null);
        showMoteToast(rec.error || "GPU 超分任务已中止");
      }
    });
    return unsub;
  }, [env, trackedJobId, scale, onSavedOutput]);

  const handleRunUpscaleBatch = async () => {
    const paths = items.map((i) => i.sourcePath).filter((p): p is string => Boolean(p));
    if (paths.length === 0) {
      showMoteToast("请先添加本地磁盘图片（剪贴板图片请先在其它标签保存一次）");
      return;
    }
    try {
      const rec = (await env.backend.call("vision.upscaleBatch", {
        inputPaths: paths,
        scale,
        modelName,
        tileSize,
        outputFormat: outFormat,
      })) as unknown as { id: string };
      setTrackedJobId(rec.id);
      setUpscaledBeforeUrl(activeItem?.previewUrl ?? items[0]?.previewUrl ?? "");
      setUpscaleProgress({ pct: 5, detail: "初始化 Vulkan GPU 推理管线" });
      showMoteToast(`已提交 ${paths.length} 张 Vulkan GPU ${scale}× 超分任务`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "提交 GPU 超分失败");
    }
  };

  const handleStepDragEnd = (event: DragEndEvent) => {
    const { active, over } = event;
    if (!over || active.id === over.id) return;
    const oldIdx = steps.findIndex((s) => s.id === active.id);
    const newIdx = steps.findIndex((s) => s.id === over.id);
    if (oldIdx < 0 || newIdx < 0) return;
    setSteps((prev) => arrayMove(prev, oldIdx, newIdx));
  };

  const handleRunPipeline = async () => {
    if (items.length === 0) {
      showMoteToast("请先添加至少 1 张图片到队列");
      return;
    }
    setPipeBusy(true);
    try {
      const filesMap: Record<string, Uint8Array> = {};
      const ext = pipeMime === "image/webp" ? "webp" : "jpg";
      const colorPreset = FILM_PRESETS.find((p) => p.id === pipePreset);

      for (const item of items) {
        let img = await loadImageElement(item.previewUrl);
        let canvas = document.createElement("canvas");
        canvas.width = img.naturalWidth;
        canvas.height = img.naturalHeight;
        canvas.getContext("2d")!.drawImage(img, 0, 0);

        for (const step of steps) {
          if (!step.enabled) continue;
          if (step.id === "resize" && pipeMaxW > 0 && canvas.width > pipeMaxW) {
            const nw = pipeMaxW;
            const nh = Math.max(1, Math.round((canvas.height * nw) / canvas.width));
            const next = document.createElement("canvas");
            next.width = nw;
            next.height = nh;
            const nctx = next.getContext("2d")!;
            nctx.imageSmoothingEnabled = true;
            nctx.imageSmoothingQuality = "high";
            nctx.drawImage(canvas, 0, 0, nw, nh);
            canvas = next;
          } else if (step.id === "color" && colorPreset) {
            const tempImg = await loadImageElement(canvas.toDataURL("image/png"));
            const next = document.createElement("canvas");
            renderColorAdjustedCanvas(
              next,
              tempImg,
              { ...DEFAULT_COLOR_PARAMS, ...colorPreset.params },
              canvas.width,
              canvas.height,
            );
            canvas = next;
          } else if (step.id === "watermark" && pipeWmText.trim()) {
            const ctx = canvas.getContext("2d")!;
            ctx.save();
            const fontSize = Math.max(18, Math.round(canvas.width * 0.025));
            ctx.font = `600 ${fontSize}px sans-serif`;
            ctx.fillStyle = "rgba(255,255,255,0.28)";
            ctx.rotate((-26 * Math.PI) / 180);
            const stepX = Math.max(220, pipeWmText.length * fontSize * 1.1);
            const stepY = Math.max(140, fontSize * 5);
            for (let y = -canvas.height; y < canvas.height * 2; y += stepY) {
              for (let x = -canvas.width; x < canvas.width * 2; x += stepX) {
                ctx.fillText(pipeWmText, x, y);
              }
            }
            ctx.restore();
          }
        }
        const blob = await canvasToBlob(canvas, pipeMime, pipeQuality / 100);
        filesMap[`${stripExt(item.name)}_pipe.${ext}`] = new Uint8Array(await blob.arrayBuffer());
      }

      if (items.length === 1) {
        const onlyKey = Object.keys(filesMap)[0]!;
        const bytes = filesMap[onlyKey]!;
        const copy = new Uint8Array(bytes.byteLength);
        copy.set(bytes);
        const blob = new Blob([copy.buffer], { type: pipeMime });
        const out = await saveBlobViaBackend(
          env,
          blob,
          onlyKey,
          items[0]?.sourcePath,
          `配方流水线处理完成 (${formatBytes(blob.size)})`,
        );
        onSavedOutput(out);
      } else {
        const zipped = zipSync(filesMap, { level: 1 });
        const copy = new Uint8Array(zipped.byteLength);
        copy.set(zipped);
        const out = await saveBlobViaBackend(
          env,
          new Blob([copy.buffer], { type: "application/zip" }),
          `mote_pipeline_${items.length}pics.zip`,
          items[0]?.sourcePath,
          `流水线批量处理 ${items.length} 张打包完成`,
        );
        onSavedOutput(out);
      }
      showMoteToast(`批量配方流水线已完成 (${items.length} 张)`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "流水线执行失败");
    } finally {
      setPipeBusy(false);
    }
  };

  return (
    <div className="flex h-full min-h-0 w-full flex-col lg:flex-row">
      <div
        className="flex w-full shrink-0 flex-col gap-4 overflow-y-auto p-4 lg:w-[330px]"
        style={{ backgroundColor: "var(--mote-rail-bg)", borderRight: "1px solid var(--mote-border)" }}
      >
        {/* 区块 1: Vulkan GPU Real-ESRGAN 批量超分 */}
        <div className="flex flex-col gap-3">
          <div className="flex items-center justify-between">
            <span className="flex items-center gap-1.5 text-[13px] font-semibold">
              <Sparkles size={14} style={{ color: "var(--mote-accent)" }} />
              Vulkan GPU 批量超分
            </span>
            <MoteBadge tone={avail.upscaylReady ? "success" : "warning"} dot>
              {avail.upscaylReady ? "GPU 就绪" : "待拉取"}
            </MoteBadge>
          </div>

          <div className="grid grid-cols-2 gap-2 text-xs">
            {([2, 4] as const).map((s) => (
              <button
                key={s}
                type="button"
                onClick={() => setScale(s)}
                className="mote-focus-ring h-9 rounded-[9px] font-semibold cursor-pointer"
                style={{
                  backgroundColor: scale === s ? "var(--mote-accent-soft)" : "var(--mote-surface)",
                  color: scale === s ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                  border: scale === s ? "1px solid var(--mote-accent-ring)" : "1px solid var(--mote-border)",
                }}
              >
                {s}× 超清重绘
              </button>
            ))}
          </div>

          <label className="flex flex-col gap-1 text-xs">
            <span style={{ color: "var(--mote-text-secondary)" }}>推理模型</span>
            <MoteSelect value={modelName} onChange={(e) => setModelName(e.target.value)}>
              {(avail.upscaylModels.length > 0
                ? avail.upscaylModels
                : ["realesrgan-x4plus", "realesrgan-x4plus-anime", "ultrasharp", "remacri"]
              ).map((m) => (
                <option key={m} value={m}>
                  {m}
                </option>
              ))}
            </MoteSelect>
          </label>

          <div className="grid grid-cols-2 gap-2 text-xs">
            <label className="flex flex-col gap-1">
              <span style={{ color: "var(--mote-text-secondary)" }}>Tile 分块 (0自动)</span>
              <MoteSelect value={String(tileSize)} onChange={(e) => setTileSize(Number(e.target.value))}>
                <option value="0">自动分块</option>
                <option value="256">256 (省显存)</option>
                <option value="512">512 (均衡)</option>
              </MoteSelect>
            </label>
            <label className="flex flex-col gap-1">
              <span style={{ color: "var(--mote-text-secondary)" }}>输出格式</span>
              <MoteSelect value={outFormat} onChange={(e) => setOutFormat(e.target.value as "png" | "jpg" | "webp")}>
                <option value="png">PNG (无损)</option>
                <option value="webp">WebP</option>
                <option value="jpg">JPG</option>
              </MoteSelect>
            </label>
          </div>

          {avail.upscaylReady ? (
            <MoteButton
              variant="primary"
              icon={<Sparkles size={14} />}
              disabled={items.length === 0 || Boolean(trackedJobId)}
              onClick={() => void handleRunUpscaleBatch()}
            >
              {trackedJobId ? `GPU 渲染中 ${upscaleProgress?.pct ?? 0}%...` : `启动 GPU 批量超分 (${items.length} 张)`}
            </MoteButton>
          ) : (
            <MoteButton
              variant="soft"
              icon={<Cpu size={14} />}
              onClick={() => nav.navigate(MainRouteIds.engines, { highlightEngineId: "upscayl-ncnn" })}
            >
              前往引擎中心拉取 Upscayl GPU (~55MB)
            </MoteButton>
          )}
        </div>

        <div style={{ borderTop: "1px solid var(--mote-border)" }} />

        {/* 区块 2: 可拖拽组合的批量流水线配方 */}
        <div className="flex flex-col gap-2.5">
          <div className="flex items-center justify-between">
            <span className="flex items-center gap-1.5 text-[13px] font-semibold">
              <Workflow size={14} /> 批量配方流水线
            </span>
            <MoteBadge tone="neutral">拖拽编排</MoteBadge>
          </div>
          <DndContext sensors={sensors} collisionDetection={closestCenter} onDragEnd={handleStepDragEnd}>
            <SortableContext items={steps.map((s) => s.id)} strategy={verticalListSortingStrategy}>
              <div className="flex flex-col gap-1.5">
                {steps.map((st) => (
                  <SortableStepRow
                    key={st.id}
                    step={st}
                    onToggle={(id, checked) =>
                      setSteps((prev) => prev.map((x) => (x.id === id ? { ...x, enabled: checked } : x)))
                    }
                  />
                ))}
              </div>
            </SortableContext>
          </DndContext>

          <div className="grid grid-cols-2 gap-2 text-xs">
            <label className="flex flex-col gap-1">
              <span style={{ color: "var(--mote-text-tertiary)" }}>最大宽 px</span>
              <MoteInput type="number" min={0} max={8000} value={pipeMaxW} onChange={(e) => setPipeMaxW(Number(e.target.value) || 0)} />
            </label>
            <label className="flex flex-col gap-1">
              <span style={{ color: "var(--mote-text-tertiary)" }}>胶片滤镜</span>
              <MoteSelect value={pipePreset} onChange={(e) => setPipePreset(e.target.value)}>
                {FILM_PRESETS.filter((p) => p.id !== "reset").map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.label}
                  </option>
                ))}
              </MoteSelect>
            </label>
          </div>
          <div className="grid grid-cols-2 gap-2 text-xs">
            <MoteInput value={pipeWmText} onChange={(e) => setPipeWmText(e.target.value)} placeholder="水印文字" />
            <MoteSelect value={pipeMime} onChange={(e) => setPipeMime(e.target.value as "image/webp" | "image/jpeg")}>
              <option value="image/webp">WebP ({pipeQuality}%)</option>
              <option value="image/jpeg">JPEG ({pipeQuality}%)</option>
            </MoteSelect>
          </div>
          <input type="range" min={40} max={98} value={pipeQuality} onChange={(e) => setPipeQuality(Number(e.target.value))} />

          <MoteButton
            variant="secondary"
            icon={items.length > 1 ? <Archive size={13} /> : <Play size={13} />}
            disabled={items.length === 0 || pipeBusy}
            onClick={() => void handleRunPipeline()}
          >
            {pipeBusy ? "流水线执行中..." : `执行配方处理全部 ${items.length} 张`}
          </MoteButton>
        </div>
      </div>

      {/* 右侧回流对比画布 */}
      <div className="flex min-w-0 flex-1 flex-col gap-3 overflow-y-auto p-4">
        {upscaleProgress && (
          <div
            className="flex flex-col gap-1.5 rounded-[12px] p-3 text-xs"
            style={{ backgroundColor: "var(--mote-accent-soft)", border: "1px solid var(--mote-accent-ring)" }}
          >
            <div className="flex justify-between font-medium">
              <span>{upscaleProgress.detail}</span>
              <span className="font-mono tabular-nums">{upscaleProgress.pct}%</span>
            </div>
            <div className="h-1.5 w-full overflow-hidden rounded-full bg-black/10">
              <div
                className="h-full rounded-full transition-all"
                style={{ width: `${upscaleProgress.pct}%`, backgroundColor: "var(--mote-accent)" }}
              />
            </div>
          </div>
        )}

        {upscaledPreviewUrl && upscaledBeforeUrl ? (
          <SplitCompareCurtain
            beforeSrc={upscaledBeforeUrl}
            afterSrc={upscaledPreviewUrl}
            beforeLabel="原图"
            afterLabel={`GPU ${scale}× 超分结果`}
            className="h-[calc(100vh-280px)] min-h-[360px]"
          />
        ) : activeItem ? (
          <div
            className="flex h-full min-h-[360px] flex-col items-center justify-center gap-2 overflow-hidden rounded-[12px] p-4"
            style={{ backgroundColor: "var(--mote-app-bg)", border: "1px solid var(--mote-border)" }}
          >
            <img src={activeItem.previewUrl} alt={activeItem.name} className="max-h-[420px] max-w-full rounded object-contain" />
            <span className="text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
              超分完成后将自动激活卷帘 + 4× 放大镜对比，逐像素验收细节重绘质量
            </span>
          </div>
        ) : (
          <div
            className="flex h-full min-h-[360px] items-center justify-center rounded-[14px] text-xs"
            style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px dashed var(--mote-border-strong)", color: "var(--mote-text-secondary)" }}
          >
            请添加图片启用 Vulkan GPU 2×/4× 批量超分或拖拽组合批量处理配方
          </div>
        )}
      </div>
    </div>
  );
};
