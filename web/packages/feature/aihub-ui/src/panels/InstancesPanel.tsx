import React, { useMemo, useState } from "react";
import {
  AlertTriangle,
  AppWindow,
  CheckCircle2,
  CopyPlus,
  Edit3,
  Fingerprint,
  FolderOpen,
  Globe,
  Layers,
  Loader2,
  Play,
  Plus,
  RotateCcw,
  ShieldAlert,
  ShieldCheck,
  Sparkles,
  Square,
  Terminal,
  Trash2,
  XCircle,
  ZapOff,
} from "lucide-react";
import type {
  AIPlatformId,
  AntigravityAccountRecord,
  CodexAccountRecord,
  CursorAccountRecord,
  DeviceFingerprintProfile,
  FingerprintProfileInput,
  InstancePreflightReport,
  KiroAccountRecord,
  ManagedInstance,
  ManagedInstanceForm,
  ProxyBindingConfig,
  ProxyProbeResult,
  ProxyProfileInput,
  ProxyProfileView,
  QoderAccountRecord,
  TraeAccountRecord,
  WorkBuddyAccountRecord,
} from "../types";
import { MoteBadge, MoteButton, MoteDialogFrame, MoteIconButton, MoteSwitch } from "@mote/core-design-system";
import { PlatformMetaMap, maskIdentity } from "../platformMeta";
import { FingerprintVaultDialog } from "../dialogs/FingerprintVaultDialog";
import { InstanceEditorDialog } from "../dialogs/InstanceEditorDialog";
import { ProxyPoolDialog } from "../dialogs/ProxyPoolDialog";

export interface InstancesPanelProps {
  readonly platform: AIPlatformId;
  readonly instances: readonly ManagedInstance[];
  readonly proxyProfiles?: readonly ProxyProfileView[];
  readonly fingerprintProfiles?: readonly DeviceFingerprintProfile[];
  readonly platformDefaultProxy?: ProxyBindingConfig;
  readonly codexAccounts: readonly CodexAccountRecord[];
  readonly antigravityAccounts: readonly AntigravityAccountRecord[];
  readonly workBuddyAccounts: readonly WorkBuddyAccountRecord[];
  readonly traeAccounts?: readonly TraeAccountRecord[];
  readonly qoderAccounts?: readonly QoderAccountRecord[];
  readonly kiroAccounts?: readonly KiroAccountRecord[];
  readonly cursorAccounts?: readonly CursorAccountRecord[];
  readonly privacyMode: boolean;
  readonly busyInstanceId: string | null;
  readonly batchBusy: boolean;
  readonly onUpsertInstance: (form: ManagedInstanceForm) => Promise<ManagedInstance | null>;
  readonly onDeleteInstance: (id: string) => Promise<boolean>;
  readonly onStartInstance: (id: string) => Promise<boolean>;
  readonly onStopInstance: (id: string, force?: boolean) => Promise<boolean>;
  readonly onStopAll: (platform: AIPlatformId, force?: boolean) => Promise<void>;
  readonly onPreflightInstance?: (id: string, probeNetwork?: boolean) => Promise<InstancePreflightReport | null>;
  readonly onCloneInstance?: (id: string, newName?: string) => Promise<ManagedInstance | null>;
  readonly onResetInstanceProfile?: (id: string, preserveEditorPrefs?: boolean) => Promise<boolean>;
  readonly onFocusInstanceWindow?: (id: string) => Promise<boolean>;
  readonly onBootstrapQoderInstance?: (id: string) => Promise<boolean>;
  readonly onUpsertProxyProfile?: (input: ProxyProfileInput) => Promise<ProxyProfileView | null>;
  readonly onDeleteProxyProfile?: (id: string) => Promise<boolean>;
  readonly onProbeProxyProfile?: (id: string) => Promise<ProxyProbeResult | null>;
  readonly onProbeAllProxies?: () => Promise<Record<string, ProxyProbeResult> | null>;
  readonly onProbeProxyBinding?: (
    platform: AIPlatformId,
    bindAccountId: string,
    proxy: ProxyBindingConfig,
  ) => Promise<ProxyProbeResult | null>;
  readonly onSetPlatformDefaultProxy?: (platform: AIPlatformId, proxy: ProxyBindingConfig) => Promise<boolean>;
  readonly onUpsertFingerprintProfile?: (input: FingerprintProfileInput) => Promise<DeviceFingerprintProfile | null>;
  readonly onGenerateFingerprintProfile?: (name: string, platformHint?: string) => Promise<DeviceFingerprintProfile | null>;
  readonly onCaptureHostFingerprint?: (platform: AIPlatformId, name?: string) => Promise<DeviceFingerprintProfile | null>;
  readonly onDeleteFingerprintProfile?: (id: string) => Promise<boolean>;
  readonly onOpenDir: (path: string) => void;
  readonly onPickDirectory: (title: string) => Promise<string | null>;
  readonly onCopyText?: (text: string, label: string) => void;
}

