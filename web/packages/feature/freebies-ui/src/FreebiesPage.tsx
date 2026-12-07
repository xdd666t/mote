import React, { useEffect, useState } from "react";
import { useAppEnvironment, useTraceState } from "@mote/app-desktop-ipc";
import { MoteBadge, MoteErrorBoundary, SplitWorkbenchLayout } from "@mote/core-design-system";
import { useScopedStore } from "@mote/core-foundation";
import { useOptionalMoteNavigation } from "@mote/core-navigation";
import { FreebiesTraceKeys } from "./generated/traceKeys";
import {
  FreebiesRadarIcon,
  KeyVaultIcon,
  OverviewIcon,
  ShieldPolicyIcon,
  TasksWorkshopIcon,
} from "./FreebiesIcons";
import { createFreebiesStore, FreebiesStoreContext } from "./store/freebiesStore";
import { OverviewStudio } from "./studios/OverviewStudio";
import { PolicyProxyStudio } from "./studios/PolicyProxyStudio";
import { RadarStudio } from "./studios/RadarStudio";
import { TasksStudio } from "./studios/TasksStudio";
import { VaultStudio } from "./studios/VaultStudio";
import type { FreebiesToolId, OfferItem } from "./types";

const VALID_TOOLS = new Set<FreebiesToolId>(["overview", "radar", "tasks", "vault", "policy"]);

const normalizeTool = (raw: string): FreebiesToolId =>
  VALID_TOOLS.has(raw as FreebiesToolId) ? (raw as FreebiesToolId) : "overview";

const TOOL_GROUPS: readonly {
  readonly title: string;
  readonly items: readonly { id: FreebiesToolId; label: string; icon: React.ReactNode }[];
}[] = [
  {
    title: "总览与情报",
    items: [
      { id: "overview", label: "今日签到总览", icon: <OverviewIcon size={15} /> },
      { id: "radar", label: "全网羊毛雷达", icon: <FreebiesRadarIcon size={15} /> },
    ],
  },
  {
    title: "自动化与资产",
    items: [
      { id: "tasks", label: "自动签到工坊", icon: <TasksWorkshopIcon size={15} /> },
      { id: "vault", label: "免费 Key 保险箱", icon: <KeyVaultIcon size={15} /> },
      { id: "policy", label: "风控与代理策略", icon: <ShieldPolicyIcon size={15} /> },
    ],
  },
];

