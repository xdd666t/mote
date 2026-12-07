import React from "react";
import type { TaskbarGlyphLayerSpec } from "../types";

/**
 * 任务栏预览舞台矢量品牌图标（数据驱动渲染后端 PlatformDescriptor.GlyphLayers，与 Go 原生任务栏 100% 一致，零平台硬编码）。
 * 坐标系映射至 20×20 圆环中心 [5.2..14.8]（24×24 源路径经 scale 居中缩放）。
 */
export const TaskbarPlatformGlyphSVG: React.FC<{
  readonly platform?: string;
  readonly glyphLayers?: readonly TaskbarGlyphLayerSpec[];
  readonly glyphScale?: number;
  readonly color: string;
}> = ({ glyphLayers, glyphScale, color }) => {
  if (!glyphLayers || glyphLayers.length === 0) {
    return <circle cx={10} cy={10} r={2.4} fill={color} />;
  }
  const scale = glyphScale && glyphScale > 0 ? Math.min(0.42, Math.max(0.32, (glyphScale / 2.15) * 0.4)) : 0.4;
  const offset = 10 - 12 * scale;
  const tx = `translate(${offset.toFixed(2)} ${offset.toFixed(2)}) scale(${scale.toFixed(3)})`;

  return (
    <g transform={tx} fill={color} fillRule="evenodd" clipRule="evenodd">
      {glyphLayers.map((layer, idx) => (
        <path
          key={idx}
          d={layer.path}
          opacity={typeof layer.opacity === "number" && layer.opacity > 0 ? layer.opacity : 1}
        />
      ))}
    </g>
  );
};
