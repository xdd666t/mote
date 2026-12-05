import React, { useEffect, useState } from "react";
import {
  Clock,
  ExternalLink,
  Loader2,
  Pin,
  PinOff,
  Play,
  RefreshCw,
  Sparkles,
  SunDim,
  X,
} from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { useObserveState, useScopedViewModel } from "@mote/core-foundation";
import type { AIPlatformId } from "@mote/domain";
import { MoteBadge, MoteButton, MoteProgressBar } from "@mote/core-design-system";
import {
  pickRecommendedAntigravity,
  pickRecommendedCodex,
  pickRecommendedWorkBuddy,
} from "../accountRecommendations";
import { AIHubViewModel } from "../AIHubViewModel";
import {
  PlatformLogoIcon,
  PlatformMetaMap,
  formatCredits,
  maskIdentity,
  planBadgeTone,
  quotaTone,
} from "../platformMeta";
import { getEffectiveAntigravityQuota, getEffectiveCodexQuota } from "../quotaEffective";

const DragRegionStyle = { WebkitAppRegion: "drag" } as React.CSSProperties;
const NoDragStyle = { WebkitAppRegion: "no-drag" } as React.CSSProperties;

const FloatingTabs: readonly { readonly id: AIPlatformId; readonly short: string }[] = [
  { id: "codex", short: "Codex" },
  { id: "antigravity", short: "AG" },
  { id: "workbuddy", short: "WB" },
];

