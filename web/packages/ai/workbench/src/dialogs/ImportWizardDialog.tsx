import React, { useEffect, useState } from "react";
import { Copy, Download, ExternalLink, FileUp, KeyRound, ShieldCheck, Upload, X } from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import {
  MoteBadge,
  MoteButton,
  MoteDialogFrame,
  MoteInput,
  showMoteToast,
} from "@mote/core-design-system";
import {
  useAIPlatformPlugin,
  useAIStore,
  type ImportCommitResult,
  type ImportPreviewResult,
  type OAuthSessionView,
  type PlatformSnapshot,
} from "@mote/ai-sdk";

export interface ImportWizardDialogProps {
  readonly open: boolean;
  readonly platform: string;
  readonly initialTab?: string;
  readonly snapshot?: PlatformSnapshot;
  readonly onClose: () => void;
}

type ImportTabId = "local" | "oauth" | "custom" | "file";

export const ImportWizardDialog: React.FC<ImportWizardDialogProps> = ({
  open,
  platform,
  initialTab,
  snapshot,
  onClose,
}) => {
  const env = useAppEnvironment();
  const plugin = useAIPlatformPlugin(platform);
  const importLocal = useAIStore((s) => s.importLocal);
  const startOAuth = useAIStore((s) => s.startOAuth);
  const submitOAuthCallback = useAIStore((s) => s.submitOAuthCallback);
  const cancelOAuth = useAIStore((s) => s.cancelOAuth);
  const loadPlatform = useAIStore((s) => s.loadPlatform);
  const liveOAuth = useAIStore((s) => s.platforms[platform]?.oauthSession ?? s.overview?.oauthSession);

  const descriptor = snapshot?.descriptor;
  const hasCustomTab = Boolean(plugin?.renderImportTab);
  const supportsOAuth = descriptor?.supportsOAuth ?? true;

  const resolveInitialTab = (): ImportTabId => {
    if (initialTab === "oauth" && supportsOAuth) return "oauth";
    if (initialTab === "custom" && hasCustomTab) return "custom";
    if (initialTab === "file") return "file";
    if (supportsOAuth) return "oauth";
    if (hasCustomTab) return "custom";
    return "local";
  };

  const [tab, setTab] = useState<ImportTabId>(resolveInitialTab);
  const [busy, setBusy] = useState(false);
  const [localSession, setLocalSession] = useState<OAuthSessionView | null>(null);
  const [callbackInput, setCallbackInput] = useState("");

  // File/JSON bundle import state
  const [rawText, setRawText] = useState("");
  const [pickedFiles, setPickedFiles] = useState<readonly string[]>([]);
  const [passphrase, setPassphrase] = useState("");
  const [preview, setPreview] = useState<ImportPreviewResult | null>(null);

  useEffect(() => {
    if (!open) return;
    setTab(resolveInitialTab());
    setCallbackInput("");
    setPreview(null);
    setPassphrase("");
    setRawText("");
    setPickedFiles([]);
  }, [open, platform, initialTab]);

  const activeSession =
    liveOAuth && liveOAuth.platform === platform
      ? liveOAuth
      : localSession && localSession.platform === platform
        ? localSession
        : null;

  const handleImportLocal = async (target?: string) => {
    setBusy(true);
    try {
      await importLocal(platform, target);
      showMoteToast("已从本机客户端导入账号");
      onClose();
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "本机导入失败");
    } finally {
      setBusy(false);
    }
  };

  const handleStartOAuth = async (mode?: string) => {
    setBusy(true);
    try {
      const sess = await startOAuth(platform, mode ? { mode } : undefined);
      setLocalSession(sess);
      if (sess.authUrl) {
        await env.backend.call("host.openExternal", { url: sess.authUrl }).catch(() => {});
      }
      showMoteToast("已发起授权登录，请在浏览器完成验证");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "启动 OAuth 授权失败");
    } finally {
      setBusy(false);
    }
  };

  const handleSubmitCallback = async () => {
    if (!activeSession?.loginId || !callbackInput.trim()) return;
    setBusy(true);
    try {
      await submitOAuthCallback(platform, activeSession.loginId, callbackInput.trim());
      await loadPlatform(platform);
      showMoteToast("授权回调提交成功");
      onClose();
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "回调解析失败");
    } finally {
      setBusy(false);
    }
  };

  const handlePickFiles = async () => {
    try {
      const res = await env.backend.call("host.pickFiles", {
        title: "选择备份或导入文件",
        extensions: ["json", "mote", "txt", "zip"],
      });
      if (res.paths && res.paths.length > 0) {
        setPickedFiles(res.paths);
      }
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "选择文件失败");
    }
  };

  const handlePreviewBundle = async () => {
    if (pickedFiles.length === 0 && !rawText.trim()) {
      showMoteToast("请先选择导入文件或粘贴 JSON 文本");
      return;
    }
    setBusy(true);
    try {
      const res = (await env.backend.call("ai.previewImport", {
        filePaths: pickedFiles.length > 0 ? [...pickedFiles] : undefined,
        rawText: rawText.trim() || undefined,
        platformHint: platform,
        passphrase: passphrase || undefined,
      })) as unknown as ImportPreviewResult;
      setPreview(res);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "解析导入包失败");
    } finally {
      setBusy(false);
    }
  };

  const handleCommitBundle = async () => {
    if (!preview?.previewId) return;
    setBusy(true);
    try {
      const res = (await env.backend.call("ai.commitImport", {
        previewId: preview.previewId,
        importGroups: true,
        refreshAfter: false,
      })) as unknown as ImportCommitResult;
      await loadPlatform(platform);
      showMoteToast(`导入完成：新增 ${res.importedCount}，更新 ${res.updatedCount}`);
      onClose();
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "提交导入失败");
    } finally {
      setBusy(false);
    }
  };

  const copyText = async (text: string, label: string) => {
    await env.backend.call("host.writeClipboard", { text }).catch(() => {});
    showMoteToast(`已复制${label}`);
  };

  const tabs: Array<{ id: ImportTabId; label: string }> = [];
  if (supportsOAuth) tabs.push({ id: "oauth", label: "OAuth 授权" });
  tabs.push({ id: "local", label: "本机导入" });
  if (hasCustomTab) tabs.push({ id: "custom", label: "平台专属导入" });
  tabs.push({ id: "file", label: "备份包 / JSON" });

  return (
    <MoteDialogFrame
      open={open}
      onClose={onClose}
      title={`添加 ${descriptor?.displayName ?? plugin?.displayName ?? platform} 账号`}
      subtitle="支持浏览器 OAuth、本机客户端扫描、平台专属凭据与加密备份包导入"
      size="lg"
      testId="ai-import-wizard-dialog"
    >
      <div className="flex flex-col gap-4">
        <div
          className="flex flex-wrap gap-1 rounded-[12px] p-1"
          style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
        >
          {tabs.map((item) => {
            const active = tab === item.id;
            return (
              <button
                key={item.id}
                type="button"
                onClick={() => setTab(item.id)}
                className="rounded-[9px] px-3 py-1.5 text-xs font-medium cursor-pointer transition-colors"
                style={{
                  backgroundColor: active ? "var(--mote-surface)" : "transparent",
                  color: active ? "var(--mote-text-primary)" : "var(--mote-text-secondary)",
                  boxShadow: active ? "0 1px 2px rgba(0,0,0,0.06)" : undefined,
                }}
              >
                {item.label}
              </button>
            );
          })}
        </div>

        {tab === "oauth" && (
          <div className="flex flex-col gap-3 text-xs">
            {plugin?.renderImportWizardExtras?.({
              platform,
              onDone: () => {
                void loadPlatform(platform);
                onClose();
              },
              onClose,
            })}

            {!activeSession || activeSession.status !== "pending" ? (
              <div
                className="flex flex-col gap-3 rounded-[14px] p-4"
                style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
              >
                <p style={{ color: "var(--mote-text-secondary)" }}>
                  点击下方按钮在系统默认浏览器中完成授权，授权回调将自动捕获并加密写入本地仓库。
                </p>
                <div className="flex flex-wrap gap-2">
                  <MoteButton
                    variant="primary"
                    disabled={busy}
                    icon={<ExternalLink size={13} />}
                    onClick={() => void handleStartOAuth()}
                  >
                    {busy ? "启动中..." : "发起浏览器 OAuth 登录"}
                  </MoteButton>
                </div>
              </div>
            ) : (
              <div
                className="flex flex-col gap-3 rounded-[14px] p-4"
                style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-accent)" }}
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="font-semibold">等待浏览器授权完成...</span>
                  <MoteBadge tone="accent">{activeSession.mode || "oauth"}</MoteBadge>
                </div>

                {activeSession.userCode && (
                  <div className="flex items-center justify-between rounded-[10px] px-3 py-2" style={{ backgroundColor: "var(--mote-surface)" }}>
                    <span>
                      设备验证码：<strong className="font-mono text-sm">{activeSession.userCode}</strong>
                    </span>
                    <MoteButton
                      size="sm"
                      variant="ghost"
                      icon={<Copy size={12} />}
                      onClick={() => void copyText(activeSession.userCode ?? "", "验证码")}
                    >
                      复制
                    </MoteButton>
                  </div>
                )}

                {activeSession.authUrl && (
                  <div className="flex flex-wrap items-center gap-2">
                    <MoteButton
                      size="sm"
                      variant="secondary"
                      icon={<ExternalLink size={12} />}
                      onClick={() => void env.backend.call("host.openExternal", { url: activeSession.authUrl })}
                    >
                      重新打开授权页
                    </MoteButton>
                    <MoteButton
                      size="sm"
                      variant="ghost"
                      icon={<Copy size={12} />}
                      onClick={() => void copyText(activeSession.authUrl, "授权链接")}
                    >
                      复制链接
                    </MoteButton>
                    <MoteButton
                      size="sm"
                      variant="ghost"
                      icon={<X size={12} />}
                      onClick={() => {
                        void cancelOAuth(activeSession.loginId);
                        setLocalSession(null);
                      }}
                    >
                      取消会话
                    </MoteButton>
                  </div>
                )}

                <div className="flex flex-col gap-1.5 pt-2" style={{ borderTop: "1px solid var(--mote-border)" }}>
                  <span style={{ color: "var(--mote-text-tertiary)" }}>
                    {activeSession.callbackHint || "若浏览器未自动跳转回本地端口，可粘贴完整回调 URL 手动提交："}
                  </span>
                  <div className="flex items-center gap-2">
                    <div className="flex-1">
                      <MoteInput
                        value={callbackInput}
                        onChange={(e) => setCallbackInput(e.target.value)}
                        placeholder="粘贴 http://127.0.0.1:... 回调链接"
                      />
                    </div>
                    <MoteButton
                      size="sm"
                      variant="primary"
                      disabled={busy || !callbackInput.trim()}
                      onClick={() => void handleSubmitCallback()}
                    >
                      提交回调
                    </MoteButton>
                  </div>
                </div>
              </div>
            )}
          </div>
        )}

        {tab === "local" && (
          <div className="flex flex-col gap-3 text-xs">
            <div
              className="flex flex-col gap-2 rounded-[14px] p-4"
              style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
            >
              <div className="font-semibold">扫描当前本机已登录客户端</div>
              <p style={{ color: "var(--mote-text-secondary)" }}>
                自动读取当前操作系统上已安装的 {descriptor?.displayName ?? platform} 登录态并纳入 Mote 托管，不会破坏原有客户端状态。
              </p>
              <div className="mt-1 flex flex-wrap gap-2">
                <MoteButton
                  variant="primary"
                  disabled={busy}
                  icon={<Download size={13} />}
                  onClick={() => void handleImportLocal()}
                >
                  {busy ? "读取中..." : "立即扫描本机登录态"}
                </MoteButton>
                {(snapshot?.client.targets ?? []).map((t) => (
                  <MoteButton
                    key={t.id}
                    variant="secondary"
                    disabled={busy}
                    onClick={() => void handleImportLocal(t.id)}
                  >
                    仅导入 {t.label}
                  </MoteButton>
                ))}
              </div>
            </div>
          </div>
        )}

        {tab === "custom" && plugin?.renderImportTab && (
          <div>
            {plugin.renderImportTab({
              platform,
              onDone: () => {
                void loadPlatform(platform);
                onClose();
              },
              onClose,
            })}
          </div>
        )}

        {tab === "file" && (
          <div className="flex flex-col gap-3 text-xs">
            <div className="flex flex-wrap items-center gap-2">
              <MoteButton size="sm" variant="secondary" icon={<FileUp size={13} />} onClick={() => void handlePickFiles()}>
                选择备份 / JSON 文件
              </MoteButton>
              {pickedFiles.length > 0 && (
                <MoteBadge tone="accent">已选 {pickedFiles.length} 个文件</MoteBadge>
              )}
            </div>

            <textarea
              rows={5}
              value={rawText}
              onChange={(e) => setRawText(e.target.value)}
              placeholder="或者直接粘贴 mote.ai.bundle.v2 JSON 内容..."
              className="w-full rounded-[12px] p-3 font-mono text-xs outline-none"
              style={{
                backgroundColor: "var(--mote-surface-subtle)",
                border: "1px solid var(--mote-border)",
                color: "var(--mote-text-primary)",
              }}
            />

            <div className="flex items-center gap-2">
              <KeyRound size={14} style={{ color: "var(--mote-text-tertiary)" }} />
              <div className="flex-1">
                <MoteInput
                  type="password"
                  value={passphrase}
                  onChange={(e) => setPassphrase(e.target.value)}
                  placeholder="若导入加密备份包，请输入解密口令（可选）"
                />
              </div>
              <MoteButton size="sm" variant="secondary" disabled={busy} onClick={() => void handlePreviewBundle()}>
                预览解析
              </MoteButton>
            </div>

            {preview && (
              <div
                className="flex flex-col gap-2 rounded-[12px] p-3.5"
                style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
              >
                <div className="flex items-center justify-between">
                  <span className="font-semibold">
                    解析结果：{preview.detectedFormat} · 共 {preview.totalAccounts} 个账号
                  </span>
                  {preview.encrypted && (
                    <MoteBadge tone={preview.needsPassphrase ? "warning" : "success"}>
                      <ShieldCheck size={11} className="mr-1 inline" />
                      {preview.needsPassphrase ? "需要口令" : "已解密"}
                    </MoteBadge>
                  )}
                </div>
                <div className="flex flex-wrap gap-1.5">
                  {preview.platforms.map((p) => (
                    <MoteBadge key={p.platform} tone="neutral">
                      {p.label}: +{p.newCount} 新 / {p.mergeCount} 合并
                    </MoteBadge>
                  ))}
                </div>
                {preview.warnings && preview.warnings.length > 0 && (
                  <div className="text-[11px]" style={{ color: "var(--mote-warning)" }}>
                    {preview.warnings.join("；")}
                  </div>
                )}
                <div className="flex justify-end">
                  <MoteButton
                    size="sm"
                    variant="primary"
                    disabled={busy || preview.needsPassphrase || preview.totalAccounts === 0}
                    icon={<Upload size={12} />}
                    onClick={() => void handleCommitBundle()}
                  >
                    确认导入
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
