import React from "react";
import { ArrowRightLeft, Edit3, RefreshCw, ShieldAlert } from "lucide-react";
import { MoteBadge, MoteButton, MoteDialogFrame, MoteProgressBar } from "@mote/core-design-system";
import {
  formatRelativeTime,
  healthLabel,
  healthTone,
  maskEmailOrIdentity,
  useAIPlatformPlugin,
  type PlatformSnapshot,
  type PublicAccountEnvelope,
} from "@mote/ai-sdk";

export interface AccountDetailDialogProps {
  readonly open: boolean;
  readonly snapshot?: PlatformSnapshot;
  readonly account?: PublicAccountEnvelope;
  readonly onSwitch: () => void;
  readonly onRefresh: () => void;
  readonly onEditMeta: () => void;
  readonly onClose: () => void;
}

export const AccountDetailDialog: React.FC<AccountDetailDialogProps> = ({
  open,
  snapshot,
  account,
  onSwitch,
  onRefresh,
  onEditMeta,
  onClose,
}) => {
  const plugin = useAIPlatformPlugin(account?.platform);
  if (!account) return null;

  const p = account.projection;
  const privacy = snapshot?.globalSettings.privacyMode ?? false;
  const isActive = snapshot?.activeAccountId === account.id;
  const groupName = snapshot?.groups.find((g) => g.id === account.groupId)?.name;

  return (
    <MoteDialogFrame
      open={open}
      onClose={onClose}
      title={maskEmailOrIdentity(p.title, privacy)}
      subtitle={`${snapshot?.descriptor.displayName ?? account.platform} · ${p.planLabel}`}
      size="lg"
      testId="ai-account-detail-dialog"
      footer={
        <>
          <MoteButton variant="ghost" icon={<Edit3 size={13} />} onClick={onEditMeta}>
            分组 / 代理 / 备注
          </MoteButton>
          <MoteButton variant="secondary" icon={<RefreshCw size={13} />} onClick={onRefresh}>
            刷新配额
          </MoteButton>
          <MoteButton variant="primary" icon={<ArrowRightLeft size={13} />} onClick={onSwitch}>
            {isActive ? "重新写入本机" : "切换为当前账号"}
          </MoteButton>
        </>
      }
    >
      <div className="flex flex-col gap-4 text-xs">
        {/* 状态与元信息 */}
        <div className="flex flex-wrap items-center gap-1.5">
          {isActive && <MoteBadge tone="accent">当前活跃</MoteBadge>}
          <MoteBadge tone={healthTone(p.health)}>{healthLabel(p.health)}</MoteBadge>
          {p.partitionLabel && <MoteBadge tone="neutral">{p.partitionLabel}</MoteBadge>}
          {groupName && <MoteBadge tone="neutral">分组: {groupName}</MoteBadge>}
          {(account.tags ?? []).map((t) => (
            <MoteBadge key={t} tone="neutral">#{t}</MoteBadge>
          ))}
        </div>

        {(p.statusWarning || account.reauthReason || account.quotaError) && (
          <div
            className="flex items-start gap-2 rounded-[12px] p-3"
            style={{ backgroundColor: "var(--mote-danger-soft)", color: "var(--mote-danger)" }}
          >
            <ShieldAlert size={15} className="mt-0.5 shrink-0" />
            <span>{p.statusWarning || account.reauthReason || account.quotaError}</span>
          </div>
        )}

        {/* 标准化配额筹码明细 */}
        {p.quotaChips && p.quotaChips.length > 0 && (
          <section className="flex flex-col gap-2">
            <h4 className="font-semibold" style={{ color: "var(--mote-text-secondary)" }}>
              配额窗口概览
            </h4>
            <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
              {p.quotaChips.map((chip, idx) => (
                <div
                  key={chip.key ?? `${chip.label}-${idx}`}
                  className="flex flex-col gap-1.5 rounded-[12px] p-3"
                  style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="font-medium">{chip.label}</span>
                    <span className="font-mono font-semibold">{chip.valueText ?? `${chip.percentage}%`}</span>
                  </div>
                  <MoteProgressBar
                    percent={chip.percentage}
                    tone={!chip.tone || chip.tone === "neutral" ? "accent" : chip.tone}
                  />
                  {chip.resetHint && (
                    <span className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                      {chip.resetHint}
                    </span>
                  )}
                </div>
              ))}
            </div>
          </section>
        )}

        {/* 平台专属详情扩展槽位 */}
        {plugin?.renderDetailSections?.(account)}

        {/* 时间与备注 */}
        <section
          className="grid grid-cols-2 gap-2 rounded-[12px] p-3 sm:grid-cols-3"
          style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
        >
          <div>
            <div style={{ color: "var(--mote-text-tertiary)" }}>账号标识</div>
            <div className="mt-0.5 truncate font-mono">{maskEmailOrIdentity(account.identity, privacy)}</div>
          </div>
          <div>
            <div style={{ color: "var(--mote-text-tertiary)" }}>最后刷新</div>
            <div className="mt-0.5">{formatRelativeTime(account.lastRefreshedAt)}</div>
          </div>
          <div>
            <div style={{ color: "var(--mote-text-tertiary)" }}>最后使用</div>
            <div className="mt-0.5">{formatRelativeTime(account.lastUsedAt)}</div>
          </div>
        </section>

        {account.notes && (
          <div
            className="rounded-[12px] p-3"
            style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
          >
            <div className="mb-1 font-medium" style={{ color: "var(--mote-text-tertiary)" }}>备注</div>
            <p className="whitespace-pre-wrap">{account.notes}</p>
          </div>
        )}
      </div>
    </MoteDialogFrame>
  );
};
