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
  MoteFilterPills,
  MoteIconButton,
  MoteInput,
  MoteSearchInput,
  MoteSegmentedTabs,
  MoteToolbar,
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

  const [ports, setPorts] = useState<PortEntry[]>([]);
  const [portsLoading, setPortsLoading] = useState(false);
  const [portQuery, setPortQuery] = useState("");
  const [protoFilter, setProtoFilter] = useState<"ALL" | "TCP" | "UDP">("ALL");
  const [killTarget, setKillTarget] = useState<PortEntry | null>(null);

  const [hostsSnap, setHostsSnap] = useState<HostsSnapshot | null>(null);
  const [hostsEditor, setHostsEditor] = useState("");
  const [newProfileName, setNewProfileName] = useState("");
  const [hostsBusy, setHostsBusy] = useState(false);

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
    <div className="mx-auto flex w-full max-w-[1280px] flex-col gap-3.5 p-5">
      {/* 单行极简顶栏 */}
      <MoteToolbar>
        <MoteSegmentedTabs
          variant="subtle"
          value={tab}
          onChange={setTab}
          items={[
            { id: "ports", label: "端口透视", icon: <Network size={13} />, testId: "sys-tab-ports" },
            { id: "hosts", label: "Hosts 秒切", icon: <Globe size={13} />, testId: "sys-tab-hosts" },
            { id: "env", label: "PATH 环境变量", icon: <Terminal size={13} />, testId: "sys-tab-env" },
            { id: "files", label: "快传与加密", icon: <FolderLock size={13} />, testId: "sys-tab-files" },
            { id: "devtools", label: "极客工具", icon: <Code2 size={13} />, testId: "sys-tab-devtools" },
          ]}
        />

        {tab === "ports" && (
          <div className="flex items-center gap-1.5 shrink-0">
            <MoteBadge tone="neutral">{filteredPorts.length} 项监听</MoteBadge>
            <MoteIconButton title="刷新本机端口" disabled={portsLoading} onClick={() => void loadPorts()}>
              <RefreshCw size={14} className={portsLoading ? "animate-spin" : ""} />
            </MoteIconButton>
          </div>
        )}
      </MoteToolbar>

      {/* Tab 1: 实时端口透视 */}
      {tab === "ports" && (
        <MoteCard className="flex flex-col gap-3 p-4">
          <div className="flex flex-wrap items-center justify-between gap-2.5">
            <div className="flex flex-wrap items-center gap-2">
              <MoteSearchInput
                value={portQuery}
                onChange={setPortQuery}
                placeholder="搜索端口、进程名或 PID..."
                className="w-[240px]"
              />
              <MoteFilterPills
                value={protoFilter}
                onChange={setProtoFilter}
                items={[
                  { id: "ALL", label: "全部" },
                  { id: "TCP", label: "TCP" },
                  { id: "UDP", label: "UDP" },
                ]}
              />
            </div>
          </div>

          <div className="max-h-[520px] overflow-y-auto rounded-[12px]" style={{ border: "1px solid var(--mote-border)" }}>
            <table className="w-full text-left text-xs">
              <thead
                className="sticky top-0 z-10"
                style={{
                  backgroundColor: "var(--mote-surface-subtle)",
                  borderBottom: "1px solid var(--mote-border)",
                  color: "var(--mote-text-tertiary)",
                }}
              >
                <tr>
                  <th className="px-3.5 py-2.5 font-medium">协议</th>
                  <th className="px-3 py-2.5 font-medium">端口</th>
                  <th className="px-3 py-2.5 font-medium">本地监听地址</th>
                  <th className="px-3 py-2.5 font-medium">进程名</th>
                  <th className="px-3 py-2.5 font-medium">PID</th>
                  <th className="px-3.5 py-2.5 text-right font-medium">操作</th>
                </tr>
              </thead>
              <tbody>
                {filteredPorts.slice(0, 150).map((entry, idx) => (
                  <tr
                    key={`${entry.protocol}-${entry.localAddr}-${entry.pid}-${idx}`}
                    className="transition-colors hover:bg-[var(--mote-surface-subtle)]"
                    style={{ borderBottom: "1px solid var(--mote-border)" }}
                  >
                    <td className="px-3.5 py-2">
                      <MoteBadge tone={entry.protocol === "TCP" ? "accent" : "neutral"}>{entry.protocol}</MoteBadge>
                    </td>
                    <td className="px-3 py-2 font-mono font-bold tabular-nums">{entry.port}</td>
                    <td className="px-3 py-2 font-mono" style={{ color: "var(--mote-text-secondary)" }}>
                      {entry.localAddr}
                    </td>
                    <td className="px-3 py-2 font-medium">{entry.processName || "-"}</td>
                    <td className="px-3 py-2 font-mono tabular-nums" style={{ color: "var(--mote-text-secondary)" }}>
                      {entry.pid}
                    </td>
                    <td className="px-3.5 py-2 text-right">
                      {entry.pid > 4 && (
                        <button
                          type="button"
                          onClick={() => setKillTarget(entry)}
                          className="rounded-[7px] px-2.5 py-1 text-[11px] font-semibold cursor-pointer transition-opacity hover:opacity-80"
                          style={{ backgroundColor: "var(--mote-danger-soft)", color: "var(--mote-danger)" }}
                        >
                          结束
                        </button>
                      )}
                    </td>
                  </tr>
                ))}
                {filteredPorts.length === 0 && (
                  <tr>
                    <td colSpan={6} className="px-4 py-10 text-center" style={{ color: "var(--mote-text-tertiary)" }}>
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
        <div className="grid grid-cols-1 gap-3.5 lg:grid-cols-12">
          <MoteCard className="flex flex-col gap-3 p-4 lg:col-span-4">
            <div className="text-[13px] font-semibold">Hosts 方案库</div>
            <div className="flex gap-2">
              <MoteInput
                value={newProfileName}
                onChange={(e) => setNewProfileName(e.target.value)}
                placeholder="新方案名（如 联调 / 生产）"
                className="h-8 text-xs"
              />
              <MoteButton variant="primary" size="sm" icon={<Plus size={13} />} disabled={hostsBusy} onClick={() => void handleSaveProfile()}>
                保存
              </MoteButton>
            </div>
            <div className="flex flex-col gap-1.5">
              {(hostsSnap?.profiles ?? []).map((prof) => (
                <div
                  key={prof.id}
                  className="flex items-center justify-between gap-2 rounded-[10px] px-3 py-2 transition-colors hover:bg-[var(--mote-surface-hover)]"
                  style={{ backgroundColor: "var(--mote-surface-subtle)" }}
                >
                  <button
                    type="button"
                    onClick={() => setHostsEditor(prof.content)}
                    className="min-w-0 flex-1 truncate text-left text-xs font-medium cursor-pointer"
                    style={{ color: "var(--mote-text-primary)" }}
                  >
                    {prof.name}
                  </button>
                  <MoteIconButton
                    size="sm"
                    variant="danger"
                    aria-label="删除方案"
                    onClick={async () => {
                      const next = (await env.backend.call("sys.deleteHostsProfile", { id: prof.id })) as unknown as HostsSnapshot;
                      setHostsSnap(next);
                      showMoteToast(`已删除方案 ${prof.name}`);
                    }}
                  >
                    <Trash2 size={12} />
                  </MoteIconButton>
                </div>
              ))}
              {(hostsSnap?.profiles ?? []).length === 0 && (
                <div className="py-8 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
                  编辑右侧内容后可存为可切换方案
                </div>
              )}
            </div>
          </MoteCard>

          <MoteCard className="flex flex-col gap-3 p-4 lg:col-span-8">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="truncate font-mono text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                {hostsSnap?.systemPath || "加载中..."}
              </span>
              <MoteButton variant="primary" size="sm" icon={<Save size={13} />} disabled={hostsBusy} onClick={() => void handleApplyHosts()}>
                写入系统 Hosts（自动备份）
              </MoteButton>
            </div>
            <textarea
              value={hostsEditor}
              onChange={(e) => setHostsEditor(e.target.value)}
              rows={17}
              className="mote-focus-ring w-full rounded-[11px] p-3.5 font-mono text-xs leading-6 outline-none"
              style={{
                backgroundColor: "var(--mote-surface-subtle)",
                border: "1px solid var(--mote-border)",
                color: "var(--mote-text-primary)",
              }}
            />
          </MoteCard>
        </div>
      )}

      {/* Tab 3: PATH 死链检测 & 环境变量 */}
      {tab === "env" && (
        <div className="flex flex-col gap-3.5">
          <MoteCard className="flex flex-col gap-3 p-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <span className="text-[13px] font-semibold">本机 PATH 路径健康度</span>
                <MoteBadge tone={(envSnap?.deadCount ?? 0) > 0 ? "danger" : "success"} dot>
                  {envSnap?.pathEntries.length ?? 0} 条 · 死链 {envSnap?.deadCount ?? 0}
                </MoteBadge>
              </div>
              <div className="flex items-center gap-2">
                <MoteIconButton title="重新检测" onClick={() => void loadEnv()}>
                  <RefreshCw size={13} />
                </MoteIconButton>
                {(envSnap?.deadCount ?? 0) > 0 && (
                  <MoteButton size="sm" variant="danger" icon={<ShieldAlert size={13} />} disabled={envBusy} onClick={() => void handleCleanDeadPaths()}>
                    剔除死链并备份
                  </MoteButton>
                )}
              </div>
            </div>
            <div className="flex max-h-56 flex-col gap-1.5 overflow-y-auto">
              {(envSnap?.pathEntries ?? []).map((entry, i) => (
                <div
                  key={`${entry.path}-${i}`}
                  className="flex items-center justify-between gap-2 rounded-[9px] px-3 py-1.5 text-xs"
                  style={{
                    backgroundColor: entry.exists ? "var(--mote-surface-subtle)" : "var(--mote-danger-soft)",
                  }}
                >
                  <span className="truncate font-mono">{entry.path}</span>
                  {entry.exists ? (
                    <MoteBadge tone="success">有效</MoteBadge>
                  ) : (
                    <MoteBadge tone="danger">
                      <span className="inline-flex items-center gap-1">
                        <AlertTriangle size={10} /> 不存在
                      </span>
                    </MoteBadge>
                  )}
                </div>
              ))}
            </div>
          </MoteCard>

          <MoteCard className="flex flex-col gap-3 p-4">
            <div className="flex items-center justify-between gap-2">
              <span className="text-[13px] font-semibold">系统环境变量 ({filteredEnvVars.length})</span>
              <MoteSearchInput value={envQuery} onChange={setEnvQuery} placeholder="筛选变量名或值..." className="w-60" />
            </div>
            <div className="max-h-72 overflow-y-auto rounded-[11px]" style={{ border: "1px solid var(--mote-border)" }}>
              <table className="w-full text-left text-xs">
                <tbody>
                  {filteredEnvVars.slice(0, 120).map((item) => (
                    <tr
                      key={item.key}
                      className="transition-colors hover:bg-[var(--mote-surface-subtle)]"
                      style={{ borderBottom: "1px solid var(--mote-border)" }}
                    >
                      <td className="w-56 px-3.5 py-2 font-mono font-semibold" style={{ color: "var(--mote-accent)" }}>
                        {item.key}
                      </td>
                      <td className="break-all px-3.5 py-2 font-mono" style={{ color: "var(--mote-text-secondary)" }}>
                        {item.value}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </MoteCard>
        </div>
      )}

      {tab === "files" && <FilesAndLanTab />}
      {tab === "devtools" && <DevToolkitTab />}

      <MoteConfirmDialog
        open={killTarget !== null}
        danger
        title="确认终止本地进程？"
        description={
          killTarget
            ? `即将强制结束占用端口 ${killTarget.port} (${killTarget.protocol}) 的进程「${killTarget.processName || "未知"}」(PID ${killTarget.pid})，未保存工作可能丢失。`
            : ""
        }
        confirmLabel="强制结束"
        onCancel={() => setKillTarget(null)}
        onConfirm={() => void confirmKillProcess()}
      />
    </div>
  );
};
