import type { AppEnvironment } from "@mote/app-desktop-ipc";
import { OperationTraceKeys } from "@mote/core-persistence";
import type { AIHubSnapshot, MCPServerSpec, ProxyConfig } from "@mote/domain";
import { showMoteToast } from "@mote/core-design-system";
import { AIHubState, type AIHubTab, type CLITargetId } from "./AIHubState";

export interface AccountFormSubmit {
  readonly id?: string;
  readonly name: string;
  readonly provider: string;
  readonly authMode: "api_key" | "oauth_cli";
  readonly baseUrl: string;
  readonly apiKey?: string;
  readonly models: string[];
  readonly enabled: boolean;
  readonly quotaWindow5h: number;
  readonly quotaWeekly: number;
  readonly reset5hAt: number;
  readonly resetWeeklyAt: number;
}

export class AIHubViewModel {
  public readonly state = new AIHubState();
  private readonly env: AppEnvironment;
  private readonly unsub: () => void;

  public constructor(env: AppEnvironment) {
    this.env = env;
    const savedTab = env.traceManager.get(OperationTraceKeys.aihubActiveTab) as AIHubTab;
    if (savedTab === "quota" || savedTab === "cli" || savedTab === "logs") {
      this.state.setActiveTab(savedTab);
    }
    const savedCLI = env.traceManager.get(OperationTraceKeys.aihubSelectedCLI) as CLITargetId;
    if (savedCLI === "claude" || savedCLI === "codex" || savedCLI === "gemini" || savedCLI === "opencode") {
      this.state.setSelectedCLI(savedCLI);
    }

    this.unsub = env.backend.subscribe("aihub.updated", (payload) => {
      if (payload && typeof payload === "object") {
        this.state.setSnapshot(payload as unknown as AIHubSnapshot);
      }
    });
    void this.refresh();
  }

