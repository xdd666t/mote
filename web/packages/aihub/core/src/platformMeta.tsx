import React from "react";
import type { AIPlatformId } from "./types";

export interface PlatformVisualMeta {
  readonly id: AIPlatformId;
  readonly label: string;
  readonly shortLabel: string;
  readonly accent: string;
  readonly softBg: string;
  readonly subtitle: string;
}

export const PlatformMetaMap: Record<AIPlatformId, PlatformVisualMeta> = {
  codex: {
    id: "codex",
    label: "Codex",
    shortLabel: "Codex",
    accent: "#10A37F",
    softBg: "rgba(16, 163, 127, 0.12)",
    subtitle: "ChatGPT OAuth 与 API Key",
  },
  antigravity: {
    id: "antigravity",
    label: "Antigravity",
    shortLabel: "Antigravity",
    accent: "#2563EB",
    softBg: "rgba(37, 99, 235, 0.12)",
    subtitle: "Cloud Code 5h / Weekly 配额",
  },
  workbuddy: {
    id: "workbuddy",
    label: "WorkBuddy",
    shortLabel: "WorkBuddy",
    accent: "#D97706",
    softBg: "rgba(217, 119, 6, 0.12)",
    subtitle: "国内版积分、到期预警与签到",
  },
  trae: {
    id: "trae",
    label: "Trae",
    shortLabel: "Trae",
    accent: "#0EA5E9",
    softBg: "rgba(14, 165, 233, 0.12)",
    subtitle: "国内/国际/SOLO 四变体配额与 CN 签到",
  },
  qoder: {
    id: "qoder",
    label: "Qoder",
    shortLabel: "Qoder",
    accent: "#EA580C",
    softBg: "rgba(234, 88, 12, 0.12)",
    subtitle: "国内/国际严格隔离配额与 CN 活动签到",
  },
  kiro: {
    id: "kiro",
    label: "Kiro",
    shortLabel: "Kiro",
    accent: "#7C3AED",
    softBg: "rgba(124, 58, 237, 0.12)",
    subtitle: "AWS Social / IdC Prompt Credits 配额",
  },
  cursor: {
    id: "cursor",
    label: "Cursor",
    shortLabel: "Cursor",
    accent: "#4F46E5",
    softBg: "rgba(79, 70, 229, 0.12)",
    subtitle: "订阅窗口、Auto/API 与统一计费钱包",
  },
};

export const PlatformList: readonly AIPlatformId[] = [
  "codex",
  "antigravity",
  "workbuddy",
  "trae",
  "qoder",
  "kiro",
  "cursor",
];

/**
 * 锐利单线几何 SVG 平台图标（严格无 Emoji）。
 */
export const PlatformLogoIcon: React.FC<{ readonly platform: AIPlatformId; readonly size?: number }> = ({
  platform,
  size = 16,
}) => {
  if (platform === "codex") {
    return (
      <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        <path d="M12 2.8 19.6 7.2v9.6L12 21.2 4.4 16.8V7.2L12 2.8Z" />
        <path d="m8.8 10.2 3.2 1.8 3.2-1.8" />
        <path d="M12 12v4.2" />
      </svg>
    );
  }
  if (platform === "antigravity") {
    return (
      <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        <path d="M12 3.5 19.5 19.5 12 15.8 4.5 19.5 12 3.5Z" />
        <path d="M12 9.2v6.6" />
      </svg>
    );
  }
  if (platform === "trae") {
    return (
      <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        <rect x="3.5" y="4.5" width="17" height="15" rx="3" />
        <path d="M7.5 9h9" />
        <path d="M12 9v7" />
      </svg>
    );
  }
  if (platform === "qoder") {
    return (
      <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        <circle cx="11.5" cy="11.5" r="6.8" />
        <path d="m15.2 15.2 4.3 4.3" />
        <circle cx="11.5" cy="11.5" r="2.2" />
      </svg>
    );
  }
  if (platform === "kiro") {
    return (
      <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        <path d="M5.5 18.5V10.5a6.5 6.5 0 0 1 13 0v8l-2.6-2-2.6 2-1.3-1.2-1.3 1.2-2.6-2-2.6 2Z" />
        <circle cx="9.8" cy="10.8" r="0.8" fill="currentColor" />
        <circle cx="14.2" cy="10.8" r="0.8" fill="currentColor" />
      </svg>
    );
  }
  if (platform === "cursor") {
    return (
      <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        <path d="M5 4.2 19.2 11l-6.4 2.1L10.7 19.5 5 4.2Z" />
        <path d="m12.8 13.1 4.5 4.5" />
      </svg>
    );
  }
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <rect x="3.5" y="4.5" width="17" height="15" rx="3.5" />
      <path d="M7.5 10.2 9.7 14.5 12 10.8 14.3 14.5 16.5 10.2" />
    </svg>
  );
};

