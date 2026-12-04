import React, { useEffect, useMemo, useRef, useState } from "react";
import {
  ArrowUpRight,
  Circle,
  EyeOff,
  Monitor,
  Redo2,
  Save,
  Square,
  Stamp,
  Trash2,
  Type,
  Undo2,
} from "lucide-react";
import { Arrow, Circle as KonvaCircle, Group, Image as KonvaImage, Layer, Rect, Stage, Text } from "react-konva";
import type Konva from "konva";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { formatBytes } from "@mote/core-foundation";
import {
  MoteBadge,
  MoteButton,
  MoteIconButton,
  MoteInput,
  MoteSelect,
  MoteSwitch,
  showMoteToast,
} from "@mote/core-design-system";
import {
  canvasToBlob,
  loadImageElement,
  saveBlobViaBackend,
  stripExt,
  type VisionStudioProps,
} from "../visionTypes";

type DrawTool = "select" | "mosaic" | "rect" | "arrow" | "badge" | "text";

interface MarkupShape {
  id: string;
  kind: "mosaic" | "rect" | "arrow" | "badge" | "text";
  x: number;
  y: number;
  w: number;
  h: number;
  color: string;
  label?: string;
}

const MOCKUP_GRADIENTS = [
  { id: "none", label: "无套壳（原图画布）", css: "transparent", c1: "", c2: "" },
  { id: "ocean", label: "深海青蓝", css: "linear-gradient(135deg,#0ea5e9,#2563eb)", c1: "#0ea5e9", c2: "#2563eb" },
  { id: "aurora", label: "极光紫青", css: "linear-gradient(135deg,#6366f1,#06b6d4)", c1: "#6366f1", c2: "#06b6d4" },
  { id: "sunset", label: "暮光暖橘", css: "linear-gradient(135deg,#f97316,#ec4899)", c1: "#f97316", c2: "#ec4899" },
  { id: "slate", label: "极简冷灰", css: "linear-gradient(135deg,#334155,#0f172a)", c1: "#334155", c2: "#0f172a" },
  { id: "mint", label: "薄荷翡翠", css: "linear-gradient(135deg,#10b981,#14b8a6)", c1: "#10b981", c2: "#14b8a6" },
] as const;

