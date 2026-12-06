import type { AppEnvironment } from "@mote/app-desktop-ipc";
import { showMoteToast } from "@mote/core-design-system";
import { PlatformMetaMap } from "../platformMeta";
import type {
  AIHubProgressEvent,
  AIHubSnapshot,
  AIPlatformId,
  AIPlatformScope,
  SwitchAccountResult,
  WakeupHistoryEntry,
  WakeupTask,
} from "../types";
import type {
  CodexAPIKeyForm,
  SettingsUpdatePatch,
  SwitchAccountCallOptions,
  WakeupTaskForm,
} from "./types";

export interface AIHubAccountActionsSlice {
  readonly snapshot: AIHubSnapshot | null;
  readonly loading: boolean;
  readonly refreshingAll: boolean;
  readonly reconciling: boolean;
  readonly batchBusy: boolean;
  readonly progress: AIHubProgressEvent | null;
  readonly busyRefreshKey: string | null;
  readonly busySwitchKey: string | null;
  readonly busyWakeupId: string | null;

  readonly applySnapshot: (snap: AIHubSnapshot) => void;
  readonly setProgress: (ev: AIHubProgressEvent | null) => void;
  readonly load: () => Promise<void>;
  readonly reconcileLocal: () => Promise<void>;
  readonly restartClient: (platform: AIPlatformId, target?: string) => Promise<void>;
  readonly updateSettings: (patch: SettingsUpdatePatch) => Promise<void>;
  readonly togglePrivacyMode: () => Promise<void>;
  readonly upsertCodexApiKey: (form: CodexAPIKeyForm) => Promise<boolean>;
  readonly refreshAccount: (platform: AIPlatformId, id: string, force?: boolean) => Promise<void>;
  readonly refreshAll: (
    scope?: AIPlatformScope,
    force?: boolean,
    visibleKeys?: readonly string[],
  ) => Promise<void>;
  readonly switchAccount: (
    platform: AIPlatformId,
    id: string,
    options?: boolean | SwitchAccountCallOptions,
  ) => Promise<boolean>;
  readonly refreshActiveOnForeground: (scope: AIPlatformScope) => Promise<void>;
  readonly recomputeLiveQuota: () => Promise<void>;
  readonly reorderAccounts: (platform: AIPlatformId, orderedIds: string[]) => Promise<void>;
  readonly updateAccountMeta: (
    platform: AIPlatformId,
    id: string,
    notes: string,
    tags: string[],
    groupId?: string,
  ) => Promise<boolean>;
  readonly deleteAccounts: (platform: AIPlatformId, ids: readonly string[]) => Promise<void>;
  readonly batchRefresh: (platform: AIPlatformId, ids: readonly string[]) => Promise<void>;
  readonly batchUpdateTags: (
    platform: AIPlatformId,
    ids: readonly string[],
    mode: "add" | "replace" | "remove",
    tags: string[],
  ) => Promise<void>;
  readonly batchAssignGroup: (
    platform: AIPlatformId,
    ids: readonly string[],
    groupId: string,
  ) => Promise<void>;
  readonly upsertGroup: (platform: AIPlatformId, name: string, id?: string) => Promise<boolean>;
  readonly deleteGroup: (id: string) => Promise<void>;
  readonly upsertWakeupTask: (form: WakeupTaskForm) => Promise<WakeupTask | null>;
  readonly deleteWakeupTask: (id: string) => Promise<boolean>;
  readonly runWakeupTaskNow: (id: string) => Promise<WakeupHistoryEntry | null>;
  readonly listWakeupHistory: (platform?: string) => Promise<readonly WakeupHistoryEntry[]>;
  readonly pickClientExecutable: (label: string) => Promise<string | null>;
  readonly openExternal: (url: string) => Promise<void>;
  readonly copyText: (text: string, label?: string) => Promise<void>;
  readonly openPath: (path: string) => Promise<void>;
}

