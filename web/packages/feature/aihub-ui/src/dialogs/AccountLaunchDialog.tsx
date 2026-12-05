import React, { useEffect, useState } from "react";
import {
  AlertTriangle,
  Copy,
  FolderOpen,
  Laptop,
  Loader2,
  Play,
  Terminal,
  Wrench,
} from "lucide-react";
import type { AIHubSettings, AIPlatformId, PlatformClientStatus } from "../types";
import { MoteBadge, MoteButton, MoteDialogFrame, MoteInput } from "@mote/core-design-system";
import type { LaunchDialogTarget } from "../AIHubState";
import type { SwitchAccountCallOptions } from "../AIHubViewModel";
import { PlatformLogoIcon, PlatformMetaMap } from "../platformMeta";

export interface AccountLaunchDialogProps {
  readonly target: LaunchDialogTarget | null;
  readonly client: PlatformClientStatus | undefined;
  readonly settings: AIHubSettings;
  readonly busy: boolean;
  readonly onClose: () => void;
  readonly onExecuteSwitch: (platform: AIPlatformId, accountId: string, opts: SwitchAccountCallOptions) => Promise<boolean>;
  readonly onPickClientExe: (label: string) => Promise<string | null>;
  readonly onPickDirectory: (title: string) => Promise<string | null>;
  readonly onSaveCustomPath: (pathKey: string, exePath: string) => Promise<void>;
  readonly onCopyText: (text: string, label: string) => void;
}

type LaunchModeKey = "restart" | "write_only" | "ide" | "cli" | "specified";

