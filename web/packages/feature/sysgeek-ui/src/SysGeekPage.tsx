import React, { useCallback, useEffect, useMemo, useState } from "react";
import {
  AlertTriangle,
  Code2,
  FolderLock,
  Globe,
  Network,
  Plus,
  RefreshCw,
  Save,
  ShieldAlert,
  Terminal,
  Trash2,
} from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import {
  MoteBadge,
  MoteButton,
  MoteCard,
  MoteConfirmDialog,
  MoteInput,
  showMoteToast,
} from "@mote/core-design-system";
import { DevToolkitTab } from "./DevToolkitTab";
import { FilesAndLanTab } from "./FilesAndLanTab";

type SysTab = "ports" | "hosts" | "env" | "files" | "devtools";

interface PortEntry {
  protocol: string;
  localAddr: string;
  port: number;
  state: string;
  pid: number;
  processName: string;
}

interface HostsProfile {
  id: string;
  name: string;
  content: string;
  enabled: boolean;
  updatedAt: number;
}

interface HostsSnapshot {
  systemPath: string;
  systemContent: string;
  profiles: HostsProfile[];
}

interface EnvSnapshot {
  pathEntries: Array<{ path: string; exists: boolean }>;
  variables: Array<{ key: string; value: string }>;
  deadCount: number;
}

