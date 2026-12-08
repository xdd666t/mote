import React, { useEffect, useMemo, useState } from "react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { MoteConfirmDialog, showMoteToast } from "@mote/core-design-system";
import {
  AIStoreContext,
  DefaultGlobalAISettings,
  applyAITraceUpdates,
  createAIStore,
  getAIPlatformPlugin,
  getAllAIPlatformPlugins,
  hydrateAITraceState,
  maskIdentity,
  useAIStore,
  useOptionalAIStoreApi,
  type CheckinLogRecord,
  type ClientStatus,
  type DeviceFingerprintProfile,
  type ManagedInstance,
  type ProxyBindingConfig,
  type ProxyProbeResult,
  type ProxyProfileView,
} from "@mote/ai-sdk";
import { ProgressBanner } from "./components/ProgressBanner";
import type { FingerprintProfileInput } from "./dialogs/FingerprintVaultDialog";
import type { ManagedInstanceForm } from "./dialogs/InstanceEditorDialog";
import type { ProxyProfileInput } from "./dialogs/ProxyPoolDialog";

const AccountDetailDialog = React.lazy(() => import("./dialogs/AccountDetailDialog").then((m) => ({ default: m.AccountDetailDialog })));
const AccountLaunchDialog = React.lazy(() => import("./dialogs/AccountLaunchDialog").then((m) => ({ default: m.AccountLaunchDialog })));
const AccountMetaDialog = React.lazy(() => import("./dialogs/AccountMetaDialog").then((m) => ({ default: m.AccountMetaDialog })));
const AIHubSettingsDialog = React.lazy(() => import("./dialogs/AIHubSettingsDialog").then((m) => ({ default: m.AIHubSettingsDialog })));
const BackupExportDialog = React.lazy(() => import("./dialogs/BackupExportDialog").then((m) => ({ default: m.BackupExportDialog })));
const FingerprintVaultDialog = React.lazy(() => import("./dialogs/FingerprintVaultDialog").then((m) => ({ default: m.FingerprintVaultDialog })));
const GroupTagManagerDialog = React.lazy(() => import("./dialogs/GroupTagManagerDialog").then((m) => ({ default: m.GroupTagManagerDialog })));
const ImportWizardDialog = React.lazy(() => import("./dialogs/ImportWizardDialog").then((m) => ({ default: m.ImportWizardDialog })));
const InstanceEditorDialog = React.lazy(() => import("./dialogs/InstanceEditorDialog").then((m) => ({ default: m.InstanceEditorDialog })));
const LocalUsageScanDialog = React.lazy(() => import("./dialogs/LocalUsageScanDialog").then((m) => ({ default: m.LocalUsageScanDialog })));
const ProxyPoolDialog = React.lazy(() => import("./dialogs/ProxyPoolDialog").then((m) => ({ default: m.ProxyPoolDialog })));
const QuotaRefreshStrategyDialog = React.lazy(() => import("./dialogs/QuotaRefreshStrategyDialog").then((m) => ({ default: m.QuotaRefreshStrategyDialog })));
const RecycleBinDialog = React.lazy(() => import("./dialogs/RecycleBinDialog").then((m) => ({ default: m.RecycleBinDialog })));
const SwitchHistoryDialog = React.lazy(() => import("./dialogs/SwitchHistoryDialog").then((m) => ({ default: m.SwitchHistoryDialog })));

const AIProgressBannerHost: React.FC = () => {
  const progress = useAIStore((s) => s.progress);
  const privacyMode = useAIStore((s) => s.overview?.globalSettings.privacyMode ?? false);
  const clearProgress = useAIStore((s) => s.clearProgress);

  return (
    <div className="pointer-events-none fixed bottom-4 right-4 z-40 flex flex-col items-end gap-2">
      <ProgressBanner progress={progress} privacyMode={privacyMode} onDismiss={clearProgress} />
    </div>
  );
};

export const AIWorkbenchDialogsHost: React.FC = () => {
  const activeDialog = useAIStore((s) => s.activeDialog);
  if (!activeDialog) return null;
  return (
    <React.Suspense fallback={null}>
      <AIWorkbenchDialogsHostInner />
    </React.Suspense>
  );
};

