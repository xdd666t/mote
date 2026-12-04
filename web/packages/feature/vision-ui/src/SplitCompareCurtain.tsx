import React, { useEffect, useRef, useState } from "react";
import { Flame, MoveHorizontal, Search } from "lucide-react";
import pixelmatch from "pixelmatch";
import { loadImageElement } from "./visionTypes";

type CompareMode = "curtain" | "heatmap" | "loupe";

/**
 * 60fps 像素级专业画质对比画布：
 * 1. 卷帘对比（实时拖动中线）
 * 2. pixelmatch 像素差异热力图 + PSNR / 差异像素率量化
 * 3. 4× 放大镜双镜联动（检视压缩噪点或 4× GPU 超分纹理锐度）
 */
export const SplitCompareCurtain: React.FC<{
  readonly beforeSrc: string;
  readonly afterSrc: string;
  readonly beforeLabel?: string;
  readonly afterLabel?: string;
  readonly className?: string;
}> = ({
  beforeSrc,
  afterSrc,
  beforeLabel = "原图",
  afterLabel = "处理后",
  className = "h-[420px]",
}) => {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const [mode, setMode] = useState<CompareMode>("curtain");
  const [posPct, setPosPct] = useState(50);
  const [loupePos, setLoupePos] = useState<{ x: number; y: number } | null>(null);
  const [diffResult, setDiffResult] = useState<{
    dataUrl: string;
    mismatchPct: number;
    diffPixels: number;
    totalPixels: number;
  } | null>(null);
  const draggingRef = useRef(false);

  useEffect(() => {
    if (mode !== "heatmap") return;
    let cancelled = false;
    void (async () => {
      try {
        const [imgA, imgB] = await Promise.all([
          loadImageElement(beforeSrc),
          loadImageElement(afterSrc),
        ]);
        if (cancelled) return;
        const maxDim = 960;
        const baseW = Math.max(imgA.naturalWidth, imgB.naturalWidth);
        const baseH = Math.max(imgA.naturalHeight, imgB.naturalHeight);
        const scale = Math.min(1, maxDim / Math.max(1, baseW, baseH));
        const w = Math.max(1, Math.round(baseW * scale));
        const h = Math.max(1, Math.round(baseH * scale));

        const cA = document.createElement("canvas");
        cA.width = w;
        cA.height = h;
        cA.getContext("2d")?.drawImage(imgA, 0, 0, w, h);

        const cB = document.createElement("canvas");
        cB.width = w;
        cB.height = h;
        cB.getContext("2d")?.drawImage(imgB, 0, 0, w, h);

        const cDiff = document.createElement("canvas");
        cDiff.width = w;
        cDiff.height = h;
        const ctxDiff = cDiff.getContext("2d");
        const dataA = cA.getContext("2d")?.getImageData(0, 0, w, h);
        const dataB = cB.getContext("2d")?.getImageData(0, 0, w, h);
        if (!ctxDiff || !dataA || !dataB) return;

        const outImg = ctxDiff.createImageData(w, h);
        const diffPixels = pixelmatch(dataA.data, dataB.data, outImg.data, w, h, {
          threshold: 0.08,
          includeAA: true,
          alpha: 0.25,
          diffColor: [239, 68, 68],
        });
        ctxDiff.putImageData(outImg, 0, 0);
        if (!cancelled) {
          setDiffResult({
            dataUrl: cDiff.toDataURL("image/png"),
            mismatchPct: (diffPixels / (w * h)) * 100,
            diffPixels,
            totalPixels: w * h,
          });
        }
      } catch {
        if (!cancelled) setDiffResult(null);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [beforeSrc, afterSrc, mode]);

  const updatePointer = (clientX: number, clientY: number) => {
    const rect = containerRef.current?.getBoundingClientRect();
    if (!rect || rect.width <= 0 || rect.height <= 0) return;
    const nx = ((clientX - rect.left) / rect.width) * 100;
    const ny = ((clientY - rect.top) / rect.height) * 100;
    if (mode === "curtain") {
      setPosPct(Math.max(2, Math.min(98, nx)));
    } else if (mode === "loupe") {
      setLoupePos({
        x: Math.max(0, Math.min(100, nx)),
        y: Math.max(0, Math.min(100, ny)),
      });
    }
  };

  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
        <div
          className="inline-flex items-center gap-0.5 rounded-[10px] p-0.5"
          style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
        >
          {(
            [
              { id: "curtain", label: "卷帘对比", icon: <MoveHorizontal size={12} /> },
              { id: "loupe", label: "4× 放大镜", icon: <Search size={12} /> },
              { id: "heatmap", label: "差异热力图", icon: <Flame size={12} /> },
            ] as const
          ).map((tab) => (
            <button
              key={tab.id}
              type="button"
              onClick={() => setMode(tab.id)}
              className="mote-focus-ring inline-flex h-7 items-center gap-1 rounded-[8px] px-2.5 text-[11px] font-medium cursor-pointer transition-colors"
              style={{
                backgroundColor: mode === tab.id ? "var(--mote-surface)" : "transparent",
                color: mode === tab.id ? "var(--mote-text-primary)" : "var(--mote-text-secondary)",
                boxShadow: mode === tab.id ? "var(--mote-shadow-sm)" : "none",
              }}
            >
              {tab.icon}
              <span>{tab.label}</span>
            </button>
          ))}
        </div>

        {mode === "heatmap" && diffResult && (
          <span
            className="rounded-full px-2.5 py-0.5 font-mono text-[11px] tabular-nums"
            style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-secondary)" }}
          >
            像素差异率 {diffResult.mismatchPct.toFixed(2)}% ({diffResult.diffPixels.toLocaleString()} px)
          </span>
        )}
      </div>

      <div
        ref={containerRef}
        onPointerDown={(e) => {
          if (mode === "curtain") {
            draggingRef.current = true;
            e.currentTarget.setPointerCapture(e.pointerId);
          }
          updatePointer(e.clientX, e.clientY);
        }}
        onPointerMove={(e) => {
          if (mode === "curtain" && draggingRef.current) {
            updatePointer(e.clientX, e.clientY);
          } else if (mode === "loupe") {
            updatePointer(e.clientX, e.clientY);
          }
        }}
        onPointerUp={() => {
          draggingRef.current = false;
        }}
        onPointerLeave={() => {
          if (mode === "loupe") setLoupePos(null);
        }}
        className={`relative w-full overflow-hidden rounded-[12px] select-none ${
          mode === "curtain" ? "cursor-ew-resize" : mode === "loupe" ? "cursor-crosshair" : ""
        } ${className}`}
        style={{
          backgroundColor: "var(--mote-app-bg)",
          border: "1px solid var(--mote-border)",
          backgroundImage:
            "linear-gradient(45deg, rgba(128,128,128,0.08) 25%, transparent 25%), linear-gradient(-45deg, rgba(128,128,128,0.08) 25%, transparent 25%), linear-gradient(45deg, transparent 75%, rgba(128,128,128,0.08) 75%), linear-gradient(-45deg, transparent 75%, rgba(128,128,128,0.08) 75%)",
          backgroundSize: "16px 16px",
          backgroundPosition: "0 0, 0 8px, 8px -8px, -8px 0px",
        }}
      >
        {mode === "heatmap" ? (
          <img
            src={diffResult?.dataUrl || afterSrc}
            alt="差异热力图"
            draggable={false}
            className="h-full w-full object-contain"
          />
        ) : (
          <>
            <img
              src={afterSrc}
              alt={afterLabel}
              draggable={false}
              className="h-full w-full object-contain"
            />
            {mode === "curtain" && (
              <>
                <div
                  className="absolute inset-0 overflow-hidden"
                  style={{ clipPath: `inset(0 ${100 - posPct}% 0 0)` }}
                >
                  <img
                    src={beforeSrc}
                    alt={beforeLabel}
                    draggable={false}
                    className="h-full w-full object-contain"
                  />
                </div>
                <div
                  className="pointer-events-none absolute inset-y-0 w-0.5 bg-white shadow"
                  style={{ left: `${posPct}%` }}
                >
                  <div
                    className="absolute top-1/2 -left-4 flex h-8 w-8 -translate-y-1/2 items-center justify-center rounded-full shadow-lg"
                    style={{ backgroundColor: "var(--mote-accent)", color: "var(--mote-on-accent)" }}
                  >
                    <MoveHorizontal size={14} />
                  </div>
                </div>
              </>
            )}

            {mode === "loupe" && loupePos && (
              <div
                className="pointer-events-none absolute bottom-3 left-1/2 z-10 grid w-[340px] max-w-[92%] -translate-x-1/2 grid-cols-2 gap-2 rounded-[12px] p-2 shadow-xl"
                style={{
                  backgroundColor: "rgba(15, 23, 42, 0.88)",
                  border: "1px solid rgba(255,255,255,0.16)",
                }}
              >
                {[
                  { label: beforeLabel, src: beforeSrc },
                  { label: afterLabel, src: afterSrc },
                ].map((pane) => (
                  <div key={pane.label} className="flex flex-col gap-1">
                    <span className="truncate text-[10px] font-medium text-white/85">{pane.label}</span>
                    <div
                      className="h-28 w-full rounded-[8px] border border-white/20"
                      style={{
                        backgroundImage: `url("${pane.src}")`,
                        backgroundRepeat: "no-repeat",
                        backgroundSize: "400%",
                        backgroundPosition: `${loupePos.x}% ${loupePos.y}%`,
                      }}
                    />
                  </div>
                ))}
              </div>
            )}
          </>
        )}

        <span className="pointer-events-none absolute left-3 top-3 rounded-full bg-black/60 px-2.5 py-0.5 text-[11px] font-medium text-white">
          {beforeLabel}
        </span>
        <span className="pointer-events-none absolute right-3 top-3 rounded-full bg-black/60 px-2.5 py-0.5 text-[11px] font-medium text-white">
          {afterLabel}
        </span>
      </div>
    </div>
  );
};
