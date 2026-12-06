import type { AccountHealth } from "./types";

const CURRENCY_SYMBOLS: Readonly<Record<string, { readonly symbol: string; readonly decimals: number }>> = {
  USD: { symbol: "$", decimals: 2 },
  CNY: { symbol: "¥", decimals: 2 },
  HKD: { symbol: "HK$", decimals: 2 },
  TWD: { symbol: "NT$", decimals: 2 },
  EUR: { symbol: "€", decimals: 2 },
  GBP: { symbol: "£", decimals: 2 },
  JPY: { symbol: "¥", decimals: 0 },
  KRW: { symbol: "₩", decimals: 0 },
  SGD: { symbol: "S$", decimals: 2 },
};

export function formatCurrencyAmount(usd: number | undefined | null, currency = "USD", fxRate = 1): string {
  if (usd == null || !Number.isFinite(usd)) return "--";
  const code = currency.toUpperCase();
  const meta = CURRENCY_SYMBOLS[code] ?? CURRENCY_SYMBOLS.USD;
  const val = usd * (Number.isFinite(fxRate) && fxRate > 0 ? fxRate : 1);
  if (Math.abs(val) > 0 && Math.abs(val) < 0.01 && meta.decimals > 0) {
    return `<${meta.symbol}0.01`;
  }
  return `${meta.symbol}${val.toFixed(meta.decimals)}`;
}

export function formatCompactTokens(tokens: number | undefined | null): string {
  if (tokens == null || !Number.isFinite(tokens) || tokens <= 0) return "0";
  if (tokens >= 1_000_000_000) return `${(tokens / 1_000_000_000).toFixed(2)}B`;
  if (tokens >= 1_000_000) return `${(tokens / 1_000_000).toFixed(2)}M`;
  if (tokens >= 10_000) return `${(tokens / 1_000).toFixed(1)}K`;
  if (tokens >= 1_000) return `${(tokens / 1_000).toFixed(2)}K`;
  return String(Math.round(tokens));
}

export function formatCompactNumber(v: number | undefined | null): string {
  if (v == null || !Number.isFinite(v)) return "--";
  if (Math.abs(v) >= 10_000) return `${(v / 1000).toFixed(1)}k`;
  if (Math.abs(v) >= 1_000) return v.toLocaleString(undefined, { maximumFractionDigits: 2 });
  return Number.isInteger(v) ? String(v) : v.toFixed(2).replace(/\.?0+$/, "");
}

export function formatRelativeTime(tsMs: number | undefined | null, nowMs = Date.now()): string {
  if (!tsMs || !Number.isFinite(tsMs)) return "从未";
  const diffSec = Math.floor((nowMs - tsMs) / 1000);
  if (diffSec < 60) return "刚刚";
  const mins = Math.floor(diffSec / 60);
  if (mins < 60) return `${mins} 分钟前`;
  const hrs = Math.floor(mins / 60);
  if (hrs < 24) return `${hrs} 小时前`;
  const days = Math.floor(hrs / 24);
  if (days < 30) return `${days} 天前`;
  return new Date(tsMs).toLocaleDateString();
}

export function formatResetTimeHint(resetAtMs: number | undefined | null, nowMs = Date.now()): string {
  if (!resetAtMs || !Number.isFinite(resetAtMs)) return "";
  const delta = resetAtMs - nowMs;
  if (delta <= 0) return "已重置";
  const mins = Math.max(1, Math.floor(delta / 60_000));
  if (mins < 60) return `${mins}m`;
  const hrs = Math.floor(mins / 60);
  if (hrs < 48) {
    const rem = mins % 60;
    return rem > 0 && hrs < 10 ? `${hrs}h${rem}m` : `${hrs}h`;
  }
  return `${Math.round(hrs / 24)}d`;
}

export function maskEmailOrIdentity(raw: string, privacyMode: boolean): string {
  if (!privacyMode || !raw) return raw;
  const at = raw.indexOf("@");
  if (at > 1) {
    const local = raw.slice(0, at);
    const domain = raw.slice(at + 1);
    const maskedLocal = local.length <= 2 ? `${local[0]}*` : `${local.slice(0, 2)}***`;
    return `${maskedLocal}@${domain}`;
  }
  if (raw.length <= 4) return "****";
  return `${raw.slice(0, 2)}***${raw.slice(-2)}`;
}

export function healthTone(health: AccountHealth): "success" | "warning" | "danger" | "neutral" {
  switch (health) {
    case "healthy":
      return "success";
    case "low":
    case "expiring":
      return "warning";
    case "reauth":
    case "abnormal":
      return "danger";
    default:
      return "neutral";
  }
}

export function healthLabel(health: AccountHealth): string {
  switch (health) {
    case "healthy":
      return "正常";
    case "low":
      return "低额";
    case "expiring":
      return "即将到期";
    case "reauth":
      return "需重登";
    case "abnormal":
      return "异常";
    default:
      return health;
  }
}

export function quotaColor(pct: number): string {
  if (pct < 15) return "var(--mote-danger)";
  if (pct < 35) return "var(--mote-warning)";
  return "var(--mote-success)";
}
