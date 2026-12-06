import React from "react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import {
  filterAndSortAntigravity,
  formatAntigravityTier,
  formatLiveQuotaTooltip,
  getEffectiveAntigravityQuota,
  maskIdentity,
  resolveAntigravityAlertAction,
  type AntigravityAccountRecord,
} from "@mote/aihub-core";
import {
  PlatformWorkbenchPage,
  type CompactAccountItem,
  type PlatformRowAdapterContext,
  type UnifiedTableRow,
} from "@mote/aihub-workbench";
import { AntigravityAccountCard } from "./AntigravityAccountCard";
import { AntigravityCliActionButton } from "./AntigravityCliActionButton";
import { AntigravityCliFloatingCard } from "./AntigravityCliFloatingCard";
import { useAgyCliController, type AgyCliController } from "./useAgyCliInstaller";
import "./AntigravityDetailBody";

function makeAntigravityCompactAdapter(agyCli: AgyCliController) {
  return (
    a: AntigravityAccountRecord,
    { wb, isActive, refreshing }: PlatformRowAdapterContext,
  ): CompactAccountItem => {
    const eff = getEffectiveAntigravityQuota(a.quota?.buckets, wb.nowMs);
    const chips = eff.buckets.slice(0, 3).map(({ bucket, effective }) => ({
      label: bucket.label.replace(/\s*·\s*/g, " "),
      pct: effective.percentage,
      hint: effective.resetLabel,
      tooltip: formatLiveQuotaTooltip(effective.live),
    }));
    const rawAction = resolveAntigravityAlertAction(a, {
      agyCliReady: agyCli.ready,
      agyCliInstalling: agyCli.busy,
      hasInstallHandler: true,
    });
    const cliAction = rawAction && rawAction.kind !== "reauth" ? rawAction : null;
    return {
      platform: "antigravity",
      id: a.id,
      title: maskIdentity(a.email || a.displayName, wb.privacy),
      rawIdentity: a.email || a.displayName || a.id,
      planLabel: formatAntigravityTier(a.quota?.subscriptionTier),
      isActive,
      chips,
      warning: a.disabled
        ? a.disabledReason || "已失效"
        : a.requiresReauth || a.quota?.isForbidden
          ? a.quotaError || "需验证"
          : a.quotaError,
      alertAction: cliAction ? (
        <AntigravityCliActionButton
          action={cliAction}
          testIdPrefix="compact"
          accountId={a.id}
          isRefreshing={refreshing}
          onInstall={() => void agyCli.installOrReveal()}
          onRefresh={() => void wb.store.getState().refreshAccount("antigravity", a.id, true)}
        />
      ) : undefined,
      canRefresh: !a.pendingOAuth,
    };
  };
}

function makeAntigravityTableAdapter(agyCli: AgyCliController) {
  return (
    a: AntigravityAccountRecord,
    { wb, isActive, groupName, refreshing }: PlatformRowAdapterContext,
  ): UnifiedTableRow => {
    const q = a.quota;
    const eff = getEffectiveAntigravityQuota(q?.buckets, wb.nowMs);
    const summary =
      eff.buckets.length > 0
        ? eff.buckets
            .slice(0, 2)
            .map(({ bucket, effective }) => `${bucket.label} ${effective.percentage}%`)
            .join(" · ")
        : a.pendingOAuth
          ? "待 OAuth 授权"
          : q?.isForbidden
            ? "需账号验证"
            : "待刷新";
    const rawAction = resolveAntigravityAlertAction(a, {
      agyCliReady: agyCli.ready,
      agyCliInstalling: agyCli.busy,
      hasInstallHandler: true,
    });
    const cliAction = rawAction && rawAction.kind !== "reauth" ? rawAction : null;
    const agTips = eff.buckets
      .map(({ bucket, effective }) => {
        const tip = formatLiveQuotaTooltip(effective.live);
        return tip ? `${bucket.label}: ${tip}` : "";
      })
      .filter(Boolean)
      .join("\n");
    return {
      platform: "antigravity",
      id: a.id,
      title: maskIdentity(a.email || a.displayName, wb.privacy),
      rawIdentity: a.email || a.displayName || a.id,
      groupName,
      tags: a.tags,
      planLabel: formatAntigravityTier(q?.subscriptionTier),
      quotaSummary: summary,
      quotaTooltip: agTips || undefined,
      quotaPercent: eff.minPercentage >= 0 ? eff.minPercentage : undefined,
      resetHint: eff.buckets[0]?.effective.resetLabel,
      statusWarn: a.disabled
        ? a.disabledReason || "已失效"
        : a.requiresReauth || q?.isForbidden
          ? a.quotaError || "需验证"
          : a.quotaError,
      alertAction: cliAction ? (
        <AntigravityCliActionButton
          action={cliAction}
          testIdPrefix="table"
          accountId={a.id}
          isRefreshing={refreshing}
          onInstall={() => void agyCli.installOrReveal()}
          onRefresh={() => void wb.store.getState().refreshAccount("antigravity", a.id, true)}
        />
      ) : undefined,
      isActive,
      canRefresh: !a.pendingOAuth,
    };
  };
}