const FreebiesWorkbenchInner: React.FC = () => {
  const env = useAppEnvironment();
  const nav = useOptionalMoteNavigation();
  const [tool, setTool] = useTraceState<FreebiesToolId>(
    FreebiesTraceKeys.freebiesActiveTool,
    normalizeTool,
  );
  const [draftTaskOffer, setDraftTaskOffer] = useState<OfferItem | null>(null);
  const [draftVaultOffer, setDraftVaultOffer] = useState<OfferItem | null>(null);

  const overview = FreebiesStoreContext.useSelector((s) => s.snapshot?.overview ?? null);
  const needsHumanCount = overview?.freebiesNeedsHuman ?? 0;

  useEffect(() => {
    const unsub = env.backend.subscribe("freebies.navigateTool", (payload) => {
      if (payload?.tool && VALID_TOOLS.has(payload.tool as FreebiesToolId)) {
        setTool(payload.tool as FreebiesToolId);
      }
    });
    return () => unsub();
  }, [env, setTool]);

  useEffect(() => {
    const relay = nav?.consumeRelay("freebies");
    if (!relay?.subTab) return;
    if (VALID_TOOLS.has(relay.subTab as FreebiesToolId)) {
      setTool(relay.subTab as FreebiesToolId);
    }
  }, [nav, nav?.pendingRelay, setTool]);

  const handleConvertOfferToTask = (offer: OfferItem) => {
    setDraftTaskOffer(offer);
    setTool("tasks");
  };

  const handleSaveOfferToVault = (offer: OfferItem) => {
    setDraftVaultOffer(offer);
    setTool("vault");
  };

  return (
    <SplitWorkbenchLayout
      sidebarWidthClass="w-[200px]"
      header={
        <>
          <div className="flex items-center gap-2 text-xs font-semibold">
            <span>羊毛雷达</span>
            <MoteBadge tone="accent">DPAPI 加密 · 错峰风控 · 隔离会话</MoteBadge>
            {needsHumanCount > 0 && (
              <MoteBadge tone="warning" dot>
                待人工验证 {needsHumanCount}
              </MoteBadge>
            )}
          </div>
          <span className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
            {overview
              ? `今日全站 ${overview.doneAllToday}/${overview.totalAllAccounts} · 在册羊毛 ${overview.activeOffersCount} 项 (≈¥${overview.totalCnyValue})`
              : "情报雷达 · 自动签到 · Key 保险箱"}
          </span>
        </>
      }
      sidebar={
        <div className="flex flex-col gap-3.5 p-2.5">
          {TOOL_GROUPS.map((group) => (
            <div key={group.title} className="flex flex-col gap-0.5">
              <span
                className="px-2.5 py-1 text-[10px] font-semibold uppercase tracking-wider"
                style={{ color: "var(--mote-text-tertiary)" }}
              >
                {group.title}
              </span>
              {group.items.map((item) => {
                const active = tool === item.id;
                const badgeCount =
                  item.id === "overview" && needsHumanCount > 0
                    ? needsHumanCount
                    : item.id === "radar" && (overview?.newOffersCount ?? 0) > 0
                      ? overview?.newOffersCount ?? 0
                      : 0;
                return (
                  <button
                    key={item.id}
                    type="button"
                    data-testid={`freebies-item-${item.id}`}
                    onClick={() => setTool(item.id)}
                    className="mote-focus-ring flex h-8 items-center justify-between gap-2 rounded-[9px] px-2.5 text-xs font-medium cursor-pointer transition-colors"
                    style={{
                      backgroundColor: active ? "var(--mote-accent-soft)" : "transparent",
                      color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                    }}
                  >
                    <span className="flex min-w-0 items-center gap-2">
                      <span className="shrink-0">{item.icon}</span>
                      <span className="truncate">{item.label}</span>
                    </span>
                    {badgeCount > 0 && (
                      <span
                        className="inline-flex h-4 min-w-[16px] shrink-0 items-center justify-center rounded-full px-1 font-mono text-[10px] font-semibold"
                        style={{
                          backgroundColor:
                            item.id === "overview"
                              ? "var(--mote-warning-soft)"
                              : "var(--mote-accent-soft-strong)",
                          color:
                            item.id === "overview"
                              ? "var(--mote-warning)"
                              : "var(--mote-accent)",
                        }}
                      >
                        {badgeCount}
                      </span>
                    )}
                  </button>
                );
              })}
            </div>
          ))}
        </div>
      }
    >
      <MoteErrorBoundary
        resetKey={tool}
        title="羊毛雷达子页渲染异常"
        description="当前视图遇到意外错误，可切换左侧其他视图或点击重试恢复。"
        fallbackActionLabel={tool !== "overview" ? "返回今日总览" : undefined}
        onFallbackAction={tool !== "overview" ? () => setTool("overview") : undefined}
      >
        {tool === "overview" && <OverviewStudio onJumpTool={setTool} />}
        {tool === "radar" && (
          <RadarStudio
            onCreateTaskFromOffer={handleConvertOfferToTask}
            onCreateVaultKeyFromOffer={handleSaveOfferToVault}
          />
        )}
        {tool === "tasks" && (
          <TasksStudio
            initialOffer={draftTaskOffer}
            onConsumeInitialOffer={() => setDraftTaskOffer(null)}
          />
        )}
        {tool === "vault" && (
          <VaultStudio
            initialOffer={draftVaultOffer}
            onConsumeInitialOffer={() => setDraftVaultOffer(null)}
          />
        )}
        {tool === "policy" && <PolicyProxyStudio />}
      </MoteErrorBoundary>
    </SplitWorkbenchLayout>
  );
};

export const FreebiesPage: React.FC = () => {
  const env = useAppEnvironment();
  const store = useScopedStore(() => createFreebiesStore(env));
  return (
    <FreebiesStoreContext.Provider store={store}>
      <FreebiesWorkbenchInner />
    </FreebiesStoreContext.Provider>
  );
};
