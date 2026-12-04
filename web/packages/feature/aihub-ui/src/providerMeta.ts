export interface ProviderBrandMeta {
  readonly label: string;
  readonly color: string;
  readonly softBg: string;
  readonly shortCode: string;
}

export const ProviderBrands: Record<string, ProviderBrandMeta> = {
  anthropic: { label: "Claude", color: "#D97757", softBg: "rgba(217, 119, 87, 0.13)", shortCode: "CL" },
  openai: { label: "Codex", color: "#10A37F", softBg: "rgba(16, 163, 127, 0.13)", shortCode: "CX" },
  google: { label: "Gemini", color: "#2563EB", softBg: "rgba(37, 99, 235, 0.12)", shortCode: "GM" },
  deepseek: { label: "DeepSeek", color: "#4F46E5", softBg: "rgba(79, 70, 229, 0.13)", shortCode: "DS" },
  openrouter: { label: "OpenRouter", color: "#7C3AED", softBg: "rgba(124, 58, 237, 0.13)", shortCode: "OR" },
  custom: { label: "API", color: "#0284C7", softBg: "rgba(2, 132, 199, 0.12)", shortCode: "AI" },
};

export function getProviderBrand(provider: string): ProviderBrandMeta {
  return ProviderBrands[provider.toLowerCase()] ?? ProviderBrands.custom!;
}

export function quotaTone(pct: number): "danger" | "warning" | "success" {
  if (pct <= 25) return "danger";
  if (pct <= 55) return "warning";
  return "success";
}

export function planBadgeTone(plan: string): "accent" | "purple" | "warning" | "neutral" {
  const upper = plan.toUpperCase();
  if (upper.includes("ULTRA") || upper.includes("MAX")) return "warning";
  if (upper.includes("TEAM") || upper.includes("ENTERPRISE")) return "purple";
  if (upper.includes("PRO") || upper.includes("PLUS")) return "accent";
  return "neutral";
}