export const AccountLaunchDialog: React.FC<AccountLaunchDialogProps> = ({
  target,
  client,
  settings,
  busy,
  onClose,
  onExecuteSwitch,
  onPickClientExe,
  onPickDirectory,
  onSaveCustomPath,
  onCopyText,
}) => {
  const [mode, setMode] = useState<LaunchModeKey>("restart");
  const [workDir, setWorkDir] = useState("");
  const [savingPath, setSavingPath] = useState(false);

  useEffect(() => {
    if (!target) return;
    setMode("restart");
    setWorkDir("");
  }, [target]);

  if (!target) return null;

  const platform = target.platform;
  const meta = PlatformMetaMap[platform];
  const isMSIX = client?.installKind === "msix";
  const exeReady = Boolean(client?.clientExeExists || isMSIX);
  const ideTarget = client?.targets?.find((t) => t.id === "ide");
  const cliTarget = client?.targets?.find((t) => t.id === "cli");
  const specifiedPath = settings.codexSpecifiedAppPath?.trim() || "";

  const needsExePath =
    (mode === "restart" && !exeReady) ||
    (mode === "ide" && !ideTarget?.path && !settings.customClientPaths?.antigravity_ide);

  const customPathKey =
    mode === "ide" ? "antigravity_ide" : platform;

  const cliCommandPreview = workDir.trim()
    ? `cd "${workDir.trim()}" && agy`
    : "agy";

  const handlePickAndSavePath = async () => {
    setSavingPath(true);
    try {
      const picked = await onPickClientExe(mode === "ide" ? "Antigravity IDE" : meta.label);
      if (picked) {
        await onSaveCustomPath(customPathKey, picked);
      }
    } finally {
      setSavingPath(false);
    }
  };

  const handleConfirm = async () => {
    const opts: SwitchAccountCallOptions =
      mode === "write_only"
        ? { restartClient: false, trigger: "manual" }
        : mode === "ide"
          ? { restartClient: true, target: "ide", trigger: "manual" }
          : mode === "cli"
            ? { restartClient: true, target: "cli", workDir: workDir.trim(), trigger: "manual" }
            : mode === "specified"
              ? { restartClient: true, target: "specified", trigger: "manual" }
              : { restartClient: true, target: "desktop", trigger: "manual" };

    const ok = await onExecuteSwitch(platform, target.accountId, opts);
    if (ok) {
      onClose();
    }
  };

  return (
    <MoteDialogFrame
      open={Boolean(target)}
      onClose={onClose}
      title={`切号与启动选项 · ${meta.label}`}
      subtitle={`目标账号：${target.accountLabel}`}
      size="md"
      fixedHeight="490px"
      footer={
        <>
          <MoteButton variant="secondary" onClick={onClose}>
            取消
          </MoteButton>
          <MoteButton
            variant="primary"
            disabled={busy || savingPath}
            data-testid="launch-dialog-confirm"
            icon={busy ? <Loader2 size={13} className="animate-spin" /> : <Play size={13} />}
            onClick={() => void handleConfirm()}
          >
            {mode === "write_only" ? "仅写入凭据" : mode === "cli" ? "切号并在终端启动" : "执行切号并重启"}
          </MoteButton>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        {/* 本机客户端探测概览 */}
        <div
          className="flex items-center justify-between gap-2 rounded-[11px] px-3 py-2 text-xs"
          style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
        >
          <div className="flex min-w-0 items-center gap-2">
            <span
              className="flex h-6 w-6 shrink-0 items-center justify-center rounded-[7px]"
              style={{ backgroundColor: meta.softBg, color: meta.accent }}
            >
              <PlatformLogoIcon platform={platform} size={13} />
            </span>
            <div className="min-w-0">
              <div className="truncate font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                {isMSIX
                  ? `Windows Store MSIX${client?.installedVersion ? ` v${client.installedVersion}` : ""}`
                  : client?.clientExePath || "未自动探测到可执行文件"}
              </div>
              <div className="truncate font-mono text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                {client?.storeAppId || client?.credentialPath || "本机凭据路径"}
              </div>
            </div>
          </div>
          <MoteBadge tone={client?.running ? "success" : exeReady ? "accent" : "warning"}>
            {client?.running ? "运行中" : exeReady ? "已就绪" : "待指定路径"}
          </MoteBadge>
        </div>

        {/* 启动目标选项 */}
        <div className="flex flex-col gap-2">
          <ModeOptionCard
            selected={mode === "restart"}
            icon={<Laptop size={15} />}
            title={`切号并重启 ${meta.label} 桌面端（推荐）`}
            description={
              platform === "codex"
                ? isMSIX
                  ? "先完整结束 Codex 进程树（含内置 app-server），写入 auth.json 后通过 Store AppsFolder 拉起，彻底避免 host ID local 崩溃。"
                  : "完整结束 Codex 进程树后写入 auth.json 并重启桌面端。"
                : platform === "antigravity"
                  ? "同步写入三端凭据后优雅关闭并重新拉起 Antigravity Desktop。"
                  : platform === "workbuddy"
                    ? "同步写入 WorkBuddy 5.12+ 认证字段后关闭并重启客户端。"
                    : platform === "trae"
                      ? "按该账号变体（国内/国际/SOLO）使用 ByteCrypto 加密写入 storage.json，优雅关闭并拉起对应 Trae 客户端。"
                      : platform === "qoder"
                        ? "严格按国内/国际隔离渠道写入凭据并同步客户端状态，绝不跨渠道串写，随后重启对应渠道 Qoder。"
                        : platform === "kiro"
                          ? "写入 ~/.aws/sso/cache/kiro-auth-token.json（及 IdC 设备凭据）并同步重启 Kiro IDE。"
                          : "使用 SQLite BEGIN IMMEDIATE 单事务原子写入 Cursor state.vscdb（自动清理旧会话键）并重启 Cursor。"
            }
            badge={isMSIX ? "MSIX 安全模式" : undefined}
            onClick={() => setMode("restart")}
          />

          {platform === "antigravity" && (
            <>
              <ModeOptionCard
                selected={mode === "ide"}
                icon={<Wrench size={15} />}
                title="切号并重启 Antigravity IDE"
                description="原子事务更新 IDE state.vscdb 并重启 Antigravity IDE。"
                badge={ideTarget?.detected ? "已检出" : "需路径"}
                onClick={() => setMode("ide")}
              />
              <ModeOptionCard
                selected={mode === "cli"}
                icon={<Terminal size={15} />}
                title="切号并打开终端启动 agy CLI"
                description="同步写入 ~/.gemini/antigravity-cli 凭据，并在指定工作目录唤起终端执行 agy。"
                badge={cliTarget?.detected ? "CLI 就绪" : "自动探测"}
                onClick={() => setMode("cli")}
              />
            </>
          )}

          {platform === "codex" && specifiedPath && (
            <ModeOptionCard
              selected={mode === "specified"}
              icon={<Wrench size={15} />}
              title="切号并重启自定义联动应用"
              description={`当前配置：${specifiedPath}`}
              onClick={() => setMode("specified")}
            />
          )}

          <ModeOptionCard
            selected={mode === "write_only"}
            icon={<Copy size={15} />}
            title="仅写入本机凭据（不重启客户端）"
            description={
              platform === "codex" && settings.codexSyncWsl
                ? "写入本机 auth.json 并同步至 WSL 配置目录，由你手动重载客户端。"
                : "仅原子替换本机凭据文件，不触碰当前运行中的进程。"
            }
            onClick={() => setMode("write_only")}
          />
        </div>

        {/* Antigravity CLI 工作目录配置 */}
        {platform === "antigravity" && mode === "cli" && (
          <div
            className="flex flex-col gap-2 rounded-[11px] p-3"
            style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
          >
            <div className="text-[11px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
              终端启动工作目录（可选）
            </div>
            <div className="flex items-center gap-1.5">
              <MoteInput
                value={workDir}
                onChange={(e) => setWorkDir(e.target.value)}
                placeholder="留空则使用默认用户目录"
              />
              <MoteButton
                size="sm"
                variant="secondary"
                icon={<FolderOpen size={12} />}
                onClick={() =>
                  void onPickDirectory("选择 agy CLI 工作目录").then((dir) => {
                    if (dir) setWorkDir(dir);
                  })
                }
              >
                目录
              </MoteButton>
              <MoteButton
                size="sm"
                variant="ghost"
                icon={<Copy size={12} />}
                onClick={() => onCopyText(cliCommandPreview, "CLI 启动命令")}
              >
                复制命令
              </MoteButton>
            </div>
          </div>
        )}

        {/* 就地缺失路径修复提示 */}
        {needsExePath && (
          <div
            data-testid="launch-dialog-missing-path"
            className="flex items-center justify-between gap-3 rounded-[11px] px-3 py-2.5 text-xs"
            style={{
              backgroundColor: "var(--mote-warning-soft)",
              border: "1px solid var(--mote-warning)",
              color: "var(--mote-warning)",
            }}
          >
            <div className="flex min-w-0 items-center gap-2">
              <AlertTriangle size={14} className="shrink-0" />
              <span className="leading-4">
                未检测到 {mode === "ide" ? "Antigravity IDE" : meta.label} 可执行文件，可就地指定后立即切号并启动。
              </span>
            </div>
            <MoteButton
              size="sm"
              variant="secondary"
              disabled={savingPath}
              icon={<FolderOpen size={12} />}
              onClick={() => void handlePickAndSavePath()}
            >
              选择程序
            </MoteButton>
          </div>
        )}
      </div>
    </MoteDialogFrame>
  );
};

