import { ObservableStateBase } from "@mote/core-foundation";
import type { EngineCategory, EngineHubSnapshot } from "@mote/domain";

export class EnginesState extends ObservableStateBase {
  public snapshot: EngineHubSnapshot | null = null;
  public activeCategory: EngineCategory = "all";
  public searchKeyword = "";
  public rescanning = false;
  public bindModalEngineId: string | null = null;
  public bindPathDraft = "";
  public uninstallTargetId: string | null = null;

  public setSnapshot(snap: EngineHubSnapshot): void {
    this.snapshot = snap;
    this.notify();
  }

  public setActiveCategory(cat: EngineCategory): void {
    if (this.activeCategory !== cat) {
      this.activeCategory = cat;
      this.notify();
    }
  }

  public setSearchKeyword(kw: string): void {
    if (this.searchKeyword !== kw) {
      this.searchKeyword = kw;
      this.notify();
    }
  }

  public setRescanning(v: boolean): void {
    if (this.rescanning !== v) {
      this.rescanning = v;
      this.notify();
    }
  }

  public openBindModal(engineId: string, currentPath: string): void {
    this.bindModalEngineId = engineId;
    this.bindPathDraft = currentPath;
    this.notify();
  }

  public closeBindModal(): void {
    this.bindModalEngineId = null;
    this.bindPathDraft = "";
    this.notify();
  }

  public setBindPathDraft(val: string): void {
    this.bindPathDraft = val;
    this.notify();
  }

  public setUninstallTarget(id: string | null): void {
    this.uninstallTargetId = id;
    this.notify();
  }
}
