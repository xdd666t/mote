import React, { useEffect, useState } from "react";
import { FolderOpen } from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import {
  MoteButton,
  MoteDialogFrame,
  MoteInput,
  MoteSelect,
  MoteSwitch,
  showMoteToast,
} from "@mote/core-design-system";
import {
  useAIPlatformPlugin,
  useAIStore,
  type GlobalAISettings,
  type OverviewSnapshot,
  type PlatformSnapshot,
  type QuotaRefreshStrategySettings,
} from "@mote/ai-sdk";

export interface AISettingsDialogProps {
  readonly open: boolean;
  readonly platform?: string;
  readonly overview?: OverviewSnapshot | null;
  readonly snapshot?: PlatformSnapshot;
  readonly onClose: () => void;
}

export const AISettingsDialog: React.FC<AISettingsDialogProps> = ({
  open,
  platform,
  overview,
  snapshot,
  onClose,
}) => {
  const env = useAppEnvironment();
  const plugin = useAIPlatformPlugin(platform);
  const updateGlobalSettings = useAIStore((s) => s.updateGlobalSettings);
  const updatePlatformSettings = useAIStore((s) => s.updatePlatformSettings);

  const initialGlobal = snapshot?.globalSettings ?? overview?.globalSettings;
  const [globalDraft, setGlobalDraft] = useState<GlobalAISettings | null>(initialGlobal ?? null);
  const [platformDraft, setPlatformDraft] = useState<Record<string, unknown>>(
    (snapshot?.platformSettings as Record<string, unknown> | undefined) ?? {},
  );
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (!open) return;
    if (initialGlobal) setGlobalDraft(initialGlobal);
    setPlatformDraft((snapshot?.platformSettings as Record<string, unknown> | undefined) ?? {});
  }, [open, initialGlobal, snapshot?.platformSettings]);

  if (!globalDraft) return null;

  const catalog = overview?.catalog ?? (snapshot ? [snapshot.descriptor] : []);
  const relevantDescriptors = platform ? catalog.filter((d) => d.id === platform) : catalog;
  const customPaths = globalDraft.customClientPaths ?? {};

  const setPathValue = (key: string, val: string) => {
    setGlobalDraft((prev) =>
      prev
        ? {
            ...prev,
            customClientPaths: { ...(prev.customClientPaths ?? {}), [key]: val },
          }
        : prev,
    );
  };

  const handleBrowseExe = async (key: string) => {
    try {
      const res = await env.backend.call("host.pickFile", { title: "选择客户端可执行文件" });
      if (res.path) setPathValue(key, res.path);
    } catch {
      // ignore
    }
  };

  const handleSave = async () => {
    setSaving(true);
    try {
      await updateGlobalSettings(globalDraft);
      if (platform && plugin?.renderSettingsSection) {
        await updatePlatformSettings(platform, platformDraft);
      }
      showMoteToast("AI 中心设置已保存");
      onClose();
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "保存失败");
    } finally {
      setSaving(false);
    }
  };

  return (
    <MoteDialogFrame
      open={open}
      onClose={onClose}
      title={platform ? `${snapshot?.descriptor.displayName ?? platform} 与全局设置` : "AI 中心全局设置"}
      size="lg"
      testId="ai-settings-dialog"
      footer={
        <>
          <MoteButton variant="secondary" onClick={onClose}>
            取消
          </MoteButton>
          <MoteButton variant="primary" disabled={saving} onClick={() => void handleSave()}>
            {saving ? "保存中..." : "保存设置"}
          </MoteButton>
        </>
      }
    >
      <div className="flex flex-col gap-4 text-xs">
        <section className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
          <label
            className="flex items-center justify-between rounded-[12px] px-3 py-2.5"
            style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
          >
            <span>切号后自动重启本机客户端</span>
            <MoteSwitch
              checked={globalDraft.restartOnSwitch}
              onChange={(v) => setGlobalDraft({ ...globalDraft, restartOnSwitch: v })}
              ariaLabel="切号后自动重启本机客户端"
            />
          </label>
          <label
            className="flex items-center justify-between rounded-[12px] px-3 py-2.5"
            style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
          >
            <span>隐私脱敏模式（隐藏邮箱与账号标识）</span>
            <MoteSwitch
              checked={globalDraft.privacyMode}
              onChange={(v) => setGlobalDraft({ ...globalDraft, privacyMode: v })}
              ariaLabel="隐私脱敏模式"
            />
          </label>
          <div
            className="flex items-center justify-between gap-2 rounded-[12px] px-3 py-2.5"
            style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
          >
            <span>用量展示币种</span>
            <div className="w-28">
              <MoteSelect
                value={globalDraft.displayCurrency || "USD"}
                options={[
                  { value: "USD", label: "USD ($)" },
                  { value: "CNY", label: "CNY (¥)" },
                ]}
                onValueChange={(v) => setGlobalDraft({ ...globalDraft, displayCurrency: v })}
              />
            </div>
          </div>
          <div
            className="flex items-center justify-between gap-2 rounded-[12px] px-3 py-2.5"
            style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
          >
            <span>费用计价基准</span>
            <div className="w-28">
              <MoteSelect
                value={globalDraft.pricingMode || "standard"}
                options={[
                  { value: "standard", label: "官方标准价" },
                  { value: "promo", label: "活动/折扣价" },
                ]}
                onValueChange={(v) => setGlobalDraft({ ...globalDraft, pricingMode: v as "standard" | "promo" })}
              />
            </div>
          </div>
        </section>

        {/* 平台专属设置槽位 */}
        {platform && plugin?.renderSettingsSection && (
          <section
            className="flex flex-col gap-2.5 rounded-[14px] p-3.5"
            style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
          >
            <h4 className="font-semibold">{snapshot?.descriptor.displayName ?? platform} 专属配置</h4>
            {plugin.renderSettingsSection({
              platform,
              settings: platformDraft,
              onChange: (next) => setPlatformDraft(next as Record<string, unknown>),
            })}
          </section>
        )}

        {/* 动态读取各平台 Descriptor.pathKeys 渲染自定义客户端路径 */}
        {relevantDescriptors.some((d) => (d.pathKeys?.length ?? 0) > 0) && (
          <section
            className="flex flex-col gap-2.5 rounded-[14px] p-3.5"
            style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
          >
            <h4 className="font-semibold">自定义客户端安装路径（留空则自动探测）</h4>
            {relevantDescriptors.flatMap((d) =>
              (d.pathKeys ?? []).map((pk) => (
                <div key={`${d.id}-${pk.key}`} className="flex flex-col gap-1">
                  <label style={{ color: "var(--mote-text-secondary)" }}>
                    {d.displayName} · {pk.label}
                  </label>
                  <div className="flex items-center gap-2">
                    <div className="flex-1">
                      <MoteInput
                        value={customPaths[pk.key] ?? ""}
                        onChange={(e) => setPathValue(pk.key, e.target.value)}
                        placeholder="留空自动探测..."
                      />
                    </div>
                    <MoteButton
                      size="sm"
                      variant="secondary"
                      icon={<FolderOpen size={12} />}
                      onClick={() => void handleBrowseExe(pk.key)}
                    >
                      浏览
                    </MoteButton>
                  </div>
                </div>
              )),
            )}
          </section>
        )}
      </div>
    </MoteDialogFrame>
  );
};

