import type { AnimationBuilder } from "fe-smart-dialog/react";

export type MoteOverlayMotion = "modal" | "palette" | "drawer-right" | "drawer-left" | "lightbox";

export const MOTE_MOTION = {
  modalEnterMs: 220,
  modalExitMs: 165,
  paletteEnterMs: 190,
  paletteExitMs: 150,
  drawerEnterMs: 240,
  drawerExitMs: 185,
  lightboxEnterMs: 200,
  lightboxExitMs: 165,
  nudgeMs: 220,
  easingEnter: "cubic-bezier(0.16, 1, 0.3, 1)",
  easingExit: "cubic-bezier(0.4, 0, 1, 1)",
  backdropLight: "rgba(14, 18, 27, 0.46)",
  backdropDark: "rgba(6, 10, 18, 0.64)",
  backdropLightboxLight: "rgba(8, 11, 18, 0.82)",
  backdropLightboxDark: "rgba(4, 6, 12, 0.86)",
} as const;

export function prefersReducedMotion(): boolean {
  if (typeof window === "undefined" || typeof window.matchMedia !== "function") return false;
  return window.matchMedia("(prefers-reduced-motion: reduce)").matches;
}

export function resolveMoteBackdropColor(kind: "default" | "lightbox" = "default"): string {
  if (typeof document !== "undefined") {
    const varName = kind === "lightbox" ? "--mote-backdrop-lightbox" : "--mote-backdrop";
    const computed = getComputedStyle(document.documentElement).getPropertyValue(varName).trim();
    if (computed) return computed;
    const isDark = document.documentElement.getAttribute("data-theme") === "dark";
    if (kind === "lightbox") {
      return isDark ? MOTE_MOTION.backdropLightboxDark : MOTE_MOTION.backdropLightboxLight;
    }
    return isDark ? MOTE_MOTION.backdropDark : MOTE_MOTION.backdropLight;
  }
  return kind === "lightbox" ? MOTE_MOTION.backdropLightboxLight : MOTE_MOTION.backdropLight;
}

interface MotionSpec {
  readonly enterKeyframes: Keyframe[];
  readonly exitKeyframes: Keyframe[];
  readonly enterMs: number;
  readonly exitMs: number;
}

function getMotionSpec(variant: MoteOverlayMotion): MotionSpec {
  switch (variant) {
    case "palette":
      return {
        enterKeyframes: [
          { opacity: 0, transform: "translate3d(0, -6px, 0) scale(0.985)" },
          { opacity: 1, transform: "translate3d(0, 0, 0) scale(1)" },
        ],
        exitKeyframes: [
          { opacity: 1, transform: "translate3d(0, 0, 0) scale(1)" },
          { opacity: 0, transform: "translate3d(0, -4px, 0) scale(0.985)" },
        ],
        enterMs: MOTE_MOTION.paletteEnterMs,
        exitMs: MOTE_MOTION.paletteExitMs,
      };
    case "drawer-right":
      return {
        enterKeyframes: [
          { opacity: 0, transform: "translate3d(28px, 0, 0)" },
          { opacity: 1, transform: "translate3d(0, 0, 0)" },
        ],
        exitKeyframes: [
          { opacity: 1, transform: "translate3d(0, 0, 0)" },
          { opacity: 0, transform: "translate3d(28px, 0, 0)" },
        ],
        enterMs: MOTE_MOTION.drawerEnterMs,
        exitMs: MOTE_MOTION.drawerExitMs,
      };
    case "drawer-left":
      return {
        enterKeyframes: [
          { opacity: 0, transform: "translate3d(-28px, 0, 0)" },
          { opacity: 1, transform: "translate3d(0, 0, 0)" },
        ],
        exitKeyframes: [
          { opacity: 1, transform: "translate3d(0, 0, 0)" },
          { opacity: 0, transform: "translate3d(-28px, 0, 0)" },
        ],
        enterMs: MOTE_MOTION.drawerEnterMs,
        exitMs: MOTE_MOTION.drawerExitMs,
      };
    case "lightbox":
      return {
        enterKeyframes: [
          { opacity: 0, transform: "translate3d(0, 6px, 0) scale(0.985)" },
          { opacity: 1, transform: "translate3d(0, 0, 0) scale(1)" },
        ],
        exitKeyframes: [
          { opacity: 1, transform: "translate3d(0, 0, 0) scale(1)" },
          { opacity: 0, transform: "translate3d(0, 6px, 0) scale(0.985)" },
        ],
        enterMs: MOTE_MOTION.lightboxEnterMs,
        exitMs: MOTE_MOTION.lightboxExitMs,
      };
    case "modal":
    default:
      return {
        enterKeyframes: [
          { opacity: 0, transform: "translate3d(0, 8px, 0) scale(0.975)" },
          { opacity: 1, transform: "translate3d(0, 0, 0) scale(1)" },
        ],
        exitKeyframes: [
          { opacity: 1, transform: "translate3d(0, 0, 0) scale(1)" },
          { opacity: 0, transform: "translate3d(0, 6px, 0) scale(0.978)" },
        ],
        enterMs: MOTE_MOTION.modalEnterMs,
        exitMs: MOTE_MOTION.modalExitMs,
      };
  }
}

/**
 * 为 fe-smart-dialog 生成与 Radix Presence CSS 关键帧毫秒级同频的双程 WAAPI 动画器。
 */
export function createMoteSmartAnimationBuilder(variant: MoteOverlayMotion = "modal"): AnimationBuilder {
  const spec = getMotionSpec(variant);
  return (_controller, child, animationParam) => {
    animationParam.onForward = () => {
      if (prefersReducedMotion() || typeof child.animate !== "function") return;
      child.animate(spec.enterKeyframes, {
        duration: spec.enterMs,
        easing: MOTE_MOTION.easingEnter,
        fill: "both",
      });
    };
    animationParam.onDismiss = () => {
      if (prefersReducedMotion() || typeof child.animate !== "function") return;
      child.animate(spec.exitKeyframes, {
        duration: spec.exitMs,
        easing: MOTE_MOTION.easingExit,
        fill: "forwards",
      });
    };
  };
}
