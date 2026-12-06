import type { AppEnvironment } from "@mote/app-desktop-ipc";
import { showMoteToast } from "@mote/core-design-system";
import type { AIHubState } from "./AIHubState";
import { PlatformMetaMap } from "./platformMeta";
import type {
  AIHubSnapshot,
  AIPlatformId,
  DeviceFingerprintProfile,
  FingerprintProfileInput,
  InstancePreflightReport,
  ManagedInstance,
  ManagedInstanceForm,
  ProxyBindingConfig,
  ProxyProbeResult,
  ProxyProfileInput,
  ProxyProfileView,
} from "./types";

export class AIHubInstanceActions {
  private readonly applySnapshot: (snap: AIHubSnapshot) => void;

  public constructor(
    private readonly env: AppEnvironment,
    private readonly state: AIHubState,
    onApplySnapshot?: (snap: AIHubSnapshot) => void,
  ) {
    this.applySnapshot = onApplySnapshot ?? ((snap) => this.state.setSnapshot(snap));
  }

  public async upsertInstance(form: ManagedInstanceForm): Promise<ManagedInstance | null> {
    try {
      const res = await this.env.backend.call("aihub.upsertInstance", {
        id: form.id,
        platform: form.platform,
        name: form.name,
        bindAccountId: form.bindAccountId,
        launchMode: form.launchMode ?? "app",
        targetVariant: form.targetVariant,
        extensionsMode: form.extensionsMode,
        syncEditorPrefs: form.syncEditorPrefs,
        workDir: form.workDir,
        extraArgs: form.extraArgs,
        fingerprintMode: form.fingerprintMode,
        fingerprintId: form.fingerprintId,
        disableTelemetry: form.disableTelemetry,
        proxy: form.proxy as Record<string, unknown> | undefined,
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

  public async preflightInstance(id: string, probeNetwork = true): Promise<InstancePreflightReport | null> {
    this.state.setBusyInstanceId(id);
    try {
      return (await this.env.backend.call("aihub.preflightInstance", {
        id,
        probeNetwork,
      })) as unknown as InstancePreflightReport;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "实例启动前体检失败");
      return null;
    } finally {
      this.state.setBusyInstanceId(null);
    }
  }

  public async cloneInstance(id: string, newName = ""): Promise<ManagedInstance | null> {
    this.state.setBusyInstanceId(id);
    try {
      const res = await this.env.backend.call("aihub.cloneInstance", { id, newName });
      if (res.snapshot) {
        this.applySnapshot(res.snapshot as unknown as AIHubSnapshot);
      }
      const inst = (res.instance as unknown as ManagedInstance) ?? null;
      showMoteToast(inst ? `已克隆实例「${inst.name}」（已生成全新独立指纹）` : "已克隆实例");
      return inst;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "克隆实例失败");
      return null;
    } finally {
      this.state.setBusyInstanceId(null);
    }
  }

  public async resetInstanceProfile(id: string, preserveEditorPrefs = true): Promise<boolean> {
    this.state.setBusyInstanceId(id);
    try {
      const snap = (await this.env.backend.call("aihub.resetInstanceProfile", {
        id,
        preserveEditorPrefs,
      })) as unknown as AIHubSnapshot;
      this.applySnapshot(snap);
      showMoteToast(preserveEditorPrefs ? "已重置实例隔离目录（保留编辑器偏好）" : "已彻底重置实例隔离目录");
      return true;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "重置实例隔离目录失败");
      return false;
    } finally {
      this.state.setBusyInstanceId(null);
    }
  }

  public async focusInstanceWindow(id: string): Promise<boolean> {
    try {
      const res = await this.env.backend.call("aihub.focusInstanceWindow", { id });
      if (!res.focused) {
        showMoteToast("未定位到可见窗口，可能已最小化到托盘或尚未创建窗口");
      }
      return Boolean(res.focused);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "聚焦实例窗口失败");
      return false;
    }
  }

