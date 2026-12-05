import React, { Suspense, lazy, useEffect, useState } from "react";
import {
  Archive,
  ArrowLeftRight,
  Braces,
  FolderLock,
  GitCompare,
  Globe,
  HardDrive,
  KeyRound,
  Network,
  Search,
  ShieldCheck,
  Terminal,
} from "lucide-react";
import { useAppEnvironment, useTraceState } from "@mote/app-desktop-ipc";
import { OperationTraceKeys } from "@mote/core-persistence";
import { MainRouteIds, useMoteNavigation } from "@mote/core-navigation";
import { MoteBadge, SplitWorkbenchLayout } from "@mote/core-design-system";
import { FilesAndLanTab } from "./FilesAndLanTab";
import { EnvVaultPanel, HostsPanel, PortsPanel } from "./PortsHostsEnvPanels";

const ArchiveStudio = lazy(() => import("./studios/ArchiveStudio").then((m) => ({ default: m.ArchiveStudio })));
const RipgrepSearchStudio = lazy(() =>
  import("./studios/RipgrepSearchStudio").then((m) => ({ default: m.RipgrepSearchStudio })),
);
const DiskCleanupStudio = lazy(() =>
  import("./studios/DiskCleanupStudio").then((m) => ({ default: m.DiskCleanupStudio })),
);
const JsonStudioPro = lazy(() => import("./dev/JsonStudioPro").then((m) => ({ default: m.JsonStudioPro })));
const FormatConvertStudio = lazy(() =>
  import("./dev/FormatConvertStudio").then((m) => ({ default: m.FormatConvertStudio })),
);
const JwtRegexCronStudio = lazy(() =>
  import("./dev/JwtRegexCronStudio").then((m) => ({ default: m.JwtRegexCronStudio })),
);
const CryptoIdentityStudio = lazy(() =>
  import("./dev/CryptoIdentityStudio").then((m) => ({ default: m.CryptoIdentityStudio })),
);
const DiffPipelineStudio = lazy(() =>
  import("./dev/DiffPipelineStudio").then((m) => ({ default: m.DiffPipelineStudio })),
);

type SysToolId =
  | "ports"
  | "hosts"
  | "env"
  | "archive"
  | "search"
  | "cleanup"
  | "files"
  | "dev-json"
  | "dev-convert"
  | "dev-jwt"
  | "dev-crypto"
  | "dev-diff";

const VALID_SYS_TOOLS = new Set<SysToolId>([
  "ports",
  "hosts",
  "env",
  "archive",
  "search",
  "cleanup",
  "files",
  "dev-json",
  "dev-convert",
  "dev-jwt",
  "dev-crypto",
  "dev-diff",
]);

const normalizeSysTool = (raw: string): SysToolId =>
  VALID_SYS_TOOLS.has(raw as SysToolId) ? (raw as SysToolId) : "ports";

const TOOL_GROUPS: readonly {
  readonly title: string;
  readonly items: readonly { id: SysToolId; label: string; icon: React.ReactNode }[];
}[] = [
  {
    title: "系统与磁盘引擎",
    items: [
      { id: "ports", label: "端口与进程透视", icon: <Network size={13} /> },
      { id: "hosts", label: "Hosts 组合方案", icon: <Globe size={13} /> },
      { id: "env", label: "双轨 PATH 环境", icon: <Terminal size={13} /> },
      { id: "archive", label: "7-Zip 安全归档", icon: <Archive size={13} /> },
      { id: "search", label: "Ripgrep 极速搜索", icon: <Search size={13} /> },
      { id: "cleanup", label: "磁盘清理/回收站", icon: <HardDrive size={13} /> },
      { id: "files", label: "快传/重命名/age", icon: <FolderLock size={13} /> },
    ],
  },
  {
    title: "CodeMirror 6 开发台",
    items: [
      { id: "dev-json", label: "JSON / Path / 类型", icon: <Braces size={13} /> },
      { id: "dev-convert", label: "YAML/TOML/XML/SQL", icon: <ArrowLeftRight size={13} /> },
      { id: "dev-jwt", label: "JWT / 正则 / Cron", icon: <KeyRound size={13} /> },
      { id: "dev-crypto", label: "国密 / Hash / TOTP", icon: <ShieldCheck size={13} /> },
      { id: "dev-diff", label: "代码 Diff / 管道", icon: <GitCompare size={13} /> },
    ],
  },
];

