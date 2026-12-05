import type { AppEnvironment } from "@mote/app-desktop-ipc";
import { OperationTraceKeys, type OperationTraceKey } from "@mote/core-persistence";
import type {
  AIHubProgressEvent,
  AIHubSnapshot,
  AIPlatformId,
  AIPlatformScope,
  AutoBackupSettings,
  OAuthSessionView,
  SwitchAccountResult,
  WorkBuddyAutoCheckinSettings,
  WorkBuddyCheckinLogRecord,
  WorkBuddyCheckinState,
} from "@mote/domain";
import { showMoteToast } from "@mote/core-design-system";
import { collectAllTags } from "./accountFilters";
import { AIHubState, type AIHubHealthFilter, type AIHubSortBy, type AIHubViewMode } from "./AIHubState";
import { AIHubTransferActions } from "./AIHubTransferActions";
import { PlatformMetaMap } from "./platformMeta";

export interface CodexAPIKeyForm {
  readonly id?: string;
  readonly name: string;
  readonly apiKey: string;
  readonly baseUrl: string;
  readonly model: string;
  readonly notes: string;
}

export interface SettingsUpdatePatch {
  readonly autoRefreshMinutes?: number;
  readonly restartOnSwitch?: boolean;
  readonly privacyMode?: boolean;
  readonly customClientPaths?: Record<string, string>;
  readonly codexSyncWsl?: boolean;
  readonly codexWslConfigDir?: string;
  readonly codexRestartAppOnSwitch?: boolean;
  readonly codexSpecifiedAppPath?: string;
  readonly antigravitySyncIde?: boolean;
  readonly antigravitySyncCli?: boolean;
  readonly workbuddyAutoCheckin?: WorkBuddyAutoCheckinSettings;
  readonly autoBackup?: AutoBackupSettings;
}

export class AIHubViewModel {
  public readonly state = new AIHubState();
  public readonly transfer: AIHubTransferActions;
  private readonly env: AppEnvironment;
  private readonly unsubUpdated: () => void;
  private readonly unsubProgress: () => void;
  private readonly unsubTrace: () => void;
  private progressClearTimer: ReturnType<typeof setTimeout> | null = null;

  public constructor(env: AppEnvironment) {
    this.env = env;
    this.transfer = new AIHubTransferActions(env, this.state);

    this.hydrateFromTrace();
    this.unsubTrace =
      typeof env.traceManager.subscribe === "function"
        ? env.traceManager.subscribe(() => this.hydrateFromTrace())
        : () => {};

    this.unsubUpdated = env.backend.subscribe("aihub.updated", (payload) => {
      if (payload && typeof payload === "object") {
        this.applySnapshot(payload as unknown as AIHubSnapshot);
      }
    });
    this.unsubProgress = env.backend.subscribe("aihub.progress", (payload) => {
      if (!payload || typeof payload !== "object") return;
      const ev = payload as unknown as AIHubProgressEvent;
      if (this.progressClearTimer) {
        clearTimeout(this.progressClearTimer);
        this.progressClearTimer = null;
      }
      this.state.setProgress(ev);
      if (ev.status === "completed" || ev.status === "failed") {
        this.progressClearTimer = setTimeout(() => {
          this.state.setProgress(null);
        }, 3000);
      }
    });
    void this.load();
  }

  public dispose(): void {
    this.unsubTrace();
    this.unsubUpdated();
    this.unsubProgress();
    if (this.progressClearTimer) {
      clearTimeout(this.progressClearTimer);
      this.progressClearTimer = null;
    }
  }

  private writeTraceBatch(updates: Partial<Record<OperationTraceKey, string>>): void {
    if (typeof this.env.traceManager.setBatch === "function") {
      this.env.traceManager.setBatch(updates);
      return;
    }
    for (const [k, v] of Object.entries(updates)) {
      if (typeof v === "string") {
        this.env.traceManager.set(k as OperationTraceKey, v);
      }
    }
  }

