import React, { useEffect, useState } from "react";
import type { AccountProfile, AITargetKind, QuotaDisplayMode } from "@mote/domain";
import { MoteButton, MoteDialogFrame, MoteInput } from "@mote/core-design-system";
import type { AccountFormSubmit } from "./AIHubViewModel";

const TargetPresets: readonly {
  readonly target: AITargetKind;
  readonly label: string;
  readonly provider: string;
  readonly defaultUrl: string;
  readonly defaultModel: string;
  readonly defaultPlan: string;
}[] = [
  { target: "claude", label: "Claude Code", provider: "anthropic", defaultUrl: "https://api.anthropic.com", defaultModel: "claude-sonnet-4-5", defaultPlan: "Pro / Max" },
  { target: "codex", label: "Codex CLI", provider: "openai", defaultUrl: "https://api.openai.com/v1", defaultModel: "gpt-5.3-codex", defaultPlan: "Plus / Pro" },
  { target: "gemini", label: "Gemini CLI", provider: "google", defaultUrl: "", defaultModel: "gemini-2.5-pro", defaultPlan: "AI Ultra / Pro" },
  { target: "antigravity", label: "Antigravity", provider: "google", defaultUrl: "", defaultModel: "gemini-2.5-pro", defaultPlan: "Google One" },
  { target: "opencode", label: "OpenCode", provider: "custom", defaultUrl: "https://openrouter.ai/api/v1", defaultModel: "anthropic/claude-sonnet-4", defaultPlan: "BYOK" },
  { target: "api", label: "纯余额 API 账号", provider: "openrouter", defaultUrl: "https://openrouter.ai/api/v1", defaultModel: "", defaultPlan: "按量余额" },
];

