import React from "react";
import { Copy, FileText, FolderOpen, RefreshCw } from "lucide-react";
import { MoteBadge, MoteButton, MoteSwitch } from "@mote/core-design-system";
import type { BudgetSourceMode, QuotaRefreshStrategySettings } from "../types";

function parentDirOf(filePath: string): string {
  const trimmed = filePath.trim();
  const idx = Math.max(trimmed.lastIndexOf("\\"), trimmed.lastIndexOf("/"));
  return idx > 0 ? trimmed.slice(0, idx) : trimmed;
}

export const LocalCalcStrategySection: React.FC<{
  readonly strategy: QuotaRefreshStrategySettings;
  readonly liveMaster: boolean;
  readonly pricingMode: "standard" | "promo";
  readonly recomputing: boolean;
  readonly liveQuotaLogPath?: string;
  readonly onChangeLiveMaster: (v: boolean) => void;
  readonly onChangePricingMode: (v: "standard" | "promo") => void;
  readonly onPatchStrategy: (patch: Partial<QuotaRefreshStrategySettings>, markCustom?: boolean) => void;
  readonly onRecompute: () => void;
  readonly onOpenPath?: (path: string) => void;
  readonly onCopyText?: (text: string, label?: string) => void;
}> = ({
  strategy,
  liveMaster,
  pricingMode,
  recomputing,
  liveQuotaLogPath,
  onChangeLiveMaster,
  onChangePricingMode,
  onPatchStrategy,
  onRecompute,
  onOpenPath,
  onCopyText,
}) => {
  const logDir = liveQuotaLogPath ? parentDirOf(liveQuotaLogPath) : "";
  return (
    <div className="flex flex-col gap-3" data-testid="qrs-tab-local">
      <div
        className="flex flex-col gap-3 rounded-[12px] p-3.5"
        style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
      >
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
              启用本地消费实时推算余量（纯本地零请求）
            </div>
            <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
              适用于支持本地消耗解析的平台（Antigravity / Codex），以远端刷新时刻为锚点实时扣减 5h / 周余量，下次刷新自动校验对齐
            </div>
          </div>
          <div className="flex items-center gap-2">
            <MoteButton
              size="sm"
              variant="secondary"
              data-testid="qrs-recompute-now"
              disabled={recomputing || !liveMaster}
              icon={<RefreshCw size={12} className={recomputing ? "animate-spin" : ""} />}
              onClick={onRecompute}
            >
              立即重算
            </MoteButton>
            <MoteSwitch
              checked={liveMaster}
              onChange={onChangeLiveMaster}
              ariaLabel="启用本地消费实时推算余量"
            />
          </div>
        </div>

        <div
          className="grid grid-cols-2 gap-2 pt-2"
          style={{ borderTop: "1px solid var(--mote-border)", opacity: liveMaster ? 1 : 0.55 }}
        >
          <div
            className="flex items-center justify-between gap-2 rounded-[9px] px-3 py-2"
            style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
          >
            <div>
              <div className="text-xs font-medium" style={{ color: "var(--mote-text-primary)" }}>
                Antigravity 本地推算
              </div>
              <div className="text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                Gemini / Claude 5h & 周窗口
              </div>
            </div>
            <MoteSwitch
              checked={strategy.localProjectAntigravity}
              disabled={!liveMaster}
              onChange={(v) => onPatchStrategy({ localProjectAntigravity: v })}
              ariaLabel="启用 Antigravity 本地实时推算"
            />
          </div>
          <div
            className="flex items-center justify-between gap-2 rounded-[9px] px-3 py-2"
            style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
          >
            <div>
              <div className="text-xs font-medium" style={{ color: "var(--mote-text-primary)" }}>
                Codex 本地推算
              </div>
              <div className="text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                解析 .codex/sessions 5h & 7d
              </div>
            </div>
            <MoteSwitch
              checked={strategy.localProjectCodex}
              disabled={!liveMaster}
              onChange={(v) => onPatchStrategy({ localProjectCodex: v })}
              ariaLabel="启用 Codex 本地实时推算"
            />
          </div>
        </div>

        <PillRow
          title="本地消费扫描周期"
          desc="仅在会话文件指纹变动时解析（无变更零 CPU）；10s 响应最快，60s 最省电"
          ariaLabel="本地消费扫描周期"
          options={[
            { val: 10, label: "10s" },
            { val: 20, label: "20s (推荐)" },
            { val: 30, label: "30s" },
            { val: 60, label: "60s" },
          ]}
          value={strategy.localPollSeconds}
          testIdPrefix="qrs-poll"
          onChange={(v) => onPatchStrategy({ localPollSeconds: v })}
        />

        <PillRow<BudgetSourceMode>
          title="周期 100% 容量基准口径"
          desc="决定每消耗 $1 对应扣除多少百分比；智能分层优先本周期实测校准，其次 EWMA，最后套餐先验"
          ariaLabel="周期容量基准口径"
          options={[
            { val: "auto", label: "智能分层" },
            { val: "ewma_prior", label: "EWMA+先验" },
            { val: "prior_only", label: "仅套餐先验" },
          ]}
          value={strategy.budgetSourceMode}
          testIdPrefix="qrs-budget"
          onChange={(v) => onPatchStrategy({ budgetSourceMode: v })}
        />

        <PillRow
          title="防误判耗尽安全封底"
          desc="远端未返回 0% 前，本地扣减最低封底值（防止估算偏差将可用账号误标 0%）"
          ariaLabel="防误判耗尽安全封底"
          options={[
            { val: 0, label: "不封底 (0%)" },
            { val: 1, label: "1% (推荐)" },
            { val: 2, label: "2%" },
            { val: 5, label: "5%" },
          ]}
          value={strategy.floorClampPct}
          testIdPrefix="qrs-floor"
          onChange={(v) => onPatchStrategy({ floorClampPct: v })}
        />

        <PillRow<"standard" | "promo">
          title="本地费用估算计价口径"
          desc="标准官方价适合常规配额折算；如遇官方限时促销或折扣期可切换促销口径"
          ariaLabel="本地费用估算计价口径"
          options={[
            { val: "standard", label: "标准官方价" },
            { val: "promo", label: "促销口径" },
          ]}
          value={pricingMode}
          testIdPrefix="qrs-pricing"
          onChange={onChangePricingMode}
        />

        <ToggleRow
          borderTop
          title="跨过重置时间后从 100% 虚拟满血续算"
          desc="当窗口跨过 ResetAt 但尚未拉取远端时，以 ResetAt 为新起点从 100% 开始扣除本机新消费"
          checked={strategy.crossResetVirtualAnchor}
          onChange={(v) => onPatchStrategy({ crossResetVirtualAnchor: v })}
          ariaLabel="跨过重置时间后从 100% 虚拟满血续算"
        />

        <ToggleRow
          borderTop
          title="跨设备消耗断层防污染保护"
          desc="远端校验发现本机无消费或真实跌幅远超推算时标记为跨端断层，阻断污染 EWMA 容量记忆"
          checked={strategy.remoteGapAntiPollution}
          onChange={(v) => onPatchStrategy({ remoteGapAntiPollution: v })}
          ariaLabel="跨设备消耗断层防污染保护"
        />

        <ToggleRow
          borderTop
          title="推算跌破自动切号/预警阈值时提前远端核验"
          desc="严禁凭本地估算直接切号；推算跌破 AutoGuard 阈值时先发一次受冷却保护的远端核验再决策"
          checked={strategy.lowQuotaPreGuardVerify}
          onChange={(v) => onPatchStrategy({ lowQuotaPreGuardVerify: v })}
          ariaLabel="推算跌破守护阈值时提前远端核验"
        />
      </div>

      {/* 本地计算调试日志卡片（默认关闭） */}
      <div
        className="flex flex-col gap-2.5 rounded-[12px] p-3.5"
        data-testid="qrs-debug-log-card"
        style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
      >
        <div className="flex items-start justify-between gap-3">
          <div className="flex items-start gap-2">
            <FileText size={14} className="mt-0.5 shrink-0" style={{ color: "var(--mote-accent)" }} />
            <div>
              <div className="flex items-center gap-1.5 text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                <span>本地计算调试日志（算法分析与调优）</span>
                <MoteBadge tone={strategy.localCalcDebugLog ? "accent" : "neutral"}>
                  {strategy.localCalcDebugLog ? "记录中" : "默认关闭"}
                </MoteBadge>
              </div>
              <div className="mt-0.5 text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                默认关闭（零磁盘写入）。开启后将每次本地外推、远端校验误差（含隐含容量与偏差 Δ%）及触发决策写入结构化 JSONL 日志（满 10MB 自动轮转），便于后续离线分析优化算法。
              </div>
            </div>
          </div>
          <MoteSwitch
            checked={strategy.localCalcDebugLog}
            onChange={(v) => onPatchStrategy({ localCalcDebugLog: v }, false)}
            ariaLabel="开启本地计算调试日志"
          />
        </div>

        {liveQuotaLogPath && (
          <div
            className="flex flex-wrap items-center justify-between gap-2 rounded-[9px] px-2.5 py-2"
            style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
          >
            <span
              className="min-w-0 flex-1 truncate font-mono text-[10px]"
              title={liveQuotaLogPath}
              style={{ color: "var(--mote-text-secondary)" }}
            >
              {liveQuotaLogPath}
            </span>
            <div className="flex shrink-0 items-center gap-1">
              {onCopyText && (
                <MoteButton
                  size="sm"
                  variant="ghost"
                  data-testid="qrs-copy-log-path"
                  icon={<Copy size={11} />}
                  onClick={() => onCopyText(liveQuotaLogPath, "调试日志路径")}
                >
                  复制路径
                </MoteButton>
              )}
              {onOpenPath && logDir && (
                <MoteButton
                  size="sm"
                  variant="secondary"
                  data-testid="qrs-open-log-dir"
                  icon={<FolderOpen size={11} />}
                  onClick={() => onOpenPath(logDir)}
                >
                  打开日志目录
                </MoteButton>
              )}
            </div>
          </div>
        )}
      </div>
    </div>
  );
};