interface AccountActionsHostState extends AIHubAccountActionsSlice {
  readonly activePlatform: AIPlatformScope;
  readonly selectedKeys: ReadonlySet<string>;
  readonly clearSelection: () => void;
  readonly setDeleteTarget: (target: null) => void;
  readonly reconcileFiltersWithSnapshot: (snap: AIHubSnapshot) => void;
}

type AccountActionsSetState = Partial<
  AIHubAccountActionsSlice & { readonly selectedKeys: ReadonlySet<string> }
>;

function pruneSelectionForSnapshot(
  selectedKeys: ReadonlySet<string>,
  snap: AIHubSnapshot,
): ReadonlySet<string> {
  if (selectedKeys.size === 0) return selectedKeys;
  const valid = new Set<string>();
  for (const a of snap.codexAccounts) valid.add(`codex:${a.id}`);
  for (const a of snap.antigravityAccounts) valid.add(`antigravity:${a.id}`);
  for (const a of snap.workBuddyAccounts) valid.add(`workbuddy:${a.id}`);
  for (const a of snap.traeAccounts ?? []) valid.add(`trae:${a.id}`);
  for (const a of snap.qoderAccounts ?? []) valid.add(`qoder:${a.id}`);
  for (const a of snap.kiroAccounts ?? []) valid.add(`kiro:${a.id}`);
  for (const a of snap.cursorAccounts ?? []) valid.add(`cursor:${a.id}`);
  const next = new Set<string>();
  for (const k of selectedKeys) {
    if (valid.has(k)) next.add(k);
  }
  return next;
}

