import React, { useEffect, useState } from "react";
import { FileText, KeyRound, Lock, Minimize2, ShieldCheck, Unlock } from "lucide-react";
import { PDFDocument } from "@cantoo/pdf-lib";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { formatBytes } from "@mote/core-foundation";
import {
  MoteBadge,
  MoteButton,
  MoteInput,
  MoteSwitch,
  showMoteToast,
} from "@mote/core-design-system";
import {
  loadPdfJs,
  readLocalBytes,
  saveDocBytes,
  stripFileExt,
  type DocStudioProps,
} from "../docShared";

type CompressTier = "lossless" | "balanced" | "compact" | "extreme";

const TIERS: readonly { id: CompressTier; label: string; desc: string; dpi: number; quality: number }[] = [
  { id: "lossless", label: "无损结构瘦身 (pdfcpu)", desc: "清除冗余对象与交叉引用，矢量文字 100% 不失真", dpi: 0, quality: 1 },
  { id: "balanced", label: "均衡高清 (150 DPI)", desc: "适合扫描件与含大图汇报文档，画质体积均衡", dpi: 150, quality: 0.78 },
  { id: "compact", label: "邮件轻量化 (110 DPI)", desc: "适合微信/邮件快速传输与在线投递", dpi: 110, quality: 0.65 },
  { id: "extreme", label: "极限压榨 (85 DPI)", desc: "最小体积归档，附带自动防膨胀守卫", dpi: 85, quality: 0.52 },
];

