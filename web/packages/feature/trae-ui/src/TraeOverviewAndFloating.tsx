import React from "react";
import { Clock, Loader2 } from "lucide-react";
import { MoteBadge, MoteProgressBar, MoteSwitch, showMoteToast } from "@mote/core-design-system";
import {
  formatRemainingDuration,
  maskIdentity,
  planBadgeTone,
  quotaTone,
  useAIStore,
  type PlatformImportTabExtraContext,
  type PlatformOverviewBodyContext,
  type PlatformSettingsRenderContext,
  type PlatformToolbarRenderContext,
} from "@mote/ai-sdk";
import {
  PlatformCheckinAllButton,
  RegionFilterPill,
  type RegionFilterValue,
} from "@mote/ai-workbench";
import { formatTraeVariantLabel, isTraeCNVariant, TraeVariantOptions } from "./traeHelpers";
import type { TraePayload, TraeQuota, TraeSettings } from "./types";

const MiniCell: React.FC<{
  readonly label: string;
  readonly pct: number;
  readonly hint: string;
  readonly compact?: boolean;
}> = ({ label, pct, hint, compact = false }) => {
  const tone = quotaTone(pct);
  const color =
    tone === "danger"
      ? "var(--mote-danger)"
      : tone === "warning"
        ? "var(--mote-warning)"
        : "var(--mote-text-primary)";
  return (
    <div
      className={
        compact
          ? "flex flex-col gap-1 rounded-[7px] px-2 py-1"
          : "flex flex-col gap-1 rounded-[8px] px-2.5 py-1.5"
      }
      style={{
        backgroundColor: compact ? "var(--mote-surface-subtle)" : "var(--mote-surface)",
      }}
    >
      <div
        className={`flex items-center justify-between gap-1 ${compact ? "text-[10px]" : "text-[11px]"}`}
      >
        <span className="truncate" style={{ color: "var(--mote-text-secondary)" }}>
          {label}
        </span>
        <span className="font-mono font-bold tabular-nums" style={{ color }}>
          {pct}%
        </span>
      </div>
      <MoteProgressBar percent={pct} tone={tone} height={3} />
      <div
        className={`flex items-center gap-0.5 truncate font-mono ${compact ? "text-[9px]" : "text-[10px]"}`}
        style={{ color: "var(--mote-text-tertiary)" }}
      >
        <Clock size={compact ? 8 : 9} className="shrink-0 opacity-75" />
        <span className="truncate">{hint}</span>
      </div>
    </div>
  );
};

export const ActiveTraeSummary: React.FC<{
  readonly ctx: PlatformOverviewBodyContext<TraePayload, TraeQuota>;
}> = ({ ctx }) => {
  const { account, privacyMode, nowMs } = ctx;
  const p = account.payload ?? { variant: "trae_cn" };
  const q = account.quota;
  const variant = p.variant || account.partitionKey || "trae_cn";
  const vLabel = formatTraeVariantLabel(variant);
  const plan = (q?.planLabel || p.planType || "FREE").toUpperCase();
  const pct = q?.creditsUnlimited ? 100 : q?.hasUsage ? q.remainingPercent : 0;
  const resetAt = q?.resetAt || q?.nextBillingAt;

  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-center justify-between gap-2">
        <span
          className="truncate text-[13px] font-semibold"
          style={{ color: "var(--mote-text-primary)" }}
        >
          {maskIdentity(p.nickname || account.identity || p.userId, privacyMode)}
        </span>
        <div className="flex shrink-0 items-center gap-1">
          <MoteBadge tone="neutral">{vLabel}</MoteBadge>
          <MoteBadge tone={planBadgeTone(plan)}>{plan}</MoteBadge>
        </div>
      </div>
      {q?.hasUsage || q?.creditsUnlimited ? (
        <MiniCell
          label={q.creditsUnlimited ? "无限积分" : "剩余配额"}
          pct={pct}
          hint={
            resetAt && resetAt > nowMs
              ? `${formatRemainingDuration(resetAt, nowMs)}后重置`
              : p.checkin?.checkedInToday
                ? "今日已签"
                : "正常"
          }
        />
      ) : (
        <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
          尚未拉取配额，点击右上角刷新
        </div>
      )}
    </div>
  );
};

export const FloatingTraeBody: React.FC<{
  readonly ctx: PlatformOverviewBodyContext<TraePayload, TraeQuota>;
}> = ({ ctx }) => {
  const { account, privacyMode, nowMs, refreshing } = ctx;
  const p = account.payload ?? { variant: "trae_cn" };
  const q = account.quota;
  const variant = p.variant || account.partitionKey || "trae_cn";
  const plan = (q?.planLabel || p.planType || formatTraeVariantLabel(variant)).toUpperCase();
  const pct = q?.creditsUnlimited ? 100 : q?.hasUsage ? q.remainingPercent : 0;
  const resetAt = q?.resetAt || q?.nextBillingAt;

  return (
    <>
      <div className="flex items-center justify-between gap-2">
        <div className="flex min-w-0 items-center gap-1.5">
          <span className="truncate text-xs font-semibold">
            {maskIdentity(p.nickname || account.identity || p.userId, privacyMode)}
          </span>
          {refreshing && (
            <span
              role="status"
              title="正在刷新配额"
              aria-label="正在刷新配额"
              data-testid="popover-active-refresh-spinner"
              className="inline-flex shrink-0 items-center"
            >
              <Loader2 size={12} className="animate-spin" style={{ color: "var(--mote-accent)" }} />
            </span>
          )}
        </div>
        <MoteBadge tone={planBadgeTone(plan)}>{plan}</MoteBadge>
      </div>
      {q?.hasUsage || q?.creditsUnlimited ? (
        <MiniCell
          label={formatTraeVariantLabel(variant)}
          pct={pct}
          hint={resetAt && resetAt > nowMs ? `${formatRemainingDuration(resetAt, nowMs)}后重置` : "正常"}
          compact
        />
      ) : (
        <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
          待刷新配额
        </div>
      )}
    </>
  );
};