  public async refresh(): Promise<void> {
    try {
      const snap = (await this.env.backend.call("aihub.snapshot", {})) as unknown as AIHubSnapshot;
      if (snap) this.state.setSnapshot(snap);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "加载 AI 额度中心失败");
    }
  }

  public selectTab(tab: AIHubTab): void {
    this.state.setActiveTab(tab);
    this.env.traceManager.set(OperationTraceKeys.aihubActiveTab, tab);
  }

  public selectCLI(target: CLITargetId): void {
    this.state.setSelectedCLI(target);
    this.env.traceManager.set(OperationTraceKeys.aihubSelectedCLI, target);
  }

  public async toggleProxy(): Promise<void> {
    const running = this.state.snapshot?.proxyStatus.running ?? false;
    this.state.setBusyProxy(true);
    try {
      const snap = (await this.env.backend.call(
        running ? "aihub.stopProxy" : "aihub.startProxy",
        {},
      )) as unknown as AIHubSnapshot;
      if (snap) this.state.setSnapshot(snap);
      showMoteToast(running ? "本地 AI 代理已停止" : "本地 AI 多账号代理已启动");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "代理启停失败");
    } finally {
      this.state.setBusyProxy(false);
    }
  }

  public async updateConfig(patch: Partial<ProxyConfig>, toastMsg?: string): Promise<void> {
    const cur = this.state.snapshot?.config;
    if (!cur) return;
    try {
      const next: ProxyConfig = { ...cur, ...patch };
      const snap = (await this.env.backend.call(
        "aihub.updateConfig",
        next as unknown as Record<string, unknown>,
      )) as unknown as AIHubSnapshot;
      if (snap) this.state.setSnapshot(snap);
      if (toastMsg) showMoteToast(toastMsg);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "更新网关配置失败");
    }
  }

  public async saveAccount(form: AccountFormSubmit): Promise<void> {
    try {
      const snap = (await this.env.backend.call(
        "aihub.upsertAccount",
        form as unknown as Record<string, unknown>,
      )) as unknown as AIHubSnapshot;
      if (snap) this.state.setSnapshot(snap);
      this.state.closeAccountModal();
      showMoteToast(form.id ? "已更新账号配置" : "已添加账号至额度池");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "保存账号失败");
    }
  }

  public async toggleAccountEnabled(id: string, enabled: boolean): Promise<void> {
    const acc = this.state.snapshot?.accounts.find((a) => a.id === id);
    if (!acc) return;
    await this.saveAccount({
      id: acc.id,
      name: acc.name,
      provider: acc.provider,
      authMode: acc.authMode,
      baseUrl: acc.baseUrl,
      models: [...acc.models],
      enabled,
      quotaWindow5h: acc.quotaWindow5h,
      quotaWeekly: acc.quotaWeekly,
      reset5hAt: acc.reset5hAt,
      resetWeeklyAt: acc.resetWeeklyAt,
    });
  }

  public async confirmDeleteAccount(): Promise<void> {
    const id = this.state.deletingAccountId;
    if (!id) return;
    this.state.setDeletingAccountId(null);
    try {
      const snap = (await this.env.backend.call("aihub.deleteAccount", { id })) as unknown as AIHubSnapshot;
      if (snap) this.state.setSnapshot(snap);
      showMoteToast("已移除账号");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "删除账号失败");
    }
  }

  public async reorderAccounts(orderedIds: string[]): Promise<void> {
    try {
      const snap = (await this.env.backend.call("aihub.reorderAccounts", {
        orderedIds,
      })) as unknown as AIHubSnapshot;
      if (snap) this.state.setSnapshot(snap);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "调整切号优先级失败");
    }
  }

  public async resetCooldown(id: string): Promise<void> {
    try {
      const snap = (await this.env.backend.call("aihub.resetCooldown", { id })) as unknown as AIHubSnapshot;
      if (snap) this.state.setSnapshot(snap);
      showMoteToast("已解除账号限流冷却");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "操作失败");
    }
  }

  public async applyCLIProxy(target: CLITargetId): Promise<void> {
    try {
      const snap = (await this.env.backend.call("aihub.applyCLIProfile", {
        target,
        connectMoteProxy: true,
      })) as unknown as AIHubSnapshot;
      if (snap) this.state.setSnapshot(snap);
      showMoteToast(`已将 ${target} 一键接入 Mote 本地代理池（已自动备份原配置）`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "写入配置失败");
    }
  }

  public async upsertCLIProfile(payload: Record<string, unknown>): Promise<void> {
    try {
      const snap = (await this.env.backend.call("aihub.upsertCLIProfile", payload)) as unknown as AIHubSnapshot;
      if (snap) this.state.setSnapshot(snap);
      showMoteToast("已保存配置方案");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "保存方案失败");
    }
  }

  public async applyCLIProfile(target: CLITargetId, profileId: string): Promise<void> {
    try {
      const snap = (await this.env.backend.call("aihub.applyCLIProfile", {
        target,
        profileId,
        connectMoteProxy: false,
      })) as unknown as AIHubSnapshot;
      if (snap) this.state.setSnapshot(snap);
      showMoteToast("配置已原子写入并自动生成回滚快照");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "切换方案失败");
    }
  }

  public async deleteCLIProfile(id: string): Promise<void> {
    try {
      const snap = (await this.env.backend.call("aihub.deleteCLIProfile", { id })) as unknown as AIHubSnapshot;
      if (snap) this.state.setSnapshot(snap);
      showMoteToast("已删除配置方案");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "删除方案失败");
    }
  }

  public async upsertMCP(server: MCPServerSpec): Promise<void> {
    try {
      const snap = (await this.env.backend.call(
        "aihub.upsertMCPServer",
        server as unknown as Record<string, unknown>,
      )) as unknown as AIHubSnapshot;
      if (snap) this.state.setSnapshot(snap);
      showMoteToast("已保存 MCP Server");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "保存 MCP 失败");
    }
  }

  public async deleteMCP(id: string): Promise<void> {
    try {
      const snap = (await this.env.backend.call("aihub.deleteMCPServer", { id })) as unknown as AIHubSnapshot;
      if (snap) this.state.setSnapshot(snap);
      showMoteToast("已移除 MCP Server");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "移除 MCP 失败");
    }
  }

  public async syncMCP(target: CLITargetId): Promise<void> {
    try {
      const snap = (await this.env.backend.call("aihub.syncMCPToTarget", { target })) as unknown as AIHubSnapshot;
      if (snap) this.state.setSnapshot(snap);
      showMoteToast(`已将已勾选 MCP 清单同步至 ${target}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "同步 MCP 失败");
    }
  }

  public async restoreSnapshot(snapshotId: string): Promise<void> {
    try {
      const snap = (await this.env.backend.call("aihub.restoreSnapshot", { snapshotId })) as unknown as AIHubSnapshot;
      if (snap) this.state.setSnapshot(snap);
      showMoteToast("已原子回滚至所选历史快照");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "回滚快照失败");
    }
  }

  public async clearLogs(): Promise<void> {
    const snap = (await this.env.backend.call("aihub.clearRequestLogs", {})) as unknown as AIHubSnapshot;
    if (snap) this.state.setSnapshot(snap);
  }

  public copyText(text: string, label: string): void {
    void navigator.clipboard?.writeText(text).catch(() => {
      void this.env.backend.call("host.writeClipboard", { text });
    });
    showMoteToast(`已复制${label}`);
  }

  public dispose(): void {
    this.unsub();
  }
}