export const AntigravityPage: React.FC = () => {
  const env = useAppEnvironment();
  const agyCli = useAgyCliController(env, { enabled: true });

  return (
    <PlatformWorkbenchPage<AntigravityAccountRecord>
      platform="antigravity"
      selectFilteredAccounts={(snap, criteria) =>
        filterAndSortAntigravity(snap.antigravityAccounts, criteria)
      }
      toCompactItem={makeAntigravityCompactAdapter(agyCli)}
      toTableRow={makeAntigravityTableAdapter(agyCli)}
      renderCard={(acc, ctx) => (
        <AntigravityAccountCard
          account={acc}
          groupName={ctx.groupName}
          isActive={ctx.isActive}
          selected={ctx.selected}
          isRefreshing={ctx.busyRefresh}
          isSwitching={ctx.busySwitch}
          privacyMode={ctx.wb.privacy}
          restartOnSwitch={ctx.wb.settings.restartOnSwitch}
          sortable={ctx.sortable}
          nowMs={ctx.wb.nowMs}
          agyCliInstalling={agyCli.busy}
          agyCliReady={agyCli.ready}
          usageSummary={ctx.usageSummary}
          usageCurrency={ctx.usageCurrency}
          usageFxRate={ctx.usageFxRate}
          onOpenUsage={() => ctx.onOpenUsage(ctx.usageSummary?.accountKey || acc.email || acc.id)}
          onToggleSelect={ctx.onToggleSelect}
          onCopyIdentity={() => ctx.onCopyIdentity(acc.email || acc.displayName || acc.id)}
          onOpenDetail={() => ctx.onOpenDetail("all")}
          onOpenModels={() => ctx.onOpenDetail("models")}
          onSwitch={ctx.onSwitch}
          onOpenLaunchOptions={() => ctx.onOpenLaunchOptions(acc.email || acc.displayName || acc.id)}
          onRefresh={ctx.onRefresh}
          onReauth={ctx.onReauth}
          onInstallAgyCli={() => void agyCli.installOrReveal()}
          onOpenValidation={ctx.onOpenExternal}
          onCopyValidation={(url) =>
            ctx.onCopyText(url, "验证链接（可粘贴到其他浏览器打开）")
          }
          onExport={() => ctx.onExport(acc.email || acc.displayName || acc.id)}
          onEdit={ctx.onEdit}
          onDelete={() => ctx.onDelete(acc.email || acc.displayName || acc.id)}
        />
      )}
      renderFloatingExtra={(wb) => (
        <AntigravityCliFloatingCard
          visible
          controller={agyCli}
          onPickManualPath={() => wb.store.getState().pickClientExecutable("Antigravity CLI (agy)")}
          onSaveManualPath={async (exePath) => {
            await wb.store.getState().updateSettings({
              customClientPaths: {
                ...(wb.settings.customClientPaths ?? {}),
                antigravity_cli: exePath,
              },
            });
          }}
          onCopyText={(text, lbl) => wb.store.getState().copyText(text, lbl)}
          onRefreshAfterInstall={async () => {
            const activeId = wb.activeIds.antigravity;
            await (activeId
              ? wb.store.getState().refreshAccount("antigravity", activeId, true)
              : wb.store.getState().refreshAll("antigravity", false));
          }}
        />
      )}
    />
  );
};
