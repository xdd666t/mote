import React, { useState } from "react";
import * as Popover from "@radix-ui/react-popover";
import { useSortable } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import {
  Check,
  Clock,
  Edit3,
  Loader2,
  MoreHorizontal,
  RefreshCw,
  Trash2,
  Zap,
} from "lucide-react";
import { formatCountdown } from "@mote/core-foundation";
import type { AccountProfile } from "@mote/domain";
import { MoteButton } from "@mote/core-design-system";
import { getProviderBrand, QuotaArcGauge } from "./QuotaArcGauge";

const SwitchableTargets = new Set(["claude", "codex", "gemini", "opencode"]);

export const AccountQuotaCard: React.FC<{
  readonly account: AccountProfile;
  readonly isActive: boolean;
  readonly isProbing: boolean;
  readonly isActivating: boolean;
  readonly nowMs: number;
  readonly onActivate: () => void;
  readonly onProbe: () => void;
  readonly onEdit: () => void;
  readonly onDelete: () => void;
}> = ({
  account,
  isActive,
  isProbing,
  isActivating,
  nowMs,
  onActivate,
  onProbe,
  onEdit,
  onDelete,
}) => {
  const [menuOpen, setMenuOpen] = useState(false);
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({
    id: account.id,
  });

  const brand = getProviderBrand(account.provider);
  const canSwitchDisk = SwitchableTargets.has(account.target);
  const curSymbol = account.balanceCurrency === "CNY" ? "¥" : "$";
  const balancePct =
    account.balanceTotal > 0
      ? Math.min(100, (account.balanceAmount / account.balanceTotal) * 100)
      : account.balanceAmount > 0
        ? 100
        : 0;

  const gaugeOuter = account.quotaMode === "balance" ? balancePct : account.quota5hPct;
  const gaugeInner = account.quotaMode === "balance" ? undefined : account.quotaWeeklyPct;
  const gaugeCenter =
    account.quotaMode === "balance"
      ? `${curSymbol}${account.balanceAmount.toFixed(account.balanceAmount >= 100 ? 0 : 1)}`
      : `${Math.round(account.quota5hPct)}%`;
  const gaugeSub = account.quotaMode === "balance" ? "余额" : "5H";

  return (
    <div
      ref={setNodeRef}
      style={{
        transform: CSS.Transform.toString(transform),
        transition,
        opacity: isDragging ? 0.65 : 1,
        zIndex: isDragging ? 40 : "auto",
      }}
      {...attributes}
      {...listeners}
      data-testid={`ai-account-card-${account.id}`}
      className="group relative flex flex-col justify-between overflow-hidden rounded-[14px] p-5 cursor-grab active:cursor-grabbing transition-all duration-200"
    >
      {/* 卡片主体背景与激活微光描边 */}
      <div
        className="pointer-events-none absolute inset-0 rounded-[14px] transition-all duration-200"
        style={{
          backgroundColor: "var(--mote-surface)",
          border: isActive
            ? `1px solid ${brand.color}`
            : "1px solid var(--mote-border)",
          boxShadow: isActive
            ? `0 8px 24px -12px ${brand.color}66, inset 0 1px 0 ${brand.color}33`
            : "0 1px 3px rgba(15, 23, 42, 0.04)",
        }}
      />

      {/* 顶部 2.5px 厂商专属高光带（仅生效态常亮，悬停微显） */}
      <div
        className="pointer-events-none absolute inset-x-0 top-0 h-[2.5px] transition-opacity duration-200"
        style={{
          background: `linear-gradient(90deg, ${brand.color}, ${brand.color}55)`,
          opacity: isActive ? 1 : 0.28,
        }}
      />

      {/* 上半部：环形额度仪表盘 + 核心信息 */}
      <div className="relative z-10 flex items-center gap-4">
        <QuotaArcGauge
          outerPct={gaugeOuter}
          innerPct={gaugeInner}
          centerLabel={gaugeCenter}
          centerSub={gaugeSub}
          size={86}
        />

        <div className="flex min-w-0 flex-1 flex-col gap-1.5">
          <div className="flex items-center justify-between gap-2">
            <div className="flex min-w-0 items-center gap-2">
              <span
                className="inline-flex h-5 items-center rounded-[5px] px-1.5 font-mono text-[10px] font-bold tracking-wide shrink-0"
                style={{ backgroundColor: brand.softBg, color: brand.color }}
              >
                {brand.shortCode}
              </span>
              <h3
                className="truncate text-[15px] font-semibold tracking-tight"
                style={{ color: "var(--mote-text-primary)" }}
              >
                {account.name}
              </h3>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2 text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
            <span className="font-medium uppercase">{account.target}</span>
            {account.planLabel && (
              <>
                <span style={{ color: "var(--mote-border-strong)" }}>·</span>
                <span>{account.planLabel}</span>
              </>
            )}
            {account.quotaMode !== "balance" && (
              <>
                <span style={{ color: "var(--mote-border-strong)" }}>·</span>
                <span className="font-mono tabular-nums">周 {Math.round(account.quotaWeeklyPct)}%</span>
              </>
            )}
          </div>

          {/* 倒计时或余额高亮条 */}
          <div className="mt-0.5 flex flex-wrap items-center gap-2 text-[11px]">
            {account.quotaMode !== "balance" && account.reset5hAt > nowMs && (
              <span
                className="inline-flex items-center gap-1 rounded-full px-2 py-0.5 font-mono tabular-nums"
                style={{
                  backgroundColor: "var(--mote-app-bg)",
                  color: "var(--mote-text-secondary)",
                }}
              >
                <Clock size={10} />
                {formatCountdown(account.reset5hAt, nowMs)} 后重置
              </span>
            )}
            {account.quotaMode === "both" && (
              <span
                className="inline-flex items-center rounded-full px-2 py-0.5 font-mono font-semibold tabular-nums"
                style={{ backgroundColor: brand.softBg, color: brand.color }}
              >
                {curSymbol}
                {account.balanceAmount.toFixed(2)}
              </span>
            )}
          </div>

          <div
            className="truncate font-mono text-[11px]"
            title={account.model || account.baseUrl}
            style={{ color: "var(--mote-text-tertiary)" }}
          >
            {account.model || account.baseUrl || "官方默认端点"}
          </div>
        </div>
      </div>

      {/* 探针反馈微提示（仅当有探针消息时出现） */}
      {account.probeMessage && (
        <div
          className="relative z-10 mt-3 truncate rounded-[7px] px-2.5 py-1 text-[11px]"
          title={account.probeMessage}
          style={{
            backgroundColor:
              account.probeStatus === "error"
                ? "var(--mote-danger-soft)"
                : "var(--mote-app-bg)",
            color:
              account.probeStatus === "error"
                ? "var(--mote-danger)"
                : "var(--mote-text-secondary)",
          }}
        >
          {account.probeMessage}
        </div>
      )}

      {/* 极简底部动作区：唯一主动作 + 右侧收口 ··· */}
      <div
        className="relative z-10 mt-4 flex items-center justify-between gap-2 pt-3"
        style={{ borderTop: "1px solid var(--mote-border)" }}
        onPointerDown={(e) => e.stopPropagation()}
      >
        {isActive ? (
          <span
            className="inline-flex h-8 items-center gap-1.5 rounded-[8px] px-3 text-xs font-semibold"
            style={{
              backgroundColor: "var(--mote-success-soft)",
              color: "var(--mote-success)",
            }}
          >
            <Check size={13} strokeWidth={2.4} />
            当前生效中
          </span>
        ) : canSwitchDisk ? (
          <MoteButton
            size="sm"
            variant="primary"
            disabled={isActivating}
            icon={isActivating ? <Loader2 size={13} className="animate-spin" /> : <Zap size={13} />}
            onClick={onActivate}
            data-testid={`activate-account-${account.id}`}
          >
            一键切换配置
          </MoteButton>
        ) : (
          <MoteButton
            size="sm"
            variant="secondary"
            disabled={isProbing}
            icon={<RefreshCw size={12} className={isProbing ? "animate-spin" : ""} />}
            onClick={onProbe}
          >
            刷新余额
          </MoteButton>
        )}

        <Popover.Root open={menuOpen} onOpenChange={setMenuOpen}>
          <Popover.Trigger asChild>
            <button
              type="button"
              aria-label="更多操作"
              className="mote-focus-ring inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-[8px] cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)]"
              style={{ color: "var(--mote-text-secondary)" }}
            >
              <MoreHorizontal size={16} />
            </button>
          </Popover.Trigger>
          <Popover.Portal>
            <Popover.Content
              align="end"
              sideOffset={6}
              className="mote-animate-panel z-[960] w-44 rounded-[10px] p-1.5 shadow-xl"
              style={{
                backgroundColor: "var(--mote-surface)",
                border: "1px solid var(--mote-border)",
              }}
            >
              <button
                type="button"
                onClick={() => {
                  setMenuOpen(false);
                  onProbe();
                }}
                className="flex h-8 w-full items-center gap-2 rounded-[7px] px-2.5 text-xs cursor-pointer hover:bg-[var(--mote-surface-subtle)]"
                style={{ color: "var(--mote-text-primary)" }}
              >
                <RefreshCw size={13} />
                探测余额 / 连通性
              </button>
              <button
                type="button"
                onClick={() => {
                  setMenuOpen(false);
                  onEdit();
                }}
                className="flex h-8 w-full items-center gap-2 rounded-[7px] px-2.5 text-xs cursor-pointer hover:bg-[var(--mote-surface-subtle)]"
                style={{ color: "var(--mote-text-primary)" }}
              >
                <Edit3 size={13} />
                编辑档案与校准额度
              </button>
              <div className="my-1 h-px" style={{ backgroundColor: "var(--mote-border)" }} />
              <button
                type="button"
                onClick={() => {
                  setMenuOpen(false);
                  onDelete();
                }}
                className="flex h-8 w-full items-center gap-2 rounded-[7px] px-2.5 text-xs cursor-pointer hover:bg-[var(--mote-danger-soft)]"
                style={{ color: "var(--mote-danger)" }}
              >
                <Trash2 size={13} />
                移除该账号
              </button>
            </Popover.Content>
          </Popover.Portal>
        </Popover.Root>
      </div>
    </div>
  );
};
