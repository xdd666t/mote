import React, { useState } from "react";
import {
  CheckCircle2,
  History,
  PlugZap,
  Plus,
  RefreshCw,
  RotateCcw,
  Trash2,
} from "lucide-react";
import { formatBytes, formatTimeShort } from "@mote/core-foundation";
import type {
  CLIProfile,
  CLITargetStatus,
  ConfigSnapshotRecord,
  MCPServerSpec,
} from "@mote/domain";
import {
  MoteBadge,
  MoteButton,
  MoteCard,
  MoteDialogFrame,
  MoteInput,
  MoteSwitch,
} from "@mote/core-design-system";
import type { CLITargetId } from "./AIHubState";

export const CLISwitcherSection: React.FC<{
  readonly selectedCLI: CLITargetId;
  readonly cliTargets: readonly CLITargetStatus[];
  readonly profiles: readonly CLIProfile[];
  readonly mcpServers: readonly MCPServerSpec[];
  readonly snapshots: readonly ConfigSnapshotRecord[];
  readonly onSelectCLI: (target: CLITargetId) => void;
  readonly onConnectMoteProxy: (target: CLITargetId) => void;
  readonly onSaveProfile: (payload: Record<string, unknown>) => void;
  readonly onApplyProfile: (target: CLITargetId, profileId: string) => void;
  readonly onDeleteProfile: (id: string) => void;
  readonly onSaveMCP: (server: MCPServerSpec) => void;
  readonly onDeleteMCP: (id: string) => void;
  readonly onSyncMCP: (target: CLITargetId) => void;
  readonly onRestoreSnapshot: (snapshotId: string) => void;
}> = ({
  selectedCLI,
  cliTargets,
  profiles,
  mcpServers,
  snapshots,
  onSelectCLI,
  onConnectMoteProxy,
  onSaveProfile,
  onApplyProfile,
  onDeleteProfile,
  onSaveMCP,
  onDeleteMCP,
  onSyncMCP,
  onRestoreSnapshot,
}) => {
  const [profileModalOpen, setProfileModalOpen] = useState(false);
  const [profName, setProfName] = useState("");
  const [profBaseUrl, setProfBaseUrl] = useState("");
  const [profModel, setProfModel] = useState("");
  const [profKey, setProfKey] = useState("");

  const [mcpModalOpen, setMcpModalOpen] = useState(false);
  const [mcpName, setMcpName] = useState("");
  const [mcpCommand, setMcpCommand] = useState("npx");
  const [mcpArgsText, setMcpArgsText] = useState("-y @modelcontextprotocol/server-filesystem");

  const activeTarget = cliTargets.find((t) => t.target === selectedCLI) ?? cliTargets[0];
  const targetProfiles = profiles.filter((p) => p.target === selectedCLI);
  const targetSnapshots = snapshots.filter((s) => s.target === selectedCLI).slice(0, 8);

  return (
    <div className="flex flex-col gap-4">
      {/* 四个主流 AI 编程 CLI 探测卡片 */}
      <div
        className="grid gap-3"
        style={{ gridTemplateColumns: "repeat(auto-fill, minmax(220px, 1fr))" }}
      >
        {cliTargets.map((item) => {
          const selected = item.target === selectedCLI;
          return (
            <button
              key={item.target}
              type="button"
              onClick={() => onSelectCLI(item.target)}
              className="mote-focus-ring flex flex-col gap-2 rounded-[12px] p-3.5 text-left cursor-pointer transition-colors"
              style={{
                backgroundColor: "var(--mote-surface)",
                border: selected
                  ? "1px solid var(--mote-accent)"
                  : "1px solid var(--mote-border)",
                boxShadow: selected ? "inset 0 0 0 1px var(--mote-accent)" : "none",
              }}
            >
              <div className="flex items-center justify-between gap-2">
                <span className="text-[14px] font-semibold" style={{ color: "var(--mote-text-primary)" }}>
                  {item.displayName}
                </span>
                <MoteBadge tone={item.usingMoteProxy ? "success" : item.configExists ? "accent" : "neutral"} dot>
                  {item.usingMoteProxy ? "已接代理池" : item.configExists ? "已探测" : "未初始化"}
                </MoteBadge>
              </div>
              <div className="truncate font-mono text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                {item.currentBaseUrl || "默认官方端点"}
              </div>
              <div className="flex items-center justify-between text-[11px]" style={{ color: "var(--mote-text-secondary)" }}>
                <span className="truncate">{item.currentModel || "默认模型"}</span>
                <span className="shrink-0">MCP: {item.mcpCount}</span>
              </div>
            </button>
          );
        })}
      </div>

      {/* 选中工具的原子切换操作台 */}
      {activeTarget && (
        <MoteCard className="flex flex-col gap-4 p-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="min-w-0">
              <div className="flex items-center gap-2">
                <span className="text-[15px] font-semibold">{activeTarget.displayName} 配置管理</span>
                {activeTarget.usingMoteProxy && (
                  <MoteBadge tone="success">
                    <CheckCircle2 size={11} /> 正在使用 Mote 多账号代理
                  </MoteBadge>
                )}
              </div>
              <div className="mt-1 truncate font-mono text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                磁盘路径：{activeTarget.configPath}
              </div>
            </div>

            <div className="flex flex-wrap items-center gap-2">
              <MoteButton
                size="sm"
                variant="primary"
                icon={<PlugZap size={13} />}
                onClick={() => onConnectMoteProxy(activeTarget.target)}
              >
                一键接入 Mote 代理池
              </MoteButton>
              <MoteButton
                size="sm"
                variant="secondary"
                icon={<Plus size={13} />}
                onClick={() => {
                  setProfName("");
                  setProfBaseUrl("");
                  setProfModel("");
                  setProfKey("");
                  setProfileModalOpen(true);
                }}
              >
                新建直连方案
              </MoteButton>
            </div>
          </div>

          {/* 自定义保存方案列表 */}
          {targetProfiles.length > 0 && (
            <div className="grid gap-2 sm:grid-cols-2">
              {targetProfiles.map((prof) => {
                const isActive = activeTarget.activeProfileId === prof.id;
                return (
                  <div
                    key={prof.id}
                    className="flex items-center justify-between gap-2 rounded-[9px] px-3 py-2.5"
                    style={{
                      backgroundColor: "var(--mote-app-bg)",
                      border: isActive
                        ? "1px solid var(--mote-accent)"
                        : "1px solid var(--mote-border)",
                    }}
                  >
                    <div className="min-w-0">
                      <div className="flex items-center gap-1.5 text-[13px] font-medium">
                        <span className="truncate">{prof.name}</span>
                        {isActive && <MoteBadge tone="success">当前</MoteBadge>}
                      </div>
                      <div className="truncate font-mono text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                        {prof.baseUrl || "官方"} · {prof.model || "默认模型"}
                      </div>
                    </div>
                    <div className="flex items-center gap-1 shrink-0">
                      <MoteButton
                        size="sm"
                        variant={isActive ? "secondary" : "primary"}
                        onClick={() => onApplyProfile(activeTarget.target, prof.id)}
                      >
                        切换
                      </MoteButton>
                      <MoteButton
                        size="sm"
                        variant="danger"
                        icon={<Trash2 size={12} />}
                        onClick={() => onDeleteProfile(prof.id)}
                        aria-label="删除方案"
                      />
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </MoteCard>
      )}

      {/* 统一 MCP 注册表 + 历史快照安全回滚双栏 */}
      <div className="grid gap-4 lg:grid-cols-2">
        <MoteCard className="flex flex-col gap-3 p-4">
          <div className="flex items-center justify-between gap-2">
            <div>
              <div className="text-[14px] font-semibold">统一 MCP Servers 清单</div>
              <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                一次维护，一键同步至 Claude / Codex / Gemini / OpenCode
              </div>
            </div>
            <div className="flex items-center gap-1.5">
              <MoteButton
                size="sm"
                variant="secondary"
                icon={<RefreshCw size={12} />}
                onClick={() => onSyncMCP(selectedCLI)}
              >
                同步到 {selectedCLI}
              </MoteButton>
              <MoteButton
                size="sm"
                variant="primary"
                icon={<Plus size={12} />}
                onClick={() => {
                  setMcpName("");
                  setMcpCommand("npx");
                  setMcpArgsText("-y @modelcontextprotocol/server-filesystem");
                  setMcpModalOpen(true);
                }}
              >
                新增
              </MoteButton>
            </div>
          </div>

          {mcpServers.length === 0 ? (
            <div className="py-6 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
              尚未登记 MCP Server，点击右上角「新增」即可跨 CLI 统一同步
            </div>
          ) : (
            <div className="flex flex-col gap-2">
              {mcpServers.map((srv) => (
                <div
                  key={srv.id}
                  className="flex items-center justify-between gap-2 rounded-[8px] px-3 py-2"
                  style={{ backgroundColor: "var(--mote-app-bg)", border: "1px solid var(--mote-border)" }}
                >
                  <div className="min-w-0">
                    <div className="truncate text-[13px] font-medium">{srv.name}</div>
                    <div className="truncate font-mono text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                      {srv.command} {srv.args.join(" ")}
                    </div>
                  </div>
                  <div className="flex items-center gap-2 shrink-0">
                    <MoteSwitch
                      checked={srv.enabled}
                      ariaLabel={`启用 MCP ${srv.name}`}
                      onChange={(enabled) => onSaveMCP({ ...srv, enabled })}
                    />
                    <MoteButton
                      size="sm"
                      variant="danger"
                      icon={<Trash2 size={12} />}
                      onClick={() => onDeleteMCP(srv.id)}
                      aria-label="删除 MCP"
                    />
                  </div>
                </div>
              ))}
            </div>
          )}
        </MoteCard>

        <MoteCard className="flex flex-col gap-3 p-4">
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-1.5">
              <History size={15} style={{ color: "var(--mote-accent)" }} />
              <span className="text-[14px] font-semibold">自动备份快照（一键无损回滚）</span>
            </div>
            <MoteBadge tone="neutral">{targetSnapshots.length}</MoteBadge>
          </div>

          {targetSnapshots.length === 0 ? (
            <div className="py-6 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
              每次修改 {selectedCLI} 配置前将自动保存原文件快照，随时可无损还原
            </div>
          ) : (
            <div className="flex flex-col gap-2">
              {targetSnapshots.map((snap) => (
                <div
                  key={snap.id}
                  className="flex items-center justify-between gap-2 rounded-[8px] px-3 py-2"
                  style={{ backgroundColor: "var(--mote-app-bg)", border: "1px solid var(--mote-border)" }}
                >
                  <div className="min-w-0">
                    <div className="truncate text-xs font-medium">{snap.reason}</div>
                    <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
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
              ))}
            </div>
          )}
        </MoteCard>
      </div>

      {/* 新建直连配置方案弹窗 */}
      <MoteDialogFrame
        open={profileModalOpen}
        onClose={() => setProfileModalOpen(false)}
        title={`新建 ${selectedCLI} 配置方案`}
        size="sm"
        footer={
          <>
            <MoteButton variant="secondary" onClick={() => setProfileModalOpen(false)}>
              取消
            </MoteButton>
            <MoteButton
              variant="primary"
              disabled={!profName.trim()}
              onClick={() => {
                onSaveProfile({
                  target: selectedCLI,
                  name: profName.trim(),
                  mode: "direct",
                  baseUrl: profBaseUrl.trim(),
                  model: profModel.trim(),
                  apiKey: profKey.trim(),
                });
                setProfileModalOpen(false);
              }}
            >
              保存方案
            </MoteButton>
          </>
        }
      >
        <div className="flex flex-col gap-3 text-xs">
          <MoteInput value={profName} onChange={(e) => setProfName(e.target.value)} placeholder="方案名称（如 公司直连 / 中转站 A）" />
          <MoteInput value={profBaseUrl} onChange={(e) => setProfBaseUrl(e.target.value)} placeholder="Base URL（如 https://api.anthropic.com）" />
          <MoteInput value={profModel} onChange={(e) => setProfModel(e.target.value)} placeholder="默认模型（可选，如 claude-sonnet-4-5）" />
          <MoteInput type="password" value={profKey} onChange={(e) => setProfKey(e.target.value)} placeholder="API Key（本机 AES-256-GCM 加密存储）" />
        </div>
      </MoteDialogFrame>

      {/* 新增 MCP Server 弹窗 */}
      <MoteDialogFrame
        open={mcpModalOpen}
        onClose={() => setMcpModalOpen(false)}
        title="新增统一 MCP Server"
        size="sm"
        footer={
          <>
            <MoteButton variant="secondary" onClick={() => setMcpModalOpen(false)}>
              取消
            </MoteButton>
            <MoteButton
              variant="primary"
              disabled={!mcpName.trim() || !mcpCommand.trim()}
              onClick={() => {
                onSaveMCP({
                  id: "",
                  name: mcpName.trim(),
                  command: mcpCommand.trim(),
                  args: mcpArgsText.trim().split(/\s+/).filter(Boolean),
                  targets: ["claude", "codex", "gemini", "opencode"],
                  enabled: true,
                });
                setMcpModalOpen(false);
              }}
            >
              保存 MCP
            </MoteButton>
          </>
        }
      >
        <div className="flex flex-col gap-3 text-xs">
          <MoteInput value={mcpName} onChange={(e) => setMcpName(e.target.value)} placeholder="MCP 名称（如 filesystem / github / postgres）" />
          <MoteInput value={mcpCommand} onChange={(e) => setMcpCommand(e.target.value)} placeholder="启动命令（如 npx / uvx / node）" />
          <MoteInput value={mcpArgsText} onChange={(e) => setMcpArgsText(e.target.value)} placeholder="命令参数（空格分隔）" />
        </div>
      </MoteDialogFrame>
    </div>
  );
};