const ModeOptionCard: React.FC<{
  readonly selected: boolean;
  readonly icon: React.ReactNode;
  readonly title: string;
  readonly description: string;
  readonly badge?: string;
  readonly onClick: () => void;
}> = ({ selected, icon, title, description, badge, onClick }) => (
  <button
    type="button"
    onClick={onClick}
    className="mote-focus-ring flex items-start gap-2.5 rounded-[11px] p-3 text-left cursor-pointer transition-colors"
    style={{
      backgroundColor: selected ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
      border: selected ? "1.5px solid var(--mote-accent)" : "1px solid var(--mote-border)",
    }}
  >
    <span
      className="mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-[8px]"
      style={{
        backgroundColor: selected ? "var(--mote-surface)" : "var(--mote-surface)",
        color: selected ? "var(--mote-accent)" : "var(--mote-text-secondary)",
      }}
    >
      {icon}
    </span>
    <div className="min-w-0 flex-1">
      <div className="flex items-center justify-between gap-2">
        <span className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
          {title}
        </span>
        {badge && <MoteBadge tone={selected ? "accent" : "neutral"}>{badge}</MoteBadge>}
      </div>
      <div className="mt-0.5 text-[11px] leading-4" style={{ color: "var(--mote-text-tertiary)" }}>
        {description}
      </div>
    </div>
  </button>
);
