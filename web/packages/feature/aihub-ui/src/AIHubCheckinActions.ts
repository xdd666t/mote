import type { AppEnvironment } from "@mote/app-desktop-ipc";
import { showMoteToast } from "@mote/core-design-system";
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
} from "./types";
import type { AIHubState } from "./AIHubState";
import { PlatformMetaMap } from "./platformMeta";

export type CheckinPlatformId = "workbuddy" | "trae" | "qoder";

export class AIHubCheckinActions {
  public constructor(
    private readonly env: AppEnvironment,
    private readonly state: AIHubState,
    private readonly applySnapshot: (snap: AIHubSnapshot) => void,
  ) {}

  public async importLocal(platform: AIPlatformId, target = ""): Promise<boolean> {
    this.state.setImportingPlatform(platform);
    try {
      const snap = (await this.env.backend.call("aihub.importLocal", {
        platform,
        target: target || undefined,
      })) as unknown as AIHubSnapshot;
      this.applySnapshot(snap);
      showMoteToast(`已从本机导入 ${PlatformMetaMap[platform].label} 登录态`);
      return true;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : `导入 ${PlatformMetaMap[platform].label} 失败`);
      return false;
    } finally {
      this.state.setImportingPlatform(null);
    }
  }

  public async importTokens(
    platform: AIPlatformId,
    raw: string,
    opts?: ImportTokensExtraOptions,
  ): Promise<boolean> {
    try {
      const res = await this.env.backend.call("aihub.importTokens", {
        platform,
        raw,
        variant: opts?.variant || undefined,
        channel: opts?.channel || undefined,
      });
      if (res.snapshot) {
        this.applySnapshot(res.snapshot as unknown as AIHubSnapshot);
      }
      showMoteToast(`成功导入 ${res.importedCount} 个 ${PlatformMetaMap[platform].label} 账号`);
      return true;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "导入凭据失败");
      return false;
    }
  }

  public async startOAuth(
    platform: AIPlatformId,
    mode: "browser" | "device" = "browser",
    reauthAccountId = "",
    opts?: StartOAuthExtraOptions,
  ): Promise<OAuthSessionView | null> {
    try {
      const session = (await this.env.backend.call("aihub.startOAuth", {
        platform,
        mode,
        reauthAccountId,
        variant: opts?.variant || undefined,
        channel: opts?.channel || undefined,
        region: opts?.region || undefined,
        startUrl: opts?.startUrl || undefined,
      })) as unknown as OAuthSessionView;
      if (session.authUrl) {
        await this.env.backend.call("host.openExternal", { url: session.authUrl }).catch(() => {});
      }
      return session;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "发起 OAuth 授权失败");
      return null;
    }
  }

  public async performPlatformCheckin(platform: CheckinPlatformId, id: string): Promise<void> {
    this.state.setBusyCheckinId(`${platform}:${id}`);
    try {
      const res =
        platform === "workbuddy"
          ? await this.env.backend.call("aihub.workbuddyCheckin", { id })
          : await this.env.backend.call("aihub.platformCheckin", { platform, id });
      if (res.snapshot) {
        this.applySnapshot(res.snapshot as unknown as AIHubSnapshot);
      }
      if (platform === "workbuddy") {
        const st = res.state as unknown as WorkBuddyCheckinState | undefined;
        showMoteToast(st?.lastMessage || (st?.checkedInToday ? `签到完成，连续 ${st.streakDays} 天` : "签到完成"));
      } else if (platform === "trae") {
        const st = res.state as unknown as TraeCheckinState | undefined;
        showMoteToast(st?.lastMessage || (st?.checkedInToday ? "Trae CN 今日已签到" : "Trae CN 签到完成"));
      } else {
        const st = res.state as unknown as QoderCheckinState | undefined;
        showMoteToast(st?.lastMessage || (st?.checkedInToday ? "Qoder CN 今日已签到" : "Qoder CN 签到完成"));
      }
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "每日签到失败");
    } finally {
      this.state.setBusyCheckinId(null);
    }
  }

  public async performPlatformCheckinAll(platform: CheckinPlatformId): Promise<void> {
    this.state.setBatchBusy(true);
    try {
      const res =
        platform === "workbuddy"
          ? await this.env.backend.call("aihub.workbuddyCheckinAll", { trigger: "manual" })
          : await this.env.backend.call("aihub.platformCheckinAll", { platform, trigger: "manual" });
      if (res.snapshot) {
        this.applySnapshot(res.snapshot as unknown as AIHubSnapshot);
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
      this.state.setBatchBusy(false);
    }
  }
}
