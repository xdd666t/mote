import React, { useEffect, useRef, useState } from "react";
import {
  AlertTriangle,
  CheckCircle2,
  FileArchive,
  FolderInput,
  Globe,
  KeyRound,
  Loader2,
  Lock,
  Upload,
} from "lucide-react";
import type {
  AIPlatformId,
  CodexAPIKeyForm,
  CommitImportParams,
  ImportCommitResult,
  ImportPreviewResult,
  ImportTokensExtraOptions,
  ImportWizardTab,
  OAuthSessionView,
  PlatformClientStatus,
  PreviewImportParams,
  QoderChannel,
  StartOAuthExtraOptions,
  TraeVariant,
} from "@mote/aihub-core";
import { PlatformList, PlatformLogoIcon, PlatformMetaMap } from "@mote/aihub-core";
import { MoteBadge, MoteButton, MoteDialogFrame, MoteInput, MoteSegmentedTabs } from "@mote/core-design-system";
import {
  LocalPlatformDescription,
  PlatformShortHint,
  QoderChannelPicker,
  TraeVariantPicker,
} from "./ImportPlatformExtras";
import { ImportWizardOAuthTab, ImportWizardTokenTab } from "./ImportWizardAuthTabs";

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
  const [importGroups, setImportGroups] = useState(true);
  const [refreshAfter, setRefreshAfter] = useState(true);
  const [parsing, setParsing] = useState(false);
  const [committing, setCommitting] = useState(false);
  const [dragActive, setDragActive] = useState(false);
  const fileInputRef = useRef<HTMLInputElement | null>(null);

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
    setImportGroups(true);
    setRefreshAfter(true);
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
          <ImportWizardOAuthTab
            open={open}
            platform={platform}
            activeOAuth={activeOAuth}
            traeVariant={traeVariant}
            qoderChannel={qoderChannel}
            onChangeTraeVariant={setTraeVariant}
            onChangeQoderChannel={setQoderChannel}
            onStartOAuth={onStartOAuth}
            onSubmitOAuthCallback={onSubmitOAuthCallback}
            onCancelOAuth={onCancelOAuth}
            onOpenExternal={onOpenExternal}
            onCopyText={onCopyText}
            onClose={onClose}
          />
        )}

        {/* Tab 4: Token / JSON / Codex API Key */}
        {tab === "token" && (
          <ImportWizardTokenTab
            open={open}
            platform={platform}
            traeVariant={traeVariant}
            qoderChannel={qoderChannel}
            onChangeTraeVariant={setTraeVariant}
            onChangeQoderChannel={setQoderChannel}
            onImportTokens={onImportTokens}
            onSaveCodexApiKey={onSaveCodexApiKey}
            onClose={onClose}
          />
        )}
      </div>
    </MoteDialogFrame>
  );
};
