import React, { useMemo, useState } from "react";
import {
  Activity,
  CheckCircle2,
  Edit3,
  Globe,
  Loader2,
  Plus,
  ShieldCheck,
  Square,
  Trash2,
  XCircle,
} from "lucide-react";
import { MoteBadge, MoteButton, MoteDialogFrame, MoteIconButton, MoteInput } from "@mote/core-design-system";
import {
  getAIPlatformPlugin,
  type ProxyBindingConfig,
  type ProxyProbeResult,
  type ProxyProfileView,
} from "@mote/ai-sdk";

export interface ProxyProfileInput {
  readonly id?: string;
  readonly name: string;
  readonly rawUrl?: string;
  readonly scheme?: string;
  readonly host?: string;
  readonly port?: number;
  readonly username?: string;
  readonly password?: string;
  readonly clearPassword?: boolean;
  readonly expectedCountry?: string;
  readonly bypassList?: string;
  readonly notes?: string;
}

export interface ProxyPoolDialogProps {
  readonly open: boolean;
  readonly platform: string;
  readonly proxyProfiles: readonly ProxyProfileView[];
  readonly platformDefaultProxy?: ProxyBindingConfig;
  readonly onClose: () => void;
  readonly onUpsertProxy: (input: ProxyProfileInput) => Promise<ProxyProfileView | null>;
  readonly onDeleteProxy: (id: string) => Promise<boolean>;
  readonly onProbeProxy: (id: string) => Promise<ProxyProbeResult | null>;
  readonly onProbeAllProxies: () => Promise<Record<string, ProxyProbeResult> | null>;
  readonly onCancelProbeAll?: () => void;
  readonly onSetPlatformDefaultProxy: (platform: string, proxy: ProxyBindingConfig) => Promise<boolean>;
}

const selectStyle: React.CSSProperties = {
  backgroundColor: "var(--mote-surface-subtle)",
  color: "var(--mote-text-primary)",
  border: "1px solid var(--mote-border)",
};

