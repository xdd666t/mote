import { ObservableStateBase } from "@mote/core-foundation";
import type { AccountProfile, AIHubSnapshot, AITargetKind } from "@mote/domain";

export type AIFilterScope = "all" | AITargetKind;
export type SecondaryDrawerKind = "none" | "mcp" | "snapshots";

export class AIHubState extends ObservableStateBase {
  public snapshot: AIHubSnapshot | null = null;
  public filterScope: AIFilterScope = "all";
  public secondaryDrawer: SecondaryDrawerKind = "none";
  public probingIds: Set<string> = new Set();
  public activatingId: string | null = null;

  public editingAccount: AccountProfile | null = null;
  public accountModalOpen = false;
  public deletingAccountId: string | null = null;

  public setSnapshot(snap: AIHubSnapshot): void {
    this.snapshot = snap;
    this.notify();
  }

  public setFilterScope(scope: AIFilterScope): void {
    if (this.filterScope !== scope) {
      this.filterScope = scope;
      this.notify();
    }
  }

  public setSecondaryDrawer(kind: SecondaryDrawerKind): void {
    if (this.secondaryDrawer !== kind) {
      this.secondaryDrawer = kind;
      this.notify();
    }
  }

  public setProbing(id: string, active: boolean): void {
    const next = new Set(this.probingIds);
    if (active) next.add(id);
    else next.delete(id);
    this.probingIds = next;
    this.notify();
  }

  public setActivatingId(id: string | null): void {
    this.activatingId = id;
    this.notify();
  }

  public openCreateAccount(): void {
    this.editingAccount = null;
    this.accountModalOpen = true;
    this.notify();
  }

  public openEditAccount(account: AccountProfile): void {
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
