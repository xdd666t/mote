import React, { useState } from "react";
import { createPortal } from "react-dom";
import { Activity, History, Plus, RefreshCw, RotateCcw, Server, Trash2, X } from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { formatBytes, formatTimeShort } from "@mote/core-foundation";
import type { ConfigSnapshotRecord, MCPServerSpec } from "@mote/domain";
import { MoteBadge, MoteButton, MoteInput, MoteSwitch, showMoteToast } from "@mote/core-design-system";
import type { SecondaryDrawerKind } from "./AIHubState";

export const SecondaryDrawers: React.FC<{
  readonly kind: SecondaryDrawerKind;
  readonly mcpServers: readonly MCPServerSpec[];
  readonly snapshots: readonly ConfigSnapshotRecord[];
  readonly onClose: () => void;
  readonly onSaveMCP: (srv: MCPServerSpec) => void;
  readonly onDeleteMCP: (id: string) => void;
  readonly onSyncMCP: (target: string) => void;
  readonly onRestoreSnapshot: (id: string) => void;
}> = ({
  kind,
  mcpServers,
  snapshots,
  onClose,
  onSaveMCP,
  onDeleteMCP,
  onSyncMCP,
  onRestoreSnapshot,
}) => {
  const env = useAppEnvironment();
  const [name, setName] = useState("");
  const [cmd, setCmd] = useState("npx");
  const [argsText, setArgsText] = useState("-y @modelcontextprotocol/server-filesystem");
  const [syncTarget, setSyncTarget] = useState("claude");
  const [healthMap, setHealthMap] = useState<Record<string, { ok: boolean; text: string }>>({});

  const testServer = async (srv: MCPServerSpec) => {
    try {
      const res = (await env.backend.call("aihub.testMCPServer", srv as unknown as Record<string, unknown>)) as {
        ok?: boolean;
        latencyMs?: number;
        serverInfo?: string;
        error?: string;
      };
      setHealthMap((prev) => ({
        ...prev,
        [srv.id]: {
          ok: Boolean(res.ok),
          text: res.ok ? `${res.serverInfo ?? "就绪"} (${res.latencyMs ?? 0}ms)` : (res.error ?? "检测失败"),
        },
      }));
      showMoteToast(res.ok ? `MCP ${srv.name} 可用 (${res.latencyMs ?? 0}ms)` : (res.error ?? "检测未通过"));
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "探活失败");
    }
  };

  if (kind === "none" || typeof document === "undefined") return null;

  return createPortal(
    <div
      role="dialog"
      aria-modal="true"
      className="mote-animate-fade fixed inset-0 z-[920] flex justify-end"
      style={{ backgroundColor: "rgba(14, 18, 27, 0.44)" }}
      onMouseDown={onClose}
    >
      <div
        className="mote-animate-drawer flex h-full w-full max-w-[460px] flex-col"
        style={{
          backgroundColor: "var(--mote-surface)",
          borderLeft: "1px solid var(--mote-border)",
          boxShadow: "var(--mote-shadow-float)",
        }}
        onMouseDown={(e) => e.stopPropagation()}
      >
        <div
          className="flex h-12 items-center justify-between px-5 shrink-0"
          style={{ borderBottom: "1px solid var(--mote-border)" }}
        >
          <div className="flex items-center gap-2 text-[14px] font-semibold">
            {kind === "mcp" ? <Server size={15} /> : <History size={15} />}
            <span>{kind === "mcp" ? "统一 MCP Servers 管理" : "配置切换自动备份快照"}</span>
          </div>
          <button
            type="button"
            aria-label="关闭抽屉"
            onClick={onClose}
            className="inline-flex h-8 w-8 items-center justify-center rounded-[8px] cursor-pointer hover:bg-[var(--mote-surface-subtle)]"
            style={{ color: "var(--mote-text-secondary)" }}
          >
            <X size={16} />
          </button>
        </div>

        <div className="flex-1 overflow-y-auto p-4">
          {kind === "mcp" ? (
            <div className="flex flex-col gap-4">
              <div
                className="flex flex-col gap-2.5 rounded-[10px] p-3.5"
                style={{ backgroundColor: "var(--mote-app-bg)", border: "1px solid var(--mote-border)" }}
              >
                <div className="text-xs font-semibold">添加跨工具 MCP 服务</div>
                <MoteInput value={name} onChange={(e) => setName(e.target.value)} placeholder="名称（如 filesystem / github）" />
                <div className="grid grid-cols-3 gap-2">
                  <MoteInput value={cmd} onChange={(e) => setCmd(e.target.value)} placeholder="npx" />
                  <div className="col-span-2">
                    <MoteInput value={argsText} onChange={(e) => setArgsText(e.target.value)} placeholder="启动参数（空格分隔）" />
                  </div>
                </div>
                <div className="flex justify-end">
                  <MoteButton
                    size="sm"
                    variant="primary"
                    icon={<Plus size={13} />}
                    disabled={!name.trim() || !cmd.trim()}
                    onClick={() => {
                      onSaveMCP({
                        id: "",
                        name: name.trim(),
                        command: cmd.trim(),
                        args: argsText.trim().split(/\s+/).filter(Boolean),
                        targets: ["claude", "codex", "gemini", "opencode"],
                        enabled: true,
                      });
                      setName("");
                    }}
                  >
                    登记 MCP
                  </MoteButton>
                </div>
              </div>

              <div className="flex items-center justify-between gap-2">
                <select
                  value={syncTarget}
                  onChange={(e) => setSyncTarget(e.target.value)}
                  className="h-8 rounded-[8px] px-2.5 text-xs"
                  style={{
                    backgroundColor: "var(--mote-app-bg)",
                    color: "var(--mote-text-primary)",
                    border: "1px solid var(--mote-border)",
                  }}
                >
                  <option value="claude">目标：Claude Code</option>
                  <option value="codex">目标：Codex CLI</option>
                  <option value="gemini">目标：Gemini CLI</option>
                  <option value="opencode">目标：OpenCode</option>
                </select>
                <MoteButton size="sm" variant="secondary" icon={<RefreshCw size={12} />} onClick={() => onSyncMCP(syncTarget)}>
                  同步启用项至磁盘
                </MoteButton>
              </div>

              <div className="flex flex-col gap-2">
                {mcpServers.length === 0 ? (
                  <div className="py-8 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
                    尚未登记 MCP Server
                  </div>
                ) : (
                  mcpServers.map((srv) => (
                    <div
                      key={srv.id}
                      className="flex items-center justify-between gap-2 rounded-[9px] px-3 py-2.5"
                      style={{ backgroundColor: "var(--mote-app-bg)", border: "1px solid var(--mote-border)" }}
                    >
                      <div className="min-w-0">
                        <div className="truncate text-[13px] font-medium">{srv.name}</div>
                        <div className="truncate font-mono text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                          {srv.command} {srv.args.join(" ")}
                        </div>
                        {healthMap[srv.id] && (
                          <div
                            className="mt-0.5 truncate text-[10px]"
                            style={{ color: healthMap[srv.id]!.ok ? "var(--mote-success)" : "var(--mote-danger)" }}
                          >
                            {healthMap[srv.id]!.text}
                          </div>
                        )}
                      </div>
                      <div className="flex items-center gap-1.5 shrink-0">
                        <MoteButton size="sm" variant="ghost" icon={<Activity size={12} />} onClick={() => void testServer(srv)}>
                          探活
                        </MoteButton>
                        <MoteSwitch
                          checked={srv.enabled}
                          ariaLabel={`启用 ${srv.name}`}
                          onChange={(enabled) => onSaveMCP({ ...srv, enabled })}
                        />
                        <MoteButton size="sm" variant="danger" icon={<Trash2 size={12} />} onClick={() => onDeleteMCP(srv.id)} />
                      </div>
                    </div>
                  ))
                )}
              </div>
            </div>
          ) : (
            <div className="flex flex-col gap-2">
              {snapshots.length === 0 ? (
                <div className="py-12 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
                  每次执行一键切号前将自动备份原磁盘配置，随时可一键无损还原
                </div>
              ) : (
                snapshots.map((snap) => (
                  <div
                    key={snap.id}
                    className="flex items-center justify-between gap-2 rounded-[9px] px-3 py-2.5"
                    style={{ backgroundColor: "var(--mote-app-bg)", border: "1px solid var(--mote-border)" }}
                  >
                    <div className="min-w-0">
                      <div className="flex items-center gap-1.5">
                        <MoteBadge tone="accent">{snap.target}</MoteBadge>
                        <span className="truncate text-xs font-medium">{snap.reason}</span>
                      </div>
                      <div className="mt-1 text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                        {formatTimeShort(snap.createdAt)} · {formatBytes(snap.byteSize)}
                      </div>
                    </div>
                    <MoteButton
                      size="sm"
                      variant="secondary"
                      icon={<RotateCcw size={12} />}
                      onClick={() => onRestoreSnapshot(snap.id)}
                    >
                      回滚
                    </MoteButton>
                  </div>
                ))
              )}
            </div>
          )}
        </div>
      </div>
    </div>,
    document.body,
  );
};
