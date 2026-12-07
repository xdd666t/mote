import React, { useEffect, useState } from "react";
import {
  Activity,
  CheckCircle2,
  Fingerprint,
  FolderOpen,
  Globe,
  Loader2,
  Sliders,
  XCircle,
} from "lucide-react";
import type { AppEnvironment } from "@mote/app-desktop-ipc";
import {
  MoteBadge,
  MoteButton,
  MoteDialogFrame,
  MoteInput,
  MoteSegmentedTabs,
  MoteSwitch,
} from "@mote/core-design-system";
import {
  AITraceKeys,
  getAIPlatformPlugin,
  type DeviceFingerprintProfile,
  type ManagedInstance,
  type ProxyBindingConfig,
  type ProxyProbeResult,
  type ProxyProfileView,
} from "@mote/ai-sdk";

export interface InstanceAccountOption {
  readonly id: string;
  readonly label: string;
}

export interface ManagedInstanceForm {
  readonly id?: string;
  readonly platform: string;
  readonly name: string;
  readonly bindAccountId?: string;
  readonly launchMode: "app" | "cli";
  readonly targetVariant?: string;
  readonly extensionsMode?: "shared" | "isolated";
  readonly syncEditorPrefs?: boolean;
  readonly workDir?: string;
  readonly extraArgs?: string;
  readonly fingerprintMode?: "auto_isolated" | "bound_profile" | "system_default";
  readonly fingerprintId?: string;
  readonly disableTelemetry?: boolean;
  readonly proxy?: ProxyBindingConfig;
}

export interface InstanceEditorDialogProps {
  readonly open: boolean;
  readonly platform: string;
  readonly traceManager?: AppEnvironment["traceManager"];
  readonly editingInstance: ManagedInstance | null;
  readonly defaultName: string;
  readonly accountOptions: readonly InstanceAccountOption[];
  readonly proxyProfiles: readonly ProxyProfileView[];
  readonly fingerprintProfiles: readonly DeviceFingerprintProfile[];
  readonly onClose: () => void;
  readonly onSave: (form: ManagedInstanceForm) => Promise<ManagedInstance | null>;
  readonly onPickDirectory: (title: string) => Promise<string | null>;
  readonly onProbeProxyBinding: (
    platform: string,
    bindAccountId: string,
    proxy: ProxyBindingConfig,
  ) => Promise<ProxyProbeResult | null>;
  readonly onOpenProxyPool: () => void;
  readonly onOpenFingerprintVault: () => void;
}

type EditorTab = "basic" | "fingerprint" | "proxy";
type ProxyMode = NonNullable<ProxyBindingConfig["mode"]>;

const selectStyle: React.CSSProperties = {
  backgroundColor: "var(--mote-surface-subtle)",
  color: "var(--mote-text-primary)",
  border: "1px solid var(--mote-border)",
};

