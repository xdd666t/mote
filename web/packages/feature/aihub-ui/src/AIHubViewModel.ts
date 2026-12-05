import "./generated/rpcContract";
import "./traceMigration";
import type { AppEnvironment } from "@mote/app-desktop-ipc";
import { AIHubTraceKeys, type AIHubTraceKey } from "./generated/traceKeys";
import type {
  AIHubProgressEvent,
  AIHubSnapshot,
  AIPlatformId,
  AIPlatformScope,
  AutoBackupSettings,
  AutoGuardSettings,
  FloatingCardState,
  ManagedInstance,
  OAuthSessionView,
  SwitchAccountResult,
  WakeupHistoryEntry,
  WakeupTask,
  WorkBuddyAutoCheckinSettings,
  WorkBuddyCheckinLogRecord,
  WorkBuddyCheckinState,
} from "./types";
import { showMoteToast } from "@mote/core-design-system";
import { collectScopedTags } from "./accountFilters";
import { collectResetExpiredTargets } from "./quotaEffective";
import {
  AIHubPlatformIds,
  AIHubState,
  AIHubTabScopes,
  parseHiddenPlatforms,
  parseTabFilterState,
  serializeHiddenPlatforms,
  serializeTabFilterState,
  type AIHubConfigPreset,
  type AIHubHealthFilter,
  type AIHubSortBy,
  type AIHubViewMode,
} from "./AIHubState";
import { AIHubTransferActions } from "./AIHubTransferActions";
import { PlatformMetaMap } from "./platformMeta";

const TabFilterTraceKeyMap: Record<AIPlatformScope, AIHubTraceKey> = {
  all: AIHubTraceKeys.aihubTabFilterAll,
  codex: AIHubTraceKeys.aihubTabFilterCodex,
  antigravity: AIHubTraceKeys.aihubTabFilterAntigravity,
  workbuddy: AIHubTraceKeys.aihubTabFilterWorkbuddy,
};

export interface CodexAPIKeyForm {
  readonly id?: string;
  readonly name: string;
  readonly apiKey: string;
  readonly baseUrl: string;
  readonly model: string;
  readonly notes: string;
}

export interface SettingsUpdatePatch {
  readonly activeRefreshMinutes?: number;
  readonly autoRefreshMinutes?: number;
  readonly codexRefreshPlanFilter?: readonly string[];
  readonly restartOnSwitch?: boolean;
  readonly privacyMode?: boolean;
  readonly customClientPaths?: Record<string, string>;
  readonly codexSyncWsl?: boolean;
  readonly codexWslConfigDir?: string;
  readonly codexRestartAppOnSwitch?: boolean;
  readonly codexSpecifiedAppPath?: string;
  readonly antigravitySyncIde?: boolean;
  readonly antigravitySyncCli?: boolean;
  readonly antigravityStrictCliMode?: boolean;
  readonly workbuddyAutoCheckin?: WorkBuddyAutoCheckinSettings;
  readonly autoBackup?: AutoBackupSettings;
  readonly autoGuard?: AutoGuardSettings;
  readonly wakeupRiskAccepted?: boolean;
}

export interface SwitchAccountCallOptions {
  readonly restartClient?: boolean;
  readonly target?: string;
  readonly workDir?: string;
  readonly instanceId?: string;
  readonly trigger?: string;
}

export interface ManagedInstanceForm {
  readonly id?: string;
  readonly platform: AIPlatformId;
  readonly name: string;
  readonly bindAccountId?: string;
  readonly launchMode?: "app" | "cli";
  readonly workDir?: string;
  readonly extraArgs?: string;
}

export interface WakeupTaskForm {
  readonly id?: string;
  readonly platform: AIPlatformId;
  readonly name: string;
  readonly enabled: boolean;
  readonly mode: "schedule" | "on_reset";
  readonly times?: readonly string[];
  readonly accountIds?: readonly string[];
  readonly model?: string;
}