export function quotaTone(pct: number): "danger" | "warning" | "success" {
  if (pct <= 20) return "danger";
  if (pct <= 50) return "warning";
  return "success";
}

export function formatAntigravityTier(raw: string | undefined, fallback = "FREE"): string {
  const upper = (raw ?? "").trim().toUpperCase();
  if (!upper) return fallback;
  if (upper === "ULTRA_LITE" || upper === "ULTRA LITE" || (upper.includes("ULTRA") && upper.includes("LITE"))) {
    return "5X ULTRA";
  }
  if (upper === "ULTRA") {
    return "20X ULTRA";
  }
  return upper;
}

export function planBadgeTone(plan: string | undefined): "accent" | "purple" | "warning" | "success" | "neutral" {
  const upper = (plan ?? "").toUpperCase();
  if (upper.includes("ULTRA") || upper.includes("FLAGSHIP")) return "warning";
  if (upper.includes("ENTERPRISE") || upper.includes("TEAM")) return "purple";
  if (upper.includes("PRO") || upper.includes("PLUS")) return "accent";
  if (upper.includes("TRIAL") || upper.includes("API")) return "success";
  return "neutral";
}

export function maskIdentity(raw: string | undefined, privacyMode: boolean): string {
  const val = (raw ?? "").trim();
  if (!val) return "--";
  if (!privacyMode) return val;
  const at = val.indexOf("@");
  if (at > 1) {
    const local = val.slice(0, at);
    const domain = val.slice(at + 1);
    const prefix = local.slice(0, Math.min(2, local.length));
    return `${prefix}***@${domain}`;
  }
  if (val.length <= 4) return "****";
  return `${val.slice(0, 2)}***${val.slice(-2)}`;
}

export function formatCredits(value: number | undefined): string {
  if (value === undefined || !Number.isFinite(value)) return "--";
  const rounded = Math.round(value * 100) / 100;
  return rounded.toLocaleString("zh-CN", {
    minimumFractionDigits: Number.isInteger(rounded) ? 0 : 1,
    maximumFractionDigits: 2,
  });
}

export function formatRemainingDuration(targetMs: number | undefined, nowMs: number, emptyLabel = "--"): string {
  if (!targetMs || targetMs <= 0) return emptyLabel;
  const diff = targetMs - nowMs;
  if (diff <= 0) return "已到期";
  const totalMinutes = Math.floor(diff / 60000);
  const days = Math.floor(totalMinutes / (60 * 24));
  const hours = Math.floor((totalMinutes % (60 * 24)) / 60);
  const mins = totalMinutes % 60;
  if (days >= 1) return `${days}天 ${hours}小时`;
  if (hours >= 1) return `${hours}小时 ${mins}分`;
  return `${Math.max(1, mins)}分钟`;
}

export function formatShortDateTime(tsMs: number | undefined): string {
  if (!tsMs || tsMs <= 0) return "--";
  const d = new Date(tsMs);
  const mm = String(d.getMonth() + 1).padStart(2, "0");
  const dd = String(d.getDate()).padStart(2, "0");
  const hh = String(d.getHours()).padStart(2, "0");
  const mi = String(d.getMinutes()).padStart(2, "0");
  return `${mm}-${dd} ${hh}:${mi}`;
}
