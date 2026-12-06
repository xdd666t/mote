import React, { useEffect, useState } from "react";
import { Activity, Plus, Shield, Trash2, Wand2 } from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import {
  MoteBadge,
  MoteButton,
  MoteDialogFrame,
  MoteInput,
  MoteSelect,
  MoteSwitch,
  showMoteToast,
} from "@mote/core-design-system";
import {
  useAIStore,
  type DeviceFingerprintProfile,
  type PlatformSnapshot,
  type ProxyBindingConfig,
  type ProxyProfileView,
} from "@mote/ai-sdk";

export const ProxyPoolDialog: React.FC<{
  readonly open: boolean;
  readonly onClose: () => void;
}> = ({ open, onClose }) => {
  const env = useAppEnvironment();
  const [profiles, setProfiles] = useState<readonly ProxyProfileView[]>([]);
  const [name, setName] = useState("");
  const [scheme, setScheme] = useState("http");
  const [host, setHost] = useState("127.0.0.1");
  const [port, setPort] = useState("7890");
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);

  const load = async () => {
    try {
      const res = (await env.backend.call("ai.listProxyProfiles", {})) as unknown as ProxyProfileView[];
      setProfiles(res ?? []);
    } catch {
      setProfiles([]);
    }
  };

  useEffect(() => {
    if (open) void load();
  }, [open]);

  const handleAdd = async () => {
    if (!name.trim() || !host.trim()) return;
    setBusy(true);
    try {
      await env.backend.call("ai.upsertProxyProfile", {
        name: name.trim(),
        scheme,
        host: host.trim(),
        port: Number(port) || 7890,
        username: username.trim() || undefined,
        password: password || undefined,
      });
      setName("");
      setPassword("");
      await load();
      showMoteToast("代理档案已添加");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "添加代理失败");
    } finally {
      setBusy(false);
    }
  };

  const handleProbe = async (id: string) => {
    setBusy(true);
    try {
      await env.backend.call("ai.probeProxyProfile", { id });
      await load();
      showMoteToast("代理连通性探测完成");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "探测失败");
    } finally {
      setBusy(false);
    }
  };

  const handleDelete = async (id: string) => {
    setBusy(true);
    try {
      await env.backend.call("ai.deleteProxyProfile", { id });
      await load();
      showMoteToast("已删除代理档案");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "删除失败");
    } finally {
      setBusy(false);
    }
  };

  return (
    <MoteDialogFrame
      open={open}
      onClose={onClose}
      title="全局代理池管理"
      subtitle="配置 HTTP / SOCKS5 代理出口并支持按账号、平台或多开实例绑定"
      size="lg"
      testId="ai-proxy-pool-dialog"
    >
      <div className="flex flex-col gap-4 text-xs">
        <div
          className="grid grid-cols-1 gap-2 rounded-[14px] p-3.5 sm:grid-cols-6"
          style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
        >
          <div className="sm:col-span-2">
            <MoteInput value={name} onChange={(e) => setName(e.target.value)} placeholder="代理名称（如 JP-01）" />
          </div>
          <MoteSelect
            value={scheme}
            options={[
              { value: "http", label: "HTTP" },
              { value: "https", label: "HTTPS" },
              { value: "socks5", label: "SOCKS5" },
            ]}
            onValueChange={setScheme}
          />
          <div className="sm:col-span-2">
            <MoteInput value={host} onChange={(e) => setHost(e.target.value)} placeholder="127.0.0.1" />
          </div>
          <MoteInput value={port} onChange={(e) => setPort(e.target.value)} placeholder="7890" />
          <div className="sm:col-span-2">
            <MoteInput value={username} onChange={(e) => setUsername(e.target.value)} placeholder="用户名（可选）" />
          </div>
          <div className="sm:col-span-2">
            <MoteInput type="password" value={password} onChange={(e) => setPassword(e.target.value)} placeholder="密码（可选）" />
          </div>
          <div className="flex justify-end sm:col-span-2">
            <MoteButton size="sm" variant="primary" disabled={busy || !name.trim()} icon={<Plus size={12} />} onClick={() => void handleAdd()}>
              添加代理
            </MoteButton>
          </div>
        </div>

        {profiles.length === 0 ? (
          <div className="py-8 text-center" style={{ color: "var(--mote-text-tertiary)" }}>
            暂无代理档案
          </div>
        ) : (
          <div className="flex flex-col gap-2">
            {profiles.map((p) => (
              <div
                key={p.id}
                className="flex items-center justify-between gap-2 rounded-[12px] px-3.5 py-2.5"
                style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
              >
                <div className="min-w-0">
                  <div className="flex items-center gap-2">
                    <Shield size={13} />
                    <span className="font-semibold">{p.name}</span>
                    <span className="font-mono text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
                      {p.displayEndpoint}
                    </span>
                    {p.lastProbe && (
                      <MoteBadge tone={p.lastProbe.reachable ? "success" : "danger"}>
                        {p.lastProbe.reachable ? `${p.lastProbe.latencyMs}ms ${p.lastProbe.countryCode || ""}` : "不可达"}
                      </MoteBadge>
                    )}
                  </div>
                </div>
                <div className="flex items-center gap-1">
                  <MoteButton size="sm" variant="secondary" disabled={busy} icon={<Activity size={12} />} onClick={() => void handleProbe(p.id)}>
                    测速
                  </MoteButton>
                  <MoteButton size="sm" variant="ghost" disabled={busy} icon={<Trash2 size={12} />} onClick={() => void handleDelete(p.id)} />
                </div>
              </div>
            ))}
          </div>
        )}
      </div>
    </MoteDialogFrame>
  );
};

