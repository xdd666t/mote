import { MoteSwitch } from "@mote/core-design-system";
import type { AIPlatformClientPlugin } from "@mote/ai-sdk";
import { formatLiveQuotaTooltip, maskIdentity } from "@mote/ai-sdk";
import { AntigravityAccountCard } from "./AntigravityAccountCard";
import { AntigravityDetailBody } from "./AntigravityDetailBody";
import { AntigravityIcon } from "./AntigravityIcon";
import { AntigravityInlineAlertActions } from "./AntigravityInlineAlertActions";
import {
  ActiveAntigravitySummary,
  AntigravityAutoGuardSection,
  AntigravityFloatingHost,
  AntigravityLinkageSection,
  FloatingAntigravityBody,
} from "./AntigravityOverviewAndFloating";
import { AntigravitySmartRefreshCard } from "./AntigravitySmartRefreshCard";
import {
  antigravityPriorBudgetFallback,
  formatAntigravityTier,
  getEffectiveAntigravityQuota,
  isAntigravityDisabled,
} from "./antigravityHelpers";
import {
  AntigravitySmartRefreshPresets,
  DefaultAntigravitySmartRefreshSettings,
  type AntigravityPayload,
  type AntigravityQuota,
  type AntigravitySettings,
} from "./types";

export const antigravityAIPlugin: AIPlatformClientPlugin<
  AntigravityPayload,
  AntigravityQuota,
  AntigravitySettings
