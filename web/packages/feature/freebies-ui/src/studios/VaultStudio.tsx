import React, { useEffect, useMemo, useState } from "react";
import {
  Activity,
  Copy,
  Edit3,
  Plus,
  RefreshCw,
  Trash2,
  X,
} from "lucide-react";
import { useTraceState } from "@mote/app-desktop-ipc";
import {
  MoteBadge,
  MoteButton,
  MoteCard,
  MoteDialogFrame,
  MoteDropdownMenu,
  MoteDropdownMenuContent,
  MoteDropdownMenuItem,
  MoteDropdownMenuTrigger,
  MoteInput,
  MoteSelect,
  MoteToolbar,
} from "@mote/core-design-system";
import { FreebiesTraceKeys } from "../generated/traceKeys";
import { FreebiesStoreContext } from "../store/freebiesStore";
import {
  formatDeadlineCountdown,
  formatShortTime,
  type OfferItem,
  type VaultKeyView,
} from "../types";

export interface VaultStudioProps {
  readonly initialOffer: OfferItem | null;
  readonly onConsumeInitialOffer: () => void;
}

const STATUS_BADGE: Record<
  VaultKeyView["status"],
  { label: string; tone: "neutral" | "success" | "warning" | "danger" }
> = {
  unknown: { label: "未探活", tone: "neutral" },
  healthy: { label: "可用", tone: "success" },
  expiring: { label: "即将到期", tone: "warning" },
  expired: { label: "已过期", tone: "danger" },
  error: { label: "异常", tone: "danger" },
};

