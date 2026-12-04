import React, { useEffect, useState } from "react";
import {
  Cpu,
  Eye,
  FolderOpen,
  Image as ImageIcon,
  ShieldOff,
  Sliders,
  Sparkles,
} from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { formatBytes } from "@mote/core-foundation";
import { MainRouteIds, useMoteNavigation } from "@mote/core-navigation";
import {
  MoteBadge,
  MoteButton,
  MoteCard,
  MoteIconButton,
  MoteInput,
  MoteSegmentedTabs,
  MoteSelect,
  MoteSwitch,
  MoteToolbar,
  showMoteToast,
} from "@mote/core-design-system";
import { SplitCompareCurtain } from "./SplitCompareCurtain";

interface InspectData {
  path: string;
  fileName: string;
  format: string;
  width: number;
  height: number;
  sizeBytes: number;
  previewData: string;
  exifEngine: string;
  metadataTags: Record<string, string>;
}

interface ProcessedItem {
  inputPath: string;
  outputPath: string;
  beforeBytes: number;
  afterBytes: number;
  savedPct: number;
  width: number;
  height: number;
  previewData?: string;
  error?: string;
}

type VisionTab = "compress" | "upscale" | "exif";

export const VisionPage: React.FC = () => {
  const env = useAppEnvironment();
  const nav = useMoteNavigation();
  const [tab, setTab] = useState<VisionTab>("compress");
  const [avail, setAvail] = useState<{ upscaylReady: boolean; exifToolReady: boolean }>({
    upscaylReady: false,
    exifToolReady: false,
  });

  const [selectedPaths, setSelectedPaths] = useState<string[]>([]);
  const [manualPath, setManualPath] = useState("");
  const [inspected, setInspected] = useState<InspectData | null>(null);
  const [processed, setProcessed] = useState<ProcessedItem[]>([]);
  const [busy, setBusy] = useState(false);

  const [targetFormat, setTargetFormat] = useState("jpeg");
  const [quality, setQuality] = useState(85);
  const [maxWidth, setMaxWidth] = useState(0);
  const [stripMeta, setStripMeta] = useState(true);

  const [scale, setScale] = useState<2 | 4>(4);
  const [modelName, setModelName] = useState("realesrgan-x4plus");

  useEffect(() => {
    void env.backend
      .call("vision.availability", {})
      .then((res) => {
        const r = res as { upscaylReady?: boolean; exifToolReady?: boolean };
        setAvail({ upscaylReady: Boolean(r.upscaylReady), exifToolReady: Boolean(r.exifToolReady) });
      })
      .catch(() => {});
  }, [env]);

  const inspectFirst = async (path: string) => {
    try {
      const res = (await env.backend.call("vision.inspect", { path })) as unknown as InspectData;
      setInspected(res);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "读取图片失败");
    }
  };

  const handlePickImages = async () => {
    try {
      const res = await env.backend.call("host.pickFiles", {
        title: "选择本地图片（支持多选批处理）",
        extensions: ["png", "jpg", "jpeg", "webp", "bmp", "tif", "tiff", "gif"],
      });
      if (res.paths.length > 0) {
        setSelectedPaths(res.paths);
        setManualPath(res.paths[0]!);
        setProcessed([]);
        await inspectFirst(res.paths[0]!);
      }
    } catch {
      showMoteToast("请直接在路径栏输入本地图片绝对路径");
    }
  };

  const resolveActivePaths = (): string[] => {
    if (selectedPaths.length > 0) return selectedPaths;
    if (manualPath.trim()) return [manualPath.trim()];
    return [];
  };

  const handleRunBatch = async () => {
    const paths = resolveActivePaths();
    if (paths.length === 0) {
      showMoteToast("请先选择或输入本地图片路径");
      return;
    }
    setBusy(true);
    try {
      const res = (await env.backend.call("vision.processBatch", {
        inputPaths: paths,
        targetFormat,
        quality,
        maxWidth,
        stripMetadata: stripMeta,
      })) as unknown as { items: ProcessedItem[]; succeeded: number; totalSaved: number };
      setProcessed(res.items ?? []);
      showMoteToast(`处理完成：成功 ${res.succeeded} 张，累计瘦身 ${formatBytes(res.totalSaved)}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "图片批处理失败");
    } finally {
      setBusy(false);
    }
  };

  const handleScrubExif = async () => {
    const paths = resolveActivePaths();
    if (paths.length === 0) {
      showMoteToast("请先选择待清洗隐私元数据的图片");
      return;
    }
    setBusy(true);
    try {
      const res = (await env.backend.call("vision.scrubExif", { paths })) as unknown as {
        items: ProcessedItem[];
        succeeded: number;
      };
      setProcessed(res.items ?? []);
      showMoteToast(`已剥离 ${res.succeeded} 张图片的 GPS 与设备元数据`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "隐私清洗失败");
    } finally {
      setBusy(false);
    }
  };

  const handleRunUpscale = async () => {
    const paths = resolveActivePaths();
    if (paths.length === 0) {
      showMoteToast("请先选择待超分的图片");
      return;
    }
    try {
      await env.backend.call("vision.upscaleAI", {
        inputPath: paths[0],
        scale,
        modelName,
      });
      nav.openJobDrawer();
      showMoteToast(`已提交 Vulkan GPU ${scale}× AI 超分任务`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "提交 AI 超分失败");
    }
  };

  const firstOutputPreview = processed[0]?.previewData;

  return (
    <div className="mx-auto flex w-full max-w-[1280px] flex-col gap-3.5 p-5">
      {/* 单行极简顶栏：胶囊功能切换 + 引擎微状态 */}
      <MoteToolbar>
        <MoteSegmentedTabs
          variant="subtle"
          value={tab}
          onChange={setTab}
          items={[
            { id: "compress", label: "压图与缩放", icon: <Sliders size={13} />, testId: "vision-tab-compress" },
            { id: "upscale", label: "GPU 超分", icon: <Sparkles size={13} />, testId: "vision-tab-upscale" },
            { id: "exif", label: "EXIF 抹除", icon: <ShieldOff size={13} />, testId: "vision-tab-exif" },
          ]}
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
              className="mote-focus-ring inline-flex h-8 items-center gap-1.5 rounded-full px-3 text-xs font-medium cursor-pointer transition-colors hover:bg-[var(--mote-surface-hover)]"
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
      </MoteToolbar>

      {/* 紧致源文件选择条 */}
      <MoteToolbar className="py-2">
        <div className="flex min-w-0 flex-1 items-center gap-2">
          <MoteButton variant="primary" size="sm" icon={<ImageIcon size={13} />} onClick={() => void handlePickImages()}>
            选择图片{selectedPaths.length > 0 ? ` (${selectedPaths.length})` : ""}
          </MoteButton>
          <div className="min-w-[200px] flex-1">
            <MoteInput
              value={manualPath}
              onChange={(e) => {
                setManualPath(e.target.value);
                setSelectedPaths([]);
              }}
              placeholder="输入或粘贴本地图片绝对路径（支持 PNG / JPG / WebP / GIF）..."
              className="h-8 text-xs"
            />
          </div>
          <MoteButton
            size="sm"
            variant="secondary"
            icon={<Eye size={13} />}
            disabled={!manualPath.trim()}
            onClick={() => void inspectFirst(manualPath.trim())}
          >
            预览
          </MoteButton>
        </div>
      </MoteToolbar>

      {/* 主工作区：左控制面板 + 右沉浸画质对比画布 */}
      <div className="grid gap-3.5 lg:grid-cols-12">
        <MoteCard className="flex flex-col justify-between gap-4 p-5 lg:col-span-4">
          <div className="flex flex-col gap-4">
            {tab === "compress" && (
              <>
                <div className="flex items-center justify-between">
                  <span className="text-[13px] font-semibold">批量压缩与格式转换</span>
                  <MoteBadge tone="success">内置纯 Go</MoteBadge>
                </div>

                <div className="grid gap-3 text-xs sm:grid-cols-2">
                  <label className="flex flex-col gap-1.5">
                    <span style={{ color: "var(--mote-text-secondary)" }}>目标格式</span>
                    <MoteSelect value={targetFormat} onChange={(e) => setTargetFormat(e.target.value)} className="w-full">
                      <option value="jpeg">JPEG（高压缩比）</option>
                      <option value="png">PNG（无损透明）</option>
                      <option value="gif">GIF</option>
                      <option value="keep">保持原格式</option>
                    </MoteSelect>
                  </label>

                  <label className="flex flex-col gap-1.5">
                    <span style={{ color: "var(--mote-text-secondary)" }}>最大宽 px（0 不缩）</span>
                    <MoteInput
                      type="number"
                      min={0}
                      max={12000}
                      value={maxWidth}
                      onChange={(e) => setMaxWidth(Number(e.target.value) || 0)}
                    />
                  </label>
                </div>

                <label className="flex flex-col gap-2 text-xs">
                  <div className="flex justify-between">
                    <span style={{ color: "var(--mote-text-secondary)" }}>压缩画质</span>
                    <span className="font-mono font-semibold tabular-nums" style={{ color: "var(--mote-accent)" }}>
                      {quality}%
                    </span>
                  </div>
                  <input
                    type="range"
                    min={20}
                    max={100}
                    value={quality}
                    onChange={(e) => setQuality(Number(e.target.value))}
                    className="w-full cursor-pointer"
                  />
                </label>

                <div
                  className="flex items-center justify-between rounded-[11px] px-3 py-2.5 text-xs"
                  style={{ backgroundColor: "var(--mote-surface-subtle)" }}
                >
                  <span style={{ color: "var(--mote-text-secondary)" }}>同步剥离 EXIF / GPS 元数据</span>
                  <MoteSwitch checked={stripMeta} onChange={setStripMeta} ariaLabel="同时剥离元数据" />
                </div>
              </>
            )}

            {tab === "upscale" && (
              <>
                <div className="flex items-center justify-between">
                  <span className="text-[13px] font-semibold">Vulkan GPU 无损超分</span>
                  <MoteBadge tone={avail.upscaylReady ? "success" : "warning"} dot>
                    {avail.upscaylReady ? "就绪" : "待安装"}
                  </MoteBadge>
                </div>

                <div className="grid grid-cols-2 gap-2 text-xs">
                  {([2, 4] as const).map((s) => (
                    <button
                      key={s}
                      type="button"
                      onClick={() => setScale(s)}
                      className="mote-focus-ring h-10 rounded-[11px] font-semibold cursor-pointer transition-all"
                      style={{
                        backgroundColor: scale === s ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                        color: scale === s ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                        border: scale === s ? "1px solid var(--mote-accent-ring)" : "1px solid transparent",
                      }}
                    >
                      {s}× 细节重绘
                    </button>
                  ))}
                </div>

                <label className="flex flex-col gap-1.5 text-xs">
                  <span style={{ color: "var(--mote-text-secondary)" }}>超分模型</span>
                  <MoteSelect value={modelName} onChange={(e) => setModelName(e.target.value)} className="w-full">
                    <option value="realesrgan-x4plus">真实照片通用 (realesrgan-x4plus)</option>
                    <option value="realesrgan-x4plus-anime">二次元插画 (realesrgan-x4plus-anime)</option>
                  </MoteSelect>
                </label>
              </>
            )}

            {tab === "exif" && (
              <>
                <div className="flex items-center justify-between">
                  <span className="text-[13px] font-semibold">拍摄元数据与 GPS 抹除</span>
                  <MoteBadge tone={avail.exifToolReady ? "success" : "neutral"}>
                    {avail.exifToolReady ? "ExifTool 无损" : "内置剥离"}
                  </MoteBadge>
                </div>

                {inspected ? (
                  <div
                    className="max-h-[260px] overflow-y-auto rounded-[11px] p-3 text-xs"
                    style={{ backgroundColor: "var(--mote-surface-subtle)" }}
                  >
                    {Object.keys(inspected.metadataTags).length === 0 ? (
                      <div className="py-6 text-center" style={{ color: "var(--mote-text-tertiary)" }}>
                        未检测到隐私元数据标签
                      </div>
                    ) : (
                      Object.entries(inspected.metadataTags).map(([k, v]) => (
                        <div
                          key={k}
                          className="flex justify-between gap-2 py-1.5"
                          style={{ borderBottom: "1px solid var(--mote-border)" }}
                        >
                          <span style={{ color: "var(--mote-text-tertiary)" }}>{k}</span>
                          <span className="truncate font-mono">{v}</span>
                        </div>
                      ))
                    )}
                  </div>
                ) : (
                  <div
                    className="rounded-[11px] px-3 py-6 text-center text-xs"
                    style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-tertiary)" }}
                  >
                    选择图片并点击「预览」即可检视完整 EXIF / GPS 字段
                  </div>
                )}
              </>
            )}
          </div>

          <div className="pt-2" style={{ borderTop: "1px solid var(--mote-border)" }}>
            {tab === "compress" && (
              <MoteButton variant="primary" className="w-full" disabled={busy} onClick={() => void handleRunBatch()}>
                {busy ? "本地处理中..." : "开始批量处理"}
              </MoteButton>
            )}
            {tab === "upscale" &&
              (avail.upscaylReady ? (
                <MoteButton variant="primary" className="w-full" icon={<Sparkles size={14} />} onClick={() => void handleRunUpscale()}>
                  启动 GPU 异步超分
                </MoteButton>
              ) : (
                <MoteButton
                  variant="soft"
                  className="w-full"
                  icon={<Cpu size={14} />}
                  onClick={() => nav.navigate(MainRouteIds.engines, { highlightEngineId: "upscayl-ncnn" })}
                >
                  前往引擎中心拉取 Upscayl (~55 MB)
                </MoteButton>
              ))}
            {tab === "exif" && (
              <MoteButton variant="primary" className="w-full" disabled={busy} onClick={() => void handleScrubExif()}>
                {busy ? "抹除中..." : "一键剥离全部隐私元数据"}
              </MoteButton>
            )}
          </div>
        </MoteCard>

        {/* 右侧 60fps 实时前后对比画布与输出清单 */}
        <MoteCard className="flex flex-col gap-3 p-5 lg:col-span-8">
          <div className="flex items-center justify-between">
            <span className="text-[13px] font-semibold">画质对比画布</span>
            {inspected && (
              <span
                className="rounded-full px-2.5 py-0.5 font-mono text-[11px] tabular-nums"
                style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-secondary)" }}
              >
                {inspected.width}×{inspected.height} · {formatBytes(inspected.sizeBytes)}
              </span>
            )}
          </div>

          {inspected && firstOutputPreview ? (
            <SplitCompareCurtain
              beforeSrc={inspected.previewData}
              afterSrc={firstOutputPreview}
              beforeLabel={`原图 · ${formatBytes(processed[0]?.beforeBytes ?? inspected.sizeBytes)}`}
              afterLabel={`处理后 · ${formatBytes(processed[0]?.afterBytes ?? 0)}`}
            />
          ) : inspected ? (
            <div
              className="flex h-[380px] items-center justify-center overflow-hidden rounded-[12px]"
              style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
            >
              <img src={inspected.previewData} alt={inspected.fileName} className="max-h-full max-w-full object-contain" />
            </div>
          ) : (
            <div
              className="flex h-[380px] flex-col items-center justify-center gap-2.5 rounded-[12px] text-center"
              style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px dashed var(--mote-border-strong)" }}
            >
              <div
                className="flex h-11 w-11 items-center justify-center rounded-[12px]"
                style={{ backgroundColor: "var(--mote-surface)", color: "var(--mote-text-tertiary)" }}
              >
                <ImageIcon size={20} />
              </div>
              <span className="text-xs" style={{ color: "var(--mote-text-secondary)" }}>
                选择图片即刻预览，批处理完成后自动激活可拖动卷帘对比
              </span>
            </div>
          )}

          {processed.length > 0 && (
            <div className="flex flex-col gap-1.5">
              {processed.map((it) => (
                <div
                  key={it.inputPath}
                  className="flex items-center justify-between gap-2 rounded-[10px] px-3 py-2 text-xs"
                  style={{ backgroundColor: "var(--mote-surface-subtle)" }}
                >
                  <span className="truncate font-mono">{it.outputPath || it.inputPath}</span>
                  <div className="flex items-center gap-2 shrink-0">
                    {it.error ? (
                      <MoteBadge tone="danger">{it.error}</MoteBadge>
                    ) : (
                      <>
                        <MoteBadge tone="success">
                          {formatBytes(it.afterBytes)} ({it.savedPct >= 0 ? `-${it.savedPct}%` : `+${Math.abs(it.savedPct)}%`})
                        </MoteBadge>
                        <MoteIconButton
                          size="sm"
                          title="在文件夹中定位"
                          onClick={() => void env.backend.call("host.showInFolder", { path: it.outputPath })}
                        >
                          <FolderOpen size={13} />
                        </MoteIconButton>
                      </>
                    )}
                  </div>
                </div>
              ))}
            </div>
          )}
        </MoteCard>
      </div>
    </div>
  );
};