export class AIHubViewModel {
  public readonly state = new AIHubState();
  public readonly transfer: AIHubTransferActions;
  private readonly env: AppEnvironment;
  private readonly unsubUpdated: () => void;
  private readonly unsubProgress: () => void;
  private readonly unsubTrace: () => void;
  private progressClearTimer: ReturnType<typeof setTimeout> | null = null;
  private readonly expiredRefreshCooldown = new Map<string, number>();

  public constructor(env: AppEnvironment) {
    this.env = env;
    this.transfer = new AIHubTransferActions(env, this.state, (snap) => this.applySnapshot(snap), (scopes) => scopes.forEach((s) => this.persistTabFilter(s)));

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

  private writeTraceBatch(updates: Partial<Record<AIHubTraceKey, string>>): void {
    if (typeof this.env.traceManager.setBatch === "function") {
      this.env.traceManager.setBatch(updates);
      return;
    }
    for (const [k, v] of Object.entries(updates)) {
      if (typeof v === "string") {
        this.env.traceManager.set(k as AIHubTraceKey, v);
      }
    }
  }

  private persistTabFilter(scope: AIPlatformScope): void {
    const key = TabFilterTraceKeyMap[scope];
    this.env.traceManager.set(key, serializeTabFilterState(this.state.getTabFilterState(scope)));
  }

  private hydrateFromTrace(): void {
    const savedScope = this.env.traceManager.get(AIHubTraceKeys.aihubActivePlatform);
    if (savedScope === "all" || savedScope === "codex" || savedScope === "antigravity" || savedScope === "workbuddy") {
      this.state.setActivePlatform(savedScope);
    }
    const savedHidden = this.env.traceManager.get(AIHubTraceKeys.aihubHiddenPlatforms);
    this.state.setHiddenPlatforms(parseHiddenPlatforms(savedHidden));
    const savedView = this.env.traceManager.get(AIHubTraceKeys.aihubViewMode);
    if (savedView === "grid" || savedView === "list" || savedView === "compact") {
      this.state.setViewMode(savedView);
    }
    for (const scope of AIHubTabScopes) {
      const raw = this.env.traceManager.get(TabFilterTraceKeyMap[scope]);
      this.state.setTabFilterState(scope, parseTabFilterState(scope, raw));
    }
    if (this.state.snapshot) {
      this.reconcileFiltersWithSnapshot(this.state.snapshot);
    }
  }

  private applySnapshot(snap: AIHubSnapshot): void {
    this.state.setSnapshot(snap);
    this.reconcileFiltersWithSnapshot(snap);
  }

  private reconcileFiltersWithSnapshot(snap: AIHubSnapshot): void {
    const stalePatches: Partial<Record<AIHubTraceKey, string>> = {};
    for (const scope of AIHubTabScopes) {
      const cur = this.state.getTabFilterState(scope);
      const scopedGroups = scope === "all" ? snap.groups : snap.groups.filter((g) => g.platform === scope);
      const validGroupIds = new Set(scopedGroups.map((g) => g.id));
      const validTags = new Set(
        collectScopedTags(scope, snap.codexAccounts, snap.antigravityAccounts, snap.workBuddyAccounts, snap.tags),
      );
      const patch: {
        groupFilters?: readonly string[];
        tagFilters?: readonly string[];
        presets?: readonly AIHubConfigPreset[];
      } = {};
      if (cur.groupFilters.length > 0) {
        const nextGroups = cur.groupFilters.filter((gid) => gid === "__ungrouped__" || validGroupIds.has(gid));
        if (nextGroups.length !== cur.groupFilters.length) {
          patch.groupFilters = nextGroups;
        }
      }
      if (cur.tagFilters.length > 0) {
        const nextTags = cur.tagFilters.filter((t) => validTags.has(t));
        if (nextTags.length !== cur.tagFilters.length) {
          patch.tagFilters = nextTags;
        }
      }
      const existingPresets = cur.presets ?? [];
      if (existingPresets.length > 0) {
        let presetsChanged = false;
        const nextPresets = existingPresets.map((preset) => {
          const nextPresetGroups = preset.groupFilters.filter(
            (gid) => gid === "__ungrouped__" || validGroupIds.has(gid),
          );
          const nextPresetTags = preset.tagFilters.filter((t) => validTags.has(t));
          if (
            nextPresetGroups.length !== preset.groupFilters.length ||
            nextPresetTags.length !== preset.tagFilters.length
          ) {
            presetsChanged = true;
            return {
              ...preset,
              groupFilters: nextPresetGroups,
              tagFilters: nextPresetTags,
            };
          }
          return preset;
        });
        if (presetsChanged) {
          patch.presets = nextPresets;
        }
      }
      if (patch.groupFilters !== undefined || patch.tagFilters !== undefined || patch.presets !== undefined) {
        this.state.setTabFilterState(scope, patch);
        stalePatches[TabFilterTraceKeyMap[scope]] = serializeTabFilterState(this.state.getTabFilterState(scope));
      }
    }
    if (Object.keys(stalePatches).length > 0) {
      this.writeTraceBatch(stalePatches);
    }
  }

  public setActivePlatform(scope: AIPlatformScope): void {
    if (this.state.activePlatform === scope) return;
    this.state.setActivePlatform(scope);
    this.env.traceManager.set(AIHubTraceKeys.aihubActivePlatform, scope);
  }

  public setHiddenPlatforms(ids: readonly AIPlatformId[]): void {
    if (!this.state.setHiddenPlatforms(ids)) return;
    this.env.traceManager.set(AIHubTraceKeys.aihubHiddenPlatforms, serializeHiddenPlatforms(this.state.hiddenPlatforms));
  }

  public togglePlatformHidden(platform: AIPlatformId): void {
    const cur = this.state.hiddenPlatforms;
    const next = cur.includes(platform) ? cur.filter((id) => id !== platform) : [...cur, platform];
    this.setHiddenPlatforms(next);
  }

  public setVisiblePlatformCount(count: number): void {
    const clamped = Math.max(0, Math.min(AIHubPlatformIds.length, Math.round(count)));
    const curHidden = new Set(this.state.hiddenPlatforms);
    const visibleOrder = [
      ...AIHubPlatformIds.filter((id) => !curHidden.has(id)),
      ...AIHubPlatformIds.filter((id) => curHidden.has(id)),
    ];
    const nextHidden = visibleOrder.slice(clamped);
    this.setHiddenPlatforms(nextHidden);
  }

  public setViewMode(mode: AIHubViewMode): void {
    this.state.setViewMode(mode);
    this.env.traceManager.set(AIHubTraceKeys.aihubViewMode, mode);
  }

  public cycleViewMode(): void {
    const order: readonly AIHubViewMode[] = ["grid", "compact", "list"];
    const idx = order.indexOf(this.state.viewMode);
    const next = order[(idx + 1) % order.length] ?? "grid";
    this.setViewMode(next);
  }

  public setSortBy(sort: AIHubSortBy): void {
    const scope = this.state.activePlatform;
    this.state.setSortBy(sort, scope);
    this.persistTabFilter(scope);
  }

  public setSearchQuery(query: string): void {
    const scope = this.state.activePlatform;
    this.state.setSearchQuery(query, scope);
    this.persistTabFilter(scope);
  }

  public setGroupFilters(groupIds: readonly string[]): void {
    const scope = this.state.activePlatform;
    this.state.setGroupFilters(groupIds, scope);
    this.persistTabFilter(scope);
  }

  public toggleGroupFilter(groupId: string): void {
    const cur = this.state.groupFilters;
    const next = cur.includes(groupId) ? cur.filter((id) => id !== groupId) : [...cur, groupId];
    this.setGroupFilters(next);
  }

  public setTierFilters(tiers: readonly string[]): void {
    const scope = this.state.activePlatform;
    this.state.setTierFilters(tiers, scope);
    this.persistTabFilter(scope);
  }

  public toggleTierFilter(tier: string): void {
    const cur = this.state.tierFilters;
    const next = cur.includes(tier) ? cur.filter((t) => t !== tier) : [...cur, tier];
    this.setTierFilters(next);
  }

  public setHealthFilters(healths: readonly AIHubHealthFilter[]): void {
    const scope = this.state.activePlatform;
    this.state.setHealthFilters(healths, scope);
    this.persistTabFilter(scope);
  }

  public toggleHealthFilter(health: AIHubHealthFilter): void {
    const cur = this.state.healthFilters;
    const next = cur.includes(health) ? cur.filter((h) => h !== health) : [...cur, health];
    this.setHealthFilters(next);
  }

  public setTagFilters(tags: readonly string[]): void {
    const scope = this.state.activePlatform;
    this.state.setTagFilters(tags, scope);
    this.persistTabFilter(scope);
  }

  public toggleTagFilter(tag: string): void {
    const cur = this.state.tagFilters;
    const next = cur.includes(tag) ? cur.filter((t) => t !== tag) : [...cur, tag];
    this.setTagFilters(next);
  }

  public resetFilters(): void {
    const scope = this.state.activePlatform;
    this.state.resetFilters(scope);
    this.persistTabFilter(scope);
  }

  public selectConfigPreset(presetId: string): void {
    const scope = this.state.activePlatform;
    const cur = this.state.getTabFilterState(scope);
    if (!presetId) {
      this.state.setTabFilterState(scope, {
        activePresetId: "",
        sortBy: "manual",
        groupFilters: [],
        tierFilters: [],
        healthFilters: [],
        tagFilters: [],
      });
      this.state.setCurrentFirst(true);
      this.persistTabFilter(scope);
      return;
    }
    const target = (cur.presets ?? []).find((p) => p.id === presetId);
    if (!target) return;
    const snap = this.state.snapshot;
    let nextGroups = [...target.groupFilters];
    let nextTags = [...target.tagFilters];
    if (snap) {
      const scopedGroups = scope === "all" ? snap.groups : snap.groups.filter((g) => g.platform === scope);
      const validGroupIds = new Set(scopedGroups.map((g) => g.id));
      const validTags = new Set(
        collectScopedTags(scope, snap.codexAccounts, snap.antigravityAccounts, snap.workBuddyAccounts, snap.tags),
      );
      nextGroups = nextGroups.filter((gid) => gid === "__ungrouped__" || validGroupIds.has(gid));
      nextTags = nextTags.filter((t) => validTags.has(t));
    }
    this.state.setTabFilterState(scope, {
      activePresetId: target.id,
      sortBy: target.sortBy,
      groupFilters: nextGroups,
      tierFilters: [...target.tierFilters],
      healthFilters: [...target.healthFilters],
      tagFilters: nextTags,
    });
    this.state.setCurrentFirst(target.currentFirst);
    this.persistTabFilter(scope);
  }

  public saveConfigPreset(name: string, overwriteId?: string): void {
    const cleanName = name.trim();
    if (!cleanName) return;
    const scope = this.state.activePlatform;
    const cur = this.state.getTabFilterState(scope);
    const existing = cur.presets ?? [];
    const snapshot = {
      sortBy: cur.sortBy,
      currentFirst: this.state.currentFirst,
      groupFilters: [...cur.groupFilters],
      tierFilters: [...cur.tierFilters],
      healthFilters: [...cur.healthFilters],
      tagFilters: [...cur.tagFilters],
    };
    if (overwriteId && existing.some((p) => p.id === overwriteId)) {
      const nextPresets = existing.map((p) => (p.id === overwriteId ? { ...p, name: cleanName, ...snapshot } : p));
      this.state.setTabFilterState(scope, { presets: nextPresets, activePresetId: overwriteId });
      this.persistTabFilter(scope);
      showMoteToast(`已保存配置「${cleanName}」`);
      return;
    }
    const newId = `preset_${Date.now().toString(36)}_${Math.random().toString(36).slice(2, 6)}`;
    const nextPresets = [...existing, { id: newId, name: cleanName, ...snapshot }];
    this.state.setTabFilterState(scope, { presets: nextPresets, activePresetId: newId });
    this.persistTabFilter(scope);
    showMoteToast(`已保存新配置「${cleanName}」`);
  }

  public deleteConfigPreset(presetId: string): void {
    const scope = this.state.activePlatform;
    const cur = this.state.getTabFilterState(scope);
    const existing = cur.presets ?? [];
    const removed = existing.find((p) => p.id === presetId);
    if (!removed) return;
    const nextPresets = existing.filter((p) => p.id !== presetId);
    const nextActiveId = cur.activePresetId === presetId ? "" : (cur.activePresetId ?? "");
    this.state.setTabFilterState(scope, { presets: nextPresets, activePresetId: nextActiveId });
    this.persistTabFilter(scope);
    showMoteToast(`已删除配置「${removed.name}」`);
  }

  public async load(): Promise<void> {
    this.state.setLoading(true);
    try {
      const snap = (await this.env.backend.call("aihub.snapshot", {})) as unknown as AIHubSnapshot;
      this.applySnapshot(snap);
      void this.loadFloatingCardStatus();
    } catch (err) {
      this.state.setLoading(false);
      showMoteToast(err instanceof Error ? err.message : "加载 AI 额度数据失败");
    }
  }

  public async reconcileLocal(): Promise<void> {
    this.state.setReconciling(true);
    try {
      const snap = (await this.env.backend.call("aihub.reconcileLocal", {})) as unknown as AIHubSnapshot;
      this.applySnapshot(snap);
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
      this.applySnapshot(snap);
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
        this.applySnapshot(res.snapshot as unknown as AIHubSnapshot);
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
      this.applySnapshot(snap);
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
      this.applySnapshot(snap);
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
      this.applySnapshot(snap);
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
      this.applySnapshot(snap);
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
      this.applySnapshot(snap);
      showMoteToast("已完成批量配额刷新");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "部分账号刷新失败，请查看卡片状态");
    } finally {
      this.state.setRefreshingAll(false);
    }
  }

