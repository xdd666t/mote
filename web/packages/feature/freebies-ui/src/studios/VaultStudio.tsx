import React, { useEffect, useMemo, useState } from "react";
import {
  Activity,
  Copy,
  Edit3,
  ExternalLink,
  Loader2,
  MoreHorizontal,
  RefreshCw,
  SlidersHorizontal,
  Sparkles,
  Trash2,
  X,
} from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import {
  MoteBadge,
  MoteButton,
  MoteCard,
  MoteDialogFrame,
  MoteDropdownMenu,
  MoteDropdownMenuContent,
  MoteDropdownMenuItem,
  MoteDropdownMenuSeparator,
  MoteDropdownMenuTrigger,
  MoteInput,
  MoteSelect,
  MoteToolbar,
} from "@mote/core-design-system";
import { FreebiesStoreContext } from "../store/freebiesStore";
import {
  formatDeadlineCountdown,
  formatShortTime,
  type OfferItem,
  type VaultKeyView,
  type VaultProviderHint,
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
  const env = useAppEnvironment();
  const snapshot = FreebiesStoreContext.useSelector((s) => s.snapshot);
  const runningBatch = FreebiesStoreContext.useSelector((s) => s.runningBatch);
  const importingKey = FreebiesStoreContext.useSelector((s) => s.importingKey);
  const syncingTaskKeys = FreebiesStoreContext.useSelector((s) => s.syncingTaskKeys);
  const busyKeyIds = FreebiesStoreContext.useSelector((s) => s.busyKeyIds);
  const upsertVaultKey = FreebiesStoreContext.useSelector((s) => s.upsertVaultKey);
  const smartImportVaultKey = FreebiesStoreContext.useSelector((s) => s.smartImportVaultKey);
  const syncVaultKeysFromTasks = FreebiesStoreContext.useSelector((s) => s.syncVaultKeysFromTasks);
  const deleteVaultKey = FreebiesStoreContext.useSelector((s) => s.deleteVaultKey);
  const probeVaultKey = FreebiesStoreContext.useSelector((s) => s.probeVaultKey);
  const probeAllVaultKeys = FreebiesStoreContext.useSelector((s) => s.probeAllVaultKeys);
  const copyVaultSnippet = FreebiesStoreContext.useSelector((s) => s.copyVaultSnippet);

  // 零表单单框智能粘贴态
  const [pasteInput, setPasteInput] = useState("");
  const [pendingBaseUrlPick, setPendingBaseUrlPick] = useState<{
    raw: string;
    keyMask: string;
    providers: readonly VaultProviderHint[];
  } | null>(null);
  const [customBaseUrl, setCustomBaseUrl] = useState("");

  // 来自「全网羊毛雷达」的一步领 Key 引导条（非大表单）
  const [offerAssist, setOfferAssist] = useState<OfferItem | null>(null);
  const [offerKeyInput, setOfferKeyInput] = useState("");

  // 低频完整编辑弹窗（仅从卡片 ··· 或顶栏 ··· 手动进入）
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
    setOfferAssist(initialOffer);
    setOfferKeyInput("");
    onConsumeInitialOffer();
  }, [initialOffer, onConsumeInitialOffer]);

  // 统计「自动签到工坊」里已登录的 NewAPI/OneAPI 公益站数量，用于条件显隐一键同步横条
  const syncableRelayTaskCount = useMemo(() => {
    const relayTaskIds = new Set<string>();
    for (const t of snapshot?.tasks ?? []) {
      const urlLow = (t.httpConfig?.url ?? "").toLowerCase();
      if (
        t.templateId === "tpl_newapi_standard" ||
        urlLow.includes("/api/user/checkin") ||
        urlLow.includes("/api/user/sign")
      ) {
        relayTaskIds.add(t.id);
      }
    }
    const readyTasks = new Set<string>();
    for (const a of snapshot?.accounts ?? []) {
      if (relayTaskIds.has(a.taskId) && a.hasCredentials) {
        readyTasks.add(a.taskId);
      }
    }
    return readyTasks.size;
  }, [snapshot?.tasks, snapshot?.accounts]);

  const keys = snapshot?.vaultKeys ?? [];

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

  const handleSmartImport = async () => {
    const raw = pasteInput.trim();
    if (!raw || importingKey) return;
    const res = await smartImportVaultKey({ raw });
    if (!res) return;
    if (res.status === "saved") {
      setPasteInput("");
      setPendingBaseUrlPick(null);
      setCustomBaseUrl("");
      return;
    }
    if (res.status === "needs_base_url") {
      setPendingBaseUrlPick({
        raw,
        keyMask: res.detectedKeyMask || "sk-••••",
        providers: res.suggestedProviders ?? [],
      });
    }
  };

  const handleCompleteWithProvider = async (hint: VaultProviderHint) => {
    if (!pendingBaseUrlPick) return;
    const res = await smartImportVaultKey({
      raw: pendingBaseUrlPick.raw,
      overrideBaseUrl: hint.baseUrl,
      overrideName: hint.name,
      overrideProvider: hint.name,
      overrideApiStyle: hint.apiStyle,
    });
    if (res?.status === "saved") {
      setPasteInput("");
      setPendingBaseUrlPick(null);
      setCustomBaseUrl("");
    }
  };

  const handleCompleteWithCustomUrl = async () => {
    if (!pendingBaseUrlPick || !customBaseUrl.trim()) return;
    const res = await smartImportVaultKey({
      raw: pendingBaseUrlPick.raw,
      overrideBaseUrl: customBaseUrl.trim(),
    });
    if (res?.status === "saved") {
      setPasteInput("");
      setPendingBaseUrlPick(null);
      setCustomBaseUrl("");
    }
  };

  const handleCompleteOfferKey = async () => {
    if (!offerAssist || !offerKeyInput.trim()) return;
    let fallbackBase = "";
    try {
      if (offerAssist.claimUrl.startsWith("http")) {
        fallbackBase = new URL(offerAssist.claimUrl).origin + "/v1";
      }
    } catch {
      fallbackBase = "";
    }
    const res = await smartImportVaultKey({
      raw: offerKeyInput.trim(),
      overrideBaseUrl: fallbackBase || undefined,
      overrideName: offerAssist.title,
      overrideProvider: offerAssist.provider,
      linkedOfferId: offerAssist.id,
      dailyLimitText: offerAssist.valueText,
      expiresAt: offerAssist.deadlineAt || 0,
      notes: offerAssist.howToClaim,
    });
    if (res?.status === "saved") {
      setOfferAssist(null);
      setOfferKeyInput("");
    } else if (res?.status === "needs_base_url") {
      setOfferAssist(null);
      setPendingBaseUrlPick({
        raw: offerKeyInput.trim(),
        keyMask: res.detectedKeyMask || "sk-••••",
        providers: res.suggestedProviders ?? [],
      });
    }
  };

  const openManualCreate = () => {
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
    setModelsText((k.freeModels ?? []).join(", "));
    setDailyLimitText(k.dailyLimitText || "");
    setExpiresDate(
      k.expiresAt && Number.isFinite(k.expiresAt)
        ? new Date(k.expiresAt).toISOString().slice(0, 10)
        : "",
    );
    setProxyId(k.proxyId || "");
    setProbeUrl(k.probeUrl || "");
    setNotes(k.notes || "");
    setDialogOpen(true);
  };

  const handleSaveDialog = async () => {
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

  return (
    <div className="flex flex-col gap-3.5 p-4" data-testid="freebies-vault-studio">
      {/* 零表单单框智能收纳栏 */}
      <MoteToolbar>
        <div className="flex min-w-0 flex-1 items-center gap-2">
          <MoteInput
            data-testid="freebies-smart-key-input"
            value={pasteInput}
            onChange={(e) => setPasteInput(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter") {
                e.preventDefault();
                void handleSmartImport();
              }
            }}
            placeholder="直接粘贴 API Key、.env 配置或 curl，自动识别平台、模型与余额..."
            className="h-8 flex-1 text-xs"
          />
          <MoteButton
            data-testid="freebies-smart-key-submit"
            size="sm"
            variant="primary"
            disabled={importingKey || !pasteInput.trim()}
            icon={
              importingKey ? (
                <Loader2 size={13} className="animate-spin" />
              ) : (
                <Sparkles size={13} />
              )
            }
            onClick={() => void handleSmartImport()}
          >
            {importingKey ? "识别探活中..." : "智能收纳"}
          </MoteButton>
        </div>
        <div className="flex shrink-0 items-center gap-1.5">
          {keys.length > 0 && (
            <MoteButton
              size="sm"
              variant="secondary"
              disabled={runningBatch}
              icon={<Activity size={13} />}
              onClick={() => void probeAllVaultKeys()}
            >
              全部探活
            </MoteButton>
          )}
          <MoteDropdownMenu>
            <MoteDropdownMenuTrigger asChild>
              <MoteButton size="sm" variant="secondary" aria-label="更多操作">
                <MoreHorizontal size={14} />
              </MoteButton>
            </MoteDropdownMenuTrigger>
            <MoteDropdownMenuContent align="end">
              <MoteDropdownMenuItem onSelect={() => void syncVaultKeysFromTasks()}>
                <span className="inline-flex items-center gap-1.5">
                  <RefreshCw size={12} /> 从已登录公益站一键同步 Key
                </span>
              </MoteDropdownMenuItem>
              <MoteDropdownMenuSeparator />
              <MoteDropdownMenuItem onSelect={openManualCreate}>
                <span className="inline-flex items-center gap-1.5">
                  <SlidersHorizontal size={12} /> 高级手动填写表单
                </span>
              </MoteDropdownMenuItem>
            </MoteDropdownMenuContent>
          </MoteDropdownMenu>
        </div>
      </MoteToolbar>

      {/* 条件显隐：已登录公益站自动拉取 API Key 提示条（无公益站时 0px 隐藏） */}
      {syncableRelayTaskCount > 0 && (
        <MoteCard
          className="flex flex-wrap items-center justify-between gap-2 px-3.5 py-2.5"
          style={{ backgroundColor: "var(--mote-surface-subtle)" }}
        >
          <span className="text-xs" style={{ color: "var(--mote-text-secondary)" }}>
            检测到 <strong style={{ color: "var(--mote-text-primary)" }}>{syncableRelayTaskCount}</strong> 个已登录的公益站，可直接自动拉取里面的 API Key 进保险箱
          </span>
          <MoteButton
            size="sm"
            variant="soft"
            disabled={syncingTaskKeys}
            icon={<RefreshCw size={12} className={syncingTaskKeys ? "animate-spin" : ""} />}
            onClick={() => void syncVaultKeysFromTasks()}
          >
            {syncingTaskKeys ? "正在同步..." : "一键同步 Key"}
          </MoteButton>
        </MoteCard>
      )}

      {/* 条件显隐：来自「全网羊毛雷达」的一步领 Key 引导条 */}
      {offerAssist && (
        <MoteCard
          data-testid="freebies-offer-key-assist"
          className="flex flex-col gap-2.5 p-3.5"
          style={{
            backgroundColor: "var(--mote-accent-soft)",
            borderColor: "var(--mote-accent)",
          }}
        >
          <div className="flex items-start justify-between gap-2">
            <div className="min-w-0 flex-1">
              <div className="text-xs font-semibold">
                一步领并存 Key · {offerAssist.title}
              </div>
              <div className="mt-0.5 text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
                已预设好厂商与额度信息，点右侧打开官网复制 Key 后粘到下方回车即可自动加密探活
              </div>
            </div>
            <div className="flex shrink-0 items-center gap-1.5">
              {offerAssist.claimUrl && (
                <MoteButton
                  size="sm"
                  variant="secondary"
                  icon={<ExternalLink size={12} />}
                  onClick={() => void env.backend.call("host.openExternal", { url: offerAssist.claimUrl })}
                >
                  打开官网领 Key
                </MoteButton>
              )}
              <MoteButton
                size="sm"
                variant="ghost"
                className="px-1.5"
                aria-label="关闭引导"
                onClick={() => setOfferAssist(null)}
              >
                <X size={13} />
              </MoteButton>
            </div>
          </div>
          <div className="flex items-center gap-2">
            <MoteInput
              value={offerKeyInput}
              onChange={(e) => setOfferKeyInput(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter") {
                  e.preventDefault();
                  void handleCompleteOfferKey();
                }
              }}
              placeholder="在此粘贴刚复制的 API Key，按回车自动入库探活..."
              className="h-8 flex-1 text-xs"
            />
            <MoteButton
              size="sm"
              variant="primary"
              disabled={importingKey || !offerKeyInput.trim()}
              onClick={() => void handleCompleteOfferKey()}
            >
              保存并探活
            </MoteButton>
          </div>
        </MoteCard>
      )}

      {/* 条件显隐：仅当贴入通用 sk- 且没带网址时，就地一步补选所属平台（绝不弹 12 字段表单） */}
      {pendingBaseUrlPick && (
        <MoteCard
          data-testid="freebies-provider-pick-strip"
          className="flex flex-col gap-2.5 p-3.5"
          style={{
            backgroundColor: "var(--mote-warning-soft)",
            borderColor: "var(--mote-warning)",
          }}
        >
          <div className="flex items-center justify-between gap-2">
            <span className="text-xs font-semibold">
              已识别到 Key ({pendingBaseUrlPick.keyMask})，请点一下它所属的平台或贴入网站地址：
            </span>
            <MoteButton
              size="sm"
              variant="ghost"
              className="px-1.5"
              aria-label="取消补充平台"
              onClick={() => setPendingBaseUrlPick(null)}
            >
              <X size={13} />
            </MoteButton>
          </div>
          <div className="flex flex-wrap gap-1.5">
            {pendingBaseUrlPick.providers.map((hint) => (
              <MoteButton
                key={hint.id}
                size="sm"
                variant="secondary"
                disabled={importingKey}
                onClick={() => void handleCompleteWithProvider(hint)}
              >
                {hint.name}
              </MoteButton>
            ))}
          </div>
          <div className="flex items-center gap-2">
            <MoteInput
              value={customBaseUrl}
              onChange={(e) => setCustomBaseUrl(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter") {
                  e.preventDefault();
                  void handleCompleteWithCustomUrl();
                }
              }}
              placeholder="若是自建/公益中转站，直接粘贴网址（如 https://relay.example.com）按回车..."
              className="h-8 flex-1 text-xs"
            />
            <MoteButton
              size="sm"
              variant="primary"
              disabled={importingKey || !customBaseUrl.trim()}
              onClick={() => void handleCompleteWithCustomUrl()}
            >
              完成收纳
            </MoteButton>
          </div>
        </MoteCard>
      )}

      {/* 保险箱列表或极简空态 */}
      {keys.length === 0 ? (
        <MoteCard className="flex flex-col items-center justify-center gap-2 py-12 text-center">
          <div className="text-sm font-medium">粘贴任意免费 API Key 即可一键加密收纳</div>
          <p className="max-w-md text-xs" style={{ color: "var(--mote-text-secondary)" }}>
            支持直接粘贴 OpenRouter / Gemini / Groq / 硅基流动 / 阿里云百炼 / 公益站的 Key、.env 或 curl，自动识别厂商、拉取可用免费模型与余额，全程 DPAPI 加密。
          </p>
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
            const sb = STATUS_BADGE[k.status] ?? STATUS_BADGE.unknown;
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
                    {(k.lastModelsCount ?? 0) > 0 && <span>可用模型 {k.lastModelsCount} 个</span>}
                    {(k.lastLatencyMs ?? 0) > 0 && <span className="font-mono">{k.lastLatencyMs}ms</span>}
                    {k.dailyLimitText && <span>{k.dailyLimitText}</span>}
                  </div>

                  {(k.freeModels ?? []).length > 0 && (
                    <div className="mt-2 flex flex-wrap gap-1">
                      {(k.freeModels ?? []).slice(0, 5).map((m) => (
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
                    <MoteDropdownMenu>
                      <MoteDropdownMenuTrigger asChild>
                        <MoteButton size="sm" variant="ghost" className="h-7 px-1.5" aria-label="更多操作">
                          <MoreHorizontal size={13} />
                        </MoteButton>
                      </MoteDropdownMenuTrigger>
                      <MoteDropdownMenuContent align="end">
                        <MoteDropdownMenuItem onSelect={() => openEdit(k)}>
                          <span className="inline-flex items-center gap-1.5">
                            <Edit3 size={12} /> 编辑详情
                          </span>
                        </MoteDropdownMenuItem>
                        <MoteDropdownMenuSeparator />
                        <MoteDropdownMenuItem danger onSelect={() => void deleteVaultKey(k.id)}>
                          <span className="inline-flex items-center gap-1.5">
                            <Trash2 size={12} /> 删除条目
                          </span>
                        </MoteDropdownMenuItem>
                      </MoteDropdownMenuContent>
                    </MoteDropdownMenu>
                  </div>
                </div>
              </MoteCard>
            );
          })}
        </div>
      )}

      {/* 低频高级详情编辑弹窗（仅从 ··· 进入） */}
      <MoteDialogFrame
        open={dialogOpen}
        onClose={() => setDialogOpen(false)}
        title={editingId ? "编辑 API Key 详情" : "高级手动收纳 API Key"}
        subtitle="API Key 经 Windows DPAPI + AES-256-GCM 密文落盘"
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
              onClick={() => void handleSaveDialog()}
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
          <MoteInput value={modelsText} onChange={(e) => setModelsText(e.target.value)} placeholder="可用免费模型（留空则探活时自动填充）" />
          <div className="grid grid-cols-2 gap-2">
            <MoteInput value={dailyLimitText} onChange={(e) => setDailyLimitText(e.target.value)} placeholder="限额说明（如 每日 50 次）" />
            <MoteInput type="date" value={expiresDate} onChange={(e) => setExpiresDate(e.target.value)} />
          </div>
          <div className="grid grid-cols-2 gap-2">
            <MoteSelect value={proxyId} onValueChange={setProxyId} options={proxyOptions} />
            <MoteInput value={probeUrl} onChange={(e) => setProbeUrl(e.target.value)} placeholder="可选自定义探活 URL" />
          </div>
          <MoteInput value={notes} onChange={(e) => setNotes(e.target.value)} placeholder="备注" />
        </div>
      </MoteDialogFrame>
    </div>
  );
};
