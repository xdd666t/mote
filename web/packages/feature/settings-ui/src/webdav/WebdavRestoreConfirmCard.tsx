import React from "react";
import { AlertTriangle, CheckCircle2, KeyRound, Lock } from "lucide-react";
import { formatBytes } from "@mote/core-foundation";
import {
  formatWebdavDateTime,
  type WebdavRestorePreviewResult,
} from "@mote/domain";
import { MoteButton, MoteInput } from "@mote/core-design-system";
import { WebdavDiffPreviewPanel } from "./WebdavDiffPreviewPanel";

export interface WebdavRestoreConfirmCardProps {
  readonly preview: WebdavRestorePreviewResult;
  readonly restoreMode: "merge" | "replace";
  readonly customDecryptPwd: string;
  readonly useCustomDecryptPwd: boolean;
  readonly previewBusy: boolean;
  readonly applyBusy: boolean;
  readonly onChangeMode: (mode: "merge" | "replace") => void;
  readonly onChangeDecryptPwd: (val: string) => void;
  readonly onToggleCustomDecryptPwd: () => void;
  readonly onDecryptPreview: () => void;
  readonly onCancel: () => void;
  readonly onConfirm: () => void;
}

export const WebdavRestoreConfirmCard: React.FC<WebdavRestoreConfirmCardProps> = ({
  preview,
  restoreMode,
  customDecryptPwd,
  useCustomDecryptPwd,
  previewBusy,
  applyBusy,
  onChangeMode,
  onChangeDecryptPwd,
  onToggleCustomDecryptPwd,
  onDecryptPreview,
  onCancel,
  onConfirm,
}) => {
  const { manifest } = preview;
  const st = manifest.stats;
  const totalAccounts = st.codexCount + st.antigravityCount + st.workbuddyCount;
  const summaryText = `设置 ${st.hasSettings ? "✓" : "—"} · AI 账号 ${totalAccounts} 个 · 分组 ${st.groupCount} · Hosts ${st.hostsProfileCount}`;
  const activeDiff = restoreMode === "replace" ? preview.replaceDiff : preview.mergeDiff;
  const usingVaultAuto = preview.unlocked && preview.autoUnlockedVault && !useCustomDecryptPwd;

  return (
    <div
      role="alertdialog"
      aria-label="确认从云端快照恢复"
      className="flex flex-col gap-3.5 rounded-[14px] p-4"
      style={{
        backgroundColor: "var(--mote-warning-soft)",
        border: "1.5px solid var(--mote-warning)",
      }}
    >
      <div className="flex items-start gap-2.5">
        <AlertTriangle size={16} className="mt-0.5 shrink-0" style={{ color: "var(--mote-warning)" }} />
        <div className="min-w-0 flex-1">
          <div className="text-[13px] font-bold" style={{ color: "var(--mote-text-primary)" }}>
            确认从云端快照恢复？（已完成归档完整性校验）
          </div>
          <div className="mt-0.5 text-xs" style={{ color: "var(--mote-text-secondary)" }}>
            请核对来源设备、模块差异与恢复模式。本机客户端自定义路径将自动保留不被覆盖。
          </div>
        </div>
      </div>

      {/* 4 格元数据摘要 */}
      <div
        className="grid grid-cols-1 gap-2.5 rounded-[11px] p-3 text-xs sm:grid-cols-2"
        style={{
          backgroundColor: "var(--mote-surface)",
          border: "1px solid var(--mote-border)",
        }}
      >
        <div>
          <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
            快照文件名
          </div>
          <div className="mt-0.5 break-all font-mono font-semibold" style={{ color: "var(--mote-text-primary)" }}>
            {preview.fileName}
          </div>
        </div>
        <div>
          <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
            备份时间与来源设备
          </div>
          <div className="mt-0.5 font-medium" style={{ color: "var(--mote-text-primary)" }}>
            {formatWebdavDateTime(manifest.createdAtMs)}
            {manifest.deviceName ? ` · ${manifest.deviceName}` : ""}
          </div>
        </div>
        <div>
          <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
            归档大小与算法
          </div>
          <div className="mt-0.5 font-medium" style={{ color: "var(--mote-text-primary)" }}>
            {formatBytes(preview.sizeBytes)} · {manifest.kdf} / {manifest.cipher}
          </div>
        </div>
        <div>
          <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
            包含核心模块
          </div>
          <div className="mt-0.5 font-semibold" style={{ color: "var(--mote-accent)" }}>
            {summaryText}
          </div>
        </div>
      </div>

      {/* 差异预览面板 */}
      {preview.unlocked && <WebdavDiffPreviewPanel diff={activeDiff} />}

      {/* 恢复模式单选卡片 */}
      <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
        {(
          [
            {
              id: "merge" as const,
              title: "智能合并（推荐）",
              desc: "按更新时间增量合并 AI 账号、分组、Hosts 方案与设置，保留本地较新修改",
              danger: false,
            },
            {
              id: "replace" as const,
              title: "完整覆盖",
              desc: "用此份云端快照替换本机账号、分组、Hosts 方案与设置（保留本机路径）",
              danger: true,
            },
          ] as const
        ).map((opt) => {
          const checked = restoreMode === opt.id;
          return (
            <label
              key={opt.id}
              className="flex cursor-pointer items-start gap-2.5 rounded-[11px] p-3 text-xs transition-all"
              style={{
                backgroundColor: "var(--mote-surface)",
                border: checked
                  ? `1.5px solid ${opt.danger ? "var(--mote-danger)" : "var(--mote-accent)"}`
                  : "1px solid var(--mote-border)",
              }}
            >
              <input
                type="radio"
                name="mote-webdav-restore-mode"
                checked={checked}
                onChange={() => onChangeMode(opt.id)}
                className="mt-0.5"
              />
              <div>
                <div
                  className="font-semibold"
                  style={{ color: opt.danger ? "var(--mote-danger)" : "var(--mote-text-primary)" }}
                >
                  {opt.title}
                </div>
                <div className="mt-0.5 text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                  {opt.desc}
                </div>
              </div>
            </label>
          );
        })}
      </div>

      {/* 解密密码校验区 */}
      {usingVaultAuto ? (
        <div
          className="flex flex-wrap items-center justify-between gap-2 rounded-[10px] px-3 py-2 text-xs"
          style={{
            backgroundColor: "var(--mote-success-soft)",
            color: "var(--mote-success)",
          }}
        >
          <span className="inline-flex items-center gap-1.5 font-medium">
            <CheckCircle2 size={14} />
            已使用本机 SecretVault 托管同步主密码自动完成校验与差异预览
          </span>
          <button
            type="button"
            onClick={onToggleCustomDecryptPwd}
            className="text-[11px] font-semibold underline cursor-pointer hover:opacity-80"
          >
            改用其他密码
          </button>
        </div>
      ) : (
        <div className="flex flex-col gap-2">
          <div className="flex items-center gap-1.5 text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
            <KeyRound size={13} style={{ color: "var(--mote-accent)" }} />
            <span>输入解密主密码（若此快照由其他密码加密，输入后点击解密预览）</span>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <div className="min-w-[220px] flex-1">
              <MoteInput
                type="password"
                value={customDecryptPwd}
                onChange={(e) => onChangeDecryptPwd(e.target.value)}
                placeholder="输入备份时的同步加密主密码..."
              />
            </div>
            <MoteButton
              size="sm"
              variant="secondary"
              disabled={!customDecryptPwd.trim() || previewBusy || applyBusy}
              onClick={onDecryptPreview}
              icon={<Lock size={13} />}
            >
              {previewBusy ? "解密中..." : "解密预览差异"}
            </MoteButton>
          </div>
          {preview.decryptError && (
            <div className="text-xs font-medium" style={{ color: "var(--mote-danger)" }}>
              {preview.decryptError}
            </div>
          )}
        </div>
      )}

      {/* 底部操作 */}
      <div className="flex items-center justify-end gap-2 pt-1">
        <MoteButton size="sm" variant="secondary" disabled={applyBusy} onClick={onCancel}>
          取消
        </MoteButton>
        <MoteButton
          size="sm"
          variant={restoreMode === "replace" ? "danger" : "primary"}
          disabled={applyBusy || (!preview.unlocked && !customDecryptPwd.trim())}
          onClick={onConfirm}
        >
          {applyBusy
            ? "正在解密并写入..."
            : restoreMode === "replace"
              ? "确认完整覆盖恢复"
              : "确认智能合并恢复"}
        </MoteButton>
      </div>
    </div>
  );
};