export const FingerprintVaultDialog: React.FC<{
  readonly open: boolean;
  readonly onClose: () => void;
}> = ({ open, onClose }) => {
  const env = useAppEnvironment();
  const [profiles, setProfiles] = useState<readonly DeviceFingerprintProfile[]>([]);
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);

  const load = async () => {
    try {
      const res = (await env.backend.call("ai.listFingerprintProfiles", {})) as unknown as DeviceFingerprintProfile[];
      setProfiles(res ?? []);
    } catch {
      setProfiles([]);
    }
  };

  useEffect(() => {
    if (open) void load();
  }, [open]);

  const handleGenerate = async () => {
    setBusy(true);
    try {
      await env.backend.call("ai.generateFingerprint", { name: name.trim() || undefined });
      setName("");
      await load();
      showMoteToast("已生成新设备指纹档案");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "生成失败");
    } finally {
      setBusy(false);
    }
  };

  const handleDelete = async (id: string) => {
    setBusy(true);
    try {
      await env.backend.call("ai.deleteFingerprint", { id });
      await load();
      showMoteToast("已删除设备指纹");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "删除失败");
    } finally {
      setBusy(false);
    }
  };

  return (
    <MoteDialogFrame
      open={open}
      onClose={onClose}
      title="设备指纹库"
      subtitle="为隔离多开实例与账号提供独立 MachineID / DevDeviceID / SQMID 身份档案"
      size="lg"
      testId="ai-fingerprint-vault-dialog"
    >
      <div className="flex flex-col gap-3.5 text-xs">
        <div className="flex items-center gap-2">
          <div className="flex-1">
            <MoteInput value={name} onChange={(e) => setName(e.target.value)} placeholder="指纹名称（可选，留空自动命名）" />
          </div>
          <MoteButton size="sm" variant="primary" disabled={busy} icon={<Wand2 size={12} />} onClick={() => void handleGenerate()}>
            随机生成指纹
          </MoteButton>
        </div>

        {profiles.length === 0 ? (
          <div className="py-8 text-center" style={{ color: "var(--mote-text-tertiary)" }}>
            暂无设备指纹档案
          </div>
        ) : (
          <div className="flex flex-col gap-2">
            {profiles.map((fp) => (
              <div
                key={fp.id}
                className="flex items-center justify-between gap-2 rounded-[12px] px-3.5 py-2.5"
                style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
              >
                <div className="min-w-0">
                  <div className="flex items-center gap-2">
                    <span className="font-semibold">{fp.name}</span>
                    <MoteBadge tone="neutral">{fp.source}</MoteBadge>
                  </div>
                  <div className="mt-0.5 truncate font-mono text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                    machineId: {fp.machineId.slice(0, 16)}... · devDeviceId: {fp.devDeviceId.slice(0, 12)}...
                  </div>
                </div>
                <MoteButton size="sm" variant="ghost" disabled={busy} icon={<Trash2 size={12} />} onClick={() => void handleDelete(fp.id)} />
              </div>
            ))}
          </div>
        )}
      </div>
    </MoteDialogFrame>
  );
};

export interface InstanceEditorDialogProps {
  readonly open: boolean;
  readonly snapshot?: PlatformSnapshot;
  readonly instanceId?: string;
  readonly onClose: () => void;
}