export const SysGeekPage: React.FC = () => {
  const env = useAppEnvironment();
  const [tab, setTab] = useState<SysTab>("ports");

  // Ports state
  const [ports, setPorts] = useState<PortEntry[]>([]);
  const [portsLoading, setPortsLoading] = useState(false);
  const [portQuery, setPortQuery] = useState("");
  const [protoFilter, setProtoFilter] = useState<"ALL" | "TCP" | "UDP">("ALL");
  const [killTarget, setKillTarget] = useState<PortEntry | null>(null);

  // Hosts state
  const [hostsSnap, setHostsSnap] = useState<HostsSnapshot | null>(null);
  const [hostsEditor, setHostsEditor] = useState("");
  const [newProfileName, setNewProfileName] = useState("");
  const [hostsBusy, setHostsBusy] = useState(false);

  // Env / PATH state
  const [envSnap, setEnvSnap] = useState<EnvSnapshot | null>(null);
  const [envQuery, setEnvQuery] = useState("");
  const [envBusy, setEnvBusy] = useState(false);

  const loadPorts = useCallback(async () => {
    setPortsLoading(true);
    try {
      const res = await env.backend.call("sys.listPorts", {});
      setPorts((res.ports ?? []) as PortEntry[]);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : String(err));
    } finally {
      setPortsLoading(false);
    }
  }, [env]);

  const loadHosts = useCallback(async () => {
    try {
      const res = (await env.backend.call("sys.hostsSnapshot", {})) as unknown as HostsSnapshot;
      setHostsSnap(res);
      setHostsEditor(res.systemContent ?? "");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : String(err));
    }
  }, [env]);

  const loadEnv = useCallback(async () => {
    try {
      const res = (await env.backend.call("sys.inspectEnv", {})) as unknown as EnvSnapshot;
      setEnvSnap(res);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : String(err));
    }
  }, [env]);

  useEffect(() => {
    if (tab === "ports" && ports.length === 0) void loadPorts();
    if (tab === "hosts" && !hostsSnap) void loadHosts();
    if (tab === "env" && !envSnap) void loadEnv();
  }, [tab, ports.length, hostsSnap, envSnap, loadPorts, loadHosts, loadEnv]);

  const filteredPorts = useMemo(() => {
    const q = portQuery.trim().toLowerCase();
    return ports.filter((p) => {
      if (protoFilter !== "ALL" && p.protocol !== protoFilter) return false;
      if (!q) return true;
      return (
        String(p.port).includes(q) ||
        String(p.pid).includes(q) ||
        (p.processName || "").toLowerCase().includes(q) ||
        (p.localAddr || "").toLowerCase().includes(q)
      );
    });
  }, [ports, portQuery, protoFilter]);

  const confirmKillProcess = async () => {
    if (!killTarget) return;
    const target = killTarget;
    setKillTarget(null);
    try {
      await env.backend.call("sys.killProcess", { pid: target.pid });
      showMoteToast(`已终止进程 ${target.processName || "PID " + target.pid} (PID ${target.pid})`);
      void loadPorts();
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : String(err));
    }
  };

  const handleSaveProfile = async () => {
    const name = newProfileName.trim();
    if (!name) {
      showMoteToast("请先输入 Hosts 方案名称");
      return;
    }
    setHostsBusy(true);
    try {
      const res = (await env.backend.call("sys.upsertHostsProfile", {
        name,
        content: hostsEditor,
        enabled: true,
      })) as unknown as HostsSnapshot;
      setHostsSnap(res);
      setNewProfileName("");
      showMoteToast(`已保存 Hosts 方案：${name}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : String(err));
    } finally {
      setHostsBusy(false);
    }
  };

  const handleApplyHosts = async () => {
    setHostsBusy(true);
    try {
      const res = await env.backend.call("sys.applyHosts", { content: hostsEditor });
      showMoteToast(res.message || "已写入系统 Hosts");
      void loadHosts();
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : String(err));
    } finally {
      setHostsBusy(false);
    }
  };

  const handleCleanDeadPaths = async () => {
    if (!envSnap) return;
    const alive = envSnap.pathEntries.filter((e) => e.exists).map((e) => e.path);
    if (alive.length === envSnap.pathEntries.length) {
      showMoteToast("当前 PATH 无死链目录，状态健康");
      return;
    }
    setEnvBusy(true);
    try {
      const res = await env.backend.call("sys.saveUserPath", { entries: alive });
      showMoteToast(`已清理死链并留存快照：${res.backupPath}`);
      void loadEnv();
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : String(err));
    } finally {
      setEnvBusy(false);
    }
  };

  const filteredEnvVars = useMemo(() => {
    const list = envSnap?.variables ?? [];
    const q = envQuery.trim().toLowerCase();
    if (!q) return list;
    return list.filter((v) => v.key.toLowerCase().includes(q) || v.value.toLowerCase().includes(q));
  }, [envSnap, envQuery]);

  return (
    <div className="mx-auto flex w-full max-w-[1240px] flex-col gap-5 p-6">
      <div>
        <h1 className="text-[18px] font-bold tracking-tight" style={{ color: "var(--mote-text-primary)" }}>
          系统与极客安全套件
        </h1>
        <p className="mt-0.5 text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
          端口进程透视、Hosts 方案按需提权秒切、PATH 死链诊断、age 流式加密、局域网扫码快传与离线极客工具箱
        </p>
      </div>

      {/* 顶部主标签栏 */}
      <div
        className="flex flex-wrap items-center gap-1 rounded-[10px] p-1 w-fit"
        style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
      >
        {(
          [
            { id: "ports", label: "端口透视", icon: <Network size={14} /> },
            { id: "hosts", label: "Hosts 秒切", icon: <Globe size={14} /> },
            { id: "env", label: "PATH 与环境变量", icon: <Terminal size={14} /> },
            { id: "files", label: "加密 · 重命名 · 快传", icon: <FolderLock size={14} /> },
            { id: "devtools", label: "离线极客工具", icon: <Code2 size={14} /> },
          ] as const
        ).map((item) => {
          const active = tab === item.id;
          return (
            <button
              key={item.id}
              type="button"
              data-testid={`sys-tab-${item.id}`}
              onClick={() => setTab(item.id)}
              className="inline-flex h-8 items-center gap-1.5 rounded-[7px] px-3 text-xs font-medium cursor-pointer transition-all"
              style={{
                backgroundColor: active ? "var(--mote-surface)" : "transparent",
                color: active ? "var(--mote-text-primary)" : "var(--mote-text-secondary)",
                boxShadow: active ? "0 1px 2px rgba(15, 23, 42, 0.08)" : "none",
              }}
            >
              {item.icon}
              <span>{item.label}</span>
            </button>
          );
        })}
      </div>

      {/* Tab 1: 实时端口透视 & 进程终止 */}
      {tab === "ports" && (
        <MoteCard className="flex flex-col gap-3 p-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex flex-wrap items-center gap-2">
              <div className="w-64">
                <MoteInput
                  value={portQuery}
                  onChange={(e) => setPortQuery(e.target.value)}
                  placeholder="搜索端口号、进程名或 PID..."
                />
              </div>
              {(["ALL", "TCP", "UDP"] as const).map((p) => (
                <button
                  key={p}
                  type="button"
                  onClick={() => setProtoFilter(p)}
                  className="h-8 rounded-[7px] px-2.5 text-xs font-medium cursor-pointer"
                  style={{
                    backgroundColor: protoFilter === p ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                    color: protoFilter === p ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                  }}
                >
                  {p === "ALL" ? "全部协议" : p}
                </button>
              ))}
            </div>
            <div className="flex items-center gap-2">
              <MoteBadge tone="neutral">监听中 {filteredPorts.length} 项</MoteBadge>
              <MoteButton size="sm" variant="secondary" disabled={portsLoading} onClick={() => void loadPorts()}>
                <RefreshCw size={13} className={portsLoading ? "animate-spin" : ""} />
                刷新端口
              </MoteButton>
            </div>
          </div>

          <div className="max-h-[460px] overflow-y-auto rounded-[8px]" style={{ border: "1px solid var(--mote-border)" }}>
            <table className="w-full text-left text-xs">
              <thead style={{ backgroundColor: "var(--mote-surface-subtle)", borderBottom: "1px solid var(--mote-border)" }}>
                <tr>
                  <th className="px-3 py-2">协议</th>
                  <th className="px-3 py-2">端口</th>
                  <th className="px-3 py-2">本地监听地址</th>
                  <th className="px-3 py-2">进程名</th>
                  <th className="px-3 py-2">PID</th>
                  <th className="px-3 py-2 text-right">操作</th>
                </tr>
              </thead>
              <tbody>
                {filteredPorts.slice(0, 150).map((entry, idx) => (
                  <tr key={`${entry.protocol}-${entry.localAddr}-${entry.pid}-${idx}`} style={{ borderBottom: "1px solid var(--mote-border)" }}>
                    <td className="px-3 py-2">
                      <MoteBadge tone={entry.protocol === "TCP" ? "accent" : "neutral"}>{entry.protocol}</MoteBadge>
                    </td>
                    <td className="px-3 py-2 font-mono font-semibold">{entry.port}</td>
                    <td className="px-3 py-2 font-mono" style={{ color: "var(--mote-text-secondary)" }}>{entry.localAddr}</td>
                    <td className="px-3 py-2 font-medium">{entry.processName || "-"}</td>
                    <td className="px-3 py-2 font-mono">{entry.pid}</td>
                    <td className="px-3 py-2 text-right">
                      {entry.pid > 4 && (
                        <button
                          type="button"
                          onClick={() => setKillTarget(entry)}
                          className="rounded px-2 py-0.5 text-[11px] font-medium cursor-pointer transition-colors hover:opacity-80"
                          style={{ backgroundColor: "var(--mote-danger-soft)", color: "var(--mote-danger)" }}
                        >
                          结束进程
                        </button>
                      )}
                    </td>
                  </tr>
                ))}
                {filteredPorts.length === 0 && (
                  <tr>
                    <td colSpan={6} className="px-4 py-8 text-center" style={{ color: "var(--mote-text-tertiary)" }}>
                      {portsLoading ? "正在扫描本机监听端口..." : "无匹配端口记录"}
                    </td>
                  </tr>
                )}
              </tbody>
            </table>
          </div>
        </MoteCard>
      )}

      {/* Tab 2: Hosts 方案管理 */}
      {tab === "hosts" && (
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-3">
          <MoteCard className="flex flex-col gap-3 p-4">
            <div className="text-xs font-semibold" style={{ color: "var(--mote-text-secondary)" }}>已保存 Hosts 方案</div>
            <div className="flex gap-2">
              <MoteInput value={newProfileName} onChange={(e) => setNewProfileName(e.target.value)} placeholder="新方案名称（如 生产/联调）" />
              <MoteButton variant="primary" size="sm" disabled={hostsBusy} onClick={() => void handleSaveProfile()}>
                <Plus size={13} /> 存为方案
              </MoteButton>
            </div>
            <div className="flex flex-col gap-1.5">
              {(hostsSnap?.profiles ?? []).map((prof) => (
                <div
                  key={prof.id}
                  className="flex items-center justify-between gap-2 rounded-[8px] px-3 py-2"
                  style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
                >
                  <button
                    type="button"
                    onClick={() => setHostsEditor(prof.content)}
                    className="min-w-0 flex-1 truncate text-left text-xs font-medium cursor-pointer"
                    style={{ color: "var(--mote-text-primary)" }}
                  >
                    {prof.name}
                  </button>
                  <button
                    type="button"
                    aria-label="删除方案"
                    onClick={async () => {
                      const next = (await env.backend.call("sys.deleteHostsProfile", { id: prof.id })) as unknown as HostsSnapshot;
                      setHostsSnap(next);
                      showMoteToast(`已删除方案 ${prof.name}`);
                    }}
                    className="cursor-pointer p-1 hover:opacity-75"
                    style={{ color: "var(--mote-text-tertiary)" }}
                  >
                    <Trash2 size={13} />
                  </button>
                </div>
              ))}
              {(hostsSnap?.profiles ?? []).length === 0 && (
                <div className="py-4 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
                  暂无自定义方案，可编辑右侧内容后点击「存为方案」
                </div>
              )}
            </div>
          </MoteCard>

          <MoteCard className="flex flex-col gap-3 p-4 lg:col-span-2">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="truncate font-mono text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
                系统路径：{hostsSnap?.systemPath || "加载中..."}
              </span>
              <MoteButton variant="primary" disabled={hostsBusy} onClick={() => void handleApplyHosts()}>
                <Save size={14} /> 写入系统 Hosts（自动备份 + 按需 UAC）
              </MoteButton>
            </div>
            <textarea
              value={hostsEditor}
              onChange={(e) => setHostsEditor(e.target.value)}
              rows={15}
              className="w-full rounded-[8px] p-3 font-mono text-xs outline-none"
              style={{ backgroundColor: "var(--mote-app-bg)", border: "1px solid var(--mote-border)", color: "var(--mote-text-primary)" }}
            />
          </MoteCard>
        </div>
      )}

      {/* Tab 3: PATH 死链检测 & 环境变量 */}
      {tab === "env" && (
        <div className="flex flex-col gap-4">
          <MoteCard className="flex flex-col gap-3 p-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <span className="text-sm font-semibold">本机 PATH 路径健康度</span>
                <MoteBadge tone={(envSnap?.deadCount ?? 0) > 0 ? "danger" : "success"}>
                  共 {envSnap?.pathEntries.length ?? 0} 条 · 死链 {envSnap?.deadCount ?? 0} 条
                </MoteBadge>
              </div>
              <div className="flex items-center gap-2">
                <MoteButton size="sm" variant="secondary" onClick={() => void loadEnv()}>
                  <RefreshCw size={13} /> 重新体检
                </MoteButton>
                {(envSnap?.deadCount ?? 0) > 0 && (
                  <MoteButton size="sm" variant="danger" disabled={envBusy} onClick={() => void handleCleanDeadPaths()}>
                    <ShieldAlert size={13} /> 剔除死链并备份保存用户 PATH
                  </MoteButton>
                )}
              </div>
            </div>
            <div className="max-h-56 overflow-y-auto flex flex-col gap-1.5">
              {(envSnap?.pathEntries ?? []).map((entry, i) => (
                <div
                  key={`${entry.path}-${i}`}
                  className="flex items-center justify-between gap-2 rounded-[7px] px-3 py-1.5 text-xs"
                  style={{
                    backgroundColor: entry.exists ? "var(--mote-surface-subtle)" : "var(--mote-danger-soft)",
                    border: "1px solid var(--mote-border)",
                  }}
                >
                  <span className="truncate font-mono">{entry.path}</span>
                  {entry.exists ? (
                    <MoteBadge tone="success">有效</MoteBadge>
                  ) : (
                    <MoteBadge tone="danger">
                      <span className="inline-flex items-center gap-1"><AlertTriangle size={11} /> 路径不存在</span>
                    </MoteBadge>
                  )}
                </div>
              ))}
            </div>
          </MoteCard>

          <MoteCard className="flex flex-col gap-3 p-4">
            <div className="flex items-center justify-between gap-2">
              <span className="text-sm font-semibold">系统环境变量 ({filteredEnvVars.length})</span>
              <div className="w-64">
                <MoteInput value={envQuery} onChange={(e) => setEnvQuery(e.target.value)} placeholder="筛选变量名或值..." />
              </div>
            </div>
            <div className="max-h-64 overflow-y-auto rounded-[8px]" style={{ border: "1px solid var(--mote-border)" }}>
              <table className="w-full text-left text-xs">
                <tbody>
                  {filteredEnvVars.slice(0, 100).map((item) => (
                    <tr key={item.key} style={{ borderBottom: "1px solid var(--mote-border)" }}>
                      <td className="w-56 px-3 py-1.5 font-mono font-semibold" style={{ color: "var(--mote-accent)" }}>{item.key}</td>
                      <td className="break-all px-3 py-1.5 font-mono" style={{ color: "var(--mote-text-secondary)" }}>{item.value}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </MoteCard>
        </div>
      )}

      {/* Tab 4: 加密 / 重命名 / 查重 / 局域网快传 */}
      {tab === "files" && <FilesAndLanTab />}

      {/* Tab 5: 本地离线极客开发工具 */}
      {tab === "devtools" && <DevToolkitTab />}

      {/* 结束进程二次确认弹窗 */}
      <MoteConfirmDialog
        open={killTarget !== null}
        danger
        title="确认终止本地进程？"
        description={
          killTarget
            ? `即将强制结束占用端口 ${killTarget.port} (${killTarget.protocol}) 的进程「${killTarget.processName || "未知"}」(PID ${killTarget.pid})，未保存的工作可能丢失。`
            : ""
        }
        confirmLabel="强制结束"
        onCancel={() => setKillTarget(null)}
        onConfirm={() => void confirmKillProcess()}
      />
    </div>
  );
};
