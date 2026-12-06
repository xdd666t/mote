export interface CurrencySymbolMeta {
  readonly symbol: string;
  readonly decimals: number;
  readonly label: string;
}

export const UsageCurrencyMeta: Readonly<Record<string, CurrencySymbolMeta>> = {
  USD: { symbol: "$", decimals: 2, label: "USD ($)" },
  CNY: { symbol: "¥", decimals: 2, label: "CNY (¥)" },
  HKD: { symbol: "HK$", decimals: 2, label: "HKD (HK$)" },
  TWD: { symbol: "NT$", decimals: 2, label: "TWD (NT$)" },
  EUR: { symbol: "€", decimals: 2, label: "EUR (€)" },
  GBP: { symbol: "£", decimals: 2, label: "GBP (£)" },
  JPY: { symbol: "¥", decimals: 0, label: "JPY (¥)" },
  KRW: { symbol: "₩", decimals: 0, label: "KRW (₩)" },
  SGD: { symbol: "S$", decimals: 2, label: "SGD (S$)" },
};

export function formatUsageTokens(val: number | null | undefined): string {
  if (val == null || !Number.isFinite(val)) return "-";
  const abs = Math.abs(val);
  if (abs >= 1e9) return `${(val / 1e9).toFixed(2)}B`;
  if (abs >= 1e6) return `${(val / 1e6).toFixed(abs >= 1e8 ? 1 : 2)}M`;
  if (abs >= 1e3) return `${(val / 1e3).toFixed(abs >= 1e5 ? 0 : 1)}K`;
  return String(Math.round(val));
}

export function formatUsageMoney(
  usdValue: number | null | undefined,
  currency = "USD",
  fxRate = 1,
  compactBudget = false,
): string {
  if (usdValue == null || !Number.isFinite(usdValue)) return "-";
  const code = UsageCurrencyMeta[currency] ? currency : "USD";
  const meta = UsageCurrencyMeta[code];
  const rate = code === "USD" ? 1 : fxRate > 0 ? fxRate : 1;
  const amount = usdValue * rate;
  const abs = Math.abs(amount);
  const sign = amount < 0 ? "-" : "";
  if (compactBudget && abs >= 100) {
    return `${sign}${meta.symbol}${Math.round(abs)}`;
  }
  if (meta.decimals === 0) {
    if (abs === 0) return `${meta.symbol}0`;
    if (abs >= 1) return `${sign}${meta.symbol}${Math.round(abs).toLocaleString("en-US")}`;
    return `${sign}< ${meta.symbol}1`;
  }
  if (abs !== 0 && abs < 0.01) {
    return `${sign}${meta.symbol}${abs.toFixed(4)}`;
  }
  return `${sign}${meta.symbol}${abs.toFixed(2)}`;
}

export function formatUsageDateTime(ms: number | null | undefined, withSeconds = true): string {
  if (!ms || !Number.isFinite(ms)) return "-";
  const d = new Date(ms);
  const pad = (n: number) => String(n).padStart(2, "0");
  const datePart = `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
  const timePart = withSeconds
    ? `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`
    : `${pad(d.getHours())}:${pad(d.getMinutes())}`;
  return `${datePart} ${timePart}`;
}

export function formatCycleShort(ms: number | null | undefined): string {
  if (!ms || !Number.isFinite(ms)) return "-";
  const d = new Date(ms);
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${pad(d.getMonth() + 1)}/${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export function formatTtftShort(ms: number | null | undefined): string {
  if (ms == null || !Number.isFinite(ms) || ms <= 0) return "-";
  if (ms < 1000) return `${Math.round(ms)}ms`;
  return `${(ms / 1000).toFixed(1)}s`;
}

export function cacheHitColor(pct: number | null | undefined, hasAnomaly = false): string {
  if (hasAnomaly) return "var(--mote-danger)";
  if (pct == null || !Number.isFinite(pct)) return "var(--mote-text-tertiary)";
  if (pct >= 80) return "var(--mote-success)";
  if (pct >= 50) return "var(--mote-warning)";
  return "var(--mote-danger)";
}

export function predictionSourceLabel(source: string, confidence: string): string {
  if (source === "calibrated") {
    if (confidence === "high") return "实测高置信校准";
    if (confidence === "medium") return "实测校准";
    return "实测初校准";
  }
  if (source === "ewma") return "历史周期记忆";
  return "套餐先验参考";
}

export function smartSkipReasonLabel(reason?: string): string {
  if (!reason) return "";
  if (reason === "cooldown") return "处于安全冷却期内";
  if (reason === "hourly_cap") return "已达本小时安全上限";
  if (reason === "below_threshold") return "累计消费未达触发阈值";
  if (reason === "no_disk_changes") return "无新增本地调用（零请求）";
  if (reason === "account_skipped") return "当前账号已跳过后台刷新";
  if (reason.startsWith("risk_guard:")) return "已触发风控退避保护";
  if (reason === "refresh_error") return "上次官方 CLI 刷新异常";
  return reason;
}
