import React from "react";
import { Copy, Terminal } from "lucide-react";
import { useAppEnvironment, useRpcQuery } from "@mote/app-desktop-ipc";
import {
  MoteBadge,
  MoteButton,
  MoteCard,
  showMoteToast,
} from "@mote/core-design-system";

const EMPTY_PARAMS = {} as const;
const DEFAULT_MCP_JSON = JSON.stringify(
  {
    mcpServers: {
      mote: {
        command: "mote-cli",
        args: ["mcp", "serve"],
      },
    },
  },
  null,
  2,
);

export const McpAutomationCard: React.FC = () => {
  const env = useAppEnvironment();
  const infoQuery = useRpcQuery("host.automationInfo", EMPTY_PARAMS, {
    staleTime: 30_000,
  });

  const data = infoQuery.data;
  const cliDetected = Boolean(data?.cliDetected);
  const cliPath = data?.cliPath || "mote-cli";
  const mcpConfigJson = data?.mcpConfigJson || DEFAULT_MCP_JSON;
  const doctorCommand = data?.doctorCommand || "mote-cli doctor --json";

  const copyText = async (text: string, label: string) => {
    try {
      await env.backend.call("host.writeClipboard", { text });
      showMoteToast(`已复制${label}`);
      return;
    } catch {
      try {
        await navigator.clipboard.writeText(text);
        showMoteToast(`已复制${label}`);
        return;
      } catch {
        showMoteToast(`复制${label}失败，请手动复制`);
      }
    }
  };

  return (
    <MoteCard className="flex flex-col gap-3 p-5" data-testid="settings-mcp-card">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <Terminal size={15} style={{ color: "var(--mote-accent)" }} />
          <span className="text-[14px] font-semibold">CLI 与本机 MCP 接入</span>
          <MoteBadge tone={cliDetected ? "success" : "neutral"} dot={cliDetected}>
            {cliDetected ? "mote-cli 已就绪" : "独立 CLI 工具"}
          </MoteBadge>
        </div>
        <div className="flex items-center gap-1.5">
          <MoteButton
            size="sm"
            variant="secondary"
            data-testid="settings-copy-doctor-btn"
            icon={<Copy size={12} />}
            onClick={() => void copyText(doctorCommand, " CLI 诊断命令")}
          >
            复制诊断命令
          </MoteButton>
          <MoteButton
            size="sm"
            variant="primary"
            data-testid="settings-copy-mcp-btn"
            icon={<Copy size={12} />}
            onClick={() => void copyText(mcpConfigJson, " MCP 配置 JSON")}
          >
            复制 MCP 配置
          </MoteButton>
        </div>
      </div>

      <div className="text-xs leading-5" style={{ color: "var(--mote-text-secondary)" }}>
        通过本机回环会话令牌提供零凭据账号查询、配额刷新与安全切号（stdio MCP 协议，支持{" "}
        <span className="font-mono">check_connection</span> /{" "}
        <span className="font-mono">list_platforms</span> /{" "}
        <span className="font-mono">list_accounts</span> /{" "}
        <span className="font-mono">get_quota</span> /{" "}
        <span className="font-mono">switch_account</span>）。
      </div>

      <div className="flex flex-wrap items-center gap-2 text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
        <span>命令路径：</span>
        <span className="truncate font-mono select-text" title={cliPath} style={{ color: "var(--mote-text-secondary)" }}>
          {cliPath}
        </span>
      </div>

      <pre
        data-testid="settings-mcp-config-json"
        className="max-h-44 overflow-auto select-text rounded-[10px] p-3 font-mono text-[11px] leading-5"
        style={{
          backgroundColor: "var(--mote-surface-subtle)",
          border: "1px solid var(--mote-border)",
          color: "var(--mote-text-primary)",
        }}
      >
        {mcpConfigJson}
      </pre>

      <div
        className="flex flex-col gap-2 rounded-[10px] p-3"
        style={{
          backgroundColor: "var(--mote-surface-subtle)",
          border: "1px solid var(--mote-border)",
        }}
      >
        <div className="text-[11px] font-semibold" style={{ color: "var(--mote-text-secondary)" }}>
          三端快速将 mote-cli 加入系统 PATH
        </div>
        {[
          {
            id: "win",
            label: "Windows (PowerShell)",
            cmd: `[Environment]::SetEnvironmentVariable("Path", $env:Path + ";${cliPath.replace(/\\[^\\]+$/, "")}", "User")`,
          },
          {
            id: "mac",
            label: "macOS (zsh)",
            cmd: `sudo ln -sf "/Applications/Mote.app/Contents/MacOS/mote-cli" /usr/local/bin/mote-cli`,
          },
          {
            id: "linux",
            label: "Linux (bash/zsh)",
            cmd: `sudo ln -sf "/opt/mote/mote-cli" /usr/local/bin/mote-cli`,
          },
        ].map((item) => (
          <div key={item.id} className="flex items-center justify-between gap-2 text-[11px]">
            <div className="min-w-0 flex-1">
              <span className="mr-1.5 font-medium" style={{ color: "var(--mote-text-secondary)" }}>
                {item.label}:
              </span>
              <code className="break-all font-mono text-[10px]" style={{ color: "var(--mote-text-tertiary)" }}>
                {item.cmd}
              </code>
            </div>
            <MoteButton
              size="sm"
              variant="ghost"
              data-testid={`settings-copy-path-${item.id}`}
              onClick={() => void copyText(item.cmd, ` ${item.label} PATH 命令`)}
            >
              <Copy size={11} />
              复制
            </MoteButton>
          </div>
        ))}
      </div>
    </MoteCard>
  );
};
