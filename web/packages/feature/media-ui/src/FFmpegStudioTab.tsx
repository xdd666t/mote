import React, { useState } from "react";
import { Activity, Film, FolderOpen, Play, Scissors, SlidersHorizontal, Sparkles } from "lucide-react";
import { useAppEnvironment } from "@mote/app-desktop-ipc";
import { formatBytes } from "@mote/core-foundation";
import { useMoteNavigation } from "@mote/core-navigation";
import {
  MoteBadge,
  MoteButton,
  MoteCard,
  MoteFilterPills,
  MoteInput,
  MoteSelect,
  MoteSwitch,
  showMoteToast,
} from "@mote/core-design-system";

type FFmpegMode = "trim" | "transcode" | "gif";

interface MediaProbe {
  path: string;
  fileName: string;
  formatName: string;
  durationSec: number;
  sizeBytes: number;
  bitrateKbps: number;
  width: number;
  height: number;
  videoCodec: string;
  audioCodec: string;
}

export function formatMediaDuration(sec: number): string {
  if (!Number.isFinite(sec) || sec <= 0) return "00:00";
  const total = Math.floor(sec);
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  const pad = (n: number) => String(n).padStart(2, "0");
  return h > 0 ? `${h}:${pad(m)}:${pad(s)}` : `${pad(m)}:${pad(s)}`;
}

