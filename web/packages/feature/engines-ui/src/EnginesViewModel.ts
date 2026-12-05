import type { AppEnvironment } from "@mote/app-desktop-ipc";
import { OperationTraceKeys } from "@mote/core-persistence";
import type { EngineCategory, EngineHubSnapshot } from "@mote/domain";
import { showMoteToast } from "@mote/core-design-system";
import { EnginesState } from "./EnginesState";

const VALID_CATEGORIES = new Set<EngineCategory>(["all", "vision", "doc", "media", "system"]);

export class EnginesViewModel {
  public readonly state = new EnginesState();
  private readonly env: AppEnvironment;
  private readonly unsub: () => void;
  private readonly unsubTrace: () => void;

  public constructor(env: AppEnvironment) {
    this.env = env;
    this.hydrateFromTrace();
    this.unsubTrace =
      typeof env.traceManager.subscribe === "function"
        ? env.traceManager.subscribe(() => this.hydrateFromTrace())
        : () => {};
    this.unsub = env.backend.subscribe("engines.updated", (payload) => {
      if (payload && typeof payload === "object") {
        this.state.setSnapshot(payload as unknown as EngineHubSnapshot);
      }
    });
    void this.loadSnapshot();
  }

  private hydrateFromTrace(): void {
    const saved = this.env.traceManager.get(OperationTraceKeys.enginesActiveCategory) as EngineCategory;
    if (VALID_CATEGORIES.has(saved)) {
      this.state.setActiveCategory(saved);
    }
    this.state.setSearchKeyword(this.env.traceManager.get(OperationTraceKeys.enginesSearchKeyword));
  }

  public async loadSnapshot(): Promise<void> {
    try {
      const snap = (await this.env.backend.call("engines.snapshot", {})) as unknown as EngineHubSnapshot;
      if (snap) this.state.setSnapshot(snap);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "加载引擎中心失败");
    }
  }

  public selectCategory(cat: EngineCategory): void {
    this.state.setActiveCategory(cat);
    this.env.traceManager.set(OperationTraceKeys.enginesActiveCategory, cat);
  }

  public setSearchKeyword(kw: string): void {
    this.state.setSearchKeyword(kw);
    this.env.traceManager.set(OperationTraceKeys.enginesSearchKeyword, kw);
  }

  public async rescan(): Promise<void> {
    this.state.setRescanning(true);
    try {
      const snap = (await this.env.backend.call("engines.rescan", {})) as unknown as EngineHubSnapshot;
      if (snap) this.state.setSnapshot(snap);
      showMoteToast("已完成本机开源引擎重新扫描");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "扫描引擎失败");
    } finally {
      this.state.setRescanning(false);
    }
  }

  public async installEngine(engineId: string, onOpenJobs?: () => void): Promise<void> {
    try {
      await this.env.backend.call("engines.install", { engineId });
      showMoteToast("已提交后台下载与 SHA-256 校验任务");
      onOpenJobs?.();
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "启动下载失败");
    }
  }

  public async installModel(modelId: string, onOpenJobs?: () => void): Promise<void> {
    try {
      await this.env.backend.call("engines.installModel", { modelId });
      showMoteToast("已提交离线 AI 模型后台下载与校验任务");
      onOpenJobs?.();
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "下载模型失败");
    }
  }

  public async uninstallModel(modelId: string): Promise<void> {
    try {
      const snap = (await this.env.backend.call("engines.uninstallModel", { modelId })) as unknown as EngineHubSnapshot;
      if (snap) this.state.setSnapshot(snap);
      showMoteToast("已卸载离线模型并释放磁盘空间");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "卸载模型失败");
    }
  }

  public async pickBinaryAndFill(): Promise<void> {
    try {
      const res = await this.env.backend.call("host.pickFile", {
        title: "选择本机已安装的引擎可执行文件",
      });
      if (res?.path) {
        this.state.setBindPathDraft(res.path);
      }
    } catch {
      // 浏览器调试环境允许手填路径
    }
  }

  public async submitCustomPath(): Promise<void> {
    const engineId = this.state.bindModalEngineId;
    if (!engineId) return;
    try {
      const snap = (await this.env.backend.call("engines.bindCustomPath", {
        engineId,
        binaryPath: this.state.bindPathDraft.trim(),
      })) as unknown as EngineHubSnapshot;
      if (snap) this.state.setSnapshot(snap);
      this.state.closeBindModal();
      showMoteToast("已更新引擎可执行路径");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "绑定路径失败");
    }
  }

  public async confirmUninstall(): Promise<void> {
    const engineId = this.state.uninstallTargetId;
    if (!engineId) return;
    this.state.setUninstallTarget(null);
    try {
      const snap = (await this.env.backend.call("engines.uninstall", {
        engineId,
      })) as unknown as EngineHubSnapshot;
      if (snap) this.state.setSnapshot(snap);
      showMoteToast("已安全清理 Mote 托管引擎文件");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "卸载失败");
    }
  }

  public openEnginesDir(): void {
    const dir = this.state.snapshot?.enginesDir;
    if (dir) {
      void this.env.backend.call("host.openPath", { path: dir }).catch(() => {});
    }
  }

  public openRepo(url: string): void {
    void this.env.backend.call("host.openExternal", { url }).catch(() => {
      window.open(url, "_blank", "noopener,noreferrer");
    });
  }

  public dispose(): void {
    this.unsubTrace();
    this.unsub();
  }
}
