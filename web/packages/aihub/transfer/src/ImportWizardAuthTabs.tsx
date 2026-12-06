import React, { useEffect, useState } from "react";
import {
  AlertTriangle,
  CheckCircle2,
  Copy,
  ExternalLink,
  Globe,
  KeyRound,
  Loader2,
  XCircle,
} from "lucide-react";
import type {
  AIPlatformId,
  CodexAPIKeyForm,
  ImportTokensExtraOptions,
  OAuthSessionView,
  QoderChannel,
  StartOAuthExtraOptions,
  TraeVariant,
} from "@mote/aihub-core";
import { PlatformMetaMap } from "@mote/aihub-core";
import { MoteButton, MoteInput } from "@mote/core-design-system";
import {
  KiroOAuthConfig,
  QoderChannelPicker,
  TokenPlatformPlaceholder,
  TraeVariantPicker,
  type KiroOAuthMode,
} from "./ImportPlatformExtras";

export interface ImportWizardOAuthTabProps {
  readonly open: boolean;
  readonly platform: AIPlatformId;
  readonly activeOAuth?: OAuthSessionView;
  readonly traeVariant: TraeVariant;
  readonly qoderChannel: QoderChannel;
  readonly onChangeTraeVariant: (v: TraeVariant) => void;
  readonly onChangeQoderChannel: (c: QoderChannel) => void;
  readonly onStartOAuth: (
    platform: AIPlatformId,
    mode: "browser" | "device",
    opts?: StartOAuthExtraOptions,
  ) => Promise<OAuthSessionView | null>;
  readonly onSubmitOAuthCallback: (platform: AIPlatformId, loginId: string, callbackUrl: string) => Promise<boolean>;
  readonly onCancelOAuth: (loginId: string) => Promise<void>;
  readonly onOpenExternal: (url: string) => void;
  readonly onCopyText: (text: string, label?: string) => void;
  readonly onClose: () => void;
}

