import React, { useEffect, useState } from "react";
import { Archive, FileText, ImagePlus, Minimize2, Presentation } from "lucide-react";
import { unzipSync, zipSync } from "fflate";
import PptxGenJS from "pptxgenjs";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { formatBytes } from "@mote/core-foundation";
import { MoteBadge, MoteButton, MoteSelect, showMoteToast } from "@mote/core-design-system";
import { readLocalBytes, saveDocBytes, stripFileExt, type DocStudioProps } from "../docShared";

interface MediaEntry {
  key: string;
  name: string;
  size: number;
}

export const PptStudio: React.FC<DocStudioProps> = ({
  relayedFiles,
  onConsumeRelay,
  onSavedOutput,
}) => {
  const env = useAppEnvironment();
  const [pptPath, setPptPath] = useState("");
  const [pptName, setPptName] = useState("");
  const [pptBytes, setPptBytes] = useState<Uint8Array | null>(null);
  const [mediaList, setMediaList] = useState<MediaEntry[]>([]);
  const [notesText, setNotesText] = useState("");
  const [compressQuality, setCompressQuality] = useState("0.72");
  const [busy, setBusy] = useState(false);

  const inspectPptx = async (path: string) => {
    setBusy(true);
    try {
      const { bytes, name } = await readLocalBytes(env, path);
      const unzipped = unzipSync(bytes);
      const entries: MediaEntry[] = [];
      const decoder = new TextDecoder("utf-8");
      const notes: string[] = [];

      for (const [k, v] of Object.entries(unzipped)) {
        if (k.startsWith("ppt/media/") && v.byteLength > 0) {
          entries.push({ key: k, name: k.replace("ppt/media/", ""), size: v.byteLength });
        } else if (/^ppt\/notesSlides\/notesSlide\d+\.xml$/i.test(k)) {
          const xml = decoder.decode(v);
          const texts = Array.from(xml.matchAll(/<a:t>([^<]+)<\/a:t>/g)).map((m) => m[1]);
          if (texts.length > 0) notes.push(`## ${k.split("/").pop()}\n${texts.join("")}`);
        }
      }
      entries.sort((a, b) => b.size - a.size);
      setPptPath(path);
      setPptName(name);
      setPptBytes(bytes);
      setMediaList(entries);
      setNotesText(notes.join("\n\n"));
      showMoteToast(`已分析 PPTX：发现 ${entries.length} 个内嵌媒体文件`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "解析 PPTX 失败");
    } finally {
      setBusy(false);
    }
  };

  useEffect(() => {
    const hit = relayedFiles.find((f) => f.ext === "pptx");
    if (hit) {
      onConsumeRelay();
      void inspectPptx(hit.path);
    }
  }, [relayedFiles]);

  const handleCompressPptMedia = async () => {
    if (!pptBytes) return;
    setBusy(true);
    try {
      const files = unzipSync(pptBytes);
      const q = Number(compressQuality) || 0.72;
      let replaced = 0;
      let savedTotal = 0;

      for (const [k, v] of Object.entries(files)) {
        const lower = k.toLowerCase();
        if (!lower.startsWith("ppt/media/")) continue;
        const isJpg = lower.endsWith(".jpg") || lower.endsWith(".jpeg");
        const isPng = lower.endsWith(".png");
        if (!isJpg && !isPng) continue;
        if (v.byteLength < 60 * 1024) continue;

        const copy = new Uint8Array(v.byteLength);
        copy.set(v);
        const blobUrl = URL.createObjectURL(new Blob([copy.buffer], { type: isJpg ? "image/jpeg" : "image/png" }));
        try {
          const img = await new Promise<HTMLImageElement>((res, rej) => {
            const i = new Image();
            i.onload = () => res(i);
            i.onerror = () => rej(new Error("decode fail"));
            i.src = blobUrl;
          });
          const maxDim = q <= 0.6 ? 1400 : 1920;
          const scale = Math.min(1, maxDim / Math.max(1, img.naturalWidth, img.naturalHeight));
          const c = document.createElement("canvas");
          c.width = Math.max(1, Math.round(img.naturalWidth * scale));
          c.height = Math.max(1, Math.round(img.naturalHeight * scale));
          const ctx = c.getContext("2d")!;
          ctx.imageSmoothingEnabled = true;
          ctx.imageSmoothingQuality = "high";
          ctx.drawImage(img, 0, 0, c.width, c.height);
          const outMime = isJpg ? "image/jpeg" : "image/png";
          const compressed = await new Promise<Blob | null>((r) => c.toBlob(r, outMime, q));
          if (compressed && compressed.size < v.byteLength) {
            files[k] = new Uint8Array(await compressed.arrayBuffer());
            savedTotal += v.byteLength - compressed.size;
            replaced++;
          }
        } catch {
          // 防膨胀守卫：跳过无法压缩的媒体
        } finally {
          URL.revokeObjectURL(blobUrl);
        }
      }

      const repacked = zipSync(files, { level: 4 });
      const copy = new Uint8Array(repacked.byteLength);
      copy.set(repacked);
      const out = await saveDocBytes(
        env,
        copy,
        `${stripFileExt(pptName)}_compressed.pptx`,
        pptPath,
        `PPTX 瘦身完成：优化 ${replaced} 张大图，净省 ${formatBytes(savedTotal)}`,
      );
      onSavedOutput(out);
      showMoteToast(`PPTX 压缩完成，节省 ${formatBytes(savedTotal)}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "压缩 PPTX 失败");
    } finally {
      setBusy(false);
    }
  };

  const handleExtractMediaZip = async () => {
    if (!pptBytes) return;
    setBusy(true);
    try {
      const files = unzipSync(pptBytes);
      const media: Record<string, Uint8Array> = {};
      for (const [k, v] of Object.entries(files)) {
        if (k.startsWith("ppt/media/") && v.byteLength > 0) {
          media[k.replace("ppt/media/", "")] = v;
        }
      }
      if (notesText) {
        media["speaker_notes.md"] = new TextEncoder().encode(notesText);
      }
      const zipped = zipSync(media, { level: 1 });
      const copy = new Uint8Array(zipped.byteLength);
      copy.set(zipped);
      const out = await saveDocBytes(
        env,
        copy,
        `${stripFileExt(pptName)}_assets.zip`,
        pptPath,
        `已提取 ${Object.keys(media).length} 份 PPT 素材与演讲者备注`,
      );
      onSavedOutput(out);
      showMoteToast("素材与备注 ZIP 已导出");
    } finally {
      setBusy(false);
    }
  };

  const handleImagesToPptx = async () => {
    const picked = await env.backend.call("host.pickFiles", {
      title: "选择多张图片一键生成 16:9 PPTX",
      extensions: ["png", "jpg", "jpeg", "webp"],
    });
    if (picked.paths.length === 0) return;
    setBusy(true);
    try {
      const refs = await env.backend.registerLocalFiles(picked.paths);
      const pptx = new PptxGenJS();
      pptx.layout = "LAYOUT_WIDE";
      for (const ref of refs) {
        const resp = await fetch(env.backend.resolveStreamUrl(ref));
        const blob = await resp.blob();
        const dataUri = await new Promise<string>((res, rej) => {
          const reader = new FileReader();
          reader.onload = () => res(String(reader.result));
          reader.onerror = () => rej(new Error("读取图片失败"));
          reader.readAsDataURL(blob);
        });
        const slide = pptx.addSlide();
        slide.addImage({
          data: dataUri,
          x: 0.4,
          y: 0.4,
          w: 12.53,
          h: 6.7,
          sizing: { type: "contain", w: 12.53, h: 6.7 },
        });
      }
      const outBuf = (await pptx.write({ outputType: "uint8array" })) as Uint8Array;
      const out = await saveDocBytes(
        env,
        outBuf,
        `mote_deck_${refs.length}slides.pptx`,
        picked.paths[0],
        `已将 ${refs.length} 张图片生成 16:9 演示文稿 (${formatBytes(outBuf.byteLength)})`,
      );
      onSavedOutput(out);
      showMoteToast(`PPTX 演示文稿已生成：${out.fileName}`);
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : "图片转 PPTX 失败");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="flex h-full min-h-0 flex-col gap-3 overflow-y-auto p-4">
      <div
        className="flex flex-wrap items-center justify-between gap-2 rounded-[12px] p-3"
        style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
      >
        <div className="flex flex-wrap items-center gap-2">
          <MoteButton
            variant="primary"
            size="sm"
            icon={<Presentation size={13} />}
            disabled={busy}
            onClick={async () => {
              const r = await env.backend.call("host.pickFile", { title: "选择 PowerPoint (.pptx)" });
              if (r.path) await inspectPptx(r.path);
            }}
          >
            打开 PPTX 瘦身与素材提取
          </MoteButton>
          <MoteSelect value={compressQuality} onChange={(e) => setCompressQuality(e.target.value)}>
            <option value="0.82">高清压缩 (1920px · 82%)</option>
            <option value="0.72">均衡推荐 (1920px · 72%)</option>
            <option value="0.56">极致瘦身 (1400px · 56%)</option>
          </MoteSelect>
          <MoteButton size="sm" variant="secondary" icon={<Minimize2 size={12} />} disabled={!pptBytes || busy} onClick={() => void handleCompressPptMedia()}>
            压缩内嵌大图（含防膨胀守卫）
          </MoteButton>
          <MoteButton size="sm" variant="secondary" icon={<Archive size={12} />} disabled={!pptBytes || busy} onClick={() => void handleExtractMediaZip()}>
            提取媒体 & 演讲备注 ZIP
          </MoteButton>
        </div>

        <MoteButton size="sm" variant="soft" icon={<ImagePlus size={13} />} disabled={busy} onClick={() => void handleImagesToPptx()}>
          批量图片一键生成 16:9 PPTX
        </MoteButton>
      </div>

      <div className="grid min-h-0 flex-1 gap-4 lg:grid-cols-12">
        <div
          className="flex flex-col gap-2 overflow-y-auto rounded-[12px] p-4 lg:col-span-7"
          style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
        >
          <div className="flex items-center justify-between text-xs">
            <span className="font-semibold">PPTX 内嵌媒体体积排行榜</span>
            <MoteBadge tone="neutral">{mediaList.length} 项</MoteBadge>
          </div>
          {mediaList.length > 0 ? (
            <div className="flex flex-col gap-1.5 text-xs">
              {mediaList.map((m) => (
                <div
                  key={m.key}
                  className="flex items-center justify-between rounded-[8px] px-3 py-1.5"
                  style={{ backgroundColor: "var(--mote-surface-subtle)" }}
                >
                  <span className="truncate font-mono">{m.name}</span>
                  <span className="font-mono font-semibold tabular-nums" style={{ color: m.size > 500_000 ? "var(--mote-warning)" : "var(--mote-text-secondary)" }}>
                    {formatBytes(m.size)}
                  </span>
                </div>
              ))}
            </div>
          ) : (
            <div className="py-16 text-center text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
              打开 .pptx 即可洞察哪几张图片导致幻灯片体积暴涨，或点击右上角将多张图一键封装为演示文稿
            </div>
          )}
        </div>

        <div
          className="flex flex-col gap-2 rounded-[12px] p-4 lg:col-span-5"
          style={{ backgroundColor: "var(--mote-surface)", border: "1px solid var(--mote-border)" }}
        >
          <span className="flex items-center gap-1.5 text-xs font-semibold">
            <FileText size={13} /> 提取的演讲者备注 (Speaker Notes)
          </span>
          <textarea
            readOnly
            value={notesText}
            placeholder="打开包含演讲者备注的 PPTX 后自动提取..."
            className="min-h-[240px] flex-1 rounded-[10px] p-3 font-mono text-xs leading-5"
            style={{ backgroundColor: "var(--mote-surface-subtle)", border: "1px solid var(--mote-border)" }}
          />
        </div>
      </div>
    </div>
  );
};
