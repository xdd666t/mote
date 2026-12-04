import React, { useEffect, useState } from "react";
import { Cpu, FolderOpen, Image as ImageIcon, ShieldOff, Sparkles, Sliders } from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { formatBytes } from "@mote/core-foundation";
import { MainRouteIds, useMoteNavigation } from "@mote/core-navigation";
import {
  MoteBadge,
  MoteButton,
  MoteCard,
  MoteInput,
  MoteSwitch,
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

  // 压图与缩放参数
  const [targetFormat, setTargetFormat] = useState("jpeg");
  const [quality, setQuality] = useState(85);
  const [maxWidth, setMaxWidth] = useState(0);
  const [stripMeta, setStripMeta] = useState(true);

  // AI 超分参数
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
      showMoteToast("请直接在下方输入本地图片绝对路径");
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
      showMoteToast(`已彻底剥离 ${res.succeeded} 张图片的 GPS 与设备拍摄元数据`);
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
    <div className="mx-auto flex w-full max-w-[1160px] flex-col gap-4 p-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-[18px] font-bold">视觉 AI 与图像处理工坊</h1>
          <p className="mt-0.5 text-xs" style={{ color: "var(--mote-text-secondary)" }}>
            100% 本地极速批量压图缩放、Vulkan GPU 4× AI 无损超分与摄影级 EXIF/GPS 隐私彻底抹除。
          </p>
        </div>

        <div
          className="inline-flex items-center gap-1 rounded-[10px] p-1"
          style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
        >
          {(
            [
              { id: "compress", label: "压图与缩放" },
              { id: "upscale", label: "GPU AI 超分" },
              { id: "exif", label: "EXIF 隐私抹除" },
            ] as const
          ).map((t) => (
            <button
              key={t.id}
              type="button"
              data-testid={`vision-tab-${t.id}`}
              onClick={() => setTab(t.id)}
              className="h-7 rounded-[7px] px-3 text-xs font-medium cursor-pointer transition-colors"
              style={{
                backgroundColor: tab === t.id ? "var(--mote-accent)" : "transparent",
                color: tab === t.id ? "var(--mote-on-accent)" : "var(--mote-text-secondary)",
              }}
            >
              {t.label}
            </button>
          ))}
        </div>
      </div>

      {/* 本地图片选择条 */}
      <MoteCard className="flex flex-wrap items-center gap-2.5 p-3.5">
        <MoteButton variant="primary" size="sm" icon={<ImageIcon size={14} />} onClick={() => void handlePickImages()}>
          选择本地图片 ({selectedPaths.length || 0})
        </MoteButton>
        <div className="min-w-[240px] flex-1">
          <MoteInput
            value={manualPath}
            onChange={(e) => {
              setManualPath(e.target.value);
              setSelectedPaths([]);
            }}
            placeholder="或直接粘贴本机图片绝对路径（如 C:\Photos\demo.png）"
          />
        </div>
        <MoteButton
          size="sm"
          variant="secondary"
          disabled={!manualPath.trim()}
          onClick={() => void inspectFirst(manualPath.trim())}
        >
          预览与检视
        </MoteButton>
      </MoteCard>

      <div className="grid gap-4 lg:grid-cols-12">
        {/* 左侧操作控制台 */}
        <MoteCard className="flex flex-col gap-4 p-5 lg:col-span-5">
          {tab === "compress" && (
            <>
              <div className="flex items-center gap-2 text-[14px] font-semibold">
                <Sliders size={15} style={{ color: "var(--mote-accent)" }} />
                <span>纯 Go Catmull-Rom 批量压图与格式转换</span>
              </div>

              <div className="grid gap-3 text-xs sm:grid-cols-2">
                <label className="flex flex-col gap-1.5">
                  <span style={{ color: "var(--mote-text-secondary)" }}>目标格式</span>
                  <select
                    value={targetFormat}
                    onChange={(e) => setTargetFormat(e.target.value)}
                    className="h-9 rounded-[8px] px-2.5 text-[13px]"
                    style={{
                      backgroundColor: "var(--mote-app-bg)",
                      color: "var(--mote-text-primary)",
                      border: "1px solid var(--mote-border)",
                    }}
                  >
                    <option value="jpeg">JPEG（高压缩比）</option>
                    <option value="png">PNG（无损透明）</option>
                    <option value="gif">GIF</option>
                    <option value="keep">保持原格式</option>
                  </select>
                </label>

                <label className="flex flex-col gap-1.5">
                  <span style={{ color: "var(--mote-text-secondary)" }}>最大宽度 px（0 不缩放）</span>
                  <MoteInput
                    type="number"
                    min={0}
                    max={12000}
                    value={maxWidth}
                    onChange={(e) => setMaxWidth(Number(e.target.value) || 0)}
                  />
                </label>
              </div>

              <label className="flex flex-col gap-1.5 text-xs">
                <div className="flex justify-between">
                  <span style={{ color: "var(--mote-text-secondary)" }}>画质档位 (JPEG)</span>
                  <span className="font-mono font-semibold">{quality}%</span>
                </div>
                <input
                  type="range"
                  min={20}
                  max={100}
                  value={quality}
                  onChange={(e) => setQuality(Number(e.target.value))}
                />
              </label>

              <div className="flex items-center justify-between text-xs">
                <span style={{ color: "var(--mote-text-secondary)" }}>同时抹除 EXIF / GPS 隐私元数据</span>
                <MoteSwitch checked={stripMeta} onChange={setStripMeta} ariaLabel="同时剥离元数据" />
              </div>

              <MoteButton variant="primary" disabled={busy} onClick={() => void handleRunBatch()}>
                {busy ? "处理中..." : "立即本地批量处理"}
              </MoteButton>
            </>
          )}

          {tab === "upscale" && (
            <>
              <div className="flex items-center justify-between">
                <div className="flex items-center gap-2 text-[14px] font-semibold">
                  <Sparkles size={15} style={{ color: "var(--mote-accent)" }} />
                  <span>Vulkan GPU 本地 AI 超分</span>
                </div>
                <MoteBadge tone={avail.upscaylReady ? "success" : "warning"} dot>
                  {avail.upscaylReady ? "引擎就绪" : "需拉取引擎"}
                </MoteBadge>
              </div>
              <p className="text-xs leading-5" style={{ color: "var(--mote-text-secondary)" }}>
                封装 Upscayl / Real-ESRGAN NCNN（零 Python，通吃 NVIDIA / AMD / Intel 核显），在本地完成 2× 或 4× 细节重绘。
              </p>

              <div className="grid grid-cols-2 gap-2 text-xs">
                {([2, 4] as const).map((s) => (
                  <button
                    key={s}
                    type="button"
                    onClick={() => setScale(s)}
                    className="h-9 rounded-[8px] font-semibold cursor-pointer"
                    style={{
                      backgroundColor: scale === s ? "var(--mote-accent-soft)" : "var(--mote-app-bg)",
                      color: scale === s ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                      border: scale === s ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
                    }}
                  >
                    {s}× 无损放大
                  </button>
                ))}
              </div>

              <select
                value={modelName}
                onChange={(e) => setModelName(e.target.value)}
                className="h-9 rounded-[8px] px-2.5 text-xs"
                style={{
                  backgroundColor: "var(--mote-app-bg)",
                  color: "var(--mote-text-primary)",
                  border: "1px solid var(--mote-border)",
                }}
              >
                <option value="realesrgan-x4plus">真实照片通用 (realesrgan-x4plus)</option>
                <option value="realesrgan-x4plus-anime">二次元 / 插画 (realesrgan-x4plus-anime)</option>
              </select>

              {avail.upscaylReady ? (
                <MoteButton variant="primary" icon={<Sparkles size={14} />} onClick={() => void handleRunUpscale()}>
                  启动 GPU 异步超分
                </MoteButton>
              ) : (
                <MoteButton
                  variant="secondary"
                  icon={<Cpu size={14} />}
                  onClick={() => nav.navigate(MainRouteIds.engines, { highlightEngineId: "upscayl-ncnn" })}
                >
                  前往引擎中心一键拉取 Upscayl NCNN (~55 MB)
                </MoteButton>
              )}
            </>
          )}

          {tab === "exif" && (
            <>
              <div className="flex items-center justify-between">
                <div className="flex items-center gap-2 text-[14px] font-semibold">
                  <ShieldOff size={15} style={{ color: "var(--mote-accent)" }} />
                  <span>摄影元数据透视与隐私护盾</span>
                </div>
                <MoteBadge tone={avail.exifToolReady ? "success" : "neutral"}>
                  {avail.exifToolReady ? "ExifTool 无损模式" : "内置剥离模式"}
                </MoteBadge>
              </div>
              <p className="text-xs leading-5" style={{ color: "var(--mote-text-secondary)" }}>
                公开发图前一键清空 GPS 经纬度、相机型号、序列号与软件编辑记录。
              </p>
              <MoteButton variant="primary" disabled={busy} onClick={() => void handleScrubExif()}>
                {busy ? "抹除中..." : "一键彻底剥离选中图片元数据"}
              </MoteButton>

              {inspected && (
                <div
                  className="max-h-[220px] overflow-y-auto rounded-[8px] p-3 text-xs"
                  style={{ backgroundColor: "var(--mote-app-bg)", border: "1px solid var(--mote-border)" }}
                >
                  {Object.entries(inspected.metadataTags).map(([k, v]) => (
                    <div key={k} className="flex justify-between gap-2 py-1" style={{ borderBottom: "1px solid var(--mote-border)" }}>
                      <span style={{ color: "var(--mote-text-tertiary)" }}>{k}</span>
                      <span className="truncate font-mono">{v}</span>
                    </div>
                  ))}
                </div>
              )}
            </>
          )}
        </MoteCard>

        {/* 右侧 60fps 实时前后对比画布与输出清单 */}
        <MoteCard className="flex flex-col gap-3 p-5 lg:col-span-7">
          <div className="flex items-center justify-between">
            <span className="text-[14px] font-semibold">实时前后画质对比画布</span>
            {inspected && (
              <span className="font-mono text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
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
              className="flex h-[320px] items-center justify-center overflow-hidden rounded-[12px]"
              style={{ backgroundColor: "var(--mote-app-bg)", border: "1px solid var(--mote-border)" }}
            >
              <img src={inspected.previewData} alt={inspected.fileName} className="max-h-full max-w-full object-contain" />
            </div>
          ) : (
            <div
              className="flex h-[320px] flex-col items-center justify-center gap-2 rounded-[12px] text-center"
              style={{ backgroundColor: "var(--mote-app-bg)", border: "1px dashed var(--mote-border-strong)" }}
            >
              <ImageIcon size={28} style={{ color: "var(--mote-text-tertiary)" }} />
              <span className="text-xs" style={{ color: "var(--mote-text-secondary)" }}>
                选择本地图片后即可预览，处理完毕自动开启可拖动卷帘对比
              </span>
            </div>
          )}

          {processed.length > 0 && (
            <div className="flex flex-col gap-1.5">
              {processed.map((it) => (
                <div
                  key={it.inputPath}
                  className="flex items-center justify-between gap-2 rounded-[8px] px-3 py-2 text-xs"
                  style={{ backgroundColor: "var(--mote-app-bg)", border: "1px solid var(--mote-border)" }}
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
                        <MoteButton
                          size="sm"
                          variant="ghost"
                          icon={<FolderOpen size={12} />}
                          onClick={() => void env.backend.call("host.showInFolder", { path: it.outputPath })}
                        >
                          定位
                        </MoteButton>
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