export const TraeRegionFilterExtra: React.FC<{
  readonly ctx: PlatformToolbarRenderContext<TraePayload, TraeQuota, TraeSettings>;
}> = ({ ctx }) => {
  const subTab = useAIStore((s) => s.platformSubTabs.trae ?? "accounts");
  if (subTab !== "accounts") return null;
  const accounts = ctx.snapshot.accounts;
  const cnCount = accounts.filter((a) =>
    isTraeCNVariant(a.payload?.variant || a.partitionKey),
  ).length;
  const globalCount = accounts.length - cnCount;
  const val: RegionFilterValue =
    ctx.partitionKey === "cn" || ctx.partitionKey === "global" ? ctx.partitionKey : "all";

  return (
    <RegionFilterPill
      context={{
        value: val,
        cnCount,
        globalCount,
        onChange: (next) => ctx.onChangePartitionKey?.(next),
      }}
    />
  );
};

export const TraeCheckinToolbarExtra: React.FC<{
  readonly ctx: PlatformToolbarRenderContext<TraePayload, TraeQuota, TraeSettings>;
}> = ({ ctx }) => {
  const batchBusy = useAIStore((s) => s.batchBusy);
  const performCheckinAll = useAIStore((s) => s.performCheckinAll);
  const cnCount = ctx.snapshot.accounts.filter((a) =>
    isTraeCNVariant(a.payload?.variant || a.partitionKey),
  ).length;
  if (cnCount <= 0) return null;

  return (
    <PlatformCheckinAllButton
      context={{
        busy: batchBusy,
        label: "CN 全签",
        testId: "ai-checkin-all-trae",
        onCheckinAll: () =>
          void performCheckinAll("trae", "manual")
            .then((log) =>
              showMoteToast(
                `Trae CN 批量签到完成：新签 ${log.successCount} · 已签 ${log.alreadyCheckedCount} · 失败 ${log.failedCount}`,
              ),
            )
            .catch((e) => showMoteToast(e instanceof Error ? e.message : "批量签到失败")),
      }}
    />
  );
};

export const TraeVariantPickerExtra: React.FC<{
  readonly ctx: PlatformImportTabExtraContext;
  readonly allowAll?: boolean;
}> = ({ ctx, allowAll = false }) => {
  const cur = ctx.partitionKey || (allowAll ? "" : "trae_cn");
  return (
    <div className="flex flex-wrap items-center gap-1.5">
      <span className="text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>
        Trae 变体：
      </span>
      {allowAll && (
        <button
          type="button"
          onClick={() => ctx.onChangePartitionKey("")}
          className="h-6 rounded-full px-2.5 text-[11px] font-medium cursor-pointer transition-colors"
          style={{
            backgroundColor: cur === "" ? "var(--mote-accent-soft)" : "var(--mote-surface)",
            color: cur === "" ? "var(--mote-accent)" : "var(--mote-text-secondary)",
            border: cur === "" ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
          }}
        >
          全部已装变体
        </button>
      )}
      {TraeVariantOptions.map((opt) => {
        const active = cur === opt.id;
        return (
          <button
            key={opt.id}
            type="button"
            onClick={() => ctx.onChangePartitionKey(opt.id)}
            className="h-6 rounded-full px-2.5 text-[11px] font-medium cursor-pointer transition-colors"
            style={{
              backgroundColor: active ? "var(--mote-accent-soft)" : "var(--mote-surface)",
              color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
              border: active ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
            }}
          >
            {opt.label}
          </button>
        );
      })}
    </div>
  );
};

export const TraeLinkageSection: React.FC<{
  readonly ctx: PlatformSettingsRenderContext<TraeSettings>;
}> = ({ ctx }) => {
  const s = ctx.settings;
  return (
    <div
      className="flex items-center justify-between gap-3 rounded-[12px] p-3.5"
      style={{
        backgroundColor: "var(--mote-surface-subtle)",
        border: "1px solid var(--mote-border)",
      }}
    >
      <div>
        <div className="text-xs font-medium" style={{ color: "var(--mote-text-primary)" }}>
          切号时共享工作区会话索引（实验性）
        </div>
        <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
          合并 workspaceStorage/state.vscdb 会话关系与 Memento（最多 30 条），只读对待加密正文库
        </div>
      </div>
      <MoteSwitch
        checked={Boolean(s.shareSessionsOnSwitch)}
        onChange={(v) => ctx.onChange({ ...s, shareSessionsOnSwitch: v })}
        ariaLabel="Trae 切号时共享工作区会话索引"
      />
    </div>
  );
};