const AIWorkbenchDialogsHostInner: React.FC = () => {
  const env = useAppEnvironment();
  const activeDialog = useAIStore((s) => s.activeDialog);
  const closeDialog = useAIStore((s) => s.closeDialog);
  const openDialog = useAIStore((s) => s.openDialog);
  const overview = useAIStore((s) => s.overview);
  const platforms = useAIStore((s) => s.platforms);
  const busySwitchKey = useAIStore((s) => s.busySwitchKey);
  const loadPlatform = useAIStore((s) => s.loadPlatform);
  const loadOverview = useAIStore((s) => s.loadOverview);
  const switchAccount = useAIStore((s) => s.switchAccount);
  const deleteAccounts = useAIStore((s) => s.deleteAccounts);
  const updateAccountMeta = useAIStore((s) => s.updateAccountMeta);
  const updateGlobalSettings = useAIStore((s) => s.updateGlobalSettings);
  const updatePlatformSettings = useAIStore((s) => s.updatePlatformSettings);
  const recomputeLiveQuota = useAIStore((s) => s.recomputeLiveQuota);
  const setAccountProxy = useAIStore((s) => s.setAccountProxy);
  const setAccountFingerprint = useAIStore((s) => s.setAccountFingerprint);
  const upsertGroup = useAIStore((s) => s.upsertGroup);
  const deleteGroup = useAIStore((s) => s.deleteGroup);
  const upsertTag = useAIStore((s) => s.upsertTag);
  const deleteTag = useAIStore((s) => s.deleteTag);
  const performCheckinAll = useAIStore((s) => s.performCheckinAll);

  const [nowMs, setNowMs] = useState(() => Date.now());
  useEffect(() => {
    const timer = setInterval(() => setNowMs(Date.now()), 30_000);
    return () => clearInterval(timer);
  }, []);

  // 打开弹窗时自动补齐尚未加载的平台快照，避免从 AI 总览直达设置/策略/详情/编辑/多开时出现空表单或空白页
  const dialogPlatform = activeDialog && "platform" in activeDialog ? activeDialog.platform : undefined;
  useEffect(() => {
    if (!activeDialog) return;
    if (
      activeDialog.kind === "settings" ||
      activeDialog.kind === "refresh_strategy" ||
      activeDialog.kind === "group_tags"
    ) {
      // 优先仅补齐有账号或已检测到客户端的平台，避免无意义发起 16 路并发全平台 RPC 风暴
      const relevantIds =
        overview?.platforms
          ?.filter((c) => c.summary.total > 0 || c.client.detected || (c.groups?.length ?? 0) > 0)
          .map((c) => c.descriptor.id) ?? [];
      const ids =
        relevantIds.length > 0
          ? relevantIds
          : (overview?.catalog?.map((c) => c.id) ?? getAllAIPlatformPlugins().map((p) => p.id));
      for (const pid of ids) {
        if (!platforms[pid]) {
          void loadPlatform(pid);
        }
      }
    } else if (
      dialogPlatform &&
      (activeDialog.kind === "detail" ||
        activeDialog.kind === "meta" ||
        activeDialog.kind === "launch" ||
        activeDialog.kind === "instance_editor" ||
        activeDialog.kind === "proxies" ||
        activeDialog.kind === "import")
    ) {
      if (!platforms[dialogPlatform]) {
        void loadPlatform(dialogPlatform);
      }
    }
  }, [activeDialog?.kind, dialogPlatform, overview?.catalog]);

  // 代理/指纹弹窗按需加载
  const [proxyProfiles, setProxyProfiles] = useState<readonly ProxyProfileView[]>([]);
  const [fpProfiles, setFpProfiles] = useState<readonly DeviceFingerprintProfile[]>([]);
  useEffect(() => {
    if (!activeDialog) return;
    if (activeDialog.kind === "proxies") {
      void env.backend
        .call("ai.listProxyProfiles", {})
        .then((res) => setProxyProfiles(Array.isArray(res) ? (res as unknown as ProxyProfileView[]) : []))
        .catch(() => {});
    } else if (activeDialog.kind === "fingerprints") {
      void env.backend
        .call("ai.listFingerprintProfiles", {})
        .then((res) =>
          setFpProfiles(Array.isArray(res) ? (res as unknown as DeviceFingerprintProfile[]) : []),
        )
        .catch(() => {});
    }
  }, [activeDialog?.kind, env.backend]);

  const allGroups = useMemo(() => {
    const seen = new Set<string>();
    const out = [];
    for (const snap of Object.values(platforms)) {
      for (const g of snap.groups ?? []) {
        if (seen.has(g.id)) continue;
        seen.add(g.id);
        out.push(g);
      }
    }
    return out;
  }, [platforms]);

  const allTags = useMemo(() => {
    const seen = new Set<string>();
    const out = [];
    for (const snap of Object.values(platforms)) {
      for (const t of snap.tags ?? []) {
        if (seen.has(t.id)) continue;
        seen.add(t.id);
        out.push(t);
      }
    }
    return out;
  }, [platforms]);

  const tagUsageCountsByPlatform = useMemo(() => {
    const out: Record<string, Record<string, number>> = {};
    for (const [pid, snap] of Object.entries(platforms)) {
      const counts: Record<string, number> = {};
      for (const t of snap.tags ?? []) {
        if (t.platform === pid && !(t.name in counts)) counts[t.name] = 0;
      }
      for (const acc of snap.accounts ?? []) {
        for (const tg of acc.tags ?? []) {
          if (tg) counts[tg] = (counts[tg] ?? 0) + 1;
        }
      }
      out[pid] = counts;
    }
    return out;
  }, [platforms]);

  const platformSettingsByPlatform = useMemo(() => {
    const out: Record<string, Record<string, unknown>> = {};
    for (const [pid, snap] of Object.entries(platforms)) {
      out[pid] = (snap.platformSettings ?? {}) as Record<string, unknown>;
    }
    return out;
  }, [platforms]);

  const allClients = useMemo<ClientStatus[]>(() => {
    const out: ClientStatus[] = [];
    const seen = new Set<string>();
    for (const snap of Object.values(platforms)) {
      if (snap.client && !seen.has(snap.platform)) {
        seen.add(snap.platform);
        out.push(snap.client);
      }
    }
    for (const card of overview?.platforms ?? []) {
      const pid = card.descriptor.id;
      if (card.client && !seen.has(pid)) {
        seen.add(pid);
        out.push(card.client);
      }
    }
    return out;
  }, [platforms, overview?.platforms]);

  if (!activeDialog) return null;

  const globalSettings = overview?.globalSettings ?? DefaultGlobalAISettings;
  const privacy = globalSettings.privacyMode;
  const catalog = overview?.catalog ?? [];
  const platformId = "platform" in activeDialog ? activeDialog.platform : undefined;
  const snapshot = platformId ? platforms[platformId] : undefined;
  const accountId = "accountId" in activeDialog ? activeDialog.accountId : undefined;
  const account =
    snapshot && accountId ? snapshot.accounts.find((a) => a.id === accountId) : undefined;

  const copyText = (text: string, label = "内容") => {
    void env.backend
      .call("host.writeClipboard", { text })
      .then(() => showMoteToast(`已复制${label}`))
      .catch(() => showMoteToast("复制失败"));
  };

  const openExternal = (url: string) => {
    void env.backend.call("host.openExternal", { url }).catch(() => {
      showMoteToast("无法打开外部链接");
    });
  };

  const openPath = (p: string) => {
    void env.backend.call("host.openPath", { path: p }).catch(() => {
      showMoteToast("无法打开路径");
    });
  };

  const pickClientExe = async (label: string): Promise<string | null> => {
    try {
      const res = await env.backend.call("host.pickFile", { title: `选择 ${label} 可执行文件` });
      return res?.path ?? null;
    } catch {
      return null;
    }
  };

  const pickDirectory = async (title: string): Promise<string | null> => {
    try {
      const res = await env.backend.call("host.pickDirectory", { title });
      return res?.path ?? null;
    } catch {
      return null;
    }
  };

  switch (activeDialog.kind) {
    case "import":
      return (
        <ImportWizardDialog
          open
          platform={activeDialog.platform}
          initialTab={activeDialog.initialTab}
          snapshot={snapshot}
          onClose={closeDialog}
        />
      );
    case "export":
      return (
        <BackupExportDialog
          open
          initialTab={activeDialog.initialTab}
          platform={activeDialog.platform}
          accountIds={activeDialog.accountIds}
          singleAccountLabel={activeDialog.singleAccountLabel}
          onClose={closeDialog}
        />
      );
    case "detail": {
      const groupName = account?.groupId
        ? snapshot?.groups.find((g) => g.id === account.groupId)?.name
        : undefined;
      return (
        <AccountDetailDialog
          open
          account={account}
          section={activeDialog.section ?? "all"}
          groupName={groupName}
          privacyMode={privacy}
          nowMs={nowMs}
          onClose={closeDialog}
          onCopyText={copyText}
          onOpenExternal={openExternal}
          onOpenEdit={() => {
            if (!account) return;
            openDialog({ kind: "meta", platform: account.platform, accountId: account.id });
          }}
        />
      );
    }
    case "meta": {
      const fallbackTags = platformId
        ? Object.keys(tagUsageCountsByPlatform[platformId] ?? {})
        : [];
      return (
        <AccountMetaDialog
          open
          account={account}
          groups={snapshot?.groups ?? allGroups}
          tags={snapshot?.tags ?? allTags}
          fallbackTags={fallbackTags}
          proxyProfiles={snapshot?.proxyProfiles ?? proxyProfiles}
          fingerprintProfiles={snapshot?.fingerprintProfiles ?? fpProfiles}
          accountProxy={account ? snapshot?.accountProxies?.[account.id] : undefined}
          accountFingerprintId={account ? snapshot?.accountFingerprints?.[account.id] : undefined}
          onClose={closeDialog}
          onSaveMeta={async (notes, tags, groupId) => {
            if (!account) return false;
            try {
              await updateAccountMeta(account.platform, account.id, { notes, tags, groupId });
              showMoteToast("账号资料已保存");
              return true;
            } catch (err) {
              showMoteToast(err instanceof Error ? err.message : "保存资料失败");
              return false;
            }
          }}
          onSaveAccountProxy={async (plat, id, binding) => {
            try {
              await setAccountProxy(plat, id, binding);
              return true;
            } catch (err) {
              showMoteToast(err instanceof Error ? err.message : "保存代理绑定失败");
              return false;
            }
          }}
          onSaveAccountFingerprint={async (plat, id, fpId) => {
            try {
              await setAccountFingerprint(plat, id, fpId);
              return true;
            } catch (err) {
              showMoteToast(err instanceof Error ? err.message : "保存设备指纹绑定失败");
              return false;
            }
          }}
          onCreateTag={async (plat, name) => {
            try {
              await upsertTag(plat, name);
              return name;
            } catch {
              return null;
            }
          }}
          onOpenTagManager={() =>
            openDialog({
              kind: "group_tags",
              platform: account?.platform ?? catalog[0]?.id ?? "",
              initialTab: "tags",
            })
          }
        />
      );
    }
    case "launch":
      return (
        <AccountLaunchDialog
          target={{
            platform: activeDialog.platform,
            accountId: activeDialog.accountId,
            accountLabel:
              activeDialog.accountLabel ||
              account?.projection.title ||
              account?.identity ||
              activeDialog.accountId,
          }}
          traceManager={env.traceManager}
          client={snapshot?.client}
          settings={globalSettings}
          platformSettings={snapshot?.platformSettings}
          busy={busySwitchKey === `${activeDialog.platform}:${activeDialog.accountId}`}
          onClose={closeDialog}
          onExecuteSwitch={async (opts) => {
            try {
              const res = await switchAccount(opts);
              showMoteToast(res.message || `已切换至 ${res.accountLabel}`);
              return true;
            } catch (err) {
              showMoteToast(err instanceof Error ? err.message : "切号失败");
              return false;
            }
          }}
          onPickClientExe={pickClientExe}
          onPickDirectory={pickDirectory}
          onSaveCustomPath={async (pathKey, exePath) => {
            await updateGlobalSettings({
              ...globalSettings,
              customClientPaths: {
                ...(globalSettings.customClientPaths ?? {}),
                [pathKey]: exePath,
              },
            });
            await loadPlatform(activeDialog.platform);
          }}
          onCopyText={(t, lbl) => copyText(t, lbl)}
        />
      );
    case "delete_confirm": {
      const platLabel =
        getAIPlatformPlugin(activeDialog.platform)?.displayName ?? activeDialog.platform;
      return (
        <MoteConfirmDialog
          open
          title="移入加密回收站"
          description={`确定将 ${platLabel}「${maskIdentity(activeDialog.label, privacy)}」移入加密回收站吗？凭据副本将被保留，可随时在回收站无损恢复，不会影响本机官方客户端登录文件。`}
          confirmLabel="移入回收站"
          danger
          onCancel={closeDialog}
          onConfirm={() => {
            closeDialog();
            void deleteAccounts(activeDialog.platform, activeDialog.ids)
              .then(() => showMoteToast("已移入加密回收站"))
              .catch((err) => showMoteToast(err instanceof Error ? err.message : "移入回收站失败"));
          }}
        />
      );
    }
    case "group_tags":
      return (
        <GroupTagManagerDialog
          open
          initialPlatform={activeDialog.platform}
          initialTab={activeDialog.initialTab}
          traceManager={env.traceManager}
          groups={allGroups}
          tags={allTags}
          tagUsageCountsByPlatform={tagUsageCountsByPlatform}
          onClose={closeDialog}
          onUpsertGroup={async (plat, name, id) => {
            try {
              await upsertGroup(plat, name, id);
              return true;
            } catch (err) {
              showMoteToast(err instanceof Error ? err.message : "保存分组失败");
              return false;
            }
          }}
          onDeleteGroup={async (plat, id) => {
            try {
              await deleteGroup(plat, id);
              showMoteToast("分组已删除");
            } catch (err) {
              showMoteToast(err instanceof Error ? err.message : "删除分组失败");
            }
          }}
          onUpsertTag={async (plat, name, id) => {
            try {
              await upsertTag(plat, name, id);
              return name;
            } catch (err) {
              showMoteToast(err instanceof Error ? err.message : "保存标签失败");
              return null;
            }
          }}
          onDeleteTag={async (plat, id) => {
            try {
              await deleteTag(plat, id);
              showMoteToast("标签已删除");
            } catch (err) {
              showMoteToast(err instanceof Error ? err.message : "删除标签失败");
            }
          }}
        />
      );
    case "recycle":
      return (
        <RecycleBinDialog
          open
          initialPlatform={activeDialog.platform}
          privacyMode={privacy}
          onClose={closeDialog}
        />
      );
    case "history":
      return (
        <SwitchHistoryDialog
          open
          initialPlatform={activeDialog.platform}
          privacyMode={privacy}
          onClose={closeDialog}
        />
      );
    case "settings":
      return (
        <AIHubSettingsDialog
          open
          initialTab={activeDialog.initialTab}
          initialCheckinPlatform={activeDialog.platform}
          traceManager={env.traceManager}
          settings={globalSettings}
          catalog={catalog}
          clients={allClients}
          platformSettingsByPlatform={platformSettingsByPlatform}
          onClose={closeDialog}
          onSaveGlobal={async (next) => {
            await updateGlobalSettings(next);
            showMoteToast("全局设置已保存");
          }}
          onSavePlatformSettings={async (plat, next) => {
            await updatePlatformSettings(plat, next);
          }}
          onOpenRefreshStrategy={() => {
            openDialog({ kind: "refresh_strategy", scope: activeDialog.platform || "all" });
          }}
          onPickClientExe={pickClientExe}
          onPickDirectory={pickDirectory}
          onCheckinAllPlatform={async (plat) => {
            const log = await performCheckinAll(plat, "manual");
            showMoteToast(
              `签到完成：新签 ${log.successCount} · 已签 ${log.alreadyCheckedCount} · 失败 ${log.failedCount}`,
            );
          }}
          onListCheckinLogs={async (plat) => {
            const list = await env.backend.call("ai.listCheckinLogs", { platform: plat });
            return Array.isArray(list) ? (list as unknown as CheckinLogRecord[]) : [];
          }}
          onClearCheckinLogs={async (plat) => {
            const res = await env.backend.call("ai.clearCheckinLogs", { platform: plat });
            return Boolean(res?.ok);
          }}
        />
      );
    case "refresh_strategy":
      return (
        <QuotaRefreshStrategyDialog
          open
          initialPlatform={activeDialog.scope}
          traceManager={env.traceManager}
          catalog={catalog}
          settings={globalSettings}
          platformSettingsByPlatform={platformSettingsByPlatform}
          liveQuotaLogPath={overview?.liveQuotaLogPath}
          onClose={closeDialog}
          onSaveGlobal={async (next) => {
            await updateGlobalSettings(next);
          }}
          onSavePlatformSettings={async (plat, next) => {
            await updatePlatformSettings(plat, next);
          }}
          onAfterSaveRecompute={() => void recomputeLiveQuota().catch(() => {})}
          onOpenPath={openPath}
          onCopyText={copyText}
        />
      );
    case "proxies": {
      const targetPlat = activeDialog.platform || catalog[0]?.id || getAllAIPlatformPlugins()[0]?.id || "";
      return (
        <ProxyPoolDialog
          open
          platform={targetPlat}
          proxyProfiles={proxyProfiles}
          platformDefaultProxy={platforms[targetPlat]?.platformProxy}
          onClose={closeDialog}
          onUpsertProxy={async (input: ProxyProfileInput) => {
            const res = (await env.backend.call(
              "ai.upsertProxyProfile",
              input as unknown as Record<string, unknown>,
            )) as unknown as ProxyProfileView;
            const list = await env.backend.call("ai.listProxyProfiles", {});
            setProxyProfiles(Array.isArray(list) ? (list as unknown as ProxyProfileView[]) : []);
            return res;
          }}
          onDeleteProxy={async (id) => {
            await env.backend.call("ai.deleteProxyProfile", { id });
            const list = await env.backend.call("ai.listProxyProfiles", {});
            setProxyProfiles(Array.isArray(list) ? (list as unknown as ProxyProfileView[]) : []);
            return true;
          }}
          onProbeProxy={async (id) => {
            const res = (await env.backend.call("ai.probeProxyProfile", {
              id,
            })) as unknown as ProxyProbeResult;
            const list = await env.backend.call("ai.listProxyProfiles", {});
            setProxyProfiles(Array.isArray(list) ? (list as unknown as ProxyProfileView[]) : []);
            return res;
          }}
          onProbeAllProxies={async () => {
            const res = (await env.backend.call("ai.probeAllProxies", {})) as unknown as Record<
              string,
              ProxyProbeResult
            >;
            const list = await env.backend.call("ai.listProxyProfiles", {});
            setProxyProfiles(Array.isArray(list) ? (list as unknown as ProxyProfileView[]) : []);
            return res;
          }}
          onSetPlatformDefaultProxy={async (plat, proxy: ProxyBindingConfig) => {
            await env.backend.call("ai.setPlatformProxy", {
              platform: plat,
              binding: proxy as unknown as Record<string, unknown>,
            });
            await loadOverview();
            return true;
          }}
        />
      );
    }
    case "fingerprints": {
      const defaultPlat = catalog[0]?.id ?? getAllAIPlatformPlugins()[0]?.id ?? "";
      return (
        <FingerprintVaultDialog
          open
          platform={defaultPlat}
          profiles={fpProfiles}
          onClose={closeDialog}
          onGenerate={async (name, platformHint) => {
            const res = (await env.backend.call("ai.generateFingerprint", {
              name,
              platformHint,
            })) as unknown as DeviceFingerprintProfile;
            const list = await env.backend.call("ai.listFingerprintProfiles", {});
            setFpProfiles(
              Array.isArray(list) ? (list as unknown as DeviceFingerprintProfile[]) : [],
            );
            return res;
          }}
          onCaptureHost={async (plat, name) => {
            const res = (await env.backend.call("ai.captureHostFingerprint", {
              platform: plat,
              name,
            })) as unknown as DeviceFingerprintProfile;
            const list = await env.backend.call("ai.listFingerprintProfiles", {});
            setFpProfiles(
              Array.isArray(list) ? (list as unknown as DeviceFingerprintProfile[]) : [],
            );
            return res;
          }}
          onUpsert={async (input: FingerprintProfileInput) => {
            const res = (await env.backend.call(
              "ai.upsertFingerprint",
              input as unknown as Record<string, unknown>,
            )) as unknown as DeviceFingerprintProfile;
            const list = await env.backend.call("ai.listFingerprintProfiles", {});
            setFpProfiles(
              Array.isArray(list) ? (list as unknown as DeviceFingerprintProfile[]) : [],
            );
            return res;
          }}
          onDelete={async (id) => {
            await env.backend.call("ai.deleteFingerprint", { id });
            const list = await env.backend.call("ai.listFingerprintProfiles", {});
            setFpProfiles(
              Array.isArray(list) ? (list as unknown as DeviceFingerprintProfile[]) : [],
            );
            return true;
          }}
          onCopyText={(t, lbl) => copyText(t, lbl)}
        />
      );
    }
    case "usage_recovery":
      return (
        <LocalUsageScanDialog
          open
          scope={activeDialog.scope ?? "all"}
          privacyMode={privacy}
          onClose={closeDialog}
          onCompleted={() => {
            void loadOverview();
          }}
        />
      );
    case "instance_editor": {
      const editingInst =
        snapshot && activeDialog.instanceId
          ? snapshot.instances.find((i) => i.id === activeDialog.instanceId) ?? null
          : null;
      const accountOptions = (snapshot?.accounts ?? []).map((a) => ({
        id: a.id,
        label: maskIdentity(a.projection.title || a.identity || a.id, privacy),
      }));
      const platLabel = getAIPlatformPlugin(activeDialog.platform)?.displayName ?? activeDialog.platform;
      return (
        <InstanceEditorDialog
          open
          platform={activeDialog.platform}
          traceManager={env.traceManager}
          editingInstance={editingInst}
          defaultName={`${platLabel} 实例 ${(snapshot?.instances.length ?? 0) + 1}`}
          accountOptions={accountOptions}
          proxyProfiles={snapshot?.proxyProfiles ?? []}
          fingerprintProfiles={snapshot?.fingerprintProfiles ?? []}
          onClose={closeDialog}
          onSave={async (form: ManagedInstanceForm) => {
            const saved = (await env.backend.call(
              "ai.upsertInstance",
              form as unknown as Record<string, unknown>,
            )) as unknown as ManagedInstance;
            await loadPlatform(activeDialog.platform);
            showMoteToast(form.id ? "实例配置已更新" : "已创建多开实例");
            return saved;
          }}
          onPickDirectory={pickDirectory}
          onProbeProxyBinding={async (plat, bindAccountId, proxy) =>
            (await env.backend.call("ai.probeProxyBinding", {
              platform: plat,
              bindAccountId,
              binding: proxy as unknown as Record<string, unknown>,
            })) as unknown as ProxyProbeResult
          }
          onOpenProxyPool={() => openDialog({ kind: "proxies", platform: activeDialog.platform })}
          onOpenFingerprintVault={() => openDialog({ kind: "fingerprints" })}
        />
      );
    }
    default:
      return null;
  }
};

