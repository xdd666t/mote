import { ObservableStateBase } from "@mote/core-foundation";
import type { EngineCategory, EngineHubSnapshot, EngineStatusSnapshot } from "@mote/domain";

export interface BindModalContext {
  readonly engineId: string;
  readonly engineName: string;
  readonly source: EngineStatusSnapshot["source"];
  readonly currentPath: string;
}

export interface UninstallTarget {
  readonly kind: "engine" | "model";
  readonly id: string;
  readonly name: string;
}

export class EnginesState extends ObservableStateBase {
  public snapshot: EngineHubSnapshot | null = null;
  public loading = true;
  public loadError: string | null = null;
  public activeCategory: EngineCategory = "all";
  public searchKeyword = "";
  public rescanning = false;
  public bindModal: BindModalContext | null = null;
  public bindPathDraft = "";
  public submittingBind = false;
  public uninstallTarget: UninstallTarget | null = null;
  public uninstalling = false;
  public busyEngineIds: ReadonlySet<string> = new Set();
  public busyModelIds: ReadonlySet<string> = new Set();

  public setSnapshot(snap: EngineHubSnapshot): void {
    this.snapshot = snap;
    this.loading = false;
    this.loadError = null;
    this.notify();
  }

  public setLoading(loading: boolean): void {
    if (this.loading !== loading) {
      this.loading = loading;
      this.notify();
    }
  }

  public setLoadError(msg: string | null): void {
    this.loading = false;
    this.loadError = msg;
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

  public setEngineBusy(id: string, busy: boolean): void {
    const next = new Set(this.busyEngineIds);
    if (busy) {
      next.add(id);
    } else {
      next.delete(id);
    }
    this.busyEngineIds = next;
    this.notify();
  }

  public setModelBusy(id: string, busy: boolean): void {
    const next = new Set(this.busyModelIds);
    if (busy) {
      next.add(id);
    } else {
      next.delete(id);
    }
    this.busyModelIds = next;
    this.notify();
  }

  public openBindModal(item: EngineStatusSnapshot): void {
    this.bindModal = {
      engineId: item.spec.id,
      engineName: item.spec.name,
      source: item.source,
      currentPath: item.binaryPath,
    };
    // 仅当当前本身就是自定义路径时才预填，避免用户误把托管目录或系统 PATH 固化为 custom_path
    this.bindPathDraft = item.source === "custom_path" ? item.binaryPath : "";
    this.submittingBind = false;
    this.notify();
  }

  public closeBindModal(): void {
    if (this.submittingBind) return;
    this.bindModal = null;
    this.bindPathDraft = "";
    this.notify();
  }

  public setBindPathDraft(val: string): void {
    this.bindPathDraft = val;
    this.notify();
  }

  public setSubmittingBind(v: boolean): void {
    if (this.submittingBind !== v) {
      this.submittingBind = v;
      this.notify();
    }
  }

  public setUninstallTarget(target: UninstallTarget | null): void {
    if (this.uninstalling && target === null) return;
    this.uninstallTarget = target;
    this.notify();
  }

  public setUninstalling(v: boolean): void {
    if (this.uninstalling !== v) {
      this.uninstalling = v;
      this.notify();
    }
  }
}
