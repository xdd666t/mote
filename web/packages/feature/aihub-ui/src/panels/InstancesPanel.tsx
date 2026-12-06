import React, { useMemo, useState } from "react";
import {
  Edit3,
  FolderOpen,
  Layers,
  Loader2,
  Play,
  Plus,
  Square,
  Terminal,
  Trash2,
  ZapOff,
} from "lucide-react";
import type {
  AIPlatformId,
  AntigravityAccountRecord,
  CodexAccountRecord,
  CursorAccountRecord,
  KiroAccountRecord,
  ManagedInstance,
  QoderAccountRecord,
  TraeAccountRecord,
  WorkBuddyAccountRecord,
} from "../types";
import { MoteBadge, MoteButton, MoteDialogFrame, MoteIconButton, MoteInput } from "@mote/core-design-system";
import type { ManagedInstanceForm } from "../AIHubViewModel";
import { PlatformMetaMap, maskIdentity } from "../platformMeta";

export interface InstancesPanelProps {
  readonly platform: AIPlatformId;
  readonly instances: readonly ManagedInstance[];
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
  readonly onOpenDir: (path: string) => void;
  readonly onPickDirectory: (title: string) => Promise<string | null>;
}

export const InstancesPanel: React.FC<InstancesPanelProps> = ({
  platform,
  instances,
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
  onOpenDir,
  onPickDirectory,
}) => {
  const [editorOpen, setEditorOpen] = useState(false);
  const [editingId, setEditingId] = useState<string | undefined>(undefined);
  const [name, setName] = useState("");
  const [bindAccountId, setBindAccountId] = useState("");
  const [launchMode, setLaunchMode] = useState<"app" | "cli">("app");
  const [workDir, setWorkDir] = useState("");
  const [extraArgs, setExtraArgs] = useState("");
  const [saving, setSaving] = useState(false);

  const meta = PlatformMetaMap[platform];
  const scopedInstances = useMemo(
    () => instances.filter((i) => i.platform === platform),
    [instances, platform],
  );
  const runningCount = scopedInstances.filter((i) => i.running).length;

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
    setEditingId(undefined);
    setName(`${meta.label} 实例 ${scopedInstances.length + 1}`);
    setBindAccountId(accountOptions[0]?.id ?? "");
    setLaunchMode("app");
    setWorkDir("");
    setExtraArgs("");
    setEditorOpen(true);
  };

  const openEdit = (inst: ManagedInstance) => {
    setEditingId(inst.id);
    setName(inst.name);
    setBindAccountId(inst.bindAccountId ?? "");
    setLaunchMode(inst.launchMode === "cli" ? "cli" : "app");
    setWorkDir(inst.workDir ?? "");
    setExtraArgs(inst.extraArgs ?? "");
    setEditorOpen(true);
  };

  const supportsCli = platform === "codex" || platform === "antigravity";

  const handleSave = async () => {
    if (!name.trim()) return;
    setSaving(true);
    try {
      const saved = await onUpsertInstance({
        id: editingId,
        platform,
        name: name.trim(),
        bindAccountId,
        launchMode: supportsCli ? launchMode : "app",
        workDir: workDir.trim(),
        extraArgs: extraArgs.trim(),
      });
      if (saved) setEditorOpen(false);
    } finally {
      setSaving(false);
    }
  };

  const isolationHint =
    platform === "codex"
      ? "每个 Codex 实例拥有独立 CODEX_HOME 与用户数据目录并共享 skills / rules / AGENTS.md；已阻止同 OAuth 账号并发双开，多号仍共享本机 IP 与设备环境。"
      : platform === "antigravity"
        ? "使用独立 --user-data-dir 与文件凭据隔离（不触碰全局凭据），支持桌面端与 agy CLI；多号共享同一出口 IP，建议仅隔离合规主力账号。"
        : platform === "workbuddy"
          ? "通过独立 LOCALAPPDATA / HOME 与 --user-data-dir 隔离写入 WorkBuddy 凭据，不覆盖本机主客户端。"
          : platform === "kiro"
            ? "通过独立 HOME（.aws/sso/cache）与 --user-data-dir 隔离写入 Kiro 凭据，不覆盖本机主客户端。"
            : platform === "qoder"
              ? "使用独立 --user-data-dir 与 HOME 隔离；首次使用需先以「不绑定」启动一次生成独立 Local State，之后即可绑定账号隔离启动。"
              : platform === "cursor"
                ? "使用独立 --user-data-dir 与 state.vscdb 隔离写入，不覆盖本机主客户端；未隔离机器码与代理，请勿用于多免费试用号以免触发风控。"
                : `使用独立 --user-data-dir 与配置目录隔离写入 ${meta.label} 凭据，不覆盖本机主客户端；已禁止同号双开，多号仍共享本机网络出口。`;

  return (
    <div className="flex flex-col gap-3" data-testid={`instances-panel-${platform}`}>
      {/* 顶部说明与操作条 */}
      <div
        className="flex flex-wrap items-center justify-between gap-2 rounded-[12px] px-3.5 py-2.5"
        style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
      >
        <div className="flex min-w-0 items-center gap-2">
          <Layers size={15} style={{ color: meta.accent }} className="shrink-0" />
          <div className="min-w-0">
            <div className="flex items-center gap-2 text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
              <span>{meta.label} 多开实例管理</span>
              <MoteBadge tone={runningCount > 0 ? "success" : "neutral"}>
                运行中 {runningCount} / {scopedInstances.length}
              </MoteBadge>
            </div>
            <div className="mt-0.5 text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
              {isolationHint}
            </div>
          </div>
        </div>

        <div className="flex shrink-0 items-center gap-1.5">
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
          <p className="max-w-[420px] text-[11px] leading-5" style={{ color: "var(--mote-text-tertiary)" }}>
            创建后可为每个实例绑定独立账号与隔离目录，实现多窗口同时在线而无需反复切号重启。
          </p>
          <MoteButton size="sm" variant="primary" icon={<Plus size={12} />} onClick={openCreate}>
            创建第一个多开实例
          </MoteButton>
        </div>
      ) : (
        <div className="grid gap-2.5" style={{ gridTemplateColumns: "repeat(auto-fill, minmax(310px, 1fr))" }}>
          {scopedInstances.map((inst) => {
            const busy = busyInstanceId === inst.id;
            const boundLabel = inst.bindAccountId
              ? accountLabelById.get(inst.bindAccountId) || inst.bindAccountId
              : "未绑定（实例内手动登录）";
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
                <div className="flex items-start justify-between gap-2">
                  <div className="min-w-0">
                    <div className="flex items-center gap-1.5">
                      <span className="truncate text-[13px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                        {inst.name}
                      </span>
                      {inst.launchMode === "cli" && (
                        <MoteBadge tone="purple">
                          <Terminal size={10} className="mr-0.5 inline" />
                          CLI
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

                <div className="flex items-center justify-between gap-2 pt-1" style={{ borderTop: "1px solid var(--mote-border)" }}>
                  <div className="flex items-center gap-1.5">
                    {inst.running ? (
                      <>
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
                  </div>
                  <div className="flex items-center gap-1">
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

      {/* 新建/编辑实例弹窗 */}
      <MoteDialogFrame
        open={editorOpen}
        onClose={() => setEditorOpen(false)}
        title={editingId ? `编辑 ${meta.label} 实例` : `新建 ${meta.label} 多开实例`}
        subtitle="每个实例会分配独立目录，互不覆盖本机默认配置"
        size="sm"
        fixedHeight="430px"
        footer={
          <>
            <MoteButton variant="secondary" onClick={() => setEditorOpen(false)}>
              取消
            </MoteButton>
            <MoteButton
              variant="primary"
              disabled={saving || !name.trim()}
              onClick={() => void handleSave()}
            >
              {saving ? "保存中..." : "保存实例"}
            </MoteButton>
          </>
        }
      >
        <div className="flex flex-col gap-3 text-xs">
          <label className="flex flex-col gap-1">
            <span className="font-medium" style={{ color: "var(--mote-text-secondary)" }}>
              实例名称
            </span>
            <MoteInput value={name} onChange={(e) => setName(e.target.value)} placeholder="如：主力工作号 / 备用研究窗口" />
          </label>

          <label className="flex flex-col gap-1">
            <span className="font-medium" style={{ color: "var(--mote-text-secondary)" }}>
              绑定账号
            </span>
            <select
              value={bindAccountId}
              onChange={(e) => setBindAccountId(e.target.value)}
              className="h-9 rounded-[9px] px-2.5 text-xs outline-none"
              style={{
                backgroundColor: "var(--mote-surface-subtle)",
                color: "var(--mote-text-primary)",
                border: "1px solid var(--mote-border)",
              }}
            >
              <option value="">不绑定（手动登录）</option>
              {accountOptions.map((o) => (
                <option key={o.id} value={o.id}>
                  {o.label}
                </option>
              ))}
            </select>
          </label>

          {supportsCli && (
            <div className="flex flex-col gap-1">
              <span className="font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                启动模式
              </span>
              <div className="flex items-center gap-2">
                {(["app", "cli"] as const).map((m) => (
                  <button
                    key={m}
                    type="button"
                    onClick={() => setLaunchMode(m)}
                    className="h-8 flex-1 rounded-[8px] text-xs font-medium cursor-pointer"
                    style={{
                      backgroundColor: launchMode === m ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                      color: launchMode === m ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                      border: launchMode === m ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
                    }}
                  >
                    {m === "app" ? "桌面端独立窗口" : "终端 CLI 模式"}
                  </button>
                ))}
              </div>
            </div>
          )}

          {launchMode === "cli" && (
            <div className="flex flex-col gap-1">
              <span className="font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                CLI 工作目录（可选）
              </span>
              <div className="flex items-center gap-1.5">
                <MoteInput value={workDir} onChange={(e) => setWorkDir(e.target.value)} placeholder="留空使用默认目录" />
                <MoteButton
                  size="sm"
                  variant="secondary"
                  icon={<FolderOpen size={12} />}
                  onClick={() =>
                    void onPickDirectory("选择 CLI 工作目录").then((p) => {
                      if (p) setWorkDir(p);
                    })
                  }
                >
                  选择
                </MoteButton>
              </div>
            </div>
          )}

          <label className="flex flex-col gap-1">
            <span className="font-medium" style={{ color: "var(--mote-text-secondary)" }}>
              额外启动参数（可选）
            </span>
            <MoteInput value={extraArgs} onChange={(e) => setExtraArgs(e.target.value)} placeholder="如：--disable-gpu" />
          </label>
        </div>
      </MoteDialogFrame>
    </div>
  );
};