export const FloatingCardApp: React.FC = () => {
  const env = useAppEnvironment();
  const vm = useScopedViewModel(() => new AIHubViewModel(env));
  const state = useObserveState(vm.state);
  const [platform, setPlatform] = useState<AIPlatformId>("codex");
  const [nowMs, setNowMs] = useState(() => Date.now());

  useEffect(() => {
    const timer = setInterval(() => {
      const now = Date.now();
      setNowMs(now);
      vm.checkResetExpiredAccounts(now);
    }, 30_000);
    return () => clearInterval(timer);
  }, [vm]);

  const snap = state.snapshot;
  const privacy = snap?.settings.privacyMode ?? false;
  const activeIds = snap?.activeAccountIds ?? {};
  const cardState = state.floatingCardState;
  const meta = PlatformMetaMap[platform];

  const activeCodex = snap?.codexAccounts.find((a) => a.id === activeIds.codex);
  const activeAG = snap?.antigravityAccounts.find((a) => a.id === activeIds.antigravity);
  const activeWB = snap?.workBuddyAccounts.find((a) => a.id === activeIds.workbuddy);

  const recCodex = snap ? pickRecommendedCodex(snap.codexAccounts, activeCodex?.id, nowMs) : null;
  const recAG = snap ? pickRecommendedAntigravity(snap.antigravityAccounts, activeAG?.id, nowMs) : null;
  const recWB = snap ? pickRecommendedWorkBuddy(snap.workBuddyAccounts, activeWB?.id) : null;

  const recInfo =
    platform === "codex"
      ? recCodex && {
          id: recCodex.account.id,
          label: maskIdentity(recCodex.account.displayName || recCodex.account.email, privacy),
          reason: recCodex.reason,
        }
      : platform === "antigravity"
        ? recAG && {
            id: recAG.account.id,
            label: maskIdentity(recAG.account.email || recAG.account.displayName, privacy),
            reason: recAG.reason,
          }
        : recWB && {
            id: recWB.account.id,
            label: maskIdentity(recWB.account.nickname || recWB.account.email || recWB.account.uid, privacy),
            reason: recWB.reason,
          };

  const switchingRec = recInfo ? state.busySwitchKey === `${platform}:${recInfo.id}` : false;

  const handleOpenMain = () => {
    void env.backend.call("aihub.focusMainWindow", {}).catch(() => {});
  };

  const handleHide = () => {
    void vm.toggleFloatingCard(false);
  };

  const handleTogglePin = () => {
    void vm.setFloatingCardOptions({ alwaysOnTop: !cardState.alwaysOnTop });
  };

  const handleCycleOpacity = () => {
    const next = cardState.opacity >= 0.9 ? 0.8 : 0.96;
    void vm.setFloatingCardOptions({ opacity: next });
  };

  return (
    <div
      data-testid="aihub-floating-card"
      className="flex h-screen w-screen flex-col overflow-hidden select-none"
      style={{
        backgroundColor: "var(--mote-bg)",
        color: "var(--mote-text-primary)",
        border: "1px solid var(--mote-border-strong)",
      }}
    >
      {/* 可拖拽无边框标题栏 */}
      <div
        style={{
          ...DragRegionStyle,
          backgroundColor: "var(--mote-surface)",
          borderBottom: "1px solid var(--mote-border)",
        }}
        className="flex h-9 shrink-0 items-center justify-between gap-1.5 px-2.5"
      >
        <div className="flex items-center gap-1" style={NoDragStyle}>
          {FloatingTabs.map((t) => {
            const active = platform === t.id;
            const tMeta = PlatformMetaMap[t.id];
            return (
              <button
                key={t.id}
                type="button"
                data-testid={`floating-tab-${t.id}`}
                onClick={() => setPlatform(t.id)}
                className="inline-flex h-6 items-center gap-1 rounded-full px-2 text-[11px] font-semibold cursor-pointer transition-colors"
                style={{
                  backgroundColor: active ? tMeta.softBg : "transparent",
                  color: active ? tMeta.accent : "var(--mote-text-secondary)",
                }}
              >
                <PlatformLogoIcon platform={t.id} size={11} />
                <span>{t.short}</span>
              </button>
            );
          })}
        </div>

        <div className="flex items-center gap-0.5" style={NoDragStyle}>
          <TinyWinBtn
            title={cardState.alwaysOnTop ? "取消置顶" : "窗口置顶"}
            active={cardState.alwaysOnTop}
            onClick={handleTogglePin}
          >
            {cardState.alwaysOnTop ? <Pin size={12} /> : <PinOff size={12} />}
          </TinyWinBtn>
          <TinyWinBtn
            title={`切换透明度 (当前 ${Math.round(cardState.opacity * 100)}%)`}
            onClick={handleCycleOpacity}
          >
            <SunDim size={12} />
          </TinyWinBtn>
          <TinyWinBtn
            title="刷新当前平台配额"
            disabled={state.refreshingAll}
            onClick={() => void vm.refreshAll(platform, true)}
          >
            <RefreshCw size={12} className={state.refreshingAll ? "animate-spin" : ""} />
          </TinyWinBtn>
          <TinyWinBtn title="打开 Mote 主窗口" onClick={handleOpenMain}>
            <ExternalLink size={12} />
          </TinyWinBtn>
          <TinyWinBtn title="隐藏悬浮小窗" onClick={handleHide}>
            <X size={12} />
          </TinyWinBtn>
        </div>
      </div>

      {/* 主体：当前生效配额 + 推荐一键切换 */}
      <div className="flex flex-1 min-h-0 flex-col justify-between gap-2 overflow-y-auto p-2.5">
        {!snap ? (
          <div className="flex flex-1 items-center justify-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
            <Loader2 size={14} className="mr-1.5 animate-spin" />
            正在同步配额...
          </div>
        ) : (
          <>
            <div
              className="flex flex-col gap-2 rounded-[11px] p-2.5"
              style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
            >
              {platform === "codex" && (
                activeCodex ? (
                  <FloatingCodexBody account={activeCodex} privacy={privacy} nowMs={nowMs} />
                ) : (
                  <EmptyFloatingBody label={`尚未匹配本机 ${meta.label} 账号`} />
                )
              )}
              {platform === "antigravity" && (
                activeAG ? (
                  <FloatingAGBody account={activeAG} privacy={privacy} nowMs={nowMs} />
                ) : (
                  <EmptyFloatingBody label={`尚未匹配本机 ${meta.label} 账号`} />
                )
              )}
              {platform === "workbuddy" && (
                activeWB ? (
                  <FloatingWBBody account={activeWB} privacy={privacy} />
                ) : (
                  <EmptyFloatingBody label={`尚未匹配本机 ${meta.label} 账号`} />
                )
              )}
            </div>

            {recInfo ? (
              <div
                className="flex items-center justify-between gap-2 rounded-[10px] px-2.5 py-2"
                style={{
                  backgroundColor: "var(--mote-accent-soft)",
                  border: "1px solid var(--mote-accent-ring, var(--mote-border))",
                }}
              >
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-1 text-[10px] font-semibold" style={{ color: "var(--mote-accent)" }}>
                    <Sparkles size={10} />
                    <span>推荐切换</span>
                  </div>
                  <div className="truncate text-[11px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                    {recInfo.label}
                  </div>
                  <div className="truncate font-mono text-[10px]" style={{ color: "var(--mote-text-secondary)" }}>
                    {recInfo.reason}
                  </div>
                </div>
                <MoteButton
                  size="sm"
                  variant="primary"
                  disabled={switchingRec}
                  icon={switchingRec ? <Loader2 size={11} className="animate-spin" /> : <Play size={10} />}
                  onClick={() => void vm.switchAccount(platform, recInfo.id, { trigger: "floating" })}
                >
                  切号
                </MoteButton>
              </div>
            ) : (
              <div
                className="rounded-[10px] px-2.5 py-1.5 text-center text-[10px]"
                style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-tertiary)" }}
              >
                当前账号已是该平台可用池内最优
              </div>
            )}
          </>
        )}
      </div>
    </div>
  );
};

const TinyWinBtn: React.FC<{
  readonly title: string;
  readonly active?: boolean;
  readonly disabled?: boolean;
  readonly onClick: () => void;
  readonly children: React.ReactNode;
}> = ({ title, active, disabled, onClick, children }) => (
  <button
    type="button"
    title={title}
    aria-label={title}
    disabled={disabled}
    onClick={onClick}
    className="inline-flex h-6 w-6 items-center justify-center rounded-[6px] cursor-pointer transition-colors hover:bg-[var(--mote-surface-subtle)] disabled:opacity-45"
    style={{
      color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
      backgroundColor: active ? "var(--mote-accent-soft)" : "transparent",
    }}
  >
    {children}
  </button>
);