export const InstanceEditorDialog: React.FC<InstanceEditorDialogProps> = ({
  open,
  platform,
  traceManager,
  editingInstance,
  defaultName,
  accountOptions,
  proxyProfiles,
  fingerprintProfiles,
  onClose,
  onSave,
  onPickDirectory,
  onProbeProxyBinding,
  onOpenProxyPool,
  onOpenFingerprintVault,
}) => {
  const normalizeEditorTab = (raw: string | undefined): EditorTab =>
    raw === "fingerprint" || raw === "proxy" ? raw : "basic";

  const [tab, setTabState] = useState<EditorTab>(() =>
    normalizeEditorTab(traceManager?.get(AITraceKeys.aiInstanceEditorActiveTab)),
  );
  const setTab = (next: EditorTab) => {
    setTabState(next);
    traceManager?.set(AITraceKeys.aiInstanceEditorActiveTab, next);
  };
  const [name, setName] = useState("");
  const [bindAccountId, setBindAccountId] = useState("");
  const [launchMode, setLaunchMode] = useState<"app" | "cli">("app");
  const [targetVariant, setTargetVariant] = useState("");
  const [extensionsMode, setExtensionsMode] = useState<"shared" | "isolated">("shared");
  const [syncEditorPrefs, setSyncEditorPrefs] = useState(false);
  const [workDir, setWorkDir] = useState("");
  const [extraArgs, setExtraArgs] = useState("");

  const [fingerprintMode, setFingerprintMode] = useState<"auto_isolated" | "bound_profile" | "system_default">("auto_isolated");
  const [fingerprintId, setFingerprintId] = useState("");
  const [disableTelemetry, setDisableTelemetry] = useState(true);

  const [proxyMode, setProxyMode] = useState<ProxyMode>("account");
  const [proxyProfileId, setProxyProfileId] = useState("");
  const [customProxyUrl, setCustomProxyUrl] = useState("");
  const [expectedCountry, setExpectedCountry] = useState("");
  const [bypassList, setBypassList] = useState("");
  const [failClosed, setFailClosed] = useState(false);
  const [strictDnsGuard, setStrictDnsGuard] = useState(false);
  const [webRtcLeakGuard, setWebRtcLeakGuard] = useState(true);

  const [saving, setSaving] = useState(false);
  const [probing, setProbing] = useState(false);
  const [probeResult, setProbeResult] = useState<ProxyProbeResult | null>(null);

  const plugin = getAIPlatformPlugin(platform);
  const label = plugin?.displayName ?? platform;
  const supportsCli = Boolean(plugin?.supportsCliInstance);
  const cliLabel = plugin?.cliInstanceLabel ?? `${label} CLI 终端`;
  const supportsExtensions = plugin?.supportsExtensionsIsolation !== false;
  const variantOptions = plugin?.instanceVariantOptions ?? [];

  useEffect(() => {
    if (!open) return;
    setTabState(normalizeEditorTab(traceManager?.get(AITraceKeys.aiInstanceEditorActiveTab)));
    setProbeResult(null);
    if (editingInstance) {
      setName(editingInstance.name);
      setBindAccountId(editingInstance.bindAccountId ?? "");
      setLaunchMode(editingInstance.launchMode === "cli" ? "cli" : "app");
      setTargetVariant(editingInstance.targetVariant ?? "");
      setExtensionsMode(editingInstance.extensionsMode === "isolated" ? "isolated" : "shared");
      setSyncEditorPrefs(Boolean(editingInstance.syncEditorPrefs));
      setWorkDir(editingInstance.workDir ?? "");
      setExtraArgs(editingInstance.extraArgs ?? "");

      const fm = editingInstance.fingerprintMode;
      setFingerprintMode(
        fm === "bound_profile" || fm === "system_default" ? fm : "auto_isolated",
      );
      setFingerprintId(editingInstance.fingerprintId ?? "");
      setDisableTelemetry(editingInstance.disableTelemetry !== false);

      const px = editingInstance.proxy;
      const pm = px?.mode;
      setProxyMode(
        pm === "inherit" || pm === "direct" || pm === "profile" || pm === "custom" ? pm : "account",
      );
      setProxyProfileId(px?.profileId ?? "");
      setCustomProxyUrl(px?.customUrlRedacted || px?.customUrl || "");
      setExpectedCountry(px?.expectedCountry ?? "");
      setBypassList(px?.bypassList ?? "");
      setFailClosed(Boolean(px?.failClosed));
      setStrictDnsGuard(Boolean(px?.strictDnsGuard));
      setWebRtcLeakGuard(px?.webrtcLeakGuard !== false);
    } else {
      setName(defaultName);
      setBindAccountId(accountOptions[0]?.id ?? "");
      setLaunchMode("app");
      setTargetVariant(variantOptions[0]?.value ?? "");
      setExtensionsMode("shared");
      setSyncEditorPrefs(false);
      setWorkDir("");
      setExtraArgs("");
      setFingerprintMode("auto_isolated");
      setFingerprintId(fingerprintProfiles[0]?.id ?? "");
      setDisableTelemetry(true);
      setProxyMode("account");
      setProxyProfileId(proxyProfiles[0]?.id ?? "");
      setCustomProxyUrl("");
      setExpectedCountry("");
      setBypassList("");
      setFailClosed(false);
      setStrictDnsGuard(false);
      setWebRtcLeakGuard(true);
    }
  }, [open, editingInstance, defaultName, platform]);

  const buildProxyPayload = (): ProxyBindingConfig => ({
    mode: proxyMode,
    profileId: proxyMode === "profile" ? proxyProfileId : undefined,
    customUrl: proxyMode === "custom" ? customProxyUrl.trim() : undefined,
    expectedCountry: expectedCountry.trim().toUpperCase(),
    bypassList: bypassList.trim(),
    failClosed,
    strictDnsGuard,
    webrtcLeakGuard: webRtcLeakGuard,
  });

  const handleSave = async () => {
    if (!name.trim()) return;
    setSaving(true);
    try {
      const saved = await onSave({
        id: editingInstance?.id,
        platform,
        name: name.trim(),
        bindAccountId,
        launchMode: supportsCli ? launchMode : "app",
        targetVariant: launchMode === "cli" ? "" : targetVariant,
        extensionsMode: supportsExtensions && launchMode !== "cli" ? extensionsMode : "shared",
        syncEditorPrefs: supportsExtensions && launchMode !== "cli" ? syncEditorPrefs : false,
        workDir: workDir.trim(),
        extraArgs: extraArgs.trim(),
        fingerprintMode,
        fingerprintId: fingerprintMode === "bound_profile" ? fingerprintId : "",
        disableTelemetry,
        proxy: buildProxyPayload(),
      });
      if (saved) onClose();
    } finally {
      setSaving(false);
    }
  };

  const handleProbe = async () => {
    setProbing(true);
    setProbeResult(null);
    try {
      const res = await onProbeProxyBinding(platform, bindAccountId, buildProxyPayload());
      if (res) setProbeResult(res);
    } finally {
      setProbing(false);
    }
  };

  const selectedFP =
    fingerprintMode === "bound_profile"
      ? fingerprintProfiles.find((f) => f.id === fingerprintId)
      : fingerprintMode === "auto_isolated"
        ? editingInstance?.inlineFingerprint
        : undefined;

  return (
    <MoteDialogFrame
      open={open}
      onClose={onClose}
      title={editingInstance ? `编辑 ${label} 多开实例` : `新建 ${label} 多开实例`}
      subtitle="完整配置隔离目录、粘性设备指纹、独立出口代理与防泄露守卫"
      size="md"
      fixedHeight="580px"
      footer={
        <>
          <MoteButton variant="secondary" onClick={onClose}>取消</MoteButton>
          <MoteButton
            variant="primary"
            disabled={saving || !name.trim()}
            data-testid="instance-editor-save-btn"
            onClick={() => void handleSave()}
          >
            保存配置
          </MoteButton>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        <MoteSegmentedTabs<EditorTab>
          variant="subtle"
          value={tab}
          onChange={setTab}
          items={[
            { id: "basic", label: "基础与隔离", icon: <Sliders size={12} />, testId: "inst-tab-basic" },
            { id: "fingerprint", label: "设备指纹", icon: <Fingerprint size={12} />, testId: "inst-tab-fp" },
            { id: "proxy", label: "代理与防泄露", icon: <Globe size={12} />, testId: "inst-tab-proxy" },
          ]}
        />

        {tab === "basic" && (
          <div className="flex flex-col gap-3">
            <div>
              <label className="mb-1 block text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                实例名称
              </label>
              <MoteInput value={name} onChange={(e) => setName(e.target.value)} placeholder={`${label} 实例 1`} />
            </div>

            <div>
              <label className="mb-1 block text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                绑定账号
              </label>
              <select
                aria-label="绑定账号"
                value={bindAccountId}
                onChange={(e) => setBindAccountId(e.target.value)}
                className="mote-focus-ring h-8 w-full rounded-[8px] px-2.5 text-xs outline-none"
                style={selectStyle}
              >
                <option value="">不绑定（由隔离实例自行登录）</option>
                {accountOptions.map((o) => (
                  <option key={o.id} value={o.id}>
                    {o.label}
                  </option>
                ))}
              </select>
            </div>

            {supportsCli && (
              <div>
                <label className="mb-1 block text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                  启动目标
                </label>
                <div className="flex items-center gap-2">
                  {(["app", "cli"] as const).map((m) => (
                    <MoteButton
                      key={m}
                      size="sm"
                      variant={launchMode === m ? "primary" : "secondary"}
                      onClick={() => setLaunchMode(m)}
                    >
                      {m === "app" ? "桌面端窗口" : cliLabel}
                    </MoteButton>
                  ))}
                </div>
              </div>
            )}

            {launchMode !== "cli" && variantOptions.length > 0 && (
              <div>
                <label className="mb-1 block text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                  客户端变体 / 渠道
                </label>
                <select
                  aria-label="客户端变体"
                  value={targetVariant}
                  onChange={(e) => setTargetVariant(e.target.value)}
                  className="mote-focus-ring h-8 w-full rounded-[8px] px-2.5 text-xs outline-none"
                  style={selectStyle}
                >
                  {variantOptions.map((opt) => (
                    <option key={opt.value} value={opt.value}>
                      {opt.label}
                    </option>
                  ))}
                </select>
              </div>
            )}

            {supportsExtensions && launchMode !== "cli" && (
              <div
                className="flex flex-col gap-2 rounded-[10px] p-2.5"
                style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
              >
                <div className="flex items-center justify-between gap-2">
                  <div>
                    <div className="text-[11px] font-medium" style={{ color: "var(--mote-text-primary)" }}>扩展目录隔离策略</div>
                    <div className="text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                      共享模式复用本机插件节省磁盘；独立模式使用专属 --extensions-dir 实现彻底隔离
                    </div>
                  </div>
                  <select
                    aria-label="扩展目录模式"
                    value={extensionsMode}
                    onChange={(e) => setExtensionsMode(e.target.value === "isolated" ? "isolated" : "shared")}
                    className="mote-focus-ring h-7 shrink-0 rounded-[7px] px-2 text-[11px] outline-none"
                    style={selectStyle}
                  >
                    <option value="shared">共享宿主扩展</option>
                    <option value="isolated">独立扩展目录</option>
                  </select>
                </div>
                <div className="flex items-center justify-between gap-2 pt-1" style={{ borderTop: "1px solid var(--mote-border)" }}>
                  <div>
                    <div className="text-[11px] font-medium" style={{ color: "var(--mote-text-primary)" }}>白名单同步编辑偏好</div>
                    <div className="text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                      仅在缺失时复制 keybindings / snippets / 脱敏 settings.json，绝不复制凭据或数据库
                    </div>
                  </div>
                  <MoteSwitch
                    checked={syncEditorPrefs}
                    onChange={setSyncEditorPrefs}
                    ariaLabel="白名单同步编辑偏好"
                  />
                </div>
              </div>
            )}

            <div>
              <label className="mb-1 block text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                工作目录（可选）
              </label>
              <div className="flex items-center gap-1.5">
                <MoteInput value={workDir} onChange={(e) => setWorkDir(e.target.value)} placeholder="留空使用默认工作区" />
                <MoteButton
                  size="sm"
                  variant="secondary"
                  icon={<FolderOpen size={12} />}
                  onClick={async () => {
                    const dir = await onPickDirectory("选择实例工作目录");
                    if (dir) setWorkDir(dir);
                  }}
                >
                  浏览
                </MoteButton>
              </div>
            </div>

            <div>
              <label className="mb-1 block text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                额外启动参数（可选）
              </label>
              <MoteInput value={extraArgs} onChange={(e) => setExtraArgs(e.target.value)} placeholder="如：--disable-gpu" />
            </div>
          </div>
        )}

        {tab === "fingerprint" && (
          <div className="flex flex-col gap-3">
            <div>
              <label className="mb-1 block text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                设备指纹策略
              </label>
              <select
                aria-label="设备指纹策略"
                value={fingerprintMode}
                onChange={(e) => setFingerprintMode(e.target.value as "auto_isolated" | "bound_profile" | "system_default")}
                className="mote-focus-ring h-8 w-full rounded-[8px] px-2.5 text-xs outline-none"
                style={selectStyle}
              >
                <option value="auto_isolated">自动生成并永久固定独立指纹（推荐）</option>
                <option value="bound_profile">绑定指纹库中的持久化档案</option>
                <option value="system_default">不干预（交由客户端自行初始化）</option>
              </select>
            </div>

            {fingerprintMode === "bound_profile" && (
              <div>
                <div className="mb-1 flex items-center justify-between">
                  <label className="text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>选择指纹档案</label>
                  <button
                    type="button"
                    onClick={onOpenFingerprintVault}
                    className="cursor-pointer text-[11px] hover:underline"
                    style={{ color: "var(--mote-accent)" }}
                  >
                    管理 / 生成指纹库
                  </button>
                </div>
                <select
                  aria-label="选择指纹档案"
                  value={fingerprintId}
                  onChange={(e) => setFingerprintId(e.target.value)}
                  className="mote-focus-ring h-8 w-full rounded-[8px] px-2.5 text-xs outline-none"
                  style={selectStyle}
                >
                  <option value="">请选择设备指纹档案</option>
                  {fingerprintProfiles.map((fp) => (
                    <option key={fp.id} value={fp.id}>
                      {fp.name} ({fp.machineId.slice(0, 8)}…)
                    </option>
                  ))}
                </select>
              </div>
            )}

            <div
              className="flex items-center justify-between gap-2 rounded-[10px] p-2.5"
              style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
            >
              <div>
                <div className="text-[11px] font-medium" style={{ color: "var(--mote-text-primary)" }}>
                  收敛遥测上报（telemetry.telemetryLevel = off）
                </div>
                <div className="text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                  仅写入当前实例隔离目录的 User/settings.json，减少非必要客户端遥测与跨实例关联
                </div>
              </div>
              <MoteSwitch checked={disableTelemetry} onChange={setDisableTelemetry} ariaLabel="收敛遥测上报" />
            </div>

            {selectedFP && (
              <div
                className="flex flex-col gap-1 rounded-[10px] p-2.5 font-mono text-[10px]"
                style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)", color: "var(--mote-text-tertiary)" }}
              >
                <div className="font-sans text-[11px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                  {fingerprintMode === "auto_isolated" ? "当前实例独立设备指纹预览" : "当前绑定设备指纹预览"}
                </div>
                <div className="truncate">machineId: {selectedFP.machineId}</div>
                <div className="truncate">devDeviceId: {selectedFP.devDeviceId}</div>
                <div className="truncate">sqmId: {selectedFP.sqmId}</div>
                <div className="truncate">serviceMachineId: {selectedFP.serviceMachineId}</div>
              </div>
            )}
          </div>
        )}

        {tab === "proxy" && (
          <div className="flex flex-col gap-3">
            <div>
              <div className="mb-1 flex items-center justify-between">
                <label className="text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>代理路由策略</label>
                <button
                  type="button"
                  onClick={onOpenProxyPool}
                  className="cursor-pointer text-[11px] hover:underline"
                  style={{ color: "var(--mote-accent)" }}
                >
                  管理加密代理池
                </button>
              </div>
              <select
                aria-label="代理路由策略"
                value={proxyMode}
                onChange={(e) => setProxyMode(e.target.value as ProxyMode)}
                className="mote-focus-ring h-8 w-full rounded-[8px] px-2.5 text-xs outline-none"
                style={selectStyle}
              >
                <option value="account">跟随绑定账号代理（推荐 · 前后台同源 IP）</option>
                <option value="inherit">继承系统代理 / 平台默认</option>
                <option value="direct">强制直连（剥离宿主代理环境变量）</option>
                <option value="profile">使用代理池命名节点</option>
                <option value="custom">手动填写自定义代理地址</option>
              </select>
            </div>

            {proxyMode === "profile" && (
              <div>
                <label className="mb-1 block text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                  代理池节点
                </label>
                <select
                  aria-label="代理池节点"
                  value={proxyProfileId}
                  onChange={(e) => setProxyProfileId(e.target.value)}
                  className="mote-focus-ring h-8 w-full rounded-[8px] px-2.5 text-xs outline-none"
                  style={selectStyle}
                >
                  <option value="">请选择代理池节点</option>
                  {proxyProfiles.map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.name} — {p.displayEndpoint}{p.expectedCountry ? ` [${p.expectedCountry}]` : ""}
                    </option>
                  ))}
                </select>
              </div>
            )}

            {proxyMode === "custom" && (
              <div>
                <label className="mb-1 block text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                  自定义代理 URI（支持 http / https / socks5 / socks5h，鉴权自动加密）
                </label>
                <MoteInput
                  value={customProxyUrl}
                  onChange={(e) => setCustomProxyUrl(e.target.value)}
                  placeholder="socks5h://user:pass@1.2.3.4:1080"
                />
              </div>
            )}

            <div className="grid grid-cols-12 gap-2">
              <div className="col-span-4">
                <label className="mb-1 block text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                  预期出口国家码
                </label>
                <MoteInput
                  value={expectedCountry}
                  onChange={(e) => setExpectedCountry(e.target.value.toUpperCase())}
                  placeholder="US / JP / SG"
                  maxLength={2}
                />
              </div>
              <div className="col-span-8">
                <label className="mb-1 block text-[11px] font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                  绕过列表 NO_PROXY（默认保护 localhost / 127.0.0.1）
                </label>
                <MoteInput
                  value={bypassList}
                  onChange={(e) => setBypassList(e.target.value)}
                  placeholder="localhost,127.0.0.1,::1,.local"
                />
              </div>
            </div>

            <div
              className="flex flex-col gap-2 rounded-[10px] p-2.5"
              style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
            >
              <div className="flex items-center justify-between gap-2">
                <div>
                  <div className="text-[11px] font-medium" style={{ color: "var(--mote-text-primary)" }}>
                    Fail-Closed 启动门禁（断网/错区自动拦截）
                  </div>
                  <div className="text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                    启动前实测代理连通性与出口国家，异常时阻止启动以防真实 IP 裸奔
                  </div>
                </div>
                <MoteSwitch checked={failClosed} onChange={setFailClosed} ariaLabel="Fail-Closed 门禁" />
              </div>
              <div className="flex items-center justify-between gap-2 pt-1" style={{ borderTop: "1px solid var(--mote-border)" }}>
                <div>
                  <div className="text-[11px] font-medium" style={{ color: "var(--mote-text-primary)" }}>WebRTC IP 防泄露</div>
                  <div className="text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                    自动注入 disable_non_proxied_udp 防止非代理 UDP 暴露本机局域网/公网 IP
                  </div>
                </div>
                <MoteSwitch checked={webRtcLeakGuard} onChange={setWebRtcLeakGuard} ariaLabel="WebRTC 防泄露" />
              </div>
              <div className="flex items-center justify-between gap-2 pt-1" style={{ borderTop: "1px solid var(--mote-border)" }}>
                <div>
                  <div className="text-[11px] font-medium" style={{ color: "var(--mote-text-primary)" }}>严格远端 DNS 防泄露</div>
                  <div className="text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                    屏蔽本机直连 DNS 解析（放行 localhost / 127.0.0.1 保障语言服务正常）
                  </div>
                </div>
                <MoteSwitch checked={strictDnsGuard} onChange={setStrictDnsGuard} ariaLabel="严格远端 DNS" />
              </div>
            </div>

            <div className="flex flex-wrap items-center justify-between gap-2">
              <MoteButton
                size="sm"
                variant="secondary"
                disabled={probing}
                icon={probing ? <Loader2 size={12} className="animate-spin" /> : <Activity size={12} />}
                data-testid="instance-probe-proxy-btn"
                onClick={() => void handleProbe()}
              >
                测试当前代理出口 IP
              </MoteButton>
              {probeResult && (
                probeResult.reachable ? (
                  <MoteBadge tone={probeResult.countryMatched ? "success" : "warning"}>
                    <CheckCircle2 size={11} className="mr-1 inline" />
                    {probeResult.exitIp} {probeResult.countryCode ? `· ${probeResult.countryCode}` : ""} · {probeResult.latencyMs}ms
                    {!probeResult.countryMatched ? "（国家不符）" : ""}
                  </MoteBadge>
                ) : (
                  <MoteBadge tone="danger">
                    <XCircle size={11} className="mr-1 inline" />
                    {probeResult.error || "探测失败"}
                  </MoteBadge>
                )
              )}
            </div>
          </div>
        )}
      </div>
    </MoteDialogFrame>
  );
};
