import {
  resolveEffectiveWindow,
  type EffectiveWindowQuota,
  type PublicAccountEnvelope,
} from "@mote/ai-sdk";
import type {
  AntigravityPayload,
  AntigravityQuota,
  AntigravityQuotaBucket,
} from "./types";

export type AntigravityEnvelope = PublicAccountEnvelope<AntigravityPayload, AntigravityQuota>;

export function formatAntigravityTier(raw: string | undefined, fallback = "FREE"): string {
  const upper = (raw ?? "").trim().toUpperCase();
  if (!upper) return fallback;
  if (
    upper === "ULTRA_LITE" ||
    upper === "ULTRA LITE" ||
    (upper.includes("ULTRA") && upper.includes("LITE"))
  ) {
    return "5X ULTRA";
  }
  if (upper === "ULTRA") {
    return "20X ULTRA";
  }
  return upper;
}

export function antigravityPriorBudgetFallback(tier: string): number {
  const up = tier.trim().toUpperCase();
  if (up.includes("20X") || (up.includes("ULTRA") && !up.includes("5X") && !up.includes("LITE"))) {
    return 400;
  }
  if (up.includes("5X") || up.includes("LITE")) return 120;
  if (up.includes("PRO")) return 40;
  return 0;
}

export interface EffectiveAntigravityBucket {
  readonly bucket: AntigravityQuotaBucket;
  readonly effective: EffectiveWindowQuota;
}

export interface EffectiveAntigravityQuota {
  readonly buckets: readonly EffectiveAntigravityBucket[];
  readonly minPercentage: number;
  readonly anyExpired: boolean;
}

export function getEffectiveAntigravityQuota(
  buckets: readonly AntigravityQuotaBucket[] | undefined,
  nowMs: number,
): EffectiveAntigravityQuota {
  if (!buckets || buckets.length === 0) {
    return { buckets: [], minPercentage: -1, anyExpired: false };
  }
  const items = buckets.map((bucket) => ({
    bucket,
    effective: resolveEffectiveWindow(
      bucket.percentage,
      bucket.resetAt,
      nowMs,
      bucket.exhausted,
      bucket.live,
    ),
  }));
  return {
    buckets: items,
    minPercentage: Math.min(...items.map((x) => x.effective.percentage)),
    anyExpired: items.some((x) => x.effective.expiredReset),
  };
}

export type AntigravityCliIssueKind = "missing" | "outdated";
export type AntigravityCloudCodeRestrictionKind =
  | "validation_required"
  | "account_disabled"
  | "subscription_required";

export type AntigravityAlertAction =
  | { readonly kind: "install_cli"; readonly label: string; readonly title: string; readonly busy: boolean }
  | { readonly kind: "refresh"; readonly label: string; readonly title: string }
  | { readonly kind: "reauth"; readonly label: string };

export function isAntigravityDisabled(acc: AntigravityEnvelope): boolean {
  return Boolean(acc.payload?.disabled || acc.status === "disabled" || acc.status === "banned");
}

export function detectAntigravityCliIssue(acc: AntigravityEnvelope): AntigravityCliIssueKind | null {
  const reason = (acc.payload?.errorReason ?? "").trim().toUpperCase();
  if (reason === "ANTIGRAVITY_QUOTA_CLI_REQUIRED") return "missing";
  if (reason === "ANTIGRAVITY_QUOTA_CLI_OUTDATED") return "outdated";
  if (!reason && acc.quotaError) {
    if (acc.quotaError.includes("未检测到本机") && acc.quotaError.includes("agy CLI")) {
      return "missing";
    }
    if (acc.quotaError.includes("agy CLI 版本过低")) {
      return "outdated";
    }
  }
  return null;
}

export function detectAntigravityCloudCodeRestriction(
  acc: AntigravityEnvelope,
): AntigravityCloudCodeRestrictionKind | null {
  const reason = (acc.payload?.errorReason ?? "").trim().toUpperCase();
  if (reason === "VALIDATION_REQUIRED") return "validation_required";
  if (reason === "ACCOUNT_DISABLED") return "account_disabled";
  if (reason === "SUBSCRIPTION_REQUIRED") return "subscription_required";

  if ((acc.payload?.validationUrl ?? "").trim() !== "") {
    return "validation_required";
  }
  const msg = `${acc.quotaError ?? ""}\n${acc.reauthReason ?? ""}`.toLowerCase();
  if (msg.includes("validation_required") || msg.includes("verify your account")) {
    return "validation_required";
  }
  if (msg.includes("account_disabled") || msg.includes("account has been disabled")) {
    return "account_disabled";
  }
  if (msg.includes("subscription_required") || msg.includes("subscription required")) {
    return "subscription_required";
  }
  return null;
}

export function getAntigravityForbiddenHint(acc: AntigravityEnvelope): string {
  const restriction = detectAntigravityCloudCodeRestriction(acc);
  if (restriction === "validation_required") {
    return (acc.payload?.validationUrl ?? "").trim()
      ? "账号当前受 Cloud Code 验证限制，请先点击下方「去验证」完成 Google 核验后再刷新。"
      : "账号受 Google 核验限制，重复 OAuth 授权无法解除；请切入官方 Antigravity 客户端或在浏览器完成账号验证后刷新。";
  }
  if (restriction === "account_disabled") {
    return "账号已被 Google 停用或受限，已自动熔断停刷。";
  }
  if (restriction === "subscription_required") {
    return "当前账号需要有效订阅才能使用 Antigravity。";
  }
  return "账号当前受 Cloud Code 限制，请完成验证后刷新。";
}

export function resolveAntigravityAlertAction(
  acc: AntigravityEnvelope,
  opts?: {
    readonly agyCliReady?: boolean;
    readonly agyCliInstalling?: boolean;
    readonly hasInstallHandler?: boolean;
  },
): AntigravityAlertAction | null {
  const disabled = isAntigravityDisabled(acc);
  const pendingOAuth = Boolean(acc.payload?.pendingOAuth);
  const cliIssue = detectAntigravityCliIssue(acc);
  if (cliIssue && !disabled && !pendingOAuth) {
    if (opts?.agyCliReady) {
      return {
        kind: "refresh",
        label: "刷新",
        title: "已检测到官方 agy CLI，立即刷新额度",
      };
    }
    if (opts?.hasInstallHandler) {
      if (opts.agyCliInstalling) {
        return {
          kind: "install_cli",
          label: cliIssue === "outdated" ? "升级中..." : "安装中...",
          title: "正在后台安装官方 agy CLI，点击查看进度",
          busy: true,
        };
      }
      return cliIssue === "outdated"
        ? { kind: "install_cli", label: "升级", title: "一键升级官方 agy CLI", busy: false }
        : { kind: "install_cli", label: "安装", title: "一键安装官方 agy CLI", busy: false };
    }
    if (!(acc.requiresReauth || acc.quota?.isForbidden)) {
      return null;
    }
  }

  if (disabled) return null;
  if (pendingOAuth) {
    return { kind: "reauth", label: "绑定授权" };
  }
  const restriction = detectAntigravityCloudCodeRestriction(acc);
  if (restriction) {
    return null;
  }
  if (acc.requiresReauth) {
    return { kind: "reauth", label: "重新授权" };
  }
  return null;
}