  public async bootstrapQoderInstance(id: string): Promise<boolean> {
    this.state.setBusyInstanceId(id);
    try {
      const res = await this.env.backend.call("aihub.bootstrapQoderInstance", { id });
      if (res.snapshot) {
        this.applySnapshot(res.snapshot as unknown as AIHubSnapshot);
      }
      showMoteToast("已启动 Qoder 隔离引导实例，待窗口打开后关闭即可完成 Local State 初始化");
      return true;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "启动 Qoder 引导初始化失败");
      return false;
    } finally {
      this.state.setBusyInstanceId(null);
    }
  }

  public async upsertProxyProfile(input: ProxyProfileInput): Promise<ProxyProfileView | null> {
    try {
      const res = await this.env.backend.call("aihub.upsertProxyProfile", { ...input });
      if (res.snapshot) {
        this.applySnapshot(res.snapshot as unknown as AIHubSnapshot);
      }
      showMoteToast(input.id ? `代理节点「${input.name}」已更新` : `已添加代理节点「${input.name}」`);
      return (res.profile as unknown as ProxyProfileView) ?? null;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "保存代理节点失败");
      return null;
    }
  }

  public async deleteProxyProfile(id: string): Promise<boolean> {
    try {
      const snap = (await this.env.backend.call("aihub.deleteProxyProfile", { id })) as unknown as AIHubSnapshot;
      this.applySnapshot(snap);
      showMoteToast("已删除代理节点");
      return true;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "删除代理节点失败");
      return false;
    }
  }

  public async probeProxyProfile(id: string): Promise<ProxyProbeResult | null> {
    try {
      const res = await this.env.backend.call("aihub.probeProxyProfile", { id });
      if (res.snapshot) {
        this.applySnapshot(res.snapshot as unknown as AIHubSnapshot);
      }
      return (res.result as unknown as ProxyProbeResult) ?? null;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "探测代理节点失败");
      return null;
    }
  }

  public async probeAllProxies(): Promise<Record<string, ProxyProbeResult> | null> {
    try {
      const res = await this.env.backend.call("aihub.probeAllProxies", {});
      if (res.snapshot) {
        this.applySnapshot(res.snapshot as unknown as AIHubSnapshot);
      }
      showMoteToast("代理池批量出口探测已完成");
      return (res.results as unknown as Record<string, ProxyProbeResult>) ?? null;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "批量探测代理失败");
      return null;
    }
  }

  public async probeProxyBinding(
    platform: AIPlatformId,
    bindAccountId: string,
    proxy: ProxyBindingConfig,
  ): Promise<ProxyProbeResult | null> {
    try {
      return (await this.env.backend.call("aihub.probeProxyBinding", {
        platform,
        bindAccountId,
        proxy: proxy as Record<string, unknown>,
      })) as unknown as ProxyProbeResult;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "测试代理出口 IP 失败");
      return null;
    }
  }

  public async setAccountProxy(platform: AIPlatformId, accountId: string, proxy: ProxyBindingConfig): Promise<boolean> {
    try {
      const snap = (await this.env.backend.call("aihub.setAccountProxy", {
        platform,
        accountId,
        proxy: proxy as Record<string, unknown>,
      })) as unknown as AIHubSnapshot;
      this.applySnapshot(snap);
      return true;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "保存账号代理绑定失败");
      return false;
    }
  }

  public async setPlatformDefaultProxy(platform: AIPlatformId, proxy: ProxyBindingConfig): Promise<boolean> {
    try {
      const snap = (await this.env.backend.call("aihub.setPlatformDefaultProxy", {
        platform,
        proxy: proxy as Record<string, unknown>,
      })) as unknown as AIHubSnapshot;
      this.applySnapshot(snap);
      showMoteToast(`已更新 ${PlatformMetaMap[platform].label} 平台默认代理`);
      return true;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "保存平台默认代理失败");
      return false;
    }
  }

  public async upsertFingerprintProfile(input: FingerprintProfileInput): Promise<DeviceFingerprintProfile | null> {
    try {
      const res = await this.env.backend.call("aihub.upsertFingerprintProfile", { ...input });
      if (res.snapshot) {
        this.applySnapshot(res.snapshot as unknown as AIHubSnapshot);
      }
      showMoteToast(input.id ? `设备指纹「${input.name}」已更新` : `已保存设备指纹「${input.name}」`);
      return (res.profile as unknown as DeviceFingerprintProfile) ?? null;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "保存设备指纹失败");
      return null;
    }
  }

  public async generateFingerprintProfile(name: string, platformHint = ""): Promise<DeviceFingerprintProfile | null> {
    try {
      const res = await this.env.backend.call("aihub.generateFingerprintProfile", { name, platformHint });
      if (res.snapshot) {
        this.applySnapshot(res.snapshot as unknown as AIHubSnapshot);
      }
      const fp = (res.profile as unknown as DeviceFingerprintProfile) ?? null;
      showMoteToast(fp ? `已生成新设备指纹「${fp.name}」` : "已生成新设备指纹");
      return fp;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "生成设备指纹失败");
      return null;
    }
  }

  public async captureHostFingerprint(platform: AIPlatformId, name = ""): Promise<DeviceFingerprintProfile | null> {
    try {
      const res = await this.env.backend.call("aihub.captureHostFingerprint", { platform, name });
      if (res.snapshot) {
        this.applySnapshot(res.snapshot as unknown as AIHubSnapshot);
      }
      const fp = (res.profile as unknown as DeviceFingerprintProfile) ?? null;
      showMoteToast(fp ? `已只读采集宿主指纹「${fp.name}」` : "已采集宿主指纹");
      return fp;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "采集宿主设备指纹失败");
      return null;
    }
  }

  public async deleteFingerprintProfile(id: string): Promise<boolean> {
    try {
      const snap = (await this.env.backend.call("aihub.deleteFingerprintProfile", { id })) as unknown as AIHubSnapshot;
      this.applySnapshot(snap);
      showMoteToast("已删除设备指纹档案");
      return true;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "删除设备指纹失败");
      return false;
    }
  }

  public async setAccountFingerprint(
    platform: AIPlatformId,
    accountId: string,
    fingerprintId: string,
  ): Promise<boolean> {
    try {
      const snap = (await this.env.backend.call("aihub.setAccountFingerprint", {
        platform,
        accountId,
        fingerprintId,
      })) as unknown as AIHubSnapshot;
      this.applySnapshot(snap);
      return true;
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "保存账号指纹绑定失败");
      return false;
    }
  }
}