export const InstanceEditorDialog: React.FC<InstanceEditorDialogProps> = ({
  open,
  snapshot,
  instanceId,
  onClose,
}) => {
  const env = useAppEnvironment();
  const loadPlatform = useAIStore((s) => s.loadPlatform);
  const existing = snapshot?.instances.find((i) => i.id === instanceId);

  const [name, setName] = useState("");
  const [bindAccountId, setBindAccountId] = useState("");
  const [targetVariant, setTargetVariant] = useState("");
  const [proxyMode, setProxyMode] = useState<NonNullable<ProxyBindingConfig["mode"]>>("account");
  const [proxyProfileId, setProxyProfileId] = useState("");
  const [fingerprintId, setFingerprintId] = useState("");
  const [disableTelemetry, setDisableTelemetry] = useState(true);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (!open) return;
    setName(existing?.name ?? `${snapshot?.descriptor.shortName ?? "AI"} 实例 ${(snapshot?.instances.length ?? 0) + 1}`);
    setBindAccountId(existing?.bindAccountId ?? "");
    setTargetVariant(existing?.targetVariant ?? snapshot?.descriptor.partitions?.[0]?.key ?? "");
    setProxyMode(existing?.proxy?.mode ?? "account");
    setProxyProfileId(existing?.proxy?.profileId ?? "");
    setFingerprintId(existing?.fingerprintId ?? "");
    setDisableTelemetry(existing?.disableTelemetry ?? true);
  }, [open, existing, snapshot]);

  if (!snapshot) return null;

  const handleSave = async () => {
    if (!name.trim()) return;
    setSaving(true);
    try {
      await env.backend.call("ai.upsertInstance", {
        id: existing?.id || undefined,
        platform: snapshot.platform,
        name: name.trim(),
        bindAccountId: bindAccountId || undefined,
        targetVariant: targetVariant || undefined,
        fingerprintId: fingerprintId || undefined,
        fingerprintMode: fingerprintId ? "profile" : "auto",
        disableTelemetry,
        proxy: {
          mode: proxyMode,
          profileId: proxyMode === "profile" ? proxyProfileId : undefined,
        },
      });
      await loadPlatform(snapshot.platform);
      showMoteToast(existing ? "实例配置已更新" : "隔离实例已创建");
      onClose();
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "保存实例失败");
    } finally {
      setSaving(false);
    }
  };

  return (
    <MoteDialogFrame
      open={open}
      onClose={onClose}
      title={existing ? "编辑隔离多开实例" : `新建 ${snapshot.descriptor.displayName} 隔离实例`}
      size="md"
      testId="ai-instance-editor-dialog"
      footer={
        <>
          <MoteButton variant="secondary" onClick={onClose}>
            取消
          </MoteButton>
          <MoteButton variant="primary" disabled={saving || !name.trim()} onClick={() => void handleSave()}>
            {saving ? "保存中..." : "保存实例"}
          </MoteButton>
        </>
      }
    >
      <div className="flex flex-col gap-3.5 text-xs">
        <div className="flex flex-col gap-1.5">
          <label className="font-medium">实例名称</label>
          <MoteInput value={name} onChange={(e) => setName(e.target.value)} />
        </div>

        <div className="flex flex-col gap-1.5">
          <label className="font-medium">绑定账号</label>
          <MoteSelect
            value={bindAccountId}
            options={[
              { value: "", label: "不绑定（独立引导登录）" },
              ...snapshot.accounts.map((a) => ({ value: a.id, label: a.projection.title })),
            ]}
            onValueChange={setBindAccountId}
          />
        </div>

        {snapshot.descriptor.partitions && snapshot.descriptor.partitions.length > 0 && (
          <div className="flex flex-col gap-1.5">
            <label className="font-medium">目标渠道 / 变体</label>
            <MoteSelect
              value={targetVariant}
              options={snapshot.descriptor.partitions.map((p) => ({ value: p.key, label: p.label }))}
              onValueChange={setTargetVariant}
            />
          </div>
        )}

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div className="flex flex-col gap-1.5">
            <label className="font-medium">网络代理策略</label>
            <MoteSelect
              value={proxyMode}
              options={[
                { value: "account", label: "跟随绑定账号" },
                { value: "inherit", label: "继承系统代理" },
                { value: "direct", label: "强制直连" },
                { value: "profile", label: "指定代理档案" },
              ]}
              onValueChange={(v) => setProxyMode(v as NonNullable<ProxyBindingConfig["mode"]>)}
            />
          </div>
          {proxyMode === "profile" && (
            <div className="flex flex-col gap-1.5">
              <label className="font-medium">代理档案</label>
              <MoteSelect
                value={proxyProfileId}
                options={[
                  { value: "", label: "请选择代理..." },
                  ...snapshot.proxyProfiles.map((p) => ({ value: p.id, label: p.name })),
                ]}
                onValueChange={setProxyProfileId}
              />
            </div>
          )}
        </div>

        <div className="flex flex-col gap-1.5">
          <label className="font-medium">设备指纹档案</label>
          <MoteSelect
            value={fingerprintId}
            options={[
              { value: "", label: "自动为本实例分配独立指纹" },
              ...snapshot.fingerprintProfiles.map((f) => ({ value: f.id, label: f.name })),
            ]}
            onValueChange={setFingerprintId}
          />
        </div>

        <label className="flex items-center justify-between rounded-[10px] px-3 py-2" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
          <span>禁用遥测与崩溃上报</span>
          <MoteSwitch checked={disableTelemetry} onChange={setDisableTelemetry} ariaLabel="禁用遥测与崩溃上报" />
        </label>
      </div>
    </MoteDialogFrame>
  );
};
