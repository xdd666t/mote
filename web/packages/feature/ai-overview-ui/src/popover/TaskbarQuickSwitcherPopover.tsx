import React, { useEffect, useMemo, useState } from "react";
import { Activity, ArrowRightLeft, ExternalLink, RefreshCw, Sparkles } from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { MoteBadge, MoteButton, MoteProgressBar, showMoteToast } from "@mote/core-design-system";
import {
  PlatformBrandIcon,
  createAIStore,
  healthLabel,
  healthTone,
  maskEmailOrIdentity,
  type OverviewPlatformCard,
} from "@mote/ai-sdk";
import { useScopedStore, useStore } from "@mote/core-foundation";
import { PlatformUsageStrip, openPlatformUsageWindow, usePlatformUsage } from "@mote/ai-usage";

function readInitialPlatformFromUrl(): string {
  if (typeof window === "undefined") return "";
  return (new URLSearchParams(window.location.search).get("platform") ?? "").trim().toLowerCase();
}

/**
 * 任务栏快速切号浮窗：
 * 100% 消费 OverviewSnapshot + AccountProjection + PlatformBrandIcon，零硬编码平台名。
 */
export const TaskbarQuickSwitcherPopover: React.FC = () => {
  const env = useAppEnvironment();
  const store = useScopedStore(() => createAIStore(env.backend));
  const overview = useStore(store, (s) => s.overview);
  const busyAccountIds = useStore(store, (s) => s.busyAccountIds);
  const switchAccount = useStore(store, (s) => s.switchAccount);
  const refreshAll = useStore(store, (s) => s.refreshAll);

  const [selectedPlatform, setSelectedPlatform] = useState<string>(readInitialPlatformFromUrl);

  useEffect(() => {
    void store.getState().loadOverview();
    const unsubPopover = env.backend.subscribe("ai.popoverPlatform", (payload) => {
      const p = typeof payload?.platform === "string" ? payload.platform.trim().toLowerCase() : "";
      if (p) setSelectedPlatform(p);
    });
    const onKeyDown = (ev: KeyboardEvent) => {
      if (ev.key === "Escape" && !ev.defaultPrevented) {
        window.close();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => {
      unsubPopover();
      window.removeEventListener("keydown", onKeyDown);
    };
  }, [env.backend, store]);

  const platforms = overview?.platforms ?? [];
  const activeCard: OverviewPlatformCard | undefined = useMemo(() => {
    if (platforms.length === 0) return undefined;
    return platforms.find((p) => p.descriptor.id === selectedPlatform) ?? platforms[0];
  }, [platforms, selectedPlatform]);

  const currentPlatformId = activeCard?.descriptor.id ?? "";
  const usageCtrl = usePlatformUsage(
    env,
    activeCard?.descriptor.supportsUsage && currentPlatformId ? [currentPlatformId] : [],
  );
  const summaries = currentPlatformId ? usageCtrl.summariesByPlatform[currentPlatformId] ?? {} : {};

  if (!overview || !activeCard) {
    return (
      <div
        data-testid="taskbar-popover-loading"
        className="flex h-full w-full items-center justify-center p-4 text-xs"
        style={{ color: "var(--mote-text-tertiary)" }}
      >
        正在加载 AI 账号状态...
      </div>
    );
  }

  const { descriptor, accounts, activeAccountId, summary } = activeCard;
  const privacy = overview.globalSettings.privacyMode;
  const activeSummary = summary.activeAccount ? summaries[summary.activeAccount.id] : undefined;

  const handleSwitch = async (accountId: string) => {
    try {
      const res = await switchAccount({
        platform: descriptor.id,
        id: accountId,
        restartClient: overview.globalSettings.restartOnSwitch,
      });
      await store.getState().loadOverview();
      showMoteToast(res.message || `已切换至 ${res.accountLabel}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "切号失败");
    }
  };

  return (
    <div
      data-testid="taskbar-quick-switcher-popover"
      className="flex h-full w-full flex-col overflow-hidden text-xs"
      style={{ backgroundColor: "var(--mote-app-bg)", color: "var(--mote-text-primary)" }}
    >
      {/* 顶部平台切换条 */}
      <div
        className="flex items-center justify-between gap-1.5 px-3 py-2"
        style={{ backgroundColor: "var(--mote-surface)", borderBottom: "1px solid var(--mote-border)" }}
      >
        <div className="flex items-center gap-1 overflow-x-auto">
          {platforms.map((p) => {
            const active = p.descriptor.id === descriptor.id;
            return (
              <button
                key={p.descriptor.id}
                type="button"
                data-testid={`popover-tab-${p.descriptor.id}`}
                onClick={() => {
                  setSelectedPlatform(p.descriptor.id);
                  void env.backend.call("ai.setTaskbarPopoverPlatform", { platform: p.descriptor.id }).catch(() => {});
                }}
                className="inline-flex shrink-0 items-center gap-1 rounded-[8px] px-2 py-1 text-[11px] font-medium cursor-pointer"
                style={{
                  backgroundColor: active ? "var(--mote-accent-soft)" : "transparent",
                  color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                }}
              >
                <PlatformBrandIcon platformId={p.descriptor.id} descriptor={p.descriptor} size={13} />
                <span>{p.descriptor.shortName}</span>
              </button>
            );
          })}
        </div>

        <div className="flex shrink-0 items-center gap-0.5">
          <MoteButton
            size="sm"
            variant="ghost"
            icon={<RefreshCw size={12} />}
            title="刷新当前平台"
            onClick={() => void refreshAll(descriptor.id)}
          />
          {descriptor.supportsUsage && (
            <MoteButton
              size="sm"
              variant="ghost"
              icon={<Activity size={12} />}
              title="打开用量统计"
              onClick={() => void openPlatformUsageWindow(env, descriptor.id)}
            />
          )}
          <MoteButton
            size="sm"
            variant="ghost"
            icon={<ExternalLink size={12} />}
            title="打开主窗口"
            onClick={() => void env.backend.call("ai.focusMainWindow", { platform: descriptor.id })}
          />
        </div>
      </div>

      {/* 账号快速切换列表 */}
      <div className="flex flex-1 flex-col gap-2 overflow-y-auto p-3">
        {activeSummary && summary.activeAccount && (
          <PlatformUsageStrip
            platform={descriptor.id}
            accountId={summary.activeAccount.id}
            summary={activeSummary}
            currency={overview.globalSettings.displayCurrency || "USD"}
            onOpenUsage={() => void openPlatformUsageWindow(env, descriptor.id)}
          />
        )}

        {accounts.length === 0 ? (
          <div className="flex flex-1 flex-col items-center justify-center gap-2 py-8" style={{ color: "var(--mote-text-tertiary)" }}>
            <span>暂无 {descriptor.displayName} 托管账号</span>
            <MoteButton
              size="sm"
              variant="secondary"
              onClick={() => void env.backend.call("ai.focusMainWindow", { platform: descriptor.id })}
            >
              前往主窗口添加
            </MoteButton>
          </div>
        ) : (
          accounts.map((acc) => {
            const isActive = acc.id === activeAccountId;
            const isRec = summary.recommended?.id === acc.id && !isActive;
            const busy = Boolean(busyAccountIds[acc.id]);
            return (
              <div
                key={acc.id}
                data-testid={`popover-account-${acc.id}`}
                className="flex flex-col gap-1.5 rounded-[12px] p-2.5"
                style={{
                  backgroundColor: "var(--mote-surface)",
                  border: `1px solid ${isActive ? "var(--mote-accent)" : "var(--mote-border)"}`,
                }}
              >
                <div className="flex items-center justify-between gap-2">
                  <div className="flex min-w-0 items-center gap-1.5">
                    <span className="truncate font-semibold">{maskEmailOrIdentity(acc.title, privacy)}</span>
                    {isActive && <MoteBadge tone="accent">当前</MoteBadge>}
                    {isRec && (
                      <MoteBadge tone="success">
                        <Sparkles size={10} className="mr-0.5 inline" />
                        推荐
                      </MoteBadge>
                    )}
                    <MoteBadge tone={healthTone(acc.health)}>{healthLabel(acc.health)}</MoteBadge>
                  </div>
                  <MoteButton
                    size="sm"
                    variant={isActive ? "ghost" : "primary"}
                    disabled={busy}
                    icon={<ArrowRightLeft size={11} />}
                    onClick={() => void handleSwitch(acc.id)}
                  >
                    {isActive ? "重切" : "切换"}
                  </MoteButton>
                </div>

                {acc.quotaChips && acc.quotaChips.length > 0 ? (
                  <div className="grid grid-cols-2 gap-1.5">
                    {acc.quotaChips.slice(0, 2).map((chip, idx) => (
                      <div key={chip.key ?? `${chip.label}-${idx}`} className="flex flex-col gap-0.5">
                        <div className="flex items-center justify-between text-[10.5px]">
                          <span className="truncate" style={{ color: "var(--mote-text-tertiary)" }}>
                            {chip.label}
                          </span>
                          <span className="font-mono font-medium">{chip.valueText ?? `${chip.percentage}%`}</span>
                        </div>
                        <MoteProgressBar
                          percent={chip.percentage}
                          tone={!chip.tone || chip.tone === "neutral" ? "accent" : chip.tone}
                        />
                      </div>
                    ))}
                  </div>
                ) : (
                  <div className="text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
                    {acc.planLabel} · {acc.primaryMetric}
                  </div>
                )}
              </div>
            );
          })
        )}
      </div>
    </div>
  );
};
