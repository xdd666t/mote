import type { AntigravityAccountRecord } from "../types";

export type AntigravityCliIssueKind = "missing" | "outdated";
export type AntigravityCloudCodeRestrictionKind =
  | "validation_required"
  | "account_disabled"
  | "subscription_required";

export type AntigravityAlertAction =
  | { readonly kind: "install_cli"; readonly label: string; readonly title: string; readonly busy: boolean }
  | { readonly kind: "refresh"; readonly label: string; readonly title: string }
  | { readonly kind: "reauth"; readonly label: string };

/**
 * 识别 Antigravity 账号告警是否由本机 agy CLI 缺失或版本过旧引起，避免误展示"重新授权"。
 */
export function detectAntigravityCliIssue(
  account: Pick<AntigravityAccountRecord, "errorReason" | "quotaError">,
): AntigravityCliIssueKind | null {
  const reason = (account.errorReason ?? "").trim().toUpperCase();
  if (reason === "ANTIGRAVITY_QUOTA_CLI_REQUIRED") return "missing";
  if (reason === "ANTIGRAVITY_QUOTA_CLI_OUTDATED") return "outdated";
  if (!reason && account.quotaError) {
    if (account.quotaError.includes("未检测到本机") && account.quotaError.includes("agy CLI")) {
      return "missing";
    }
    if (account.quotaError.includes("agy CLI 版本过低")) {
      return "outdated";
    }
  }
  return null;
}

/**
 * 识别属于 Google Cloud Code 服务端账号核验/风控/订阅限制（非 OAuth 令牌失效），
 * 这类限制无法通过重复走 Google OAuth 解除，不应误导用户反复点击"重新授权"。
 */
export function detectAntigravityCloudCodeRestriction(
  account: Pick<AntigravityAccountRecord, "errorReason" | "quotaError" | "reauthReason" | "validationUrl">,
): AntigravityCloudCodeRestrictionKind | null {
  const reason = (account.errorReason ?? "").trim().toUpperCase();
  if (reason === "VALIDATION_REQUIRED") return "validation_required";
  if (reason === "ACCOUNT_DISABLED") return "account_disabled";
  if (reason === "SUBSCRIPTION_REQUIRED") return "subscription_required";

  if ((account.validationUrl ?? "").trim() !== "") {
    return "validation_required";
  }
  const msg = `${account.quotaError ?? ""}\n${account.reauthReason ?? ""}`.toLowerCase();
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

export function getAntigravityForbiddenHint(
  account: Pick<AntigravityAccountRecord, "errorReason" | "quotaError" | "reauthReason" | "validationUrl">,
): string {
  const restriction = detectAntigravityCloudCodeRestriction(account);
  if (restriction === "validation_required") {
    return (account.validationUrl ?? "").trim()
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

/**
 * 根据账号真实状态与本机 agy CLI 安装状态决定告警条右侧的修复动作。
 */
export function resolveAntigravityAlertAction(
  account: Pick<
    AntigravityAccountRecord,
    "errorReason" | "quotaError" | "reauthReason" | "validationUrl" | "requiresReauth" | "disabled" | "pendingOAuth" | "quota"
  >,
  opts?: {
    readonly agyCliReady?: boolean;
    readonly agyCliInstalling?: boolean;
    readonly hasInstallHandler?: boolean;
  },
): AntigravityAlertAction | null {
  const cliIssue = detectAntigravityCliIssue(account);
  if (cliIssue && !account.disabled && !account.pendingOAuth) {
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
    if (!(account.requiresReauth || account.quota?.isForbidden)) {
      return null;
    }
  }

  if (!account.disabled && !account.pendingOAuth) {
    const restriction = detectAntigravityCloudCodeRestriction(account);
    if (restriction === "validation_required") {
      if ((account.validationUrl ?? "").trim() !== "") {
        return null;
      }
      return {
        kind: "refresh",
        label: "验证后刷新",
        title: "重复 OAuth 授权无法解除 VALIDATION_REQUIRED；请在官方 Antigravity 客户端或浏览器完成 Google 账号验证后点击刷新",
      };
    }
    if (restriction === "account_disabled" || restriction === "subscription_required") {
      return null;
    }
  }

  if (account.requiresReauth || account.disabled || account.quota?.isForbidden || account.pendingOAuth) {
    return { kind: "reauth", label: "重新授权" };
  }
  return null;
}
