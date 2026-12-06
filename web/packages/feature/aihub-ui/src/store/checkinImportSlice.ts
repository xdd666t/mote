import type { AppEnvironment } from "@mote/app-desktop-ipc";
import { showMoteToast } from "@mote/core-design-system";
import { PlatformMetaMap } from "../platformMeta";
import type {
  AIHubSnapshot,
  AIPlatformId,
  ImportTokensExtraOptions,
  OAuthSessionView,
  PlatformCheckinLogRecord,
  QoderCheckinState,
  StartOAuthExtraOptions,
  TraeCheckinState,
  WorkBuddyCheckinState,
} from "../types";
import type { CheckinPlatformId } from "./types";

export interface AIHubCheckinImportSlice {
  readonly busyCheckinId: string | null;
  readonly importingPlatform: AIPlatformId | null;

  readonly importLocal: (platform: AIPlatformId, target?: string) => Promise<boolean>;
  readonly importAllDetectedLocal: () => Promise<void>;
  readonly importTokens: (
    platform: AIPlatformId,
    raw: string,
    opts?: ImportTokensExtraOptions,
  ) => Promise<boolean>;
  readonly startOAuth: (
    platform: AIPlatformId,
    mode?: "browser" | "device",
    reauthAccountId?: string,
    opts?: StartOAuthExtraOptions,
  ) => Promise<OAuthSessionView | null>;
  readonly submitOAuthCallback: (
    platform: AIPlatformId,
    loginId: string,
    callbackUrl: string,
  ) => Promise<boolean>;
  readonly cancelOAuth: (loginId?: string) => Promise<void>;
  readonly performWorkBuddyCheckin: (id: string) => Promise<void>;
  readonly performWorkBuddyCheckinAll: () => Promise<void>;
  readonly performPlatformCheckin: (platform: CheckinPlatformId, id: string) => Promise<void>;
  readonly performPlatformCheckinAll: (platform: CheckinPlatformId) => Promise<void>;
}

interface CheckinImportHostState {
  readonly snapshot: AIHubSnapshot | null;
  readonly batchBusy: boolean;
  readonly busyCheckinId: string | null;
  readonly importingPlatform: AIPlatformId | null;
  readonly applySnapshot: (snap: AIHubSnapshot) => void;
}