export function createAIHubAccountActionsSlice(
  env: AppEnvironment,
  set: (
    partial: AccountActionsSetState | ((prev: AccountActionsHostState) => AccountActionsSetState),
  ) => void,
  get: () => AccountActionsHostState,
): AIHubAccountActionsSlice {
  const setSnapshotRaw = (snap: AIHubSnapshot): void => {
    set((prev) => ({
      snapshot: snap,
      loading: false,
      selectedKeys: pruneSelectionForSnapshot(prev.selectedKeys, snap),
    }));
  };

  const applySnapshot = (snap: AIHubSnapshot): void => {
    setSnapshotRaw(snap);
    get().reconcileFiltersWithSnapshot(snap);
  };

  const updateSettings = async (patch: SettingsUpdatePatch): Promise<void> => {
    try {
      const snap = (await env.backend.call(
        "aihub.updateSettings",
        patch as Record<string, unknown>,
      )) as unknown as AIHubSnapshot;
      applySnapshot(snap);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "保存设置失败");
    }
  };

  return {
    snapshot: null,
    loading: true,
    refreshingAll: false,
    reconciling: false,
    batchBusy: false,
    progress: null,
    busyRefreshKey: null,
    busySwitchKey: null,
    busyWakeupId: null,

    applySnapshot,

    setProgress: (ev) => set({ progress: ev }),

    load: async () => {
      set({ loading: true });
      try {
        const snap = (await env.backend.call("aihub.snapshot", {})) as unknown as AIHubSnapshot;
        applySnapshot(snap);
      } catch (err) {
        set({ loading: false });
        showMoteToast(err instanceof Error ? err.message : "加载 AI 额度数据失败");
      }
    },

    reconcileLocal: async () => {
      set({ reconciling: true });
      try {
        const snap = (await env.backend.call(
          "aihub.reconcileLocal",
          {},
        )) as unknown as AIHubSnapshot;
        applySnapshot(snap);
        showMoteToast("已重新对账本机全部平台登录状态");
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "本机对账失败");
      } finally {
        set({ reconciling: false });
      }
    },

    restartClient: async (platform, target = "") => {
      try {
        await env.backend.call("aihub.restartClient", { platform, target });
        showMoteToast(`已重启 ${PlatformMetaMap[platform].label}${target ? ` (${target})` : ""}`);
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "重启客户端失败");
      }
    },

    updateSettings,

    togglePrivacyMode: async () => {
      const cur = get().snapshot?.settings.privacyMode ?? false;
      await updateSettings({ privacyMode: !cur });
    },

    upsertCodexApiKey: async (form) => {
      try {
        const snap = (await env.backend.call("aihub.upsertCodexApiKey", {
          id: form.id,
          name: form.name,
          apiKey: form.apiKey,
          baseUrl: form.baseUrl,
          model: form.model,
          notes: form.notes,
        })) as unknown as AIHubSnapshot;
        applySnapshot(snap);
        showMoteToast(form.id ? "Codex API Key 配置已更新" : "已新增 Codex API Key 账号");
        return true;
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "保存 API Key 失败");
        return false;
      }
    },

    refreshAccount: async (platform, id, force = true) => {
      const key = `${platform}:${id}`;
      set({ busyRefreshKey: key });
      try {
        const snap = (await env.backend.call("aihub.refreshAccount", {
          platform,
          id,
          force,
        })) as unknown as AIHubSnapshot;
        applySnapshot(snap);
        showMoteToast("已刷新最新真实配额");
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "刷新配额失败");
      } finally {
        set({ busyRefreshKey: null });
      }
    },

    refreshAll: async (scope, force = true, visibleKeys) => {
      const targetScope = scope ?? get().activePlatform;
      set({ refreshingAll: true });
      try {
        const payload =
          visibleKeys !== undefined
            ? { scope: targetScope, force, visibleKeys: [...visibleKeys] }
            : { scope: targetScope, force };
        const snap = (await env.backend.call("aihub.refreshAll", payload)) as unknown as AIHubSnapshot;
        applySnapshot(snap);
        showMoteToast("已完成批量配额刷新");
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "部分账号刷新失败，请查看卡片状态");
      } finally {
        set({ refreshingAll: false });
      }
    },

    switchAccount: async (platform, id, options) => {
      const opts: SwitchAccountCallOptions =
        typeof options === "boolean" ? { restartClient: options } : (options ?? {});
      const key = `${platform}:${id}`;
      set({ busySwitchKey: key });
      try {
        const res = (await env.backend.call("aihub.switchAccount", {
          platform,
          id,
          restartClient: opts.restartClient,
          target: opts.target,
          workDir: opts.workDir,
          instanceId: opts.instanceId,
          trigger: opts.trigger,
        })) as unknown as SwitchAccountResult;
        if (res.snapshot) {
          applySnapshot(res.snapshot);
        }
        const wslNote = res.wslSynced ? "（已同步 WSL）" : "";
        if (res.restartWarn) {
          showMoteToast(`已切至 ${res.accountLabel}${wslNote}，提示：${res.restartWarn}`);
        } else if (res.restarted) {
          showMoteToast(`已切至 ${res.accountLabel}${wslNote} 并重启客户端`);
        } else {
          showMoteToast(
            `已写入 ${PlatformMetaMap[platform].label} 本机凭据：${res.accountLabel}${wslNote}`,
          );
        }
        return true;
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "切换账号失败");
        return false;
      } finally {
        set({ busySwitchKey: null });
      }
    },

    refreshActiveOnForeground: async (scope) => {
      const cur = get();
      if (!cur.snapshot || cur.refreshingAll || cur.busyRefreshKey) return;
      try {
        const res = await env.backend.call("aihub.refreshActiveOnForeground", { scope });
        if (res?.snapshot && typeof res.snapshot === "object") {
          applySnapshot(res.snapshot as unknown as AIHubSnapshot);
        }
      } catch {
        // 静默忽略前台顺手刷新失败，不打扰用户
      }
    },

    reorderAccounts: async (platform, orderedIds) => {
      const prev = get().snapshot;
      if (prev) {
        const reorderList = <T extends { readonly id: string; readonly priority: number }>(
          items: readonly T[],
        ): T[] => {
          const byId = new Map(items.map((it) => [it.id, it]));
          const seen = new Set<string>();
          const out: T[] = [];
          for (const id of orderedIds) {
            const it = byId.get(id);
            if (it) {
              out.push({ ...it, priority: out.length });
              seen.add(id);
            }
          }
          for (const it of items) {
            if (!seen.has(it.id)) {
              out.push({ ...it, priority: out.length });
            }
          }
          return out;
        };
        setSnapshotRaw({
          ...prev,
          codexAccounts: platform === "codex" ? reorderList(prev.codexAccounts) : prev.codexAccounts,
          antigravityAccounts:
            platform === "antigravity"
              ? reorderList(prev.antigravityAccounts)
              : prev.antigravityAccounts,
          workBuddyAccounts:
            platform === "workbuddy" ? reorderList(prev.workBuddyAccounts) : prev.workBuddyAccounts,
          traeAccounts: platform === "trae" ? reorderList(prev.traeAccounts ?? []) : prev.traeAccounts,
          qoderAccounts:
            platform === "qoder" ? reorderList(prev.qoderAccounts ?? []) : prev.qoderAccounts,
          kiroAccounts: platform === "kiro" ? reorderList(prev.kiroAccounts ?? []) : prev.kiroAccounts,
          cursorAccounts:
            platform === "cursor" ? reorderList(prev.cursorAccounts ?? []) : prev.cursorAccounts,
        });
      }
      try {
        const snap = (await env.backend.call("aihub.reorderAccounts", {
          platform,
          orderedIds,
        })) as unknown as AIHubSnapshot;
        applySnapshot(snap);
      } catch (err) {
        if (prev) setSnapshotRaw(prev);
        showMoteToast(err instanceof Error ? err.message : "保存排序失败");
      }
    },

    updateAccountMeta: async (platform, id, notes, tags, groupId) => {
      try {
        const snap = (await env.backend.call("aihub.updateAccountMeta", {
          platform,
          id,
          notes,
          tags,
          groupId,
        })) as unknown as AIHubSnapshot;
        applySnapshot(snap);
        showMoteToast("账号资料已保存");
        return true;
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "保存资料失败");
        return false;
      }
    },

    deleteAccounts: async (platform, ids) => {
      if (ids.length === 0) return;
      try {
        const snap =
          ids.length === 1
            ? ((await env.backend.call("aihub.deleteAccount", {
                platform,
                id: ids[0]!,
              })) as unknown as AIHubSnapshot)
            : ((await env.backend.call("aihub.batchDelete", {
                platform,
                ids: [...ids],
              })) as unknown as AIHubSnapshot);
        applySnapshot(snap);
        get().setDeleteTarget(null);
        get().clearSelection();
        showMoteToast(`已移入加密回收站（${ids.length} 个账号，可随时恢复）`);
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "移入回收站失败");
      }
    },

    batchRefresh: async (platform, ids) => {
      if (ids.length === 0) return;
      set({ batchBusy: true });
      try {
        const snap = (await env.backend.call("aihub.batchRefresh", {
          platform,
          ids: [...ids],
          force: true,
        })) as unknown as AIHubSnapshot;
        applySnapshot(snap);
        showMoteToast(`已完成 ${ids.length} 个选中账号配额刷新`);
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "批量刷新存在失败项");
      } finally {
        set({ batchBusy: false });
      }
    },

    batchUpdateTags: async (platform, ids, mode, tags) => {
      if (ids.length === 0) return;
      set({ batchBusy: true });
      try {
        const snap = (await env.backend.call("aihub.batchUpdateTags", {
          platform,
          ids: [...ids],
          mode,
          tags,
        })) as unknown as AIHubSnapshot;
        applySnapshot(snap);
        showMoteToast(`已更新 ${ids.length} 个账号标签`);
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "批量更新标签失败");
      } finally {
        set({ batchBusy: false });
      }
    },

    batchAssignGroup: async (platform, ids, groupId) => {
      if (ids.length === 0) return;
      set({ batchBusy: true });
      try {
        const snap = (await env.backend.call("aihub.batchAssignGroup", {
          platform,
          ids: [...ids],
          groupId,
        })) as unknown as AIHubSnapshot;
        applySnapshot(snap);
        showMoteToast(
          groupId ? `已将 ${ids.length} 个账号移入分组` : `已将 ${ids.length} 个账号移出分组`,
        );
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "批量分组失败");
      } finally {
        set({ batchBusy: false });
      }
    },

    upsertGroup: async (platform, name, id = "") => {
      try {
        const res = await env.backend.call("aihub.upsertGroup", { platform, id, name });
        if (res.snapshot) {
          applySnapshot(res.snapshot as unknown as AIHubSnapshot);
        }
        showMoteToast(id ? "分组已重命名" : `已新建分组「${name}」`);
        return true;
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "保存分组失败");
        return false;
      }
    },

    deleteGroup: async (id) => {
      try {
        const snap = (await env.backend.call("aihub.deleteGroup", {
          id,
        })) as unknown as AIHubSnapshot;
        applySnapshot(snap);
        showMoteToast("已删除分组（账号已保留）");
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "删除分组失败");
      }
    },

    upsertWakeupTask: async (form) => {
      try {
        const res = await env.backend.call("aihub.upsertWakeupTask", {
          id: form.id,
          platform: form.platform,
          name: form.name,
          enabled: form.enabled,
          mode: form.mode,
          times: form.times ? [...form.times] : undefined,
          accountIds: form.accountIds ? [...form.accountIds] : undefined,
          model: form.model,
        });
        if (res.snapshot) {
          applySnapshot(res.snapshot as unknown as AIHubSnapshot);
        }
        showMoteToast(
          form.id ? `唤醒任务「${form.name}」已更新` : `已新建唤醒任务「${form.name}」`,
        );
        return (res.task as unknown as WakeupTask) ?? null;
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "保存唤醒任务失败");
        return null;
      }
    },

    deleteWakeupTask: async (id) => {
      set({ busyWakeupId: id });
      try {
        const snap = (await env.backend.call("aihub.deleteWakeupTask", {
          id,
        })) as unknown as AIHubSnapshot;
        applySnapshot(snap);
        showMoteToast("已删除唤醒任务");
        return true;
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "删除唤醒任务失败");
        return false;
      } finally {
        set({ busyWakeupId: null });
      }
    },

    runWakeupTaskNow: async (id) => {
      set({ busyWakeupId: id });
      try {
        const res = await env.backend.call("aihub.runWakeupTaskNow", { id });
        if (res.snapshot) {
          applySnapshot(res.snapshot as unknown as AIHubSnapshot);
        }
        const entry = res.entry as unknown as WakeupHistoryEntry | undefined;
        showMoteToast(entry?.summary || "唤醒任务执行完成");
        return entry ?? null;
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "立即执行唤醒失败");
        return null;
      } finally {
        set({ busyWakeupId: null });
      }
    },

    listWakeupHistory: async (platform = "") => {
      try {
        const res = await env.backend.call("aihub.listWakeupHistory", { platform });
        return (res.entries as unknown as WakeupHistoryEntry[]) ?? [];
      } catch {
        return [];
      }
    },

    pickClientExecutable: async (label) => {
      try {
        const res = await env.backend.call("host.pickFile", {
          title: `选择 ${label} 可执行文件`,
        });
        return res.path;
      } catch {
        return null;
      }
    },

    openExternal: async (url) => {
      if (!url) return;
      await env.backend.call("host.openExternal", { url }).catch(() => {});
    },

    copyText: async (text, label = "内容") => {
      if (!text) return;
      await env.backend.call("host.writeClipboard", { text }).catch(() => {});
      showMoteToast(`已复制${label}`);
    },

    openPath: async (path) => {
      if (!path) return;
      await env.backend.call("host.openPath", { path }).catch(() => {});
    },

    recomputeLiveQuota: async () => {
      try {
        const res = await env.backend.call("aihub.recomputeLiveQuota", {});
        if (res.snapshot) {
          applySnapshot(res.snapshot as unknown as AIHubSnapshot);
        }
        const changed = Boolean(res.agChanged || res.codexChanged);
        showMoteToast(
          changed ? "已重算本地消费推算余量并刷新界面" : "已完成本地重算（当前推算值已是最新）",
        );
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "重算本地推算失败");
      }
    },
  };
}