const variantLabel = (variant?: string): string | null => {
  switch (variant) {
    case "ide":
      return "IDE";
    case "desktop":
      return "Desktop";
    case "trae_cn":
      return "Trae CN";
    case "trae":
      return "Trae 国际";
    case "trae_solo_cn":
      return "SOLO CN";
    case "trae_solo":
      return "SOLO 国际";
    case "qoder_cn":
      return "Qoder 国内";
    case "qoder":
      return "Qoder 国际";
    default:
      return null;
  }
};

export const InstancesPanel: React.FC<InstancesPanelProps> = ({
  platform,
  instances,
  proxyProfiles = [],
  fingerprintProfiles = [],
  platformDefaultProxy,
  codexAccounts,
  antigravityAccounts,
  workBuddyAccounts,
  traeAccounts = [],
  qoderAccounts = [],
  kiroAccounts = [],
  cursorAccounts = [],
  privacyMode,
  busyInstanceId,
  batchBusy,
  onUpsertInstance,
  onDeleteInstance,
  onStartInstance,
  onStopInstance,
  onStopAll,
  onPreflightInstance,
  onCloneInstance,
  onResetInstanceProfile,
  onFocusInstanceWindow,
  onBootstrapQoderInstance,
  onUpsertProxyProfile,
  onDeleteProxyProfile,
  onProbeProxyProfile,
  onProbeAllProxies,
  onProbeProxyBinding,
  onSetPlatformDefaultProxy,
  onUpsertFingerprintProfile,
  onGenerateFingerprintProfile,
  onCaptureHostFingerprint,
  onDeleteFingerprintProfile,
  onOpenDir,
  onPickDirectory,
  onCopyText,
}) => {
  const [editorOpen, setEditorOpen] = useState(false);
  const [editingInstance, setEditingInstance] = useState<ManagedInstance | null>(null);
  const [proxyDialogOpen, setProxyDialogOpen] = useState(false);
  const [fpDialogOpen, setFpDialogOpen] = useState(false);
  const [preflightReport, setPreflightReport] = useState<{ name: string; report: InstancePreflightReport } | null>(null);
  const [resetTarget, setResetTarget] = useState<ManagedInstance | null>(null);
  const [resetKeepPrefs, setResetKeepPrefs] = useState(true);

  const meta = PlatformMetaMap[platform];
  const scopedInstances = useMemo(
    () => instances.filter((i) => i.platform === platform),
    [instances, platform],
  );
  const runningCount = scopedInstances.filter((i) => i.running).length;
  const warningCount = scopedInstances.reduce((sum, i) => sum + (i.isolationWarnings?.length ?? 0), 0);

  const accountOptions = useMemo(() => {
    if (platform === "codex") {
      return codexAccounts.map((a) => ({ id: a.id, label: maskIdentity(a.displayName || a.email, privacyMode) }));
    }
    if (platform === "antigravity") {
      return antigravityAccounts.map((a) => ({ id: a.id, label: maskIdentity(a.email || a.displayName || a.id, privacyMode) }));
    }
    if (platform === "workbuddy") {
      return workBuddyAccounts.map((a) => ({ id: a.id, label: maskIdentity(a.nickname || a.email || a.uid || a.id, privacyMode) }));
    }
    if (platform === "trae") {
      return traeAccounts.map((a) => ({ id: a.id, label: maskIdentity(a.nickname || a.email || a.userId || a.id, privacyMode) }));
    }
    if (platform === "qoder") {
      return qoderAccounts.map((a) => ({ id: a.id, label: maskIdentity(a.displayName || a.email || a.userId || a.id, privacyMode) }));
    }
    if (platform === "kiro") {
      return kiroAccounts.map((a) => ({ id: a.id, label: maskIdentity(a.email || a.userId || a.id, privacyMode) }));
    }
    return cursorAccounts.map((a) => ({ id: a.id, label: maskIdentity(a.email || a.name || a.authId || a.id, privacyMode) }));
  }, [platform, codexAccounts, antigravityAccounts, workBuddyAccounts, traeAccounts, qoderAccounts, kiroAccounts, cursorAccounts, privacyMode]);

  const accountLabelById = useMemo(
    () => new Map(accountOptions.map((o) => [o.id, o.label])),
    [accountOptions],
  );

  const openCreate = () => {
    setEditingInstance(null);
    setEditorOpen(true);
  };

  const openEdit = (inst: ManagedInstance) => {
    setEditingInstance(inst);
    setEditorOpen(true);
  };

  const handlePreflight = async (inst: ManagedInstance) => {
    if (!onPreflightInstance) return;
    const report = await onPreflightInstance(inst.id, true);
    if (report) setPreflightReport({ name: inst.name, report });
  };

  const isolationHint =
    platform === "codex"
      ? "独立 CODEX_HOME + .env 代理注入 + 停机权威 Token 回采，防 refresh_token_reused；支持桌面端与 CLI，并可为每号绑定独立出口 IP。"
      : platform === "antigravity"
        ? "独立 --user-data-dir + 粘性设备指纹 + 独立出口代理（支持桌面端 / IDE / agy CLI 同源路由）与 WebRTC/DNS 防泄露。"
        : platform === "qoder"
          ? "独立 --user-data-dir、HOME 与固定 Qoder CLI machine_id；首次可点击「一键初始化」自动生成隔离 Local State，不触碰宿主主客户端。"
          : `独立 --user-data-dir + 粘性设备指纹 + 加密代理池回环桥 + 遥测收敛；停机自动回采最新 Token，禁止同号并发双开。`;

  return (
    <div className="flex flex-col gap-3" data-testid={`instances-panel-${platform}`}>
      {/* 顶部控制条 */}
      <div
        className="flex flex-wrap items-center justify-between gap-2 rounded-[12px] px-3.5 py-2.5"
        style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
      >
        <div className="flex min-w-0 items-center gap-2">
          <Layers size={15} style={{ color: meta.accent }} className="shrink-0" />
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-1.5 text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
              <span>{meta.label} 多开隔离工作台</span>
              <MoteBadge tone={runningCount > 0 ? "success" : "neutral"}>
                运行中 {runningCount} / {scopedInstances.length}
              </MoteBadge>
              {warningCount > 0 && (
                <MoteBadge tone="warning">
                  <AlertTriangle size={10} className="mr-0.5 inline" />
                  {warningCount} 项隔离提醒
                </MoteBadge>
              )}
            </div>
            <div className="mt-0.5 text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
              {isolationHint}
            </div>
          </div>
        </div>

        <div className="flex shrink-0 flex-wrap items-center gap-1.5">
          <MoteButton
            size="sm"
            variant="secondary"
            icon={<Globe size={12} />}
            data-testid="instance-open-proxy-pool-btn"
            onClick={() => setProxyDialogOpen(true)}
          >
            代理池{proxyProfiles.length > 0 ? ` (${proxyProfiles.length})` : ""}
          </MoteButton>
          <MoteButton
            size="sm"
            variant="secondary"
            icon={<Fingerprint size={12} />}
            data-testid="instance-open-fp-vault-btn"
            onClick={() => setFpDialogOpen(true)}
          >
            设备指纹库{fingerprintProfiles.length > 0 ? ` (${fingerprintProfiles.length})` : ""}
          </MoteButton>
          {runningCount > 0 && (
            <MoteButton
              size="sm"
              variant="secondary"
              disabled={batchBusy}
              icon={<Square size={12} />}
              onClick={() => void onStopAll(platform, false)}
            >
              全部停止
            </MoteButton>
          )}
          <MoteButton
            size="sm"
            variant="primary"
            icon={<Plus size={13} />}
            data-testid="instance-create-btn"
            onClick={openCreate}
          >
            新建实例
          </MoteButton>
        </div>
      </div>

      {/* 实例列表 */}
      {scopedInstances.length === 0 ? (
        <div
          className="flex flex-col items-center justify-center gap-2.5 rounded-[14px] px-6 py-10 text-center"
          style={{ backgroundColor: "var(--mote-surface)", border: "1px dashed var(--mote-border-strong)" }}
        >
          <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
            尚未创建 {meta.label} 独立多开实例
          </div>
          <p className="max-w-[460px] text-[11px] leading-5" style={{ color: "var(--mote-text-tertiary)" }}>
            每个实例拥有独立数据目录、永久固定的粘性设备指纹与可选独立出口代理 IP（支持 Fail-Closed 门禁与 WebRTC/DNS 防泄露），互不串号且绝不触碰宿主主客户端。
          </p>
          <MoteButton size="sm" variant="primary" icon={<Plus size={12} />} onClick={openCreate}>
            创建第一个隔离多开实例
          </MoteButton>
        </div>
      ) : (
        <div className="grid gap-2.5" style={{ gridTemplateColumns: "repeat(auto-fill, minmax(340px, 1fr))" }}>
          {scopedInstances.map((inst) => {
            const busy = busyInstanceId === inst.id;
            const boundLabel = inst.bindAccountId
              ? accountLabelById.get(inst.bindAccountId) || inst.bindAccountId
              : "未绑定（实例内手动登录）";
            const vLabel = variantLabel(inst.targetVariant);
            const hasWarnings = (inst.isolationWarnings?.length ?? 0) > 0;
            const qoderNeedsBootstrap = platform === "qoder" && !inst.localStateReady && !inst.running;

            return (
              <div
                key={inst.id}
                data-testid={`instance-card-${inst.id}`}
                className="flex flex-col justify-between gap-2.5 rounded-[13px] p-3.5"
                style={{
                  backgroundColor: "var(--mote-surface)",
                  border: inst.running ? "1.5px solid var(--mote-success)" : "1px solid var(--mote-border)",
                  boxShadow: "var(--mote-shadow-card)",
                }}
              >
                {/* 头部：名称 + 变体/运行态 */}
                <div className="flex items-start justify-between gap-2">
                  <div className="min-w-0">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span className="truncate text-[13px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                        {inst.name}
                      </span>
                      {inst.launchMode === "cli" && (
                        <MoteBadge tone="purple">
                          <Terminal size={10} className="mr-0.5 inline" />
                          CLI
                        </MoteBadge>
                      )}
                      {vLabel && <MoteBadge tone="neutral">{vLabel}</MoteBadge>}
                      {platform === "qoder" && (
                        <MoteBadge tone={inst.localStateReady ? "success" : "warning"}>
                          {inst.localStateReady ? "Local State 就绪" : "待初始化"}
                        </MoteBadge>
                      )}
                    </div>
                    <div className="mt-1 truncate text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
                      绑定账号：{boundLabel}
                    </div>
                  </div>
                  <MoteBadge tone={inst.running ? "success" : "neutral"} dot>
                    {inst.running ? (inst.lastPid ? `PID ${inst.lastPid}` : "运行中") : "已停止"}
                  </MoteBadge>
                </div>

                {/* 四维隔离态势条：设备指纹 + 出口代理 + 扩展隔离 */}
                <div className="flex flex-wrap items-center gap-1.5 text-[10px]">
                  <MoteBadge tone={inst.fingerprintMode === "system_default" ? "neutral" : "accent"}>
                    <Fingerprint size={10} className="mr-0.5 inline" />
                    {inst.fingerprintLabel || "自动隔离指纹"}
                    {inst.fingerprintShort ? ` · ${inst.fingerprintShort}` : ""}
                  </MoteBadge>
                  <MoteBadge tone={inst.proxy?.failClosed ? "success" : "neutral"}>
                    <Globe size={10} className="mr-0.5 inline" />
                    {inst.effectiveProxyLabel || "继承系统代理"}
                    {inst.lastExitCountry ? ` [${inst.lastExitCountry}]` : ""}
                  </MoteBadge>
                  {inst.proxy?.failClosed && (
                    <MoteBadge tone="purple">
                      <ShieldCheck size={10} className="mr-0.5 inline" />
                      Fail-Closed
                    </MoteBadge>
                  )}
                  {inst.extensionsMode === "isolated" && <MoteBadge tone="neutral">独立扩展</MoteBadge>}
                  {inst.lastExitIp && (
                    <span className="font-mono text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                      出口 {inst.lastExitIp}
                    </span>
                  )}
                </div>

                {/* 隔离碰撞/风险警告条 */}
                {hasWarnings && (
                  <div
                    className="flex flex-col gap-0.5 rounded-[8px] px-2.5 py-1.5 text-[10px]"
                    style={{
                      backgroundColor: "color-mix(in srgb, var(--mote-warning) 10%, transparent)",
                      border: "1px solid color-mix(in srgb, var(--mote-warning) 35%, transparent)",
                      color: "var(--mote-warning)",
                    }}
                  >
                    {inst.isolationWarnings!.map((w, idx) => (
                      <div key={idx} className="flex items-start gap-1">
                        <AlertTriangle size={11} className="mt-0.5 shrink-0" />
                        <span>{w}</span>
                      </div>
                    ))}
                  </div>
                )}

                {/* 隔离目录 */}
                <div
                  className="flex items-center justify-between gap-2 rounded-[8px] px-2.5 py-1.5 font-mono text-[10px]"
                  style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-tertiary)" }}
                >
                  <span className="truncate" title={inst.profileDir}>
                    {inst.profileDir}
                  </span>
                  <button
                    type="button"
                    title="打开实例隔离目录"
                    onClick={() => onOpenDir(inst.profileDir)}
                    className="shrink-0 cursor-pointer hover:text-[var(--mote-accent)]"
                  >
                    <FolderOpen size={12} />
                  </button>
                </div>

                {/* 底部操作条 */}
                <div className="flex items-center justify-between gap-2 pt-1" style={{ borderTop: "1px solid var(--mote-border)" }}>
                  <div className="flex flex-wrap items-center gap-1.5">
                    {inst.running ? (
                      <>
                        {onFocusInstanceWindow && inst.launchMode !== "cli" && (
                          <MoteButton
                            size="sm"
                            variant="secondary"
                            icon={<AppWindow size={11} />}
                            onClick={() => void onFocusInstanceWindow(inst.id)}
                          >
                            聚焦
                          </MoteButton>
                        )}
                        <MoteButton
                          size="sm"
                          variant="secondary"
                          disabled={busy}
                          icon={busy ? <Loader2 size={11} className="animate-spin" /> : <Square size={11} />}
                          onClick={() => void onStopInstance(inst.id, false)}
                        >
                          停止
                        </MoteButton>
                        <MoteIconButton
                          size="sm"
                          variant="danger"
                          title="强制结束实例进程树"
                          aria-label="强制结束实例"
                          disabled={busy}
                          onClick={() => void onStopInstance(inst.id, true)}
                        >
                          <ZapOff size={12} />
                        </MoteIconButton>
                      </>
                    ) : (
                      <>
                        {qoderNeedsBootstrap && onBootstrapQoderInstance ? (
                          <MoteButton
                            size="sm"
                            variant="primary"
                            disabled={busy}
                            icon={busy ? <Loader2 size={11} className="animate-spin" /> : <Sparkles size={11} />}
                            onClick={() => void onBootstrapQoderInstance(inst.id)}
                          >
                            一键初始化
                          </MoteButton>
                        ) : (
                          <MoteButton
                            size="sm"
                            variant="primary"
                            disabled={busy}
                            icon={busy ? <Loader2 size={11} className="animate-spin" /> : <Play size={11} />}
                            onClick={() => void onStartInstance(inst.id)}
                          >
                            启动实例
                          </MoteButton>
                        )}
                        {onPreflightInstance && (
                          <MoteIconButton
                            size="sm"
                            title="启动前 6 步合规与代理预检"
                            aria-label={`预检实例 ${inst.name}`}
                            disabled={busy}
                            onClick={() => void handlePreflight(inst)}
                          >
                            <ShieldAlert size={12} />
                          </MoteIconButton>
                        )}
                      </>
                    )}
                  </div>
                  <div className="flex items-center gap-1">
                    {onCloneInstance && (
                      <MoteIconButton
                        size="sm"
                        title="克隆为新隔离实例（自动生成全新指纹）"
                        aria-label={`克隆实例 ${inst.name}`}
                        disabled={busy}
                        onClick={() => void onCloneInstance(inst.id)}
                      >
                        <CopyPlus size={12} />
                      </MoteIconButton>
                    )}
                    {onResetInstanceProfile && (
                      <MoteIconButton
                        size="sm"
                        title="重置实例隔离目录"
                        aria-label={`重置实例目录 ${inst.name}`}
                        disabled={busy || inst.running}
                        onClick={() => {
                          setResetKeepPrefs(true);
                          setResetTarget(inst);
                        }}
                      >
                        <RotateCcw size={12} />
                      </MoteIconButton>
                    )}
                    <MoteIconButton size="sm" title="编辑实例" aria-label="编辑实例" onClick={() => openEdit(inst)}>
                      <Edit3 size={12} />
                    </MoteIconButton>
                    {!inst.isDefault && (
                      <MoteIconButton
                        size="sm"
                        variant="danger"
                        title="删除实例"
                        aria-label="删除实例"
                        disabled={busy || inst.running}
                        onClick={() => void onDeleteInstance(inst.id)}
                      >
                        <Trash2 size={12} />
                      </MoteIconButton>
                    )}
                  </div>
                </div>
              </div>
            );
          })}
        </div>
      )}

      {/* 3-Tab 实例编辑器弹窗 */}
      <InstanceEditorDialog
        open={editorOpen}
        platform={platform}
        editingInstance={editingInstance}
        defaultName={`${meta.label} 实例 ${scopedInstances.length + 1}`}
        accountOptions={accountOptions}
        proxyProfiles={proxyProfiles}
        fingerprintProfiles={fingerprintProfiles}
        onClose={() => setEditorOpen(false)}
        onSave={onUpsertInstance}
        onPickDirectory={onPickDirectory}
        onProbeProxyBinding={
          onProbeProxyBinding ?? (async () => null)
        }
        onOpenProxyPool={() => setProxyDialogOpen(true)}
        onOpenFingerprintVault={() => setFpDialogOpen(true)}
      />

      {/* 加密代理池管理弹窗 */}
      <ProxyPoolDialog
        open={proxyDialogOpen}
        platform={platform}
        proxyProfiles={proxyProfiles}
        platformDefaultProxy={platformDefaultProxy}
        onClose={() => setProxyDialogOpen(false)}
        onUpsertProxy={onUpsertProxyProfile ?? (async () => null)}
        onDeleteProxy={onDeleteProxyProfile ?? (async () => false)}
        onProbeProxy={onProbeProxyProfile ?? (async () => null)}
        onProbeAllProxies={onProbeAllProxies ?? (async () => null)}
        onSetPlatformDefaultProxy={onSetPlatformDefaultProxy ?? (async () => false)}
      />

      {/* 粘性设备指纹库弹窗 */}
      <FingerprintVaultDialog
        open={fpDialogOpen}
        platform={platform}
        profiles={fingerprintProfiles}
        onClose={() => setFpDialogOpen(false)}
        onGenerate={onGenerateFingerprintProfile ?? (async () => null)}
        onCaptureHost={onCaptureHostFingerprint ?? (async () => null)}
        onUpsert={onUpsertFingerprintProfile ?? (async () => null)}
        onDelete={onDeleteFingerprintProfile ?? (async () => false)}
        onCopyText={onCopyText}
      />

      {/* 6步合规启动前预检结果弹窗 */}
      <MoteDialogFrame
        open={Boolean(preflightReport)}
        onClose={() => setPreflightReport(null)}
        title={`启动前合规预检 — ${preflightReport?.name ?? ""}`}
        subtitle={preflightReport?.report.canStart ? "全部强门禁通过，可安全启动" : preflightReport?.report.blockingError}
        size="sm"
        fixedHeight="420px"
        footer={
          <>
            <MoteButton variant="secondary" onClick={() => setPreflightReport(null)}>关闭</MoteButton>
            {preflightReport?.report.canStart && (
              <MoteButton
                variant="primary"
                icon={<Play size={12} />}
                onClick={() => {
                  const id = preflightReport.report.instanceId;
                  setPreflightReport(null);
                  void onStartInstance(id);
                }}
              >
                立即启动
              </MoteButton>
            )}
          </>
        }
      >
        <div className="flex flex-col gap-2">
          {preflightReport?.report.checks.map((c) => (
            <div
              key={c.key}
              className="flex items-start gap-2 rounded-[9px] p-2.5 text-xs"
              style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
            >
              {c.status === "pass" ? (
                <CheckCircle2 size={14} style={{ color: "var(--mote-success)" }} className="mt-0.5 shrink-0" />
              ) : c.status === "warn" ? (
                <AlertTriangle size={14} style={{ color: "var(--mote-warning)" }} className="mt-0.5 shrink-0" />
              ) : (
                <XCircle size={14} style={{ color: "var(--mote-danger)" }} className="mt-0.5 shrink-0" />
              )}
              <div className="min-w-0 flex-1">
                <div className="font-medium" style={{ color: "var(--mote-text-primary)" }}>{c.label}</div>
                <div className="text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>{c.message}</div>
                {c.detail && <div className="mt-0.5 text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>{c.detail}</div>}
              </div>
            </div>
          ))}
        </div>
      </MoteDialogFrame>

      {/* 重置隔离目录二次确认弹窗 */}
      <MoteDialogFrame
        open={Boolean(resetTarget)}
        onClose={() => setResetTarget(null)}
        title="重置实例隔离目录"
        subtitle={resetTarget?.name}
        size="sm"
        fixedHeight="280px"
        footer={
          <>
            <MoteButton variant="secondary" onClick={() => setResetTarget(null)}>取消</MoteButton>
            <MoteButton
              variant="danger"
              onClick={async () => {
                if (!resetTarget || !onResetInstanceProfile) return;
                const targetId = resetTarget.id;
                setResetTarget(null);
                await onResetInstanceProfile(targetId, resetKeepPrefs);
              }}
            >
              确认重置目录
            </MoteButton>
          </>
        }
      >
        <div className="flex flex-col gap-3 text-xs" style={{ color: "var(--mote-text-secondary)" }}>
          <p>
            将清空该实例的隔离缓存、Cookie、锁文件与旧会话数据（不影响你的账号库凭据与实例代理/指纹配置）。下次启动时会重新写入干净隔离环境。
          </p>
          <div className="flex items-center justify-between rounded-[9px] p-2.5" style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}>
            <span className="text-[11px] font-medium" style={{ color: "var(--mote-text-primary)" }}>
              保留编辑器偏好（settings / keybindings / snippets）
            </span>
            <MoteSwitch checked={resetKeepPrefs} onChange={setResetKeepPrefs} ariaLabel="保留编辑器偏好" />
          </div>
        </div>
      </MoteDialogFrame>
    </div>
  );
};