  private hydrateFromTrace(): void {
    const savedScope = this.env.traceManager.get(OperationTraceKeys.aihubActivePlatform);
    if (savedScope === "all" || savedScope === "codex" || savedScope === "antigravity" || savedScope === "workbuddy") {
      this.state.setActivePlatform(savedScope);
    }
    const savedView = this.env.traceManager.get(OperationTraceKeys.aihubViewMode);
    if (savedView === "grid" || savedView === "list") {
      this.state.setViewMode(savedView);
    }
    const savedSort = this.env.traceManager.get(OperationTraceKeys.aihubSortBy);
    if (
      savedSort === "manual" ||
      savedSort === "quota_desc" ||
      savedSort === "quota_asc" ||
      savedSort === "reset_asc" ||
      savedSort === "recent"
    ) {
      this.state.setSortBy(savedSort);
    }
    this.state.setSearchQuery(this.env.traceManager.get(OperationTraceKeys.aihubSearchQuery));
    this.state.setGroupFilter(this.env.traceManager.get(OperationTraceKeys.aihubGroupFilter));
    this.state.setTierFilter(this.env.traceManager.get(OperationTraceKeys.aihubTierFilter));
    const savedHealth = this.env.traceManager.get(OperationTraceKeys.aihubHealthFilter);
    if (
      savedHealth === "all" ||
      savedHealth === "healthy" ||
      savedHealth === "low" ||
      savedHealth === "reauth" ||
      savedHealth === "expiring"
    ) {
      this.state.setHealthFilter(savedHealth);
    }
    this.state.setTagFilter(this.env.traceManager.get(OperationTraceKeys.aihubTagFilter));
  }

  private applySnapshot(snap: AIHubSnapshot): void {
    this.state.setSnapshot(snap);
    const stalePatches: Partial<Record<OperationTraceKey, string>> = {};
    if (
      this.state.groupFilter &&
      this.state.groupFilter !== "__ungrouped__" &&
      !snap.groups.some((g) => g.id === this.state.groupFilter)
    ) {
      this.state.setGroupFilter("");
      stalePatches[OperationTraceKeys.aihubGroupFilter] = "";
    }
    if (this.state.tagFilter) {
      const tags = collectAllTags(snap.codexAccounts, snap.antigravityAccounts, snap.workBuddyAccounts);
      if (!tags.includes(this.state.tagFilter)) {
        this.state.setTagFilter("");
        stalePatches[OperationTraceKeys.aihubTagFilter] = "";
      }
    }
    if (Object.keys(stalePatches).length > 0) {
      this.writeTraceBatch(stalePatches);
    }
  }

  public setActivePlatform(scope: AIPlatformScope): void {
    if (this.state.activePlatform === scope) return;
    this.state.setActivePlatform(scope);
    this.writeTraceBatch({
      [OperationTraceKeys.aihubActivePlatform]: scope,
      [OperationTraceKeys.aihubGroupFilter]: "",
      [OperationTraceKeys.aihubTierFilter]: "",
    });
  }

  public setViewMode(mode: AIHubViewMode): void {
    this.state.setViewMode(mode);
    this.env.traceManager.set(OperationTraceKeys.aihubViewMode, mode);
  }

  public setSortBy(sort: AIHubSortBy): void {
    this.state.setSortBy(sort);
    this.env.traceManager.set(OperationTraceKeys.aihubSortBy, sort);
  }

  public setSearchQuery(query: string): void {
    this.state.setSearchQuery(query);
    this.env.traceManager.set(OperationTraceKeys.aihubSearchQuery, query);
  }

  public setGroupFilter(groupId: string): void {
    this.state.setGroupFilter(groupId);
    this.env.traceManager.set(OperationTraceKeys.aihubGroupFilter, groupId);
  }

  public setTierFilter(tier: string): void {
    this.state.setTierFilter(tier);
    this.env.traceManager.set(OperationTraceKeys.aihubTierFilter, tier);
  }

  public setHealthFilter(health: AIHubHealthFilter): void {
    this.state.setHealthFilter(health);
    this.env.traceManager.set(OperationTraceKeys.aihubHealthFilter, health);
  }

  public setTagFilter(tag: string): void {
    this.state.setTagFilter(tag);
    this.env.traceManager.set(OperationTraceKeys.aihubTagFilter, tag);
  }

  public resetFilters(): void {
    this.state.resetFilters();
    this.writeTraceBatch({
      [OperationTraceKeys.aihubSearchQuery]: "",
      [OperationTraceKeys.aihubGroupFilter]: "",
      [OperationTraceKeys.aihubTierFilter]: "",
      [OperationTraceKeys.aihubHealthFilter]: "all",
      [OperationTraceKeys.aihubTagFilter]: "",
    });
  }

