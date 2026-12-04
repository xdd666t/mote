import React, { useEffect, useState } from "react";
import QRCode from "qrcode";
import {
  Copy,
  Files,
  FolderOpen,
  Lock,
  Radio,
  RotateCcw,
  Search,
  Square,
  Unlock,
  Wand2,
} from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { formatBytes } from "@mote/core-foundation";
import { MoteBadge, MoteButton, MoteCard, MoteInput, showMoteToast } from "@mote/core-design-system";

type FileSubTab = "lan" | "age" | "rename" | "dedup";

interface LANStatus {
  running: boolean;
  shareDir: string;
  url: string;
  pinCode: string;
  allowUpload: boolean;
  fileCount: number;
}

interface RenameItem {
  oldPath: string;
  oldName: string;
  newName: string;
  changed: boolean;
  conflict: boolean;
}

interface DedupResult {
  rootDir: string;
  scannedFiles: number;
  duplicateGroups: Array<{ hash: string; sizeBytes: number; paths: string[] }>;
  reclaimableBytes: number;
  elapsedMs: number;
}

export const FilesAndLanTab: React.FC = () => {
  const env = useAppEnvironment();
  const [sub, setSub] = useState<FileSubTab>("lan");

  // LAN Quick Share
  const [lanDir, setLanDir] = useState("");
  const [lanPort, setLanPort] = useState(18330);
  const [lanAllowUp, setLanAllowUp] = useState(true);
  const [lanStatus, setLanStatus] = useState<LANStatus | null>(null);
  const [lanQR, setLanQR] = useState("");
  const [busy, setBusy] = useState(false);

  // age crypto
  const [agePath, setAgePath] = useState("");
  const [agePass, setAgePass] = useState("");
  const [ageResult, setAgeResult] = useState("");

  // Batch Rename
  const [renDir, setRenDir] = useState("");
  const [findPattern, setFindPattern] = useState("");
  const [replaceWith, setReplaceWith] = useState("");
  const [useRegex, setUseRegex] = useState(false);
  const [prefix, setPrefix] = useState("");
  const [suffix, setSuffix] = useState("");
  const [addSequence, setAddSequence] = useState(false);
  const [renItems, setRenItems] = useState<RenameItem[]>([]);

  // Dedup
  const [dedupDir, setDedupDir] = useState("");
  const [dedupMinKB, setDedupMinKB] = useState(4);
  const [dedupRes, setDedupRes] = useState<DedupResult | null>(null);

  useEffect(() => {
    void env.backend
      .call("sys.lanShareStatus", {})
      .then((res) => setLanStatus(res as unknown as LANStatus))
      .catch(() => {});
  }, [env]);

  useEffect(() => {
    if (!lanStatus?.running || !lanStatus.url) {
      setLanQR("");
      return;
    }
    void QRCode.toDataURL(lanStatus.url, { width: 184, margin: 1 }).then(setLanQR).catch(() => {});
  }, [lanStatus]);

  const startLan = async () => {
    if (!lanDir.trim()) {
      showMoteToast("请先选择要局域网共享的文件夹");
      return;
    }
    setBusy(true);
    try {
      const res = (await env.backend.call("sys.lanShareStart", {
        shareDir: lanDir.trim(),
        port: lanPort,
        allowUpload: lanAllowUp,
      })) as unknown as LANStatus;
      setLanStatus(res);
      showMoteToast(`局域网快传已启动，PIN 码：${res.pinCode}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const stopLan = async () => {
    setBusy(true);
    try {
      const res = (await env.backend.call("sys.lanShareStop", {})) as unknown as LANStatus;
      setLanStatus(res);
      showMoteToast("局域网快传已关闭");
    } finally {
      setBusy(false);
    }
  };

  const runAge = async (mode: "encrypt" | "decrypt") => {
    if (!agePath.trim() || !agePass) {
      showMoteToast("请选择目标文件并输入口令");
      return;
    }
    setBusy(true);
    try {
      const method = mode === "encrypt" ? "sys.ageEncrypt" : "sys.ageDecrypt";
      const res = (await env.backend.call(method, {
        inputPath: agePath.trim(),
        passphrase: agePass,
      })) as unknown as { outputPath: string; afterBytes: number };
      setAgeResult(res.outputPath);
      showMoteToast(`${mode === "encrypt" ? "加密" : "解密"}完成：${formatBytes(res.afterBytes)}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const renameReq = {
    dirPath: renDir.trim(),
    findPattern,
    replaceWith,
    useRegex,
    prefix,
    suffix,
    addSequence,
  };

  const previewRename = async () => {
    if (!renDir.trim()) {
      showMoteToast("请先选择目录");
      return;
    }
    try {
      const res = await env.backend.call("sys.previewRename", renameReq);
      setRenItems((res.items ?? []) as RenameItem[]);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : String(err));
    }
  };

  const executeRename = async () => {
    setBusy(true);
    try {
      const res = await env.backend.call("sys.executeRename", renameReq);
      showMoteToast(`已成功重命名 ${res.renamed} 个文件（支持一键撤销）`);
      await previewRename();
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const undoRename = async () => {
    setBusy(true);
    try {
      const res = await env.backend.call("sys.undoRename", {});
      showMoteToast(`已回滚恢复 ${res.restored} 个文件名`);
      if (renDir.trim()) await previewRename();
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const scanDuplicates = async () => {
    if (!dedupDir.trim()) {
      showMoteToast("请先选择待扫描目录");
      return;
    }
    setBusy(true);
    try {
      const res = (await env.backend.call("sys.scanDuplicates", {
        rootDir: dedupDir.trim(),
        minSizeBytes: Math.max(1, dedupMinKB) * 1024,
      })) as unknown as DedupResult;
      setDedupRes(res);
      showMoteToast(`扫描完成：${res.scannedFiles} 个文件，发现 ${res.duplicateGroups?.length ?? 0} 组重复`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-2">
        {(
          [
            { id: "lan", label: "局域网扫码快传", icon: <Radio size={13} /> },
            { id: "age", label: "age 现代流式加密", icon: <Lock size={13} /> },
            { id: "rename", label: "批量正则重命名", icon: <Wand2 size={13} /> },
            { id: "dedup", label: "SHA-256 闪电查重", icon: <Files size={13} /> },
          ] as const
        ).map((item) => (
          <button
            key={item.id}
            type="button"
            onClick={() => setSub(item.id)}
            className="inline-flex h-8 items-center gap-1.5 rounded-[8px] px-3 text-xs font-medium cursor-pointer transition-colors"
            style={{
              backgroundColor: sub === item.id ? "var(--mote-accent-soft)" : "var(--mote-surface)",
              color: sub === item.id ? "var(--mote-accent)" : "var(--mote-text-secondary)",
              border: sub === item.id ? "1px solid var(--mote-accent)" : "1px solid var(--mote-border)",
            }}
          >
            {item.icon}
            <span>{item.label}</span>
          </button>
        ))}
      </div>

      {sub === "lan" && (
        <MoteCard className="grid grid-cols-1 gap-4 p-5 md:grid-cols-3">
          <div className="flex flex-col gap-3 md:col-span-2">
            <div className="text-sm font-semibold">局域网同屏互传（自动规避虚拟网卡，6 位动态 PIN 校验）</div>
            <div className="flex gap-2">
              <MoteInput value={lanDir} onChange={(e) => setLanDir(e.target.value)} placeholder="选择要分享给手机/平板的本地目录..." />
              <MoteButton
                variant="secondary"
                onClick={async () => {
                  const res = await env.backend.call("host.pickDirectory", { title: "选择共享目录" });
                  if (res.path) setLanDir(res.path);
                }}
              >
                <FolderOpen size={14} /> 选择目录
              </MoteButton>
            </div>
            <div className="flex flex-wrap items-center gap-4">
              <div className="w-32">
                <label className="mb-1 block text-xs" style={{ color: "var(--mote-text-secondary)" }}>端口</label>
                <MoteInput type="number" value={lanPort} onChange={(e) => setLanPort(Number(e.target.value))} />
              </div>
              <label className="mt-5 flex cursor-pointer items-center gap-2 text-xs" style={{ color: "var(--mote-text-secondary)" }}>
                <input type="checkbox" checked={lanAllowUp} onChange={(e) => setLanAllowUp(e.target.checked)} className="h-4 w-4 accent-[var(--mote-accent)]" />
                允许手机扫码反向上传文件到此目录
              </label>
            </div>
            <div className="flex items-center gap-2 pt-1">
              {lanStatus?.running ? (
                <MoteButton variant="danger" disabled={busy} onClick={() => void stopLan()}>
                  <Square size={13} /> 停止局域网服务
                </MoteButton>
              ) : (
                <MoteButton variant="primary" disabled={busy} onClick={() => void startLan()}>
                  <Radio size={14} /> 开启扫码快传
                </MoteButton>
              )}
              {lanStatus?.running && (
                <MoteButton
                  variant="secondary"
                  onClick={() => void env.backend.call("host.writeClipboard", { text: lanStatus.url }).then(() => showMoteToast("已复制访问链接"))}
                >
                  <Copy size={13} /> 复制链接
                </MoteButton>
              )}
            </div>
            {lanStatus?.running && (
              <div
                className="rounded-[8px] p-3 text-xs"
                style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
              >
                <div>局域网地址：<code className="font-mono font-semibold">{lanStatus.url}</code></div>
                <div className="mt-1">动态口令 PIN：<strong className="font-mono text-sm" style={{ color: "var(--mote-accent)" }}>{lanStatus.pinCode}</strong> · 共享文件数：{lanStatus.fileCount}</div>
              </div>
            )}
          </div>
          <div
            className="flex flex-col items-center justify-center rounded-[10px] p-4"
            style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
          >
            {lanQR ? (
              <img src={lanQR} alt="局域网扫码快传二维码" className="h-[172px] w-[172px] rounded-[8px] bg-white p-1.5" />
            ) : (
              <span className="text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>启动后将在此展示可扫码访问的局域网二维码</span>
            )}
          </div>
        </MoteCard>
      )}

      {sub === "age" && (
        <MoteCard className="flex flex-col gap-3 p-5">
          <div className="text-sm font-semibold">filippo.io/age 现代零信任流式加解密（开源标准，大文件不占内存）</div>
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div className="flex gap-2">
              <MoteInput value={agePath} onChange={(e) => setAgePath(e.target.value)} placeholder="选择待加密文件或 .age 密文..." />
              <MoteButton
                variant="secondary"
                onClick={async () => {
                  const res = await env.backend.call("host.pickFile", { title: "选择文件" });
                  if (res.path) setAgePath(res.path);
                }}
              >
                <FolderOpen size={14} />
              </MoteButton>
            </div>
            <MoteInput type="password" value={agePass} onChange={(e) => setAgePass(e.target.value)} placeholder="输入加解密强口令..." />
          </div>
          <div className="flex items-center gap-2">
            <MoteButton variant="primary" disabled={busy} onClick={() => void runAge("encrypt")}>
              <Lock size={14} /> 加密为 .age
            </MoteButton>
            <MoteButton variant="secondary" disabled={busy} onClick={() => void runAge("decrypt")}>
              <Unlock size={14} /> 解密 .age 文件
            </MoteButton>
            {ageResult && (
              <MoteButton variant="secondary" onClick={() => void env.backend.call("host.showInFolder", { path: ageResult })}>
                打开产物位置
              </MoteButton>
            )}
          </div>
        </MoteCard>
      )}

      {sub === "rename" && (
        <MoteCard className="flex flex-col gap-3 p-5">
          <div className="flex flex-wrap gap-2">
            <div className="min-w-[240px] flex-1">
              <MoteInput value={renDir} onChange={(e) => setRenDir(e.target.value)} placeholder="选择批量重命名目标目录..." />
            </div>
            <MoteButton
              variant="secondary"
              onClick={async () => {
                const res = await env.backend.call("host.pickDirectory", { title: "选择目录" });
                if (res.path) setRenDir(res.path);
              }}
            >
              <FolderOpen size={14} /> 选目录
            </MoteButton>
            <MoteButton variant="secondary" onClick={() => void previewRename()}>实时预览</MoteButton>
            <MoteButton variant="primary" disabled={busy || renItems.length === 0} onClick={() => void executeRename()}>执行重命名</MoteButton>
            <MoteButton variant="secondary" disabled={busy} onClick={() => void undoRename()}>
              <RotateCcw size={13} /> 撤销上次
            </MoteButton>
          </div>
          <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
            <MoteInput value={findPattern} onChange={(e) => setFindPattern(e.target.value)} placeholder="查找文本或正则" />
            <MoteInput value={replaceWith} onChange={(e) => setReplaceWith(e.target.value)} placeholder="替换为..." />
            <MoteInput value={prefix} onChange={(e) => setPrefix(e.target.value)} placeholder="统一前缀" />
            <MoteInput value={suffix} onChange={(e) => setSuffix(e.target.value)} placeholder="统一后缀" />
          </div>
          <div className="flex items-center gap-4 text-xs" style={{ color: "var(--mote-text-secondary)" }}>
            <label className="flex cursor-pointer items-center gap-1.5">
              <input type="checkbox" checked={useRegex} onChange={(e) => setUseRegex(e.target.checked)} /> 使用正则表达式
            </label>
            <label className="flex cursor-pointer items-center gap-1.5">
              <input type="checkbox" checked={addSequence} onChange={(e) => setAddSequence(e.target.checked)} /> 追加 _001 递增序号
            </label>
          </div>
          {renItems.length > 0 && (
            <div className="max-h-56 overflow-y-auto rounded-[8px]" style={{ border: "1px solid var(--mote-border)" }}>
              <table className="w-full text-left text-xs">
                <thead>
                  <tr style={{ backgroundColor: "var(--mote-surface-subtle)", borderBottom: "1px solid var(--mote-border)" }}>
                    <th className="px-3 py-2">原文件名</th>
                    <th className="px-3 py-2">新文件名</th>
                    <th className="px-3 py-2">状态</th>
                  </tr>
                </thead>
                <tbody>
                  {renItems.slice(0, 80).map((it) => (
                    <tr key={it.oldPath} style={{ borderBottom: "1px solid var(--mote-border)" }}>
                      <td className="px-3 py-1.5 font-mono">{it.oldName}</td>
                      <td className="px-3 py-1.5 font-mono font-medium" style={{ color: it.changed ? "var(--mote-accent)" : "var(--mote-text-tertiary)" }}>
                        {it.newName}
                      </td>
                      <td className="px-3 py-1.5">
                        {it.conflict ? <MoteBadge tone="danger">命名冲突</MoteBadge> : it.changed ? <MoteBadge tone="success">将变更</MoteBadge> : <MoteBadge>不变</MoteBadge>}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </MoteCard>
      )}

      {sub === "dedup" && (
        <MoteCard className="flex flex-col gap-3 p-5">
          <div className="flex flex-wrap items-center gap-2">
            <div className="min-w-[240px] flex-1">
              <MoteInput value={dedupDir} onChange={(e) => setDedupDir(e.target.value)} placeholder="选择待查重目录（先按大小分组再精确 SHA-256）..." />
            </div>
            <div className="w-28">
              <MoteInput type="number" min={1} value={dedupMinKB} onChange={(e) => setDedupMinKB(Number(e.target.value))} placeholder="最小 KB" />
            </div>
            <MoteButton
              variant="secondary"
              onClick={async () => {
                const res = await env.backend.call("host.pickDirectory", { title: "选择查重目录" });
                if (res.path) setDedupDir(res.path);
              }}
            >
              <FolderOpen size={14} /> 选目录
            </MoteButton>
            <MoteButton variant="primary" disabled={busy} onClick={() => void scanDuplicates()}>
              <Search size={14} /> {busy ? "扫描中..." : "开始闪电查重"}
            </MoteButton>
          </div>
          {dedupRes && (
            <div className="flex flex-col gap-2">
              <div className="flex flex-wrap items-center gap-3 text-xs" style={{ color: "var(--mote-text-secondary)" }}>
                <span>已扫描 {dedupRes.scannedFiles} 个文件（耗时 {dedupRes.elapsedMs} ms）</span>
                <span>重复组：{dedupRes.duplicateGroups?.length ?? 0}</span>
                <MoteBadge tone="warning">可释放空间 {formatBytes(dedupRes.reclaimableBytes)}</MoteBadge>
              </div>
              {(dedupRes.duplicateGroups ?? []).slice(0, 20).map((grp) => (
                <div
                  key={grp.hash}
                  className="rounded-[8px] p-3 text-xs"
                  style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
                >
                  <div className="mb-1 flex items-center justify-between font-mono text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                    <span>SHA-256: {grp.hash.slice(0, 16)}...</span>
                    <span>单份 {formatBytes(grp.sizeBytes)} × {grp.paths.length}</span>
                  </div>
                  {grp.paths.map((p) => (
                    <div key={p} className="flex items-center justify-between gap-2 py-0.5">
                      <span className="truncate font-mono">{p}</span>
                      <button
                        type="button"
                        onClick={() => void env.backend.call("host.showInFolder", { path: p })}
                        className="shrink-0 text-[11px] font-medium cursor-pointer"
                        style={{ color: "var(--mote-accent)" }}
                      >
                        定位
                      </button>
                    </div>
                  ))}
                </div>
              ))}
            </div>
          )}
        </MoteCard>
      )}
    </div>
  );
};
