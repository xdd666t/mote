import type { AppEnvironment } from "@mote/app-desktop-ipc";
import { showMoteToast } from "@mote/core-design-system";
import {
  createScopedStoreContext,
  createStore,
  type DisposableStoreApi,
} from "@mote/core-foundation";
import type {
  AccountUpsertPayload,
  BatchProgressState,
  CheckinTask,
  FeedSource,
  FreebiesSnapshot,
  HumanActionNotice,
  LoginAssistSession,
  OfferItem,
  PolicyConfig,
  PollLoginCaptureResult,
  ProxyUpsertPayload,
  SmartSetupSitePayload,
  SmartSetupSiteResult,
  SmartVaultImportPayload,
  SmartVaultImportResult,
  SyncTaskKeysResult,
  TrackStatus,
  VaultKeyUpsertPayload,
} from "./freebiesStorePayloads";

export type {
  AccountUpsertPayload,
  ProxyUpsertPayload,
  SmartSetupSitePayload,
  SmartVaultImportPayload,
  VaultKeyUpsertPayload,
} from "./freebiesStorePayloads";

export interface FreebiesStoreState {
  readonly snapshot: FreebiesSnapshot | null;
  readonly loading: boolean;
  readonly refreshingFeeds: boolean;
  readonly runningBatch: boolean;
  readonly settingUpSite: boolean;
  readonly importingKey: boolean;
  readonly syncingTaskKeys: boolean;
  readonly busyAccountIds: Readonly<Record<string, boolean>>;
  readonly busyKeyIds: Readonly<Record<string, boolean>>;
  readonly busyProxyIds: Readonly<Record<string, boolean>>;
  readonly batchProgress: BatchProgressState | null;
  readonly humanNotices: readonly HumanActionNotice[];
  readonly activeLoginAssist: LoginAssistSession | null;

  readonly loadSnapshot: (silent?: boolean) => Promise<void>;
  readonly refreshFeeds: (feedId?: string, force?: boolean) => Promise<void>;
  readonly upsertFeed: (feed: Partial<FeedSource> & { name: string; url: string }) => Promise<void>;
  readonly deleteFeed: (id: string) => Promise<void>;
  readonly setOfferState: (
    offerId: string,
    patch: { trackStatus: TrackStatus; starred?: boolean; note?: string },
  ) => Promise<void>;
  readonly upsertCustomOffer: (offer: Partial<OfferItem> & { title: string }) => Promise<void>;
  readonly deleteCustomOffer: (id: string) => Promise<void>;

  readonly upsertTask: (task: Partial<CheckinTask> & { name: string }) => Promise<CheckinTask | null>;
  readonly deleteTask: (id: string) => Promise<void>;
  readonly smartSetupSite: (payload: SmartSetupSitePayload) => Promise<SmartSetupSiteResult | null>;
  readonly quickAddAccount: (taskId: string, label?: string) => Promise<SmartSetupSiteResult | null>;
  readonly startAccountLoginAssist: (task: CheckinTask, accountId: string, accountLabel: string) => Promise<void>;
  readonly pollLoginCapture: (accountId: string, forceConfirm?: boolean) => Promise<PollLoginCaptureResult | null>;
  readonly dismissLoginAssist: (closeWindow?: boolean) => Promise<void>;
  readonly upsertAccount: (payload: AccountUpsertPayload) => Promise<boolean>;
  readonly deleteAccount: (id: string, clearSession?: boolean) => Promise<void>;
  readonly runAccountCheckin: (accountId: string) => Promise<void>;
  readonly runTaskCheckin: (taskId: string) => Promise<void>;
  readonly runAllDueCheckins: (includeAI?: boolean) => Promise<void>;
  readonly triggerAICheckinAll: (platformId: string) => Promise<void>;
  readonly resetAccountCircuit: (accountId: string) => Promise<void>;
  readonly clearLogs: () => Promise<void>;