  public async switchAccount(
    platform: AIPlatformId,
    id: string,
    options?: boolean | SwitchAccountCallOptions,
  ): Promise<boolean> {
    const opts: SwitchAccountCallOptions =
      typeof options === "boolean" ? { restartClient: options } : (options ?? {});
    const key = `${platform}:${id}`;
    this.state.setBusySwitchKey(key);
    try {
      const res = (await this.env.backend.call("aihub.switchAccount", {
        platform,
        id,
        restartClient: opts.restartClient,
        target: opts.target,
        workDir: opts.workDir,
        instanceId: opts.instanceId,
        trigger: opts.trigger,
      })) as unknown as SwitchAccountResult;
      if (res.snapshot) {
        this.applySnapshot(res.snapshot);
      }
      const wslNote = res.wslSynced ? "（已同步 WSL）" : "";
      if (res.restartWarn) {
        showMoteToast(`已切至 ${res.accountLabel}${wslNote}，提示：${res.restartWarn}`);
      } else if (res.restarted) {
        showMoteToast(`已切至 ${res.accountLabel}${wslNote} 并重启客户端`);
      } else {
        showMoteToast(`已写入 ${PlatformMetaMap[platform].label} 本机凭据：${res.accountLabel}${wslNote}`);
      }
      return true;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "切换账号失败");
      return false;
    } finally {
      this.state.setBusySwitchKey(null);
    }
  }

  /**
   * 检测配额重置倒计时已经归零的账号，在 5 分钟冷却期内最多温和补刷 2 个（尊重后端缓存与风控退避）。
   */
  public checkResetExpiredAccounts(nowMs: number): void {
    const snap = this.state.snapshot;
    if (!snap || this.state.refreshingAll || this.state.busyRefreshKey) return;
    const targets = collectResetExpiredTargets(snap, nowMs);
    let dispatched = 0;
    for (const t of targets) {
      if (dispatched >= 2) break;
      const key = `${t.platform}:${t.id}`;
      const last = this.expiredRefreshCooldown.get(key) ?? 0;
      if (nowMs - last < 300_000) continue;
      this.expiredRefreshCooldown.set(key, nowMs);
      dispatched++;
      void this.env.backend
        .call("aihub.refreshAccount", { platform: t.platform, id: t.id, force: false })
        .then((raw) => {
          if (raw && typeof raw === "object") {
            this.applySnapshot(raw as unknown as AIHubSnapshot);
          }
        })
        .catch(() => {});
    }
  }

  public async performWorkBuddyCheckin(id: string): Promise<void> {
    this.state.setBusyCheckinId(id);
    try {
      const res = await this.env.backend.call("aihub.workbuddyCheckin", { id });
      if (res.snapshot) {
        this.applySnapshot(res.snapshot as unknown as AIHubSnapshot);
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
        this.applySnapshot(res.snapshot as unknown as AIHubSnapshot);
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
    const prev = this.state.snapshot;
    if (prev) {
      const reorderList = <T extends { readonly id: string; readonly priority: number }>(items: readonly T[]): T[] => {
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
      this.state.setSnapshot({
        ...prev,
        codexAccounts: platform === "codex" ? reorderList(prev.codexAccounts) : prev.codexAccounts,
        antigravityAccounts: platform === "antigravity" ? reorderList(prev.antigravityAccounts) : prev.antigravityAccounts,
        workBuddyAccounts: platform === "workbuddy" ? reorderList(prev.workBuddyAccounts) : prev.workBuddyAccounts,
      });
    }
    try {
      const snap = (await this.env.backend.call("aihub.reorderAccounts", { platform, orderedIds })) as unknown as AIHubSnapshot;
      this.applySnapshot(snap);
    } catch (err) {
      if (prev) this.state.setSnapshot(prev);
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
      this.applySnapshot(snap);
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
      this.applySnapshot(snap);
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
      this.applySnapshot(snap);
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
      this.applySnapshot(snap);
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
      this.applySnapshot(snap);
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
        this.applySnapshot(res.snapshot as unknown as AIHubSnapshot);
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
      this.applySnapshot(snap);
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

  public async openPath(path: string): Promise<void> {
    if (!path) return;
    await this.env.backend.call("host.openPath", { path }).catch(() => {});
  }

  public async loadFloatingCardStatus(): Promise<void> {
    try {
      const st = (await this.env.backend.call("aihub.floatingCardStatus", {})) as unknown as FloatingCardState;
      if (st && typeof st.visible === "boolean") {
        this.state.setFloatingCardState(st);
      }
    } catch {
      // ignore in headless/test environments
    }
  }

  public async toggleFloatingCard(visible?: boolean): Promise<void> {
    try {
      const st = (await this.env.backend.call("aihub.toggleFloatingCard", { visible })) as unknown as FloatingCardState;
      if (st && typeof st.visible === "boolean") {
        this.state.setFloatingCardState(st);
        if (!st.supported) {
          showMoteToast("当前非原生桌面环境，暂不支持独立置顶悬浮窗");
        }
      }
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "切换悬浮额度小窗失败");
    }
  }

  public async setFloatingCardOptions(opts: { alwaysOnTop?: boolean; opacity?: number; hoverOpaque?: boolean }): Promise<void> {
    const hoverOnly = opts.alwaysOnTop === undefined && opts.opacity === undefined && opts.hoverOpaque !== undefined;
    try {
      const st = (await this.env.backend.call("aihub.setFloatingCardOptions", opts)) as unknown as FloatingCardState;
      if (st && typeof st.visible === "boolean") this.state.setFloatingCardState(st);
    } catch (err) {
      if (!hoverOnly) showMoteToast(err instanceof Error ? err.message : "更新悬浮窗配置失败");
    }
  }

  public async upsertInstance(form: ManagedInstanceForm): Promise<ManagedInstance | null> {
    try {
      const res = await this.env.backend.call("aihub.upsertInstance", {
        id: form.id,
        platform: form.platform,
        name: form.name,
        bindAccountId: form.bindAccountId,
        launchMode: form.launchMode ?? "app",
        workDir: form.workDir,
        extraArgs: form.extraArgs,
      });
      if (res.snapshot) {
        this.applySnapshot(res.snapshot as unknown as AIHubSnapshot);
      }
      showMoteToast(form.id ? `实例「${form.name}」已更新` : `已新建多开实例「${form.name}」`);
      return (res.instance as unknown as ManagedInstance) ?? null;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "保存多开实例失败");
      return null;
    }
  }

  public async deleteInstance(id: string): Promise<boolean> {
    this.state.setBusyInstanceId(id);
    try {
      const snap = (await this.env.backend.call("aihub.deleteInstance", { id })) as unknown as AIHubSnapshot;
      this.applySnapshot(snap);
      showMoteToast("已删除多开实例");
      return true;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "删除多开实例失败");
      return false;
    } finally {
      this.state.setBusyInstanceId(null);
    }
  }

  public async startInstance(id: string): Promise<boolean> {
    this.state.setBusyInstanceId(id);
    try {
      const res = await this.env.backend.call("aihub.startInstance", { id });
      if (res.snapshot) {
        this.applySnapshot(res.snapshot as unknown as AIHubSnapshot);
      }
      showMoteToast("已启动独立多开实例");
      return true;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "启动多开实例失败");
      return false;
    } finally {
      this.state.setBusyInstanceId(null);
    }
  }

  public async stopInstance(id: string, force = false): Promise<boolean> {
    this.state.setBusyInstanceId(id);
    try {
      const snap = (await this.env.backend.call("aihub.stopInstance", { id, force })) as unknown as AIHubSnapshot;
      this.applySnapshot(snap);
      showMoteToast(force ? "已强制结束实例进程树" : "已优雅停止实例");
      return true;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "停止实例失败");
      return false;
    } finally {
      this.state.setBusyInstanceId(null);
    }
  }

  public async stopAllInstances(platform: AIPlatformId, force = false): Promise<void> {
    this.state.setBatchBusy(true);
    try {
      const res = await this.env.backend.call("aihub.stopAllInstances", { platform, force });
      if (res.snapshot) {
        this.applySnapshot(res.snapshot as unknown as AIHubSnapshot);
      }
      showMoteToast(`已停止 ${res.stopped ?? 0} 个 ${PlatformMetaMap[platform].label} 实例`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "全部停止实例失败");
    } finally {
      this.state.setBatchBusy(false);
    }
  }

  public async upsertWakeupTask(form: WakeupTaskForm): Promise<WakeupTask | null> {
    try {
      const res = await this.env.backend.call("aihub.upsertWakeupTask", {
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
        this.applySnapshot(res.snapshot as unknown as AIHubSnapshot);
      }
      showMoteToast(form.id ? `唤醒任务「${form.name}」已更新` : `已新建唤醒任务「${form.name}」`);
      return (res.task as unknown as WakeupTask) ?? null;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "保存唤醒任务失败");
      return null;
    }
  }

  public async deleteWakeupTask(id: string): Promise<boolean> {
    this.state.setBusyWakeupId(id);
    try {
      const snap = (await this.env.backend.call("aihub.deleteWakeupTask", { id })) as unknown as AIHubSnapshot;
      this.applySnapshot(snap);
      showMoteToast("已删除唤醒任务");
      return true;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "删除唤醒任务失败");
      return false;
    } finally {
      this.state.setBusyWakeupId(null);
    }
  }

  public async runWakeupTaskNow(id: string): Promise<WakeupHistoryEntry | null> {
    this.state.setBusyWakeupId(id);
    try {
      const res = await this.env.backend.call("aihub.runWakeupTaskNow", { id });
      if (res.snapshot) {
        this.applySnapshot(res.snapshot as unknown as AIHubSnapshot);
      }
      const entry = res.entry as unknown as WakeupHistoryEntry | undefined;
      showMoteToast(entry?.summary || "唤醒任务执行完成");
      return entry ?? null;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "立即执行唤醒失败");
      return null;
    } finally {
      this.state.setBusyWakeupId(null);
    }
  }

  public async listWakeupHistory(platform = ""): Promise<readonly WakeupHistoryEntry[]> {
    try {
      const res = await this.env.backend.call("aihub.listWakeupHistory", { platform });
      return (res.entries as unknown as WakeupHistoryEntry[]) ?? [];
    } catch {
      return [];
    }
  }
}