export const ImportWizardOAuthTab: React.FC<ImportWizardOAuthTabProps> = ({
  open,
  platform,
  activeOAuth,
  traeVariant,
  qoderChannel,
  onChangeTraeVariant,
  onChangeQoderChannel,
  onStartOAuth,
  onSubmitOAuthCallback,
  onCancelOAuth,
  onOpenExternal,
  onCopyText,
  onClose,
}) => {
  const [kiroMode, setKiroMode] = useState<KiroOAuthMode>("google");
  const [kiroRegion, setKiroRegion] = useState("us-east-1");
  const [kiroStartUrl, setKiroStartUrl] = useState("");
  const [callbackUrl, setCallbackUrl] = useState("");
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    if (!open) return;
    setKiroMode("google");
    setKiroRegion("us-east-1");
    setKiroStartUrl("");
    setCallbackUrl("");
  }, [open]);

  return (
    <div className="flex flex-col gap-3">
      {platform === "trae" && (
        <TraeVariantPicker value={traeVariant} onChange={(v) => v && onChangeTraeVariant(v)} />
      )}
      {platform === "qoder" && (
        <QoderChannelPicker value={qoderChannel} onChange={onChangeQoderChannel} />
      )}
      {platform === "kiro" && (
        <KiroOAuthConfig
          mode={kiroMode}
          region={kiroRegion}
          startUrl={kiroStartUrl}
          onModeChange={setKiroMode}
          onRegionChange={setKiroRegion}
          onStartUrlChange={setKiroStartUrl}
        />
      )}
      <div className="flex flex-wrap items-center gap-2">
        <MoteButton
          variant="primary"
          icon={<Globe size={14} />}
          onClick={() => {
            if (platform === "trae") {
              void onStartOAuth("trae", "browser", { variant: traeVariant });
            } else if (platform === "qoder") {
              void onStartOAuth("qoder", "browser", { channel: qoderChannel });
            } else if (platform === "kiro") {
              const isDevice = kiroMode === "builder_id" || kiroMode === "idc";
              void onStartOAuth("kiro", isDevice ? "device" : "browser", {
                variant: kiroMode,
                region: kiroRegion.trim() || "us-east-1",
                startUrl: kiroMode === "idc" ? kiroStartUrl.trim() : undefined,
              });
            } else {
              void onStartOAuth(platform, "browser");
            }
          }}
        >
          {platform === "workbuddy"
            ? "打开腾讯 WorkBuddy 登录页"
            : platform === "kiro" && (kiroMode === "builder_id" || kiroMode === "idc")
              ? "获取 AWS 设备授权码"
              : `打开 ${PlatformMetaMap[platform].label} 浏览器授权`}
        </MoteButton>
        {platform === "codex" && (
          <MoteButton variant="secondary" icon={<KeyRound size={14} />} onClick={() => void onStartOAuth("codex", "device")}>
            使用设备码登录
          </MoteButton>
        )}
        {activeOAuth && activeOAuth.status === "pending" && (
          <MoteButton variant="ghost" onClick={() => void onCancelOAuth(activeOAuth.loginId)}>
            取消授权
          </MoteButton>
        )}
      </div>

      {activeOAuth ? (
        <div className="flex flex-col gap-2.5 rounded-[12px] p-3.5" style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}>
          <div className="flex items-center justify-between gap-2">
            <span className="inline-flex items-center gap-1.5 text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
              {activeOAuth.status === "pending" && <Loader2 size={13} className="animate-spin" style={{ color: "var(--mote-accent)" }} />}
              {activeOAuth.status === "completed" && !activeOAuth.warning && <CheckCircle2 size={13} style={{ color: "var(--mote-success)" }} />}
              {activeOAuth.status === "completed" && activeOAuth.warning && <AlertTriangle size={13} style={{ color: "var(--mote-warning)" }} />}
              {activeOAuth.status === "failed" && <XCircle size={13} style={{ color: "var(--mote-danger)" }} />}
              {activeOAuth.status === "pending"
                ? "等待浏览器完成授权..."
                : activeOAuth.status === "completed"
                  ? activeOAuth.warning
                    ? "授权已同步，但账号当前受限"
                    : "授权成功，账号已同步"
                  : activeOAuth.error || "授权失败"}
            </span>
            {activeOAuth.status !== "completed" && (
              <div className="flex items-center gap-1.5">
                <MoteButton size="sm" variant="ghost" icon={<ExternalLink size={12} />} onClick={() => onOpenExternal(activeOAuth.authUrl)}>
                  重开链接
                </MoteButton>
                <MoteButton size="sm" variant="ghost" icon={<Copy size={12} />} onClick={() => onCopyText(activeOAuth.authUrl, "授权链接")}>
                  复制
                </MoteButton>
              </div>
            )}
          </div>
          {activeOAuth.status === "completed" && activeOAuth.warning && (
            <div
              data-testid="oauth-completed-warning"
              className="flex flex-col gap-2 rounded-[9px] px-3 py-2 text-[11px] leading-4"
              style={{ backgroundColor: "var(--mote-warning-soft)", color: "var(--mote-warning)" }}
            >
              <span>{activeOAuth.warning}</span>
              {activeOAuth.validationUrl && (
                <div className="flex flex-wrap items-center gap-2">
                  <MoteButton
                    size="sm"
                    variant="secondary"
                    icon={<ExternalLink size={12} />}
                    onClick={() => onOpenExternal(activeOAuth.validationUrl!)}
                  >
                    去验证
                  </MoteButton>
                  <MoteButton
                    size="sm"
                    variant="ghost"
                    icon={<Copy size={12} />}
                    onClick={() => onCopyText(activeOAuth.validationUrl!, "验证链接（可粘贴到其他浏览器打开）")}
                  >
                    复制验证链接
                  </MoteButton>
                </div>
              )}
            </div>
          )}
          {activeOAuth.userCode && (
            <div className="flex items-center justify-between rounded-[9px] px-3 py-2" style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}>
              <div>
                <div className="text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>一次性设备授权码</div>
                <div className="font-mono text-lg font-bold tracking-widest" style={{ color: "var(--mote-accent)" }}>
                  {activeOAuth.userCode}
                </div>
              </div>
              <MoteButton size="sm" variant="soft" icon={<Copy size={12} />} onClick={() => onCopyText(activeOAuth.userCode!, "设备码")}>
                复制设备码
              </MoteButton>
            </div>
          )}
          {activeOAuth.callbackHint && (
            <p className="text-[11px] leading-4" style={{ color: "var(--mote-text-secondary)" }}>
              {activeOAuth.callbackHint}
            </p>
          )}
          {activeOAuth.status === "pending" &&
            activeOAuth.mode === "browser" &&
            (platform === "codex" || platform === "antigravity" || platform === "trae" || platform === "kiro") && (
            <div className="flex items-center gap-2 pt-1">
              <MoteInput
                value={callbackUrl}
                onChange={(e) => setCallbackUrl(e.target.value)}
                placeholder="若未自动回调，粘贴浏览器地址栏 http://localhost:... 链接"
              />
              <MoteButton
                variant="secondary"
                disabled={submitting || !callbackUrl.trim()}
                onClick={async () => {
                  setSubmitting(true);
                  try {
                    const ok = await onSubmitOAuthCallback(platform, activeOAuth.loginId, callbackUrl.trim());
                    if (ok) onClose();
                  } finally {
                    setSubmitting(false);
                  }
                }}
              >
                提交
              </MoteButton>
            </div>
          )}
        </div>
      ) : (
        <div className="rounded-[12px] p-3.5 text-xs leading-5" style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-secondary)" }}>
          点击上方按钮将在系统默认浏览器打开官方登录页，所有 Token 直接与官方服务器交换并经本机 AES-256-GCM 加密存储，不经过任何第三方中转。
          {platform === "antigravity" && "（自动复用本机已安装 Antigravity 客户端 OAuth 配置，无需内置密钥，亦支持在数据目录 oauth_clients.json 或环境变量中自定义覆盖）"}
          {platform === "codex" && "（自动复用本机 Codex 会话或客户端 OAuth 配置，亦支持在数据目录 oauth_clients.json 或环境变量中自定义覆盖）"}
        </div>
      )}
    </div>
  );
};