export const SysGeekPage: React.FC = () => {
  const env = useAppEnvironment();
  const nav = useMoteNavigation();

  const [tool, setTool] = useTraceState<SysToolId>(OperationTraceKeys.sysgeekActiveTool, normalizeSysTool);
  const [avail, setAvail] = useState({ sevenZipReady: false, ripgrepReady: false, czkawkaReady: false });
  const [relayedText, setRelayedText] = useState<string | undefined>(undefined);
  const [relayedArchivePath, setRelayedArchivePath] = useState<string | undefined>(undefined);
  const [jwtInitialSub, setJwtInitialSub] = useState<"jwt" | "regex" | "cron" | undefined>(undefined);

  useEffect(() => {
    void env.backend
      .call("sys.availability", {})
      .then((res) => setAvail(res))
      .catch(() => {});
  }, [env]);

  useEffect(() => {
    const relay = nav.consumeRelay(MainRouteIds.sysgeek);
    if (!relay) return;
    if (relay.textPayload) setRelayedText(relay.textPayload);
    if (relay.files[0]) setRelayedArchivePath(relay.files[0].path);

    const sub = relay.subTab ?? "";
    if (sub === "archive") setTool("archive");
    else if (sub === "hosts") setTool("hosts");
    else if (sub === "env") setTool("env");
    else if (sub.startsWith("files")) setTool("files");
    else if (sub === "devtools:json") setTool("dev-json");
    else if (sub === "devtools:jwt") {
      setJwtInitialSub("jwt");
      setTool("dev-jwt");
    } else if (sub === "devtools:cron" || sub === "devtools:time") {
      setJwtInitialSub("cron");
      setTool("dev-jwt");
    } else if (sub.startsWith("devtools")) {
      setTool("dev-json");
    }
  }, [nav, nav.pendingRelay]);

  return (
    <SplitWorkbenchLayout
      sidebarWidthClass="w-[205px]"
      header={
        <>
          <div className="flex items-center gap-2 text-xs font-semibold">
            <span>系统极客与专业开发工作台</span>
            <MoteBadge tone="accent">CodeMirror 6 + 原生引擎</MoteBadge>
          </div>
          <div className="flex flex-wrap items-center gap-1.5">
            {[
              { id: "7zz", label: "7-Zip", ready: avail.sevenZipReady },
              { id: "ripgrep", label: "Ripgrep", ready: avail.ripgrepReady },
              { id: "czkawka-cli", label: "Czkawka", ready: avail.czkawkaReady },
            ].map((eng) => (
              <button
                key={eng.id}
                type="button"
                onClick={() => nav.navigate(MainRouteIds.engines, { highlightEngineId: eng.id })}
                className="mote-focus-ring inline-flex h-6 items-center gap-1.5 rounded-full px-2.5 text-[11px] font-medium cursor-pointer transition-colors hover:bg-[var(--mote-surface-hover)]"
                style={{ backgroundColor: "var(--mote-surface-subtle)", color: "var(--mote-text-secondary)" }}
              >
                <span
                  className="h-1.5 w-1.5 rounded-full"
                  style={{ backgroundColor: eng.ready ? "var(--mote-success)" : "var(--mote-border-strong)" }}
                />
                <span>{eng.label}</span>
              </button>
            ))}
          </div>
        </>
      }
      sidebar={
        <div className="flex flex-col gap-3.5 p-2.5">
          {TOOL_GROUPS.map((g) => (
            <div key={g.title} className="flex flex-col gap-0.5">
              <span className="px-2.5 py-1 text-[10px] font-semibold uppercase tracking-wider" style={{ color: "var(--mote-text-tertiary)" }}>
                {g.title}
              </span>
              {g.items.map((item) => {
                const active = tool === item.id;
                return (
                  <button
                    key={item.id}
                    type="button"
                    data-testid={`sys-tool-${item.id}`}
                    onClick={() => setTool(item.id)}
                    className="mote-focus-ring flex h-8 items-center gap-2 rounded-[9px] px-2.5 text-xs font-medium cursor-pointer transition-colors"
                    style={{
                      backgroundColor: active ? "var(--mote-accent-soft)" : "transparent",
                      color: active ? "var(--mote-accent)" : "var(--mote-text-secondary)",
                    }}
                  >
                    <span className="shrink-0">{item.icon}</span>
                    <span className="truncate">{item.label}</span>
                  </button>
                );
              })}
            </div>
          ))}
        </div>
      }
    >
      <Suspense
        fallback={
          <div className="flex h-full items-center justify-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
            正在按需加载极客工作台模块...
          </div>
        }
      >
        {tool === "ports" && <PortsPanel />}
        {tool === "hosts" && <HostsPanel />}
        {tool === "env" && <EnvVaultPanel />}
        {tool === "archive" && <ArchiveStudio sevenZipReady={avail.sevenZipReady} initialPath={relayedArchivePath} />}
        {tool === "search" && <RipgrepSearchStudio ripgrepReady={avail.ripgrepReady} />}
        {tool === "cleanup" && <DiskCleanupStudio czkawkaReady={avail.czkawkaReady} />}
        {tool === "files" && (
          <div className="p-4">
            <FilesAndLanTab />
          </div>
        )}
        {tool === "dev-json" && <JsonStudioPro initialText={relayedText} />}
        {tool === "dev-convert" && <FormatConvertStudio />}
        {tool === "dev-jwt" && <JwtRegexCronStudio initialSub={jwtInitialSub} initialText={relayedText} />}
        {tool === "dev-crypto" && <CryptoIdentityStudio />}
        {tool === "dev-diff" && <DiffPipelineStudio />}
      </Suspense>
    </SplitWorkbenchLayout>
  );
};
