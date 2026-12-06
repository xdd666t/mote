import type { QoderChannel } from "./types";

export function isQoderCNChannel(channel?: string): boolean {
  const c = (channel ?? "").trim().toLowerCase();
  return c === "qoder_cn" || c === "" || c === "cn";
}

export function formatQoderChannelLabel(channel?: string): string {
  return isQoderCNChannel(channel) ? "国内版" : "国际版";
}

export const QoderChannelOptions: readonly { readonly id: QoderChannel; readonly label: string }[] = [
  { id: "qoder_cn", label: "国内版 (qoder_cn)" },
  { id: "qoder", label: "国际版 (qoder)" },
];