export const AccountEditorDialog: React.FC<{
  readonly open: boolean;
  readonly initial: AccountProfile | null;
  readonly onClose: () => void;
  readonly onSubmit: (form: AccountFormSubmit) => void;
}> = ({ open, initial, onClose, onSubmit }) => {
  const [name, setName] = useState("");
  const [target, setTarget] = useState<AITargetKind>("claude");
  const [provider, setProvider] = useState("anthropic");
  const [planLabel, setPlanLabel] = useState("Pro / Max");
  const [baseUrl, setBaseUrl] = useState("https://api.anthropic.com");
  const [model, setModel] = useState("claude-sonnet-4-5");
  const [apiKey, setApiKey] = useState("");
  const [quotaMode, setQuotaMode] = useState<QuotaDisplayMode>("window");
  const [quota5hPct, setQuota5hPct] = useState(100);
  const [quotaWeeklyPct, setQuotaWeeklyPct] = useState(100);
  const [resetHours, setResetHours] = useState(5);
  const [balanceAmount, setBalanceAmount] = useState(0);
  const [balanceCurrency, setBalanceCurrency] = useState<"USD" | "CNY">("USD");
  const [balanceTotal, setBalanceTotal] = useState(20);

  useEffect(() => {
    if (!open) return;
    if (initial) {
      setName(initial.name);
      setTarget(initial.target);
      setProvider(initial.provider);
      setPlanLabel(initial.planLabel);
      setBaseUrl(initial.baseUrl);
      setModel(initial.model);
      setApiKey("");
      setQuotaMode(initial.quotaMode);
      setQuota5hPct(Math.round(initial.quota5hPct));
      setQuotaWeeklyPct(Math.round(initial.quotaWeeklyPct));
      setResetHours(
        initial.reset5hAt > Date.now()
          ? Math.max(1, Math.round((initial.reset5hAt - Date.now()) / 3600000))
          : 5,
      );
      setBalanceAmount(initial.balanceAmount);
      setBalanceCurrency(initial.balanceCurrency);
      setBalanceTotal(initial.balanceTotal || 20);
    } else {
      setName("");
      setTarget("claude");
      setProvider("anthropic");
      setPlanLabel("Max 5x");
      setBaseUrl("https://api.anthropic.com");
      setModel("claude-sonnet-4-5");
      setApiKey("");
      setQuotaMode("window");
      setQuota5hPct(100);
      setQuotaWeeklyPct(100);
      setResetHours(5);
      setBalanceAmount(0);
      setBalanceCurrency("USD");
      setBalanceTotal(20);
    }
  }, [open, initial]);

  const handleTargetChange = (next: AITargetKind) => {
    setTarget(next);
    const meta = TargetPresets.find((t) => t.target === next);
    if (meta && !initial) {
      setProvider(meta.provider);
      setBaseUrl(meta.defaultUrl);
      setModel(meta.defaultModel);
      setPlanLabel(meta.defaultPlan);
      setQuotaMode(next === "api" ? "balance" : "window");
    }
  };

  const handleSave = () => {
    if (!name.trim()) return;
    const now = Date.now();
    onSubmit({
      id: initial?.id,
      name: name.trim(),
      target,
      provider,
      planLabel: planLabel.trim(),
      baseUrl: baseUrl.trim(),
      model: model.trim(),
      apiKey: apiKey.trim() || undefined,
      quotaMode,
      quota5hPct,
      quotaWeeklyPct,
      reset5hAt: now + resetHours * 3600 * 1000,
      resetWeeklyAt: now + 7 * 24 * 3600 * 1000,
      balanceAmount,
      balanceCurrency,
      balanceTotal,
    });
  };

  return (
    <MoteDialogFrame
      open={open}
      onClose={onClose}
      title={initial ? "编辑 AI 账号档案" : "添加 AI 账号 / 配置方案"}
      subtitle="API Key 使用本机 AES-256-GCM 加密落盘，一键切换直写目标 CLI 配置文件并自动备份。"
      size="md"
      footer={
        <>
          <MoteButton variant="secondary" onClick={onClose}>
            取消
          </MoteButton>
          <MoteButton variant="primary" disabled={!name.trim()} onClick={handleSave}>
            保存档案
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
              placeholder="例如 Claude 主力号 / DeepSeek 余额"
              data-testid="account-name-input"
            />
          </label>

          <label className="flex flex-col gap-1.5">
            <span className="font-medium" style={{ color: "var(--mote-text-secondary)" }}>
              绑定工具目标
            </span>
            <select
              value={target}
              onChange={(e) => handleTargetChange(e.target.value as AITargetKind)}
              className="mote-focus-ring h-9 rounded-[8px] px-2.5 text-[13px]"
              style={{
                backgroundColor: "var(--mote-app-bg)",
                color: "var(--mote-text-primary)",
                border: "1px solid var(--mote-border)",
              }}
            >
              {TargetPresets.map((p) => (
                <option key={p.target} value={p.target}>
                  {p.label}
                </option>
              ))}
            </select>
          </label>
        </div>

        <div className="grid gap-3 sm:grid-cols-3">
          <label className="flex flex-col gap-1.5">
            <span className="font-medium" style={{ color: "var(--mote-text-secondary)" }}>
              厂商标识
            </span>
            <select
              value={provider}
              onChange={(e) => setProvider(e.target.value)}
              className="mote-focus-ring h-9 rounded-[8px] px-2.5 text-[13px]"
              style={{
                backgroundColor: "var(--mote-app-bg)",
                color: "var(--mote-text-primary)",
                border: "1px solid var(--mote-border)",
              }}
            >
              <option value="anthropic">Anthropic (Claude)</option>
              <option value="openai">OpenAI (Codex)</option>
              <option value="google">Google (Gemini)</option>
              <option value="deepseek">DeepSeek (支持查余额)</option>
              <option value="openrouter">OpenRouter (支持查余额)</option>
              <option value="custom">自定义兼容端点</option>
            </select>
          </label>

          <label className="flex flex-col gap-1.5">
            <span className="font-medium" style={{ color: "var(--mote-text-secondary)" }}>
              套餐标签
            </span>
            <MoteInput value={planLabel} onChange={(e) => setPlanLabel(e.target.value)} placeholder="Max 5x / Pro" />
          </label>

          <label className="flex flex-col gap-1.5">
            <span className="font-medium" style={{ color: "var(--mote-text-secondary)" }}>
              额度展示模式
            </span>
            <select
              value={quotaMode}
              onChange={(e) => setQuotaMode(e.target.value as QuotaDisplayMode)}
              className="mote-focus-ring h-9 rounded-[8px] px-2.5 text-[13px]"
              style={{
                backgroundColor: "var(--mote-app-bg)",
                color: "var(--mote-text-primary)",
                border: "1px solid var(--mote-border)",
              }}
            >
              <option value="window">5h + 周窗口双环</option>
              <option value="balance">实时金额余额</option>
              <option value="both">窗口 + 金额双显</option>
            </select>
          </label>
        </div>

        <div className="grid gap-3 sm:grid-cols-2">
          <label className="flex flex-col gap-1.5">
            <span className="font-medium" style={{ color: "var(--mote-text-secondary)" }}>
              端点 Base URL（直连写入配置）
            </span>
            <MoteInput value={baseUrl} onChange={(e) => setBaseUrl(e.target.value)} placeholder="留空使用官方默认" />
          </label>
          <label className="flex flex-col gap-1.5">
            <span className="font-medium" style={{ color: "var(--mote-text-secondary)" }}>
              默认模型名
            </span>
            <MoteInput value={model} onChange={(e) => setModel(e.target.value)} placeholder="claude-sonnet-4-5 / gpt-5.3-codex" />
          </label>
        </div>

        <label className="flex flex-col gap-1.5">
          <span className="font-medium" style={{ color: "var(--mote-text-secondary)" }}>
            API Key {initial ? "（留空保留原加密密钥）" : "（OpenRouter / DeepSeek 等支持自动拉取实时余额）"}
          </span>
          <MoteInput
            type="password"
            value={apiKey}
            onChange={(e) => setApiKey(e.target.value)}
            placeholder={initial?.apiKeyMasked || "sk-..."}
            data-testid="account-apikey-input"
          />
        </label>

        {quotaMode !== "balance" && (
          <div
            className="grid gap-3 rounded-[10px] p-3 sm:grid-cols-3"
            style={{ backgroundColor: "var(--mote-app-bg)", border: "1px solid var(--mote-border)" }}
          >
            <label className="flex flex-col gap-1">
              <div className="flex justify-between">
                <span style={{ color: "var(--mote-text-secondary)" }}>5h 窗口余量</span>
                <span className="font-mono font-semibold">{quota5hPct}%</span>
              </div>
              <input type="range" min={0} max={100} value={quota5hPct} onChange={(e) => setQuota5hPct(Number(e.target.value))} />
            </label>
            <label className="flex flex-col gap-1">
              <div className="flex justify-between">
                <span style={{ color: "var(--mote-text-secondary)" }}>7 天周余量</span>
                <span className="font-mono font-semibold">{quotaWeeklyPct}%</span>
              </div>
              <input type="range" min={0} max={100} value={quotaWeeklyPct} onChange={(e) => setQuotaWeeklyPct(Number(e.target.value))} />
            </label>
            <label className="flex flex-col gap-1">
              <span style={{ color: "var(--mote-text-secondary)" }}>重置倒计时 (小时)</span>
              <MoteInput
                type="number"
                min={1}
                max={168}
                value={resetHours}
                onChange={(e) => setResetHours(Number(e.target.value) || 5)}
                className="h-7"
              />
            </label>
          </div>
        )}

        {quotaMode !== "window" && (
          <div
            className="grid gap-3 rounded-[10px] p-3 sm:grid-cols-3"
            style={{ backgroundColor: "var(--mote-app-bg)", border: "1px solid var(--mote-border)" }}
          >
            <label className="flex flex-col gap-1">
              <span style={{ color: "var(--mote-text-secondary)" }}>当前余额</span>
              <MoteInput
                type="number"
                step="0.01"
                value={balanceAmount}
                onChange={(e) => setBalanceAmount(Number(e.target.value) || 0)}
                className="h-8"
              />
            </label>
            <label className="flex flex-col gap-1">
              <span style={{ color: "var(--mote-text-secondary)" }}>预算上限</span>
              <MoteInput
                type="number"
                step="1"
                value={balanceTotal}
                onChange={(e) => setBalanceTotal(Number(e.target.value) || 20)}
                className="h-8"
              />
            </label>
            <label className="flex flex-col gap-1">
              <span style={{ color: "var(--mote-text-secondary)" }}>币种</span>
              <select
                value={balanceCurrency}
                onChange={(e) => setBalanceCurrency(e.target.value as "USD" | "CNY")}
                className="h-8 rounded-[8px] px-2 text-xs"
                style={{
                  backgroundColor: "var(--mote-surface)",
                  color: "var(--mote-text-primary)",
                  border: "1px solid var(--mote-border)",
                }}
              >
                <option value="USD">USD ($)</option>
                <option value="CNY">CNY (¥)</option>
              </select>
            </label>
          </div>
        )}
      </div>
    </MoteDialogFrame>
  );
};
