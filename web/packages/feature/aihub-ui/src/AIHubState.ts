import { ObservableStateBase } from "@mote/core-foundation";
import type { AccountEntry, AIHubSnapshot } from "@mote/domain";

export type AIHubTab = "quota" | "cli" | "logs";
export type CLITargetId = "claude" | "codex" | "gemini" | "opencode";

export class AIHubState extends ObservableStateBase {
  public snapshot: AIHubSnapshot | null = null;
  public activeTab: AIHubTab = "quota";
  public selectedCLI: CLITargetId = "claude";
  public showLocalKey = false;
  public busyProxy = false;

  public editingAccount: AccountEntry | null = null;
  public accountModalOpen = false;
  public deletingAccountId: string | null = null;

  public setSnapshot(snap: AIHubSnapshot): void {
    this.snapshot = snap;
    this.notify();
  }

  public setActiveTab(tab: AIHubTab): void {
    if (this.activeTab !== tab) {
      this.activeTab = tab;
      this.notify();
    }
  }

  public setSelectedCLI(target: CLITargetId): void {
    if (this.selectedCLI !== target) {
      this.selectedCLI = target;
      this.notify();
    }
  }

  public toggleShowLocalKey(): void {
    this.showLocalKey = !this.showLocalKey;
    this.notify();
  }

  public setBusyProxy(v: boolean): void {
    if (this.busyProxy !== v) {
      this.busyProxy = v;
      this.notify();
    }
  }

  public openCreateAccount(): void {
    this.editingAccount = null;
    this.accountModalOpen = true;
    this.notify();
  }

  public openEditAccount(account: AccountEntry): void {
    this.editingAccount = account;
    this.accountModalOpen = true;
    this.notify();
  }

  public closeAccountModal(): void {
    this.accountModalOpen = false;
    this.editingAccount = null;
    this.notify();
  }

  public setDeletingAccountId(id: string | null): void {
    this.deletingAccountId = id;
    this.notify();
  }
}
