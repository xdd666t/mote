import React, { useEffect, useRef, useState } from "react";
import {
  AlertTriangle,
  CheckCircle2,
  Copy,
  ExternalLink,
  FileArchive,
  FolderInput,
  Globe,
  KeyRound,
  Loader2,
  Lock,
  Upload,
  XCircle,
} from "lucide-react";
import type {
  AIPlatformId,
  ImportCommitResult,
  ImportPreviewResult,
  ImportTokensExtraOptions,
  OAuthSessionView,
  PlatformClientStatus,
  QoderChannel,
  StartOAuthExtraOptions,
  TraeVariant,
} from "../types";
import { MoteBadge, MoteButton, MoteDialogFrame, MoteInput, MoteSegmentedTabs } from "@mote/core-design-system";
import type { ImportWizardTab } from "../AIHubState";
import type { CommitImportParams, PreviewImportParams } from "../AIHubTransferActions";
import type { CodexAPIKeyForm } from "../AIHubViewModel";
import { PlatformList, PlatformLogoIcon, PlatformMetaMap } from "../platformMeta";
import {
  KiroOAuthConfig,
  LocalPlatformDescription,
  PlatformShortHint,
  QoderChannelPicker,
  TokenPlatformPlaceholder,
  TraeVariantPicker,
  type KiroOAuthMode,
} from "./ImportPlatformExtras";

function makePlatformBoolMap(defaultVal: boolean): Record<AIPlatformId, boolean> {
  return {
    codex: defaultVal,
    antigravity: defaultVal,
    workbuddy: defaultVal,
    trae: defaultVal,
    qoder: defaultVal,
    kiro: defaultVal,
    cursor: defaultVal,
  };
}

export interface ImportWizardDialogProps {
  readonly open: boolean;
  readonly initialPlatform: AIPlatformId;
  readonly initialTab: ImportWizardTab;
  readonly clients: readonly PlatformClientStatus[];
  readonly oauthSession?: OAuthSessionView;
  readonly importingPlatform: AIPlatformId | null;
  readonly onClose: () => void;
  readonly onPickImportFiles: () => Promise<string[]>;
  readonly onPreviewImport: (params: PreviewImportParams) => Promise<ImportPreviewResult>;
  readonly onCommitImport: (params: CommitImportParams) => Promise<ImportCommitResult>;
  readonly onImportLocal: (platform: AIPlatformId, target?: string) => Promise<boolean>;
  readonly onImportTokens: (platform: AIPlatformId, raw: string, opts?: ImportTokensExtraOptions) => Promise<boolean>;
  readonly onStartOAuth: (
    platform: AIPlatformId,
    mode: "browser" | "device",
    opts?: StartOAuthExtraOptions,
  ) => Promise<OAuthSessionView | null>;
  readonly onSubmitOAuthCallback: (platform: AIPlatformId, loginId: string, callbackUrl: string) => Promise<boolean>;
  readonly onCancelOAuth: (loginId: string) => Promise<void>;
  readonly onSaveCodexApiKey: (form: CodexAPIKeyForm) => Promise<boolean>;
  readonly onOpenExternal: (url: string) => void;
  readonly onCopyText: (text: string, label?: string) => void;
}

async function fileToBase64(file: File): Promise<string> {
  const buf = await file.arrayBuffer();
  const bytes = new Uint8Array(buf);
  let bin = "";
  const chunk = 0x8000;
  for (let i = 0; i < bytes.length; i += chunk) {
    bin += String.fromCharCode(...bytes.subarray(i, i + chunk));
  }
  return btoa(bin);
}