export const PdfSecurityOptimizeStudio: React.FC<DocStudioProps> = ({
  relayedFiles,
  onConsumeRelay,
  onSavedOutput,
}) => {
  const env = useAppEnvironment();
  const [pdfPath, setPdfPath] = useState("");
  const [tier, setTier] = useState<CompressTier>("lossless");
  const [userPw, setUserPw] = useState("");
  const [ownerPw, setOwnerPw] = useState("");
  const [allowPrint, setAllowPrint] = useState(true);
  const [allowCopy, setAllowCopy] = useState(false);
  const [allowModify, setAllowModify] = useState(false);
  const [decryptPw, setDecryptPw] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    const first = relayedFiles.find((f) => f.ext === "pdf");
    if (first) {
      setPdfPath(first.path);
      onConsumeRelay();
    }
  }, [relayedFiles]);

  const genStrongPassword = () => {
    const chars = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnpqrstuvwxyz23456789!@#$%";
    const arr = new Uint32Array(14);
    crypto.getRandomValues(arr);
    const pw = Array.from(arr, (n) => chars[n % chars.length]).join("");
    setUserPw(pw);
    void env.backend.call("host.writeClipboard", { text: pw });
    showMoteToast("已生成 14 位强密码并复制到剪贴板");
  };

  const handleCompress = async () => {
    if (!pdfPath.trim()) {
      showMoteToast("请先选择源 PDF");
      return;
    }
    setBusy(true);
    try {
      if (tier === "lossless") {
        const res = (await env.backend.call("doc.optimizePDF", { inputPath: pdfPath })) as {
          outputPath: string;
          beforeBytes: number;
          afterBytes: number;
          savedPct: number;
          detail: string;
        };
        const regs = await env.backend.registerLocalFiles([res.outputPath]);
        onSavedOutput({
          path: res.outputPath,
          fileName: res.outputPath.split(/[\\/]/).pop() ?? "optimized.pdf",
          sizeBytes: res.afterBytes,
          summary: `${res.detail} · ${formatBytes(res.beforeBytes)} → ${formatBytes(res.afterBytes)} (${res.savedPct >= 0 ? `-${res.savedPct}%` : "已最小"})`,
          fileRef: regs[0],
        });
        showMoteToast("无损优化完成");
        return;
      }

      const conf = TIERS.find((t) => t.id === tier)!;
      const { bytes, name } = await readLocalBytes(env, pdfPath);
      const pdfjs = await loadPdfJs();
      const src = await pdfjs.getDocument({ data: bytes.slice() }).promise;
      const outDoc = await PDFDocument.create();
      const scale = conf.dpi / 72;

      for (let i = 1; i <= src.numPages; i++) {
        const page = await src.getPage(i);
        const origVp = page.getViewport({ scale: 1 });
        const vp = page.getViewport({ scale });
        const c = document.createElement("canvas");
        c.width = Math.max(1, Math.round(vp.width));
        c.height = Math.max(1, Math.round(vp.height));
        const ctx = c.getContext("2d")!;
        ctx.fillStyle = "#ffffff";
        ctx.fillRect(0, 0, c.width, c.height);
        await page.render({ canvasContext: ctx, viewport: vp }).promise;
        const blob = await new Promise<Blob>((res, rej) =>
          c.toBlob((b) => (b ? res(b) : rej(new Error("编码失败"))), "image/jpeg", conf.quality),
        );
        const jpg = await outDoc.embedJpg(new Uint8Array(await blob.arrayBuffer()));
        const p = outDoc.addPage([origVp.width, origVp.height]);
        p.drawImage(jpg, { x: 0, y: 0, width: origVp.width, height: origVp.height });
      }
      await src.destroy();
      const outBytes = await outDoc.save({ useObjectStreams: true });
      const bloated = outBytes.byteLength >= bytes.byteLength;
      const savedPct = Math.round(((bytes.byteLength - outBytes.byteLength) / Math.max(1, bytes.byteLength)) * 100);
      const out = await saveDocBytes(
        env,
        bloated ? bytes : outBytes,
        `${stripFileExt(name)}_${tier}.pdf`,
        pdfPath,
        bloated
          ? `防膨胀守卫生效：原文档已高度压缩 (${formatBytes(bytes.byteLength)})，已自动保留更小原稿`
          : `4 档压缩完成：${formatBytes(bytes.byteLength)} → ${formatBytes(outBytes.byteLength)} (-${savedPct}%)`,
      );
      onSavedOutput(out);
      showMoteToast(bloated ? "原文档已接近极限，防膨胀守卫已保留更小版本" : `压缩完成，瘦身 ${savedPct}%`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "PDF 压缩失败");
    } finally {
      setBusy(false);
    }
  };

  const handleEncrypt = async () => {
    if (!pdfPath.trim() || !userPw.trim()) {
      showMoteToast("请选择 PDF 并输入打开密码");
      return;
    }
    setBusy(true);
    try {
      const { bytes, name } = await readLocalBytes(env, pdfPath);
      const pdfDoc = await PDFDocument.load(bytes, { ignoreEncryption: true });
      await pdfDoc.encrypt({
        userPassword: userPw,
        ownerPassword: ownerPw.trim() || userPw,
        permissions: {
          printing: allowPrint ? "highResolution" : undefined,
          copying: allowCopy,
          modifying: allowModify,
          annotating: allowModify,
          fillingForms: allowModify,
          contentAccessibility: true,
          documentAssembly: allowModify,
        },
      });
      const encrypted = await pdfDoc.save();
      const out = await saveDocBytes(
        env,
        encrypted,
        `${stripFileExt(name)}_protected.pdf`,
        pdfPath,
        `已完成细粒度权限加密（打印:${allowPrint ? "允许" : "禁止"} / 复制:${allowCopy ? "允许" : "禁止"}）`,
      );
      onSavedOutput(out);
      showMoteToast("PDF 权限加密完成");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "加密失败");
    } finally {
      setBusy(false);
    }
  };

  const handleDecrypt = async () => {
    if (!pdfPath.trim() || !decryptPw.trim()) {
      showMoteToast("请选择加密 PDF 并输入原密码");
      return;
    }
    setBusy(true);
    try {
      const res = (await env.backend.call("doc.decryptPDF", {
        inputPath: pdfPath,
        password: decryptPw,
      })) as { outputPath: string; afterBytes: number; detail: string };
      const regs = await env.backend.registerLocalFiles([res.outputPath]);
      onSavedOutput({
        path: res.outputPath,
        fileName: res.outputPath.split(/[\\/]/).pop() ?? "decrypted.pdf",
        sizeBytes: res.afterBytes,
        summary: res.detail,
        fileRef: regs[0],
      });
      showMoteToast("已无损解除 PDF 密码保护");
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "解密失败，请核对密码");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="flex h-full min-h-0 flex-col gap-4 overflow-y-auto p-4">
      <div
        className="flex flex-wrap items-center gap-2 rounded-[12px] p-3.5"
        style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
      >
        <MoteButton
          variant="secondary"
          size="sm"
          icon={<FileText size={13} />}
          onClick={async () => {
            const r = await env.backend.call("host.pickFile", { title: "选择 PDF 文档" });
            if (r.path) setPdfPath(r.path);
          }}
        >
          选择 PDF
        </MoteButton>
        <MoteInput value={pdfPath} onChange={(e) => setPdfPath(e.target.value)} placeholder="本地 PDF 文件绝对路径..." className="flex-1 text-xs" />
      </div>

      <div className="grid gap-4 lg:grid-cols-2">
        {/* 4 档防膨胀智能压缩 */}
        <div
          className="flex flex-col justify-between gap-4 rounded-[12px] p-4"
          style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
        >
          <div className="flex flex-col gap-3">
            <div className="flex items-center justify-between">
              <span className="flex items-center gap-1.5 text-[13px] font-semibold">
                <Minimize2 size={14} style={{ color: "var(--mote-accent)" }} /> 4 档智能压缩（含防膨胀守卫）
              </span>
              <MoteBadge tone="success">自动比对体积</MoteBadge>
            </div>
            <div className="flex flex-col gap-2">
              {TIERS.map((t) => (
                <button
                  key={t.id}
                  type="button"
                  onClick={() => setTier(t.id)}
                  className="mote-focus-ring flex flex-col gap-0.5 rounded-[10px] px-3 py-2 text-left cursor-pointer"
                  style={{
                    backgroundColor: tier === t.id ? "var(--mote-accent-soft)" : "var(--mote-surface-subtle)",
                    border: tier === t.id ? "1px solid var(--mote-accent-ring)" : "1px solid transparent",
                  }}
                >
                  <span className="text-xs font-semibold" style={{ color: tier === t.id ? "var(--mote-accent)" : "var(--mote-text-primary)" }}>
                    {t.label}
                  </span>
                  <span className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>
                    {t.desc}
                  </span>
                </button>
              ))}
            </div>
          </div>
          <MoteButton variant="primary" disabled={!pdfPath.trim() || busy} onClick={() => void handleCompress()}>
            {busy ? "压缩优化中..." : "执行 PDF 瘦身压缩"}
          </MoteButton>
        </div>

        {/* 细粒度权限加密与密码解除 */}
        <div className="flex flex-col gap-4">
          <div
            className="flex flex-col gap-3 rounded-[12px] p-4"
            style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
          >
            <div className="flex items-center justify-between">
              <span className="flex items-center gap-1.5 text-[13px] font-semibold">
                <ShieldCheck size={14} style={{ color: "var(--mote-accent)" }} /> 细粒度权限加密
              </span>
              <MoteButton size="sm" variant="soft" icon={<KeyRound size={12} />} onClick={genStrongPassword}>
                生成强密码
              </MoteButton>
            </div>
            <div className="grid gap-2 text-xs sm:grid-cols-2">
              <MoteInput type="password" value={userPw} onChange={(e) => setUserPw(e.target.value)} placeholder="打开密码（必填）" />
              <MoteInput type="password" value={ownerPw} onChange={(e) => setOwnerPw(e.target.value)} placeholder="权限管理密码（可选）" />
            </div>
            <div className="flex flex-col gap-2 rounded-[10px] p-2.5 text-xs" style={{ backgroundColor: "var(--mote-surface-subtle)" }}>
              <div className="flex items-center justify-between">
                <span>允许高清打印</span>
                <MoteSwitch checked={allowPrint} onChange={setAllowPrint} ariaLabel="允许打印" />
              </div>
              <div className="flex items-center justify-between">
                <span>允许选中复制文字</span>
                <MoteSwitch checked={allowCopy} onChange={setAllowCopy} ariaLabel="允许复制" />
              </div>
              <div className="flex items-center justify-between">
                <span>允许编辑与批注</span>
                <MoteSwitch checked={allowModify} onChange={setAllowModify} ariaLabel="允许编辑" />
              </div>
            </div>
            <MoteButton variant="primary" icon={<Lock size={14} />} disabled={!pdfPath.trim() || !userPw.trim() || busy} onClick={() => void handleEncrypt()}>
              加密并导出受保护 PDF
            </MoteButton>
          </div>

          <div
            className="flex flex-col gap-2.5 rounded-[12px] p-4"
            style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
          >
            <span className="flex items-center gap-1.5 text-[13px] font-semibold">
              <Unlock size={14} /> 解除 PDF 密码保护
            </span>
            <div className="flex gap-2">
              <MoteInput type="password" value={decryptPw} onChange={(e) => setDecryptPw(e.target.value)} placeholder="输入已知原密码..." className="flex-1 text-xs" />
              <MoteButton variant="secondary" disabled={!pdfPath.trim() || !decryptPw.trim() || busy} onClick={() => void handleDecrypt()}>
                无损解锁
              </MoteButton>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
};
