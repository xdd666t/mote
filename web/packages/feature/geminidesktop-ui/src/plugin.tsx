import type { AIPlatformClientPlugin } from "@mote/ai-sdk";
import { maskIdentity } from "@mote/ai-sdk";
import { GeminiDesktopAccountCard } from "./GeminiDesktopAccountCard";
import { GeminiDesktopDetailBody } from "./GeminiDesktopDetailBody";
import { GeminiDesktopIcon } from "./GeminiDesktopIcon";
import {
  ActiveGeminiDesktopSummary,
  FloatingGeminiDesktopBody,
} from "./GeminiDesktopOverviewAndFloating";
import { formatGeminiPlanBadge, type GeminiDesktopPayload, type GeminiDesktopQuota, type GeminiDesktopSettings } from "./types";

export const geminidesktopAIPlugin: AIPlatformClientPlugin<
  GeminiDesktopPayload,
  GeminiDesktopQuota,
  GeminiDesktopSettings
> = {
  id: "geminidesktop",
  displayName: "Gemini Desktop",
  shortName: "Gemini",
  route: "geminidesktop",
  brandColorLight: "#2563EB",
  brandColorDark: "#60A5FA",
  brandSoftBg: "rgba(37, 99, 235, 0.12)",
  tierFilterOptions: [
    { value: "ULTRA", label: "Ultra" },
    { value: "NEON", label: "Neon" },
    { value: "PRO", label: "Pro" },
    { value: "PLUS", label: "Plus" },
    { value: "FREE", label: "Free" },
    { value: "UNKNOWN", label: "未知" },
  ],
  shortHint: "RobinService 5h / 周限 + macOS 容器",
  localImportDesc:
    "在 macOS 上读取 ~/Library/Application Support/com.google.GeminiMacOS 与 Keychain（Gemini Safe Storage）中的全部本地账号。",
  tokenImportPlaceholder: "粘贴 Google Refresh Token (1//...)、Access Token (ya29....) 或 Cockpit 导出 JSON",
  oauthButtonLabel: "Google OAuth 登录（自动探测或外部配置）",
  supportsManualOAuthCallback: true,
  oauthNote:
    "在 macOS/Windows 安装 Gemini 客户端后会自动探测本机 OAuth Client 凭据；也可通过环境变量 MOTE_GEMINI_DESKTOP_CLIENT_ID/SECRET 或数据目录 gemini_desktop_oauth.json / oauth_clients.json 提供，或直接使用 Token / 本机扫描导入。",
  refreshProfileTags: ["RobinService Protobuf", "默认关闭后台巡检", "5h / 周限窗口"],
  refreshTransportDesc:
    "直连官方 RobinService/GetUsageInfo 与 GetUserStatus 协议，实时解析 5 小时窗口、每周窗口、AI Credits 与订阅等级。",
  refreshSkipRuleDesc:
    "智能混合/极致本地模式下默认关闭后台与前台巡检以降低接口风控；开启后按 ≥60 分钟串行节拍自动跳过已满 100% 闲置、需重登或已停用账号。",
  autoGuardSwitchDesc: "挑选 5h / 周限综合剩余额度最高的 Gemini Desktop 账号自动接管",
  clientPathEntries: [{ key: "geminidesktop", label: "Gemini Desktop 应用路径" }],
  getDetailTitle: () => "Gemini Desktop 额度与容器详情",
  order: 120,
  defaultPinned: false,
  renderIcon: (props) => <GeminiDesktopIcon {...props} />,
  renderAccountCard: (ctx) => <GeminiDesktopAccountCard ctx={ctx} />,
  toCompactItem: (acc, ctx) => {
    const p = acc.payload ?? {};
    const q = acc.quota;
    const rawIdentity = p.profileName || p.email || acc.displayName || acc.identity || acc.id;
    const chips: { label: string; pct: number }[] = [];
    if (q?.fiveHour) chips.push({ label: "5h", pct: q.fiveHour.remainingPct });
    if (q?.weekly) chips.push({ label: "周限", pct: q.weekly.remainingPct });
    return {
      platform: "geminidesktop",
      id: acc.id,
      title: maskIdentity(rawIdentity, ctx.privacyMode),
      rawIdentity,
      planLabel: formatGeminiPlanBadge(acc.projection?.planLabel, q?.userTier, p.planType),
      isActive: ctx.isActive,
      chips,
      creditsText: q?.overageCredits
        ? `Credits ${q.overageCredits.creditsRemaining}`
        : q?.hasUsage
          ? `剩余 ${q.remainingPercent ?? 100}%`
          : "待刷新",
      warning: acc.requiresReauth ? acc.reauthReason || "需重登" : acc.quotaError,
      canRefresh: true,
    };
  },
  toTableRow: (acc, ctx) => {
    const p = acc.payload ?? {};
    const q = acc.quota;
    const rawIdentity = p.profileName || p.email || acc.displayName || acc.identity || acc.id;
    const parts: string[] = [];
    if (q?.fiveHour) parts.push(`5h ${q.fiveHour.remainingPct}%`);
    if (q?.weekly) parts.push(`周限 ${q.weekly.remainingPct}%`);
    if (q?.overageCredits) parts.push(`Credits ${q.overageCredits.creditsRemaining}`);
    return {
      platform: "geminidesktop",
      id: acc.id,
      title: maskIdentity(rawIdentity, ctx.privacyMode),
      rawIdentity,
      groupName: ctx.groupName,
      tags: acc.tags,
      planLabel: formatGeminiPlanBadge(acc.projection?.planLabel, q?.userTier, p.planType),
      quotaSummary: parts.length > 0 ? parts.join(" · ") : "待刷新",
      quotaPercent: q?.hasUsage ? q.remainingPercent : undefined,
      statusWarn: acc.requiresReauth ? acc.reauthReason || "需重登" : acc.quotaError,
      isActive: ctx.isActive,
      canRefresh: true,
    };
  },
  renderDetailBody: (ctx) => <GeminiDesktopDetailBody ctx={ctx} />,
  renderOverviewActiveBody: (ctx) => <ActiveGeminiDesktopSummary ctx={ctx} />,
  renderTaskbarFloatingBody: (ctx) => <FloatingGeminiDesktopBody ctx={ctx} />,
};
