import React from "react";
import { ArrowRight, ArrowUpCircle, ExternalLink, Loader2, ShieldCheck } from "lucide-react";
import { MoteBadge, MoteButton, MoteDialogFrame } from "@mote/core-design-system";
import type { BoundlessUpdateStatus } from "./fusionBridge";

function formatBytes(bytes?: number): string {
  if (!bytes || bytes <= 0) return "";
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(0)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

function formatDateLabel(raw?: string): string {
  if (!raw) return "";
  const dt = new Date(raw);
  if (Number.isNaN(dt.getTime())) return "";
  return dt.toLocaleDateString("zh-CN", { year: "numeric", month: "2-digit", day: "2-digit" });
}

export interface BoundlessUpgradeDialogProps {
  readonly open: boolean;
  readonly mode: string;
  readonly currentVersion: string;
  readonly update: BoundlessUpdateStatus;
  readonly busy: boolean;
  readonly onClose: () => void;
  readonly onConfirmUpgrade: (switchToManaged: boolean) => void;
  readonly onSkipVersion: (version: string) => void;
  readonly onOpenReleaseUrl?: (url: string) => void;
}

export const BoundlessUpgradeDialog: React.FC<BoundlessUpgradeDialogProps> = ({
  open,
  mode,
  currentVersion,
  update,
  busy,
  onClose,
  onConfirmUpgrade,
  onSkipVersion,
  onOpenReleaseUrl,
}) => {
  const fromVer = currentVersion || update.currentVersion || "0.1.0";
  const toVer = update.latestVersion || "";
  const isLocalRebuild = mode === "local-dir" && update.updateSource === "local-rebuild";
  const isLocalToManaged = mode === "local-dir" && update.updateSource === "github";
  const sizeText = formatBytes(update.assetSizeBytes);
  const dateText = formatDateLabel(update.publishedAt);

  const primaryLabel = isLocalRebuild
    ? "立即重载新版本"
    : isLocalToManaged
      ? "切为托管包并升级"
      : "立即升级";

  return (
    <MoteDialogFrame
      open={open}
      onClose={busy ? () => {} : onClose}
      dismissible={!busy}
      size="sm"
      testId="boundless-upgrade-dialog"
      title="无界扩展有新版本可用"
      subtitle={isLocalRebuild ? "本地构建目录已产出更新版本" : "安全校验 · 失败自动回滚 · 保留侧栏固定与本地引擎"}
      icon={<ArrowUpCircle size={16} />}
      footer={
        <div className="flex w-full items-center justify-between gap-2">
          <div>
            {toVer && !isLocalRebuild && (
              <button
                type="button"
                data-testid="boundless-skip-update-btn"
                disabled={busy}
                onClick={() => onSkipVersion(toVer)}
                className="text-[11px] font-medium cursor-pointer transition-opacity hover:opacity-80 disabled:opacity-45"
                style={{ color: "var(--mote-text-tertiary)" }}
              >
                跳过 v{toVer}
              </button>
            )}
          </div>
          <div className="flex items-center gap-2">
            <MoteButton size="sm" variant="secondary" disabled={busy} onClick={onClose}>
              稍后
            </MoteButton>
            <MoteButton
              size="sm"
              variant="primary"
              data-testid="boundless-confirm-upgrade-btn"
              disabled={busy}
              icon={busy ? <Loader2 size={12} className="animate-spin" /> : <ArrowUpCircle size={12} />}
              onClick={() => onConfirmUpgrade(isLocalToManaged)}
            >
              {busy ? "升级中..." : primaryLabel}
            </MoteButton>
          </div>
        </div>
      }
    >
      <div className="space-y-3">
        <div
          className="flex flex-wrap items-center justify-between gap-2 rounded-[9px] px-3 py-2"
          style={{
            backgroundColor: "var(--mote-surface-subtle)",
            border: "1px solid var(--mote-border)",
          }}
        >
          <div className="flex items-center gap-2">
            <MoteBadge tone="neutral">v{fromVer}</MoteBadge>
            <ArrowRight size={13} style={{ color: "var(--mote-text-tertiary)" }} />
            <MoteBadge tone="accent">v{toVer || "最新"}</MoteBadge>
          </div>
          <div className="flex items-center gap-2 text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
            {sizeText && <span>{sizeText}</span>}
            {dateText && <span>{dateText}</span>}
            {update.releaseUrl && onOpenReleaseUrl && (
              <button
                type="button"
                onClick={() => onOpenReleaseUrl(update.releaseUrl!)}
                className="inline-flex items-center gap-1 font-medium cursor-pointer hover:underline"
                style={{ color: "var(--mote-accent)" }}
              >
                <span>发行页</span>
                <ExternalLink size={11} />
              </button>
            )}
          </div>
        </div>

        <div
          className="flex items-start gap-2 rounded-[9px] px-3 py-2 text-[11px] leading-relaxed"
          style={{
            backgroundColor: "var(--mote-accent-soft)",
            color: "var(--mote-text-secondary)",
          }}
        >
          <ShieldCheck size={14} className="mt-0.5 shrink-0" style={{ color: "var(--mote-accent)" }} />
          <span>
            {isLocalRebuild
              ? "将重启当前无界服务以加载本地目录中的新构建产物，已固定的侧栏入口与本地数据保持不变。"
              : isLocalToManaged
                ? "当前挂载来自外部本地目录；切换升级将下载官方扩展包至受管目录并热切换，绝不修改或删除你的外部源码目录。"
                : "下载与 SHA-256 冒烟校验期间旧版本保持可用；若新版本启动失败将自动回滚至原版本，侧栏固定与本地引擎不受影响。"}
          </span>
        </div>

        {update.releaseNotes && (
          <div className="space-y-1">
            <div className="text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>
              更新说明
            </div>
            <pre
              className="max-h-44 overflow-auto whitespace-pre-wrap break-words rounded-[9px] p-2.5 font-sans text-[11px] leading-relaxed"
              style={{
                backgroundColor: "var(--mote-surface-subtle)",
                border: "1px solid var(--mote-border)",
                color: "var(--mote-text-secondary)",
              }}
            >
              {update.releaseNotes}
            </pre>
          </div>
        )}
      </div>
    </MoteDialogFrame>
  );
};