  public async load(): Promise<void> {
    this.state.setLoading(true);
    try {
      const snap = (await this.env.backend.call("aihub.snapshot", {})) as unknown as AIHubSnapshot;
      this.applySnapshot(snap);
    } catch (err) {
      this.state.setLoading(false);
      showMoteToast(err instanceof Error ? err.message : "加载 AI 额度数据失败");
    }
  }

  public async reconcileLocal(): Promise<void> {
    this.state.setReconciling(true);
    try {
      const snap = (await this.env.backend.call("aihub.reconcileLocal", {})) as unknown as AIHubSnapshot;
      this.state.setSnapshot(snap);
      showMoteToast("已重新对账本机三平台登录状态");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "本机对账失败");
    } finally {
      this.state.setReconciling(false);
    }
  }

  public async restartClient(platform: AIPlatformId, target = ""): Promise<void> {
    try {
      await this.env.backend.call("aihub.restartClient", { platform, target });
      showMoteToast(`已重启 ${PlatformMetaMap[platform].label}${target ? ` (${target})` : ""}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "重启客户端失败");
    }
  }

  public async updateSettings(patch: SettingsUpdatePatch): Promise<void> {
    try {
      const snap = (await this.env.backend.call("aihub.updateSettings", patch as Record<string, unknown>)) as unknown as AIHubSnapshot;
      this.state.setSnapshot(snap);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "保存设置失败");
    }
  }

  public async togglePrivacyMode(): Promise<void> {
    const cur = this.state.snapshot?.settings.privacyMode ?? false;
    await this.updateSettings({ privacyMode: !cur });
  }

  public async importLocal(platform: AIPlatformId): Promise<boolean> {
    this.state.setImportingPlatform(platform);
    try {
      const snap = (await this.env.backend.call("aihub.importLocal", { platform })) as unknown as AIHubSnapshot;
      this.state.setSnapshot(snap);
      showMoteToast(`已从本机导入 ${PlatformMetaMap[platform].label} 登录态`);
      return true;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : `导入 ${PlatformMetaMap[platform].label} 失败`);
      return false;
    } finally {
      this.state.setImportingPlatform(null);
    }
  }

  public async importAllDetectedLocal(): Promise<void> {
    const detected = (this.state.snapshot?.clients ?? []).filter((c) => c.detected);
    if (detected.length === 0) {
      showMoteToast("未检测到已登录的本机客户端");
      return;
    }
    let okCount = 0;
    for (const c of detected) {
      const ok = await this.importLocal(c.platform);
      if (ok) okCount++;
    }
    showMoteToast(`批量本机导入完成：成功 ${okCount}/${detected.length}`);
  }

  public async importTokens(platform: AIPlatformId, raw: string): Promise<boolean> {
    try {
      const res = await this.env.backend.call("aihub.importTokens", { platform, raw });
      if (res.snapshot) {
        this.state.setSnapshot(res.snapshot as unknown as AIHubSnapshot);
      }
      showMoteToast(`成功导入 ${res.importedCount} 个 ${PlatformMetaMap[platform].label} 账号`);
      return true;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "导入凭据失败");
      return false;
    }
  }

  public async startOAuth(platform: AIPlatformId, mode: "browser" | "device" = "browser", reauthAccountId = ""): Promise<OAuthSessionView | null> {
    try {
      const session = (await this.env.backend.call("aihub.startOAuth", {
        platform,
        mode,
        reauthAccountId,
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

  public async submitOAuthCallback(platform: AIPlatformId, loginId: string, callbackUrl: string): Promise<boolean> {
    try {
      const snap = (await this.env.backend.call("aihub.submitOAuthCallback", {
        platform,
        loginId,
        callbackUrl,
      })) as unknown as AIHubSnapshot;
      this.state.setSnapshot(snap);
      showMoteToast("手动回调授权成功");
      return true;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "回调解析失败");
      return false;
    }
  }

  public async cancelOAuth(loginId = ""): Promise<void> {
    try {
      const snap = (await this.env.backend.call("aihub.cancelOAuth", { loginId })) as unknown as AIHubSnapshot;
      this.state.setSnapshot(snap);
    } catch {
      // ignore cancel errors
    }
  }

  public async upsertCodexApiKey(form: CodexAPIKeyForm): Promise<boolean> {
    try {
      const snap = (await this.env.backend.call("aihub.upsertCodexApiKey", {
        id: form.id,
        name: form.name,
        apiKey: form.apiKey,
        baseUrl: form.baseUrl,
        model: form.model,
        notes: form.notes,
      })) as unknown as AIHubSnapshot;
      this.state.setSnapshot(snap);
      showMoteToast(form.id ? "Codex API Key 配置已更新" : "已新增 Codex API Key 账号");
      return true;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "保存 API Key 失败");
      return false;
    }
  }

  public async refreshAccount(platform: AIPlatformId, id: string, force = true): Promise<void> {
    const key = `${platform}:${id}`;
    this.state.setBusyRefreshKey(key);
    try {
      const snap = (await this.env.backend.call("aihub.refreshAccount", { platform, id, force })) as unknown as AIHubSnapshot;
      this.state.setSnapshot(snap);
      showMoteToast("已刷新最新真实配额");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "刷新配额失败");
    } finally {
      this.state.setBusyRefreshKey(null);
    }
  }

  public async refreshAll(scope: AIPlatformScope = this.state.activePlatform, force = true): Promise<void> {
    this.state.setRefreshingAll(true);
    try {
      const snap = (await this.env.backend.call("aihub.refreshAll", { scope, force })) as unknown as AIHubSnapshot;
      this.state.setSnapshot(snap);
      showMoteToast("已完成批量配额刷新");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "部分账号刷新失败，请查看卡片状态");
    } finally {
      this.state.setRefreshingAll(false);
    }
  }

  public async switchAccount(platform: AIPlatformId, id: string, restartClient?: boolean): Promise<void> {
    const key = `${platform}:${id}`;
    this.state.setBusySwitchKey(key);
    try {
      const res = (await this.env.backend.call("aihub.switchAccount", {
        platform,
        id,
        restartClient,
      })) as unknown as SwitchAccountResult;
      if (res.snapshot) {
        this.state.setSnapshot(res.snapshot);
      }
      const wslNote = res.wslSynced ? "（已同步 WSL）" : "";
      if (res.restartWarn) {
        showMoteToast(`已切至 ${res.accountLabel}${wslNote}，提示：${res.restartWarn}`);
      } else if (res.restarted) {
        showMoteToast(`已切至 ${res.accountLabel}${wslNote} 并重启客户端`);
      } else {
        showMoteToast(`已写入 ${PlatformMetaMap[platform].label} 本机凭据：${res.accountLabel}${wslNote}`);
      }
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "切换账号失败");
    } finally {
      this.state.setBusySwitchKey(null);
    }
  }

  public async performWorkBuddyCheckin(id: string): Promise<void> {
    this.state.setBusyCheckinId(id);
    try {
      const res = await this.env.backend.call("aihub.workbuddyCheckin", { id });
      if (res.snapshot) {
        this.state.setSnapshot(res.snapshot as unknown as AIHubSnapshot);
      }
      const st = res.state as unknown as WorkBuddyCheckinState | undefined;
      showMoteToast(st?.lastMessage || (st?.checkedInToday ? `签到完成，连续 ${st.streakDays} 天` : "签到完成"));
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "每日签到失败");
    } finally {
      this.state.setBusyCheckinId(null);
    }
  }

  public async performWorkBuddyCheckinAll(): Promise<void> {
    this.state.setBatchBusy(true);
    try {
      const res = await this.env.backend.call("aihub.workbuddyCheckinAll", { trigger: "manual" });
      if (res.snapshot) {
        this.state.setSnapshot(res.snapshot as unknown as AIHubSnapshot);
      }
      const log = res.log as unknown as WorkBuddyCheckinLogRecord | undefined;
      if (log) {
        showMoteToast(`批量签到完成：新签 ${log.successCount}、已签 ${log.alreadyCheckedCount}、失败 ${log.failedCount}`);
      }
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "批量签到失败");
    } finally {
      this.state.setBatchBusy(false);
    }
  }

  public async reorderAccounts(platform: AIPlatformId, orderedIds: string[]): Promise<void> {
    try {
      const snap = (await this.env.backend.call("aihub.reorderAccounts", { platform, orderedIds })) as unknown as AIHubSnapshot;
      this.state.setSnapshot(snap);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "保存排序失败");
    }
  }

  public async updateAccountMeta(platform: AIPlatformId, id: string, notes: string, tags: string[], groupId?: string): Promise<boolean> {
    try {
      const snap = (await this.env.backend.call("aihub.updateAccountMeta", {
        platform,
        id,
        notes,
        tags,
        groupId,
      })) as unknown as AIHubSnapshot;
      this.state.setSnapshot(snap);
      showMoteToast("账号资料已保存");
      return true;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "保存资料失败");
      return false;
    }
  }

  public async deleteAccounts(platform: AIPlatformId, ids: readonly string[]): Promise<void> {
    if (ids.length === 0) return;
    try {
      const snap =
        ids.length === 1
          ? ((await this.env.backend.call("aihub.deleteAccount", { platform, id: ids[0]! })) as unknown as AIHubSnapshot)
          : ((await this.env.backend.call("aihub.batchDelete", { platform, ids: [...ids] })) as unknown as AIHubSnapshot);
      this.state.setSnapshot(snap);
      this.state.setDeleteTarget(null);
      this.state.clearSelection();
      showMoteToast(`已移入加密回收站（${ids.length} 个账号，可随时恢复）`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "移入回收站失败");
    }
  }

  public async batchRefresh(platform: AIPlatformId, ids: readonly string[]): Promise<void> {
    if (ids.length === 0) return;
    this.state.setBatchBusy(true);
    try {
      const snap = (await this.env.backend.call("aihub.batchRefresh", { platform, ids: [...ids], force: true })) as unknown as AIHubSnapshot;
      this.state.setSnapshot(snap);
      showMoteToast(`已完成 ${ids.length} 个选中账号配额刷新`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "批量刷新存在失败项");
    } finally {
      this.state.setBatchBusy(false);
    }
  }

  public async batchUpdateTags(platform: AIPlatformId, ids: readonly string[], mode: "add" | "replace" | "remove", tags: string[]): Promise<void> {
    if (ids.length === 0) return;
    this.state.setBatchBusy(true);
    try {
      const snap = (await this.env.backend.call("aihub.batchUpdateTags", { platform, ids: [...ids], mode, tags })) as unknown as AIHubSnapshot;
      this.state.setSnapshot(snap);
      showMoteToast(`已更新 ${ids.length} 个账号标签`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "批量更新标签失败");
    } finally {
      this.state.setBatchBusy(false);
    }
  }

  public async batchAssignGroup(platform: AIPlatformId, ids: readonly string[], groupId: string): Promise<void> {
    if (ids.length === 0) return;
    this.state.setBatchBusy(true);
    try {
      const snap = (await this.env.backend.call("aihub.batchAssignGroup", { platform, ids: [...ids], groupId })) as unknown as AIHubSnapshot;
      this.state.setSnapshot(snap);
      showMoteToast(groupId ? `已将 ${ids.length} 个账号移入分组` : `已将 ${ids.length} 个账号移出分组`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "批量分组失败");
    } finally {
      this.state.setBatchBusy(false);
    }
  }

  public async upsertGroup(platform: AIPlatformId, name: string, id = ""): Promise<boolean> {
    try {
      const res = await this.env.backend.call("aihub.upsertGroup", { platform, id, name });
      if (res.snapshot) {
        this.state.setSnapshot(res.snapshot as unknown as AIHubSnapshot);
      }
      showMoteToast(id ? "分组已重命名" : `已新建分组「${name}」`);
      return true;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "保存分组失败");
      return false;
    }
  }

  public async deleteGroup(id: string): Promise<void> {
    try {
      const snap = (await this.env.backend.call("aihub.deleteGroup", { id })) as unknown as AIHubSnapshot;
      this.state.setSnapshot(snap);
      showMoteToast("已删除分组（账号已保留）");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "删除分组失败");
    }
  }

  public async pickClientExecutable(label: string): Promise<string | null> {
    try {
      const res = await this.env.backend.call("host.pickFile", { title: `选择 ${label} 可执行文件` });
      return res.path;
    } catch {
      return null;
    }
  }

  public async openExternal(url: string): Promise<void> {
    if (!url) return;
    await this.env.backend.call("host.openExternal", { url }).catch(() => {});
  }

  public async copyText(text: string, label = "内容"): Promise<void> {
    if (!text) return;
    await this.env.backend.call("host.writeClipboard", { text }).catch(() => {});
    showMoteToast(`已复制${label}`);
  }
}
