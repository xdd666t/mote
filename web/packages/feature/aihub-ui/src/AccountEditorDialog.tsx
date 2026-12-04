import React, { useEffect, useState } from "react";
import type { AccountEntry } from "@mote/domain";
import { MoteButton, MoteDialogFrame, MoteInput } from "@mote/core-design-system";
import type { AccountFormSubmit } from "./AIHubViewModel";

const ProviderOptions = [
  { id: "claude", label: "Claude / Anthropic", defaultUrl: "https://api.anthropic.com", defaultModels: "claude-sonnet-4-5, claude-opus-4-1" },
  { id: "codex", label: "ChatGPT / Codex", defaultUrl: "https://api.openai.com/v1", defaultModels: "gpt-5.3-codex, gpt-4o" },
  { id: "gemini", label: "Gemini / Google AI", defaultUrl: "https://generativelanguage.googleapis.com/v1beta/openai", defaultModels: "gemini-2.5-pro, gemini-2.5-flash" },
  { id: "antigravity", label: "Antigravity OAuth", defaultUrl: "", defaultModels: "gemini-2.5-pro, claude-sonnet-4-5" },
  { id: "deepseek", label: "DeepSeek", defaultUrl: "https://api.deepseek.com/v1", defaultModels: "deepseek-chat, deepseek-reasoner" },
  { id: "openrouter", label: "OpenRouter", defaultUrl: "https://openrouter.ai/api/v1", defaultModels: "*" },
  { id: "custom", label: "自定义 OpenAI 兼容", defaultUrl: "", defaultModels: "*" },
] as const;