const EmptyFloatingBody: React.FC<{ readonly label: string }> = ({ label }) => (
  <div className="py-3 text-center text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
    {label}
  </div>
);

const FloatingCodexBody: React.FC<{
  readonly account: NonNullable<ReturnType<NonNullable<AIHubViewModel["state"]["snapshot"]>["codexAccounts"]["find"]>>;
  readonly privacy: boolean;
  readonly nowMs: number;
}> = ({ account, privacy, nowMs }) => {
  const eff = getEffectiveCodexQuota(account.quota, nowMs);
  const plan = (account.planType || (account.authMode === "apikey" ? "API KEY" : "CHATGPT")).toUpperCase();
  return (
    <>
      <div className="flex items-center justify-between gap-2">
        <span className="truncate text-xs font-semibold">{maskIdentity(account.displayName || account.email, privacy)}</span>
        <MoteBadge tone={planBadgeTone(plan)}>{plan}</MoteBadge>
      </div>
      {eff ? (
        <div className="grid grid-cols-2 gap-1.5">
          {eff.hourly && <FloatingMeter label="5h" pct={eff.hourly.percentage} hint={eff.hourly.resetLabel} />}
          {eff.weekly && <FloatingMeter label="7d" pct={eff.weekly.percentage} hint={eff.weekly.resetLabel} />}
        </div>
      ) : (
        <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
          {account.authMode === "apikey" ? `API Key ${account.apiKeyMasked || ""}` : "待刷新配额"}
        </div>
      )}
    </>
  );
};

const FloatingAGBody: React.FC<{
  readonly account: NonNullable<ReturnType<NonNullable<AIHubViewModel["state"]["snapshot"]>["antigravityAccounts"]["find"]>>;
  readonly privacy: boolean;
  readonly nowMs: number;
}> = ({ account, privacy, nowMs }) => {
  const eff = getEffectiveAntigravityQuota(account.quota?.buckets, nowMs);
  const tier = (account.quota?.subscriptionTier || "FREE").toUpperCase();
  return (
    <>
      <div className="flex items-center justify-between gap-2">
        <span className="truncate text-xs font-semibold">{maskIdentity(account.email || account.displayName, privacy)}</span>
        <MoteBadge tone={planBadgeTone(tier)}>{tier}</MoteBadge>
      </div>
      {eff.buckets.length > 0 ? (
        <div className="grid grid-cols-2 gap-1.5">
          {eff.buckets.slice(0, 4).map(({ bucket, effective }) => (
            <FloatingMeter key={bucket.key} label={bucket.label} pct={effective.percentage} hint={effective.resetLabel} />
          ))}
        </div>
      ) : (
        <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>待刷新模型配额</div>
      )}
    </>
  );
};

const FloatingWBBody: React.FC<{
  readonly account: NonNullable<ReturnType<NonNullable<AIHubViewModel["state"]["snapshot"]>["workBuddyAccounts"]["find"]>>;
  readonly privacy: boolean;
}> = ({ account, privacy }) => {
  const q = account.quota;
  return (
    <>
      <div className="flex items-center justify-between gap-2">
        <span className="truncate text-xs font-semibold">
          {maskIdentity(account.nickname || account.email || account.uid, privacy)}
        </span>
        <MoteBadge tone={planBadgeTone(q?.planBadge)}>{q?.planLabel || "待刷新"}</MoteBadge>
      </div>
      <div className="flex items-baseline justify-between gap-2">
        <span className="font-mono text-[16px] font-bold tabular-nums">
          {q?.unlimited ? "无限制" : q?.hasTotalLeft ? `${formatCredits(q.totalLeft)} 积分` : "--"}
        </span>
        {q && q.expiring24h > 0 && <MoteBadge tone="warning">24h到期 {formatCredits(q.expiring24h)}</MoteBadge>}
      </div>
    </>
  );
};

const FloatingMeter: React.FC<{
  readonly label: string;
  readonly pct: number;
  readonly hint: string;
}> = ({ label, pct, hint }) => {
  const tone = quotaTone(pct);
  return (
    <div className="flex flex-col gap-1 rounded-[7px] px-2 py-1" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
      <div className="flex items-center justify-between gap-1 text-[10px]">
        <span className="truncate" style={{ color: "var(--mote-text-secondary)" }}>{label}</span>
        <span
          className="font-mono font-bold tabular-nums"
          style={{
            color:
              tone === "danger"
                ? "var(--mote-danger)"
                : tone === "warning"
                  ? "var(--mote-warning)"
                  : "var(--mote-text-primary)",
          }}
        >
          {pct}%
        </span>
      </div>
      <MoteProgressBar percent={pct} tone={tone} height={3} />
      <div className="flex items-center gap-0.5 truncate font-mono text-[9px]" style={{ color: "var(--mote-text-tertiary)" }}>
        <Clock size={8} className="shrink-0 opacity-75" />
        <span className="truncate">{hint}</span>
      </div>
    </div>
  );
};