export const ImportWizardDialog: React.FC<ImportWizardDialogProps> = ({
  open,
  initialPlatform,
  initialTab,
  clients,
  oauthSession,
  importingPlatform,
  onClose,
  onPickImportFiles,
  onPreviewImport,
  onCommitImport,
  onImportLocal,
  onImportTokens,
  onStartOAuth,
  onSubmitOAuthCallback,
  onCancelOAuth,
  onSaveCodexApiKey,
  onOpenExternal,
  onCopyText,
}) => {
  const [platform, setPlatform] = useState<AIPlatformId>(initialPlatform);
  const [tab, setTab] = useState<ImportWizardTab>(initialTab);
  const [preview, setPreview] = useState<ImportPreviewResult | null>(null);
  const [pendingParams, setPendingParams] = useState<PreviewImportParams | null>(null);
  const [passphrase, setPassphrase] = useState("");
  const [previewError, setPreviewError] = useState("");
  const [selectedPlatforms, setSelectedPlatforms] = useState<Record<AIPlatformId, boolean>>(() =>
    makePlatformBoolMap(true),
  );
  const [traeVariant, setTraeVariant] = useState<TraeVariant>("trae_cn");
  const [traeLocalTarget, setTraeLocalTarget] = useState<TraeVariant | "">("");
  const [qoderChannel, setQoderChannel] = useState<QoderChannel>("qoder_cn");
  const [kiroMode, setKiroMode] = useState<KiroOAuthMode>("google");
  const [kiroRegion, setKiroRegion] = useState("us-east-1");
  const [kiroStartUrl, setKiroStartUrl] = useState("");
  const [importGroups, setImportGroups] = useState(true);
  const [refreshAfter, setRefreshAfter] = useState(true);
  const [parsing, setParsing] = useState(false);
  const [committing, setCommitting] = useState(false);
  const [dragActive, setDragActive] = useState(false);
  const fileInputRef = useRef<HTMLInputElement | null>(null);

  const [rawToken, setRawToken] = useState("");
  const [callbackUrl, setCallbackUrl] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [codexTokenMode, setCodexTokenMode] = useState<"token" | "apikey">("token");
  const [keyName, setKeyName] = useState("");
  const [apiKey, setApiKey] = useState("");
  const [baseUrl, setBaseUrl] = useState("https://api.openai.com/v1");
  const [model, setModel] = useState("");
  const [notes, setNotes] = useState("");

  useEffect(() => {
    if (!open) return;
    setPlatform(initialPlatform);
    setTab(initialTab);
    setPreview(null);
    setPendingParams(null);
    setPassphrase("");
    setPreviewError("");
    setSelectedPlatforms(makePlatformBoolMap(true));
    setTraeVariant("trae_cn");
    setTraeLocalTarget("");
    setQoderChannel("qoder_cn");
    setKiroMode("google");
    setKiroRegion("us-east-1");
    setKiroStartUrl("");
    setImportGroups(true);
    setRefreshAfter(true);
    setRawToken("");
    setCallbackUrl("");
    setCodexTokenMode("token");
    setKeyName("");
    setApiKey("");
    setBaseUrl("https://api.openai.com/v1");
    setModel("");
    setNotes("");
  }, [open, initialPlatform, initialTab]);

  const runPreview = async (params: PreviewImportParams) => {
    setParsing(true);
    setPreviewError("");
    try {
      const res = await onPreviewImport(params);
      setPendingParams(params);
      setPreview(res);
      const sel = makePlatformBoolMap(false);
      for (const p of res.platforms) {
        if (p.total > 0) sel[p.platform] = true;
      }
      setSelectedPlatforms(sel);
    } catch (err) {
      setPreview(null);
      setPreviewError(err instanceof Error ? err.message : "解析导入文件失败");
    } finally {
      setParsing(false);
    }
  };

  const handleNativePick = async () => {
    const paths = await onPickImportFiles();
    if (paths.length === 0) return;
    await runPreview({ filePaths: paths });
  };

  const handleBrowserFile = async (file: File | undefined) => {
    if (!file) return;
    const b64 = await fileToBase64(file);
    await runPreview({ fileName: file.name, fileBytesBase64: b64 });
  };

  const handleDecryptPreview = async () => {
    if (!pendingParams || !passphrase.trim()) return;
    await runPreview({ ...pendingParams, passphrase: passphrase.trim() });
  };

  const handleCommit = async () => {
    if (!preview || !preview.previewId) return;
    const chosen = PlatformList.filter((p) => selectedPlatforms[p]);
    if (chosen.length === 0) return;
    setCommitting(true);
    try {
      await onCommitImport({
        previewId: preview.previewId,
        platforms: chosen,
        importGroups,
        refreshAfter,
      });
      onClose();
    } catch (err) {
      setPreviewError(err instanceof Error ? err.message : "导入入库失败");
    } finally {
      setCommitting(false);
    }
  };

  const clientStatus = clients.find((c) => c.platform === platform);
  const activeOAuth = oauthSession && oauthSession.platform === platform ? oauthSession : undefined;
  const isImportingLocal = importingPlatform === platform;

  const chosenCount = preview
    ? preview.platforms.reduce((sum, p) => (selectedPlatforms[p.platform] ? sum + p.total : sum), 0)
    : 0;

  return (
    <MoteDialogFrame
      open={open}
      onClose={onClose}
      title="导入备份与添加 AI 账号"
      subtitle="兼容 cockpit-tools 全量 ZIP/JSON 备份、Mote 加密备份、本机读取、OAuth 与 API Key"
      size="md"
      fixedHeight="580px"
    >
      <div className="flex flex-col gap-3.5">
        <MoteSegmentedTabs
          variant="subtle"
          value={tab}
          onChange={setTab}
          items={[
            { id: "file", label: "导入备份文件", icon: <FileArchive size={13} />, testId: "import-tab-file" },
            { id: "local", label: "本机一键读取", icon: <FolderInput size={13} />, testId: "import-tab-local" },
            { id: "oauth", label: "浏览器 OAuth", icon: <Globe size={13} />, testId: "import-tab-oauth" },
            { id: "token", label: "Token / Key", icon: <KeyRound size={13} />, testId: "import-tab-token" },
          ]}
        />

        {/* Tab 1: 文件导入向导（预览 -> 无损落库 -> 后台同步） */}
        {tab === "file" && (
          <div className="flex flex-col gap-3">
            <div
              data-testid="import-dropzone"
              onDragOver={(e) => {
                e.preventDefault();
                setDragActive(true);
              }}
              onDragLeave={() => setDragActive(false)}
              onDrop={(e) => {
                e.preventDefault();
                setDragActive(false);
                void handleBrowserFile(e.dataTransfer.files[0]);
              }}
              className="flex flex-col items-center justify-center gap-2 rounded-[12px] px-4 py-5 text-center transition-colors"
              style={{
                backgroundColor: dragActive ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                border: dragActive ? "1.5px dashed var(--mote-accent)" : "1.5px dashed var(--mote-border-strong)",
              }}
            >
              <Upload size={20} style={{ color: "var(--mote-accent)" }} />
              <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                拖拽 cockpit-tools 备份 (.zip / .json) 或 Mote 加密备份到此处
              </div>
              <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                全面兼容 Codex、Antigravity、WorkBuddy、Trae、Qoder、Kiro 与 Cursor 全量备份并保留分组与标签
              </div>
              <div className="flex flex-wrap items-center justify-center gap-2 pt-1">
                <MoteButton size="sm" variant="primary" disabled={parsing} onClick={() => void handleNativePick()}>
                  {parsing ? "解析中..." : "选择本机文件"}
                </MoteButton>
                <MoteButton size="sm" variant="secondary" disabled={parsing} onClick={() => fileInputRef.current?.click()}>
                  浏览上传
                </MoteButton>
                <input
                  ref={fileInputRef}
                  data-testid="import-file-input"
                  type="file"
                  accept=".zip,.json,.txt"
                  className="hidden"
                  onChange={(e) => {
                    const f = e.target.files?.[0];
                    e.target.value = "";
                    void handleBrowserFile(f);
                  }}
                />
              </div>
            </div>

            {previewError && (
              <div
                data-testid="import-preview-error"
                className="flex items-center gap-1.5 rounded-[9px] px-3 py-2 text-xs"
                style={{ backgroundColor: "var(--mote-danger-soft)", color: "var(--mote-danger)" }}
              >
                <AlertTriangle size={13} className="shrink-0" />
                <span>{previewError}</span>
              </div>
            )}

            {preview?.needsPassphrase && (
              <div
                className="flex flex-col gap-2 rounded-[11px] p-3.5"
                style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
              >
                <div className="flex items-center gap-1.5 text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                  <Lock size={13} style={{ color: "var(--mote-accent)" }} />
                  检测到口令加密备份（{preview.sourceLabel}），请输入主密码解密预览
                </div>
                <div className="flex items-center gap-2">
                  <MoteInput
                    type="password"
                    value={passphrase}
                    onChange={(e) => setPassphrase(e.target.value)}
                    placeholder="输入导出时设置的主密码"
                  />
                  <MoteButton variant="primary" disabled={parsing || !passphrase.trim()} onClick={() => void handleDecryptPreview()}>
                    解密预览
                  </MoteButton>
                </div>
              </div>
            )}

            {preview && !preview.needsPassphrase && (
              <div
                data-testid="import-preview-card"
                className="flex flex-col gap-3 rounded-[12px] p-3.5"
                style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
              >
                <div className="flex items-center justify-between gap-2 text-xs">
                  <div className="min-w-0">
                    <span className="font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                      {preview.sourceLabel}
                    </span>
                    <span className="ml-2 font-mono text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                      {preview.detectedFormat}
                    </span>
                  </div>
                  <MoteBadge tone="accent">共 {preview.totalAccounts} 账号</MoteBadge>
                </div>

                <div className="grid grid-cols-3 gap-2">
                  {preview.platforms.map((p) => {
                    const meta = PlatformMetaMap[p.platform];
                    const checked = selectedPlatforms[p.platform];
                    return (
                      <label
                        key={p.platform}
                        className="flex cursor-pointer flex-col gap-1 rounded-[10px] p-2.5 text-xs"
                        style={{
                          backgroundColor: "var(--mote-surface)",
                          border: checked && p.total > 0 ? "1.5px solid var(--mote-accent)" : "1px solid var(--mote-border)",
                          opacity: p.total === 0 ? 0.55 : 1,
                        }}
                      >
                        <div className="flex items-center justify-between gap-1">
                          <span className="flex items-center gap-1.5 font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                            <PlatformLogoIcon platform={p.platform} size={13} />
                            {meta.label}
                          </span>
                          <input
                            type="checkbox"
                            disabled={p.total === 0}
                            checked={checked && p.total > 0}
                            onChange={(e) => setSelectedPlatforms((prev) => ({ ...prev, [p.platform]: e.target.checked }))}
                            className="h-3.5 w-3.5 cursor-pointer accent-[var(--mote-accent)]"
                          />
                        </div>
                        <div className="font-mono text-[11px] tabular-nums" style={{ color: "var(--mote-text-secondary)" }}>
                          新增 {p.newCount} · 更新 {p.updateCount}
                        </div>
                        {p.groupCount > 0 && (
                          <div className="text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                            含 {p.groupCount} 个分组
                          </div>
                        )}
                      </label>
                    );
                  })}
                </div>

                {preview.skippedPlatforms && preview.skippedPlatforms.length > 0 && (
                  <div className="rounded-[8px] px-2.5 py-1.5 text-[11px]" style={{ backgroundColor: "var(--mote-surface)", color: "var(--mote-text-secondary)" }}>
                    已按范围自动跳过非目标平台：
                    {preview.skippedPlatforms.map((s) => `${s.platform} (${s.count})`).join("、")}
                  </div>
                )}

                <div className="flex flex-wrap items-center justify-between gap-2 pt-1 text-xs">
                  <div className="flex flex-wrap items-center gap-3" style={{ color: "var(--mote-text-secondary)" }}>
                    {preview.totalGroups > 0 && (
                      <label className="inline-flex cursor-pointer items-center gap-1.5">
                        <input
                          type="checkbox"
                          checked={importGroups}
                          onChange={(e) => setImportGroups(e.target.checked)}
                          className="h-3.5 w-3.5 accent-[var(--mote-accent)]"
                        />
                        同步分组 ({preview.totalGroups})
                      </label>
                    )}
                    <label className="inline-flex cursor-pointer items-center gap-1.5">
                      <input
                        type="checkbox"
                        checked={refreshAfter}
                        onChange={(e) => setRefreshAfter(e.target.checked)}
                        className="h-3.5 w-3.5 accent-[var(--mote-accent)]"
                      />
                      入库后后台并发刷新配额
                    </label>
                  </div>
                  <MoteButton
                    variant="primary"
                    data-testid="import-commit-btn"
                    disabled={committing || chosenCount === 0}
                    icon={committing ? <Loader2 size={13} className="animate-spin" /> : <CheckCircle2 size={13} />}
                    onClick={() => void handleCommit()}
                  >
                    {committing ? "正在写入..." : `确认无损入库 (${chosenCount})`}
                  </MoteButton>
                </div>
              </div>
            )}
          </div>
        )}

        {/* 平台选择条（仅本机/OAuth/Token 模式显示） */}
        {tab !== "file" && (
          <div className="grid grid-cols-2 gap-1.5 sm:grid-cols-4">
            {PlatformList.map((pid) => {
              const meta = PlatformMetaMap[pid];
              const selected = platform === pid;
              return (
                <button
                  key={pid}
                  type="button"
                  data-testid={`add-platform-${pid}`}
                  onClick={() => setPlatform(pid)}
                  className="mote-focus-ring flex items-center gap-2 rounded-[10px] px-2.5 py-1.5 text-left transition-colors cursor-pointer"
                  style={{
                    backgroundColor: selected ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                    border: selected ? "1.5px solid var(--mote-accent)" : "1px solid var(--mote-border)",
                    color: "var(--mote-text-primary)",
                  }}
                >
                  <span
                    className="flex h-6 w-6 shrink-0 items-center justify-center rounded-[7px]"
                    style={{ backgroundColor: meta.softBg, color: meta.accent }}
                  >
                    <PlatformLogoIcon platform={pid} size={13} />
                  </span>
                  <div className="min-w-0">
                    <div className="truncate text-[11px] font-semibold">{meta.label}</div>
                    <div className="truncate text-[9px]" style={{ color: "var(--mote-text-tertiary)" }}>
                      {PlatformShortHint[pid]}
                    </div>
                  </div>
                </button>
              );
            })}
          </div>
        )}

        {/* Tab 2: 本机一键读取 */}
        {tab === "local" && (
          <div className="flex flex-col gap-3 rounded-[12px] p-4" style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}>
            <div className="flex items-center justify-between gap-2">
              <span className="text-[13px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                本机 {PlatformMetaMap[platform].label} 登录态检测
              </span>
              <MoteBadge tone={clientStatus?.detected ? "success" : "neutral"} dot>
                {clientStatus?.detected ? "已检测到凭据" : "未检测到"}
              </MoteBadge>
            </div>
            {platform === "trae" && (
              <TraeVariantPicker value={traeLocalTarget} allowAll onChange={setTraeLocalTarget} />
            )}
            {platform === "qoder" && (
              <QoderChannelPicker value={qoderChannel} onChange={setQoderChannel} />
            )}
            <div className="rounded-[9px] px-3 py-2 font-mono text-[11px] break-all" style={{ backgroundColor: "var(--mote-surface)", color: "var(--mote-text-secondary)" }}>
              {clientStatus?.credentialPath || "自动探测默认客户端凭据位置"}
            </div>
            <p className="text-xs leading-5" style={{ color: "var(--mote-text-secondary)" }}>
              {LocalPlatformDescription[platform]}
            </p>
            <div className="pt-1">
              <MoteButton
                variant="primary"
                disabled={isImportingLocal}
                icon={isImportingLocal ? <Loader2 size={14} className="animate-spin" /> : <FolderInput size={14} />}
                onClick={() => {
                  const target = platform === "trae" ? traeLocalTarget : platform === "qoder" ? qoderChannel : "";
                  void onImportLocal(platform, target).then((ok) => ok && onClose());
                }}
              >
                {isImportingLocal ? "正在读取本机登录态..." : `一键导入本机 ${PlatformMetaMap[platform].label} 账号`}
              </MoteButton>
            </div>
          </div>
        )}

        {/* Tab 3: 浏览器 OAuth / 设备码 */}
        {tab === "oauth" && (
          <div className="flex flex-col gap-3">
            {platform === "trae" && (
              <TraeVariantPicker value={traeVariant} onChange={(v) => v && setTraeVariant(v)} />
            )}
            {platform === "qoder" && (
              <QoderChannelPicker value={qoderChannel} onChange={setQoderChannel} />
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
        )}

        {/* Tab 4: Token / JSON / Codex API Key */}
        {tab === "token" && (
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
                  <TraeVariantPicker value={traeVariant} onChange={(v) => v && setTraeVariant(v)} />
                )}
                {platform === "qoder" && (
                  <QoderChannelPicker value={qoderChannel} onChange={setQoderChannel} />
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
        )}
      </div>
    </MoteDialogFrame>
  );
};