export const AccountEditorDialog: React.FC<{
  readonly open: boolean;
  readonly initial: AccountEntry | null;
  readonly onClose: () => void;
  readonly onSubmit: (form: AccountFormSubmit) => void;
}> = ({ open, initial, onClose, onSubmit }) => {
  const [name, setName] = useState("");
  const [provider, setProvider] = useState("claude");
  const [authMode, setAuthMode] = useState<"api_key" | "oauth_cli">("api_key");
  const [baseUrl, setBaseUrl] = useState("https://api.anthropic.com");
  const [apiKey, setApiKey] = useState("");
  const [modelsText, setModelsText] = useState("*");
  const [quota5h, setQuota5h] = useState(100);
  const [quotaWeekly, setQuotaWeekly] = useState(100);
  const [resetHours5h, setResetHours5h] = useState(5);

  useEffect(() => {
    if (!open) return;
    if (initial) {
      setName(initial.name);
      setProvider(initial.provider);
      setAuthMode(initial.authMode);
      setBaseUrl(initial.baseUrl);
      setApiKey("");
      setModelsText(initial.models.join(", ") || "*");
      setQuota5h(Math.round(initial.quotaWindow5h));
      setQuotaWeekly(Math.round(initial.quotaWeekly));
      setResetHours5h(
        initial.reset5hAt > Date.now()
          ? Math.max(1, Math.round((initial.reset5hAt - Date.now()) / 3600000))
          : 5,
      );
    } else {
      setName("");
      setProvider("claude");
      setAuthMode("api_key");
      setBaseUrl("https://api.anthropic.com");
      setApiKey("");
      setModelsText("claude-sonnet-4-5, claude-opus-4-1");
      setQuota5h(100);
      setQuotaWeekly(100);
      setResetHours5h(5);
    }
  }, [open, initial]);

  const handleProviderChange = (nextProv: string) => {
    setProvider(nextProv);
    const meta = ProviderOptions.find((p) => p.id === nextProv);
    if (meta && !initial) {
      setBaseUrl(meta.defaultUrl);
      setModelsText(meta.defaultModels);
      setAuthMode(nextProv === "antigravity" ? "oauth_cli" : "api_key");
    }
  };

  const handleSave = () => {
    if (!name.trim()) return;
    const now = Date.now();
    onSubmit({
      id: initial?.id,
      name: name.trim(),
      provider,
      authMode,
      baseUrl: baseUrl.trim(),
      apiKey: apiKey.trim() || undefined,
      models: modelsText
        .split(",")
        .map((s) => s.trim())
        .filter(Boolean),
      enabled: initial ? initial.enabled : true,
      quotaWindow5h: quota5h,
      quotaWeekly,
      reset5hAt: now + resetHours5h * 3600 * 1000,
      resetWeeklyAt: now + 7 * 24 * 3600 * 1000,
    });
  };

  return (
    <MoteDialogFrame
      open={open}
      onClose={onClose}
      title={initial ? "编辑上游账号 / 通道" : "添加账号到额度池"}
      subtitle="API Key 在落盘前强制使用本机 AES-256-GCM 认证加密，日志严格脱敏。"
      size="md"
      footer={
        <>
          <MoteButton variant="secondary" onClick={onClose}>
            取消
          </MoteButton>
          <MoteButton variant="primary" disabled={!name.trim()} onClick={handleSave}>
            保存账号
          </MoteButton>
        </>
      }
    >
      <div className="flex flex-col gap-3.5 text-xs">
        <div className="grid gap-3 sm:grid-cols-2">
          <label className="flex flex-col gap-1.5">
            <span className="font-medium" style={{ color: "var(--mote-text-secondary)" }}>
              账号名称 *
            </span>
            <MoteInput
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="例如 Claude 主力号 / DeepSeek 备用"
              data-testid="account-name-input"
            />
          </label>
          <label className="flex flex-col gap-1.5">
            <span className="font-medium" style={{ color: "var(--mote-text-secondary)" }}>
              渠道厂商
            </span>
            <select
              value={provider}
              onChange={(e) => handleProviderChange(e.target.value)}
              className="mote-focus-ring h-9 rounded-[8px] px-2.5 text-[13px]"
              style={{
                backgroundColor: "var(--mote-app-bg)",
                color: "var(--mote-text-primary)",
                border: "1px solid var(--mote-border)",
              }}
            >
              {ProviderOptions.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.label}
                </option>
              ))}
            </select>
          </label>
        </div>

        <div className="grid gap-3 sm:grid-cols-2">
          <label className="flex flex-col gap-1.5">
            <span className="font-medium" style={{ color: "var(--mote-text-secondary)" }}>
              接入协议类型
            </span>
            <select
              value={authMode}
              onChange={(e) => setAuthMode(e.target.value as "api_key" | "oauth_cli")}
              className="mote-focus-ring h-9 rounded-[8px] px-2.5 text-[13px]"
              style={{
                backgroundColor: "var(--mote-app-bg)",
                color: "var(--mote-text-primary)",
                border: "1px solid var(--mote-border)",
              }}
            >
              <option value="api_key">API Key（内置网关直接支持 429 切号）</option>
              <option value="oauth_cli">OAuth / 订阅账号（托管 CLIProxyAPI 轮询）</option>
            </select>
          </label>
          <label className="flex flex-col gap-1.5">
            <span className="font-medium" style={{ color: "var(--mote-text-secondary)" }}>
              上游 Base URL
            </span>
            <MoteInput
              value={baseUrl}
              onChange={(e) => setBaseUrl(e.target.value)}
              placeholder="https://api.anthropic.com"
            />
          </label>
        </div>

        <label className="flex flex-col gap-1.5">
          <span className="font-medium" style={{ color: "var(--mote-text-secondary)" }}>
            API Key {initial ? "（留空保持原加密密钥不变）" : ""}
          </span>
          <MoteInput
            type="password"
            value={apiKey}
            onChange={(e) => setApiKey(e.target.value)}
            placeholder={initial?.apiKeyMasked || "sk-..."}
            data-testid="account-apikey-input"
          />
        </label>

        <label className="flex flex-col gap-1.5">
          <span className="font-medium" style={{ color: "var(--mote-text-secondary)" }}>
            允许路由的模型（逗号分隔，填 * 表示匹配全部模型）
          </span>
          <MoteInput
            value={modelsText}
            onChange={(e) => setModelsText(e.target.value)}
            placeholder="*, claude-sonnet-4-5, gpt-4o"
          />
        </label>

        <div
          className="grid gap-3 rounded-[10px] p-3 sm:grid-cols-3"
          style={{ backgroundColor: "var(--mote-app-bg)", border: "1px solid var(--mote-border)" }}
        >
          <label className="flex flex-col gap-1">
            <div className="flex justify-between">
              <span style={{ color: "var(--mote-text-secondary)" }}>5h 窗口余量</span>
              <span className="font-mono font-semibold">{quota5h}%</span>
            </div>
            <input
              type="range"
              min={0}
              max={100}
              value={quota5h}
              onChange={(e) => setQuota5h(Number(e.target.value))}
            />
          </label>
          <label className="flex flex-col gap-1">
            <div className="flex justify-between">
              <span style={{ color: "var(--mote-text-secondary)" }}>周额度余量</span>
              <span className="font-mono font-semibold">{quotaWeekly}%</span>
            </div>
            <input
              type="range"
              min={0}
              max={100}
              value={quotaWeekly}
              onChange={(e) => setQuotaWeekly(Number(e.target.value))}
            />
          </label>
          <label className="flex flex-col gap-1">
            <span style={{ color: "var(--mote-text-secondary)" }}>下次重置（小时后）</span>
            <MoteInput
              type="number"
              min={1}
              max={168}
              value={resetHours5h}
              onChange={(e) => setResetHours5h(Number(e.target.value) || 5)}
              className="h-7"
            />
          </label>
        </div>
      </div>
    </MoteDialogFrame>
  );
};