  readonly openLoginCapture: (accountId: string, startUrl?: string) => Promise<boolean>;
  readonly captureAccountSession: (
    accountId: string,
    opts?: { targetUrl?: string; localStorageKeys?: string[]; closeAfter?: boolean },
  ) => Promise<boolean>;
  readonly confirmHumanAction: (accountId: string) => Promise<void>;
  readonly closeSessionWindow: (accountId: string) => Promise<void>;
  readonly clearAccountSessionData: (accountId: string) => Promise<void>;

  readonly upsertVaultKey: (payload: VaultKeyUpsertPayload) => Promise<boolean>;
  readonly smartImportVaultKey: (payload: SmartVaultImportPayload) => Promise<SmartVaultImportResult | null>;
  readonly syncVaultKeysFromTasks: () => Promise<SyncTaskKeysResult | null>;
  readonly deleteVaultKey: (id: string) => Promise<void>;
  readonly probeVaultKey: (id: string) => Promise<void>;
  readonly probeAllVaultKeys: () => Promise<void>;
  readonly copyVaultSnippet: (id: string, format: string) => Promise<void>;

  readonly updatePolicy: (policy: PolicyConfig) => Promise<void>;
  readonly upsertProxy: (payload: ProxyUpsertPayload) => Promise<boolean>;
  readonly deleteProxy: (id: string) => Promise<void>;
  readonly testProxy: (id: string) => Promise<void>;
}

export type FreebiesStore = DisposableStoreApi<FreebiesStoreState>;

function errMsg(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback;
}