> = {
  id: "antigravity",
  displayName: "Antigravity",
  shortName: "AG",
  route: "antigravity",
  brandColorLight: "#2563EB",
  brandColorDark: "#60A5FA",
  brandSoftBg: "rgba(37, 99, 235, 0.12)",
  usageMenuLabel: "Antigravity 用量与预算分析",
  usagePeriodLabel: "周额",
  usagePeriodPresetLabel: "本轮周额度周期用量",
  usageQuotaSectionTitle: "周额校准与模型预算参考",
  usageSmartRefreshNote:
    "配合消费驱动智能主动刷新，仅在本地会话出现新增消耗时按套餐阈值触发官方 agy CLI 对齐。",
  hideUsageSourceBadge: true,
  usagePriorBudgetFallback: antigravityPriorBudgetFallback,
  tierFilterOptions: [
    { value: "ULTRA", label: "ULTRA 20X" },
    { value: "ULTRA_LITE", label: "ULTRA 5X" },
    { value: "PRO", label: "PRO" },
    { value: "FREE", label: "FREE" },
  ],
  shortHint: "Google",
  localImportDesc:
    "自动读取系统凭据库 (Windows 凭据管理器 / macOS Keychain / Linux 密钥环)、~/.gemini 令牌或 IDE state.vscdb，导入后自动同步 Cloud Code 配额。",
  tokenImportPlaceholder: "粘贴 Google refresh_token (1//...) 或 JSON 对象/数组批量导入",
  oauthButtonLabel: "Google OAuth 浏览器授权",
  supportsManualOAuthCallback: true,
  oauthNote: "优先走本机 loopback 回调；如代理环境回调受阻，可粘贴回调 URL 手动完成绑定。",
  isolationHint:
    "支持 Desktop / IDE / CLI 三形态隔离多开 + 独立 user-data-dir + 粘性设备指纹 + 代理回环桥；停机自动回采最新令牌。",
  instanceVariantOptions: [
    { value: "desktop", label: "Antigravity Desktop" },
    { value: "ide", label: "Antigravity IDE" },
  ],
  supportsCliInstance: true,
  cliInstanceLabel: "Antigravity CLI (agy)",
  supportsExtensionsIsolation: true,
  launchRestartDesc: "切号并原子同步 Desktop / IDE / CLI 凭据后重启目标客户端",
  launchCliCommand: "agy",
  refreshProfileTags: ["agy CLI 官方签名", "消费触发智能刷新", "本地消费实时推算"],
  refreshTransportDesc:
    "强制走官方 agy CLI 隔离通道拉取分组与模型明细，零私调未公开接口，最大程度规避 403 验证风控。",
  refreshSkipRuleDesc: "自动跳过已禁用、占位待授权及触发 403 验证熔断的账号。",
  clientPathEntries: [
    { key: "antigravity", label: "Antigravity Desktop" },
    { key: "antigravity_ide", label: "Antigravity IDE" },
    { key: "antigravity_cli", label: "Antigravity CLI (agy)" },
  ],
  getDetailTitle: (section) =>
    section === "models" ? "Antigravity 模型配额列表" : "Antigravity 全量模型与配额详情",
  order: 20,
  defaultPinned: true,
  renderIcon: (props) => <AntigravityIcon {...props} />,
  renderAccountCard: (ctx) => <AntigravityAccountCard ctx={ctx} />,
  toCompactItem: (acc, ctx) => {
    const p = acc.payload ?? {};
    const q = acc.quota;
    const disabled = isAntigravityDisabled(acc);
    const eff = getEffectiveAntigravityQuota(q?.buckets, ctx.nowMs, { isForbidden: q?.isForbidden });
    const rawIdentity = acc.identity || acc.displayName || acc.id;
    const warning = disabled
      ? p.disabledReason || "已失效"
      : acc.requiresReauth || q?.isForbidden
        ? acc.quotaError || "需验证"
        : acc.quotaError || (p.pendingOAuth ? "待 OAuth 授权" : undefined);
    return {
      platform: "antigravity",
      id: acc.id,
      title: maskIdentity(rawIdentity, ctx.privacyMode),
      rawIdentity,
      planLabel: formatAntigravityTier(q?.subscriptionTier),
      isActive: ctx.isActive,
      chips: eff.buckets.slice(0, 3).map(({ bucket, effective }) => ({
        label: bucket.label.replace(/\s*·\s*/g, " "),
        pct: effective.percentage,
        hint: effective.resetLabel,
        tooltip: formatLiveQuotaTooltip(effective.live),
      })),
      warning,
      alertAction: warning ? (
        <AntigravityInlineAlertActions account={acc} ctx={ctx} testIdPrefix="compact-ag" />
      ) : undefined,
      canRefresh: !p.pendingOAuth,
    };
  },
  toTableRow: (acc, ctx) => {
    const p = acc.payload ?? {};
    const q = acc.quota;
    const disabled = isAntigravityDisabled(acc);
    const eff = getEffectiveAntigravityQuota(q?.buckets, ctx.nowMs, { isForbidden: q?.isForbidden });
    const rawIdentity = acc.identity || acc.displayName || acc.id;
    const summary =
      eff.buckets.length > 0
        ? eff.buckets
            .slice(0, 2)
            .map(({ bucket, effective }) => `${bucket.label} ${effective.percentage}%`)
            .join(" · ")
        : p.pendingOAuth
          ? "待 OAuth 授权"
          : q?.isForbidden
            ? "需账号验证"
            : "待刷新";
    const agTips = eff.buckets
      .map(({ bucket, effective }) => {
        const tip = formatLiveQuotaTooltip(effective.live);
        return tip ? `${bucket.label}: ${tip}` : "";
      })
      .filter(Boolean)
      .join("\n");
    const statusWarn = disabled
      ? p.disabledReason || "已失效"
      : acc.requiresReauth || q?.isForbidden
        ? acc.quotaError || "需验证"
        : acc.quotaError || (p.pendingOAuth ? "待 OAuth 授权" : undefined);
    return {
      platform: "antigravity",
      id: acc.id,
      title: maskIdentity(rawIdentity, ctx.privacyMode),
      rawIdentity,
      groupName: ctx.groupName,
      tags: acc.tags,
      planLabel: formatAntigravityTier(q?.subscriptionTier),
      quotaSummary: summary,
      quotaTooltip: agTips || undefined,
      quotaPercent: eff.minPercentage >= 0 ? eff.minPercentage : undefined,
      resetHint: eff.buckets[0]?.effective.resetLabel,
      statusWarn,
      alertAction: statusWarn ? (
        <AntigravityInlineAlertActions account={acc} ctx={ctx} testIdPrefix="table-ag" />
      ) : undefined,
      isActive: ctx.isActive,
      canRefresh: !p.pendingOAuth,
    };
  },
  renderDetailBody: (ctx) => <AntigravityDetailBody ctx={ctx} />,
  renderOverviewActiveBody: (ctx) => <ActiveAntigravitySummary ctx={ctx} />,
  renderTaskbarFloatingBody: (ctx) => <FloatingAntigravityBody ctx={ctx} />,
  renderFloatingExtra: (ctx) => <AntigravityFloatingHost ctx={ctx} />,
  renderAutoGuardSection: (ctx) => <AntigravityAutoGuardSection ctx={ctx} />,
  renderLinkageSettingsSection: (ctx) => <AntigravityLinkageSection ctx={ctx} />,
  renderRefreshStrategyExtra: ({ settings, disabled, onChange }) => (
    <div className="flex flex-col gap-3">
      <div
        className="flex items-center justify-between gap-3 rounded-[12px] p-3.5"
        style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
      >
        <div>
          <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
            Antigravity 仅使用官方 agy CLI 查额（严格模式）
          </div>
          <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
            默认后台永不回退 HTTP；开启后连手动单刷也严格仅走 agy CLI
          </div>
        </div>
        <MoteSwitch
          checked={Boolean(settings.strictCliMode)}
          disabled={disabled}
          onChange={(strictCliMode) => onChange({ ...settings, strictCliMode })}
          ariaLabel="Antigravity 仅使用官方 agy CLI 查额"
        />
      </div>
      <AntigravitySmartRefreshCard
        value={settings.smartRefresh ?? DefaultAntigravitySmartRefreshSettings}
        disabled={disabled}
        onChange={(smartRefresh) => onChange({ ...settings, smartRefresh })}
      />
    </div>
  ),
  resolveRefreshPresetPatch: (mode, current) => {
    const baseSmart = current.smartRefresh ?? DefaultAntigravitySmartRefreshSettings;
    if (mode === "hybrid") {
      return {
        ...current,
        strictCliMode: false,
        smartRefresh: {
          ...DefaultAntigravitySmartRefreshSettings,
          ...AntigravitySmartRefreshPresets.balanced,
          enabled: true,
          profile: "balanced",
        },
      };
    }
    if (mode === "remote_first") {
      return {
        ...current,
        strictCliMode: false,
        smartRefresh: {
          ...DefaultAntigravitySmartRefreshSettings,
          ...AntigravitySmartRefreshPresets.sensitive,
          enabled: true,
          profile: "sensitive",
        },
      };
    }
    return {
      ...current,
      strictCliMode: false,
      smartRefresh: { ...baseSmart, enabled: false },
    };
  },
};
