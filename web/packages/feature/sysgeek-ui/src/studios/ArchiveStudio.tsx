import React, { useState } from "react";
import { Archive, Cpu, FolderOpen, Lock, PackageOpen, PackagePlus } from "lucide-react";
import { useAppEnvironment, useTraceNumber, useTraceState } from "@mote/app-desktop-ipc";
import { OperationTraceKeys } from "@mote/core-persistence";
import { formatBytes } from "@mote/core-foundation";
import { MainRouteIds, useMoteNavigation } from "@mote/core-navigation";
import {
  MoteBadge,
  MoteButton,
  MoteInput,
  MoteSelect,
  showMoteToast,
} from "@mote/core-design-system";

interface ArchiveEntry {
  path: string;
  sizeBytes: number;
  packedBytes: number;
  isDir: boolean;
  modified: string;
  encrypted: boolean;
}

const normalizeArchiveFmt = (raw: string): "7z" | "zip" | "tar" =>
  raw === "zip" || raw === "tar" ? raw : "7z";

export const ArchiveStudio: React.FC<{ readonly sevenZipReady: boolean; readonly initialPath?: string }> = ({
  sevenZipReady,
  initialPath,
}) => {
  const env = useAppEnvironment();
  const nav = useMoteNavigation();

  const [archivePath, setArchivePath] = useState(initialPath ?? "");
  const [password, setPassword] = useState("");
  const [entries, setEntries] = useState<ArchiveEntry[]>([]);
  const [engineUsed, setEngineUsed] = useState("");
  const [totalSize, setTotalSize] = useState(0);

  const [createInputs, setCreateInputs] = useState<string[]>([]);
  const [createFmt, setCreateFmt] = useTraceState<"7z" | "zip" | "tar">(
    OperationTraceKeys.sysgeekArchiveFmt,
    normalizeArchiveFmt,
  );
  const [createPassword, setCreatePassword] = useState("");
  const [createLevel, setCreateLevel] = useTraceNumber(OperationTraceKeys.sysgeekArchiveLevel, 0, 9);
  const [lastOutput, setLastOutput] = useState("");
  const [busy, setBusy] = useState(false);

  const handleList = async (p = archivePath) => {
    if (!p.trim()) return;
    setBusy(true);
    try {
      const res = (await env.backend.call("sys.archiveList", {
        archivePath: p.trim(),
        password: password || undefined,
      })) as { entries?: ArchiveEntry[]; engineUsed?: string; totalSize?: number };
      setEntries(res.entries ?? []);
      setEngineUsed(res.engineUsed ?? "");
      setTotalSize(res.totalSize ?? 0);
      showMoteToast(`已读取归档目录：${res.entries?.length ?? 0} 项`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "读取归档失败");
    } finally {
      setBusy(false);
    }
  };

  const handleExtract = async () => {
    if (!archivePath.trim()) return;
    setBusy(true);
    try {
      const res = (await env.backend.call("sys.archiveExtract", {
        archivePath: archivePath.trim(),
        password: password || undefined,
      })) as { outputPath?: string; detail?: string };
      setLastOutput(res.outputPath ?? "");
      showMoteToast(res.detail || "安全解压完成");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "解压失败");
    } finally {
      setBusy(false);
    }
  };

  const handleCreate = async () => {
    if (createInputs.length === 0) {
      showMoteToast("请先选择待压缩的文件");
      return;
    }
    setBusy(true);
    try {
      const res = (await env.backend.call("sys.archiveCreate", {
        inputPaths: createInputs,
        format: createFmt,
        password: createPassword || undefined,
        level: createLevel,
      })) as { outputPath?: string; detail?: string };
      setLastOutput(res.outputPath ?? "");
      showMoteToast(res.detail || "压缩归档创建完成");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "创建归档失败");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="flex h-full min-h-0 flex-col gap-3.5 overflow-y-auto p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2 text-xs font-semibold">
          <Archive size={14} style={{ color: "var(--mote-accent)" }} />
          <span>7-Zip 全能安全归档与 AES-256 加密打包</span>
          <MoteBadge tone={sevenZipReady ? "success" : "warning"} dot>
            {sevenZipReady ? "7zz 就绪 (7z/RAR/ZIP/ISO/TAR)" : "仅内置 ZIP（拉取 7zz 解锁全格式）"}
          </MoteBadge>
        </div>
        {!sevenZipReady && (
          <MoteButton size="sm" variant="soft" icon={<Cpu size={12} />} onClick={() => nav.navigate(MainRouteIds.engines, { highlightEngineId: "7zz" })}>
            拉取 7-Zip (7zz)
          </MoteButton>
        )}
      </div>

      {/* 区块 1: 浏览与安全解压 */}
      <div className="flex flex-col gap-2.5 rounded-[12px] p-4" style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}>
        <span className="text-xs font-semibold">浏览与安全解压（内置 Zip-Slip 路径穿越拦截）</span>
        <div className="flex flex-wrap items-center gap-2">
          <MoteButton
            size="sm"
            variant="secondary"
            onClick={async () => {
              const r = await env.backend.call("host.pickFile", { title: "选择压缩包 (.7z / .zip / .rar / .tar / .iso)" });
              if (r.path) {
                setArchivePath(r.path);
                await handleList(r.path);
              }
            }}
          >
            选择压缩包
          </MoteButton>
          <MoteInput value={archivePath} onChange={(e) => setArchivePath(e.target.value)} placeholder="压缩包绝对路径..." className="min-w-[200px] flex-1 text-xs" />
          <MoteInput type="password" value={password} onChange={(e) => setPassword(e.target.value)} placeholder="可选解压密码" className="w-36 text-xs" />
          <MoteButton size="sm" variant="secondary" disabled={!archivePath.trim() || busy} onClick={() => void handleList()}>
            浏览目录
          </MoteButton>
          <MoteButton size="sm" variant="primary" icon={<PackageOpen size={13} />} disabled={!archivePath.trim() || busy} onClick={() => void handleExtract()}>
            安全解压
          </MoteButton>
        </div>

        {entries.length > 0 && (
          <div className="max-h-56 overflow-auto rounded-[10px]" style={{ border: "1px solid var(--mote-border)" }}>
            <div className="flex items-center justify-between px-3 py-1.5 text-[11px]" style={{ backgroundColor: "var(--mote-surface-subtle)", borderBottom: "1px solid var(--mote-border)" }}>
              <span>共 {entries.length} 条目 · 未压缩总计 {formatBytes(totalSize)}</span>
              <MoteBadge tone="neutral">{engineUsed}</MoteBadge>
            </div>
            <table className="w-full text-left text-xs">
              <tbody>
                {entries.slice(0, 200).map((e, i) => (
                  <tr key={e.path + i} style={{ borderBottom: "1px solid var(--mote-border)" }}>
                    <td className="px-3 py-1.5 font-mono">
                      {e.encrypted && <Lock size={10} className="mr-1 inline text-amber-500" />}
                      {e.path}
                    </td>
                    <td className="px-3 py-1.5 text-right font-mono text-[11px]">{e.isDir ? "DIR" : formatBytes(e.sizeBytes)}</td>
                    <td className="px-3 py-1.5 text-right font-mono text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>{e.modified}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>

      {/* 区块 2: 加密创建归档 */}
      <div className="flex flex-col gap-2.5 rounded-[12px] p-4" style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}>
        <span className="text-xs font-semibold">创建高压缩率 / AES-256 加密归档</span>
        <div className="flex flex-wrap items-center gap-2">
          <MoteButton
            size="sm"
            variant="secondary"
            onClick={async () => {
              const r = await env.backend.call("host.pickFiles", { title: "选择待打包文件" });
              if (r.paths.length > 0) setCreateInputs(r.paths);
            }}
          >
            选择待打包文件 ({createInputs.length})
          </MoteButton>
          <MoteSelect value={createFmt} onChange={(e) => setCreateFmt(e.target.value as "7z" | "zip" | "tar")}>
            <option value="7z">.7z (LZMA2 极限压缩 + 文件名加密)</option>
            <option value="zip">.zip (全平台通用)</option>
            <option value="tar">.tar (无损归档)</option>
          </MoteSelect>
          <MoteSelect value={String(createLevel)} onChange={(e) => setCreateLevel(Number(e.target.value))}>
            <option value="1">极速压缩 (L1)</option>
            <option value="5">均衡压缩 (L5)</option>
            <option value="9">极限压缩 (L9)</option>
          </MoteSelect>
          <MoteInput type="password" value={createPassword} onChange={(e) => setCreatePassword(e.target.value)} placeholder="可选 AES-256 密码" className="w-40 text-xs" />
          <MoteButton size="sm" variant="primary" icon={<PackagePlus size={13} />} disabled={createInputs.length === 0 || busy} onClick={() => void handleCreate()}>
            开始打包
          </MoteButton>
        </div>

        {lastOutput && (
          <div className="flex items-center justify-between rounded-[9px] px-3 py-2 text-xs" style={{ backgroundColor: "var(--mote-success-soft)", color: "var(--mote-success)" }}>
            <span className="truncate font-mono">{lastOutput}</span>
            <MoteButton size="sm" variant="secondary" icon={<FolderOpen size={12} />} onClick={() => void env.backend.call("host.showInFolder", { path: lastOutput })}>
              定位目录
            </MoteButton>
          </div>
        )}
      </div>
    </div>
  );
};
