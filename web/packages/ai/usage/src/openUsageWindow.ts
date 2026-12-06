import type { AppEnvironment } from "@mote/app-desktop-ipc";

export type UsageModalTab = "overview" | "requests" | "errors" | "pricing" | string;

export function buildPlatformUsageWindowURL(
  platform: string,
  accountKey?: string,
  tab: UsageModalTab = "overview",
): string {
  const params = new URLSearchParams();
  params.set("view", "platform-usage");
  params.set("platform", platform.trim().toLowerCase());
  const cleanAccount = (accountKey ?? "").trim();
  if (cleanAccount) {
    params.set("account", cleanAccount);
  }
  params.set("tab", tab);
  return `/?${params.toString()}`;
}

export async function openPlatformUsageWindow(
  env: AppEnvironment,
  platform: string,
  accountKey?: string,
  tab: UsageModalTab = "overview",
): Promise<boolean> {
  const cleanPlatform = platform.trim().toLowerCase();
  const cleanAccount = (accountKey ?? "").trim();
  try {
    const res = await env.backend.call("ai.openUsageWindow", {
      platform: cleanPlatform,
      accountKey: cleanAccount,
      tab,
    });
    if (res?.standalone) {
      return true;
    }
  } catch {
    // 浏览器联调或无桌面宿主环境时降级为浏览器新窗口
  }
  const isJsdom = typeof navigator !== "undefined" && /jsdom/i.test(navigator.userAgent);
  if (!isJsdom && typeof window !== "undefined" && typeof window.open === "function") {
    const url = buildPlatformUsageWindowURL(cleanPlatform, cleanAccount, tab);
    window.open(url, "mote_ai_platform_usage", "width=1080,height=740,resizable=yes");
  }
  return false;
}
