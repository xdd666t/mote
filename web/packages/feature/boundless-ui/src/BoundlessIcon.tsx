import React from "react";

/**
 * 「无界扩展」专属双层棱晶扩展图标：底部承载扩展层 + 顶部悬浮立体棱晶模块。
 */
export const BoundlessIcon: React.FC<{ readonly size?: number }> = ({ size = 14 }) => (
  <svg
    width={size}
    height={size}
    viewBox="0 0 24 24"
    fill="currentColor"
    aria-hidden="true"
    data-mote-icon="boundless"
  >
    {/* 下层无限拓展基座 */}
    <path
      opacity="0.34"
      d="M3.15 14.32a.9.9 0 0 1 .48-.8L12 17.85l8.37-4.33a.9.9 0 0 1 .48.8v1.18a1.4 1.4 0 0 1-.75 1.24l-7.45 3.86a1.4 1.4 0 0 1-1.3 0L3.9 16.74a1.4 1.4 0 0 1-.75-1.24v-1.18Z"
    />
    {/* 上层核心棱晶模块 */}
    <path
      fillRule="evenodd"
      clipRule="evenodd"
      d="M11.35 2.95a1.4 1.4 0 0 1 1.3 0l7.65 3.96a1.15 1.15 0 0 1 0 2.04l-7.65 3.96a1.4 1.4 0 0 1-1.3 0L3.7 8.95a1.15 1.15 0 0 1 0-2.04l7.65-3.96Zm.65 3.38-2.6 1.6 2.6 1.6 2.6-1.6-2.6-1.6Z"
    />
  </svg>
);