export const MarkupStudio: React.FC<VisionStudioProps> = ({ activeItem, onSavedOutput }) => {
  const env = useAppEnvironment();
  const stageRef = useRef<Konva.Stage | null>(null);
  const [imgEl, setImgEl] = useState<HTMLImageElement | null>(null);
  const [tool, setTool] = useState<DrawTool>("mosaic");
  const [strokeColor, setStrokeColor] = useState("#ef4444");
  const [textDraft, setTextDraft] = useState("重点标注");

  // 水印层配置
  const [wmEnabled, setWmEnabled] = useState(false);
  const [wmText, setWmText] = useState("Mote 内部资料 · 严禁外传");
  const [wmOpacity, setWmOpacity] = useState(0.22);
  const [wmSize, setWmSize] = useState(20);
  const [wmColor, setWmColor] = useState("#64748b");

  // 套壳配置
  const [mockupBg, setMockupBg] = useState<string>("none");
  const [macFrame, setMacFrame] = useState(true);

  // 矢量标注栈 + 撤销重做
  const [shapes, setShapes] = useState<MarkupShape[]>([]);
  const [history, setHistory] = useState<MarkupShape[][]>([[]]);
  const [histIdx, setHistIdx] = useState(0);
  const [drawingId, setDrawingId] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!activeItem) {
      setImgEl(null);
      return;
    }
    let cancelled = false;
    void loadImageElement(activeItem.previewUrl)
      .then((el) => {
        if (!cancelled) {
          setImgEl(el);
          setShapes([]);
          setHistory([[]]);
          setHistIdx(0);
        }
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [activeItem]);

  const commitShapes = (next: MarkupShape[]) => {
    const sliced = history.slice(0, histIdx + 1);
    sliced.push(next);
    setHistory(sliced);
    setHistIdx(sliced.length - 1);
    setShapes(next);
  };

  const undo = () => {
    if (histIdx <= 0) return;
    const nextIdx = histIdx - 1;
    setHistIdx(nextIdx);
    setShapes(history[nextIdx] ?? []);
  };

  const redo = () => {
    if (histIdx >= history.length - 1) return;
    const nextIdx = histIdx + 1;
    setHistIdx(nextIdx);
    setShapes(history[nextIdx] ?? []);
  };

  // 计算工作台适配尺寸
  const layout = useMemo(() => {
    const maxW = 760;
    const maxH = 500;
    const nw = imgEl?.naturalWidth ?? 640;
    const nh = imgEl?.naturalHeight ?? 400;
    const scale = Math.min(1, maxW / nw, maxH / nh);
    const imgW = Math.max(120, Math.round(nw * scale));
    const imgH = Math.max(80, Math.round(nh * scale));
    const hasMockup = mockupBg !== "none";
    const pad = hasMockup ? 44 : 0;
    const titleH = hasMockup && macFrame ? 28 : 0;
    return {
      imgW,
      imgH,
      pad,
      titleH,
      stageW: imgW + pad * 2,
      stageH: imgH + pad * 2 + titleH,
      scale,
    };
  }, [imgEl, mockupBg, macFrame]);

  const watermarkNodes = useMemo(() => {
    if (!wmEnabled || !wmText.trim()) return [];
    const nodes: { x: number; y: number; key: string }[] = [];
    const stepX = Math.max(140, wmText.length * wmSize * 0.9);
    const stepY = Math.max(96, wmSize * 4.2);
    for (let y = -40; y < layout.imgH + 120; y += stepY) {
      for (let x = -60; x < layout.imgW + 160; x += stepX) {
        nodes.push({ x, y, key: `${x}-${y}` });
      }
    }
    return nodes;
  }, [wmEnabled, wmText, wmSize, layout.imgW, layout.imgH]);

  const handleStageMouseDown = (e: Konva.KonvaEventObject<MouseEvent>) => {
    if (tool === "select") return;
    const pos = e.target.getStage()?.getPointerPosition();
    if (!pos) return;
    const rx = pos.x - layout.pad;
    const ry = pos.y - layout.pad - layout.titleH;
    const id = `sh-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`;

    if (tool === "badge") {
      const badgeCount = shapes.filter((s) => s.kind === "badge").length + 1;
      commitShapes([...shapes, { id, kind: "badge", x: rx, y: ry, w: 26, h: 26, color: strokeColor, label: String(badgeCount) }]);
      return;
    }
    if (tool === "text") {
      commitShapes([...shapes, { id, kind: "text", x: rx, y: ry, w: 120, h: 28, color: strokeColor, label: textDraft || "标注" }]);
      return;
    }
    const next: MarkupShape = { id, kind: tool, x: rx, y: ry, w: 2, h: 2, color: strokeColor };
    setShapes((prev) => [...prev, next]);
    setDrawingId(id);
  };

  const handleStageMouseMove = (e: Konva.KonvaEventObject<MouseEvent>) => {
    if (!drawingId) return;
    const pos = e.target.getStage()?.getPointerPosition();
    if (!pos) return;
    const rx = pos.x - layout.pad;
    const ry = pos.y - layout.pad - layout.titleH;
    setShapes((prev) =>
      prev.map((s) => (s.id === drawingId ? { ...s, w: rx - s.x, h: ry - s.y } : s)),
    );
  };

  const handleStageMouseUp = () => {
    if (!drawingId) return;
    setDrawingId(null);
    commitShapes(shapes);
  };

  const handleExport = async () => {
    if (!activeItem || !stageRef.current) return;
    setBusy(true);
    try {
      const pixelRatio = Math.max(2, Math.min(4, 1 / Math.max(0.25, layout.scale)));
      const canvas = stageRef.current.toCanvas({ pixelRatio });
      const blob = await canvasToBlob(canvas, "image/png");
      const out = await saveBlobViaBackend(
        env,
        blob,
        `${stripExt(activeItem.name)}_studio_markup.png`,
        activeItem.sourcePath,
        `标注/打码/套壳导出完成 (${canvas.width}×${canvas.height} · ${formatBytes(blob.size)})`,
      );
      onSavedOutput(out);
      showMoteToast(`画布导出成功：${out.fileName}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "导出失败");
    } finally {
      setBusy(false);
    }
  };

  const activeGradient = MOCKUP_GRADIENTS.find((g) => g.id === mockupBg) ?? MOCKUP_GRADIENTS[0]!;

  return (
    <div className="flex h-full min-h-0 w-full flex-col lg:flex-row">
      <div
        className="flex w-full shrink-0 flex-col justify-between gap-3.5 overflow-y-auto p-4 lg:w-[310px]"
        style={{ backgroundColor: "var(--mote-rail-bg)", borderRight: "1px solid var(--mote-border)" }}
      >
        <div className="flex flex-col gap-3.5">
          <div className="flex items-center justify-between">
            <span className="text-[13px] font-semibold">Konva 4 层标注与套壳</span>
            <div className="flex items-center gap-1">
              <MoteIconButton size="sm" title="撤销" disabled={histIdx <= 0} onClick={undo}>
                <Undo2 size={13} />
              </MoteIconButton>
              <MoteIconButton size="sm" title="重做" disabled={histIdx >= history.length - 1} onClick={redo}>
                <Redo2 size={13} />
              </MoteIconButton>
              <MoteIconButton
                size="sm"
                title="清空所有标注"
                disabled={shapes.length === 0}
                onClick={() => commitShapes([])}
              >
                <Trash2 size={13} />
              </MoteIconButton>
            </div>
          </div>

          {/* 绘图工具选择 */}
          <div className="grid grid-cols-3 gap-1.5 text-[11px]">
            {(
              [
                { id: "mosaic", label: "马赛克", icon: <EyeOff size={12} /> },
                { id: "rect", label: "红框", icon: <Square size={12} /> },
                { id: "arrow", label: "箭头", icon: <ArrowUpRight size={12} /> },
                { id: "badge", label: "序号①②", icon: <Circle size={12} /> },
                { id: "text", label: "文字", icon: <Type size={12} /> },
                { id: "select", label: "拖拽移动", icon: <Stamp size={12} /> },
              ] as const
            ).map((t) => (
              <button
                key={t.id}
                type="button"
                onClick={() => setTool(t.id)}
                className="mote-focus-ring flex items-center justify-center gap-1 rounded-[8px] py-1.5 font-medium cursor-pointer"
                style={{
                  backgroundColor: tool === t.id ? "var(--mote-accent-soft)" : "var(--mote-surface)",
                  color: tool === t.id ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                  border: tool === t.id ? "1px solid var(--mote-accent-ring)" : "1px solid var(--mote-border)",
                }}
              >
                {t.icon}
                <span>{t.label}</span>
              </button>
            ))}
          </div>

          <div className="flex items-center gap-2 text-xs">
            <span style={{ color: "var(--mote-text-secondary)" }}>标注颜色</span>
            <input
              type="color"
              value={strokeColor}
              onChange={(e) => setStrokeColor(e.target.value)}
              className="h-7 w-9 cursor-pointer rounded border border-[var(--mote-border)]"
            />
            {tool === "text" && (
              <MoteInput
                value={textDraft}
                onChange={(e) => setTextDraft(e.target.value)}
                placeholder="输入标注文字..."
                className="h-7 flex-1 text-xs"
              />
            )}
          </div>

          {/* 全屏防盗水印 */}
          <div
            className="flex flex-col gap-2 rounded-[10px] p-3 text-xs"
            style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
          >
            <div className="flex items-center justify-between">
              <span className="font-semibold">全屏斜向平铺水印</span>
              <MoteSwitch checked={wmEnabled} onChange={setWmEnabled} ariaLabel="开启全屏水印" />
            </div>
            {wmEnabled && (
              <>
                <MoteInput value={wmText} onChange={(e) => setWmText(e.target.value)} placeholder="水印文字..." className="h-7 text-xs" />
                <div className="grid grid-cols-2 gap-2">
                  <label className="flex flex-col gap-0.5 text-[11px]">
                    <span style={{ color: "var(--mote-text-tertiary)" }}>字号 {wmSize}px</span>
                    <input type="range" min={12} max={44} value={wmSize} onChange={(e) => setWmSize(Number(e.target.value))} />
                  </label>
                  <label className="flex flex-col gap-0.5 text-[11px]">
                    <span style={{ color: "var(--mote-text-tertiary)" }}>不透明度 {Math.round(wmOpacity * 100)}%</span>
                    <input type="range" min={5} max={80} value={Math.round(wmOpacity * 100)} onChange={(e) => setWmOpacity(Number(e.target.value) / 100)} />
                  </label>
                </div>
                <div className="flex items-center gap-2 text-[11px]">
                  <span style={{ color: "var(--mote-text-tertiary)" }}>文字色</span>
                  <input type="color" value={wmColor} onChange={(e) => setWmColor(e.target.value)} className="h-6 w-8 cursor-pointer rounded" />
                </div>
              </>
            )}
          </div>

          {/* 精致截图套壳 */}
          <div
            className="flex flex-col gap-2 rounded-[10px] p-3 text-xs"
            style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
          >
            <div className="flex items-center justify-between">
              <span className="flex items-center gap-1.5 font-semibold">
                <Monitor size={12} /> 截图美学套壳
              </span>
              {mockupBg !== "none" && <MoteBadge tone="accent">2× 高清</MoteBadge>}
            </div>
            <MoteSelect value={mockupBg} onChange={(e) => setMockupBg(e.target.value)}>
              {MOCKUP_GRADIENTS.map((g) => (
                <option key={g.id} value={g.id}>
                  {g.label}
                </option>
              ))}
            </MoteSelect>
            {mockupBg !== "none" && (
              <div className="flex items-center justify-between text-[11px]">
                <span style={{ color: "var(--mote-text-secondary)" }}>显示 macOS 顶栏三色灯</span>
                <MoteSwitch checked={macFrame} onChange={setMacFrame} ariaLabel="macOS 顶栏" />
              </div>
            )}
          </div>
        </div>

        <MoteButton
          variant="primary"
          icon={<Save size={14} />}
          disabled={!imgEl || busy}
          onClick={() => void handleExport()}
        >
          导出合成高清 PNG
        </MoteButton>
      </div>

      <div className="flex min-w-0 flex-1 items-center justify-center overflow-auto p-4">
        {imgEl ? (
          <div
            className="rounded-[12px] p-2 shadow-sm"
            style={{ backgroundColor: "var(--mote-app-bg)", border: "1px solid var(--mote-border)" }}
          >
            <Stage
              ref={stageRef}
              width={layout.stageW}
              height={layout.stageH}
              onMouseDown={handleStageMouseDown}
              onMouseMove={handleStageMouseMove}
              onMouseUp={handleStageMouseUp}
              style={{ cursor: tool === "select" ? "default" : "crosshair" }}
            >
              {/* Layer 1: Mockup 背景 + 窗口外壳 */}
              <Layer>
                {mockupBg !== "none" && (
                  <>
                    <Rect
                      x={0}
                      y={0}
                      width={layout.stageW}
                      height={layout.stageH}
                      fillLinearGradientStartPoint={{ x: 0, y: 0 }}
                      fillLinearGradientEndPoint={{ x: layout.stageW, y: layout.stageH }}
                      fillLinearGradientColorStops={[0, activeGradient.c1, 1, activeGradient.c2]}
                    />
                    <Rect
                      x={layout.pad}
                      y={layout.pad}
                      width={layout.imgW}
                      height={layout.imgH + layout.titleH}
                      fill="#1e293b"
                      cornerRadius={12}
                      shadowColor="rgba(0,0,0,0.42)"
                      shadowBlur={28}
                      shadowOffsetY={12}
                    />
                    {macFrame && (
                      <Group x={layout.pad} y={layout.pad}>
                        <KonvaCircle x={14} y={14} radius={5} fill="#ef4444" />
                        <KonvaCircle x={30} y={14} radius={5} fill="#f59e0b" />
                        <KonvaCircle x={46} y={14} radius={5} fill="#22c55e" />
                      </Group>
                    )}
                  </>
                )}
              </Layer>

              {/* Layer 2: 原图 */}
              <Layer x={layout.pad} y={layout.pad + layout.titleH}>
                <KonvaImage image={imgEl} width={layout.imgW} height={layout.imgH} />
              </Layer>

              {/* Layer 3: 水印 */}
              <Layer x={layout.pad} y={layout.pad + layout.titleH} listening={false}>
                {watermarkNodes.map((n) => (
                  <Text
                    key={n.key}
                    x={n.x}
                    y={n.y}
                    text={wmText}
                    fontSize={wmSize}
                    fill={wmColor}
                    opacity={wmOpacity}
                    rotation={-28}
                    fontFamily="sans-serif"
                  />
                ))}
              </Layer>

              {/* Layer 4: 矢量打码与标注 */}
              <Layer x={layout.pad} y={layout.pad + layout.titleH}>
                {shapes.map((s) => {
                  const draggable = tool === "select";
                  if (s.kind === "mosaic") {
                    const bx = s.w < 0 ? s.x + s.w : s.x;
                    const by = s.h < 0 ? s.y + s.h : s.y;
                    const bw = Math.abs(s.w);
                    const bh = Math.abs(s.h);
                    return (
                      <Rect
                        key={s.id}
                        x={bx}
                        y={by}
                        width={bw}
                        height={bh}
                        fill="#1e293b"
                        opacity={0.94}
                        cornerRadius={3}
                        stroke="rgba(255,255,255,0.22)"
                        strokeWidth={1}
                        draggable={draggable}
                      />
                    );
                  }
                  if (s.kind === "rect") {
                    return (
                      <Rect
                        key={s.id}
                        x={s.w < 0 ? s.x + s.w : s.x}
                        y={s.h < 0 ? s.y + s.h : s.y}
                        width={Math.abs(s.w)}
                        height={Math.abs(s.h)}
                        stroke={s.color}
                        strokeWidth={3}
                        cornerRadius={4}
                        draggable={draggable}
                      />
                    );
                  }
                  if (s.kind === "arrow") {
                    return (
                      <Arrow
                        key={s.id}
                        points={[s.x, s.y, s.x + s.w, s.y + s.h]}
                        stroke={s.color}
                        fill={s.color}
                        strokeWidth={3}
                        pointerLength={12}
                        pointerWidth={10}
                        draggable={draggable}
                      />
                    );
                  }
                  if (s.kind === "badge") {
                    return (
                      <Group key={s.id} x={s.x} y={s.y} draggable={draggable}>
                        <KonvaCircle radius={13} fill={s.color} stroke="#ffffff" strokeWidth={2} />
                        <Text
                          x={-13}
                          y={-6}
                          width={26}
                          align="center"
                          text={s.label || "1"}
                          fontSize={13}
                          fontStyle="bold"
                          fill="#ffffff"
                        />
                      </Group>
                    );
                  }
                  return (
                    <Text
                      key={s.id}
                      x={s.x}
                      y={s.y}
                      text={s.label || "标注"}
                      fontSize={18}
                      fontStyle="bold"
                      fill={s.color}
                      draggable={draggable}
                    />
                  );
                })}
              </Layer>
            </Stage>
          </div>
        ) : (
          <div
            className="flex h-full min-h-[360px] w-full items-center justify-center rounded-[14px] text-xs"
            style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px dashed var(--mote-border-strong)", color: "var(--mote-text-secondary)" }}
          >
            添加图片进入 Konva 矢量标注画布（支持隐私打码、全屏防盗水印、自动序号 ①②③ 与 macOS 渐变套壳）
          </div>
        )}
      </div>
    </div>
  );
};