export function createFreebiesStore(env: AppEnvironment): FreebiesStore {
  let disposed = false;
  let seq = 0;
  const unsubs: Array<() => void> = [];

  const store = createStore<FreebiesStoreState>()((set, get) => {
    const loadSnapshot = async (silent = false) => {
      const reqId = ++seq;
      if (!silent && !get().snapshot) {
        set({ loading: true });
      }
      try {
        const raw = (await env.backend.call("freebies.snapshot", {})) as unknown as FreebiesSnapshot;
        if (disposed || reqId !== seq) return;
        set({ snapshot: raw, loading: false });
      } catch (err) {
        if (disposed) return;
        set({ loading: false });
        if (!silent) {
          showMoteToast(errMsg(err, "加载羊毛雷达数据失败"), { tone: "error" });
        }
      }
    };

    const setAccountBusy = (id: string, busy: boolean) =>
      set((prev) => {
        const next = { ...prev.busyAccountIds };
        if (busy) next[id] = true;
        else delete next[id];
        return { busyAccountIds: next };
      });

    const setKeyBusy = (id: string, busy: boolean) =>
      set((prev) => {
        const next = { ...prev.busyKeyIds };
        if (busy) next[id] = true;
        else delete next[id];
        return { busyKeyIds: next };
      });

    const setProxyBusy = (id: string, busy: boolean) =>
      set((prev) => {
        const next = { ...prev.busyProxyIds };
        if (busy) next[id] = true;
        else delete next[id];
        return { busyProxyIds: next };
      });

    return {
      snapshot: null,
      loading: true,
      refreshingFeeds: false,
      runningBatch: false,
      settingUpSite: false,
      importingKey: false,
      syncingTaskKeys: false,
      busyAccountIds: {},
      busyKeyIds: {},
      busyProxyIds: {},
      batchProgress: null,
      humanNotices: [],
      activeLoginAssist: null,

      loadSnapshot,

      refreshFeeds: async (feedId = "", force = true) => {
        set({ refreshingFeeds: true });
        try {
          const res = (await env.backend.call("freebies.refreshFeeds", {
            feedId,
            force,
          })) as { results?: Array<{ message?: string; status?: string }> };
          const firstMsg = res.results?.[0]?.message || "情报源同步完成";
          showMoteToast(firstMsg, { tone: "success" });
          await loadSnapshot(true);
        } catch (err) {
          showMoteToast(errMsg(err, "刷新情报源失败"), { tone: "error" });
        } finally {
          if (!disposed) set({ refreshingFeeds: false });
        }
      },

      upsertFeed: async (feed) => {
        try {
          await env.backend.call("freebies.upsertFeed", feed as Record<string, unknown>);
          showMoteToast("订阅源已保存", { tone: "success" });
          await loadSnapshot(true);
        } catch (err) {
          showMoteToast(errMsg(err, "保存订阅源失败"), { tone: "error" });
        }
      },

      deleteFeed: async (id) => {
        try {
          await env.backend.call("freebies.deleteFeed", { id });
          showMoteToast("已删除自定义订阅源");
          await loadSnapshot(true);
        } catch (err) {
          showMoteToast(errMsg(err, "删除订阅源失败"), { tone: "error" });
        }
      },

      setOfferState: async (offerId, patch) => {
        try {
          await env.backend.call("freebies.setOfferState", { offerId, ...patch });
          await loadSnapshot(true);
        } catch (err) {
          showMoteToast(errMsg(err, "更新追踪状态失败"), { tone: "error" });
        }
      },

      upsertCustomOffer: async (offer) => {
        try {
          await env.backend.call("freebies.upsertCustomOffer", offer as Record<string, unknown>);
          showMoteToast("自定义羊毛已保存", { tone: "success" });
          await loadSnapshot(true);
        } catch (err) {
          showMoteToast(errMsg(err, "保存自定义羊毛失败"), { tone: "error" });
        }
      },

      deleteCustomOffer: async (id) => {
        try {
          await env.backend.call("freebies.deleteCustomOffer", { id });
          showMoteToast("已移除自定义条目");
          await loadSnapshot(true);
        } catch (err) {
          showMoteToast(errMsg(err, "删除失败"), { tone: "error" });
        }
      },

      upsertTask: async (task) => {
        try {
          const saved = (await env.backend.call(
            "freebies.upsertTask",
            task as Record<string, unknown>,
          )) as unknown as CheckinTask;
          showMoteToast(`任务「${saved.name}」已保存`, { tone: "success" });
          await loadSnapshot(true);
          return saved;
        } catch (err) {
          showMoteToast(errMsg(err, "保存签到任务失败"), { tone: "error" });
          return null;
        }
      },

      deleteTask: async (id) => {
        try {
          await env.backend.call("freebies.deleteTask", { id });
          showMoteToast("已删除签到任务");
          await loadSnapshot(true);
        } catch (err) {
          showMoteToast(errMsg(err, "删除任务失败"), { tone: "error" });
        }
      },

      smartSetupSite: async (payload) => {
        set({ settingUpSite: true });
        try {
          const res = (await env.backend.call(
            "freebies.smartSetupSite",
            payload as unknown as Record<string, unknown>,
          )) as unknown as SmartSetupSiteResult;
          await loadSnapshot(true);
          if (res?.status === "needs_login" && res.account && res.task) {
            set({
              activeLoginAssist: {
                accountId: res.account.id,
                taskId: res.task.id,
                siteName: res.siteName || res.task.name,
                accountLabel: res.account.label,
                guideText:
                  res.guideText ||
                  "请在弹出的安全窗口中完成登录，登录完成后会自动加密接管并试跑签到",
                canSyncKeys: res.canSyncKeys,
              },
            });
          } else {
            showMoteToast(res.message, {
              tone: res.status === "ready" ? "success" : "warning",
            });
          }
          return res;
        } catch (err) {
          showMoteToast(errMsg(err, "自动识别站点失败"), { tone: "error" });
          return null;
        } finally {
          if (!disposed) set({ settingUpSite: false });
        }
      },

      quickAddAccount: async (taskId, label = "") => {
        set({ settingUpSite: true });
        try {
          const res = (await env.backend.call("freebies.quickAddAccount", {
            taskId,
            label,
          })) as unknown as SmartSetupSiteResult;
          await loadSnapshot(true);
          if (res?.status === "needs_login" && res.account && res.task) {
            set({
              activeLoginAssist: {
                accountId: res.account.id,
                taskId: res.task.id,
                siteName: res.siteName || res.task.name,
                accountLabel: res.account.label,
                guideText:
                  res.guideText ||
                  "请在弹出的独立窗口中完成登录，登录成功后会自动接管（每号物理隔离防串号）",
                canSyncKeys: res.canSyncKeys,
              },
            });
          }
          return res;
        } catch (err) {
          showMoteToast(errMsg(err, "新增账号失败"), { tone: "error" });
          return null;
        } finally {
          if (!disposed) set({ settingUpSite: false });
        }
      },

      startAccountLoginAssist: async (task, accountId, accountLabel) => {
        const ok = await get().openLoginCapture(accountId);
        if (!ok) return;
        set({
          activeLoginAssist: {
            accountId,
            taskId: task.id,
            siteName: task.name,
            accountLabel,
            guideText: `请在弹出的安全窗口中登录「${task.name}」，登录成功后会自动加密接管并试跑签到`,
          },
        });
      },

      pollLoginCapture: async (accountId, forceConfirm = false) => {
        try {
          const res = (await env.backend.call("freebies.pollLoginCapture", {
            accountId,
            forceConfirm,
          })) as unknown as PollLoginCaptureResult;
          if (res.status === "waiting") {
            return res;
          }
          if (!disposed) {
            set((prev) => ({
              activeLoginAssist:
                prev.activeLoginAssist?.accountId === accountId ? null : prev.activeLoginAssist,
            }));
          }
          await loadSnapshot(true);
          if (res.status === "ready") {
            showMoteToast(res.message, { tone: "success" });
          } else if (res.status === "needs_human") {
            showMoteToast(res.guideText || res.message, { tone: "warning" });
          } else if (res.status === "window_closed") {
            showMoteToast(res.message);
          } else {
            showMoteToast(res.message, { tone: "error" });
          }
          return res;
        } catch (err) {
          if (forceConfirm) {
            showMoteToast(errMsg(err, "接管登录态失败"), { tone: "error" });
          }
          return null;
        }
      },

      dismissLoginAssist: async (closeWindow = true) => {
        const cur = get().activeLoginAssist;
        set({ activeLoginAssist: null });
        if (closeWindow && cur) {
          await get().closeSessionWindow(cur.accountId);
        }
      },

      upsertAccount: async (payload) => {
        try {
          await env.backend.call("freebies.upsertAccount", payload as unknown as Record<string, unknown>);
          showMoteToast("账号凭据已 DPAPI 加密保存", { tone: "success" });
          await loadSnapshot(true);
          return true;
        } catch (err) {
          showMoteToast(errMsg(err, "保存账号失败"), { tone: "error" });
          return false;
        }
      },

      deleteAccount: async (id, clearSession = false) => {
        try {
          await env.backend.call("freebies.deleteAccount", { id, clearSession });
          showMoteToast(clearSession ? "已删除账号并清理隔离缓存" : "已删除账号");
          await loadSnapshot(true);
        } catch (err) {
          showMoteToast(errMsg(err, "删除账号失败"), { tone: "error" });
        }
      },

      runAccountCheckin: async (accountId) => {
        setAccountBusy(accountId, true);
        try {
          const res = (await env.backend.call("freebies.runAccountCheckin", { accountId })) as {
            account?: { status?: string; lastMessage?: string };
          };
          const st = res.account?.status;
          const msg = res.account?.lastMessage || "执行完成";
          showMoteToast(msg, {
            tone: st === "ok" || st === "already" ? "success" : st === "needs_human" ? "warning" : "error",
          });
          await loadSnapshot(true);
        } catch (err) {
          showMoteToast(errMsg(err, "执行签到失败"), { tone: "error" });
        } finally {
          if (!disposed) setAccountBusy(accountId, false);
        }
      },

      runTaskCheckin: async (taskId) => {
        set({ runningBatch: true });
        try {
          const sum = (await env.backend.call("freebies.runTaskCheckin", { taskId })) as {
            succeeded?: number;
            already?: number;
            failed?: number;
            needsHuman?: number;
          };
          showMoteToast(
            `任务完成：成功 ${sum.succeeded ?? 0} · 已签 ${sum.already ?? 0} · 待人工 ${sum.needsHuman ?? 0} · 失败 ${sum.failed ?? 0}`,
          );
          await loadSnapshot(true);
        } catch (err) {
          showMoteToast(errMsg(err, "批量执行失败"), { tone: "error" });
        } finally {
          if (!disposed) set({ runningBatch: false });
        }
      },

      runAllDueCheckins: async (includeAI = true) => {
        set({ runningBatch: true });
        try {
          const sum = (await env.backend.call("freebies.runAllDueCheckins", { includeAI })) as {
            succeeded?: number;
            already?: number;
            failed?: number;
            needsHuman?: number;
          };
          showMoteToast(
            `一键补签完成：成功 ${sum.succeeded ?? 0} · 已签 ${sum.already ?? 0} · 待人工 ${sum.needsHuman ?? 0} · 失败 ${sum.failed ?? 0}`,
            { tone: (sum.failed ?? 0) > 0 ? "warning" : "success" },
          );
          await loadSnapshot(true);
        } catch (err) {
          showMoteToast(errMsg(err, "一键补签失败"), { tone: "error" });
        } finally {
          if (!disposed) set({ runningBatch: false });
        }
      },

      triggerAICheckinAll: async (platformId) => {
        set({ runningBatch: true });
        try {
          const res = (await env.backend.call("freebies.triggerAICheckinAll", { platformId })) as {
            displayName?: string;
            lastMessage?: string;
          };
          showMoteToast(`${res.displayName ?? platformId}：${res.lastMessage ?? "签到已触发"}`, {
            tone: "success",
          });
          await loadSnapshot(true);
        } catch (err) {
          showMoteToast(errMsg(err, "触发 AI 平台签到失败"), { tone: "error" });
        } finally {
          if (!disposed) set({ runningBatch: false });
        }
      },

      resetAccountCircuit: async (accountId) => {
        try {
          await env.backend.call("freebies.resetAccountCircuit", { accountId });
          showMoteToast("已解除熔断保护", { tone: "success" });
          await loadSnapshot(true);
        } catch (err) {
          showMoteToast(errMsg(err, "重置熔断失败"), { tone: "error" });
        }
      },

      clearLogs: async () => {
        try {
          await env.backend.call("freebies.clearLogs", {});
          showMoteToast("执行流水已清空");
          await loadSnapshot(true);
        } catch (err) {
          showMoteToast(errMsg(err, "清空日志失败"), { tone: "error" });
        }
      },

      openLoginCapture: async (accountId, startUrl = "") => {
        try {
          await env.backend.call("freebies.openLoginCapture", { accountId, startUrl });
          showMoteToast("已打开独立隔离 WebView2 登录窗口，完成登录后点击「捕获当前会话」");
          return true;
        } catch (err) {
          showMoteToast(errMsg(err, "打开隔离登录窗口失败"), { tone: "error" });
          return false;
        }
      },

      captureAccountSession: async (accountId, opts) => {
        setAccountBusy(accountId, true);
        try {
          const res = (await env.backend.call("freebies.captureAccountSession", {
            accountId,
            targetUrl: opts?.targetUrl ?? "",
            localStorageKeys: opts?.localStorageKeys ?? [],
            closeAfter: opts?.closeAfter ?? true,
          })) as { cookieCount?: number };
          showMoteToast(`已安全捕获并加密保存（Cookie ${res.cookieCount ?? 0} 项）`, { tone: "success" });
          await loadSnapshot(true);
          return true;
        } catch (err) {
          showMoteToast(errMsg(err, "捕获隔离会话失败"), { tone: "error" });
          return false;
        } finally {
          if (!disposed) setAccountBusy(accountId, false);
        }
      },

      confirmHumanAction: async (accountId) => {
        setAccountBusy(accountId, true);
        try {
          const acc = (await env.backend.call("freebies.confirmHumanAction", { accountId })) as {
            status?: string;
            lastMessage?: string;
          };
          set((prev) => ({
            humanNotices: prev.humanNotices.filter((n) => n.accountId !== accountId),
          }));
          showMoteToast(acc.lastMessage || "人工确认完成", {
            tone: acc.status === "ok" || acc.status === "already" ? "success" : "warning",
          });
          await loadSnapshot(true);
        } catch (err) {
          showMoteToast(errMsg(err, "确认验证失败"), { tone: "error" });
        } finally {
          if (!disposed) setAccountBusy(accountId, false);
        }
      },

      closeSessionWindow: async (accountId) => {
        try {
          await env.backend.call("freebies.closeSessionWindow", { accountId });
          set((prev) => ({
            humanNotices: prev.humanNotices.filter((n) => n.accountId !== accountId),
          }));
          await loadSnapshot(true);
        } catch {
          // ignore
        }
      },

      clearAccountSessionData: async (accountId) => {
        try {
          await env.backend.call("freebies.clearAccountSessionData", { accountId });
          showMoteToast("已清理该账号独立隔离 WebView2 缓存", { tone: "success" });
          await loadSnapshot(true);
        } catch (err) {
          showMoteToast(errMsg(err, "清理隔离缓存失败"), { tone: "error" });
        }
      },

      upsertVaultKey: async (payload) => {
        try {
          await env.backend.call("freebies.upsertVaultKey", payload as unknown as Record<string, unknown>);
          showMoteToast("API Key 已 DPAPI 加密存入保险箱", { tone: "success" });
          await loadSnapshot(true);
          return true;
        } catch (err) {
          showMoteToast(errMsg(err, "保存 API Key 失败"), { tone: "error" });
          return false;
        }
      },

      smartImportVaultKey: async (payload) => {
        set({ importingKey: true });
        try {
          const res = (await env.backend.call(
            "freebies.smartImportVaultKey",
            payload as unknown as Record<string, unknown>,
          )) as unknown as SmartVaultImportResult;
          if (res.status === "saved") {
            showMoteToast(res.message, { tone: "success" });
            await loadSnapshot(true);
          }
          return res;
        } catch (err) {
          showMoteToast(errMsg(err, "智能收纳 API Key 失败"), { tone: "error" });
          return null;
        } finally {
          if (!disposed) set({ importingKey: false });
        }
      },

      syncVaultKeysFromTasks: async () => {
        set({ syncingTaskKeys: true });
        try {
          const res = (await env.backend.call(
            "freebies.syncVaultKeysFromTasks",
            {},
          )) as unknown as SyncTaskKeysResult;
          showMoteToast(res.message, {
            tone: res.imported + res.updated > 0 ? "success" : "info",
          });
          await loadSnapshot(true);
          return res;
        } catch (err) {
          showMoteToast(errMsg(err, "同步公益站 API Key 失败"), { tone: "error" });
          return null;
        } finally {
          if (!disposed) set({ syncingTaskKeys: false });
        }
      },

      deleteVaultKey: async (id) => {
        try {
          await env.backend.call("freebies.deleteVaultKey", { id });
          showMoteToast("已删除保险箱条目");
          await loadSnapshot(true);
        } catch (err) {
          showMoteToast(errMsg(err, "删除失败"), { tone: "error" });
        }
      },

      probeVaultKey: async (id) => {
        setKeyBusy(id, true);
        try {
          const view = (await env.backend.call("freebies.probeVaultKey", { id })) as {
            status?: string;
            lastLatencyMs?: number;
            lastError?: string;
          };
          if (view.status === "healthy" || view.status === "expiring") {
            showMoteToast(`探活正常 (${view.lastLatencyMs ?? 0}ms)`, { tone: "success" });
          } else {
            showMoteToast(view.lastError || "探活异常", { tone: "warning" });
          }
          await loadSnapshot(true);
        } catch (err) {
          showMoteToast(errMsg(err, "探活失败"), { tone: "error" });
        } finally {
          if (!disposed) setKeyBusy(id, false);
        }
      },

      probeAllVaultKeys: async () => {
        set({ runningBatch: true });
        try {
          const res = await env.backend.call("freebies.probeAllVaultKeys", {});
          showMoteToast(`批量探活完成：可用 ${res.healthy} / ${res.total}`, { tone: "success" });
          await loadSnapshot(true);
        } catch (err) {
          showMoteToast(errMsg(err, "批量探活失败"), { tone: "error" });
        } finally {
          if (!disposed) set({ runningBatch: false });
        }
      },

      copyVaultSnippet: async (id, format) => {
        try {
          const res = await env.backend.call("freebies.copyVaultSnippet", { id, format });
          await env.backend.call("host.writeClipboard", { text: res.snippet });
          showMoteToast("已复制到剪贴板", { tone: "success" });
        } catch (err) {
          showMoteToast(errMsg(err, "复制接入配置失败"), { tone: "error" });
        }
      },

      updatePolicy: async (policy) => {
        try {
          await env.backend.call("freebies.updatePolicy", policy as unknown as Record<string, unknown>);
          showMoteToast("风控与调度策略已自动保存", { tone: "success" });
          await loadSnapshot(true);
        } catch (err) {
          showMoteToast(errMsg(err, "保存策略失败"), { tone: "error" });
        }
      },

      upsertProxy: async (payload) => {
        try {
          await env.backend.call("freebies.upsertProxy", payload as unknown as Record<string, unknown>);
          showMoteToast("代理配置已保存", { tone: "success" });
          await loadSnapshot(true);
          return true;
        } catch (err) {
          showMoteToast(errMsg(err, "保存代理失败"), { tone: "error" });
          return false;
        }
      },

      deleteProxy: async (id) => {
        try {
          await env.backend.call("freebies.deleteProxy", { id });
          showMoteToast("已删除代理");
          await loadSnapshot(true);
        } catch (err) {
          showMoteToast(errMsg(err, "删除代理失败"), { tone: "error" });
        }
      },

      testProxy: async (id) => {
        setProxyBusy(id, true);
        try {
          const view = (await env.backend.call("freebies.testProxy", { id })) as {
            lastLatencyMs?: number;
            lastError?: string;
          };
          if (view.lastError) {
            showMoteToast(`代理异常：${view.lastError}`, { tone: "error" });
          } else {
            showMoteToast(`代理连通正常 (${view.lastLatencyMs ?? 0}ms)`, { tone: "success" });
          }
          await loadSnapshot(true);
        } catch (err) {
          showMoteToast(errMsg(err, "测试代理失败"), { tone: "error" });
        } finally {
          if (!disposed) setProxyBusy(id, false);
        }
      },
    };
  });

  unsubs.push(
    env.backend.subscribe("freebies.updated", () => {
      if (!disposed) {
        void store.getState().loadSnapshot(true);
      }
    }),
    env.backend.subscribe("freebies.progress", (payload) => {
      if (disposed || !payload || typeof payload !== "object") return;
      const p = payload as unknown as BatchProgressState;
      store.setState({
        batchProgress: p.status === "done" ? null : p,
      });
    }),
    env.backend.subscribe("freebies.humanActionRequired", (payload) => {
      if (disposed || !payload) return;
      store.setState((prev) => {
        const rest = prev.humanNotices.filter((n) => n.accountId !== payload.accountId);
        return { humanNotices: [payload, ...rest] };
      });
      showMoteToast(`${payload.taskName} (${payload.accountLabel})：${payload.reason}`, {
        tone: "warning",
      });
    }),
  );

  void store.getState().loadSnapshot(false);

  return Object.assign(store, {
    dispose: () => {
      if (disposed) return;
      disposed = true;
      for (const fn of unsubs) fn();
    },
  });
}

export const FreebiesStoreContext = createScopedStoreContext<FreebiesStoreState, FreebiesStore>(
  "FreebiesStore",
);
