import type { AppEnvironment } from "@mote/app-desktop-ipc";
import { OperationTraceKeys } from "@mote/core-persistence";
import type { EngineCategory, EngineHubSnapshot, JobRecord } from "@mote/domain";
import { showMoteToast } from "@mote/core-design-system";
import { EnginesState } from "./EnginesState";

const VALID_CATEGORIES = new Set<EngineCategory>(["all", "vision", "doc", "media", "system"]);
const TERMINAL_JOB_STATUSES = new Set<JobRecord["status"]>(["succeeded", "failed", "cancelled"]);

export class EnginesViewModel {
  public readonly state = new EnginesState();
  private readonly env: AppEnvironment;
  private readonly unsub: () => void;
  private readonly unsubJobs: () => void;
  private readonly unsubTrace: () => void;
  private disposed = false;

  public constructor(env: AppEnvironment) {
    this.env = env;
    this.hydrateFromTrace();
    this.unsubTrace =
      typeof env.traceManager.subscribe === "function"
        ? env.traceManager.subscribe(() => this.hydrateFromTrace())
        : () => {};
    this.unsub = env.backend.subscribe("engines.updated", (payload) => {
      if (!this.disposed && payload && typeof payload === "object") {
        this.state.setSnapshot(payload as unknown as EngineHubSnapshot);
      }
    });
    this.unsubJobs = env.backend.subscribe("jobs.updated", (payload) => {
      if (this.disposed || !payload || typeof payload !== "object") return;
      const job = (payload as { job?: Partial<JobRecord> }).job;
      if (!job?.id || !job.status || !TERMINAL_JOB_STATUSES.has(job.status)) return;
      if (job.kind !== "engine.install" && job.kind !== "engine.installModel") return;
      const snap = this.state.snapshot;
      const stillInstalling =
        snap?.engines.some((e) => e.status === "installing" && e.installJobId === job.id) ||
        snap?.models?.some((m) => m.status === "installing" && m.installJobId === job.id);
      if (stillInstalling) {
        void this.rescanSilent();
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
    if (!this.state.snapshot) {
      this.state.setLoading(true);
    }
    try {
      const snap = (await this.env.backend.call("engines.snapshot", {})) as unknown as EngineHubSnapshot;
      if (!this.disposed && snap) {
        this.state.setSnapshot(snap);
      }
    } catch (err) {
      if (!this.disposed) {
        const msg = err instanceof Error ? err.message : "加载引擎中心失败";
        this.state.setLoadError(msg);
        showMoteToast(msg);
      }
    }
  }

  private async rescanSilent(): Promise<void> {
    try {
      const snap = (await this.env.backend.call("engines.rescan", {})) as unknown as EngineHubSnapshot;
      if (!this.disposed && snap) {
        this.state.setSnapshot(snap);
      }
    } catch {
      // 静默兜底刷新失败时不打扰用户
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

  public resetFilters(): void {
    this.selectCategory("all");
    this.setSearchKeyword("");
  }

  /**
   * 外部工坊通过 highlightEngineId 定向跳转到引擎中心时，若目标引擎被当前分类或搜索词遮蔽，自动解除冲突筛选。
   */
  public ensureEngineVisible(engineId: string): void {
    const target = this.state.snapshot?.engines.find((e) => e.spec.id === engineId);
    if (!target) return;

    if (this.state.activeCategory !== "all" && target.spec.category !== this.state.activeCategory) {
      this.selectCategory("all");
    }
    const kw = this.state.searchKeyword.trim().toLowerCase();
    if (kw) {
      const matched =
        target.spec.name.toLowerCase().includes(kw) ||
        target.spec.summary.toLowerCase().includes(kw) ||
        target.spec.id.toLowerCase().includes(kw);
      if (!matched) {
        this.setSearchKeyword("");
      }
    }
  }

  public async rescan(): Promise<void> {
    if (this.state.rescanning) return;
    this.state.setRescanning(true);
    try {
      const snap = (await this.env.backend.call("engines.rescan", {})) as unknown as EngineHubSnapshot;
      if (!this.disposed && snap) this.state.setSnapshot(snap);
      showMoteToast("已完成本机开源引擎重新扫描");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "扫描引擎失败");
    } finally {
      if (!this.disposed) {
        this.state.setRescanning(false);
      }
    }
  }

  public async installEngine(engineId: string, onOpenJobs?: () => void): Promise<void> {
    if (this.state.busyEngineIds.has(engineId)) return;
    this.state.setEngineBusy(engineId, true);
    try {
      await this.env.backend.call("engines.install", { engineId });
      void this.loadSnapshot();
      showMoteToast("已提交后台下载与 SHA-256 校验任务");
      onOpenJobs?.();
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "启动下载失败");
    } finally {
      if (!this.disposed) {
        this.state.setEngineBusy(engineId, false);
      }
    }
  }

  public async installModel(modelId: string, onOpenJobs?: () => void): Promise<void> {
    if (this.state.busyModelIds.has(modelId)) return;
    this.state.setModelBusy(modelId, true);
    try {
      await this.env.backend.call("engines.installModel", { modelId });
      void this.loadSnapshot();
      showMoteToast("已提交离线 AI 模型后台下载与校验任务");
      onOpenJobs?.();
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "下载模型失败");
    } finally {
      if (!this.disposed) {
        this.state.setModelBusy(modelId, false);
      }
    }
  }

  public async pickBinaryAndFill(): Promise<void> {
    try {
      const res = await this.env.backend.call("host.pickFile", {
        title: "选择本机已安装的引擎可执行文件",
      });
      if (!this.disposed && res?.path) {
        this.state.setBindPathDraft(res.path);
      }
    } catch {
      // 浏览器调试环境允许手填路径
    }
  }

  public async submitCustomPath(overridePath?: string): Promise<void> {
    const modal = this.state.bindModal;
    if (!modal || this.state.submittingBind) return;
    const targetPath = (overridePath !== undefined ? overridePath : this.state.bindPathDraft).trim();
    this.state.setSubmittingBind(true);
    try {
      const snap = (await this.env.backend.call("engines.bindCustomPath", {
        engineId: modal.engineId,
        binaryPath: targetPath,
      })) as unknown as EngineHubSnapshot;
      if (!this.disposed && snap) this.state.setSnapshot(snap);
      if (!this.disposed) {
        this.state.setSubmittingBind(false);
        this.state.closeBindModal();
      }
      showMoteToast(targetPath ? "已更新引擎可执行路径" : "已清除自定义路径绑定");
    } catch (err) {
      if (!this.disposed) {
        this.state.setSubmittingBind(false);
      }
      showMoteToast(err instanceof Error ? err.message : "绑定路径失败");
    }
  }

  public async confirmUninstall(): Promise<void> {
    const target = this.state.uninstallTarget;
    if (!target || this.state.uninstalling) return;
    this.state.setUninstalling(true);
    try {
      const snap =
        target.kind === "model"
          ? ((await this.env.backend.call("engines.uninstallModel", {
              modelId: target.id,
            })) as unknown as EngineHubSnapshot)
          : ((await this.env.backend.call("engines.uninstall", {
              engineId: target.id,
            })) as unknown as EngineHubSnapshot);
      if (!this.disposed && snap) this.state.setSnapshot(snap);
      showMoteToast(
        target.kind === "model" ? "已卸载离线模型并释放磁盘空间" : "已安全清理 Mote 托管引擎文件",
      );
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "卸载失败");
    } finally {
      if (!this.disposed) {
        this.state.setUninstalling(false);
        this.state.setUninstallTarget(null);
      }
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
    this.disposed = true;
    this.unsubTrace();
    this.unsubJobs();
    this.unsub();
  }
}