export const ProxyPoolDialog: React.FC<ProxyPoolDialogProps> = ({
  open,
  platform,
  proxyProfiles,
  platformDefaultProxy,
  onClose,
  onUpsertProxy,
  onDeleteProxy,
  onProbeProxy,
  onProbeAllProxies,
  onCancelProbeAll,
  onSetPlatformDefaultProxy,
}) => {
  const [editingId, setEditingId] = useState<string | undefined>(undefined);
  const [editingHasPwd, setEditingHasPwd] = useState(false);
  const [name, setName] = useState("");
  const [rawUrl, setRawUrl] = useState("");
  const [scheme, setScheme] = useState("socks5h");
  const [host, setHost] = useState("");
  const [port, setPort] = useState("1080");
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [clearPassword, setClearPassword] = useState(false);
  const [expectedCountry, setExpectedCountry] = useState("");
  const [bypassList, setBypassList] = useState("");
  const [notes, setNotes] = useState("");
  const [saving, setSaving] = useState(false);
  const [probingId, setProbingId] = useState<string | null>(null);
  const [probingAll, setProbingAll] = useState(false);

  const plugin = getAIPlatformPlugin(platform);
  const label = plugin?.displayName ?? platform;
  const accent = plugin?.brandColorLight ?? "var(--mote-accent)";

  const resetForm = () => {
    setEditingId(undefined);
    setEditingHasPwd(false);
    setName("");
    setRawUrl("");
    setScheme("socks5h");
    setHost("");
    setPort("1080");
    setUsername("");
    setPassword("");
    setClearPassword(false);
    setExpectedCountry("");
    setBypassList("");
    setNotes("");
  };

  const loadForEdit = (p: ProxyProfileView) => {
    setEditingId(p.id);
    setEditingHasPwd(p.hasPassword);
    setName(p.name);
    setRawUrl("");
    setScheme(p.scheme || "socks5h");
    setHost(p.host);
    setPort(String(p.port || 1080));
    setUsername(p.username ?? "");
    setPassword("");
    setClearPassword(false);
    setExpectedCountry(p.expectedCountry ?? "");
    setBypassList(p.bypassList ?? "");
    setNotes(p.notes ?? "");
  };

  const tryParseRawUrl = (val: string) => {
    setRawUrl(val);
    const trimmed = val.trim();
    if (!trimmed.includes("://")) return;
    try {
      const u = new URL(trimmed);
      const sc = u.protocol.replace(":", "").toLowerCase();
      if (["http", "https", "socks5", "socks5h"].includes(sc)) setScheme(sc);
      if (u.hostname) setHost(u.hostname);
      if (u.port) setPort(u.port);
      if (u.username) setUsername(decodeURIComponent(u.username));
      if (u.password) {
        setPassword(decodeURIComponent(u.password));
        setClearPassword(false);
      }
    } catch {
      // 允许用户输入中途不完整的 URL
    }
  };

  const handleSave = async () => {
    if (!name.trim()) return;
    if (!rawUrl.trim() && !host.trim()) return;
    setSaving(true);
    try {
      const saved = await onUpsertProxy({
        id: editingId,
        name: name.trim(),
        rawUrl: rawUrl.trim() || undefined,
        scheme,
        host: host.trim(),
        port: Number.parseInt(port, 10) || undefined,
        username: username.trim(),
        password: password || undefined,
        clearPassword,
        expectedCountry: expectedCountry.trim().toUpperCase(),
        bypassList: bypassList.trim(),
        notes: notes.trim(),
      });
      if (saved) resetForm();
    } finally {
      setSaving(false);
    }
  };

  const currentDefaultVal = useMemo(() => {
    if (!platformDefaultProxy?.mode || platformDefaultProxy.mode === "inherit") return "inherit";
    if (platformDefaultProxy.mode === "direct") return "direct";
    if (platformDefaultProxy.mode === "profile" && platformDefaultProxy.profileId) {
      return `profile:${platformDefaultProxy.profileId}`;
    }
    return "inherit";
  }, [platformDefaultProxy]);

  const handleChangePlatformDefault = async (val: string) => {
    if (val === "inherit") {
      await onSetPlatformDefaultProxy(platform, { mode: "inherit" });
    } else if (val === "direct") {
      await onSetPlatformDefaultProxy(platform, { mode: "direct" });
    } else if (val.startsWith("profile:")) {
      await onSetPlatformDefaultProxy(platform, { mode: "profile", profileId: val.slice("profile:".length) });
    }
  };

  return (
    <MoteDialogFrame
      open={open}
      onClose={onClose}
      title="加密代理池管理"
      size="lg"
      fixedHeight="580px"
      footer={
        <>
          <MoteButton
            variant="secondary"
            size="sm"
            disabled={!probingAll && proxyProfiles.length === 0}
            icon={probingAll ? <Square size={11} fill="currentColor" strokeWidth={0} /> : <Activity size={12} />}
            onClick={async () => {
              if (probingAll) {
                onCancelProbeAll?.();
                return;
              }
              setProbingAll(true);
              try {
                await onProbeAllProxies();
              } finally {
                setProbingAll(false);
              }
            }}
          >
            {probingAll ? "终止检测" : "全部实测出口 IP"}
          </MoteButton>
          <MoteButton variant="primary" size="sm" onClick={onClose}>
            完成
          </MoteButton>
        </>
      }
    >
      <div className="flex h-full flex-col gap-3">
        <div
          className="flex flex-wrap items-center justify-between gap-2 rounded-[10px] px-3 py-2"
          style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
        >
          <div className="flex items-center gap-1.5 text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
            <Globe size={13} style={{ color: accent }} />
            <span className="font-medium" style={{ color: "var(--mote-text-primary)" }}>
              {label} 平台默认代理
            </span>
            <span>（未单独指定代理的账号与实例将自动继承此节点）</span>
          </div>
          <select
            aria-label={`${label} 平台默认代理`}
            value={currentDefaultVal}
            onChange={(e) => void handleChangePlatformDefault(e.target.value)}
            className="mote-focus-ring h-7 rounded-[7px] px-2 text-[11px] outline-none"
            style={selectStyle}
          >
            <option value="inherit">继承本机系统代理</option>
            <option value="direct">强制直连（剥离宿主代理）</option>
            {proxyProfiles.map((p) => (
              <option key={p.id} value={`profile:${p.id}`}>
                {p.name} ({p.displayEndpoint})
              </option>
            ))}
          </select>
        </div>

        <div className="grid min-h-0 flex-1 grid-cols-1 gap-3 md:grid-cols-12">
          <div className="flex min-h-0 flex-col gap-2 overflow-y-auto pr-1 md:col-span-7">
            {proxyProfiles.length === 0 ? (
              <div
                className="flex flex-1 flex-col items-center justify-center gap-1.5 rounded-[12px] p-6 text-center"
                style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px dashed var(--mote-border-strong)" }}
              >
                <div className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                  代理池暂无节点
                </div>
                <p className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                  在右侧粘贴代理 URI 或手工填入地址，即可为不同账号与多开实例绑定独立固定出口 IP。
                </p>
              </div>
            ) : (
              proxyProfiles.map((p) => {
                const probe = p.lastProbe;
                const isEditing = editingId === p.id;
                const probing = probingId === p.id;
                return (
                  <div
                    key={p.id}
                    data-testid={`proxy-profile-item-${p.id}`}
                    className="flex flex-col gap-1.5 rounded-[11px] p-2.5"
                    style={{
                      backgroundColor: "var(--mote-surface)",
                      border: isEditing ? "1.5px solid var(--mote-accent)" : "1px solid var(--mote-border)",
                    }}
                  >
                    <div className="flex items-start justify-between gap-2">
                      <div className="min-w-0">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <span className="truncate text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                            {p.name}
                          </span>
                          <MoteBadge tone="accent">{p.scheme.toUpperCase()}</MoteBadge>
                          {p.expectedCountry && <MoteBadge tone="neutral">预期 {p.expectedCountry}</MoteBadge>}
                          {p.hasPassword && <MoteBadge tone="purple">已加密鉴权</MoteBadge>}
                        </div>
                        <div className="mt-0.5 truncate font-mono text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                          {p.displayEndpoint}
                        </div>
                      </div>
                      <div className="flex shrink-0 items-center gap-1">
                        <MoteIconButton
                          size="sm"
                          title="测试连通性与出口 IP"
                          aria-label={`测试代理 ${p.name}`}
                          disabled={probing}
                          onClick={async () => {
                            setProbingId(p.id);
                            try {
                              await onProbeProxy(p.id);
                            } finally {
                              setProbingId(null);
                            }
                          }}
                        >
                          {probing ? <Loader2 size={12} className="animate-spin" /> : <Activity size={12} />}
                        </MoteIconButton>
                        <MoteIconButton size="sm" title="编辑代理节点" aria-label={`编辑代理 ${p.name}`} onClick={() => loadForEdit(p)}>
                          <Edit3 size={12} />
                        </MoteIconButton>
                        <MoteIconButton
                          size="sm"
                          variant="danger"
                          title="删除代理节点"
                          aria-label={`删除代理 ${p.name}`}
                          onClick={() => void onDeleteProxy(p.id)}
                        >
                          <Trash2 size={12} />
                        </MoteIconButton>
                      </div>
                    </div>

                    {probe && (
                      <div className="flex flex-wrap items-center gap-1.5 text-[10px]">
                        {probe.reachable ? (
                          <>
                            <MoteBadge tone={probe.countryMatched ? "success" : "warning"}>
                              <CheckCircle2 size={10} className="mr-0.5 inline" />
                              {probe.exitIp} {probe.countryCode ? `· ${probe.countryCode}` : ""} ({probe.latencyMs}ms)
                            </MoteBadge>
                            {!probe.countryMatched && p.expectedCountry && (
                              <span style={{ color: "var(--mote-warning)" }}>
                                与预期国家 {p.expectedCountry} 不符
                              </span>
                            )}
                            {probe.isp && (
                              <span className="truncate" style={{ color: "var(--mote-text-tertiary)" }}>
                                {probe.isp}
                              </span>
                            )}
                          </>
                        ) : (
                          <MoteBadge tone="danger">
                            <XCircle size={10} className="mr-0.5 inline" />
                            不可达：{probe.error || "连接失败"}
                          </MoteBadge>
                        )}
                      </div>
                    )}
                  </div>
                );
              })
            )}
          </div>

          <div
            className="flex flex-col gap-2 overflow-y-auto rounded-[12px] p-3 md:col-span-5"
            style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
          >
            <div className="flex items-center justify-between">
              <span className="text-xs font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                {editingId ? "编辑代理节点" : "新增代理节点"}
              </span>
              {editingId && (
                <button
                  type="button"
                  onClick={resetForm}
                  className="cursor-pointer text-[11px] hover:underline"
                  style={{ color: "var(--mote-accent)" }}
                >
                  切回新建
                </button>
              )}
            </div>

            <div>
              <label className="mb-1 block text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>节点名称</label>
              <MoteInput value={name} onChange={(e) => setName(e.target.value)} placeholder="如：US 静态家宽 #1" />
            </div>

            <div>
              <label className="mb-1 block text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>整串 URI 快速粘贴（可选）</label>
              <MoteInput
                value={rawUrl}
                onChange={(e) => tryParseRawUrl(e.target.value)}
                placeholder="socks5h://user:pass@1.2.3.4:1080"
              />
            </div>

            <div className="grid grid-cols-12 gap-1.5">
              <div className="col-span-4">
                <label className="mb-1 block text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>协议</label>
                <select
                  aria-label="代理协议"
                  value={scheme}
                  onChange={(e) => setScheme(e.target.value)}
                  className="mote-focus-ring h-8 w-full rounded-[8px] px-2 text-xs outline-none"
                  style={selectStyle}
                >
                  <option value="socks5h">socks5h</option>
                  <option value="socks5">socks5</option>
                  <option value="http">http</option>
                  <option value="https">https</option>
                </select>
              </div>
              <div className="col-span-5">
                <label className="mb-1 block text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>主机 / IP</label>
                <MoteInput value={host} onChange={(e) => setHost(e.target.value)} placeholder="127.0.0.1" />
              </div>
              <div className="col-span-3">
                <label className="mb-1 block text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>端口</label>
                <MoteInput value={port} onChange={(e) => setPort(e.target.value)} placeholder="1080" />
              </div>
            </div>

            <div className="grid grid-cols-2 gap-1.5">
              <div>
                <label className="mb-1 block text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>用户名（可选）</label>
                <MoteInput value={username} onChange={(e) => setUsername(e.target.value)} placeholder="留空无鉴权" />
              </div>
              <div>
                <label className="mb-1 block text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
                  密码{editingId && editingHasPwd ? "（留空保持）" : "（可选）"}
                </label>
                <MoteInput
                  type="password"
                  value={password}
                  onChange={(e) => {
                    setPassword(e.target.value);
                    if (e.target.value) setClearPassword(false);
                  }}
                  placeholder={editingId && editingHasPwd ? "••••••••" : "加密存储"}
                />
              </div>
            </div>

            {editingId && editingHasPwd && (
              <label className="flex items-center gap-1.5 text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
                <input type="checkbox" checked={clearPassword} onChange={(e) => setClearPassword(e.target.checked)} />
                清除已保存的代理密码
              </label>
            )}

            <div className="grid grid-cols-2 gap-1.5">
              <div>
                <label className="mb-1 block text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>预期出口国家码</label>
                <MoteInput
                  value={expectedCountry}
                  onChange={(e) => setExpectedCountry(e.target.value.toUpperCase())}
                  placeholder="如 US / JP / SG"
                  maxLength={2}
                />
              </div>
              <div>
                <label className="mb-1 block text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>备注</label>
                <MoteInput value={notes} onChange={(e) => setNotes(e.target.value)} placeholder="静态独享/有效期" />
              </div>
            </div>

            <div>
              <label className="mb-1 block text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>绕过列表 NO_PROXY（可选）</label>
              <MoteInput
                value={bypassList}
                onChange={(e) => setBypassList(e.target.value)}
                placeholder="localhost,127.0.0.1,::1,.local"
              />
            </div>

            <div className="mt-auto flex items-center justify-between gap-2 pt-2">
              <span className="flex items-center gap-1 text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                <ShieldCheck size={12} /> 密文落盘 · 零明文参数
              </span>
              <MoteButton
                size="sm"
                variant="primary"
                disabled={saving || !name.trim() || (!rawUrl.trim() && !host.trim())}
                icon={editingId ? undefined : <Plus size={12} />}
                data-testid="proxy-save-btn"
                onClick={() => void handleSave()}
              >
                {editingId ? "保存修改" : "添加到代理池"}
              </MoteButton>
            </div>
          </div>
        </div>
      </div>
    </MoteDialogFrame>
  );
};
