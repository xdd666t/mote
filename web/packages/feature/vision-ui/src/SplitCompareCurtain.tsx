import React, { useRef, useState } from "react";
import { MoveHorizontal } from "lucide-react";

/**
 * 60fps 可拖动前后卷帘对比器：用于原图 vs 压缩/超分输出像素级同屏检视。
 */
export const SplitCompareCurtain: React.FC<{
  readonly beforeSrc: string;
  readonly afterSrc: string;
  readonly beforeLabel?: string;
  readonly afterLabel?: string;
}> = ({ beforeSrc, afterSrc, beforeLabel = "原图", afterLabel = "处理后" }) => {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const [posPct, setPosPct] = useState(50);
  const draggingRef = useRef(false);

  const updateFromClientX = (clientX: number) => {
    const rect = containerRef.current?.getBoundingClientRect();
    if (!rect || rect.width <= 0) return;
    const next = ((clientX - rect.left) / rect.width) * 100;
    setPosPct(Math.max(2, Math.min(98, next)));
  };

  return (
    <div
      ref={containerRef}
      onPointerDown={(e) => {
        draggingRef.current = true;
        e.currentTarget.setPointerCapture(e.pointerId);
        updateFromClientX(e.clientX);
      }}
      onPointerMove={(e) => {
        if (draggingRef.current) updateFromClientX(e.clientX);
      }}
      onPointerUp={() => {
        draggingRef.current = false;
      }}
      className="relative h-[380px] w-full overflow-hidden rounded-[12px] select-none cursor-ew-resize"
      style={{
        backgroundColor: "var(--mote-app-bg)",
        border: "1px solid var(--mote-border)",
      }}
    >
      <img
        src={afterSrc}
        alt={afterLabel}
        draggable={false}
        className="h-full w-full object-contain"
      />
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

      {/* 中线与手柄 */}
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

      <span className="pointer-events-none absolute left-3 top-3 rounded-full bg-black/60 px-2.5 py-0.5 text-[11px] font-medium text-white">
        {beforeLabel}
      </span>
      <span className="pointer-events-none absolute right-3 top-3 rounded-full bg-black/60 px-2.5 py-0.5 text-[11px] font-medium text-white">
        {afterLabel}
      </span>
    </div>
  );
};