/**
 * 挂载在 desktop-app 根部的 AI 运行时容器：
 * 持有作用域化的 AIStore（Zustand Vanilla Store + SSE 订阅生命周期），并统一托管进度悬浮卡与全部工作台弹窗。
 */
export const AIRuntimeProvider: React.FC<{ readonly children: React.ReactNode }> = ({
  children,
}) => {
  const env = useAppEnvironment();
  const store = useMemo(() => createAIStore(env.backend), [env.backend]);

  useEffect(() => {
    hydrateAITraceState(store, env.traceManager);
    const unsubLocalTrace =
      typeof env.traceManager.subscribePrefix === "function"
        ? env.traceManager.subscribePrefix("ai.", () => {
            hydrateAITraceState(store, env.traceManager);
          })
        : typeof env.traceManager.subscribe === "function"
          ? env.traceManager.subscribe(() => {
              hydrateAITraceState(store, env.traceManager);
            })
          : () => {};
    const unsubRemoteTrace = env.backend.subscribe("trace.updated", (payload) => {
      const updates = (payload as { updates?: Record<string, string> } | null)?.updates;
      if (updates) {
        applyAITraceUpdates(store, updates);
      }
    });
    void store.getState().loadOverview().then((ov) => {
      if (ov?.catalog?.length) {
        hydrateAITraceState(
          store,
          env.traceManager,
          ov.catalog.map((c) => c.id),
        );
      }
    });
    return () => {
      unsubLocalTrace();
      unsubRemoteTrace();
      store.dispose?.();
    };
  }, [env.backend, env.traceManager, store]);

  return (
    <AIStoreContext.Provider store={store}>
      {children}
      <AIProgressBannerHost />
      <AIWorkbenchDialogsHost />
    </AIStoreContext.Provider>
  );
};

/**
 * 若上层已存在 AIRuntimeProvider 则零开销复用；否则在独立单测中自动降级为局部作用域 Store 与弹窗宿主。
 */
export const AIStoreBoundary: React.FC<{ readonly children: React.ReactNode }> = ({ children }) => {
  const existing = useOptionalAIStoreApi();
  if (existing) return <>{children}</>;
  return <AIRuntimeProvider>{children}</AIRuntimeProvider>;
};
