import React from "react";
import { MoteInput } from "@mote/core-design-system";
import type { AIPlatformId, QoderChannel, TraeVariant } from "@mote/aihub-core";

export const TraeVariantOptions: readonly { readonly id: TraeVariant; readonly label: string }[] = [
  { id: "trae_cn", label: "国内版 (CN)" },
  { id: "trae", label: "国际版" },
  { id: "trae_solo_cn", label: "SOLO 国内" },
  { id: "trae_solo", label: "SOLO 国际" },
];

export const QoderChannelOptions: readonly { readonly id: QoderChannel; readonly label: string }[] = [
  { id: "qoder_cn", label: "国内版 (qoder_cn)" },
  { id: "qoder", label: "国际版 (qoder)" },
];

export type KiroOAuthMode = "google" | "github" | "builder_id" | "idc";

export const KiroModeOptions: readonly { readonly id: KiroOAuthMode; readonly label: string }[] = [
  { id: "google", label: "Google" },
  { id: "github", label: "GitHub" },
  { id: "builder_id", label: "AWS Builder ID" },
  { id: "idc", label: "Enterprise IdC" },
];

export const PlatformShortHint: Record<AIPlatformId, string> = {
  codex: "OAuth / Key",
  antigravity: "Google",
  workbuddy: "国内版",
  trae: "四变体",
  qoder: "双渠道隔离",
  kiro: "Social / IdC",
  cursor: "DeepControl",
};

export const LocalPlatformDescription: Record<AIPlatformId, string> = {
  codex: "自动读取 ~/.codex/auth.json、codex_auth.age 或 Windows 凭据管理器直连凭据（Codex Auth），导入后立即查询 5h / 7d 真实配额。",
  antigravity: "自动读取 Windows 凭据管理器 (gemini:antigravity)、~/.gemini 令牌或 IDE state.vscdb，导入后自动同步 Cloud Code 配额。",
  workbuddy: "自动解密读取 workbuddy-desktop.info（支持 5.6+ 字段加密与旧版 state.vscdb 回退），导入后自动同步国内版积分与签到状态。",
  trae: "自动使用 ByteCrypto 解密读取本机 Trae 国内版 / 国际版 / SOLO 四变体 storage.json 登录态，导入后自动同步配额与 CN 签到状态。",
  qoder: "按所选渠道（国内版 / 国际版）严格隔离解密本机 Qoder IDE / Desktop / CLI 凭据，绝不跨渠道混用或覆盖。",
  kiro: "自动读取 ~/.aws/sso/cache/kiro-auth-token.json、IdC 设备凭据与 Kiro state.vscdb，导入后查询 Prompt Credits 与封禁状态。",
  cursor: "自动读取 Cursor state.vscdb 认证键值（7 键规范），导入后自动同步订阅窗口、Auto/API 用量与统一计费钱包余额。",
};

export const TokenPlatformPlaceholder: Record<AIPlatformId, string> = {
  codex: "粘贴 Codex refresh_token / auth.json 内容 / sk- API Key，或 JSON 数组批量导入",
  antigravity: "粘贴 Google refresh_token (1//...) 或 JSON 对象/数组批量导入",
  workbuddy: "粘贴 WorkBuddy Access Token 或 workbuddy-desktop.info JSON 内容",
  trae: "粘贴 Trae storage.json 凭据、token / refresh_token 或 JSON 对象/数组（按上方变体归属）",
  qoder: "粘贴 Qoder token / refresh_token 或 JSON 对象/数组（将严格归属上方所选渠道）",
  kiro: "粘贴 ~/.aws/sso/cache/kiro-auth-token.json、refreshToken 或 JSON 对象/数组",
  cursor: "粘贴 WorkosCursorSessionToken Cookie、JWT accessToken 或 JSON 对象/数组（拒绝 session_rt_）",
};

export const TraeVariantPicker: React.FC<{
  readonly value: TraeVariant | "";
  readonly allowAll?: boolean;
  readonly onChange: (v: TraeVariant | "") => void;
}> = ({ value, allowAll = false, onChange }) => (
  <div className="flex flex-wrap items-center gap-1.5">
    <span className="text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>
      Trae 变体：
    </span>
    {allowAll && (
      <ChipBtn active={value === ""} label="全部已装变体" onClick={() => onChange("")} />
    )}
    {TraeVariantOptions.map((opt) => (
      <ChipBtn key={opt.id} active={value === opt.id} label={opt.label} onClick={() => onChange(opt.id)} />
    ))}
  </div>
);

export const QoderChannelPicker: React.FC<{
  readonly value: QoderChannel;
  readonly onChange: (v: QoderChannel) => void;
}> = ({ value, onChange }) => (
  <div className="flex flex-wrap items-center gap-1.5">
    <span className="text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>
      Qoder 渠道（严格隔离）：
    </span>
    {QoderChannelOptions.map((opt) => (
      <ChipBtn key={opt.id} active={value === opt.id} label={opt.label} onClick={() => onChange(opt.id)} />
    ))}
  </div>
);

export const KiroOAuthConfig: React.FC<{
  readonly mode: KiroOAuthMode;
  readonly region: string;
  readonly startUrl: string;
  readonly onModeChange: (m: KiroOAuthMode) => void;
  readonly onRegionChange: (r: string) => void;
  readonly onStartUrlChange: (u: string) => void;
}> = ({ mode, region, startUrl, onModeChange, onRegionChange, onStartUrlChange }) => (
  <div className="flex flex-col gap-2">
    <div className="flex flex-wrap items-center gap-1.5">
      <span className="text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>
        Kiro 认证方式：
      </span>
      {KiroModeOptions.map((opt) => (
        <ChipBtn key={opt.id} active={mode === opt.id} label={opt.label} onClick={() => onModeChange(opt.id)} />
      ))}
    </div>
    {(mode === "builder_id" || mode === "idc") && (
      <div className="grid grid-cols-2 gap-2">
        <MoteInput value={region} onChange={(e) => onRegionChange(e.target.value)} placeholder="AWS Region，默认 us-east-1" />
        {mode === "idc" && (
          <MoteInput value={startUrl} onChange={(e) => onStartUrlChange(e.target.value)} placeholder="Enterprise Start URL (https://...)" />
        )}
      </div>
    )}
  </div>
);

const ChipBtn: React.FC<{
  readonly active: boolean;
  readonly label: string;
  readonly onClick: () => void;
}> = ({ active, label, onClick }) => (
  <button
    type="button"
    onClick={onClick}
    className="h-6 rounded-full px-2.5 text-[11px] font-medium cursor-pointer transition-colors"
    style={{
      backgroundColor: active ? "var(--mote-accent-soft)" : "var(--mote-surface)",
      color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
      border: active ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
    }}
  >
    {label}
  </button>
);