export const VaultStudio: React.FC<VaultStudioProps> = ({
  initialOffer,
  onConsumeInitialOffer,
}) => {
  const snapshot = FreebiesStoreContext.useSelector((s) => s.snapshot);
  const runningBatch = FreebiesStoreContext.useSelector((s) => s.runningBatch);
  const busyKeyIds = FreebiesStoreContext.useSelector((s) => s.busyKeyIds);
  const upsertVaultKey = FreebiesStoreContext.useSelector((s) => s.upsertVaultKey);
  const deleteVaultKey = FreebiesStoreContext.useSelector((s) => s.deleteVaultKey);
  const probeVaultKey = FreebiesStoreContext.useSelector((s) => s.probeVaultKey);
  const probeAllVaultKeys = FreebiesStoreContext.useSelector((s) => s.probeAllVaultKeys);
  const copyVaultSnippet = FreebiesStoreContext.useSelector((s) => s.copyVaultSnippet);

  const [query, setQuery] = useTraceState<string>(FreebiesTraceKeys.freebiesVaultQuery, (v) => v);
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editingId, setEditingId] = useState("");
  const [name, setName] = useState("");
  const [provider, setProvider] = useState("");
  const [apiStyle, setApiStyle] = useState<"openai" | "anthropic" | "gemini" | "custom">("openai");
  const [baseUrl, setBaseUrl] = useState("");
  const [apiKey, setApiKey] = useState("");
  const [modelsText, setModelsText] = useState("");
  const [dailyLimitText, setDailyLimitText] = useState("");
  const [expiresDate, setExpiresDate] = useState("");
  const [proxyId, setProxyId] = useState("");
  const [probeUrl, setProbeUrl] = useState("");
  const [notes, setNotes] = useState("");

  useEffect(() => {
    if (!initialOffer) return;
    setEditingId("");
    setName(initialOffer.title);
    setProvider(initialOffer.provider);
    setApiStyle("openai");
    setBaseUrl(initialOffer.claimUrl.startsWith("http") ? new URL(initialOffer.claimUrl).origin + "/v1" : "");
    setApiKey("");
    setModelsText(initialOffer.usableModels.split(/[，,、；;]/)[0]?.trim() || "");
    setDailyLimitText(initialOffer.valueText);
    setExpiresDate(
      initialOffer.deadlineAt ? new Date(initialOffer.deadlineAt).toISOString().slice(0, 10) : "",
    );
    setProxyId("");
    setProbeUrl("");
    setNotes(initialOffer.howToClaim);
    setDialogOpen(true);
    onConsumeInitialOffer();
  }, [initialOffer, onConsumeInitialOffer]);

  const openCreate = () => {
    setEditingId("");
    setName("");
    setProvider("");
    setApiStyle("openai");
    setBaseUrl("");
    setApiKey("");
    setModelsText("");
    setDailyLimitText("");
    setExpiresDate("");
    setProxyId("");
    setProbeUrl("");
    setNotes("");
    setDialogOpen(true);
  };

  const openEdit = (k: VaultKeyView) => {
    setEditingId(k.id);
    setName(k.name);
    setProvider(k.provider);
    setApiStyle(k.apiStyle);
    setBaseUrl(k.baseUrl);
    setApiKey("");
    setModelsText(k.freeModels.join(", "));
    setDailyLimitText(k.dailyLimitText || "");
    setExpiresDate(k.expiresAt ? new Date(k.expiresAt).toISOString().slice(0, 10) : "");
    setProxyId(k.proxyId || "");
    setProbeUrl(k.probeUrl || "");
    setNotes(k.notes || "");
    setDialogOpen(true);
  };

  const handleSave = async () => {
    const expiresAt = expiresDate ? new Date(`${expiresDate}T23:59:59+08:00`).getTime() : 0;
    const freeModels = modelsText
      .split(/[,，\n]/)
      .map((s) => s.trim())
      .filter(Boolean);
    const ok = await upsertVaultKey({
      id: editingId || undefined,
      name: name.trim(),
      provider: provider.trim(),
      apiStyle,
      baseUrl: baseUrl.trim(),
      apiKey: apiKey.trim() || undefined,
      freeModels,
      dailyLimitText: dailyLimitText.trim(),
      expiresAt: Number.isFinite(expiresAt) ? expiresAt : 0,
      proxyId,
      probeUrl: probeUrl.trim(),
      notes: notes.trim(),
    });
    if (ok) setDialogOpen(false);
  };

  const keys = useMemo(() => {
    const all = snapshot?.vaultKeys ?? [];
    const q = query.trim().toLowerCase();
    if (!q) return all;
    return all.filter((k) =>
      `${k.name} ${k.provider} ${k.baseUrl} ${k.freeModels.join(" ")} ${k.notes ?? ""}`
        .toLowerCase()
        .includes(q),
    );
  }, [snapshot?.vaultKeys, query]);

  const proxyOptions = useMemo(
    () => [
      { value: "", label: "跟随系统代理" },
      { value: "direct", label: "强制直连" },
      ...(snapshot?.proxies ?? []).map((p) => ({
        value: p.id,
        label: `${p.name} (${p.scheme}://${p.host}:${p.port})`,
      })),
    ],
    [snapshot?.proxies],
  );

  return (
    <div className="flex flex-col gap-3.5 p-4" data-testid="freebies-vault-studio">
      <MoteToolbar>
        <div className="relative min-w-[200px] max-w-[340px] flex-1">
          <MoteInput
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="搜索厂商、Base URL 或免费模型..."
            className="h-8 pr-7 text-xs"
          />
          {query && (
            <button
              type="button"
              onClick={() => setQuery("")}
              className="absolute right-2 top-1/2 -translate-y-1/2 cursor-pointer"
              style={{ color: "var(--mote-text-tertiary)" }}
            >
              <X size={13} />
            </button>
          )}
        </div>
        <div className="flex items-center gap-1.5">
          <MoteButton
            size="sm"
            variant="secondary"
            disabled={runningBatch || keys.length === 0}
            icon={<Activity size={13} />}
            onClick={() => void probeAllVaultKeys()}
          >
            全部探活
          </MoteButton>
          <MoteButton size="sm" variant="primary" icon={<Plus size={13} />} onClick={openCreate}>
            收纳 API Key
          </MoteButton>
        </div>
      </MoteToolbar>

      {keys.length === 0 ? (
        <MoteCard className="flex flex-col items-center justify-center gap-2.5 py-14 text-center">
          <div className="text-sm font-medium">免费 API Key 保险箱为空</div>
          <p className="max-w-md text-xs" style={{ color: "var(--mote-text-secondary)" }}>
            将你在 OpenRouter、Cloudflare、硅基流动、阿里云百炼、七牛云或公益站领到的免费 API Key 集中 DPAPI 加密收纳，随时探活余额与模型可用性
          </p>
          <MoteButton size="sm" variant="primary" icon={<Plus size={13} />} onClick={openCreate}>
            收纳首个免费 Key
          </MoteButton>
        </MoteCard>
      ) : (
        <div
          style={{
            display: "grid",
            gridTemplateColumns: "repeat(auto-fill, minmax(320px, 1fr))",
            gap: "12px",
          }}
        >
          {keys.map((k) => {
            const sb = STATUS_BADGE[k.status];
            const busy = Boolean(busyKeyIds[k.id]);
            const expText = formatDeadlineCountdown(k.expiresAt);
            return (
              <MoteCard key={k.id} className="flex flex-col justify-between p-3.5">
                <div>
                  <div className="flex items-start justify-between gap-2">
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className="truncate text-[13px] font-semibold">{k.name}</span>
                        <MoteBadge tone={sb.tone} dot>
                          {sb.label}
                        </MoteBadge>
                        {expText && <MoteBadge tone={k.expiringSoon ? "warning" : "neutral"}>{expText}</MoteBadge>}
                      </div>
                      <div className="mt-1 truncate font-mono text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                        {k.baseUrl}
                      </div>
                    </div>
                    <span className="shrink-0 font-mono text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
                      {k.keyMask || "无 Key"}
                    </span>
                  </div>

                  <div className="mt-2.5 flex flex-wrap items-center gap-2 text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
                    {k.lastBalanceText && <MoteBadge tone="accent">{k.lastBalanceText}</MoteBadge>}
                    {(k.lastModelsCount ?? 0) > 0 && <span>探测模型 {k.lastModelsCount} 个</span>}
                    {(k.lastLatencyMs ?? 0) > 0 && <span className="font-mono">{k.lastLatencyMs}ms</span>}
                    {k.dailyLimitText && <span>{k.dailyLimitText}</span>}
                  </div>

                  {k.freeModels.length > 0 && (
                    <div className="mt-2 flex flex-wrap gap-1">
                      {k.freeModels.slice(0, 5).map((m) => (
                        <span
                          key={m}
                          className="rounded px-1.5 py-0.5 font-mono text-[10px]"
                          style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-secondary)" }}
                        >
                          {m}
                        </span>
                      ))}
                    </div>
                  )}

                  {k.lastError && (
                    <div className="mt-2 truncate text-[11px]" style={{ color: "var(--mote-danger)" }}>
                      {k.lastError}
                    </div>
                  )}
                </div>

                <div
                  className="mt-3 flex items-center justify-between gap-2 border-t pt-2.5"
                  style={{ borderColor: "var(--mote-border)" }}
                >
                  <span className="text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                    探活：{formatShortTime(k.lastProbeAt)}
                  </span>
                  <div className="flex items-center gap-1">
                    <MoteButton
                      size="sm"
                      variant="ghost"
                      className="h-7 px-2 text-[11px]"
                      disabled={busy}
                      icon={<RefreshCw size={12} className={busy ? "animate-spin" : ""} />}
                      onClick={() => void probeVaultKey(k.id)}
                    >
                      探活
                    </MoteButton>
                    <MoteDropdownMenu>
                      <MoteDropdownMenuTrigger asChild>
                        <MoteButton size="sm" variant="soft" className="h-7 px-2 text-[11px]" icon={<Copy size={12} />}>
                          复制接入
                        </MoteButton>
                      </MoteDropdownMenuTrigger>
                      <MoteDropdownMenuContent align="end">
                        <MoteDropdownMenuItem onSelect={() => void copyVaultSnippet(k.id, "env")}>
                          复制 .env 环境变量
                        </MoteDropdownMenuItem>
                        <MoteDropdownMenuItem onSelect={() => void copyVaultSnippet(k.id, "claude_code")}>
                          复制 Claude Code 配置
                        </MoteDropdownMenuItem>
                        <MoteDropdownMenuItem onSelect={() => void copyVaultSnippet(k.id, "curl")}>
                          复制 curl 连通测试命令
                        </MoteDropdownMenuItem>
                        <MoteDropdownMenuItem onSelect={() => void copyVaultSnippet(k.id, "raw_key")}>
                          仅复制明文 API Key
                        </MoteDropdownMenuItem>
                      </MoteDropdownMenuContent>
                    </MoteDropdownMenu>
                    <MoteButton size="sm" variant="ghost" className="h-7 px-1.5" onClick={() => openEdit(k)}>
                      <Edit3 size={12} />
                    </MoteButton>
                    <MoteButton
                      size="sm"
                      variant="ghost"
                      className="h-7 px-1.5"
                      style={{ color: "var(--mote-danger)" }}
                      onClick={() => void deleteVaultKey(k.id)}
                    >
                      <Trash2 size={12} />
                    </MoteButton>
                  </div>
                </div>
              </MoteCard>
            );
          })}
        </div>
      )}

      <MoteDialogFrame
        open={dialogOpen}
        onClose={() => setDialogOpen(false)}
        title={editingId ? "编辑免费 API Key" : "收纳免费 API Key"}
        subtitle="API Key 经 Windows DPAPI + AES-256-GCM 密文落盘，界面列表仅显示脱敏掩码"
        size="md"
        footer={
          <>
            <MoteButton size="sm" variant="secondary" onClick={() => setDialogOpen(false)}>
              取消
            </MoteButton>
            <MoteButton
              size="sm"
              variant="primary"
              disabled={!name.trim() || !baseUrl.trim()}
              onClick={() => void handleSave()}
            >
              加密保存
            </MoteButton>
          </>
        }
      >
        <div className="flex flex-col gap-2.5 text-xs">
          <div className="grid grid-cols-2 gap-2">
            <MoteInput value={name} onChange={(e) => setName(e.target.value)} placeholder="名称（如 OpenRouter 免费档）" />
            <MoteInput value={provider} onChange={(e) => setProvider(e.target.value)} placeholder="厂商 / 平台名" />
          </div>
          <div className="grid grid-cols-3 gap-2">
            <MoteSelect
              value={apiStyle}
              onValueChange={(v) => setApiStyle(v as "openai" | "anthropic" | "gemini" | "custom")}
              options={[
                { value: "openai", label: "OpenAI 兼容" },
                { value: "anthropic", label: "Anthropic" },
                { value: "gemini", label: "Gemini" },
                { value: "custom", label: "自定义" },
              ]}
            />
            <div className="col-span-2">
              <MoteInput value={baseUrl} onChange={(e) => setBaseUrl(e.target.value)} placeholder="Base URL（如 https://openrouter.ai/api/v1）" />
            </div>
          </div>
          <MoteInput
            type="password"
            value={apiKey}
            onChange={(e) => setApiKey(e.target.value)}
            placeholder={editingId ? "留空保持既有密文 Key 不变，输入新值则覆盖" : "输入 API Key（自动 DPAPI 加密）"}
          />
          <MoteInput value={modelsText} onChange={(e) => setModelsText(e.target.value)} placeholder="可用免费模型（逗号分隔，如 deepseek-v4:free, qwen-free）" />
          <div className="grid grid-cols-2 gap-2">
            <MoteInput value={dailyLimitText} onChange={(e) => setDailyLimitText(e.target.value)} placeholder="限额说明（如 每日 50 次 / 100 万 Token）" />
            <MoteInput type="date" value={expiresDate} onChange={(e) => setExpiresDate(e.target.value)} />
          </div>
          <div className="grid grid-cols-2 gap-2">
            <MoteSelect value={proxyId} onValueChange={setProxyId} options={proxyOptions} />
            <MoteInput value={probeUrl} onChange={(e) => setProbeUrl(e.target.value)} placeholder="可选自定义探活 URL（默认 /v1/models）" />
          </div>
          <MoteInput value={notes} onChange={(e) => setNotes(e.target.value)} placeholder="备注" />
        </div>
      </MoteDialogFrame>
    </div>
  );
};