export interface ImportWizardTokenTabProps {
  readonly open: boolean;
  readonly platform: AIPlatformId;
  readonly traeVariant: TraeVariant;
  readonly qoderChannel: QoderChannel;
  readonly onChangeTraeVariant: (v: TraeVariant) => void;
  readonly onChangeQoderChannel: (c: QoderChannel) => void;
  readonly onImportTokens: (platform: AIPlatformId, raw: string, opts?: ImportTokensExtraOptions) => Promise<boolean>;
  readonly onSaveCodexApiKey: (form: CodexAPIKeyForm) => Promise<boolean>;
  readonly onClose: () => void;
}

export const ImportWizardTokenTab: React.FC<ImportWizardTokenTabProps> = ({
  open,
  platform,
  traeVariant,
  qoderChannel,
  onChangeTraeVariant,
  onChangeQoderChannel,
  onImportTokens,
  onSaveCodexApiKey,
  onClose,
}) => {
  const [rawToken, setRawToken] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [codexTokenMode, setCodexTokenMode] = useState<"token" | "apikey">("token");
  const [keyName, setKeyName] = useState("");
  const [apiKey, setApiKey] = useState("");
  const [baseUrl, setBaseUrl] = useState("https://api.openai.com/v1");
  const [model, setModel] = useState("");
  const [notes, setNotes] = useState("");

  useEffect(() => {
    if (!open) return;
    setRawToken("");
    setCodexTokenMode("token");
    setKeyName("");
    setApiKey("");
    setBaseUrl("https://api.openai.com/v1");
    setModel("");
    setNotes("");
  }, [open]);

  return (
    <div className="flex flex-col gap-3">
      {platform === "codex" && (
        <div className="flex items-center gap-2">
          <MoteButton size="sm" variant={codexTokenMode === "token" ? "soft" : "ghost"} onClick={() => setCodexTokenMode("token")}>
            导入 Refresh Token / JSON
          </MoteButton>
          <MoteButton size="sm" variant={codexTokenMode === "apikey" ? "soft" : "ghost"} onClick={() => setCodexTokenMode("apikey")}>
            添加 OpenAI / 中转站 API Key
          </MoteButton>
        </div>
      )}

      {platform === "codex" && codexTokenMode === "apikey" ? (
        <div className="flex flex-col gap-2.5">
          <div className="grid grid-cols-2 gap-2.5">
            <div>
              <label className="mb-1 block text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>账号名称</label>
              <MoteInput value={keyName} onChange={(e) => setKeyName(e.target.value)} placeholder="如：OpenAI 主力 / 中转站" />
            </div>
            <div>
              <label className="mb-1 block text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>默认模型（可选）</label>
              <MoteInput value={model} onChange={(e) => setModel(e.target.value)} placeholder="如：gpt-5-codex" />
            </div>
          </div>
          <div>
            <label className="mb-1 block text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>API Key *</label>
            <MoteInput type="password" value={apiKey} onChange={(e) => setApiKey(e.target.value)} placeholder="sk-..." />
          </div>
          <div>
            <label className="mb-1 block text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>Base URL（中转站可改）</label>
            <MoteInput value={baseUrl} onChange={(e) => setBaseUrl(e.target.value)} placeholder="https://api.openai.com/v1" />
          </div>
          <div>
            <label className="mb-1 block text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>备注（可选）</label>
            <MoteInput value={notes} onChange={(e) => setNotes(e.target.value)} placeholder="备注用途或倍率" />
          </div>
          <div className="pt-1">
            <MoteButton
              variant="primary"
              disabled={submitting || !apiKey.trim()}
              onClick={async () => {
                setSubmitting(true);
                try {
                  const ok = await onSaveCodexApiKey({
                    name: keyName.trim(),
                    apiKey: apiKey.trim(),
                    baseUrl: baseUrl.trim(),
                    model: model.trim(),
                    notes: notes.trim(),
                  });
                  if (ok) onClose();
                } finally {
                  setSubmitting(false);
                }
              }}
            >
              保存 Codex API Key 账号
            </MoteButton>
          </div>
        </div>
      ) : (
        <div className="flex flex-col gap-2.5">
          {platform === "trae" && (
            <TraeVariantPicker value={traeVariant} onChange={(v) => v && onChangeTraeVariant(v)} />
          )}
          {platform === "qoder" && (
            <QoderChannelPicker value={qoderChannel} onChange={onChangeQoderChannel} />
          )}
          <textarea
            value={rawToken}
            onChange={(e) => setRawToken(e.target.value)}
            rows={6}
            placeholder={TokenPlatformPlaceholder[platform]}
            className="mote-focus-ring w-full resize-none rounded-[10px] p-3 font-mono text-xs outline-none"
            style={{
              backgroundColor: "var(--mote-surface-subtle)",
              color: "var(--mote-text-primary)",
              border: "1px solid var(--mote-border)",
            }}
          />
          <div>
            <MoteButton
              variant="primary"
              disabled={submitting || !rawToken.trim()}
              onClick={async () => {
                setSubmitting(true);
                try {
                  const ok = await onImportTokens(platform, rawToken, {
                    variant: platform === "trae" ? traeVariant : undefined,
                    channel: platform === "qoder" ? qoderChannel : undefined,
                  });
                  if (ok) onClose();
                } finally {
                  setSubmitting(false);
                }
              }}
            >
              {submitting ? "正在解析并导入..." : "解析并导入账号"}
            </MoteButton>
          </div>
        </div>
      )}
    </div>
  );
};