export const ToggleRow: React.FC<{
  readonly title: string;
  readonly desc: string;
  readonly checked: boolean;
  readonly disabled?: boolean;
  readonly onChange: (checked: boolean) => void;
  readonly ariaLabel: string;
  readonly borderTop?: boolean;
}> = ({ title, desc, checked, disabled, onChange, ariaLabel, borderTop }) => (
  <div
    className={`flex items-center justify-between gap-3 ${borderTop ? "pt-2" : ""}`}
    style={borderTop ? { borderTop: "1px solid var(--mote-border)" } : undefined}
  >
    <div>
      <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
        {title}
      </div>
      <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
        {desc}
      </div>
    </div>
    <MoteSwitch checked={checked} disabled={disabled} onChange={onChange} ariaLabel={ariaLabel} />
  </div>
);

export function PillRow<T extends string | number>({
  title,
  desc,
  ariaLabel,
  options,
  value,
  testIdPrefix,
  onChange,
}: {
  readonly title: string;
  readonly desc: string;
  readonly ariaLabel: string;
  readonly options: readonly { readonly val: T; readonly label: string }[];
  readonly value: T;
  readonly testIdPrefix: string;
  readonly onChange: (val: T) => void;
}) {
  return (
    <div
      className="flex flex-wrap items-center justify-between gap-2 pt-2"
      style={{ borderTop: "1px solid var(--mote-border)" }}
    >
      <div className="min-w-0 flex-1">
        <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
          {title}
        </div>
        <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
          {desc}
        </div>
      </div>
      <div
        role="radiogroup"
        aria-label={ariaLabel}
        className="inline-flex shrink-0 items-center gap-0.5 rounded-full p-0.5"
        style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
      >
        {options.map((opt) => (
          <button
            key={String(opt.val)}
            type="button"
            role="radio"
            aria-checked={value === opt.val}
            data-testid={`${testIdPrefix}-${String(opt.val)}`}
            onClick={() => onChange(opt.val)}
            className="mote-focus-ring h-6 rounded-full px-2.5 font-mono text-[11px] font-medium cursor-pointer transition-colors"
            style={{
              backgroundColor: value === opt.val ? "var(--mote-accent-soft)" : "transparent",
              color: value === opt.val ? "var(--mote-accent)" : "var(--mote-text-secondary)",
            }}
          >
            {opt.label}
          </button>
        ))}
      </div>
    </div>
  );
}

export const NumberFieldCard: React.FC<{
  readonly label: string;
  readonly suffix: string;
  readonly min: number;
  readonly max: number;
  readonly step: number;
  readonly testId: string;
  readonly value: number;
  readonly onChange: (v: number) => void;
}> = ({ label, suffix, min, max, step, testId, value, onChange }) => (
  <div
    className="flex flex-col justify-between gap-1.5 rounded-[9px] px-2.5 py-2"
    style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
  >
    <span className="font-medium" style={{ color: "var(--mote-text-secondary)" }}>
      {label}
    </span>
    <div className="flex items-center gap-1.5 font-mono text-[11px]">
      <input
        type="number"
        min={min}
        max={max}
        step={step}
        data-testid={testId}
        value={value}
        onChange={(e) => {
          const parsed = Number(e.target.value);
          if (Number.isFinite(parsed)) onChange(parsed);
        }}
        className="h-6 w-20 rounded-[6px] px-2 outline-none"
        style={{
          backgroundColor: "var(--mote-surface-subtle)",
          color: "var(--mote-text-primary)",
          border: "1px solid var(--mote-border)",
        }}
      />
      <span style={{ color: "var(--mote-text-tertiary)" }}>{suffix}</span>
    </div>
  </div>
);
