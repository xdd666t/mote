import type { AppEnvironment } from "@mote/app-desktop-ipc";
import type { AIHubSnapshot, AITargetKind, MCPServerSpec, QuotaDisplayMode } from "@mote/domain";
import { showMoteToast } from "@mote/core-design-system";
import { AIHubState, type AIFilterScope } from "./AIHubState";

export interface AccountFormSubmit {
  readonly id?: string;
  readonly name: string;
  readonly target: AITargetKind;
  readonly provider: string;
  readonly planLabel: string;
  readonly baseUrl: string;
  readonly model: string;
  readonly apiKey?: string;
  readonly quotaMode: QuotaDisplayMode;
  readonly quota5hPct: number;
  readonly quotaWeeklyPct: number;
  readonly reset5hAt: number;
  readonly resetWeeklyAt: number;
  readonly balanceAmount: number;
  readonly balanceCurrency: "USD" | "CNY";
  readonly balanceTotal: number;
  readonly notes?: string;
}

export class AIHubViewModel {
  public readonly state = new AIHubState();
  private readonly env: AppEnvironment;
  private readonly unsub: () => void;

  public constructor(env: AppEnvironment) {
    this.env = env;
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

  public selectScope(scope: AIFilterScope): void {
    this.state.setFilterScope(scope);
  }

  public async saveAccount(form: AccountFormSubmit): Promise<void> {
    try {
      const snap = (await this.env.backend.call(
        "aihub.upsertAccount",
        form as unknown as Record<string, unknown>,
      )) as unknown as AIHubSnapshot;
      if (snap) this.state.setSnapshot(snap);
      this.state.closeAccountModal();
      showMoteToast(form.id ? "已更新账号档案" : "已添加账号至额度看板");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "保存账号失败");
    }
  }

  public async activateAccount(id: string): Promise<void> {
    this.state.setActivatingId(id);
    try {
      const snap = (await this.env.backend.call("aihub.activateAccount", {
        id,
      })) as unknown as AIHubSnapshot;
      if (snap) this.state.setSnapshot(snap);
      showMoteToast("已一键切换本地配置（原配置已自动备份快照）");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "切换配置失败");
    } finally {
      this.state.setActivatingId(null);
    }
  }

  public async captureCurrentCLI(target: string): Promise<void> {
    try {
      const snap = (await this.env.backend.call("aihub.captureCurrentCLI", {
        target,
      })) as unknown as AIHubSnapshot;
      if (snap) this.state.setSnapshot(snap);
      showMoteToast("已捕获当前磁盘配置为可切换档案");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "捕获本机配置失败");
    }
  }

  public async probeAccount(id: string): Promise<void> {
    this.state.setProbing(id, true);
    try {
      const snap = (await this.env.backend.call("aihub.probeQuota", {
        id,
      })) as unknown as AIHubSnapshot;
      if (snap) this.state.setSnapshot(snap);
      showMoteToast("实时额度 / 连通探针已更新");
    } catch (err) {
      void this.refresh();
      showMoteToast(err instanceof Error ? err.message : "探针检测未通过");
    } finally {
      this.state.setProbing(id, false);
    }
  }

  public async probeAll(): Promise<void> {
    const accounts = this.state.snapshot?.accounts ?? [];
    if (accounts.length === 0) {
      await this.refresh();
      return;
    }
    const targets = accounts.filter((a) => Boolean(a.apiKeyMasked));
    if (targets.length === 0) {
      await this.refresh();
      showMoteToast("已刷新全部本地 CLI 状态");
      return;
    }
    await Promise.allSettled(targets.map((a) => this.probeAccount(a.id)));
  }

  public async confirmDeleteAccount(): Promise<void> {
    const id = this.state.deletingAccountId;
    if (!id) return;
    this.state.setDeletingAccountId(null);
    try {
      const snap = (await this.env.backend.call("aihub.deleteAccount", { id })) as unknown as AIHubSnapshot;
      if (snap) this.state.setSnapshot(snap);
      showMoteToast("已移除账号档案");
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
      showMoteToast(err instanceof Error ? err.message : "排序保存失败");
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
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "删除 MCP 失败");
    }
  }

  public async syncMCP(target: string): Promise<void> {
    try {
      const snap = (await this.env.backend.call("aihub.syncMCPToTarget", { target })) as unknown as AIHubSnapshot;
      if (snap) this.state.setSnapshot(snap);
      showMoteToast(`已将 MCP 清单原子同步至 ${target}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "同步 MCP 失败");
    }
  }

  public async restoreSnapshot(snapshotId: string): Promise<void> {
    try {
      const snap = (await this.env.backend.call("aihub.restoreSnapshot", { snapshotId })) as unknown as AIHubSnapshot;
      if (snap) this.state.setSnapshot(snap);
      showMoteToast("已原子回滚至所选配置快照");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "回滚快照失败");
    }
  }

  public dispose(): void {
    this.unsub();
  }
}