export function createAIHubCheckinImportSlice(
  env: AppEnvironment,
  set: (
    partial: Partial<Pick<CheckinImportHostState, "batchBusy" | "busyCheckinId" | "importingPlatform">>,
  ) => void,
  get: () => CheckinImportHostState,
): AIHubCheckinImportSlice {
  const importLocal = async (platform: AIPlatformId, target = ""): Promise<boolean> => {
    set({ importingPlatform: platform });
    try {
      const snap = (await env.backend.call("aihub.importLocal", {
        platform,
        target: target || undefined,
      })) as unknown as AIHubSnapshot;
      get().applySnapshot(snap);
      showMoteToast(`已从本机导入 ${PlatformMetaMap[platform].label} 登录态`);
      return true;
    } catch (err) {
      showMoteToast(
        err instanceof Error ? err.message : `导入 ${PlatformMetaMap[platform].label} 失败`,
      );
      return false;
    } finally {
      set({ importingPlatform: null });
    }
  };

  const performPlatformCheckin = async (
    platform: CheckinPlatformId,
    id: string,
  ): Promise<void> => {
    set({ busyCheckinId: `${platform}:${id}` });
    try {
      const res =
        platform === "workbuddy"
          ? await env.backend.call("aihub.workbuddyCheckin", { id })
          : await env.backend.call("aihub.platformCheckin", { platform, id });
      if (res.snapshot) {
        get().applySnapshot(res.snapshot as unknown as AIHubSnapshot);
      }
      if (platform === "workbuddy") {
        const st = res.state as unknown as WorkBuddyCheckinState | undefined;
        showMoteToast(
          st?.lastMessage || (st?.checkedInToday ? "WorkBuddy 今日已签到" : "签到完成"),
        );
      } else if (platform === "trae") {
        const st = res.state as unknown as TraeCheckinState | undefined;
        showMoteToast(
          st?.lastMessage || (st?.checkedInToday ? "Trae CN 今日已签到" : "Trae CN 签到完成"),
        );
      } else {
        const st = res.state as unknown as QoderCheckinState | undefined;
        showMoteToast(
          st?.lastMessage || (st?.checkedInToday ? "Qoder CN 今日已签到" : "Qoder CN 签到完成"),
        );
      }
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "每日签到失败");
    } finally {
      set({ busyCheckinId: null });
    }
  };

  const performPlatformCheckinAll = async (platform: CheckinPlatformId): Promise<void> => {
    set({ batchBusy: true });
    try {
      const res =
        platform === "workbuddy"
          ? await env.backend.call("aihub.workbuddyCheckinAll", { trigger: "manual" })
          : await env.backend.call("aihub.platformCheckinAll", { platform, trigger: "manual" });
      if (res.snapshot) {
        get().applySnapshot(res.snapshot as unknown as AIHubSnapshot);
      }
      const log = res.log as unknown as PlatformCheckinLogRecord | undefined;
      if (log) {
        showMoteToast(
          `${PlatformMetaMap[platform].label} 批量签到完成：新签 ${log.successCount}、已签 ${log.alreadyCheckedCount}、失败 ${log.failedCount}`,
        );
      }
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "批量签到失败");
    } finally {
      set({ batchBusy: false });
    }
  };

  return {
    busyCheckinId: null,
    importingPlatform: null,

    importLocal,

    importAllDetectedLocal: async () => {
      const detected = (get().snapshot?.clients ?? []).filter((c) => c.detected);
      if (detected.length === 0) {
        showMoteToast("未检测到已登录的本机客户端");
        return;
      }
      let okCount = 0;
      for (const c of detected) {
        const ok = await importLocal(c.platform);
        if (ok) okCount++;
      }
      showMoteToast(`批量本机导入完成：成功 ${okCount}/${detected.length}`);
    },

    importTokens: async (platform, raw, opts) => {
      try {
        const res = await env.backend.call("aihub.importTokens", {
          platform,
          raw,
          variant: opts?.variant || undefined,
          channel: opts?.channel || undefined,
        });
        if (res.snapshot) {
          get().applySnapshot(res.snapshot as unknown as AIHubSnapshot);
        }
        showMoteToast(`成功导入 ${res.importedCount} 个 ${PlatformMetaMap[platform].label} 账号`);
        return true;
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "导入凭据失败");
        return false;
      }
    },

    startOAuth: async (platform, mode = "browser", reauthAccountId = "", opts) => {
      try {
        const session = (await env.backend.call("aihub.startOAuth", {
          platform,
          mode,
          reauthAccountId,
          variant: opts?.variant || undefined,
          channel: opts?.channel || undefined,
          region: opts?.region || undefined,
          startUrl: opts?.startUrl || undefined,
        })) as unknown as OAuthSessionView;
        if (session.authUrl) {
          await env.backend.call("host.openExternal", { url: session.authUrl }).catch(() => {});
        }
        return session;
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "发起 OAuth 授权失败");
        return null;
      }
    },

    submitOAuthCallback: async (platform, loginId, callbackUrl) => {
      try {
        const snap = (await env.backend.call("aihub.submitOAuthCallback", {
          platform,
          loginId,
          callbackUrl,
        })) as unknown as AIHubSnapshot;
        get().applySnapshot(snap);
        showMoteToast("手动回调授权成功");
        return true;
      } catch (err) {
        showMoteToast(err instanceof Error ? err.message : "回调解析失败");
        return false;
      }
    },

    cancelOAuth: async (loginId = "") => {
      try {
        const snap = (await env.backend.call("aihub.cancelOAuth", {
          loginId,
        })) as unknown as AIHubSnapshot;
        get().applySnapshot(snap);
      } catch {
        // ignore cancel errors
      }
    },

    performWorkBuddyCheckin: (id) => performPlatformCheckin("workbuddy", id),
    performWorkBuddyCheckinAll: () => performPlatformCheckinAll("workbuddy"),
    performPlatformCheckin,
    performPlatformCheckinAll,
  };
}
