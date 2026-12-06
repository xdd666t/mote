import type { AppEnvironment } from "@mote/app-desktop-ipc";
import type { AIPlatformId } from "@mote/aihub-core";
import type { AGUsageModalTab } from "@mote/aihub-core";

export function buildPlatformUsageWindowURL(
  platform: AIPlatformId,
  accountKey?: string,
  tab: AGUsageModalTab = "overview",
): string {
  const params = new URLSearchParams();
  params.set("view", "platform-usage");
  params.set("platform", platform);
  const cleanAccount = (accountKey ?? "").trim();
  if (cleanAccount) {
    params.set("account", cleanAccount);
  }
  params.set("tab", tab);
  return `/?${params.toString()}`;
}

export async function openPlatformUsageWindow(
  env: AppEnvironment,
  platform: AIPlatformId,
  accountKey?: string,
  tab: AGUsageModalTab = "overview",
): Promise<boolean> {
  const cleanAccount = (accountKey ?? "").trim();
  try {
    const res = await env.backend.call("aihub.openUsageWindow", {
      platform,
      accountKey: cleanAccount,
      tab,
    });
    if (res?.standalone) {
      return true;
    }
  } catch {
    // 浏览器联调或无桌面宿主环境时降级为浏览器独立弹窗
  }
  const isJsdom = typeof navigator !== "undefined" && /jsdom/i.test(navigator.userAgent);
  if (!isJsdom && typeof window !== "undefined" && typeof window.open === "function") {
    const url = buildPlatformUsageWindowURL(platform, cleanAccount, tab);
    window.open(url, "mote_aihub_platform_usage", "width=1080,height=740,resizable=yes");
  }
  return false;
}
