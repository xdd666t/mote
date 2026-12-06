import type { TraeVariant } from "./types";

export function isTraeCNVariant(variant?: string): boolean {
  const v = (variant ?? "").trim().toLowerCase();
  return v === "trae_cn" || v === "trae_solo_cn";
}

export function formatTraeVariantLabel(variant?: string): string {
  switch ((variant ?? "").trim().toLowerCase()) {
    case "trae_cn":
      return "国内版";
    case "trae":
      return "国际版";
    case "trae_solo_cn":
      return "SOLO 国内";
    case "trae_solo":
      return "SOLO 国际";
    default:
      return "国内版";
  }
}

export function formatUSD(val: number | undefined): string {
  if (val === undefined || !Number.isFinite(val)) return "$0.00";
  return `$${val.toFixed(2)}`;
}

export const TraeVariantOptions: readonly { readonly id: TraeVariant; readonly label: string }[] = [
  { id: "trae_cn", label: "国内版 (CN)" },
  { id: "trae", label: "国际版" },
  { id: "trae_solo_cn", label: "SOLO 国内" },
  { id: "trae_solo", label: "SOLO 国际" },
];