export interface QuotaRefreshStrategyDialogProps {
  readonly open: boolean;
  readonly overview?: OverviewSnapshot | null;
  readonly onClose: () => void;
}

export const QuotaRefreshStrategyDialog: React.FC<QuotaRefreshStrategyDialogProps> = ({
  open,
  overview,
  onClose,
}) => {
  const updateGlobalSettings = useAIStore((s) => s.updateGlobalSettings);
  const [strategy, setStrategy] = useState<QuotaRefreshStrategySettings | null>(
    overview?.globalSettings.refreshStrategy ?? null,
  );
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (open && overview?.globalSettings.refreshStrategy) {
      setStrategy(overview.globalSettings.refreshStrategy);
    }
  }, [open, overview?.globalSettings.refreshStrategy]);

  if (!overview || !strategy) return null;

  const togglePlatformBool = (
    field: "platformAutoRefresh" | "platformLiveProjection",
    platformId: string,
    val: boolean,
  ) => {
    setStrategy((prev) =>
      prev
        ? {
            ...prev,
            [field]: { ...(prev[field] ?? {}), [platformId]: val },
          }
        : prev,
    );
  };

  const handleSave = async () => {
    setSaving(true);
    try {
      await updateGlobalSettings({
        ...overview.globalSettings,
        refreshStrategy: strategy,
      });
      showMoteToast("配额刷新策略已保存");
      onClose();
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "保存策略失败");
    } finally {
      setSaving(false);
    }
  };

  return (
    <MoteDialogFrame
      open={open}
      onClose={onClose}
      title="配额刷新与实时估算策略"
      subtitle="按平台开关后台轮询与零成本本地用量实时推演"
      size="lg"
      testId="ai-refresh-strategy-dialog"
      footer={
        <>
          <MoteButton variant="secondary" onClick={onClose}>
            取消
          </MoteButton>
          <MoteButton variant="primary" disabled={saving} onClick={() => void handleSave()}>
            {saving ? "保存中..." : "保存策略"}
          </MoteButton>
        </>
      }
    >
      <div className="flex flex-col gap-4 text-xs">
        <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
          <div
            className="flex items-center justify-between gap-2 rounded-[12px] px-3 py-2.5"
            style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
          >
            <span>刷新模式</span>
            <div className="w-36">
              <MoteSelect
                value={strategy.mode}
                options={[
                  { value: "hybrid", label: "混合智能模式" },
                  { value: "local_first", label: "本地估算优先" },
                  { value: "remote_first", label: "远端同步优先" },
                  { value: "manual_only", label: "仅手动刷新" },
                ]}
                onValueChange={(v) => setStrategy({ ...strategy, mode: v as QuotaRefreshStrategySettings["mode"] })}
              />
            </div>
          </div>

          <div
            className="flex items-center justify-between gap-2 rounded-[12px] px-3 py-2.5"
            style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
          >
            <span>活跃账号轮询 (分钟)</span>
            <div className="w-24">
              <MoteInput
                type="number"
                min={1}
                max={240}
                value={strategy.activeRefreshMinutes}
                onChange={(e) => setStrategy({ ...strategy, activeRefreshMinutes: Number(e.target.value) || 10 })}
              />
            </div>
          </div>

          <div
            className="flex items-center justify-between gap-2 rounded-[12px] px-3 py-2.5"
            style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
          >
            <span>全量后台轮询 (分钟)</span>
            <div className="w-24">
              <MoteInput
                type="number"
                min={5}
                max={1440}
                value={strategy.autoRefreshMinutes}
                onChange={(e) => setStrategy({ ...strategy, autoRefreshMinutes: Number(e.target.value) || 30 })}
              />
            </div>
          </div>

          <label
            className="flex items-center justify-between rounded-[12px] px-3 py-2.5"
            style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
          >
            <span>窗口回到前台时自动刷新当前账号</span>
            <MoteSwitch
              checked={strategy.foregroundRefreshEnabled}
              onChange={(v) => setStrategy({ ...strategy, foregroundRefreshEnabled: v })}
              ariaLabel="窗口回到前台时自动刷新当前账号"
            />
          </label>
        </div>

        <section
          className="flex flex-col gap-2 rounded-[14px] p-3.5"
          style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
        >
          <h4 className="font-semibold">各平台细粒度开关</h4>
          {overview.catalog.map((d) => (
            <div
              key={d.id}
              className="flex items-center justify-between gap-2 rounded-[10px] px-3 py-2"
              style={{ backgroundColor: "var(--mote-surface)" }}
            >
              <span className="font-medium">{d.displayName}</span>
              <div className="flex items-center gap-4">
                <label className="flex items-center gap-1.5">
                  <span style={{ color: "var(--mote-text-secondary)" }}>后台刷新</span>
                  <MoteSwitch
                    checked={strategy.platformAutoRefresh?.[d.id] ?? true}
                    onChange={(v) => togglePlatformBool("platformAutoRefresh", d.id, v)}
                    ariaLabel={`${d.displayName} 后台刷新`}
                  />
                </label>
                {d.supportsLive && (
                  <label className="flex items-center gap-1.5">
                    <span style={{ color: "var(--mote-text-secondary)" }}>本地实时估算</span>
                    <MoteSwitch
                      checked={strategy.platformLiveProjection?.[d.id] ?? true}
                      onChange={(v) => togglePlatformBool("platformLiveProjection", d.id, v)}
                      ariaLabel={`${d.displayName} 本地实时估算`}
                    />
                  </label>
                )}
              </div>
            </div>
          ))}
        </section>
      </div>
    </MoteDialogFrame>
  );
};