export const FFmpegStudioTab: React.FC<{ readonly ffmpegReady: boolean }> = ({ ffmpegReady }) => {
  const env = useAppEnvironment();
  const nav = useMoteNavigation();

  const [mediaPath, setMediaPath] = useState("");
  const [probe, setProbe] = useState<MediaProbe | null>(null);
  const [probing, setProbing] = useState(false);
  const [ffMode, setFFMode] = useState<FFmpegMode>("trim");
  const [startSec, setStartSec] = useState("0");
  const [endSec, setEndSec] = useState("15");
  const [preset, setPreset] = useState("mp4_h264");
  const [crf, setCrf] = useState(23);
  const [loudnorm, setLoudnorm] = useState(false);
  const [gifFps, setGifFps] = useState(15);
  const [gifWidth, setGifWidth] = useState(640);
  const [submitting, setSubmitting] = useState(false);

  const probeLocalMedia = async (targetPath: string) => {
    const clean = targetPath.trim();
    if (!clean) return;
    setProbing(true);
    try {
      const res = (await env.backend.call("media.probe", { path: clean })) as unknown as MediaProbe;
      setProbe(res);
      if (res.durationSec > 0) {
        setEndSec(String(Math.min(Math.round(res.durationSec), 30)));
      }
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : String(err));
      setProbe(null);
    } finally {
      setProbing(false);
    }
  };

  const pickMediaFile = async () => {
    const res = await env.backend.call("host.pickFile", { title: "选择音视频文件" });
    if (res.path) {
      setMediaPath(res.path);
      void probeLocalMedia(res.path);
    }
  };

  const submitFFmpegJob = async () => {
    if (!mediaPath.trim()) {
      showMoteToast("请先选择本地音视频文件");
      return;
    }
    setSubmitting(true);
    try {
      if (ffMode === "trim") {
        await env.backend.call("media.trimLossless", {
          inputPath: mediaPath.trim(),
          startSec: Number(startSec) || 0,
          endSec: Number(endSec) || 0,
        });
        showMoteToast("已提交无损快剪任务");
      } else if (ffMode === "transcode") {
        await env.backend.call("media.transcode", {
          inputPath: mediaPath.trim(),
          preset,
          crf,
          loudnorm,
        });
        showMoteToast("已提交智能压制任务");
      } else {
        await env.backend.call("media.makeGIF", {
          inputPath: mediaPath.trim(),
          startSec: Number(startSec) || 0,
          endSec: Number(endSec) || 10,
          fps: gifFps,
          width: gifWidth,
        });
        showMoteToast("已提交双通道高画质 GIF 导出任务");
      }
      nav.openJobDrawer();
    } catch (err) {
      showMoteToast(err instanceof Error ? err.message : String(err));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="flex flex-col gap-3.5">
      <MoteCard className="p-4">
        <div className="flex flex-wrap items-center gap-2">
          <MoteButton size="sm" variant="primary" icon={<FolderOpen size={13} />} onClick={() => void pickMediaFile()}>
            选择媒体
          </MoteButton>
          <div className="min-w-[240px] flex-1">
            <MoteInput
              value={mediaPath}
              onChange={(e) => setMediaPath(e.target.value)}
              placeholder="选择或粘贴本地 MP4 / MKV / MOV / MP3 / WAV 路径..."
              className="h-8 text-xs"
            />
          </div>
          <MoteButton
            size="sm"
            variant="secondary"
            icon={<Activity size={13} />}
            disabled={probing || !mediaPath.trim()}
            onClick={() => void probeLocalMedia(mediaPath)}
          >
            {probing ? "探测中..." : "媒体探针"}
          </MoteButton>
        </div>

        {probe && (
          <div className="mt-3.5 grid grid-cols-2 gap-2.5 sm:grid-cols-5">
            {[
              { label: "时长", val: formatMediaDuration(probe.durationSec) },
              { label: "分辨率", val: probe.width > 0 ? `${probe.width}×${probe.height}` : "纯音频" },
              { label: "视频 / 音频编码", val: `${(probe.videoCodec || "-").toUpperCase()} / ${(probe.audioCodec || "-").toUpperCase()}` },
              { label: "平均码率", val: `${probe.bitrateKbps || 0} kbps` },
              { label: "文件体积", val: formatBytes(probe.sizeBytes) },
            ].map((cell) => (
              <div
                key={cell.label}
                className="rounded-[11px] px-3 py-2"
                style={{ backgroundColor: "var(--mote-surface-subtle)" }}
              >
                <div className="text-[11px]" style={{ color: "var(--mote-text-tertiary)" }}>{cell.label}</div>
                <div className="mt-0.5 truncate font-mono text-[13px] font-bold tabular-nums">{cell.val}</div>
              </div>
            ))}
          </div>
        )}
      </MoteCard>

      <MoteCard className="flex flex-col gap-4 p-5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <MoteFilterPills
            value={ffMode}
            onChange={setFFMode}
            items={[
              { id: "trim", label: "无损快剪", icon: <Scissors size={12} /> },
              { id: "transcode", label: "压制 & 响度", icon: <SlidersHorizontal size={12} /> },
              { id: "gif", label: "调色板 GIF", icon: <Sparkles size={12} /> },
            ]}
          />
          {!ffmpegReady && <MoteBadge tone="warning">需先在引擎中心安装 FFmpeg</MoteBadge>}
        </div>

        {ffMode === "trim" && (
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <label className="flex flex-col gap-1.5 text-xs">
              <span style={{ color: "var(--mote-text-secondary)" }}>起始时间（秒）</span>
              <MoteInput type="number" min={0} step={0.5} value={startSec} onChange={(e) => setStartSec(e.target.value)} />
            </label>
            <label className="flex flex-col gap-1.5 text-xs">
              <span style={{ color: "var(--mote-text-secondary)" }}>结束时间（秒，0 表示至结尾）</span>
              <MoteInput type="number" min={0} step={0.5} value={endSec} onChange={(e) => setEndSec(e.target.value)} />
            </label>
          </div>
        )}

        {ffMode === "transcode" && (
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
            <label className="flex flex-col gap-1.5 text-xs">
              <span style={{ color: "var(--mote-text-secondary)" }}>编码封装预设</span>
              <MoteSelect value={preset} onChange={(e) => setPreset(e.target.value)} className="w-full">
                <option value="mp4_h264">MP4 (H.264 + AAC 通用)</option>
                <option value="mp4_hevc">MP4 (H.265 HEVC 高压缩)</option>
                <option value="webm">WebM (VP9 + Opus 网页直出)</option>
                <option value="mp3">MP3 320k 纯音频提取</option>
                <option value="flac">FLAC 无损音频提取</option>
                <option value="wav_16k">WAV 16kHz 单声道 (语音识别)</option>
              </MoteSelect>
            </label>
            <label className="flex flex-col gap-2 text-xs">
              <div className="flex justify-between">
                <span style={{ color: "var(--mote-text-secondary)" }}>画质 CRF（越小越清晰）</span>
                <span className="font-mono font-semibold" style={{ color: "var(--mote-accent)" }}>{crf}</span>
              </div>
              <input
                type="range"
                min={18}
                max={32}
                value={crf}
                onChange={(e) => setCrf(Number(e.target.value))}
                className="mt-1.5 w-full cursor-pointer"
              />
            </label>
            <div className="flex items-end">
              <div
                className="flex h-9 w-full items-center justify-between rounded-[10px] px-3 text-xs"
                style={{ backgroundColor: "var(--mote-surface-subtle)" }}
              >
                <span style={{ color: "var(--mote-text-secondary)" }}>EBU R128 响度标准化</span>
                <MoteSwitch checked={loudnorm} onChange={setLoudnorm} ariaLabel="启用响度标准化" />
              </div>
            </div>
          </div>
        )}

        {ffMode === "gif" && (
          <div className="grid grid-cols-2 gap-4 sm:grid-cols-4">
            <label className="flex flex-col gap-1.5 text-xs">
              <span style={{ color: "var(--mote-text-secondary)" }}>起始（秒）</span>
              <MoteInput type="number" min={0} value={startSec} onChange={(e) => setStartSec(e.target.value)} />
            </label>
            <label className="flex flex-col gap-1.5 text-xs">
              <span style={{ color: "var(--mote-text-secondary)" }}>结束（秒）</span>
              <MoteInput type="number" min={1} value={endSec} onChange={(e) => setEndSec(e.target.value)} />
            </label>
            <label className="flex flex-col gap-1.5 text-xs">
              <span style={{ color: "var(--mote-text-secondary)" }}>帧率 FPS</span>
              <MoteInput type="number" min={5} max={30} value={gifFps} onChange={(e) => setGifFps(Number(e.target.value))} />
            </label>
            <label className="flex flex-col gap-1.5 text-xs">
              <span style={{ color: "var(--mote-text-secondary)" }}>输出宽度 px</span>
              <MoteInput type="number" min={240} max={1280} value={gifWidth} onChange={(e) => setGifWidth(Number(e.target.value))} />
            </label>
          </div>
        )}

        <div className="flex items-center justify-between pt-3" style={{ borderTop: "1px solid var(--mote-border)" }}>
          <span className="inline-flex items-center gap-1.5 text-xs" style={{ color: "var(--mote-text-tertiary)" }}>
            <Film size={13} />
            后台异步队列执行，不阻塞主界面
          </span>
          <MoteButton variant="primary" icon={<Play size={13} />} disabled={submitting} onClick={() => void submitFFmpegJob()}>
            {submitting ? "提交中..." : "提交至任务队列"}
          </MoteButton>
        </div>
      </MoteCard>
    </div>
  );
};
